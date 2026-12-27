package jobs_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/google/uuid"
)

type reverse struct{}

func (reverse) ResolveSecret(s string) (string, error) { return "plain-" + s, nil }

func TestGitToken(t *testing.T) {
	db := open(t)
	in := models.GitIntegration{
		ID: uuid.NewString(), UserID: uuid.NewString(), Name: "n", Provider: "github",
		AuthType: "token", SecretEncrypted: "enc",
	}
	create(t, db, &in)

	if got, err := jobs.GitToken(db, reverse{}, in.ID); err != nil || got != "plain-enc" {
		t.Errorf("GitToken() = %q, %v", got, err)
	}
	if got, err := jobs.GitToken(db, reverse{}, ""); err != nil || got != "" {
		t.Errorf("GitToken(\"\") = %q, %v", got, err)
	}
	if _, err := jobs.GitToken(db, reverse{}, uuid.NewString()); err == nil {
		t.Error("GitToken() of a missing integration succeeded")
	}
}

func TestGitSource(t *testing.T) {
	labels := map[string]string{
		"tidefly.git-url":         "https://example.com/r.git",
		"tidefly.git-branch":      "dev",
		"tidefly.dockerfile-path": "Dockerfile",
	}
	src, ok := jobs.GitSource(labels, "localhost/tidefly/x:latest")
	if !ok || src.Branch != "dev" || src.Tag != "localhost/tidefly/x:latest" || !src.IsGit {
		t.Errorf("GitSource() = %+v, %v", src, ok)
	}
	if _, ok := jobs.GitSource(map[string]string{"tidefly.source": "image"}, "nginx"); ok {
		t.Error("an image service has no Git source")
	}
}

func TestJobArgsCarryNoCredentials(t *testing.T) {
	for _, args := range []any{jobs.DeployArgs{}, jobs.RedeployArgs{}} {
		data, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "token") {
			t.Errorf("%T: %s", args, data)
		}
	}
}
