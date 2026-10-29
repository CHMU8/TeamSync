package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type aiTestTransport struct{ secret string }

func (tr aiTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	copy := r.Clone(r.Context())
	copy.Header.Set("Authorization", "Bearer "+tr.secret)
	return http.DefaultTransport.RoundTrip(copy)
}

func aiTestClient(t *testing.T, endpoint, secret string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "teamsync-sdk-integration-test", Version: "1.0"}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint + "/mcp", HTTPClient: &http.Client{Transport: aiTestTransport{secret}, Timeout: 15 * time.Second}}, nil)
	if err != nil {
		t.Fatalf("MCP connection failed: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func aiTestCall(t *testing.T, client *mcp.ClientSession, name string, input Object, wantStatus int) Object {
	t.Helper()
	result, err := client.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: input})
	if err != nil {
		t.Fatalf("MCP call %s failed: %v", name, err)
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var out Object
	if err := decoder.Decode(&out); err != nil {
		t.Fatalf("tool has no structured result: %v", err)
	}
	if wantStatus >= 400 {
		if !result.IsError || out.Int("status") != int64(wantStatus) {
			t.Fatalf("%s: expected business error %d, got %s", name, wantStatus, encoded)
		}
	} else if result.IsError {
		t.Fatalf("%s returned a tool error: %s", name, encoded)
	}
	return out
}

func aiTestHTTP(t *testing.T, endpoint, secret, method, path string, body any, key string) apiResult {
	t.Helper()
	var data io.Reader
	if body != nil {
		encoded, _ := json.Marshal(body)
		data = bytes.NewReader(encoded)
	}
	r, err := http.NewRequest(method, endpoint+path, data)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+secret)
	r.Header.Set("X-Teamsync-Client", "rest-integration-test")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	encoded, _ := io.ReadAll(resp.Body)
	result := apiResult{Status: resp.StatusCode, Body: encoded, Header: resp.Header}
	var envelope Object
	d := json.NewDecoder(bytes.NewReader(encoded))
	d.UseNumber()
	if d.Decode(&envelope) == nil {
		result.Data, result.Error = envelope["data"], envelope
	}
	return result
}

func testAIConnections(t *testing.T, c config.Config, store *Store, existingAdmin *apiClient) {
	t.Run("ai_connections", func(t *testing.T) {
		server := httptest.NewServer(New(c, store))
		defer server.Close()
		admin := &apiClient{t: t, client: existingAdmin.client, url: server.URL}
		const password = "ai-isolated-test-password"
		project := object(admin.call("POST", "/api/v1/projects", Object{"name": "MCP 隔离验证项目"}).expect(t, 201).O()["project"])
		pid, base := project.String("id"), "/api/v1/projects/"+project.String("id")
		makeUser := func(role string) (*apiClient, string) {
			username := "ai" + strings.ReplaceAll(id(), "-", "")[:12]
			user := admin.call("POST", "/api/v1/users", Object{"username": username, "displayName": "AI 验证 " + role, "password": password}).expect(t, 201).O()
			if role != "OUTSIDE" {
				admin.call("POST", base+"/members", Object{"userId": user["id"], "roles": []string{role}}).expect(t, 201)
			}
			client := newAPIClient(t, server.URL)
			client.login(username, password)
			return client, user.String("id")
		}
		dev, devID := makeUser("DEVELOPMENT")
		product, _ := makeUser("PRODUCT")
		outside, outsideID := makeUser("OUTSIDE")
		mint := func(client *apiClient, mode string) (string, string) {
			created := client.call("POST", "/api/v1/ai/tokens", Object{"name": "隔离测试 " + id()[:8], "accessMode": mode, "expiresInDays": 7}).expect(t, 201).O()
			return created.String("secret"), object(created["token"]).String("id")
		}
		query := func(q string, args ...any) Object { return store.One(context.Background(), store.DB, q, args...) }
		exec := func(q string, args ...any) { store.Exec(context.Background(), store.DB, q, args...) }
		newTask := func(title string) Object {
			return Object{"projectId": pid, "type": "TASK", "title": title, "description": "真实隔离测试说明", "requestKey": id()}
		}

		t.Run("token_management_csrf_secrets_and_scopes", func(t *testing.T) {
			secret, tid := mint(dev, "read")
			// An older active connection remains manageable after many revocations.
			for i := 0; i < 101; i++ {
				exec("INSERT INTO ts_ai_token(id,user_id,name,token_prefix,token_hash,can_write,active_role,credential_revision,created_at,expires_at,revoked_at) VALUES(?,?,?,?,?,FALSE,'',0,?,?,?)", id(), devID, "历史已撤销连接", "ts_pat_history", secretHash(id()), now().Add(time.Minute), now().Add(time.Hour), now())
			}
			stored := query("SELECT token_hash,token_prefix FROM ts_ai_token WHERE id=?", tid)
			if stored.String("token_hash") != secretHash(secret) || stored.String("token_hash") == secret {
				t.Fatal("token is not stored as a digest")
			}
			listed := dev.call("GET", "/api/v1/ai/tokens", nil).expect(t, 200)
			if items := objects(listed.O()["items"]); len(items) != 100 || items[0].String("id") != tid {
				t.Fatal("revoked history hid the active credential")
			}
			if bytes.Contains(listed.Body, []byte(secret)) || bytes.Contains(listed.Body, []byte("tokenHash")) {
				t.Fatal("list leaked a credential")
			}
			outside.call("DELETE", "/api/v1/ai/tokens/"+tid, nil).expect(t, 404)
			dev.send("POST", "/api/v1/ai/tokens", strings.NewReader(`{"name":"no csrf","accessMode":"read","expiresInDays":7}`), "application/json", "").expect(t, 403)
			aiTestHTTP(t, server.URL, secret, "POST", base+"/work-items", newTask("只读拒绝写入"), id()).expect(t, 403)
			aiTestHTTP(t, server.URL, secret, "GET", "/api/v1/ai/tokens", nil, "").expect(t, 200)
			aiTestHTTP(t, server.URL, secret, "GET", "/api/v1/users", nil, "").expect(t, 403)
			aiTestHTTP(t, server.URL, secret, "POST", "/api/v1/auth/role", Object{"role": "ALL"}, id()).expect(t, 403)
			aiTestHTTP(t, server.URL, secret, "DELETE", base, nil, id()).expect(t, 403)
			session := aiTestClient(t, server.URL, secret)
			tools, err := session.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, tool := range tools.Tools {
				if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
					t.Fatal("readonly token advertises a write tool")
				}
			}
			if len(tools.Tools) != expectedReadMCPTools() {
				t.Fatalf("incomplete read tools: %d", len(tools.Tools))
			}
			who := aiTestCall(t, session, "get_current_user", Object{}, 200)
			if object(who["data"]).String("id") != devID || object(object(who["data"])["aiAccess"]).Bool("canWrite") {
				t.Fatal("token identity or scope differs from owner")
			}
			if result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_work_item", Arguments: newTask("隐藏写工具")}); err == nil && !result.IsError {
				t.Fatal("readonly client called hidden write tool")
			}
		})

		t.Run("official_client_and_legacy_protocol_handshakes", func(t *testing.T) {
			secret, _ := mint(dev, "read")
			for _, version := range []string{"2025-06-18", "2025-11-25"} {
				body, _ := json.Marshal(Object{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": Object{"protocolVersion": version, "capabilities": Object{}, "clientInfo": Object{"name": "legacy-protocol-test", "version": "1"}}})
				r, _ := http.NewRequest("POST", server.URL+"/mcp", bytes.NewReader(body))
				r.Header.Set("Authorization", "Bearer "+secret)
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Accept", "application/json, text/event-stream")
				resp, err := http.DefaultClient.Do(r)
				if err != nil {
					t.Fatal(err)
				}
				var rpc Object
				_ = json.NewDecoder(resp.Body).Decode(&rpc)
				resp.Body.Close()
				if resp.StatusCode != 200 || object(rpc["result"]).String("protocolVersion") != version {
					t.Fatalf("legacy negotiation failed for %s", version)
				}
				body = []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
				r, _ = http.NewRequest("POST", server.URL+"/mcp", bytes.NewReader(body))
				r.Header.Set("Authorization", "Bearer "+secret)
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Accept", "application/json, text/event-stream")
				r.Header.Set("MCP-Protocol-Version", version)
				resp, err = http.DefaultClient.Do(r)
				if err != nil {
					t.Fatal(err)
				}
				_ = json.NewDecoder(resp.Body).Decode(&rpc)
				resp.Body.Close()
				if resp.StatusCode != 200 || len(objects(object(rpc["result"])["tools"])) != expectedReadMCPTools() {
					t.Fatalf("legacy tool discovery failed for %s", version)
				}
			}
			client := aiTestClient(t, server.URL, secret)
			aiTestCall(t, client, "list_projects", Object{"page": 1, "size": 1}, 200)
		})

		t.Run("create_update_retry_concurrency_and_transitions", func(t *testing.T) {
			secret, tid := mint(dev, "read-write")
			client := aiTestClient(t, server.URL, secret)
			input := newTask("MCP 新任务")
			first := aiTestCall(t, client, "create_work_item", input, 200)
			item := object(object(first["data"])["item"])
			itemID := item.String("id")
			if item.String("ownerId") != devID || !first.Bool("saved") || !strings.HasSuffix(first.String("sourceUrl"), "/work-items/"+itemID) {
				t.Fatal("creation receipt missing real owner or URL")
			}
			retry := aiTestCall(t, client, "create_work_item", input, 200)
			if !retry.Bool("replayed") || object(object(retry["data"])["item"]).String("id") != itemID {
				t.Fatal("creation retry did not return original receipt")
			}
			changed := aiCopy(input)
			changed["title"] = "错误复用"
			aiTestCall(t, client, "create_work_item", changed, 409)
			if query("SELECT COUNT(*) AS n FROM ts_work_event WHERE item_id=? AND action='CREATED'", itemID).Int("n") != 1 {
				t.Fatal("duplicate creation event")
			}
			parallel := newTask("并发重试任务")
			var wg sync.WaitGroup
			ids := make(chan string, 2)
			failures := make(chan error, 2)
			for i := 0; i < 2; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					result, err := client.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_work_item", Arguments: parallel})
					if err != nil {
						failures <- err
						return
					}
					if result.IsError {
						failures <- &aiAPIError{500, Object{"message": "concurrent tool error"}}
						return
					}
					data, _ := json.Marshal(result.StructuredContent)
					var out Object
					_ = json.Unmarshal(data, &out)
					ids <- object(object(out["data"])["item"]).String("id")
				}()
			}
			wg.Wait()
			close(ids)
			close(failures)
			for err := range failures {
				t.Fatal(err)
			}
			previous := ""
			for got := range ids {
				if got == "" || (previous != "" && got != previous) {
					t.Fatal("concurrent retries created multiple items")
				}
				previous = got
			}
			patch := Object{"projectId": pid, "itemId": itemID, "revision": item["revision"], "changes": Object{"title": "更新标题"}, "requestKey": id()}
			updated := aiTestCall(t, client, "update_work_item", patch, 200)
			current := object(object(updated["data"])["item"])
			if current.String("description") != input.String("description") || current.String("ownerId") != devID {
				t.Fatal("partial update removed omitted fields")
			}
			other := aiTestCall(t, client, "update_work_item", Object{"projectId": pid, "itemId": itemID, "revision": current["revision"], "changes": Object{"description": "后续独立修改"}, "requestKey": id()}, 200)
			latest := object(object(other["data"])["item"])
			if !aiTestCall(t, client, "update_work_item", patch, 200).Bool("replayed") {
				t.Fatal("semantic retry lost receipt after another change")
			}
			if query("SELECT description,revision FROM ts_work_item WHERE id=?", itemID).String("description") != "后续独立修改" {
				t.Fatal("retry overwrote a later update")
			}
			stale := aiCopy(patch)
			stale["requestKey"] = id()
			aiTestCall(t, client, "update_work_item", stale, 409)
			started := aiTestCall(t, client, "transition_work_item", Object{"projectId": pid, "itemId": itemID, "revision": latest["revision"], "toStatus": "IN_PROGRESS", "requestKey": id()}, 200)
			active := object(object(started["data"])["item"])
			aiTestCall(t, client, "transition_work_item", Object{"projectId": pid, "itemId": itemID, "revision": active["revision"], "toStatus": "DONE", "requestKey": id()}, 403)
			comment := Object{"projectId": pid, "itemId": itemID, "body": "真实验证记录", "requestKey": id()}
			aiTestCall(t, client, "add_work_comment", comment, 200)
			if !aiTestCall(t, client, "add_work_comment", comment, 200).Bool("replayed") {
				t.Fatal("comment retry not recognized")
			}
			aiTestCall(t, client, "read_url", Object{"url": first["sourceUrl"]}, 200)
			audit := query("SELECT actor_id,operation,client_name FROM ts_ai_audit_event WHERE token_id=? AND operation='create_work_item' AND status=201 LIMIT 1", tid)
			if audit.String("actor_id") != devID || audit.String("client_name") != "teamsync-sdk-integration-test" {
				t.Fatal("AI audit lost real actor or client attribution")
			}
			aiTestHTTP(t, server.URL, secret, "POST", base+"/work-items", Object{"type": "TASK", "title": "missing key", "description": "说明", "priority": 2}, "").expect(t, 400)
		})

		t.Run("requirements_and_bugs_keep_role_and_validation_rules", func(t *testing.T) {
			devSecret, _ := mint(dev, "read-write")
			productSecret, _ := mint(product, "read-write")
			devMCP, productMCP := aiTestClient(t, server.URL, devSecret), aiTestClient(t, server.URL, productSecret)
			requirement := Object{"projectId": pid, "type": "REQUIREMENT", "title": "MCP 需求", "description": "需求范围", "requestKey": id()}
			aiTestCall(t, devMCP, "create_work_item", requirement, 403)
			result := aiTestCall(t, productMCP, "create_work_item", requirement, 200)
			if object(object(result["data"])["item"]).String("status") != "DRAFT" {
				t.Fatal("requirement skipped draft flow")
			}
			bug := Object{"projectId": pid, "type": "BUG", "title": "MCP BUG", "requestKey": id()}
			aiTestCall(t, devMCP, "create_work_item", bug, 400)
			for key, value := range (Object{"severity": "MAJOR", "environment": "隔离测试", "stepsToReproduce": "点击按钮", "expectedResult": "正常", "actualResult": "异常"}) {
				bug[key] = value
			}
			created := aiTestCall(t, devMCP, "create_work_item", bug, 200)
			if object(object(created["data"])["item"]).String("reviewerId") != devID {
				t.Fatal("BUG default reviewer changed")
			}
			aiTestCall(t, devMCP, "get_project_context", Object{"projectId": pid}, 200)
		})

		t.Run("pending_work_fixed_versions_draft_privacy_and_url_scope", func(t *testing.T) {
			secret, _ := mint(dev, "read-write")
			adminSecret, _ := mint(admin, "read")
			client, adminMCP := aiTestClient(t, server.URL, secret), aiTestClient(t, server.URL, adminSecret)
			doc := object(admin.call("POST", base+"/documents", Object{"type": "MARKDOWN", "title": "已确认标题", "body": "正式资料正文"}).expect(t, 201).O()["document"])
			docID := doc.String("id")
			path := base + "/documents/" + docID
			version := admin.call("POST", path+"/publish", Object{"revision": 0, "versionLabel": "v1", "changeSummary": "首次发布", "confirmUserIds": []string{devID}}).expect(t, 200).O()
			admin.call("PUT", path+"/draft", Object{"revision": 1, "title": "未发布新标题", "body": "private-draft-marker"}).expect(t, 200)
			for _, caller := range []*mcp.ClientSession{client, adminMCP} {
				out := aiTestCall(t, caller, "get_document", Object{"projectId": pid, "documentId": docID}, 200)
				encoded, _ := json.Marshal(out)
				if bytes.Contains(encoded, []byte("private-draft-marker")) || bytes.Contains(encoded, []byte("未发布新标题")) || !strings.HasSuffix(out.String("sourceUrl"), "/versions/"+version.String("id")) {
					t.Fatal("default document read mixed draft and published content")
				}
			}
			aiTestCall(t, client, "get_document", Object{"projectId": pid, "documentId": docID, "includeDraft": true}, 403)
			aiTestCall(t, adminMCP, "get_document", Object{"projectId": pid, "documentId": docID, "includeDraft": true}, 200)
			fixedURL := server.URL + "/projects/" + pid + "/documents/" + docID + "/versions/" + version.String("id")
			fixed := aiTestCall(t, client, "read_url", Object{"url": fixedURL}, 200)
			if object(fixed["data"]).String("body") != "正式资料正文" {
				t.Fatal("fixed version URL was not preserved")
			}
			aiTestCall(t, client, "read_url", Object{"url": "https://other.example/projects/" + pid}, 400)
			activePlan := admin.call("POST", base+"/gantt/plans", Object{"id": id(), "name": "AI 使用中计划"}).expect(t, 201).O()
			alternative := admin.call("POST", base+"/gantt/plans", Object{"id": id(), "name": "AI 备选计划"}).expect(t, 201).O()
			planURL := server.URL + "/projects/" + pid + "/plan/timeline?planId=" + alternative.String("id")
			planRead := aiTestCall(t, client, "read_url", Object{"url": planURL}, 200)
			if object(planRead["data"]).String("id") != alternative.String("id") || object(planRead["data"]).String("status") != "INACTIVE" || !strings.HasSuffix(planRead.String("sourceUrl"), "?planId="+alternative.String("id")) {
				t.Fatal("plan URL silently resolved to the active table")
			}
			defaultRead := aiTestCall(t, client, "read_url", Object{"url": server.URL + "/projects/" + pid + "/plan/timeline"}, 200)
			if object(defaultRead["data"]).String("id") != activePlan.String("id") {
				t.Fatal("default plan URL did not resolve to active table")
			}
			mine := aiTestCall(t, client, "get_my_work", Object{"projectId": pid, "size": 1}, 200)
			if object(mine["workItems"]).Int("total") < 1 || object(mine["documentTodos"]).Int("total") != 1 || len(objects(object(mine["workItems"])["items"])) != 1 {
				t.Fatal("personal work omitted tasks, todos or pagination")
			}
			todo := objects(object(mine["documentTodos"])["items"])[0]
			complete := Object{"todoId": todo["id"], "requestKey": id()}
			aiTestCall(t, client, "complete_todo", complete, 200)
			if !aiTestCall(t, client, "complete_todo", complete, 200).Bool("replayed") {
				t.Fatal("todo completion retry changed outcome")
			}
			if query("SELECT status FROM ts_todo WHERE id=?", todo["id"]).String("status") != "DONE" {
				t.Fatal("todo was not completed")
			}
			aiTestCall(t, client, "search", Object{"q": "MCP", "projectId": pid, "size": 1}, 200)
		})

		t.Run("membership_subsystem_revocation_expiry_and_account_credentials", func(t *testing.T) {
			secret, tid := mint(dev, "read")
			outsiderSecret, outsiderToken := mint(outside, "read")
			client, stranger := aiTestClient(t, server.URL, secret), aiTestClient(t, server.URL, outsiderSecret)
			aiTestCall(t, stranger, "get_project_context", Object{"projectId": pid}, 404)
			adminID := admin.call("GET", "/api/v1/auth/me", nil).expect(t, 200).O().String("id")
			private := object(admin.call("POST", base+"/subsystems", Object{"name": "MCP 私有范围", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"]).String("id")
			admin.call("PUT", base+"/subsystems/"+private, Object{"name": "MCP 私有范围", "restricted": true, "memberIds": []string{adminID, devID}}).expect(t, 200)
			aiTestCall(t, client, "get_project_context", Object{"projectId": pid, "subsystemId": private}, 200)
			admin.call("PUT", base+"/subsystems/"+private, Object{"name": "MCP 私有范围", "restricted": true, "memberIds": []string{adminID}}).expect(t, 200)
			aiTestCall(t, client, "get_project_context", Object{"projectId": pid, "subsystemId": private}, 404)
			exec("UPDATE ts_ai_token SET expires_at=? WHERE id=?", now().Add(-time.Minute), tid)
			aiTestHTTP(t, server.URL, secret, "GET", "/api/v1/auth/me", nil, "").expect(t, 401)
			outside.call("DELETE", "/api/v1/ai/tokens/"+outsiderToken, nil).expect(t, 204)
			aiTestHTTP(t, server.URL, outsiderSecret, "GET", "/api/v1/auth/me", nil, "").expect(t, 401)
			fresh, _ := mint(outside, "read")
			admin.call("PUT", "/api/v1/users/"+outsideID+"/enabled", Object{"enabled": false}).expect(t, 200)
			aiTestHTTP(t, server.URL, fresh, "GET", "/api/v1/auth/me", nil, "").expect(t, 401)
			admin.call("PUT", "/api/v1/users/"+outsideID+"/enabled", Object{"enabled": true}).expect(t, 200)
			pwClient, pwID := makeUser("OUTSIDE")
			before, _ := mint(pwClient, "read")
			admin.call("POST", "/api/v1/users/"+pwID+"/reset-password", Object{"password": "new-isolated-test-password"}).expect(t, 204)
			aiTestHTTP(t, server.URL, before, "GET", "/api/v1/auth/me", nil, "").expect(t, 401)
		})
	})
}
