package dbaccess

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// databaseCert returns the certificate the database shows, asked for inside its
// container: nobody on a network can answer in its place there.
func databaseCert(ctx context.Context, rt runtime.Runtime, container string, port int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := rt.Output(ctx, container, []string{"sh", "-c", fmt.Sprintf(
		"timeout 10 openssl s_client -starttls mysql -connect 127.0.0.1:%d </dev/null 2>/dev/null", port)})
	// s_client may end with an error after it printed the certificate.
	if block, _ := pem.Decode(out); block != nil && block.Type == "CERTIFICATE" {
		return string(pem.EncodeToMemory(block)), nil
	}
	if err == nil {
		err = errors.New("it shows none")
	}
	return "", err
}

// refreshCert reads the certificate of the database when none is known or the
// gateway saw another one.
func (m *Manager) refreshCert(
	ctx context.Context, rt runtime.Runtime, w wanted, row *models.DatabasePort, containers []runtime.Container,
) error {
	if row.Cert != "" && m.reported(w.svc.ID.String()) != manifest.AccessUntrusted {
		return nil
	}
	db, ok := database(&w.svc, containers)
	if !ok {
		return errors.New("the database does not run")
	}
	cert, err := databaseCert(ctx, rt, db.ID, w.expose.Port)
	if err != nil {
		return err
	}
	row.Cert = cert
	return m.db.WithContext(ctx).Model(row).Update("cert", cert).Error
}
