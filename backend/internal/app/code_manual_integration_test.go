package app

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

func testManualCodeReferences(t *testing.T, c config.Config, store *Store, existingAdmin *apiClient, adminID string) {
	t.Run("manual_code_without_repositories", func(t *testing.T) {
		c.GitLabBaseURLs, c.GitLabTokenKey = "", ""
		server := httptest.NewServer(New(c, store))
		defer server.Close()
		admin := &apiClient{t: t, client: existingAdmin.client, url: server.URL}
		project := object(admin.call("POST", "/api/v1/projects", Object{"name": "手动代码引用验证"}).expect(t, 201).O()["project"])
		pid := project.String("id")
		base := "/api/v1/projects/" + pid
		makeWork := func(sub, title string) Object {
			return object(admin.call("POST", base+"/work-items", Object{"type": "TASK", "title": title, "description": "隔离验证", "priority": 2, "subsystemId": nullable(sub)}).expect(t, 201).O()["item"])
		}
		work := makeWork("", "无需仓库也能记录代码引用")
		path := base + "/work-items/" + work.String("id")
		private := object(admin.call("POST", base+"/subsystems", Object{"name": "受限范围", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"])
		privateWork := makeWork(private.String("id"), "受限引用")
		username := "manual" + strings.ReplaceAll(id(), "-", "")[:8]
		user := admin.call("POST", "/api/v1/users", Object{"username": username, "displayName": "引用填写成员", "password": "manual-isolated-test-password"}).expect(t, 201).O()
		admin.call("POST", base+"/members", Object{"userId": user["id"], "roles": []string{"DEVELOPMENT"}}).expect(t, 201)
		member := newAPIClient(t, server.URL)
		member.login(username, "manual-isolated-test-password")
		count := func(query string, args ...any) int64 {
			return store.One(context.Background(), store.DB, query, args...).Int("n")
		}
		sha := strings.Repeat("e", 40)
		link := "https://git.example.com/team/repo/-/commit/" + strings.Repeat("f", 40)
		input := Object{"body": "保留真实讨论正文", "requestKey": id(), "manualCodeReferences": []string{sha, link, "当前分支的登录修复"}}
		comment := member.call("POST", path+"/comments", input).expect(t, 201).O()
		cid := comment.String("id")
		t.Run("atomic_comment_and_original_body_preserved", func(t *testing.T) {
			refs := objects(comment["codeReferences"])
			if len(refs) != 3 {
				t.Fatal("manual references missing")
			}
			for _, ref := range refs {
				if ref.String("kind") != "MANUAL" || ref.String("verification") != "UNVERIFIED" || ref.String("linkedBy") != user.String("id") || ref.String("bindingId") != "" {
					t.Fatal("manual source mislabeled")
				}
			}
			if member.call("POST", path+"/comments", input).expect(t, 201).O().String("id") != cid {
				t.Fatal("retry duplicated comment")
			}
			for _, empty := range []any{nil, []string{}} {
				input["codeReferences"] = empty
				member.call("POST", path+"/comments", input).expect(t, 201)
			}
			if count("SELECT COUNT(*) n FROM ts_code_repository") != 0 || count("SELECT COUNT(*) n FROM ts_code_scope") != 0 {
				t.Fatal("manual input fabricated a repository or scope")
			}
			if count("SELECT COUNT(*) n FROM ts_work_comment WHERE item_id=?", work["id"]) != 1 {
				t.Fatal("duplicate comment")
			}
			more := Object{"commentId": cid, "manualCodeReferences": []string{"abcdef7"}, "requestKey": id()}
			member.call("POST", path+"/code-references", more).expect(t, 200)
			member.call("POST", path+"/code-references", more).expect(t, 200)
			more["requestKey"] = id()
			member.call("POST", path+"/code-references", more).expect(t, 200)
			if count("SELECT COUNT(*) n FROM ts_code_link_event WHERE item_id=?", work["id"]) != 4 {
				t.Fatal("duplicate link audit")
			}
			got := member.call("GET", path+"/comments/"+cid, nil).expect(t, 200).O()
			if got.String("body") != "保留真实讨论正文" || len(objects(got["codeReferences"])) != 4 {
				t.Fatal("existing comment altered")
			}
		})
		t.Run("invalid_input_is_atomic_and_comment_scope_checked", func(t *testing.T) {
			before := count("SELECT COUNT(*) n FROM ts_work_comment WHERE item_id=?", work["id"])
			member.call("POST", path+"/comments", Object{"body": "不得部分保存", "requestKey": id(), "manualCodeReferences": []string{strings.Repeat("x", 2049)}}).expect(t, 400)
			member.call("POST", path+"/comments", Object{"body": "不得部分保存", "requestKey": id(), "codeReferences": []string{id()}, "manualCodeReferences": []string{"abcdef8"}}).expect(t, 404)
			if count("SELECT COUNT(*) n FROM ts_work_comment WHERE item_id=?", work["id"]) != before {
				t.Fatal("invalid reference partially saved comment")
			}
			admin.call("POST", base+"/work-items/"+privateWork.String("id")+"/code-references", Object{"commentId": cid, "manualCodeReferences": []string{"abcdef9"}, "requestKey": id()}).expect(t, 404)
			member.call("POST", path+"/code-references", Object{"manualCodeReferences": []string{}, "requestKey": id()}).expect(t, 400)
		})
		t.Run("manual_search_privacy_unlink_and_history", func(t *testing.T) {
			privatePath := base + "/work-items/" + privateWork.String("id")
			admin.call("POST", privatePath+"/code-references", Object{"manualCodeReferences": []string{sha}, "requestKey": id()}).expect(t, 200)
			found := objects(member.call("GET", "/api/v1/code/search?sha="+sha[:7], nil).expect(t, 200).O()["items"])
			if len(found) != 1 || object(found[0]["item"]).String("id") != work.String("id") || object(found[0]["reference"]).String("verification") != "UNVERIFIED" {
				t.Fatal("manual SHA visibility")
			}
			if len(objects(member.call("GET", "/api/v1/code/search?sha="+strings.Repeat("f", 40), nil).expect(t, 200).O()["items"])) != 1 {
				t.Fatal("commit URL not searchable")
			}
			if len(objects(member.call("GET", "/api/v1/code/search?sha=abcdef7"+strings.Repeat("0", 33), nil).expect(t, 200).O()["items"])) != 1 {
				t.Fatal("short manual SHA cannot be found from full SHA")
			}
			if len(objects(member.call("GET", "/api/v1/code/search?sha="+sha+"&repositoryId="+id(), nil).expect(t, 200).O()["items"])) != 0 {
				t.Fatal("manual input invented repository identity")
			}
			refs := objects(member.call("GET", path+"/code-references", nil).expect(t, 200).O()["codeReferences"])
			var rid string
			for _, ref := range refs {
				if ref.String("manualInput") == sha {
					rid = ref.String("referenceId")
				}
			}
			if rid == "" {
				t.Fatal("manual reference not readable")
			}
			unlink := Object{"reason": "引用填错", "requestKey": id()}
			member.call("POST", path+"/code-references/"+rid+"/unlink", unlink).expect(t, 200)
			member.call("POST", path+"/code-references/"+rid+"/unlink", unlink).expect(t, 200)
			if len(objects(member.call("GET", "/api/v1/code/search?sha="+sha, nil).expect(t, 200).O()["items"])) != 0 {
				t.Fatal("unlinked manual reference still searchable")
			}
			if member.call("GET", path+"/code-references/events", nil).expect(t, 200).O().Int("total") != 5 {
				t.Fatal("manual history missing or duplicated")
			}
			member.call("POST", path+"/code-references", Object{"commentId": cid, "manualCodeReferences": []string{sha}, "requestKey": id()}).expect(t, 200)
			if count("SELECT COUNT(*) n FROM ts_code_reference WHERE item_id=?", work["id"]) != 4 {
				t.Fatal("reactivation duplicated reference")
			}
		})
		t.Run("mcp_manual_only_and_revocation_replay", func(t *testing.T) {
			secret := member.call("POST", "/api/v1/ai/tokens", Object{"name": "手动引用验证", "accessMode": "read-write", "expiresInDays": 1}).expect(t, 201).O().String("secret")
			client := aiTestClient(t, server.URL, secret)
			body := Object{"projectId": pid, "itemId": work["id"], "commentId": cid, "manualCodeReferences": []string{"MCP 用户提供的引用"}, "requestKey": id()}
			aiTestCall(t, client, "link_work_code", body, 200)
			if !aiTestCall(t, client, "link_work_code", body, 200).Bool("replayed") {
				t.Fatal("manual MCP retry not replayed")
			}
			aiTestCall(t, client, "get_work_comment", Object{"projectId": pid, "itemId": work["id"], "commentId": cid}, 200)
			aiTestCall(t, client, "add_work_comment", Object{"projectId": pid, "itemId": work["id"], "body": "MCP 手动引用", "manualCodeReferences": []string{"fedcba9"}, "requestKey": id()}, 200)
			admin.call("DELETE", base+"/members/"+user.String("id"), nil).expect(t, 204)
			aiTestCall(t, client, "link_work_code", body, 404)
			member.call("GET", path+"/code-references", nil).expect(t, 404)
			if len(objects(member.call("GET", "/api/v1/code/search?sha="+sha, nil).expect(t, 200).O()["items"])) != 0 {
				t.Fatal("revoked membership leaked manual references")
			}
		})
	})
}
