package ca

import (
	stdcrypto "crypto"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/crypto"
	"gorm.io/gorm"
)

const (
	caValidityYears  = 10
	certValidityDays = 90
	renewBeforeDays  = 30

	caSubject = "Tidefly Internal CA"
	caOrg     = "Tidefly"
	certOrg   = "Tidefly"
)

type Service struct {
	db            *gorm.DB
	encryptionKey []byte
}

func New(db *gorm.DB, encryptionKey []byte) *Service {
	return &Service{db: db, encryptionKey: encryptionKey}
}

func (s *Service) Init() error {
	var count int64
	s.db.Model(&models.CertificateAuthority{}).Count(&count)
	if count > 0 {
		return s.replaceClassicCA()
	}
	return s.createCA()
}

func (s *Service) IssueWorkerCert(ownerID string, dnsNames ...string) (*models.IssuedCertificate, string, string, error) {
	return s.issueCert("worker", ownerID, fmt.Sprintf("tidefly-plane-worker-%s", ownerID), dnsNames, nil)
}

func (s *Service) IssuePlaneCert(dnsNames []string) (*models.IssuedCertificate, string, string, error) {
	if len(dnsNames) == 0 {
		dnsNames = []string{"localhost"}
	}
	hasLocalhost := false
	for _, n := range dnsNames {
		if n == "localhost" {
			hasLocalhost = true
			break
		}
	}
	if !hasLocalhost {
		dnsNames = append(dnsNames, "localhost")
	}
	ipAddrs := []net.IP{net.ParseIP("127.0.0.1")}
	return s.issueCert("plane", "plane", "tidefly-plane-plane", dnsNames, ipAddrs)
}

func (s *Service) RevokeWorkerCert(workerID string, revokedBy string) error {
	now := time.Now()
	return s.db.Model(&models.IssuedCertificate{}).
		Where("owner_type = ? AND owner_id = ? AND revoked = false", "worker", workerID).
		Updates(
			map[string]any{
				"revoked":    true,
				"revoked_at": now,
				"revoked_by": revokedBy,
			},
		).Error
}

func (s *Service) GetWorkerCertPEM(workerID string) (certPEM, keyPEM string, err error) {
	var issued models.IssuedCertificate
	if err := s.db.Where(
		"owner_type = ? AND owner_id = ? AND revoked = false AND renewed_to_id IS NULL",
		"worker", workerID,
	).Order("created_at DESC").First(&issued).Error; err != nil {
		return "", "", fmt.Errorf("ca: find worker cert: %w", err)
	}
	certPEM, err = crypto.DecryptString(s.encryptionKey, issued.CertPEM)
	if err != nil {
		return "", "", fmt.Errorf("ca: decrypt cert: %w", err)
	}
	keyPEM, err = crypto.DecryptString(s.encryptionKey, issued.KeyPEM)
	if err != nil {
		return "", "", fmt.Errorf("ca: decrypt key: %w", err)
	}
	return certPEM, keyPEM, nil
}

func (s *Service) GetCACertPEM() (string, error) {
	var ca models.CertificateAuthority
	if err := s.db.First(&ca).Error; err != nil {
		return "", fmt.Errorf("ca: load CA record: %w", err)
	}
	certPEM, err := crypto.DecryptString(s.encryptionKey, ca.CertPEM)
	if err != nil {
		return "", fmt.Errorf("ca: decrypt CA cert: %w", err)
	}
	return certPEM, nil
}

func (s *Service) createCA() error {
	key, keyPEM, err := generateKey()
	if err != nil {
		return err
	}
	serial, err := randomSerial()
	if err != nil {
		return err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: caSubject, Organization: []string{caOrg}},
		NotBefore:             now,
		NotAfter:              now.AddDate(caValidityYears, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		return fmt.Errorf("ca: create certificate: %w", err)
	}
	certPEM := pemEncodeCert(certDER)
	encCert, err := crypto.EncryptString(s.encryptionKey, certPEM)
	if err != nil {
		return fmt.Errorf("ca: encrypt cert: %w", err)
	}
	encKey, err := crypto.EncryptString(s.encryptionKey, keyPEM)
	if err != nil {
		return fmt.Errorf("ca: encrypt key: %w", err)
	}
	return s.db.Create(
		&models.CertificateAuthority{
			CertPEM:   encCert,
			KeyPEM:    encKey,
			Subject:   caSubject,
			NotBefore: template.NotBefore,
			NotAfter:  template.NotAfter,
			Serial:    serial.String(),
		},
	).Error
}

func (s *Service) issueCert(
	ownerType, ownerID, commonName string,
	dnsNames []string,
	ipAddrs []net.IP,
) (*models.IssuedCertificate, string, string, error) {
	caCert, caKey, err := s.loadCA()
	if err != nil {
		return nil, "", "", err
	}
	key, keyPEM, err := generateKey()
	if err != nil {
		return nil, "", "", err
	}
	serial, err := randomSerial()
	if err != nil {
		return nil, "", "", err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: commonName, Organization: []string{certOrg}},
		NotBefore:    now,
		NotAfter:     now.Add(certValidityDays * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		DNSNames:     dnsNames,
		IPAddresses:  ipAddrs,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, template, caCert, key.Public(), caKey)
	if err != nil {
		return nil, "", "", fmt.Errorf("ca: sign certificate: %w", err)
	}
	certPEM := pemEncodeCert(certDER)
	encCert, err := crypto.EncryptString(s.encryptionKey, certPEM)
	if err != nil {
		return nil, "", "", fmt.Errorf("ca: encrypt issued cert: %w", err)
	}
	encKey, err := crypto.EncryptString(s.encryptionKey, keyPEM)
	if err != nil {
		return nil, "", "", fmt.Errorf("ca: encrypt issued key: %w", err)
	}
	issued := &models.IssuedCertificate{
		OwnerType: ownerType,
		OwnerID:   ownerID,
		CertPEM:   encCert,
		KeyPEM:    encKey,
		Subject:   commonName,
		NotBefore: template.NotBefore,
		NotAfter:  template.NotAfter,
		Serial:    serial.String(),
	}
	if err := s.db.Create(issued).Error; err != nil {
		return nil, "", "", fmt.Errorf("ca: save issued cert: %w", err)
	}
	return issued, certPEM, keyPEM, nil
}

func (s *Service) loadCA() (*x509.Certificate, stdcrypto.Signer, error) {
	var record models.CertificateAuthority
	if err := s.db.First(&record).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, fmt.Errorf("ca: no CA found — call Init() first")
		}
		return nil, nil, fmt.Errorf("ca: load CA record: %w", err)
	}
	certPEM, err := crypto.DecryptString(s.encryptionKey, record.CertPEM)
	if err != nil {
		return nil, nil, fmt.Errorf("ca: decrypt CA cert: %w", err)
	}
	keyPEM, err := crypto.DecryptString(s.encryptionKey, record.KeyPEM)
	if err != nil {
		return nil, nil, fmt.Errorf("ca: decrypt CA key: %w", err)
	}
	cert, err := parseCertPEM(certPEM)
	if err != nil {
		return nil, nil, err
	}
	key, err := parseKeyPEM(keyPEM)
	if err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func pemEncodeCert(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func parseCertPEM(pemStr string) (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, fmt.Errorf("ca: failed to decode cert PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("ca: parse certificate: %w", err)
	}
	return cert, nil
}

func randomSerial() (*big.Int, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, fmt.Errorf("ca: generate serial: %w", err)
	}
	return serial, nil
}
