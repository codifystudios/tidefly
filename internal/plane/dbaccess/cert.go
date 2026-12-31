package dbaccess

import (
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"time"
)

var errNoCertificate = errors.New("no certificate yet")

// certificate returns the certificate and key Traefik got for the domain. It
// reads nothing else: the file holds the keys of every domain.
func certificate(file, domain string) (cert, key string, err error) {
	data, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		return "", "", errNoCertificate
	}
	var resolvers map[string]struct {
		Certificates []struct {
			Domain struct {
				Main string `json:"main"`
			} `json:"domain"`
			Certificate string `json:"certificate"`
			Key         string `json:"key"`
		} `json:"Certificates"`
	}
	// Traefik may be writing it just now.
	if len(data) == 0 || json.Unmarshal(data, &resolvers) != nil {
		return "", "", errNoCertificate
	}
	for _, r := range resolvers {
		for _, c := range r.Certificates {
			if c.Domain.Main != domain {
				continue
			}
			chain, certErr := base64.StdEncoding.DecodeString(c.Certificate)
			private, keyErr := base64.StdEncoding.DecodeString(c.Key)
			if certErr != nil || keyErr != nil || expired(chain) {
				continue
			}
			return string(chain), string(private), nil
		}
	}
	return "", "", errNoCertificate
}

func expired(chain []byte) bool {
	block, _ := pem.Decode(chain)
	if block == nil {
		return true
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	return err != nil || time.Now().After(leaf.NotAfter)
}
