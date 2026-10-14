package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CHMU8/TeamSync/backend/internal/config"
	"github.com/CHMU8/TeamSync/backend/internal/gitlab"
)

func testCodeSelfService(t *testing.T, c config.Config, store *Store, existingAdmin *apiClient) {
	t.Run("git_remote_self_service", func(t *testing.T) {
		c.GitLabBaseURLs, c.GitLabTokenKey, c.FileDir = "", "", t.TempDir()
		server := httptest.NewServer(New(c, store))
		defer server.Close()
		admin := &apiClient{t: t, client: existingAdmin.client, url: server.URL}
		project := object(admin.call("POST", "/api/v1/projects", Object{"name": "直接配置 Git 地址"}).expect(t, 201).O()["project"])
		pid := project.String("id")
		base := "/api/v1/projects/" + pid
		settings := admin.call("GET", base+"/code-settings", nil).expect(t, 200).O()
		if !settings.Bool("canManageRepositories") {
			t.Fatal("admin cannot configure an uninitialized Git connection")
		}
		input := Object{"projectId": pid, "remoteUrl": "git@git.example.com:team/direct.git", "enabled": true}
		created := admin.call("POST", "/api/v1/code/repositories", input).expect(t, 201).O()
		repo := object(created["repository"])
		if repo.Bool("syncConfigured") || repo.String("gitlabProjectId") != "" || created.String("webhookSecret") != "" || repo.String("name") != "direct" {
			t.Fatal("saving an address incorrectly required or claimed GitLab synchronization")
		}
		if _, err := os.Stat(filepath.Join(c.FileDir, ".keys")); !os.IsNotExist(err) {
			t.Fatal("address-only configuration should not need encryption key storage")
		}
		binding := admin.call("POST", base+"/code-bindings", Object{"name": "主分支", "repositoryId": repo["id"], "subsystemId": nil, "branchPattern": "main", "directories": []string{"apps/student"}}).expect(t, 201).O()
		bid := objects(binding["bindings"])[0].String("id")
		admin.call("POST", base+"/code/resolve", Object{"bindingId": bid, "kind": "COMMIT", "reference": strings.Repeat("a", 40), "requestKey": id()}).expect(t, 409)
		input["remoteUrl"] = "https://git.example.com/team/direct.git"
		reused := admin.call("POST", "/api/v1/code/repositories", input).expect(t, 200).O()
		if !reused.Bool("reused") || object(reused["repository"]).String("id") != repo.String("id") {
			t.Fatal("equivalent HTTPS and SSH addresses registered duplicate repositories")
		}
		input["remoteUrl"] = "https://username:fixture-password@git.example.com/team/private.git"
		admin.call("POST", "/api/v1/code/repositories", input).expect(t, 422)

		sha := strings.Repeat("d", 40)
		remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, h *http.Request) {
			if h.Method != "GET" || h.Header.Get("PRIVATE-TOKEN") != "selfservice-fixture-token" {
				t.Error("unexpected GitLab request")
			}
			var out any
			switch h.URL.Path {
			case "/api/v4/projects/team/connected", "/api/v4/projects/82":
				out = Object{"id": 82, "path_with_namespace": "team/connected"}
			case "/api/v4/projects/82/repository/commits/" + sha:
				out = Object{"id": sha, "title": "自助配置核验", "message": "自助配置核验"}
			case "/api/v4/projects/82/repository/commits/" + sha + "/diff":
				out = Rows{Object{"old_path": "apps/student/a.vue", "new_path": "apps/student/a.vue"}}
			case "/api/v4/projects/82/repository/commits/" + sha + "/refs":
				out = Rows{Object{"name": "main"}}
			default:
				w.WriteHeader(404)
				return
			}
			json.NewEncoder(w).Encode(out)
		}))
		defer remote.Close()
		// The explicit allowlist is only needed for a loopback test fixture.
		// Normal enterprise hosts use the guarded default transport without it.
		c.GitLabBaseURLs = remote.URL
		connectedApp := httptest.NewServer(New(c, store))
		defer connectedApp.Close()
		admin.url = connectedApp.URL
		pending := object(admin.call("POST", "/api/v1/code/repositories", Object{"projectId": pid, "remoteUrl": remote.URL + "/team/connected.git"}).expect(t, 201).O()["repository"])
		connected := admin.call("PUT", "/api/v1/code/repositories/"+pending.String("id"), Object{"projectId": pid, "remoteUrl": pending["remoteUrl"], "accessToken": "selfservice-fixture-token", "revision": 0, "enabled": true}).expect(t, 200).O()
		ready := object(connected["repository"])
		if !ready.Bool("syncConfigured") || ready.String("gitlabProjectId") != "82" || connected.String("webhookSecret") == "" {
			t.Fatal("token did not enable synchronization from the clone URL")
		}
		key, err := gitlab.StoredTokenKey(c.FileDir, false)
		if err != nil {
			t.Fatal(err)
		}
		stored := store.One(context.Background(), store.DB, "SELECT token_encrypted FROM ts_code_repository WHERE id=?", ready.String("id"))
		if plain, err := gitlab.Decrypt(key, stored.String("token_encrypted"), ready.String("id")); err != nil || plain != "selfservice-fixture-token" {
			t.Fatal("automatic credential encryption failed")
		}
		result := admin.call("POST", base+"/code-bindings", Object{"name": "同步映射", "repositoryId": ready["id"], "subsystemId": nil, "branchPattern": "main", "directories": []string{"apps/student"}}).expect(t, 201).O()
		for _, row := range objects(result["bindings"]) {
			if row.String("repositoryId") == ready.String("id") {
				bid = row.String("id")
			}
		}
		// A fresh app instance must load the same persisted key, not create a new one.
		reloaded := httptest.NewServer(New(c, store))
		defer reloaded.Close()
		admin.url = reloaded.URL
		admin.call("POST", base+"/code/resolve", Object{"bindingId": bid, "kind": "COMMIT", "reference": sha, "requestKey": id()}).expect(t, 201)
		settings = admin.call("GET", base+"/code-settings", nil).expect(t, 200).O()
		if !settings.Bool("connectionConfigured") {
			t.Fatal("configured repository not usable after app recreation")
		}
	})
}
