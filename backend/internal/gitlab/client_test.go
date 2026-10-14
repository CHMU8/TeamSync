package gitlab

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestMappingRules(t *testing.T) {
	for _, branch := range []string{"main", "customer/a", "release/a/test"} {
		if !ValidBranch(branch, false) {
			t.Fatal(branch)
		}
	}
	for _, branch := range []string{"", "../main", "a//b", "main*", "a b", "http://x"} {
		if ValidBranch(branch, true) {
			t.Fatal(branch)
		}
	}
	if !BranchMatches("release/a/*", "release/a/2026") || BranchMatches("release/a/*", "release/ab/2026") || BranchMatches("main", "main-x") {
		t.Fatal("branch prefix boundary")
	}
	dirs, err := Directories([]string{"apps/student/", "shared", "apps/student"})
	if err != nil {
		t.Fatal(err)
	}
	got := MatchFiles(dirs, []string{"apps/student/a.vue", "apps/student2/secret", "shared/util.ts", "other/a"})
	if !reflect.DeepEqual(got, []string{"apps/student/a.vue", "shared/util.ts"}) {
		t.Fatal(got)
	}
	for _, dir := range []string{"../secret", "/absolute", "a/../b", "a//b", "a\\b"} {
		if _, err := Directories([]string{dir}); err == nil {
			t.Fatal(dir)
		}
	}
	if _, err := Directories([]string{"."}); err != nil {
		t.Fatal(err)
	}
	if got := WorkNumbers("fix TS-128; refs TS-129 TS-128; not ATS-4 or TS-03"); !reflect.DeepEqual(got, []string{"128", "129"}) {
		t.Fatal(got)
	}
	comment := "6b5196ef-14e4-49da-bb83-e01b4b45cb83"
	if got := CommentIDs("not TeamSync-Comment: " + comment + "\nTeamSync-Comment: " + comment + "\n"); !reflect.DeepEqual(got, []string{comment}) {
		t.Fatal(got)
	}
}

func TestTrustedReferencesAndEncryption(t *testing.T) {
	for _, bad := range []string{"file:///etc/hosts", "https://user:token@host", "https://host?token=x", "https://host/a/../b"} {
		if _, err := BaseURL(bad); err == nil {
			t.Fatal(bad)
		}
	}
	base := "https://gitlab.example.com/gitlab"
	if !Allowed(base, base+";https://other.example.com") || Allowed("https://gitlab.example.com.evil", base) {
		t.Fatal("allowlist")
	}
	if got, err := Reference(base, "group/mono", "MR", base+"/group/mono/-/merge_requests/17"); err != nil || got != "17" {
		t.Fatal(got, err)
	}
	for _, bad := range []string{base + "/other/mono/-/commit/aaaaaaa", "https://elsewhere/commit/aaaaaaa", "main", "HEAD"} {
		if _, err := Reference(base, "group/mono", "COMMIT", bad); err == nil {
			t.Fatal(bad)
		}
	}
	key := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	sealed, err := Encrypt(key, "test-token", "repo-a")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "test-token") {
		t.Fatal("plaintext")
	}
	plain, err := Decrypt(key, sealed, "repo-a")
	if err != nil || plain != "test-token" {
		t.Fatal(err)
	}
	if _, err := Decrypt(key, sealed, "repo-b"); err == nil {
		t.Fatal("encrypted token accepted by another repository")
	}
	if _, err := TokenKey("short"); err == nil {
		t.Fatal("invalid key")
	}
}

func TestReadOnlyClientPaginationAndCanonicalData(t *testing.T) {
	sha := strings.Repeat("a", 40)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("PRIVATE-TOKEN") != "test-token" {
			t.Errorf("request not authenticated read-only")
		}
		w.Header().Set("Content-Type", "application/json")
		var out any
		switch r.URL.Path {
		case "/api/v4/projects/17":
			out = map[string]any{"id": 17, "path_with_namespace": "group/mono"}
		case "/api/v4/projects/17/repository/commits/aaaaaaa":
			out = map[string]any{"id": sha, "title": "TS-128 fix", "message": "TS-128 fix", "author_name": "Git author"}
		case "/api/v4/projects/17/repository/commits/" + sha + "/diff":
			if r.URL.Query().Get("page") == "1" {
				w.Header().Set("X-Next-Page", "2")
				out = []map[string]string{{"old_path": "old/a", "new_path": "apps/student/a"}}
			} else {
				w.Header().Set("X-Page", "2")
				out = []map[string]string{{"new_path": "shared/b"}}
			}
		case "/api/v4/projects/17/repository/commits/" + sha + "/refs":
			out = []map[string]string{{"name": "release/a"}}
		case "/api/v4/projects/17/repository/compare":
			out = map[string]any{"compare_timeout": true, "commits": []map[string]string{{"id": sha}}}
		default:
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(out)
	}))
	defer server.Close()
	client, err := New(server.URL, "17", "test-token", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Project(context.Background()); err != nil {
		t.Fatal(err)
	}
	change, err := client.Commit(context.Background(), "aaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	if change.SHA != sha || len(change.Files) != 3 || !reflect.DeepEqual(change.WorkNumbers, []string{"128"}) {
		t.Fatal(change)
	}
	if found, err := client.Contains(context.Background(), sha, "release/a"); err != nil || !found {
		t.Fatal(found, err)
	}
	if found, err := client.Contains(context.Background(), sha, "main"); err != nil || found {
		t.Fatal(found, err)
	}
	// GitLab documents compare_timeout as a diff timeout; commits remain complete.
	if ids, err := client.Compare(context.Background(), sha, sha, 1); err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	if _, err := client.Compare(context.Background(), sha, sha, 2); err == nil {
		t.Fatal("partial commit range accepted")
	}
}

func TestClientRejectsRedirectsOversizeAndBadPagination(t *testing.T) {
	mode := "redirect"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "redirect":
			w.Header().Set("Location", "https://other.example.com")
			w.WriteHeader(302)
		case "large":
			w.Write([]byte(strings.Repeat("a", maxResponse+1)))
		default:
			w.Header().Set("X-Next-Page", "100")
			w.Write([]byte(`[{"new_path":"a"}]`))
		}
	}))
	defer server.Close()
	client, _ := New(server.URL, "17", "test-token", server.URL)
	if _, err := client.Project(context.Background()); err == nil {
		t.Fatal("redirect accepted")
	}
	mode = "large"
	if _, err := client.Project(context.Background()); err == nil {
		t.Fatal("oversize accepted")
	}
	mode = "pagination"
	if _, err := client.diffs(context.Background(), "/diff"); err == nil {
		t.Fatal("bad pagination accepted")
	}
}
