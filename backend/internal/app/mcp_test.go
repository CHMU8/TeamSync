package app

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

func TestAIURLResolutionStaysInsideConfiguredInstance(t *testing.T) {
	origin, public := "http://127.0.0.1:8080", "https://teamsync.example.internal"
	for _, raw := range []string{"/projects/123", origin + "/projects/123", public + "/projects/123?from=%2Fsearch#comment"} {
		if _, err := resolveAIURL(raw, origin, public); err != nil {
			t.Fatalf("valid resource URL rejected: %v", err)
		}
	}
	for _, raw := range []string{
		"https://other.example/projects/123", "https://teamsync.example.internal.evil.example/projects/123", "//teamsync.example.internal/projects/123",
		"https://user:password@teamsync.example.internal/projects/123", "javascript:alert(1)", "file:///tmp/secret", "projects/123",
		origin + "/projects/id%2Fwork-items", origin + "/projects/id%5Cwork-items", " " + origin + "/projects/123", origin + "\\@other.example/x",
	} {
		if _, err := resolveAIURL(raw, origin, public); err == nil {
			t.Fatal("unsafe or foreign resource URL was accepted")
		}
	}
}

func TestAITokenViewNeverReturnsSecretOrHash(t *testing.T) {
	row := Object{"id": id(), "name": "client", "token_hash": "must-not-be-visible", "token_prefix": "ts_pat_preview", "credential_revision": 3, "expires_at": now().Add(time.Hour).Format(time.RFC3339Nano)}
	user := Object{"credential_revision": 3}
	view := aiTokenView(row, user)
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "must-not-be-visible") || strings.Contains(string(encoded), "credentialRevision") || view.String("status") != "ACTIVE" {
		t.Fatal("invalid public token view")
	}
	user["credential_revision"] = 4
	if aiTokenView(row, user).String("status") != "INVALIDATED" {
		t.Fatal("password change did not invalidate token view")
	}
	row["revoked_at"] = now()
	if aiTokenView(row, user).String("status") != "REVOKED" {
		t.Fatal("revocation not reflected")
	}
}

func TestAIAllAdvertisedRoutesUseExplicitCapabilityPolicy(t *testing.T) {
	a := New(config.Config{}, nil)
	routes := map[string]bool{}
	for _, route := range a.Routes {
		routes[route.Method+" "+route.Pattern] = true
	}
	for pattern := range aiReadRoutes {
		if !routes["GET "+pattern] {
			t.Fatalf("nonexistent read capability: %s", pattern)
		}
	}
	for pattern := range aiWriteRoutes {
		if !routes[pattern] {
			t.Fatalf("nonexistent write capability: %s", pattern)
		}
	}
	for _, pattern := range []string{"/api/v1/users", "/api/v1/ai/tokens", "/api/v1/projects/{projectId}/deletion-preview"} {
		if aiReadRoutes[pattern] {
			t.Fatal("management endpoint exposed to AI")
		}
	}
	for _, pattern := range []string{"POST /api/v1/auth/role", "DELETE /api/v1/projects/{projectId}", "POST /api/v1/ai/tokens"} {
		if aiWriteRoutes[pattern] {
			t.Fatal("management mutation exposed to AI")
		}
	}
}

func TestMCPRejectsAmbientCookiesAndCrossOriginBeforeDatabase(t *testing.T) {
	a := New(config.Config{}, nil)
	for _, input := range []struct {
		origin string
		status int
	}{{"", 401}, {"https://other.example", 403}, {"null", 403}} {
		r := httptest.NewRequest("POST", "http://localhost/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		r.Header.Set("Cookie", "TEAMSYNC_SESSION=not-an-ai-credential")
		if input.origin != "" {
			r.Header.Set("Origin", input.origin)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != input.status {
			t.Fatalf("got %d, expected %d", w.Code, input.status)
		}
	}
}

func TestAIRateLimitIsPerCredential(t *testing.T) {
	l := &aiRateLimiter{entries: map[string]*aiRateEntry{}}
	for i := 0; i < 30; i++ {
		if !l.allow("one") {
			t.Fatal("initial burst rejected")
		}
	}
	if l.allow("one") {
		t.Fatal("credential burst limit not enforced")
	}
	if !l.allow("two") {
		t.Fatal("one credential throttled another")
	}
}
