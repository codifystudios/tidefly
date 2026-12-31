package webhook_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/webhook"
)

const signingSecret = "webhook-signing-secret"

const bitbucketPushBody = `{"push":{"changes":[{"new":{"type":"branch","name":"main","target":{"hash":"abc","message":"msg","author":{"raw":"Dev"}}}}]},
	"repository":{"links":{"clone":[{"name":"https","href":"https://example.com/repo.git"}]},"full_name":"org/repo"},
	"actor":{"display_name":"Dev"}}`

func signedRequest(t *testing.T, provider webhook.Provider, header, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/webhooks/test", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	mac := hmac.New(sha256.New, []byte(signingSecret))
	mac.Write([]byte(body))
	switch provider {
	case webhook.ProviderGitHub, webhook.ProviderGitea, webhook.ProviderGeneric:
		req.Header.Set(header, "sha256="+hex.EncodeToString(mac.Sum(nil)))
	case webhook.ProviderBitbucket:
		req.Header.Set("X-Hub-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	case webhook.ProviderGitLab:
		req.Header.Set(header, signingSecret)
	}
	return req
}

func TestVerifyAndParseSignature(t *testing.T) {
	const body = `{"ref":"refs/heads/main","after":"abc","repository":{"clone_url":"https://example.com/repo.git","full_name":"org/repo"}}`
	for _, c := range []struct {
		provider webhook.Provider
		header   string
		body     string
	}{
		{webhook.ProviderGitHub, "X-Hub-Signature-256", body},
		{webhook.ProviderGitea, "X-Hub-Signature-256", body},
		{webhook.ProviderGitLab, "X-Gitlab-Token", `{"ref":"refs/heads/main","after":"abc","repository":{"git_http_url":"https://example.com/repo.git","name":"org/repo"}}`},
		{webhook.ProviderBitbucket, "X-Hub-Signature", bitbucketPushBody},
		{webhook.ProviderGeneric, "X-Webhook-Signature", `{"ref":"refs/heads/main","after":"abc","repo":"org/repo"}`},
	} {
		p, err := webhook.VerifyAndParse(signedRequest(t, c.provider, c.header, c.body), c.provider, signingSecret)
		repo := p.RepoName
		if c.provider == webhook.ProviderGeneric {
			repo = p.RepoURL
		}
		if err != nil || p.Branch != "main" || p.Commit != "abc" || repo != "org/repo" {
			t.Errorf("%s valid: payload=%+v err=%v", c.provider, p, err)
		}
		bad := signedRequest(t, c.provider, c.header, c.body)
		bad.Header.Set(c.header, "invalid")
		if _, err := webhook.VerifyAndParse(bad, c.provider, signingSecret); err == nil {
			t.Errorf("%s invalid signature accepted", c.provider)
		}
		missing := httptest.NewRequest(http.MethodPost, "/webhooks/test", strings.NewReader(c.body))
		if _, err := webhook.VerifyAndParse(missing, c.provider, signingSecret); err == nil {
			t.Errorf("%s missing signature accepted", c.provider)
		}
	}
	// An empty secret skips verification.
	unsigned := httptest.NewRequest(http.MethodPost, "/webhooks/test", strings.NewReader(body))
	if p, err := webhook.VerifyAndParse(unsigned, webhook.ProviderGitHub, ""); err != nil || p.Branch != "main" {
		t.Errorf("no secret: payload=%+v err=%v", p, err)
	}
}

func TestParseProviders(t *testing.T) {
	github := signedRequest(t, webhook.ProviderGitHub, "X-Hub-Signature-256", `{
		"ref":"refs/tags/v1.2.3","after":"deadbeef",
		"repository":{"clone_url":"https://example.com/r.git","full_name":"o/r"},
		"head_commit":{"message":"release\nmore","author":{"name":"Dev"}},
		"pusher":{"name":"Alice"}}`)
	p, err := webhook.VerifyAndParse(github, webhook.ProviderGitHub, signingSecret)
	if err != nil || p.EventType != "tag" || p.Tag != "v1.2.3" || p.CommitMsg != "release" || p.PushedBy != "Alice" {
		t.Fatalf("github tag: payload=%+v err=%v", p, err)
	}
	ping := signedRequest(t, webhook.ProviderGitHub, "X-Hub-Signature-256", `{"zen":"keep it simple"}`)
	ping.Header.Set("X-Github-Event", "ping")
	p, err = webhook.VerifyAndParse(ping, webhook.ProviderGitHub, signingSecret)
	if err != nil || !p.IsPing() {
		t.Fatalf("github ping: payload=%+v err=%v", p, err)
	}

	gitlabBody := `{"ref":"refs/heads/dev","after":"cafe","repository":{"git_http_url":"https://example.com/g.git","name":"g"},
		"commits":[{"message":"first line\nsecond","author":{"name":"Bob"}}],"user_name":"Bob"}`
	p, err = webhook.VerifyAndParse(signedRequest(t, webhook.ProviderGitLab, "X-Gitlab-Token", gitlabBody), webhook.ProviderGitLab, signingSecret)
	if err != nil || p.EventType != "push" || p.Branch != "dev" || p.CommitMsg != "first line" || p.RepoURL != "https://example.com/g.git" {
		t.Fatalf("gitlab push: payload=%+v err=%v", p, err)
	}

	bbBody := `{"push":{"changes":[{"new":{"type":"tag","name":"v2","target":{"hash":"123","message":"tagged\nbody","author":{"raw":"Carol"}}}}]},
		"repository":{"links":{"clone":[{"name":"https","href":"https://example.com/b.git"}]},"full_name":"o/b"},
		"actor":{"display_name":"Carol"}}`
	p, err = webhook.VerifyAndParse(signedRequest(t, webhook.ProviderBitbucket, "X-Hub-Signature", bbBody), webhook.ProviderBitbucket, signingSecret)
	if err != nil || p.EventType != "tag" || p.Tag != "v2" || p.Commit != "123" || p.CommitMsg != "tagged" || p.RepoName != "o/b" || p.PushedBy != "Carol" {
		t.Fatalf("bitbucket tag: payload=%+v err=%v", p, err)
	}

	genericBody := `{"branch":"main","commit":"456","repo":"https://example.com/x.git","pushed_by":"Dave","message":"hello"}`
	p, err = webhook.VerifyAndParse(signedRequest(t, webhook.ProviderGeneric, "X-Webhook-Signature", genericBody), webhook.ProviderGeneric, signingSecret)
	if err != nil || p.EventType != "push" || p.Branch != "main" || p.Commit != "456" || p.PushedBy != "Dave" {
		t.Fatalf("generic push: payload=%+v err=%v", p, err)
	}

	// Malformed JSON is rejected for structured providers, ignored for generic.
	bad := signedRequest(t, webhook.ProviderGitHub, "X-Hub-Signature-256", `{oops`)
	if _, err := webhook.VerifyAndParse(bad, webhook.ProviderGitHub, signingSecret); err == nil {
		t.Error("malformed github payload accepted")
	}
	badGeneric := signedRequest(t, webhook.ProviderGeneric, "X-Webhook-Signature", `{oops`)
	if p, err := webhook.VerifyAndParse(badGeneric, webhook.ProviderGeneric, signingSecret); err != nil || p.EventType != "push" {
		t.Errorf("malformed generic payload: payload=%+v err=%v", p, err)
	}

	if !webhook.MatchesBranch("", "main") || !webhook.MatchesBranch("*", "dev") || !webhook.MatchesBranch("main", "main") || webhook.MatchesBranch("main", "dev") {
		t.Error("MatchesBranch returned an unexpected result")
	}
}
