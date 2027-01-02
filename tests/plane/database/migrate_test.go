package database_test

import (
	"context"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/codifystudios/tidefly/internal/plane/infra/database"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

func connect(t *testing.T, dsn string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

// empty gives a database of its own, dropped after the test.
func empty(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	name := "tidefly_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	server := connect(t, dsn)
	exec(t, server, "CREATE DATABASE "+name)
	t.Cleanup(func() { server.Exec("DROP DATABASE " + name + " WITH (FORCE)") })
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return connect(t, u.String())
}

func exec(t *testing.T, db *gorm.DB, statement string, args ...any) {
	t.Helper()
	if err := db.Exec(statement, args...).Error; err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

func migrate(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
}

// schema describes columns, indexes and constraints, apart from those of goose.
func schema(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var lines []string
	err := db.Raw(`
		SELECT concat_ws(' ', table_name, column_name, data_type, character_maximum_length,
		       numeric_precision, is_nullable, column_default)
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name <> 'goose_db_version'
		UNION ALL
		SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename <> 'goose_db_version'
		UNION ALL
		SELECT concat_ws(' ', conrelid::regclass, conname, pg_get_constraintdef(oid))
		FROM pg_constraint WHERE connamespace = 'public'::regnamespace AND contype = 'f'
		ORDER BY 1`).Scan(&lines).Error
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

func same(t *testing.T, want, got []string) {
	t.Helper()
	for _, line := range want {
		if !slices.Contains(got, line) {
			t.Errorf("missing: %s", line)
		}
	}
	for _, line := range got {
		if !slices.Contains(want, line) {
			t.Errorf("too much: %s", line)
		}
	}
}

// A field added to a model needs a migration.
func TestMigrationsMatchTheModels(t *testing.T) {
	migrated, modeled := empty(t), empty(t)
	migrate(t, migrated)
	if err := modeled.AutoMigrate(models.All()...); err != nil {
		t.Fatal(err)
	}
	same(t, schema(t, modeled), schema(t, migrated))
	migrate(t, migrated)
	same(t, schema(t, modeled), schema(t, migrated))
}

// A database of an earlier build, with its data, comes to the same schema.
func TestEarlierDatabasesUpgrade(t *testing.T) {
	fresh, old := empty(t), empty(t)
	migrate(t, fresh)
	if err := old.AutoMigrate(models.All()...); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		// What earlier builds had and had not.
		`ALTER TABLE services DROP COLUMN worker_ports, DROP COLUMN active_slot, ADD COLUMN assigned_port integer`,
		`ALTER TABLE worker_registration_tokens DROP COLUMN token_hash, ADD COLUMN token varchar(128) NOT NULL`,
		`CREATE TABLE container_meta (id text)`,
		`DROP TABLE volume_owners, domain_owners, loaded_images, project_secrets, project_secret_versions`,
		`DROP TABLE database_ports`,
		`ALTER TABLE services DROP COLUMN secret_versions`,
		`ALTER TABLE services DROP COLUMN placed`,
		`ALTER TABLE worker_nodes DROP COLUMN update_target, DROP COLUMN update_started_at, DROP COLUMN update_error`,
		`ALTER TABLE projects DROP COLUMN worker_id`,
		`INSERT INTO projects (id, name, network_name) VALUES ('p1', 'p1', 'p1'), ('p4', 'p4', 'p4'), ('p5', 'p5', 'p5')`,
		`INSERT INTO worker_registration_tokens (token, expires_at, created_by_user_id)
		 VALUES ('tfy_reg_old', now() + interval '1 hour', 'u')`,
		`INSERT INTO refresh_tokens VALUES ('former', 'u', now() + interval '1 day'),
		 ('tfy_s2_today', 'u', now() + interval '1 day')`,
		`INSERT INTO services (id, name, project_id, manifest_json, created_at) VALUES
		 (gen_random_uuid(), 'first', 'p1', '{"spec":{"container":{"volumes":[{"name":"data"}]}}}', now() - interval '1 day'),
		 (gen_random_uuid(), 'second', 'p2', '{"spec":{"container":{"volumes":[{"name":"data"}]}}}', now()),
		 (gen_random_uuid(), 'broken', 'p3', 'not json', now()),
		 (gen_random_uuid(), 'plain', 'p4', '{"spec":{"container":{}}}', now())`,
		`UPDATE services SET worker_id = 'w1' WHERE name = 'plain'`,
	} {
		exec(t, old, statement)
	}

	migrate(t, old)
	same(t, schema(t, fresh), schema(t, old))

	var token, sessions, owner string
	old.Raw(`SELECT token_hash FROM worker_registration_tokens`).Scan(&token)
	old.Raw(`SELECT string_agg(token, ',') FROM refresh_tokens`).Scan(&sessions)
	old.Raw(`SELECT string_agg(name || '=' || project_id, ',') FROM volume_owners`).Scan(&owner)
	var want string
	old.Raw(`SELECT encode(sha256('tfy_reg_old'), 'hex')`).Scan(&want)
	if token != want || sessions != "tfy_s2_today" || owner != "data=p1" {
		t.Errorf("token = %q, sessions = %q, owners = %q", token, sessions, owner)
	}
	var servers string
	old.Raw(`SELECT string_agg(id || ':' || coalesce(worker_id, '-'), ',' ORDER BY id) FROM projects`).Scan(&servers)
	if servers != "p1:,p4:w1,p5:-" {
		t.Errorf("servers of the projects = %q", servers)
	}
}

// After a rolled back update the older plane starts on the newer database.
func TestANewerDatabaseIsNoError(t *testing.T) {
	db := empty(t)
	migrate(t, db)
	exec(t, db, `INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, true)`)
	migrate(t, db)
}
