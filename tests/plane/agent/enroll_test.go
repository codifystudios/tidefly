package agent_test

import (
	"context"
	"crypto"
	"crypto/tls"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/agent"
	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/renewal"
)

var testDB *gorm.DB

func setup(t *testing.T) (*agent.Service, *ca.Service) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"issued_certificates", "certificate_authorities"} {
		if err := db.Exec("DELETE FROM " + table).Error; err != nil {
			t.Fatal(err)
		}
	}
	testDB = db
	certs := ca.New(db, make([]byte, 32))
	if err := certs.Init(); err != nil {
		t.Fatal(err)
	}
	return agent.NewService(agent.NewStore(db), certs), certs
}

func register(t *testing.T, svc *agent.Service, certs *ca.Service, id string) (*agent.CertBundle, error) {
	t.Helper()
	token, err := certs.CreateRegistrationToken(uuid.NewString(), "test")
	if err != nil {
		t.Fatal(err)
	}
	_, bundle, err := svc.Register(agent.WorkerRegisterInput{Token: token.Token, WorkerID: id, Name: "w"})
	return bundle, err
}

func TestReEnrollment(t *testing.T) {
	svc, certs := setup(t)
	id := uuid.NewString()
	if _, err := register(t, svc, certs, id); err != nil {
		t.Fatal(err)
	}
	if _, err := register(t, svc, certs, id); !errors.Is(err, agent.ErrWorkerExists) {
		t.Fatalf("working certificate: error = %v, want ErrWorkerExists", err)
	}

	// As after the CA was replaced: certificates gone, worker still known.
	if err := certs.RevokeWorkerCert(id, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := register(t, svc, certs, id); err != nil {
		t.Fatalf("re-enrollment refused: %v", err)
	}

	if err := svc.Revoke(id, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := register(t, svc, certs, id); !errors.Is(err, agent.ErrWorkerExists) {
		t.Fatalf("revoked worker: error = %v, want ErrWorkerExists", err)
	}
}

// A server that was removed for good can be added again, as another worker: its
// old certificate stays refused.
func TestRemovedServerComesBackAsNewWorker(t *testing.T) {
	svc, certs := setup(t)
	id := uuid.NewString()
	if _, err := register(t, svc, certs, id); err != nil {
		t.Fatal(err)
	}
	if err := svc.Revoke(id, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Delete(id); err != nil {
		t.Fatal(err)
	}
	token, err := certs.CreateRegistrationToken(uuid.NewString(), "test")
	if err != nil {
		t.Fatal(err)
	}
	worker, _, err := svc.Register(agent.WorkerRegisterInput{Token: token.Token, WorkerID: id, Name: "w"})
	if err != nil {
		t.Fatalf("refused after removal: %v", err)
	}
	if worker.ID == id {
		t.Error("the removed ID is in use again")
	}
}

func TestRenewCertRejectsOldProof(t *testing.T) {
	svc, certs := setup(t)
	id := uuid.NewString()
	bundle, err := register(t, svc, certs, id)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair([]byte(bundle.CertPEM), []byte(bundle.KeyPEM))
	if err != nil {
		t.Fatal(err)
	}
	for age, accepted := range map[time.Duration]bool{0: true, time.Hour: false, -time.Hour: false} {
		at := time.Now().Add(-age).Unix()
		sig, err := cert.PrivateKey.(crypto.Signer).Sign(nil, renewal.Message(id, at), crypto.Hash(0))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.RenewCert(id, at, sig); (err == nil) != accepted {
			t.Errorf("age %s: error = %v, accepted should be %v", age, err, accepted)
		}
	}
}

func TestExpiredAgentRegistersAgain(t *testing.T) {
	svc, certs := setup(t)
	id := uuid.NewString()
	if _, err := register(t, svc, certs, id); err != nil {
		t.Fatal(err)
	}
	if err := testDB.Exec("UPDATE issued_certificates SET not_after = now() - interval '1 day' WHERE owner_id = ?",
		id).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := register(t, svc, certs, id); err != nil {
		t.Fatalf("expired worker refused: %v", err)
	}
}
