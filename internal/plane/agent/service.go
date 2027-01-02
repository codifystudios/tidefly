package agent

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/workerlink"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/renewal"
)

var (
	ErrWorkerNotFound   = errors.New("worker not found")
	ErrWorkerExists     = errors.New("worker already registered")
	ErrWorkerNotRevoked = errors.New("worker is not revoked")
	ErrInvalidToken     = errors.New("invalid registration token")
	ErrCertIssueFailed  = errors.New("failed to issue certificate")
)

type WorkerRegisterInput struct {
	Token        string
	WorkerID     string
	Name         string
	Description  string
	AgentVersion string
	OS           string
	Arch         string
	RuntimeType  string
}

type CertBundle struct {
	CertPEM   string
	KeyPEM    string
	CACertPEM string
	ExpiresAt time.Time
}

type Service struct {
	store     *Store
	caService *ca.Service
}

func NewService(store *Store, caService *ca.Service) *Service {
	return &Service{store: store, caService: caService}
}

func (s *Service) Register(input WorkerRegisterInput) (*models.WorkerNode, *CertBundle, error) {
	// A server that was removed for good comes back as a new worker: under its
	// old ID the certificates revoked back then would be accepted again.
	if s.store.Removed(input.WorkerID) {
		input.WorkerID = uuid.NewString()
	}
	existing, err := s.reEnrollable(input.WorkerID)
	if err != nil {
		return nil, nil, err
	}

	token, err := s.caService.ConsumeRegistrationToken(input.Token, input.WorkerID)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	bundle, err := s.issueCert(input.WorkerID)
	if err != nil {
		return nil, nil, err
	}

	worker := &models.WorkerNode{
		ID:                 input.WorkerID,
		Name:               input.Name,
		Description:        input.Description,
		Status:             models.WorkerStatusPending,
		AgentVersion:       input.AgentVersion,
		OS:                 input.OS,
		Arch:               input.Arch,
		RuntimeType:        input.RuntimeType,
		RegisteredByUserID: token.CreatedByUserID,
	}
	save := s.store.Create
	if existing != nil {
		worker.CreatedAt = existing.CreatedAt
		save = s.store.Save
	}
	if err := save(worker); err != nil {
		return nil, nil, err
	}

	return worker, bundle, nil
}

// reEnrollable returns the worker registering again, or nil for a new one.
// A known worker is refused while it is revoked or its certificate works.
func (s *Service) reEnrollable(workerID string) (*models.WorkerNode, error) {
	worker, ok := s.store.Find(workerID)
	if !ok {
		return nil, nil
	}
	valid, err := s.caService.HasValidCert(workerID)
	if err != nil {
		return nil, err
	}
	if valid || worker.Status == models.WorkerStatusRevoked {
		return nil, ErrWorkerExists
	}
	return worker, nil
}

// RenewCert issues a new certificate to a worker that signed the request with
// its current key.
func (s *Service) RenewCert(workerID string, unixTime int64, signature []byte) (*CertBundle, error) {
	if age := time.Since(time.Unix(unixTime, 0)); age > renewal.MaxSkew || age < -renewal.MaxSkew {
		return nil, ca.ErrBadProof
	}
	if _, err := s.store.FindActive(workerID); err != nil {
		return nil, ErrWorkerNotFound
	}
	if err := s.caService.VerifyWorkerSignature(workerID, renewal.Message(workerID, unixTime), signature); err != nil {
		return nil, err
	}
	return s.issueCert(workerID)
}

func (s *Service) CreateToken(userID, label string) (*models.WorkerRegistrationToken, error) {
	return s.caService.CreateRegistrationToken(userID, label)
}

func (s *Service) ListTokens(userID string) ([]models.WorkerRegistrationToken, error) {
	return s.caService.ListRegistrationTokens(userID)
}

func (s *Service) List() ([]models.WorkerNode, error) {
	return s.store.List()
}

func (s *Service) Revoke(workerID, byUserID string) error {
	if err := s.caService.RevokeWorkerCert(workerID, byUserID); err != nil {
		return fmt.Errorf("revoke cert: %w", err)
	}
	return s.store.Revoke(workerID)
}

func (s *Service) Delete(workerID string) (*models.WorkerNode, error) {
	worker, err := s.store.FindRevoked(workerID)
	if err != nil {
		return nil, ErrWorkerNotRevoked
	}
	if err := s.store.Delete(worker); err != nil {
		return nil, err
	}
	return worker, nil
}

// ── internal ──────────────────────────────────────────────────────────────────

func (s *Service) issueCert(workerID string) (*CertBundle, error) {
	issued, certPEM, keyPEM, err := s.caService.IssueWorkerCert(workerID, workerlink.CertName(workerID))
	if err != nil {
		return nil, ErrCertIssueFailed
	}
	caCertPEM, err := s.caService.GetCACertPEM()
	if err != nil {
		return nil, ErrCertIssueFailed
	}
	return &CertBundle{
		CertPEM:   certPEM,
		KeyPEM:    keyPEM,
		CACertPEM: caCertPEM,
		ExpiresAt: issued.NotAfter,
	}, nil
}

// Worker returns one registered server.
func (s *Service) Worker(id string) (*models.WorkerNode, error) {
	var w models.WorkerNode
	if err := s.store.db.First(&w, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &w, nil
}

// NoteUpdate records how an update of an agent stands.
func (s *Service) NoteUpdate(id string, columns map[string]any) error {
	return s.store.db.Model(&models.WorkerNode{}).Where("id = ?", id).Updates(columns).Error
}

// FailUpdate ends the update to target, unless the agent settled it already.
func (s *Service) FailUpdate(id, target, message string) error {
	return s.store.db.Model(&models.WorkerNode{}).Where("id = ? AND update_target = ?", id, target).
		Updates(map[string]any{colUpdateTarget: "", colUpdateError: message}).Error
}
