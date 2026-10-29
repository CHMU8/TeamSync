package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CHMU8/TeamSync/backend/internal/config"
	"github.com/CHMU8/TeamSync/backend/internal/skillpack"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func testSkillLibrary(t *testing.T, c config.Config, store *Store, existingAdmin *apiClient) {
	t.Run("skill_library", func(t *testing.T) {
		server := httptest.NewServer(New(c, store))
		defer server.Close()
		admin := &apiClient{t: t, client: existingAdmin.client, url: server.URL}
		project := object(admin.call("POST", "/api/v1/projects", Object{"name": "Skill 隔离验证"}).expect(t, 201).O()["project"])
		pid, base := project.String("id"), "/api/v1/projects/"+project.String("id")
		makeUser := func(role string) (*apiClient, string) {
			username := "skill" + strings.ReplaceAll(id(), "-", "")[:10]
			user := admin.call("POST", "/api/v1/users", Object{"username": username, "displayName": "Skill 验证 " + role, "password": "skill-isolated-password"}).expect(t, 201).O()
			if role != "OUTSIDE" {
				admin.call("POST", base+"/members", Object{"userId": user["id"], "roles": []string{role}}).expect(t, 201)
			}
			client := newAPIClient(t, server.URL)
			client.login(username, "skill-isolated-password")
			return client, user.String("id")
		}
		dev, _ := makeUser("DEVELOPMENT")
		product, productID := makeUser("PRODUCT")
		outside, _ := makeUser("OUTSIDE")
		files := skillpack.Files{"SKILL.md": "---\nname: isolated-task-skill\ndescription: 隔离验证任务模板\n---\n\n读取真实项目，生成候选，预览后确认提交。\n", "assets/template.md": "目标、范围、验收标准与来源。", "assets/output.schema.json": `{"type":"object","required":["title","description","acceptanceCriteria"],"properties":{"title":{"type":"string","minLength":6},"description":{"type":"string","minLength":10},"acceptanceCriteria":{"type":"string","minLength":12}}}`}
		input := Object{"slug": "isolated-task-skill", "title": "隔离任务规范", "workType": "TASK", "visibility": "PRIVATE", "files": files}
		created := dev.call("POST", "/api/v1/skills", input).expect(t, 201).O()
		skill := object(created["skill"])
		sid := skill.String("id")
		path := "/api/v1/skills/" + sid
		publish := func(label string) Object {
			current := dev.call("GET", path, nil).expect(t, 200).O()
			return dev.call("POST", path+"/versions", Object{"revision": object(current["skill"])["revision"], "versionLabel": label, "releaseNotes": "隔离验证"}).expect(t, 201).O()
		}
		first := publish("1.0.0")
		vid := objects(first["versions"])[0].String("id")
		candidate := func(title string) Object {
			return Object{"type": "TASK", "title": title, "description": "依据真实材料实施并核对范围", "acceptanceCriteria": "输入指定数据后呈现预期结果，并核对异常输入。", "priority": 2}
		}
		query := func(q string, args ...any) Object { return store.One(context.Background(), store.DB, q, args...) }
		mint := func(client *apiClient, mode string) string {
			return client.call("POST", "/api/v1/ai/tokens", Object{"name": "Skill 隔离连接", "accessMode": mode, "expiresInDays": 1}).expect(t, 201).O().String("secret")
		}
		readSecret, writeSecret := mint(dev, "read"), mint(dev, "read-write")
		readonly, writable := aiTestClient(t, server.URL, readSecret), aiTestClient(t, server.URL, writeSecret)

		t.Run("private_drafts_versions_and_project_visibility", func(t *testing.T) {
			outside.call("GET", path, nil).expect(t, 404)
			outside.call("GET", "/api/v1/skill-versions/"+vid, nil).expect(t, 404)
			product.call("PUT", path, input).expect(t, 404)
			// The published private version is readable to its owner only.
			v := dev.call("GET", "/api/v1/skill-versions/"+vid, nil).expect(t, 200).O()
			if object(v["version"]).String("contentHash") != skillpack.Hash(files) {
				t.Fatal("published hash differs")
			}
			input["visibility"], input["projectId"], input["revision"] = "PROJECT", pid, object(first["skill"])["revision"]
			shared := dev.call("PUT", path, input).expect(t, 200).O()
			productView := product.call("GET", path, nil).expect(t, 200).O()
			if productView["draftFiles"] != nil || object(productView["skill"]).Bool("canEdit") {
				t.Fatal("shared viewer received author draft or edit capability")
			}
			product.call("PUT", path, input).expect(t, 403)
			outside.call("GET", path, nil).expect(t, 404)
			dev.call("POST", path+"/versions", Object{"revision": object(shared["skill"])["revision"], "versionLabel": "1.0.0"}).expect(t, 409)
			product.call("POST", "/api/v1/skill-versions/"+vid+"/adopt", Object{}).expect(t, 200)
			files2 := skillpack.Files{}
			for k, v := range files {
				files2[k] = v
			}
			files2["assets/template.md"] = "新版模板，旧版本内容必须保持。"
			input["files"], input["revision"] = files2, object(shared["skill"])["revision"]
			dev.call("PUT", path, input).expect(t, 200)
			second := publish("1.1.0")
			if object(second["skill"])["latestVersion"] == nil {
				t.Fatal("new version not discoverable")
			}
			old := dev.call("GET", "/api/v1/skill-versions/"+vid, nil).expect(t, 200).O()
			if parseSkillFiles(object(old["version"])["files"])["assets/template.md"] != files["assets/template.md"] {
				t.Fatal("published version was overwritten")
			}
			pinned := product.call("GET", path, nil).expect(t, 200).O()
			if object(pinned["skill"]).String("adoptedVersionId") != vid {
				t.Fatal("reference silently upgraded")
			}
			fork := Object{"slug": "isolated-task-skill", "title": "复制的规范", "workType": "TASK", "visibility": "PRIVATE", "files": files, "sourceVersionId": vid}
			copied := product.call("POST", "/api/v1/skills", fork).expect(t, 201).O()
			if object(copied["skill"]).String("sourceVersionId") != vid {
				t.Fatal("fork provenance missing")
			}
			outside.call("POST", "/api/v1/skills", fork).expect(t, 404)
			stale := Object{}
			for k, v := range input {
				stale[k] = v
			}
			stale["revision"] = 0
			dev.call("PUT", path, stale).expect(t, 409)
		})
		t.Run("project_policy_and_shared_api_enforcement", func(t *testing.T) {
			binding := Object{"versionId": vid, "required": true, "revision": 0}
			dev.call("PUT", base+"/skills/TASK", binding).expect(t, 403)
			admin.call("PUT", base+"/skills/TASK", binding).expect(t, 200)
			dev.call("POST", "/api/v1/skill-versions/"+vid+"/withdraw", Object{}).expect(t, 409)
			current := dev.call("GET", path, nil).expect(t, 200).O()
			input["revision"] = object(current["skill"])["revision"]
			input["visibility"] = "PRIVATE"
			delete(input, "projectId")
			dev.call("PUT", path, input).expect(t, 409)
			input["visibility"], input["projectId"] = "PROJECT", pid
			bad := candidate("需要规范校验的任务")
			bad["acceptanceCriteria"] = ""
			dev.call("POST", base+"/work-items", bad).expect(t, 400)
			apiBad := aiTestHTTP(t, server.URL, writeSecret, "POST", base+"/work-items", bad, id()).expect(t, 400)
			if apiBad.Error.String("code") != "SKILL_OUTPUT_INVALID" {
				t.Fatal("raw API bypassed project schema")
			}
			mcpBad := aiCopy(bad)
			mcpBad["projectId"], mcpBad["requestKey"] = pid, id()
			aiTestCall(t, writable, "create_work_item", mcpBad, 400)
			out := aiTestCall(t, readonly, "get_project_context", Object{"projectId": pid}, 200)
			if out["skills"] == nil {
				t.Fatal("project context did not expose Skill binding")
			}
			loaded := aiTestCall(t, readonly, "get_skill", Object{"versionId": vid}, 200)
			if parseSkillFiles(object(object(loaded["data"])["version"])["files"])["SKILL.md"] == "" {
				t.Fatal("MCP did not deliver instructions")
			}
			tools, err := readonly.ListTools(context.Background(), &mcp.ListToolsParams{})
			if err != nil {
				t.Fatal(err)
			}
			if len(tools.Tools) != expectedReadMCPTools() {
				t.Fatalf("read tools: %d", len(tools.Tools))
			}
			for _, tool := range tools.Tools {
				if tool.Name == "apply_work_items" {
					t.Fatal("readonly token advertises batch write")
				}
			}
		})
		t.Run("preview_atomic_apply_replay_and_conflicts", func(t *testing.T) {
			batch := Object{"items": Rows{candidate("预览后原子创建的任务一"), candidate("预览后原子创建的任务二")}, "skillVersionId": vid, "subsystemId": nil}
			before := query("SELECT COUNT(*) AS n FROM ts_work_item WHERE project_id=?", pid).Int("n")
			preview := aiTestHTTP(t, server.URL, readSecret, "POST", base+"/work-items/preview", batch, "").expect(t, 200).O()
			if !preview.Bool("valid") || query("SELECT COUNT(*) AS n FROM ts_work_item WHERE project_id=?", pid).Int("n") != before {
				t.Fatal("preview invalid or wrote business data")
			}
			apply := aiCopy(batch)
			apply["previewHash"] = preview["previewHash"]
			key := id()
			aiTestHTTP(t, server.URL, readSecret, "POST", base+"/work-items/apply", apply, key).expect(t, 403)
			first := aiTestHTTP(t, server.URL, writeSecret, "POST", base+"/work-items/apply", apply, key).expect(t, 201)
			replay := aiTestHTTP(t, server.URL, writeSecret, "POST", base+"/work-items/apply", apply, key).expect(t, 201)
			if replay.Header.Get("Idempotency-Replayed") != "true" || objects(replay.O()["items"])[0].String("id") != objects(first.O()["items"])[0].String("id") {
				t.Fatal("replay changed created objects")
			}
			if query("SELECT COUNT(*) AS n FROM ts_work_item WHERE project_id=?", pid).Int("n") != before+2 {
				t.Fatal("batch replay duplicated rows")
			}
			if query("SELECT COUNT(*) AS n FROM ts_skill_work_receipt r JOIN ts_work_item w ON w.id=r.item_id WHERE w.project_id=?", pid).Int("n") != 2 {
				t.Fatal("Skill usage receipts missing or duplicated")
			}
			changed := aiCopy(apply)
			changed["items"] = Rows{candidate("更改后的候选内容不得使用旧预览")}
			aiTestHTTP(t, server.URL, writeSecret, "POST", base+"/work-items/apply", changed, id()).expect(t, 409)
			aiTestHTTP(t, server.URL, writeSecret, "POST", base+"/work-items/apply", changed, key).expect(t, 409)
			// Browser batches use the same atomic receipt contract.
			web := Object{"items": Rows{candidate("网页批次重试不会重复创建任务")}, "skillVersionId": vid}
			p := dev.call("POST", base+"/work-items/preview", web).expect(t, 200).O()
			web["previewHash"], web["requestKey"] = p["previewHash"], id()
			webSaved := dev.call("POST", base+"/work-items/apply", web).expect(t, 201).O()
			webReplay := dev.call("POST", base+"/work-items/apply", web).expect(t, 201)
			if webReplay.Header.Get("Idempotency-Replayed") != "true" || objects(webReplay.O()["items"])[0].String("id") != objects(webSaved["items"])[0].String("id") {
				t.Fatal("browser replay failed")
			}
			// Policy changes invalidate a previously valid preview.
			fresh := dev.call("POST", base+"/work-items/preview", batch).expect(t, 200).O()
			admin.call("PUT", base+"/skills/TASK", Object{"versionId": vid, "required": true, "revision": 1}).expect(t, 200)
			stale := aiCopy(batch)
			stale["previewHash"], stale["requestKey"] = fresh["previewHash"], id()
			dev.call("POST", base+"/work-items/apply", stale).expect(t, 409)
			// A malformed second candidate prevents all writes.
			invalidBatch := Object{"items": Rows{candidate("合法但整批未通过不会写入的任务"), Object{"type": "TASK", "title": "不完整", "description": "短"}}}
			invalidPreview := dev.call("POST", base+"/work-items/preview", invalidBatch).expect(t, 200).O()
			if invalidPreview.Bool("valid") {
				t.Fatal("invalid batch marked valid")
			}
			invalidBatch["previewHash"], invalidBatch["requestKey"] = invalidPreview["previewHash"], id()
			dev.call("POST", base+"/work-items/apply", invalidBatch).expect(t, 400)
		})
		t.Run("revoked_access_and_package_export", func(t *testing.T) {
			download := product.call("GET", "/api/v1/skill-versions/"+vid+"/download", nil).expect(t, 200)
			unpacked, err := skillpack.Unzip(download.Body)
			if err != nil || unpacked["SKILL.md"] == "" {
				t.Fatal("portable download invalid")
			}
			encoded, _ := json.Marshal(Object{"files": files})
			dev.send("POST", "/api/v1/skill-packages/inspect", strings.NewReader(string(encoded)), "application/json", "").expect(t, 403)
			admin.call("DELETE", base+"/members/"+productID, nil).expect(t, 204)
			product.call("GET", "/api/v1/skill-versions/"+vid, nil).expect(t, 404)
			product.call("GET", "/api/v1/skill-versions/"+vid+"/download", nil).expect(t, 404)
			// No business input appears in shared Skill files.
			if strings.Contains(query("SELECT files_json FROM ts_skill_version WHERE id=?", vid).String("files_json"), "预览后原子创建") {
				t.Fatal("candidate business input leaked into Skill")
			}
		})
		t.Run("official_mcp_preview_apply_and_partial_update", func(t *testing.T) {
			input := Object{"projectId": pid, "skillVersionId": vid, "items": Rows{candidate("官方 MCP 按固定 Skill 创建的任务")}}
			preview := aiTestCall(t, readonly, "preview_work_items", input, 200)
			if !object(preview["data"]).Bool("valid") {
				t.Fatal("MCP preview rejected valid candidate")
			}
			input["previewHash"], input["requestKey"] = object(preview["data"])["previewHash"], id()
			saved := aiTestCall(t, writable, "apply_work_items", input, 201)
			item := objects(object(saved["data"])["items"])[0]
			current := dev.call("GET", base+"/work-items/"+item.String("id"), nil).expect(t, 200).O()
			work := object(current["item"])
			linked := aiTestCall(t, readonly, "read_url", Object{"url": "/tasks/" + work.String("workNumber")}, 200)
			if object(object(linked["data"])["item"]).String("id") != item.String("id") {
				t.Fatal("Skill source short link resolved to wrong work item")
			}
			aiTestCall(t, writable, "update_work_item", Object{"projectId": pid, "itemId": item.String("id"), "revision": object(current["item"])["revision"], "changes": Object{"description": "短"}, "requestKey": id()}, 400)
		})
	})
}
