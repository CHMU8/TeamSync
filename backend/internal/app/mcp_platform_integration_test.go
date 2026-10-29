package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

func testPlatformMCP(t *testing.T, c config.Config, store *Store, existingAdmin *apiClient) {
	t.Run("mcp_platform", func(t *testing.T) {
		server := httptest.NewServer(New(c, store))
		defer server.Close()
		admin := &apiClient{t: t, client: existingAdmin.client, url: server.URL}
		project := object(admin.call("POST", "/api/v1/projects", Object{"name": "MCP 平台全操作验证"}).expect(t, 201).O()["project"])
		pid, base := project.String("id"), "/api/v1/projects/"+project.String("id")
		makeUser := func(role string) (*apiClient, string) {
			username := "mcp" + strings.ReplaceAll(id(), "-", "")[:12]
			u := admin.call("POST", "/api/v1/users", Object{"username": username, "displayName": "平台验证 " + role, "password": "platform-isolated-password"}).expect(t, 201).O()
			if role != "OUTSIDE" {
				admin.call("POST", base+"/members", Object{"userId": u["id"], "roles": []string{role}}).expect(t, 201)
			}
			client := newAPIClient(t, server.URL)
			client.login(username, "platform-isolated-password")
			return client, u.String("id")
		}
		dev, devID := makeUser("DEVELOPMENT")
		manager, _ := makeUser("MANAGER")
		peer, peerID := makeUser("TEST")
		outside, _ := makeUser("OUTSIDE")
		mint := func(client *apiClient, mode string) (string, string) {
			token := client.call("POST", "/api/v1/ai/tokens", Object{"name": "平台隔离测试", "accessMode": mode, "expiresInDays": 7}).expect(t, 201).O()
			return token.String("secret"), object(token["token"]).String("id")
		}
		args := func(op string, params, body Object) Object {
			out := Object{"operationId": op, "requestKey": id()}
			if params != nil {
				out["pathParams"] = params
			}
			if body != nil {
				out["body"] = body
			}
			return out
		}
		readArgs := func(op string, params, body Object) Object { return aiCopy(args(op, params, body), "requestKey") }
		t.Run("catalog_and_read_write_boundaries", func(t *testing.T) {
			secret, _ := mint(dev, "read")
			client := aiTestClient(t, server.URL, secret)
			catalog := aiTestCall(t, client, "list_platform_operations", Object{"q": "工时", "size": 100}, 200)
			if object(catalog["data"]).Int("total") < 5 {
				t.Fatal("schedule operations missing")
			}
			for _, op := range objects(object(catalog["data"])["items"]) {
				if !op.Bool("readOnly") && op.Bool("availableWithToken") {
					t.Fatal("read token advertised writable operation")
				}
			}
			guide := aiTestCall(t, client, "get_platform_operation", Object{"operationId": "POST /api/v1/ai/tokens"}, 200)
			if guide.String("requestGuide") == "" || guide.String("tool") != "write_platform" {
				t.Fatal("missing operation contract")
			}
			aiTestCall(t, client, "read_platform", readArgs("POST /api/v1/ai/tokens", nil, Object{}), 403)
			aiTestCall(t, client, "read_platform", readArgs("GET /api/v1/users", nil, nil), 403)
			aiTestCall(t, client, "read_platform", readArgs("POST /api/v1/auth/role", nil, Object{"role": "ALL"}), 400)
			aiTestCall(t, client, "read_platform", readArgs("GET /api/v1/projects/{projectId}", Object{"projectId": "tree"}, nil), 400)
			aiTestHTTP(t, server.URL, secret, "POST", "/api/v1/ai/tokens", Object{"name": "禁止升级", "accessMode": "read-write", "expiresInDays": 1}, id()).expect(t, 403)
			aiTestCall(t, client, "list_tokens", Object{}, 200)
		})
		t.Run("token_management_once_only_secrets_and_revocation", func(t *testing.T) {
			secret, tokenID := mint(dev, "read-write")
			client := aiTestClient(t, server.URL, secret)
			input := Object{"name": "MCP 创建的令牌", "accessMode": "read", "expiresInDays": 365, "requestKey": id()}
			created := object(aiTestCall(t, client, "create_token", input, 201)["data"])
			child := object(created["token"])
			if created.String("secret") == "" || child.Bool("canWrite") {
				t.Fatal("token not created with requested scope")
			}
			parent := store.One(context.Background(), store.DB, "SELECT expires_at,active_role FROM ts_ai_token WHERE id=?", tokenID)
			childExpiry, err := time.Parse(time.RFC3339Nano, child.String("expiresAt"))
			if err != nil {
				t.Fatal(err)
			}
			parentExpiry, err := time.Parse(time.RFC3339Nano, parent.String("expires_at"))
			if err != nil {
				t.Fatal(err)
			}
			if childExpiry.After(parentExpiry) || child.String("activeRole") != parent.String("active_role") {
				t.Fatal("derived token escaped parent bounds")
			}
			replayed := aiTestCall(t, client, "create_token", input, 201)
			if !replayed.Bool("replayed") || object(replayed["data"]).String("resultId") != child.String("id") || object(replayed["data"])["secret"] != nil {
				t.Fatal("token retry duplicated or revealed secret")
			}
			receipt := store.One(context.Background(), store.DB, "SELECT response_json FROM ts_ai_mutation WHERE actor_id=? AND request_key=?", devID, input["requestKey"])
			if strings.Contains(receipt.String("response_json"), created.String("secret")) {
				t.Fatal("secret stored in receipt")
			}
			otherSecret, _ := mint(outside, "read-write")
			other := aiTestClient(t, server.URL, otherSecret)
			aiTestCall(t, other, "revoke_token", Object{"tokenId": child["id"], "requestKey": id()}, 404)
			aiTestCall(t, client, "revoke_token", Object{"tokenId": child["id"], "requestKey": id()}, 204)
			aiTestHTTP(t, server.URL, created.String("secret"), "GET", "/api/v1/auth/me", nil, "").expect(t, 401)
			aiTestCall(t, client, "revoke_token", Object{"tokenId": tokenID, "requestKey": id()}, 204)
			aiTestHTTP(t, server.URL, secret, "GET", "/api/v1/auth/me", nil, "").expect(t, 401)
		})
		t.Run("document_upload_publish_download_and_retry", func(t *testing.T) {
			secret, _ := mint(dev, "read-write")
			client := aiTestClient(t, server.URL, secret)
			created := object(aiTestCall(t, client, "create_document", Object{"projectId": pid, "type": "MARKDOWN", "title": "MCP 附件流程", "body": "附件说明", "requestKey": id()}, 201)["data"])
			doc := object(created["document"])
			did := doc.String("id")
			data := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("attachment-data\n"), 80000)...)
			input := Object{"projectId": pid, "documentId": did, "revision": 0, "fileName": "验证.pdf", "contentBase64": base64.StdEncoding.EncodeToString(data), "requestKey": id()}
			file := object(aiTestCall(t, client, "upload_document_attachment", input, 201)["data"])
			if file.Int("byteSize") != int64(len(data)) {
				t.Fatal("file truncated at former 1 MiB limit")
			}
			retry := aiTestCall(t, client, "upload_document_attachment", input, 201)
			if !retry.Bool("replayed") || object(retry["data"]).String("resultId") != file.String("id") {
				t.Fatal("upload retry not recognized")
			}
			changed := aiCopy(input)
			changed["contentBase64"] = base64.StdEncoding.EncodeToString([]byte("%PDF-other"))
			aiTestCall(t, client, "upload_document_attachment", changed, 409)
			stale := aiCopy(changed)
			stale["requestKey"] = id()
			aiTestCall(t, client, "upload_document_attachment", stale, 409)
			invalidFile := aiCopy(stale)
			invalidFile["revision"] = 1
			invalidFile["contentBase64"] = base64.StdEncoding.EncodeToString([]byte("not a PDF"))
			aiTestCall(t, client, "upload_document_attachment", invalidFile, 400)
			draft := object(object(aiTestCall(t, client, "get_document", Object{"projectId": pid, "documentId": did, "includeDraft": true}, 200)["data"])["draft"])
			if draft.Int("revision") != 1 || len(objects(draft["attachments"])) != 1 {
				t.Fatal("failed/retried uploads changed the draft")
			}
			aiTestCall(t, client, "save_document_draft", Object{"projectId": pid, "documentId": did, "revision": 1, "title": "MCP 附件流程", "body": "已保存附件", "requestKey": id()}, 200)
			aiTestCall(t, client, "publish_document", Object{"projectId": pid, "documentId": did, "revision": 2, "versionLabel": "1.0", "changeSummary": "隔离验证发布", "requestKey": id()}, 201)
			readSecret, _ := mint(peer, "read")
			reader := aiTestClient(t, server.URL, readSecret)
			chunk := object(aiTestCall(t, reader, "download_document_attachment", Object{"projectId": pid, "documentId": did, "attachmentId": file["id"], "length": 64}, 200)["data"])
			first, err := base64.StdEncoding.DecodeString(chunk.String("contentBase64"))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(first, data[:64]) || chunk.Int("nextOffset") != 64 || chunk.Bool("complete") || chunk.String("sha256") != secretHash(string(data)) {
				t.Fatal("download contents/range/hash invalid")
			}
			lastOffset := len(data) - 20
			last := object(aiTestCall(t, reader, "download_document_attachment", Object{"projectId": pid, "documentId": did, "attachmentId": file["id"], "offset": lastOffset}, 200)["data"])
			lastBytes, _ := base64.StdEncoding.DecodeString(last.String("contentBase64"))
			if !last.Bool("complete") || !bytes.Equal(lastBytes, data[lastOffset:]) {
				t.Fatal("final download chunk invalid")
			}
			peerSecret, _ := mint(peer, "read-write")
			writer := aiTestClient(t, server.URL, peerSecret)
			forbiddenInput := aiCopy(input)
			forbiddenInput["requestKey"] = id()
			forbiddenInput["revision"] = 3
			aiTestCall(t, writer, "upload_document_attachment", forbiddenInput, 403)
			otherSecret, _ := mint(outside, "read")
			other := aiTestClient(t, server.URL, otherSecret)
			aiTestCall(t, other, "download_document_attachment", Object{"projectId": pid, "documentId": did, "attachmentId": file["id"]}, 404)
			// Direct Bearer multipart requests also deduplicate despite different boundaries.
			key := id()
			upload := func() apiResult {
				var body bytes.Buffer
				mw := multipart.NewWriter(&body)
				part, err := mw.CreateFormFile("file", "second.pdf")
				if err != nil {
					t.Fatal(err)
				}
				_, _ = part.Write([]byte("%PDF-direct"))
				_ = mw.Close()
				r, err := http.NewRequest("POST", server.URL+base+"/documents/"+did+"/attachments?revision=3", &body)
				if err != nil {
					t.Fatal(err)
				}
				r.Header.Set("Authorization", "Bearer "+secret)
				r.Header.Set("Content-Type", mw.FormDataContentType())
				r.Header.Set("Idempotency-Key", key)
				resp, err := http.DefaultClient.Do(r)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				b, _ := io.ReadAll(resp.Body)
				return apiResult{Status: resp.StatusCode, Header: resp.Header, Body: b}
			}
			upload().expect(t, 201)
			if upload().expect(t, 201).Header.Get("Idempotency-Replayed") != "true" {
				t.Fatal("multipart boundary changed request identity")
			}
		})
		t.Run("schedule_and_other_platform_operations", func(t *testing.T) {
			secret, _ := mint(dev, "read-write")
			client := aiTestClient(t, server.URL, secret)
			item := object(dev.call("POST", base+"/work-items", Object{"type": "TASK", "title": "工时验证任务", "description": "真实隔离测试", "ownerId": devID, "priority": 2}).expect(t, 201).O()["item"])
			week := object(aiTestCall(t, client, "get_schedule", Object{"projectId": pid, "weekStart": "2026-10-26"}, 200)["data"])
			input := Object{"projectId": pid, "revision": week["draftRevision"], "itemId": item["id"], "userId": devID, "workDate": "2026-10-29", "hours": 1.25, "requestKey": id()}
			// Concurrent duplicate writes must be one mutation even through generic handlers.
			var wg sync.WaitGroup
			responses := make(chan apiResult, 2)
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					responses <- aiTestHTTP(t, server.URL, secret, "PUT", base+"/schedule/draft", aiCopy(input, "projectId", "requestKey"), input.String("requestKey"))
				}()
			}
			wg.Wait()
			close(responses)
			replays := 0
			for resp := range responses {
				resp.expect(t, 200)
				if resp.Header.Get("Idempotency-Replayed") == "true" {
					replays++
				}
			}
			if replays != 1 {
				t.Fatal("concurrent schedule retry duplicated mutation")
			}
			updated := object(aiTestCall(t, client, "get_schedule", Object{"projectId": pid, "weekStart": "2026-10-26"}, 200)["data"])
			if updated.Int("draftRevision") != week.Int("draftRevision")+1 || len(objects(updated["draft"])) != 1 {
				t.Fatal("schedule draft not persisted once")
			}
			input["requestKey"] = id()
			aiTestCall(t, client, "set_schedule_hours", input, 409)
			input["revision"] = updated["draftRevision"]
			input["hours"] = 2.5
			input["requestKey"] = id()
			aiTestCall(t, client, "set_schedule_hours", input, 200)
			managerSecret, _ := mint(manager, "read-write")
			leader := aiTestClient(t, server.URL, managerSecret)
			preview := object(aiTestCall(t, leader, "preview_schedule_publish", Object{"projectId": pid}, 200)["data"])
			publish := Object{"projectId": pid, "revision": preview["draftRevision"], "previewToken": preview["previewToken"], "reason": "隔离验证工时", "requestKey": id()}
			aiTestCall(t, client, "publish_schedule", publish, 403)
			aiTestCall(t, leader, "publish_schedule", publish, 200)
			aiTestCall(t, leader, "get_capacity", Object{"projectId": pid, "weekStart": "2026-10-26"}, 200)
			published := object(aiTestCall(t, client, "get_schedule", Object{"projectId": pid, "weekStart": "2026-10-26"}, 200)["data"])
			if len(objects(published["published"])) != 1 || objects(published["published"])[0].String("hours") != "2.50" && objects(published["published"])[0].String("hours") != "2.5" {
				t.Fatal("hours not published")
			}
			plan := id()
			created := aiTestCall(t, client, "write_platform", args("POST /api/v1/projects/{projectId}/gantt/plans", Object{"projectId": pid}, Object{"id": plan, "name": "MCP 计划表"}), 201)
			if object(created["data"]).String("id") != plan {
				t.Fatal("generic plan create failed")
			}
			aiTestCall(t, client, "write_platform", args("GET /api/v1/projects", nil, nil), 403)
			aiTestCall(t, leader, "write_platform", args("POST /api/v1/projects/{projectId}/releases", Object{"projectId": pid}, Object{"versionLabel": "mcp-v1", "title": "MCP 交付"}), 201)
		})
		t.Run("deletion_preview_bound_to_pat_and_empty_delete_body", func(t *testing.T) {
			secret, _ := mint(manager, "read-write")
			client := aiTestClient(t, server.URL, secret)
			sub := object(aiTestCall(t, client, "write_platform", args("POST /api/v1/projects/{projectId}/subsystems", Object{"projectId": pid}, Object{"name": "MCP 可删除子系统", "description": "验证", "restricted": false, "memberIds": []string{}}), 201)["data"])
			sub = object(sub["subsystem"])
			params := Object{"projectId": pid, "subsystemId": sub["id"]}
			preview := object(aiTestCall(t, client, "read_platform", readArgs("GET /api/v1/projects/{projectId}/subsystems/{subsystemId}/deletion-preview", params, nil), 200)["data"])
			deletion := args("DELETE /api/v1/projects/{projectId}/subsystems/{subsystemId}", params, Object{"confirmName": sub["name"], "confirmationToken": preview["confirmationToken"]})
			secondSecret, _ := mint(manager, "read-write")
			second := aiTestClient(t, server.URL, secondSecret)
			aiTestCall(t, second, "write_platform", deletion, 409)
			aiTestCall(t, client, "write_platform", deletion, 204)
			if !aiTestCall(t, client, "write_platform", deletion, 204).Bool("replayed") {
				t.Fatal("delete retry failed")
			}
			child := object(object(aiTestCall(t, client, "write_platform", args("POST /api/v1/projects", nil, Object{"name": "MCP 删除项目验证", "parentId": pid}), 201)["data"])["project"])
			childParams := Object{"projectId": child["id"]}
			childPreview := object(aiTestCall(t, client, "read_platform", readArgs("GET /api/v1/projects/{projectId}/deletion-preview", childParams, nil), 200)["data"])
			deleteChild := args("DELETE /api/v1/projects/{projectId}", childParams, Object{"confirmName": child["name"], "confirmationToken": childPreview["confirmationToken"]})
			aiTestCall(t, client, "write_platform", deleteChild, 204)
			if !aiTestCall(t, client, "write_platform", deleteChild, 204).Bool("replayed") {
				t.Fatal("deleted project's receipt retained a dangling foreign key")
			}
			// The direct API must accept a genuinely empty request body.
			target, _ := mint(manager, "read")
			row := store.One(context.Background(), store.DB, "SELECT id FROM ts_ai_token WHERE token_hash=?", secretHash(target))
			aiTestHTTP(t, server.URL, secret, "DELETE", "/api/v1/ai/tokens/"+row.String("id"), nil, id()).expect(t, 204)
		})
		t.Run("attachment_retry_rechecks_revoked_subsystem_access", func(t *testing.T) {
			sub := object(manager.call("POST", base+"/subsystems", Object{"name": "MCP 受限资料", "restricted": true, "memberIds": []string{devID}}).expect(t, 201).O()["subsystem"])
			secret, _ := mint(dev, "read-write")
			client := aiTestClient(t, server.URL, secret)
			doc := object(object(aiTestCall(t, client, "create_document", Object{"projectId": pid, "subsystemId": sub["id"], "type": "MARKDOWN", "title": "受限草稿", "body": "撤权后不可回放", "requestKey": id()}, 201)["data"])["document"])
			input := Object{"projectId": pid, "documentId": doc["id"], "revision": 0, "fileName": "private.pdf", "contentBase64": base64.StdEncoding.EncodeToString([]byte("%PDF-private")), "requestKey": id()}
			aiTestCall(t, client, "upload_document_attachment", input, 201)
			manager.call("PUT", base+"/subsystems/"+sub.String("id"), Object{"name": "MCP 受限资料", "restricted": true, "memberIds": []string{peerID}}).expect(t, 200)
			aiTestCall(t, client, "upload_document_attachment", input, 404)
		})
		// Audit records must contain neither token material nor request/response bodies.
		for _, row := range store.Query(context.Background(), store.DB, "SELECT operation,path FROM ts_ai_audit_event WHERE actor_id=?", devID) {
			data, _ := json.Marshal(row)
			if bytes.Contains(data, []byte("ts_pat_")) {
				t.Fatal("audit leaked bearer secret")
			}
		}
	})
}
