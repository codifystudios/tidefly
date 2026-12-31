package log_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	planelog "github.com/codifystudios/tidefly/internal/plane/log"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func TestAuditLogFilters(t *testing.T) {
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

	user := uuid.NewString()
	for _, success := range []bool{true, true, false} {
		if err := db.Create(&models.AuditLog{UserID: user, Success: success}).Error; err != nil {
			t.Fatal(err)
		}
	}

	_, api := humatest.New(t)
	planelog.NewHandler(db).RegisterRoutes(
		api, chi.NewRouter(), nil, huma.Middlewares{},
		func(next http.Handler) http.Handler { return next },
	)

	tests := []struct {
		query       string
		rows, inAll int
	}{
		{"", 3, 3},
		{"&success=true", 2, 2},
		{"&success=false", 1, 1},
		{"&success=true&limit=1", 1, 2},
	}
	for _, tt := range tests {
		res := api.Get("/api/v1/logs/audit?user_id=" + user + tt.query)
		var body struct {
			Logs  []models.AuditLog `json:"logs"`
			Total int               `json:"total"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Logs) != tt.rows || body.Total != tt.inAll {
			t.Errorf("%q: %d rows of %d, want %d of %d", tt.query, len(body.Logs), body.Total, tt.rows, tt.inAll)
		}
	}
}
