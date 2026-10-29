package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/config"
	"golang.org/x/crypto/bcrypt"
)

type apiClient struct {
	t      *testing.T
	client *http.Client
	url    string
}
type apiResult struct {
	Status int
	Data   any
	Error  Object
	Body   []byte
	Header http.Header
}

func object(value any) Object {
	switch o := value.(type) {
	case Object:
		return o
	case map[string]any:
		return Object(o)
	}
	return nil
}
func objects(value any) Rows {
	out := Rows{}
	if values, ok := value.([]any); ok {
		for _, v := range values {
			out = append(out, object(v))
		}
	}
	return out
}
func (result apiResult) O() Object { return object(result.Data) }
func (result apiResult) expect(t *testing.T, status int) apiResult {
	t.Helper()
	if result.Status != status {
		t.Fatalf("HTTP %d expected %d: %s", result.Status, status, result.Body)
	}
	return result
}
func (c *apiClient) send(method, path string, body io.Reader, kind, csrf string) apiResult {
	c.t.Helper()
	r, err := http.NewRequest(method, c.url+path, body)
	if err != nil {
		c.t.Fatal(err)
	}
	if kind != "" {
		r.Header.Set("Content-Type", kind)
	}
	if csrf != "" {
		r.Header.Set("X-CSRF-TOKEN", csrf)
	}
	response, err := c.client.Do(r)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	result := apiResult{Status: response.StatusCode, Body: data, Header: response.Header}
	var envelope Object
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if d.Decode(&envelope) == nil {
		result.Data = envelope["data"]
		result.Error = envelope
	}
	return result
}
func (c *apiClient) token() string {
	return c.send("GET", "/api/v1/auth/csrf", nil, "", "").expect(c.t, 200).O().String("token")
}
func (c *apiClient) call(method, path string, body any) apiResult {
	c.t.Helper()
	var content io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		content = bytes.NewReader(data)
	}
	csrf := ""
	if method != "GET" && method != "HEAD" {
		csrf = c.token()
	}
	return c.send(method, path, content, "application/json", csrf)
}
func (c *apiClient) login(username, password string) {
	c.t.Helper()
	body := url.Values{"username": {username}, "password": {password}}.Encode()
	c.send("POST", "/api/v1/auth/login", strings.NewReader(body), "application/x-www-form-urlencoded", c.token()).expect(c.t, 204)
}
func (c *apiClient) upload(method, path string, payload any, field, name string, data []byte) apiResult {
	c.t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if payload != nil {
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", `form-data; name="payload"; filename="payload.json"`)
		header.Set("Content-Type", "application/json")
		part, err := writer.CreatePart(header)
		if err != nil {
			c.t.Fatal(err)
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			c.t.Fatal(err)
		}
		_, err = part.Write(encoded)
		if err != nil {
			c.t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile(field, name)
	if err != nil {
		c.t.Fatal(err)
	}
	_, err = part.Write(data)
	if err != nil {
		c.t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		c.t.Fatal(err)
	}
	return c.send(method, path, &body, writer.FormDataContentType(), c.token())
}
func newAPIClient(t *testing.T, server string) *apiClient {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &apiClient{t: t, url: server, client: &http.Client{Jar: jar, Timeout: 15 * time.Second}}
}

// Tests can only write into explicitly named, loopback disposable databases.
func TestRealDatabaseBusinessFlows(t *testing.T) {
	vendor, raw := os.Getenv("TEAMSYNC_TEST_DATABASE"), os.Getenv("TEAMSYNC_TEST_DB_URL")
	if raw == "" {
		t.Skip("set TEAMSYNC_TEST_DB_* to run isolated PostgreSQL/MySQL business tests")
	}
	u, err := url.Parse(strings.TrimPrefix(raw, "jdbc:"))
	if err != nil || !contains([]string{"127.0.0.1", "localhost", "::1"}, u.Hostname()) || !strings.HasPrefix(u.Path, "/teamsync_test_") {
		t.Fatal("integration tests require a loopback teamsync_test_* database")
	}
	if !contains([]string{"postgresql", "mysql"}, vendor) {
		t.Fatal("test vendor must be postgresql or mysql")
	}
	c := config.Config{Vendor: vendor, URL: raw, User: os.Getenv("TEAMSYNC_TEST_DB_USERNAME"), Password: os.Getenv("TEAMSYNC_TEST_DB_PASSWORD"), MigrationUser: os.Getenv("TEAMSYNC_TEST_DB_USERNAME"), MigrationPassword: os.Getenv("TEAMSYNC_TEST_DB_PASSWORD"), MigrationSQL: "SELECT 1", PoolSize: 2, FileDir: t.TempDir(), SessionTTL: 30 * time.Minute, Environment: "test"}
	if directory := os.Getenv("TEAMSYNC_TEST_FILE_DIR"); directory != "" {
		absolute, err := filepath.Abs(directory)
		if err != nil || !strings.HasPrefix(filepath.Base(filepath.Dir(absolute)), "teamsync-dbcheck-") || filepath.Base(absolute) != vendor+"-files" {
			t.Fatal("test files must belong to an isolated teamsync-dbcheck directory")
		}
		if err := os.MkdirAll(absolute, 0700); err != nil {
			t.Fatal(err)
		}
		c.FileDir = absolute
		if os.Getenv("TEAMSYNC_KEEP_TEST_FILES") != "true" {
			t.Cleanup(func() { os.RemoveAll(absolute) })
		}
	}
	c.DSN, err = config.ConnectionString(c.Vendor, c.URL, c.User, c.Password)
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(c); err != nil {
		t.Fatal(err)
	}
	store, err := Open(c)
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	ctx := context.Background()
	one := func(q string, args ...any) Object { return store.One(ctx, store.DB, q, args...) }
	exec := func(q string, args ...any) { store.Exec(ctx, store.DB, q, args...) }
	beforeUsers := one("SELECT COUNT(*) AS total FROM ts_user").Int("total")
	if beforeUsers != 0 {
		t.Fatal("integration database must be empty after schema migrations")
	}
	server := httptest.NewServer(New(c, store))
	defer server.Close()
	if one("SELECT COUNT(*) AS total FROM ts_user").Int("total") != 0 {
		t.Fatal("normal application startup created development users")
	}
	const password = "local-test&password=only"
	if err := Bootstrap(c, "platform", password, "测试管理员"); err != nil {
		t.Fatal(err)
	}
	adminID := one("SELECT id FROM ts_user WHERE username='platform'").String("id")
	admin := newAPIClient(t, server.URL)
	admin.login("platform", password)
	outsider := admin.call("POST", "/api/v1/users", Object{"username": "otheradmin", "displayName": "其他平台管理员", "password": password}).expect(t, 201).O()
	admin.call("PUT", "/api/v1/users/"+outsider.String("id")+"/platform-admin", Object{"platformAdmin": true}).expect(t, 200)
	users := map[string]string{}
	clients := map[string]*apiClient{}
	for _, role := range []string{"PRODUCT", "DEVELOPMENT", "TEST", "DESIGN", "MANAGER"} {
		name := "go" + strings.ToLower(role)
		account := admin.call("POST", "/api/v1/users", Object{"username": name, "displayName": role, "password": password}).expect(t, 201).O()
		users[role] = account.String("id")
		client := newAPIClient(t, server.URL)
		client.login(name, password)
		clients[role] = client
	}
	developer, tester, product, designer, manager := clients["DEVELOPMENT"], clients["TEST"], clients["PRODUCT"], clients["DESIGN"], clients["MANAGER"]
	project := admin.call("POST", "/api/v1/projects", Object{"name": "Go 业务验证项目", "priority": 1}).expect(t, 201).O()
	pid := object(project["project"]).String("id")
	projectBase := "/api/v1/projects/" + pid
	for role, user := range users {
		admin.call("POST", projectBase+"/members", Object{"userId": user, "roles": []string{role}}).expect(t, 201)
	}
	base := projectBase + "/work-items"
	docBase := projectBase + "/documents"
	schedule := projectBase + "/schedule"
	makeWork := func(client *apiClient, input Object) Object {
		client.t = t
		return object(client.call("POST", base, input).expect(t, 201).O()["item"])
	}
	taskInput := func(title string) Object {
		return Object{"type": "TASK", "title": title, "description": "真实隔离测试任务说明", "priority": 2, "ownerId": users["DEVELOPMENT"], "reviewerId": users["TEST"]}
	}
	transition := func(client *apiClient, w Object, to string, extra Object) Object {
		client.t = t
		body := Object{"toStatus": to, "revision": w["revision"]}
		for key, value := range extra {
			body[key] = value
		}
		return object(client.call("POST", base+"/"+w.String("id")+"/transition", body).expect(t, 200).O()["item"])
	}
	t.Run("administrator_role_switch_is_scoped_rotated_and_session_local", func(t *testing.T) {
		originalTest := admin.t
		admin.t = t
		defer func() {
			admin.call("POST", "/api/v1/auth/role", Object{"role": "ALL"}).expect(t, 200)
			admin.t = originalTest
		}()
		initial := admin.call("GET", "/api/v1/auth/me", nil).expect(t, 200).O()
		if !initial.Bool("canSwitchRole") || initial.String("activeRole") != "ALL" || len(objects(initial["roleOptions"])) != 6 {
			t.Fatal("administrator role menu is incomplete")
		}
		designer.call("POST", "/api/v1/auth/role", Object{"role": "ALL", "platformAdmin": true}).expect(t, 403)
		admin.call("POST", "/api/v1/auth/role", Object{"role": "TEACHER"}).expect(t, 400)
		second := newAPIClient(t, server.URL)
		second.login("platform", password)
		roleProject := object(admin.call("POST", "/api/v1/projects", Object{"name": "管理员角色验证"}).expect(t, 201).O()["project"]).String("id")
		roleBase := "/api/v1/projects/" + roleProject
		for role, user := range users {
			admin.call("POST", roleBase+"/members", Object{"userId": user, "roles": []string{role}}).expect(t, 201)
		}
		admin.call("PUT", roleBase+"/members/"+adminID+"/roles", Object{"roles": []string{"DESIGN"}}).expect(t, 200)
		if len(admin.call("GET", roleBase, nil).expect(t, 200).O().Strings("roles")) != 5 {
			t.Fatal("administrator lacks all roles in an accessible project")
		}
		draft := object(manager.call("POST", roleBase+"/documents", Object{"type": "MARKDOWN", "title": "其他成员草稿", "body": "仅作者和经理可读"}).expect(t, 201).O()["document"]).String("id")
		hasID := func(rows Rows, target string) bool {
			for _, row := range rows {
				if row.String("id") == target {
					return true
				}
			}
			return false
		}
		if !hasID(objects(admin.call("GET", roleBase+"/documents", nil).expect(t, 200).O()["items"]), draft) {
			t.Fatal("all-role administrator cannot see manager-visible drafts")
		}
		oldToken := admin.token()
		serverURL, _ := url.Parse(server.URL)
		oldCookies := admin.client.Jar.Cookies(serverURL)
		view := admin.call("POST", "/api/v1/auth/role", Object{"role": "DESIGN"}).expect(t, 200).O()
		if view.String("id") != adminID || view.String("username") != "platform" || view.String("roleAccountName") != "admin_ui" || view.Bool("platformAdmin") || !view.Bool("canSwitchRole") {
			t.Fatal("role switch changed the account identity")
		}
		if admin.client.Jar.Cookies(serverURL)[0].Value == oldCookies[0].Value {
			t.Fatal("role switch did not rotate session")
		}
		stale := newAPIClient(t, server.URL)
		stale.client.Jar.SetCookies(serverURL, oldCookies)
		stale.call("GET", "/api/v1/auth/me", nil).expect(t, 401)
		admin.send("POST", "/api/v1/auth/role", strings.NewReader(`{"role":"ALL"}`), "application/json", oldToken).expect(t, 403)
		if !reflect.DeepEqual(admin.call("GET", roleBase, nil).expect(t, 200).O().Strings("roles"), []string{"DESIGN"}) {
			t.Fatal("selected UI role retained stored manager permissions")
		}
		if second.call("GET", "/api/v1/auth/me", nil).expect(t, 200).O().String("activeRole") != "ALL" {
			t.Fatal("role switch changed another login session")
		}
		admin.call("GET", "/api/v1/users", nil).expect(t, 403)
		admin.call("GET", roleBase+"/schedule/capacity?weekStart=2026-10-05", nil).expect(t, 403)
		admin.call("POST", "/api/v1/projects", Object{"name": "UI 无权创建顶层"}).expect(t, 403)
		admin.call("POST", roleBase+"/documents", Object{"type": "UI", "title": "UI 稿", "linkUrl": "https://example.org/design", "linkKind": "LIVE"}).expect(t, 201)
		admin.call("POST", roleBase+"/documents", Object{"type": "API", "title": "越权接口", "openApiSource": `{"openapi":"3.1.0","info":{"title":"test","version":"v1"},"paths":{}}`}).expect(t, 403)
		admin.call("POST", roleBase+"/work-items", Object{"type": "REQUIREMENT", "title": "UI 越权需求", "description": "需求", "acceptanceCriteria": "标准", "priority": 2}).expect(t, 403)
		if hasID(objects(admin.call("GET", roleBase+"/documents", nil).expect(t, 200).O()["items"]), draft) {
			t.Fatal("UI view leaked another member's unpublished draft")
		}
		for _, member := range objects(admin.call("GET", roleBase+"/members", nil).expect(t, 200).Data) {
			if member.String("id") == adminID && (!reflect.DeepEqual(member.Strings("assignedRoles"), []string{"DESIGN"}) || len(member.Strings("roles")) != 5) {
				t.Fatal("role switch modified persisted project grants")
			}
		}
		admin.call("POST", "/api/v1/auth/role", Object{"role": "DEVELOPMENT"}).expect(t, 200)
		admin.call("POST", roleBase+"/documents", Object{"type": "API", "title": "研发接口", "openApiSource": `{"openapi":"3.1.0","info":{"title":"test","version":"v1"},"paths":{}}`}).expect(t, 201)
		admin.call("POST", "/api/v1/auth/role", Object{"role": "PRODUCT"}).expect(t, 200)
		requirement := object(admin.call("POST", roleBase+"/work-items", Object{"type": "REQUIREMENT", "title": "管理员产品需求", "description": "需求说明", "acceptanceCriteria": "验收标准", "priority": 2, "ownerId": users["PRODUCT"]}).expect(t, 201).O()["item"])
		product.call("POST", roleBase+"/work-items/"+requirement.String("id")+"/transition", Object{"toStatus": "IN_REVIEW", "revision": requirement["revision"]}).expect(t, 200)
		if !hasID(objects(admin.call("GET", "/api/v1/work-items/mine", nil).expect(t, 200).O()["items"]), requirement.String("id")) {
			t.Fatal("product role did not receive its review queue")
		}
		admin.call("POST", "/api/v1/auth/role", Object{"role": "DESIGN"}).expect(t, 200)
		if hasID(objects(admin.call("GET", "/api/v1/work-items/mine", nil).expect(t, 200).O()["items"]), requirement.String("id")) {
			t.Fatal("UI role retained product review queue")
		}
		admin.call("POST", "/api/v1/auth/role", Object{"role": "TEST"}).expect(t, 200)
		bug := object(admin.call("POST", roleBase+"/work-items", Object{"type": "BUG", "status": "VERIFYING", "fixSummary": "历史修复", "fixVersion": "v1", "title": "管理员测试缺陷", "priority": 1, "severity": "MAJOR", "environment": "隔离环境", "stepsToReproduce": "操作步骤", "expectedResult": "正常", "actualResult": "异常", "ownerId": users["DEVELOPMENT"]}).expect(t, 201).O()["item"])
		admin.call("POST", roleBase+"/work-items/"+bug.String("id")+"/transition", Object{"toStatus": "READY_TO_DEPLOY", "revision": bug["revision"], "verificationNote": "测试角色回归通过"}).expect(t, 200)
		admin.call("POST", "/api/v1/auth/role", Object{"role": "MANAGER"}).expect(t, 200)
		admin.call("GET", roleBase+"/schedule/capacity?weekStart=2026-10-05", nil).expect(t, 200)
		child := object(admin.call("POST", "/api/v1/projects", Object{"name": "角色视图子项目", "parentId": roleProject}).expect(t, 201).O()["project"]).String("id")
		if one("SELECT COUNT(*) AS total FROM ts_project_role WHERE project_id=? AND user_id=?", child, adminID).Int("total") != 1 || one("SELECT role_code FROM ts_project_role WHERE project_id=? AND user_id=?", child, adminID).String("role_code") != "DESIGN" {
			t.Fatal("child project inherited temporary administrator role instead of stored grants")
		}
		admin.call("POST", "/api/v1/auth/role", Object{"role": "ALL"}).expect(t, 200)
		admin.call("GET", "/api/v1/users", nil).expect(t, 200)
		if one("SELECT COUNT(*) AS total FROM ts_project_role WHERE project_id=? AND user_id=?", roleProject, adminID).Int("total") != 1 {
			t.Fatal("switching roles rewrote project membership")
		}
		if one("SELECT COUNT(*) AS total FROM ts_account_audit WHERE actor_id=? AND action='ADMIN_ROLE_SWITCHED_DESIGN'", adminID).Int("total") < 1 {
			t.Fatal("switch audit did not retain real actor identity")
		}
	})
	t.Run("administrator_role_revocation_removes_switching_and_elevation", func(t *testing.T) {
		created := admin.call("POST", "/api/v1/users", Object{"username": "roleadmin", "displayName": "角色撤权测试", "password": password}).expect(t, 201).O()
		uid := created.String("id")
		admin.call("PUT", "/api/v1/users/"+uid+"/platform-admin", Object{"platformAdmin": true}).expect(t, 200)
		admin.call("POST", projectBase+"/members", Object{"userId": uid, "roles": []string{"DESIGN"}}).expect(t, 201)
		actor := newAPIClient(t, server.URL)
		actor.login("roleadmin", password)
		actor.call("POST", "/api/v1/auth/role", Object{"role": "PRODUCT"}).expect(t, 200)
		admin.call("PUT", "/api/v1/users/"+uid+"/platform-admin", Object{"platformAdmin": false}).expect(t, 200)
		view := actor.call("GET", "/api/v1/auth/me", nil).expect(t, 200).O()
		if view.Bool("canSwitchRole") || view.String("activeRole") != "" {
			t.Fatal("revoked administrator retained role switching")
		}
		actor.call("POST", "/api/v1/auth/role", Object{"role": "ALL"}).expect(t, 403)
		if !reflect.DeepEqual(actor.call("GET", projectBase, nil).expect(t, 200).O().Strings("roles"), []string{"DESIGN"}) {
			t.Fatal("revoked administrator retained effective role escalation")
		}
		admin.call("DELETE", projectBase+"/members/"+uid, nil).expect(t, 204)
	})
	t.Run("migration_is_repeatable_and_bootstrap_preserves_accounts", func(t *testing.T) {
		table := "flyway_schema_history"
		if vendor == "postgresql" {
			table = "teamsync_meta." + table
		}
		exec("INSERT INTO " + table + "(installed_rank,version,description,type,script,checksum,installed_by,execution_time,success) VALUES(-1,NULL,'<< Flyway Schema Creation >>','SCHEMA','teamsync_meta,teamsync',NULL,'test',0,TRUE)")
		if err := Migrate(c); err != nil {
			t.Fatal(err)
		}
		versions, err := filepath.Glob("../../migrations/" + vendor + "/V*.sql")
		if err != nil {
			t.Fatal(err)
		}
		if one("SELECT COUNT(*) AS total FROM "+table).Int("total") != int64(len(versions)+1) || one("SELECT COUNT(*) AS total FROM "+table+" WHERE version IS NOT NULL").Int("total") != int64(len(versions)) {
			t.Fatal("schema history changed")
		}
		if err := Bootstrap(c, "shouldnotappear", "unused-password", "不应创建"); err != nil {
			t.Fatal(err)
		}
		if one("SELECT COUNT(*) AS total FROM ts_user WHERE username='shouldnotappear'").Int("total") != 0 {
			t.Fatal("bootstrap rewrote nonempty database")
		}
	})
	t.Run("anonymous_reads_and_missing_csrf_are_rejected", func(t *testing.T) {
		guest := newAPIClient(t, server.URL)
		guest.send("GET", "/api/v1/projects", nil, "", "").expect(t, 401)
		guest.send("POST", "/api/v1/auth/login", strings.NewReader("username=platform&password=bad"), "application/x-www-form-urlencoded", "").expect(t, 403)
		guest.call("GET", "/api/v1/system/info", nil).expect(t, 200)
		if strings.Contains(string(admin.call("GET", "/api/v1/auth/me", nil).expect(t, 200).Body), "password") {
			t.Fatal("password leaked")
		}
	})
	t.Run("registration_creates_unassigned_member", func(t *testing.T) {
		guest := newAPIClient(t, server.URL)
		account := guest.call("POST", "/api/v1/auth/register", Object{"username": "goregistered", "displayName": "注册成员", "password": "123456"}).expect(t, 201).O()
		if account.Bool("platformAdmin") {
			t.Fatal("registration elevated privileges")
		}
		guest.login("goregistered", "123456")
		if guest.call("GET", "/api/v1/projects", nil).expect(t, 200).O().Int("total") != 0 {
			t.Fatal("registration joined project")
		}
		guest.call("GET", "/api/v1/users", nil).expect(t, 403)
		guest.call("POST", "/api/v1/auth/register", Object{"username": "goregistered", "displayName": "重复", "password": "123456"}).expect(t, 409)
	})
	t.Run("platform_admin_and_project_manager_do_not_bypass_scope", func(t *testing.T) {
		designer.call("POST", "/api/v1/projects", Object{"name": "无权创建"}).expect(t, 403)
		unassigned := newAPIClient(t, server.URL)
		unassigned.login("goregistered", "123456")
		uid := one("SELECT id FROM ts_user WHERE username='goregistered'").String("id")
		admin.call("PUT", "/api/v1/users/"+uid+"/platform-admin", Object{"platformAdmin": true}).expect(t, 200)
		unassigned.call("GET", projectBase, nil).expect(t, 404)
	})
	t.Run("project_tree_inherits_members_and_protects_archive_order", func(t *testing.T) {
		child := manager.call("POST", "/api/v1/projects", Object{"parentId": pid, "name": "Go 子项目"}).expect(t, 201).O()
		childID := object(child["project"]).String("id")
		developer.call("GET", "/api/v1/projects/"+childID, nil).expect(t, 200)
		admin.call("POST", projectBase+"/archive", Object{"revision": 0}).expect(t, 409)
		manager.call("POST", "/api/v1/projects/"+childID+"/archive", Object{"revision": 0}).expect(t, 200)
		if len(objects(admin.call("GET", "/api/v1/projects/tree", nil).expect(t, 200).Data)) < 2 {
			t.Fatal("tree missing child")
		}
	})
	private := admin.call("POST", projectBase+"/subsystems", Object{"name": "受限子系统", "restricted": true, "memberIds": []string{adminID, users["PRODUCT"], users["DEVELOPMENT"], users["TEST"]}}).expect(t, 201).O()
	sid := object(private["subsystem"]).String("id")
	t.Run("restricted_subsystem_requires_explicit_grant", func(t *testing.T) {
		manager.call("GET", projectBase+"/subsystems/"+sid, nil).expect(t, 404)
		manager.call("GET", projectBase+"/subsystems/manage", nil).expect(t, 200)
		developer.call("GET", projectBase+"/subsystems/"+sid, nil).expect(t, 200)
		designer.call("GET", projectBase+"/subsystems/"+sid, nil).expect(t, 404)
	})
	publishedDoc, publishedVersion := "", ""
	t.Run("fixed_document_versions_comments_and_inbox", func(t *testing.T) {
		created := product.call("POST", docBase, Object{"type": "MARKDOWN", "title": "稳定发布稿", "body": "第一版正文"}).expect(t, 201).O()
		publishedDoc = object(created["document"]).String("id")
		path := docBase + "/" + publishedDoc
		v := product.call("POST", path+"/publish", Object{"revision": 0, "versionLabel": "v1", "changeSummary": "首次发布", "confirmUserIds": []string{users["DEVELOPMENT"]}}).expect(t, 200).O()
		publishedVersion = v.String("id")
		product.call("PUT", path+"/draft", Object{"revision": 1, "title": "未发布标题", "body": "未发布正文"}).expect(t, 200)
		visible := developer.call("GET", path, nil).expect(t, 200).O()
		if object(visible["document"]).String("title") != "稳定发布稿" || visible["draft"] != nil {
			t.Fatal("draft leaked to reader")
		}
		commentBody := Object{"body": "需要检查的讨论", "requestKey": "go-comment-001", "mentionUserIds": []string{users["DEVELOPMENT"]}}
		comment := product.call("POST", path+"/comments", commentBody).expect(t, 201).O()
		retry := product.call("POST", path+"/comments", commentBody).expect(t, 201).O()
		if retry.String("id") != comment.String("id") {
			t.Fatal("comment duplicated")
		}
		commentBody["body"] = "changed"
		product.call("POST", path+"/comments", commentBody).expect(t, 409)
		developer.call("POST", path+"/comments/"+comment.String("id")+"/resolve", Object{"resolved": true}).expect(t, 403)
		product.call("POST", path+"/comments/"+comment.String("id")+"/resolve", Object{"resolved": true}).expect(t, 200)
		counts := developer.call("GET", "/api/v1/inbox/counts", nil).expect(t, 200).O()
		if counts.Int("openTodos") < 2 || counts.Int("unreadNotifications") < 2 {
			t.Fatal("publication and mention notifications missing")
		}
		todos := objects(developer.call("GET", "/api/v1/inbox/todos?status=OPEN", nil).expect(t, 200).O()["items"])
		developer.call("POST", "/api/v1/inbox/todos/"+todos[0].String("id")+"/complete", nil).expect(t, 204)
		designer.call("POST", "/api/v1/inbox/todos/"+todos[0].String("id")+"/complete", nil).expect(t, 404)
	})
	t.Run("attachments_and_openapi_keep_scope_and_immutable_versions", func(t *testing.T) {
		doc := admin.call("POST", docBase, Object{"subsystemId": sid, "type": "API", "title": "接口契约", "openApiSource": "openapi: 3.1.0\ninfo: {title: Test, version: v1}\npaths: {}\n"}).expect(t, 201).O()
		docID := object(doc["document"]).String("id")
		path := docBase + "/" + docID
		png := []byte{0x89, 'P', 'N', 'G', 13, 10, 26, 10, 0, 0, 0, 0}
		file := admin.upload("POST", path+"/attachments?revision=0", nil, "file", "中文.png", png).expect(t, 201).O()
		fid := file.String("id")
		preview := path + "/attachments/" + fid + "/preview"
		developer.call("GET", preview, nil).expect(t, 404)
		version := admin.call("POST", path+"/publish", Object{"revision": 1, "versionLabel": "v1", "changeSummary": "契约发布"}).expect(t, 200).O()
		admin.call("POST", path+"/comments", Object{"body": "恢复演练正式资料评论", "requestKey": "go-recovery-comment"}).expect(t, 201)
		download := developer.call("GET", preview, nil).expect(t, 200)
		if !bytes.Equal(download.Body, png) || download.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatal("attachment bytes or headers changed")
		}
		designer.call("GET", preview, nil).expect(t, 404)
		admin.call("DELETE", path+"/attachments/"+fid+"?revision=2", nil).expect(t, 404)
		export := developer.call("GET", path+"/versions/"+version.String("id")+"/openapi", nil).expect(t, 200)
		if !strings.Contains(string(export.Body), `"openapi":"3.1.0"`) {
			t.Fatal("OpenAPI export changed")
		}
		admin.call("PUT", path+"/draft", Object{"revision": 2, "title": "bad", "openApiSource": `{"openapi":"3.1.0","info":{"title":"bad","version":"v1"},"paths":{},"$ref":"https://example.org"}`}).expect(t, 400)
	})
	t.Run("requirement_flows_through_product_review", func(t *testing.T) {
		input := Object{"type": "REQUIREMENT", "title": "需求验收", "description": "需求说明", "acceptanceCriteria": "明确的验收标准", "priority": 1, "reviewerId": users["PRODUCT"]}
		w := makeWork(product, input)
		w = transition(product, w, "IN_REVIEW", nil)
		w = transition(admin, w, "CONFIRMED", nil)
		w = transition(product, w, "IN_PROGRESS", nil)
		w = transition(product, w, "IN_ACCEPTANCE", nil)
		w = transition(product, w, "DONE", nil)
		if w.String("status") != "DONE" {
			t.Fatal("requirement did not complete")
		}
	})
	t.Run("assigned_task_reviewer_receives_queue_and_approval", func(t *testing.T) {
		w := makeWork(developer, taskInput("任务验收"))
		w = transition(developer, w, "IN_PROGRESS", nil)
		w = transition(developer, w, "IN_ACCEPTANCE", nil)
		developer.call("POST", base+"/"+w.String("id")+"/transition", Object{"revision": w["revision"], "toStatus": "DONE"}).expect(t, 403)
		mine := objects(tester.call("GET", "/api/v1/work-items/mine", nil).expect(t, 200).O()["items"])
		found := false
		for _, item := range mine {
			found = found || item.String("id") == w.String("id")
		}
		if !found {
			t.Fatal("review queue missing task")
		}
		w = transition(tester, w, "DONE", nil)
		developer.call("PUT", base+"/"+w.String("id"), taskInput("结束后修改")).expect(t, 409)
	})
	t.Run("every_business_role_can_reassign_reported_tasks", func(t *testing.T) {
		for role, client := range clients {
			w := makeWork(client, taskInput("角色分派 "+role))
			input := taskInput("角色修改 " + role)
			input["revision"] = w["revision"]
			input["ownerId"] = users[role]
			client.call("PUT", base+"/"+w.String("id"), input).expect(t, 200)
		}
	})
	t.Run("bug_fix_requires_reproducible_evidence_and_regression", func(t *testing.T) {
		input := Object{"type": "BUG", "title": "缺陷修复", "priority": 0, "severity": "MAJOR", "ownerId": users["DEVELOPMENT"], "reviewerId": users["TEST"], "environment": "隔离环境", "stepsToReproduce": "步骤", "expectedResult": "预期", "actualResult": "实际"}
		w := makeWork(tester, input)
		developer.call("POST", base+"/"+w.String("id")+"/transition", Object{"revision": w["revision"], "toStatus": "TRIAGE"}).expect(t, 403)
		w = transition(developer, w, "FIXING", nil)
		developer.call("POST", base+"/"+w.String("id")+"/transition", Object{"revision": w["revision"], "toStatus": "VERIFYING"}).expect(t, 400)
		w = transition(developer, w, "VERIFYING", Object{"fixSummary": "修复说明", "fixVersion": "v1"})
		tester.call("POST", base+"/"+w.String("id")+"/transition", Object{"revision": w["revision"], "toStatus": "READY_TO_DEPLOY"}).expect(t, 400)
		w = transition(tester, w, "READY_TO_DEPLOY", Object{"verificationNote": "真实回归记录"})
		tester.call("POST", base+"/"+w.String("id")+"/transition", Object{"revision": w["revision"], "toStatus": "CLOSED"}).expect(t, 403)
		w = transition(developer, w, "CLOSED", nil)
		w = transition(tester, w, "NEW", Object{"note": "再次复现"})
		if w.String("verificationNote") == "" {
			t.Fatal("regression record lost")
		}
	})
	t.Run("dependencies_are_acyclic_and_document_links_pin_versions", func(t *testing.T) {
		a, b := makeWork(developer, taskInput("前置任务")), makeWork(developer, taskInput("后置任务"))
		admin.call("POST", base+"/"+b.String("id")+"/dependencies", Object{"predecessorId": a["id"]}).expect(t, 200)
		admin.call("POST", base+"/"+a.String("id")+"/dependencies", Object{"predecessorId": b["id"]}).expect(t, 409)
		linked := developer.call("POST", base+"/"+a.String("id")+"/document-links", Object{"documentId": publishedDoc, "versionId": publishedVersion}).expect(t, 200).O()
		if objects(linked["documents"])[0].String("versionId") != publishedVersion {
			t.Fatal("document version not pinned")
		}
		input := taskInput("不能指向自己")
		input["parentId"] = a["id"]
		input["revision"] = a["revision"]
		developer.call("PUT", base+"/"+a.String("id"), input).expect(t, 400)
	})
	t.Run("compose_commits_images_and_rolls_back_invalid_batches", func(t *testing.T) {
		fileID := id()
		input := taskInput("原子附件保存")
		input["description"] = "正文 ![image](teamsync-pending:" + fileID + ")"
		payload := Object{"item": input, "files": []Object{{"id": fileID, "inline": true}}}
		png := []byte{0x89, 'P', 'N', 'G', 0, 0, 0, 0, 0, 0, 0, 0}
		created := developer.upload("POST", base+"/with-attachments", payload, "files", "image.png", png).expect(t, 201).O()
		w := object(created["item"])
		if strings.Contains(w.String("description"), "teamsync-pending:") || len(objects(created["attachments"])) != 1 {
			t.Fatal("inline image was not committed")
		}
		rowsBefore := one("SELECT COUNT(*) AS total FROM ts_work_item").Int("total")
		filesBefore, _ := os.ReadDir(c.FileDir)
		input["title"] = "须完整回滚"
		developer.upload("POST", base+"/with-attachments", payload, "files", "bad.txt", []byte("valid UTF-8 but not image")).expect(t, 400)
		filesAfter, _ := os.ReadDir(c.FileDir)
		if one("SELECT COUNT(*) AS total FROM ts_work_item").Int("total") != rowsBefore || len(filesBefore) != len(filesAfter) {
			t.Fatal("invalid upload left item or file behind")
		}
	})
	monday := weekMonday(time.Now().UTC())
	day := monday.Format("2006-01-02")
	planItem := makeWork(developer, taskInput("正式排期任务"))
	t.Run("schedule_versions_capacity_and_cross_project_conflicts", func(t *testing.T) {
		developer.call("PUT", schedule+"/draft", Object{"revision": 0, "itemId": planItem["id"], "userId": users["DEVELOPMENT"], "workDate": day, "hours": 5}).expect(t, 200)
		published := admin.call("POST", schedule+"/publish", Object{"revision": 1}).expect(t, 200).O()
		if published.Int("version") != 1 {
			t.Fatal("schedule version not published")
		}
		public := developer.call("GET", schedule+"?weekStart="+day, nil).expect(t, 200).O()
		if !public.Bool("canEdit") || len(objects(public["draft"])) != 1 || public.Int("draftRevision") != 1 || len(objects(public["published"])) != 1 {
			t.Fatal("team member cannot see the shared draft or published plan")
		}
		developer.call("POST", schedule+"/publish", Object{"revision": 1}).expect(t, 403)
		developer.call("GET", schedule+"/capacity?weekStart="+day, nil).expect(t, 403)
		admin.call("POST", schedule+"/publish", Object{"revision": 1, "reason": "未改动"}).expect(t, 400)
		second := admin.call("POST", "/api/v1/projects", Object{"name": "隐藏的跨项目排期"}).expect(t, 201).O()
		otherID := object(second["project"]).String("id")
		otherBase := "/api/v1/projects/" + otherID
		admin.call("POST", otherBase+"/members", Object{"userId": users["DEVELOPMENT"], "roles": []string{"DEVELOPMENT"}}).expect(t, 201)
		otherTask := object(admin.call("POST", otherBase+"/work-items", taskInput("另一个项目任务")).expect(t, 400).O()["item"])
		_ = otherTask
		otherInput := taskInput("另一个项目任务")
		otherInput["reviewerId"] = adminID
		otherTask = object(admin.call("POST", otherBase+"/work-items", otherInput).expect(t, 201).O()["item"])
		admin.call("PUT", otherBase+"/schedule/draft", Object{"revision": 0, "itemId": otherTask["id"], "userId": users["DEVELOPMENT"], "workDate": day, "hours": 6}).expect(t, 200)
		admin.call("POST", otherBase+"/schedule/publish", Object{"revision": 1}).expect(t, 409)
		result := admin.call("POST", otherBase+"/schedule/publish", Object{"revision": 1, "conflictReason": "保留超载用于验证"}).expect(t, 200).O()
		if len(objects(result["conflicts"])) == 0 {
			t.Fatal("cross-project overload missing")
		}
		capacity := admin.call("GET", schedule+"/capacity?weekStart="+day, nil).expect(t, 200)
		if strings.Contains(string(capacity.Body), "另一个项目任务") {
			t.Fatal("other-project details leaked")
		}
		found := false
		for _, row := range objects(capacity.Data) {
			if row.String("userId") == users["DEVELOPMENT"] && row.String("workDate") == day {
				found = true
				if row.Int("otherHours") != 6 || !row.Bool("overloaded") {
					t.Fatal("cross-project hours not aggregated")
				}
			}
		}
		if !found {
			t.Fatal("capacity row missing")
		}
		admin.call("PUT", schedule+"/capacity/"+users["DEVELOPMENT"]+"/"+day, Object{"baseHours": 8, "leaveHours": 1, "reservedHours": 1}).expect(t, 200)
		admin.call("PUT", schedule+"/capacity/"+users["DEVELOPMENT"]+"/"+day, Object{"revision": 99, "baseHours": 8, "leaveHours": 0, "reservedHours": 0}).expect(t, 409)
	})
	t.Run("schedule_rejects_parent_and_nonassigned_member", func(t *testing.T) {
		parent := makeWork(developer, taskInput("父任务"))
		child := taskInput("子任务")
		child["parentId"] = parent["id"]
		makeWork(developer, child)
		admin.call("PUT", schedule+"/draft", Object{"revision": 1, "itemId": parent["id"], "userId": users["DEVELOPMENT"], "workDate": day, "hours": 1}).expect(t, 400)
		admin.call("PUT", schedule+"/draft", Object{"revision": 1, "itemId": planItem["id"], "userId": users["DESIGN"], "workDate": day, "hours": 1}).expect(t, 400)
	})
	t.Run("boards_and_inbox_filter_visible_data", func(t *testing.T) {
		board := developer.call("GET", "/api/v1/boards/projects/"+pid+"/work-items?subsystemId=PUBLIC", nil).expect(t, 200).O()
		if len(objects(board["done"])) < 2 || board.Int("openBugs") < 1 {
			t.Fatal("board counts inconsistent")
		}
		portfolio := developer.call("GET", "/api/v1/boards/projects?size=100", nil).expect(t, 200).O()
		if len(objects(portfolio["items"])) < 2 {
			t.Fatal("portfolio missing memberships")
		}
		notifications := objects(tester.call("GET", "/api/v1/inbox/work-notifications", nil).expect(t, 200).O()["items"])
		if len(notifications) == 0 {
			t.Fatal("work notifications missing")
		}
		tester.call("POST", "/api/v1/inbox/work-notifications/"+notifications[0].String("id")+"/read", nil).expect(t, 204)
		scheduleNotifications := objects(developer.call("GET", "/api/v1/inbox/schedule-notifications", nil).expect(t, 200).O()["items"])
		if len(scheduleNotifications) == 0 {
			t.Fatal("schedule notifications missing")
		}
		developer.call("POST", "/api/v1/inbox/schedule-notifications/"+scheduleNotifications[0].String("id")+"/read", nil).expect(t, 204)
	})
	t.Run("account_lifecycle_revokes_existing_sessions", func(t *testing.T) {
		user := admin.call("POST", "/api/v1/users", Object{"username": "golifecycle", "displayName": "生命周期验证", "password": "initial-password"}).expect(t, 201).O()
		client := newAPIClient(t, server.URL)
		client.login("golifecycle", "initial-password")
		client.call("POST", "/api/v1/auth/change-password", Object{"currentPassword": "initial-password", "newPassword": "changed-password"}).expect(t, 204)
		client.call("GET", "/api/v1/auth/me", nil).expect(t, 401)
		client.login("golifecycle", "changed-password")
		admin.call("POST", "/api/v1/users/"+user.String("id")+"/reset-password", Object{"password": "reset-password"}).expect(t, 204)
		client.call("GET", "/api/v1/auth/me", nil).expect(t, 401)
		client.login("golifecycle", "reset-password")
		admin.call("PUT", "/api/v1/users/"+user.String("id")+"/enabled", Object{"enabled": false}).expect(t, 200)
		client.call("GET", "/api/v1/auth/me", nil).expect(t, 401)
		admin.call("PUT", "/api/v1/users/"+adminID+"/enabled", Object{"enabled": false}).expect(t, 400)
		admin.call("PUT", "/api/v1/users/"+adminID+"/platform-admin", Object{"platformAdmin": false}).expect(t, 400)
	})
	t.Run("membership_revocation_and_assignment_guards", func(t *testing.T) {
		user := admin.call("POST", "/api/v1/users", Object{"username": "gorevocation", "displayName": "撤权验证", "password": password}).expect(t, 201).O()
		uid := user.String("id")
		admin.call("POST", projectBase+"/members", Object{"userId": uid, "roles": []string{"DESIGN"}}).expect(t, 201)
		client := newAPIClient(t, server.URL)
		client.login("gorevocation", password)
		client.call("GET", projectBase, nil).expect(t, 200)
		admin.call("DELETE", projectBase+"/members/"+uid, nil).expect(t, 204)
		client.call("GET", projectBase, nil).expect(t, 404)
		admin.call("DELETE", projectBase+"/members/"+users["DEVELOPMENT"], nil).expect(t, 409)
		admin.call("PUT", "/api/v1/users/"+users["DEVELOPMENT"]+"/enabled", Object{"enabled": false}).expect(t, 400)
	})
	t.Run("small_pool_concurrent_requests_do_not_deadlock_sessions", func(t *testing.T) {
		var group sync.WaitGroup
		failures := make(chan string, 24)
		for i := 0; i < 24; i++ {
			group.Add(1)
			go func() {
				defer group.Done()
				response, err := developer.client.Get(server.URL + "/api/v1/projects")
				if err != nil {
					failures <- err.Error()
					return
				}
				defer response.Body.Close()
				io.Copy(io.Discard, response.Body)
				if response.StatusCode != 200 {
					failures <- fmt.Sprintf("HTTP %d", response.StatusCode)
				}
			}()
		}
		group.Wait()
		close(failures)
		for failure := range failures {
			t.Error(failure)
		}
	})
	t.Run("development_initializer_is_explicit_atomic_and_preserves_edits", func(t *testing.T) {
		if err := DevelopmentAccounts(c, false); err == nil {
			t.Fatal("development accounts enabled in test environment")
		}
		devConfig := c
		devConfig.Environment = "development"
		collisionID := id()
		exec("INSERT INTO ts_project(id,project_key,name,description,priority,status,owner_id,created_at,revision) VALUES(?,'TSDEV','碰撞项目','',2,'PLANNING',?,?,0)", collisionID, adminID, now())
		before := one("SELECT COUNT(*) AS total FROM ts_user").Int("total")
		if err := DevelopmentAccounts(devConfig, false); err == nil {
			t.Fatal("initializer ignored key collision")
		}
		if one("SELECT COUNT(*) AS total FROM ts_user").Int("total") != before {
			t.Fatal("initializer committed partial accounts")
		}
		exec("DELETE FROM ts_project WHERE id=?", collisionID)
		if err := DevelopmentAccounts(devConfig, false); err != nil {
			t.Fatal(err)
		}
		changed, _ := bcrypt.GenerateFromPassword([]byte("changed-development-password"), 4)
		exec("UPDATE ts_user SET password_hash=? WHERE username='kaifa'", string(changed))
		exec("UPDATE ts_user SET enabled=FALSE WHERE username='ceshi'")
		uiID := one("SELECT id FROM ts_user WHERE username='ui'").String("id")
		exec("DELETE FROM ts_project_role WHERE project_id=? AND user_id=?", DevelopmentProjectID, uiID)
		exec("DELETE FROM ts_project_member WHERE project_id=? AND user_id=?", DevelopmentProjectID, uiID)
		if err := DevelopmentAccounts(devConfig, false); err != nil {
			t.Fatal(err)
		}
		if one("SELECT password_hash FROM ts_user WHERE username='kaifa'").String("password_hash") != string(changed) || one("SELECT enabled FROM ts_user WHERE username='ceshi'").Bool("enabled") {
			t.Fatal("normal initialization overwrote edits")
		}
		if err := DevelopmentAccounts(devConfig, true); err != nil {
			t.Fatal(err)
		}
		if one("SELECT enabled FROM ts_user WHERE username='ceshi'").Bool("enabled") || one("SELECT COUNT(*) AS total FROM ts_project_member WHERE project_id=? AND user_id=?", DevelopmentProjectID, uiID).Int("total") != 0 {
			t.Fatal("password reset rewrote membership or enabled status")
		}
		hash := one("SELECT password_hash FROM ts_user WHERE username='kaifa'").String("password_hash")
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte("123456")) != nil {
			t.Fatal("explicit reset did not change password")
		}
	})
	t.Run("invalid_requests_stale_revisions_and_readonly_archive", func(t *testing.T) {
		admin.call("GET", "/api/v1/projects?size=101", nil).expect(t, 400)
		admin.call("GET", "/api/v1/not-found", nil).expect(t, 404)
		admin.call("POST", projectBase, Object{}).expect(t, 405)
		product.call("PUT", docBase+"/"+publishedDoc+"/draft", Object{"revision": "malformed", "title": "错误版本"}).expect(t, 400)
		admin.call("POST", projectBase+"/archive", Object{"revision": 0}).expect(t, 200)
		developer.call("POST", base, taskInput("归档写入")).expect(t, 409)
		admin.call("POST", projectBase+"/restore", Object{"revision": 1}).expect(t, 200)
		if len(objects(admin.call("GET", projectBase+"/members", nil).expect(t, 200).Data)) != 6 {
			t.Fatal("archive changed memberships")
		}
	})
	outsideAdmin := newAPIClient(t, server.URL)
	outsideAdmin.login("otheradmin", password)
	testSearchAndPersonalWork(t, admin, outsideAdmin, clients, users)
	testDeliveryAndRollups(t, store, admin, outsideAdmin, clients, users, adminID)
	testEntityWorkflow(t, c, store, admin, outsideAdmin, clients, users, adminID)
	testProjectGantt(t, c, store, admin, clients, users, adminID)
	testDocumentAttachmentReuse(t, c, store, admin, clients, users)
	testInboxBatch(t, store, admin, clients, users, adminID)
	testWorkBatch(t, store, admin, clients, users, adminID)
	testTreeAndReports(t, c, store, admin, outsideAdmin, clients, users, adminID)
	testUsabilityCorrections(t, admin, outsideAdmin, clients, users, adminID)
	testCollaborationIntake(t, store, admin, clients, users, adminID)
	testAIConnections(t, c, store, admin)
	testPlatformMCP(t, c, store, admin)
	testWorkNumbers(t, c, store, admin, outsideAdmin, clients, users, adminID)
	testSkillLibrary(t, c, store, admin)
	testManualCodeReferences(t, c, store, admin, adminID)
	testCodeSelfService(t, c, store, admin)
	testCodeLinks(t, c, store, admin, adminID)
	files, err := os.ReadDir(c.FileDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		info, err := os.Stat(filepath.Join(c.FileDir, file.Name()))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("attachment permissions not private")
		}
	}
}
