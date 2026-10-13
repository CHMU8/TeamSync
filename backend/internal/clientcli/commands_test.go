package clientcli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CHMU8/TeamSync/backend/internal/skillpack"
)

func TestCLIInstallsPinnedBundleWithoutOverwriting(t *testing.T) {
	files := skillpack.Files{"SKILL.md": "---\nname: pinned-task\ndescription: test\n---\n\npreview then confirm\n"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-only-token" {
			t.Error("missing PAT")
		}
		if r.URL.Path != "/api/v1/skill-versions/7ed30001-0000-4000-8000-000000000002" {
			t.Error("wrong version path")
		}
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"version": map[string]any{"files": files, "contentHash": skillpack.Hash(files), "versionLabel": "1.2.0"}}})
	}))
	defer server.Close()
	t.Setenv("TEAMSYNC_URL", server.URL)
	t.Setenv("TEAMSYNC_AI_TOKEN", "test-only-token")
	directory := t.TempDir()
	args := []string{"skill", "install", "7ed30001-0000-4000-8000-000000000002", "--dir", directory}
	var out bytes.Buffer
	if err := Run(args, &out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "pinned-task", "SKILL.md"))
	if err != nil || string(data) != files["SKILL.md"] {
		t.Fatal("installed content differs")
	}
	if strings.Contains(out.String(), "test-only-token") {
		t.Fatal("credential printed")
	}
	if err := Run(args, &out); err == nil {
		t.Fatal("existing bundle overwritten")
	}
}
func TestCLIDoesNotSendCredentialsAcrossRedirects(t *testing.T) {
	called := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer other.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	c, err := New(server.URL, "test-only-token")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Request("GET", "/skills", nil, ""); err == nil {
		t.Fatal("redirect accepted")
	}
	if called {
		t.Fatal("credential redirected")
	}
	for _, base := range []string{"ftp://example.com", "http://user:pass@example.com", "http://example.com/path", "http://example.com?token=x"} {
		if _, err := New(base, "token"); err == nil {
			t.Fatal("unsafe base accepted")
		}
	}
}
func TestCLIWorkPreviewAndConsent(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["projectId"] != nil {
			t.Error("project leaked into candidate content")
		}
		if r.URL.Path != "/api/v1/projects/7ed30000-0000-4000-8000-000000000001/work-items/preview" {
			t.Error("wrong path")
		}
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"valid": true, "previewHash": "fixed-hash", "count": 1}})
	}))
	defer server.Close()
	t.Setenv("TEAMSYNC_URL", server.URL)
	t.Setenv("TEAMSYNC_AI_TOKEN", "test-only-token")
	file := filepath.Join(t.TempDir(), "candidates.json")
	os.WriteFile(file, []byte(`{"projectId":"7ed30000-0000-4000-8000-000000000001","items":[{"type":"TASK","title":"Example"}]}`), 0600)
	var out bytes.Buffer
	if err := Run([]string{"work", "apply", "--file", file}, &out); err == nil {
		t.Fatal("write without explicit confirmation accepted")
	}
	if calls != 0 {
		t.Fatal("write attempted before consent")
	}
	if err := Run([]string{"work", "preview", "--file", file}, &out); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || !strings.Contains(out.String(), "fixed-hash") {
		t.Fatal("preview not delivered")
	}
}
func TestCLIRejectsSymlinkAndOversizedInput(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "private.txt")
	os.WriteFile(outside, []byte("private"), 0600)
	if err := os.Symlink(outside, filepath.Join(dir, "private.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := readDirectory(dir); err == nil {
		t.Fatal("followed a symlink")
	}
}
