package auth_test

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

	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
)

const secret = "0123456789012345678901234567890123"

func open(t *testing.T) *gorm.DB {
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
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	// Each test gets an empty snapshot of the tables it uses, rolled back at
	// the end so it neither depends on nor disturbs other packages sharing
	// the CI database.
	tx := db.WithContext(t.Context()).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	for _, table := range []string{"users", "refresh_tokens"} {
		if err := tx.Exec("DELETE FROM " + table).Error; err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

// newServer builds only the auth routes, so the tests cover sign-in and
// sessions without pulling in a container runtime.
func newServer(t *testing.T, db *gorm.DB) (http.Handler, *auth.JWTService, *auth.TokenStore) {
	t.Helper()
	log, err := logger.New(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	jwtSvc := auth.NewJWTService(secret)
	tokens := auth.NewTokenStore(db)
	r := chi.NewRouter()
	api := humachi.New(r, huma.DefaultConfig("test", "1"))
	api.UseMiddleware(middleware.InjectHumaContext())
	h := auth.NewHandler(db, jwtSvc, tokens, log, "")
	validate := func(token string) (*middleware.SessionUser, error) {
		claims, err := jwtSvc.ValidateAccessToken(token)
		if err != nil {
			return nil, err
		}
		return &middleware.SessionUser{UserID: claims.UserID, Email: claims.Email, Role: claims.Role}, nil
	}
	h.RegisterRoutes(api, huma.Middlewares{middleware.RequireAuthHuma(api, validate)})
	return r, jwtSvc, tokens
}

func call(t *testing.T, r http.Handler, method, path, body string, token string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == "" {
		reader = bytes.NewReader([]byte(`{}`))
	} else {
		reader = bytes.NewReader([]byte(body))
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func refreshCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.RefreshCookieName() && c.Value != "" {
			return c
		}
	}
	t.Fatalf("no refresh cookie in Set-Cookie: %v", rec.Header().Values("Set-Cookie"))
	return nil
}

func createUser(t *testing.T, db *gorm.DB, active bool, role models.UserRole) models.User {
	t.Helper()
	hash, err := auth.HashPassword("correct-password")
	if err != nil {
		t.Fatal(err)
	}
	u := models.User{
		Email:    uuid.NewString() + "@example.com",
		Name:     "test",
		Password: hash,
		Role:     role,
	}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	if !active {
		if err := db.Model(&u).Update("active", false).Error; err != nil {
			t.Fatal(err)
		}
	}
	return u
}

func TestRegisterOnlyFirstUserAndLogin(t *testing.T) {
	db := open(t)
	r, jwtSvc, _ := newServer(t, db)
	email := uuid.NewString() + "@example.com"

	rec := call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Admin","email":"`+email+`","password":"correct-password"}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("first register: status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	claims, err := jwtSvc.ValidateAccessToken(out.AccessToken)
	if err != nil || claims.Email != email || claims.Role != string(models.RoleAdmin) {
		t.Fatalf("access token claims = %+v, err = %v", claims, err)
	}

	// A second account must be rejected even with a fresh email.
	rec = call(t, r, http.MethodPost, "/api/v1/auth/register",
		`{"name":"Other","email":"`+uuid.NewString()+`@example.com","password":"correct-password"}`, "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("second register: status = %d, want 403", rec.Code)
	}

	// Wrong password, unknown email and inactive account all return 401.
	inactive := createUser(t, db, false, models.RoleMember)
	for _, body := range []string{
		`{"email":"` + email + `","password":"wrong-password"}`,
		`{"email":"nobody@example.com","password":"correct-password"}`,
		`{"email":"` + inactive.Email + `","password":"correct-password"}`,
	} {
		rec = call(t, r, http.MethodPost, "/api/v1/auth/login", body, "")
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("login %s: status = %d, want 401", body, rec.Code)
		}
	}

	rec = call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"email":"`+email+`","password":"correct-password"}`, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("valid login: status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if len(refreshCookie(t, rec).Value) == 0 {
		t.Fatal("login did not set a refresh cookie")
	}
}

func TestRefreshRotationLogoutAndLogoutAll(t *testing.T) {
	db := open(t)
	r, _, tokens := newServer(t, db)
	u := createUser(t, db, true, models.RoleAdmin)
	login := call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"email":"`+u.Email+`","password":"correct-password"}`, "")
	if login.Code != http.StatusOK {
		t.Fatalf("login: status = %d", login.Code)
	}
	first := refreshCookie(t, login)

	// Refresh rotates the token: the old one is revoked and cannot be reused.
	refreshed := call(t, r, http.MethodPost, "/api/v1/auth/refresh", "", "", first)
	if refreshed.Code != http.StatusOK {
		t.Fatalf("refresh: status = %d, body = %s", refreshed.Code, refreshed.Body.String())
	}
	second := refreshCookie(t, refreshed)
	if second.Value == first.Value {
		t.Fatal("refresh did not rotate the token")
	}
	reuse := call(t, r, http.MethodPost, "/api/v1/auth/refresh", "", "", first)
	if reuse.Code != http.StatusUnauthorized {
		t.Errorf("reused refresh token: status = %d, want 401", reuse.Code)
	}

	// A forged token with the new prefix but no stored row is rejected.
	forged := &http.Cookie{Name: auth.RefreshCookieName(), Value: "tfy_s2_forged"}
	if got := call(t, r, http.MethodPost, "/api/v1/auth/refresh", "", "", forged); got.Code != http.StatusUnauthorized {
		t.Errorf("forged refresh token: status = %d, want 401", got.Code)
	}

	// Logout revokes only the presented session.
	access, err := auth.NewJWTService(secret).GenerateAccessToken(u.ID, u.Email, string(u.Role))
	if err != nil {
		t.Fatal(err)
	}
	if got := call(t, r, http.MethodPost, "/api/v1/auth/logout", "", "", second); got.Code != http.StatusNoContent {
		t.Fatalf("logout: status = %d", got.Code)
	}
	if got := call(t, r, http.MethodPost, "/api/v1/auth/refresh", "", "", second); got.Code != http.StatusUnauthorized {
		t.Errorf("refresh after logout: status = %d, want 401", got.Code)
	}

	// A session issued before logout-all is revoked by logout-all.
	third, err := auth.GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := tokens.StoreRefreshToken(context.Background(), third, u.ID); err != nil {
		t.Fatal(err)
	}
	if got := call(t, r, http.MethodPost, "/api/v1/auth/logout-all", "", access); got.Code != http.StatusNoContent {
		t.Fatalf("logout-all: status = %d", got.Code)
	}
	if got := call(t, r, http.MethodPost, "/api/v1/auth/refresh", "", "", &http.Cookie{Name: auth.RefreshCookieName(), Value: third}); got.Code != http.StatusUnauthorized {
		t.Errorf("refresh after logout-all: status = %d, want 401", got.Code)
	}
}

func TestMeAndChangePassword(t *testing.T) {
	db := open(t)
	r, jwtSvc, tokens := newServer(t, db)
	u := createUser(t, db, true, models.RoleAdmin)
	token, err := jwtSvc.GenerateAccessToken(u.ID, u.Email, string(u.Role))
	if err != nil {
		t.Fatal(err)
	}

	if got := call(t, r, http.MethodGet, "/api/v1/auth/me", "", token); got.Code != http.StatusOK {
		t.Fatalf("me: status = %d, body = %s", got.Code, got.Body.String())
	}
	if got := call(t, r, http.MethodGet, "/api/v1/auth/me", "", ""); got.Code != http.StatusUnauthorized {
		t.Errorf("me without token: status = %d, want 401", got.Code)
	}

	// Wrong current password leaves the stored hash untouched.
	bad := call(t, r, http.MethodPost, "/api/v1/auth/change-password",
		`{"current_password":"wrong-password","new_password":"new-password"}`, token)
	if bad.Code != http.StatusUnauthorized {
		t.Errorf("change-password with wrong current: status = %d, want 401", bad.Code)
	}
	if got := call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"email":"`+u.Email+`","password":"correct-password"}`, ""); got.Code != http.StatusOK {
		t.Errorf("old password stopped working: status = %d", got.Code)
	}

	good := call(t, r, http.MethodPost, "/api/v1/auth/change-password",
		`{"current_password":"correct-password","new_password":"new-password"}`, token)
	if good.Code != http.StatusOK {
		t.Fatalf("change-password: status = %d, body = %s", good.Code, good.Body.String())
	}
	if got := call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"email":"`+u.Email+`","password":"new-password"}`, ""); got.Code != http.StatusOK {
		t.Errorf("new password login: status = %d", got.Code)
	}
	if got := call(t, r, http.MethodPost, "/api/v1/auth/login",
		`{"email":"`+u.Email+`","password":"correct-password"}`, ""); got.Code != http.StatusUnauthorized {
		t.Errorf("old password still accepted: status = %d", got.Code)
	}

	// Inactive accounts cannot refresh.
	session, err := auth.GenerateRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if err := tokens.StoreRefreshToken(context.Background(), session, u.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&models.User{}).Where("id = ?", u.ID).Update("active", false).Error; err != nil {
		t.Fatal(err)
	}
	if got := call(t, r, http.MethodPost, "/api/v1/auth/refresh", "", "", &http.Cookie{Name: auth.RefreshCookieName(), Value: session}); got.Code != http.StatusUnauthorized {
		t.Errorf("refresh inactive account: status = %d, want 401", got.Code)
	}
}
