package api_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/tests/testkit"
)

// dumper puts a pg_dump on the path that runs the script instead.
func dumper(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pg_dump"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestDownloadAPostgresBackup(t *testing.T) {
	p := testkit.Start(t)
	const path = "/backups/postgres/download"
	body := map[string]any{"db_name": "shop", "db_user": "shop", "db_password": "s3cret"}
	p.Client.Anonymous().Do(http.MethodPost, path, body).Want(http.StatusUnauthorized)
	p.Client.Member("member@example.com").Do(http.MethodPost, path, body).Want(http.StatusForbidden)
	p.Client.Do(http.MethodPost, path, map[string]any{"db_name": "shop"}).Want(http.StatusBadRequest)

	// The password goes through the environment, not the command line.
	dumper(t, `echo "$PGPASSWORD|$*"`)
	got := string(p.Client.Do(http.MethodPost, path, body).Want(http.StatusOK).Body)
	if !strings.HasPrefix(got, "s3cret|-h localhost -p 5432 -U shop -d shop ") || strings.Count(got, "s3cret") != 1 {
		t.Errorf("pg_dump got %q", got)
	}

	dumper(t, `printf 'no "shop"\nhere\n' >&2; exit 1`)
	var failed struct {
		Message string `json:"message"`
	}
	p.Client.Do(http.MethodPost, path, body).Want(http.StatusInternalServerError).Into(&failed)
	if !strings.Contains(failed.Message, `no "shop"`) {
		t.Errorf("message: %q", failed.Message)
	}
}
