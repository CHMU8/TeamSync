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

func TestCLIManualReferenceWithoutRepository(t *testing.T) {
	pid, item := "7ed30000-0000-4000-8000-000000000001", "7ed30000-0000-4000-8000-000000000002"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/api/v1/projects/"+pid+"/work-items/"+item+"/code-references" || r.Header.Get("Idempotency-Key") != "manual-reference-key" || body["codeReferences"] != nil {
			t.Error("manual CLI request incorrectly needs a repository")
		}
		values, ok := body["manualCodeReferences"].([]any)
		if !ok || len(values) != 1 || values[0] != "abcdef7" {
			t.Error("manual input lost")
		}
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"saved": true}})
	}))
	defer server.Close()
	t.Setenv("TEAMSYNC_URL", server.URL)
	t.Setenv("TEAMSYNC_AI_TOKEN", "fixture-token")
	file := filepath.Join(t.TempDir(), "manual.json")
	os.WriteFile(file, []byte(`{"projectId":"`+pid+`","itemId":"`+item+`","manualCodeReferences":["abcdef7"],"requestKey":"manual-reference-key"}`), 0600)
	var output bytes.Buffer
	if err := Run([]string{"work", "link-code", "--file", file}, &output); err != nil {
		t.Fatal(err)
	}
}
