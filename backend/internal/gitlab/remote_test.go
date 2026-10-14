package gitlab

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestRemoteCloneAddresses(t *testing.T) {
	for _, test := range []struct{ input, api, base, path, remote string }{
		{"https://git.example.com/team/nested/repo.git", "", "https://git.example.com", "team/nested/repo", "https://git.example.com/team/nested/repo.git"},
		{"git@git.example.com:team/repo.git", "", "https://git.example.com", "team/repo", "ssh://git@git.example.com/team/repo.git"},
		{"ssh://git@git.example.com:2222/team/repo.git", "https://git.example.com:8443/gitlab", "https://git.example.com:8443/gitlab", "team/repo", "ssh://git@git.example.com:2222/team/repo.git"},
		{"http://git.example.com:8080/gitlab/team/repo", "http://git.example.com:8080/gitlab", "http://git.example.com:8080/gitlab", "team/repo", "http://git.example.com:8080/gitlab/team/repo.git"},
	} {
		got, err := ParseRemote(test.input, test.api)
		if err != nil || got.Base != test.base || got.Path != test.path || got.URL != test.remote {
			t.Fatalf("remote parse mismatch: %+v, %v", got, err)
		}
	}
	for _, input := range []string{"/home/repository", "file:///repo", "https://user:dummy@git.example.com/team/repo.git", "ssh://git:dummy@git.example.com/team/repo.git", "https://git.example.com/team/../repo.git", "https://git.example.com/repo.git", "https://git.example.com/team/repo.git?token=dummy", "https://git.example.com/team/repo.git#main"} {
		if _, err := ParseRemote(input, ""); err == nil {
			t.Fatal("invalid clone address accepted")
		}
	}
	if _, err := ParseRemote("https://git.example.com/team/repo.git", "https://unrelated.example.com"); err == nil {
		t.Fatal("unrelated API host accepted")
	}
}

func TestProjectDiscoveredByEscapedNamespace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/api/v4/projects/team%2Fnested%2Frepo" || r.Header.Get("PRIVATE-TOKEN") != "fixture-token" {
			t.Error("project namespace was not encoded as a single API parameter")
		}
		json.NewEncoder(w).Encode(Project{ID: 17, Path: "team/nested/repo"})
	}))
	defer server.Close()
	client, err := New(server.URL, "team/nested/repo", "fixture-token", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	project, err := client.Project(context.Background())
	if err != nil || project.ID != 17 {
		t.Fatal(project, err)
	}
	public, err := New("https://git.example.com", "team/repo", "fixture-token", "")
	if err != nil || public.HTTP.Transport != selfServiceTransport {
		t.Fatal("self-service should use guarded connections without an environment prerequisite")
	}
	loopback, err := New(server.URL, "team/repo", "fixture-token", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loopback.Project(context.Background()); err == nil {
		t.Fatal("self-service dial allowed loopback")
	}
	for _, ip := range []string{"127.0.0.1", "::1", "0.0.0.0", "169.254.169.254", "fd00:ec2::254", "100.100.100.200", "224.0.0.1", "::ffff:127.0.0.1"} {
		if safeDestination(net.ParseIP(ip)) {
			t.Fatal("unsafe destination accepted", ip)
		}
	}
	if !safeDestination(net.ParseIP("10.20.30.40")) {
		t.Fatal("private enterprise GitLab must be supported")
	}
}

func TestManagedKeyPersistsAtomicallyAndRejectsReplacement(t *testing.T) {
	dir := t.TempDir()
	if _, err := StoredTokenKey(dir, false); err == nil {
		t.Fatal("missing key should not be regenerated for existing credentials")
	}
	var wg sync.WaitGroup
	keys := make(chan string, 12)
	errors := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Go(func() {
			key, err := StoredTokenKey(dir, true)
			keys <- key
			errors <- err
		})
	}
	wg.Wait()
	close(keys)
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	saved, err := StoredTokenKey(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	for key := range keys {
		if key != saved {
			t.Fatal("concurrent saves produced different encryption keys")
		}
	}
	sealed, _ := Encrypt(saved, "fixture-token", "repo")
	loaded, _ := StoredTokenKey(dir, false)
	if plain, err := Decrypt(loaded, sealed, "repo"); err != nil || plain != "fixture-token" {
		t.Fatal("stored credential did not survive reloading the key")
	}
	path := filepath.Join(dir, ".keys", "gitlab-token.key")
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal("key must be private")
	}
	os.WriteFile(path, []byte("invalid"), 0600)
	if _, err := StoredTokenKey(dir, true); err == nil {
		t.Fatal("invalid existing key was replaced")
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "invalid") {
		t.Fatal("key contents were overwritten")
	}
}
