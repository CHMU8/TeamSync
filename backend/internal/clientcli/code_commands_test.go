package clientcli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIOptionalCommentAndExplicitCodeResolve(t *testing.T) {
	const pid = "7ed30000-0000-4000-8000-000000000001"
	const item = "7ed30000-0000-4000-8000-000000000002"
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("Idempotency-Key") != "fixed-request-key" {
			t.Error("identity or retry key lost")
		}
		if body["projectId"] != nil || body["itemId"] != nil {
			t.Error("context fields not routed")
		}
		switch calls {
		case 1:
			if r.URL.Path != "/api/v1/projects/"+pid+"/work-items/"+item+"/comments" || body["codeReferences"] != nil || body["body"] != "普通评论" {
				t.Error(body)
			}
		case 2:
			if r.URL.Path != "/api/v1/projects/"+pid+"/code/resolve" || body["reference"] != "aaaaaaa" {
				t.Error(body)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"saved": true}})
	}))
	defer server.Close()
	t.Setenv("TEAMSYNC_URL", server.URL)
	t.Setenv("TEAMSYNC_AI_TOKEN", "test-token")
	file := filepath.Join(t.TempDir(), "input.json")
	var out bytes.Buffer
	os.WriteFile(file, []byte(`{"projectId":"`+pid+`","itemId":"`+item+`","body":"普通评论"}`), 0600)
	if err := Run([]string{"work", "comment", "--file", file}, &out); err == nil || calls != 0 {
		t.Fatal("missing retry key submitted")
	}
	if err := Run([]string{"work", "comment", "--file", file, "--request-key", "fixed-request-key"}, &out); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(file, []byte(`{"projectId":"`+pid+`","bindingId":"7ed30000-0000-4000-8000-000000000003","kind":"COMMIT","reference":"aaaaaaa","branch":"main","requestKey":"fixed-request-key"}`), 0600)
	if err := Run([]string{"code", "resolve", "--file", file}, &out); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || bytes.Contains(out.Bytes(), []byte("test-token")) {
		t.Fatal("unexpected calls or credential output")
	}
}
