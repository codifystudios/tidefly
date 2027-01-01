package ca

import (
	"crypto/tls"
	"fmt"
	"sync"
	"time"
)

// PlaneCertificate returns a tls.Config.GetCertificate function that issues the
// certificate of the plane and replaces it before it expires.
func (s *Service) PlaneCertificate(dnsNames []string) func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	var (
		mu      sync.Mutex
		current *tls.Certificate
	)
	return func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		mu.Lock()
		defer mu.Unlock()
		if current != nil && time.Until(current.Leaf.NotAfter) > renewBeforeDays*24*time.Hour {
			return current, nil
		}
		_, certPEM, keyPEM, err := s.IssuePlaneCert(dnsNames)
		if err != nil {
			return nil, fmt.Errorf("issue plane cert: %w", err)
		}
		cert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
		if err != nil {
			return nil, fmt.Errorf("load plane cert: %w", err)
		}
		current = &cert
		return current, nil
	}
}

// Link is what a client of the plane shows a worker, and the authority it
// expects the worker to be of.
type Link struct {
	CertPEM, KeyPEM, CAPEM string
}

// IngressLink returns a function that gives the Link of Traefik and replaces its
// certificate before it expires.
func (s *Service) IngressLink(name string) func() (Link, error) {
	return s.ClientLink("ingress", "ingress", name)
}

// ClientLink is IngressLink for any client, under the certificate name.
func (s *Service) ClientLink(ownerType, ownerID, name string) func() (Link, error) {
	var (
		mu      sync.Mutex
		current Link
		expires time.Time
	)
	return func() (Link, error) {
		mu.Lock()
		defer mu.Unlock()
		if time.Until(expires) > renewBeforeDays*24*time.Hour {
			return current, nil
		}
		issued, certPEM, keyPEM, err := s.issueCert(ownerType, ownerID, name, nil, nil)
		if err != nil {
			return Link{}, fmt.Errorf("issue %s cert: %w", ownerType, err)
		}
		caPEM, err := s.GetCACertPEM()
		if err != nil {
			return Link{}, err
		}
		current, expires = Link{CertPEM: certPEM, KeyPEM: keyPEM, CAPEM: caPEM}, issued.NotAfter
		return current, nil
	}
}
