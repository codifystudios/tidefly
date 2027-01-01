package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/agent"
	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/platform/ca"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
)

func openRegisterServer(t *testing.T) (http.Handler, *ca.Service, *gorm.DB) {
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
	certs := ca.New(db, make([]byte, 32))
	if err := certs.Init(); err != nil {
		t.Fatal(err)
	}
	log, err := logger.New(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := agent.NewHandler(db, certs, nil, eventbus.New(), log)
	r := chi.NewRouter()
	api := humachi.New(r, huma.DefaultConfig("test", "1"))
	api.UseMiddleware(middleware.InjectHumaContext())
	none := huma.Middlewares{}
	sse := func(next http.Handler) http.Handler { return next }
	h.RegisterRoutes(api, r, none, none, sse)
	return r, certs, db
}

func postRegister(t *testing.T, r http.Handler, token, workerID string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"token":     token,
		"worker_id": workerID,
		"name":      "worker",
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/agent/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestRegisterHTTPRejectsBadTokensAndDuplicates(t *testing.T) {
	r, certs, _ := openRegisterServer(t)
	workerID := uuid.NewString()
	if got := postRegister(t, r, "not-a-token", workerID); got.Code != http.StatusUnauthorized {
		t.Errorf("invalid token: status = %d, want 401", got.Code)
	}

	tok, err := certs.CreateRegistrationToken(uuid.NewString(), "test")
	if err != nil {
		t.Fatal(err)
	}
	got := postRegister(t, r, tok.Token, workerID)
	if got.Code != http.StatusOK {
		t.Fatalf("valid register: status = %d, body = %s", got.Code, got.Body.String())
	}
	var out struct {
		WorkerID  string `json:"worker_id"`
		CertPEM   string `json:"cert_pem"`
		KeyPEM    string `json:"key_pem"`
		CACertPEM string `json:"ca_cert_pem"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.WorkerID != workerID || out.CertPEM == "" || out.KeyPEM == "" || out.CACertPEM == "" || out.ExpiresAt == "" {
		t.Fatalf("incomplete registration output: %+v", out)
	}

	// The token is single-use, and the worker cannot register again while its cert is valid.
	second, err := certs.CreateRegistrationToken(uuid.NewString(), "test")
	if err != nil {
		t.Fatal(err)
	}
	if got := postRegister(t, r, tok.Token, uuid.NewString()); got.Code != http.StatusUnauthorized {
		t.Errorf("reused token: status = %d, want 401", got.Code)
	}
	if got := postRegister(t, r, second.Token, workerID); got.Code != http.StatusConflict {
		t.Errorf("duplicate worker: status = %d, want 409", got.Code)
	}
}
