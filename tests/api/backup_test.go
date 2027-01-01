package api_test

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/codifystudios/tidefly/tests/testkit"
)

// unchunk reads an upload, which arrives in signed blocks without TLS.
func unchunk(r *http.Request) []byte {
	if !strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
		body, _ := io.ReadAll(r.Body)
		return body
	}
	var out []byte
	in := bufio.NewReader(r.Body)
	for {
		head, err := in.ReadString('\n')
		size, _, _ := strings.Cut(strings.TrimSpace(head), ";")
		n, parse := strconv.ParseInt(size, 16, 32)
		if err != nil || parse != nil || n == 0 {
			return out
		}
		block := make([]byte, n+2)
		if _, err := io.ReadFull(in, block); err != nil {
			return out
		}
		out = append(out, block[:n]...)
	}
}

// bucket is an S3 endpoint that keeps what is put into it.
func bucket(t *testing.T) (endpoint string) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodPut:
			objects[r.URL.Path] = unchunk(r)
			w.Header().Set("ETag", `"1"`)
		case strings.Trim(r.URL.Path, "/") == "saves":
		case objects[r.URL.Path] != nil:
			w.Header().Set("ETag", `"1"`)
			w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
			w.Header().Set("Content-Length", strconv.Itoa(len(objects[r.URL.Path])))
			if r.Method != http.MethodHead {
				_, _ = w.Write(objects[r.URL.Path])
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://")
}

// postgresTools puts a pg_dump and a pg_restore before the ones of the machine
// and returns where the restored data ends up.
func postgresTools(t *testing.T) (restored string) {
	dir := t.TempDir()
	restored = filepath.Join(dir, "restored")
	for name, script := range map[string]string{
		"pg_dump":    "#!/bin/sh\n[ \"$PGPASSWORD\" = right ] || { echo denied >&2; exit 1; }\necho rows\n",
		"pg_restore": "#!/bin/sh\ncat > '" + restored + "'\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return restored
}

func TestBackups(t *testing.T) {
	restored := postgresTools(t)
	p := testkit.Start(t)
	db := map[string]any{"db_name": "app", "db_user": "app", "db_password": "right"}

	p.Client.Do(http.MethodPost, "/backups/postgres", db).Want(http.StatusInternalServerError)
	config := map[string]any{
		"endpoint": bucket(t), "bucket": "saves", "access_key": "key-id", "secret_key": "very-secret",
		"use_ssl": false, "path_style": true,
	}
	p.Client.Do(http.MethodPut, "/backups/config", config).Want(http.StatusOK)
	got := string(p.Client.Do(http.MethodGet, "/backups/config", nil).Want(http.StatusOK).Body)
	if !strings.Contains(got, `"configured":true`) || strings.Contains(got, "very-secret") {
		t.Errorf("config: %s", got)
	}
	test := p.Client.Do(http.MethodPost, "/backups/config/test", nil).Want(http.StatusOK)
	if !strings.Contains(string(test.Body), `"ok":true`) {
		t.Fatalf("test connection: %s", test.Body)
	}

	var record struct {
		ID     int    `json:"id"`
		Status string `json:"status"`
	}
	p.Client.Do(http.MethodPost, "/backups/postgres", db).Want(http.StatusCreated).Into(&record)
	if record.Status != "completed" {
		t.Fatalf("backup = %+v", record)
	}
	path := "/backups/" + strconv.Itoa(record.ID)
	link := p.Client.Do(http.MethodGet, path+"/download", nil).Want(http.StatusOK)
	if !strings.Contains(string(link.Body), "/saves/") {
		t.Errorf("download: %s", link.Body)
	}
	p.Client.Do(http.MethodPost, path+"/restore", db).Want(http.StatusOK)
	if data, err := os.ReadFile(restored); err != nil || string(data) != "rows\n" {
		t.Errorf("restored %q, %v", data, err)
	}
	p.Client.Do(http.MethodPost, "/backups/999/restore", db).Want(http.StatusInternalServerError)

	db["db_password"] = "wrong"
	p.Client.Do(http.MethodPost, "/backups/postgres", db).Want(http.StatusInternalServerError)
	list := string(p.Client.Do(http.MethodGet, "/backups", nil).Want(http.StatusOK).Body)
	if !strings.Contains(list, "failed") || !strings.Contains(list, "completed") {
		t.Errorf("backups: %s", list)
	}
}
