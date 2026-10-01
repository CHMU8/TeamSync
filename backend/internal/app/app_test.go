package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

func expectError(t *testing.T, status int, code string, action func()) {
	t.Helper()
	defer func() {
		failure := recover()
		e, ok := failure.(Error)
		if !ok || e.Status != status || e.Code != code {
			t.Fatalf("expected %d %s, received %#v", status, code, failure)
		}
	}()
	action()
	t.Error("operation unexpectedly succeeded")
}
func TestProjectKeyCompatibility(t *testing.T) {
	for name, want := range map[string]string{"浙工业": "ZGY", "一期": "YQ", "A系统": "AXT", "TeamSync 开发平台": "TSKFPT", "ABCDEFGHIJKLM": "ABCDEFGHIJKL", "😀": "P"} {
		if got := projectKey(name); got != want {
			t.Errorf("%s: %s != %s", name, got, want)
		}
	}
}
func TestPasswordLimits(t *testing.T) {
	for _, value := range []string{"12345", strings.Repeat("字", 25)} {
		expectError(t, 400, "PASSWORD_INVALID", func() { validatePassword(value) })
	}
	validatePassword("密码abcde")
	validatePassword(strings.Repeat("a", 72))
}
func TestRoleMutationValidation(t *testing.T) {
	expectError(t, 400, "ROLES_INVALID", func() { validRoles([]string{"MANAGER", "MANAGER"}) })
	expectError(t, 400, "ROLES_INVALID", func() { validRoles([]string{"ADMIN"}) })
	expectError(t, 400, "ROLES_INVALID", func() { validRoles(nil) })
}
func TestTypedInputRejectsInvalidValues(t *testing.T) {
	expectError(t, 400, "INVALID_REQUEST", func() { Object{"revision": "wrong"}.OptionalInteger("revision", 0, 1<<62, 0) })
	expectError(t, 400, "INVALID_REQUEST", func() { Object{"title": Object{}}.Text("title") })
	expectError(t, 400, "VALIDATION_ERROR", func() { Object{"enabled": "true"}.Boolean("enabled") })
	if Object(nil).OptionalInteger("revision", 0, 100, 0) != 0 {
		t.Fatal("missing primitive revision must default to zero")
	}
}
func TestCSRFRejectsMissingAndStaleTokens(t *testing.T) {
	h := httptest.NewRequest("POST", "/api/v1/projects", nil)
	r := &Request{HTTP: h, Session: &Session{CSRF: "valid"}}
	expectError(t, 403, "ACCESS_DENIED", r.checkCSRF)
	h.Header.Set("X-CSRF-TOKEN", "invalid")
	expectError(t, 403, "ACCESS_DENIED", r.checkCSRF)
	h.Header.Set("X-CSRF-TOKEN", "valid")
	r.checkCSRF()
}
func TestSessionDoesNotSerializePasswords(t *testing.T) {
	s := Session{ID: id(), PrimaryID: id(), UserID: id(), CredentialRevision: 5, CSRF: token()}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(data)), "password") {
		t.Fatal("credential leaked into session")
	}
	r := &Request{App: &App{Config: config.Config{SecureCookie: true}}}
	r.cookie(s.ID, false)
	c := r.Cookies[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Fatal("insecure session cookie")
	}
}
func TestOpenAPIYAMLAndInternalReferences(t *testing.T) {
	source := `openapi: 3.1.0
info: {title: Sample, version: 1.0.0}
paths:
  /ping:
    get:
      responses:
        '200':
          $ref: '#/components/responses/Ok'
components:
  responses:
    Ok: {description: ready}
`
	got := normalizeOpenAPI(source).(string)
	if normalizeOpenAPI(strings.Replace(source, "'200':", "200:", 1)).(string) != got {
		t.Fatal("unquoted YAML response status code changed the contract")
	}
	if !strings.Contains(got, `"openapi":"3.1.0"`) {
		t.Fatal(got)
	}
	expectError(t, 400, "OPENAPI_INVALID", func() { normalizeOpenAPI(strings.ReplaceAll(source, "responses/Ok", "responses/Missing")) })
	expectError(t, 400, "OPENAPI_INVALID", func() {
		normalizeOpenAPI(strings.ReplaceAll(source, "#/components/responses/Ok", "https://example.org/response"))
	})
	expectError(t, 400, "OPENAPI_INVALID", func() { normalizeOpenAPI("openapi: 3.1.0\nopenapi: 3.0.0") })
}
func TestOpenAPIDepthAndSizeAreBounded(t *testing.T) {
	expectError(t, 400, "OPENAPI_INVALID", func() { normalizeOpenAPI(strings.Repeat("x", 1048577)) })
	source := `{"openapi":"3.1.0","info":{"title":"test","version":"1"},"paths":{},"nested":` + strings.Repeat(`[`, 45) + `0` + strings.Repeat(`]`, 45) + `}`
	expectError(t, 400, "OPENAPI_INVALID", func() { normalizeOpenAPI(source) })
}
func TestFileTypesAreDetectedFromBytes(t *testing.T) {
	if fileMIME([]byte("<svg>javascript</svg>"), "fake.png", false) != "" {
		t.Fatal("unsafe format accepted")
	}
	if fileMIME([]byte("UTF-8 中文日志"), "error.log", true) != "text/plain" {
		t.Fatal("UTF-8 log rejected")
	}
	if fileMIME([]byte{0xff, 0xfe, 0}, "error.log", true) != "" {
		t.Fatal("malformed log accepted")
	}
	if fileMIME([]byte("%PDF-test"), "image.png", false) != "application/pdf" {
		t.Fatal("file signature ignored")
	}
	if strings.ContainsAny(safeFileName("../路径\n\\name.png"), "/\\\n") {
		t.Fatal("unsafe filename")
	}
}
func TestStorageAndDownloadsRejectSymlinks(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "outside")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	storage := filepath.Join(dir, "files")
	if err := os.Mkdir(storage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(storage, "link")); err != nil {
		t.Fatal(err)
	}
	a := &App{Config: config.Config{FileDir: storage}}
	expectError(t, 404, "RESOURCE_NOT_FOUND", func() { a.filePath("link") })
	expectError(t, 404, "RESOURCE_NOT_FOUND", func() { a.filePath("../outside") })
	bad := &App{Config: config.Config{FileDir: filepath.Join(storage, "link")}}
	if bad.storageReady() == nil {
		t.Fatal("symlink storage accepted")
	}
}
func TestErrorEnvelopeDoesNotLeakInternals(t *testing.T) {
	rec := httptest.NewRecorder()
	(&App{}).writeError(rec, "request-1", errors.New("private password and query"))
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "private") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(rec.Body.String())
	}
	var body Object
	if json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.String("requestId") != "request-1" || body["fields"] == nil {
		t.Fatal("invalid error envelope")
	}
}
func TestReviewerTransitionPermissions(t *testing.T) {
	w := Object{"type": "TASK", "status": "IN_ACCEPTANCE", "owner_id": "owner", "reviewer_id": "reviewer"}
	if len(allowedTransitions("owner", w, []string{"DEVELOPMENT"})) != 0 {
		t.Fatal("owner approved own task without review role")
	}
	if !reflect.DeepEqual(allowedTransitions("reviewer", w, []string{"DESIGN"}), []string{"DONE", "IN_PROGRESS"}) {
		t.Fatal("assigned reviewer cannot process task")
	}
	w["type"] = "REQUIREMENT"
	if len(allowedTransitions("reviewer", w, []string{"DEVELOPMENT"})) != 0 {
		t.Fatal("requirement review bypassed product role")
	}
	if !contains(allowedTransitions("product", w, []string{"PRODUCT"}), "DONE") {
		t.Fatal("product reviewer denied")
	}
}
func TestSQLBindingAndFlywayChecksums(t *testing.T) {
	s := Store{Vendor: "postgresql"}
	if got := s.SQL("SELECT '?' AS literal, col FROM t WHERE a=? AND b='it''s?' AND c=?"); got != "SELECT '?' AS literal, col FROM t WHERE a=$1 AND b='it''s?' AND c=$2" {
		t.Fatal(got)
	}
	if FlywayChecksum([]byte("\ufeffone\r\ntwo\r\n")) != FlywayChecksum([]byte("one\ntwo\n")) {
		t.Fatal("line-ending checksum mismatch")
	}
	statements := SQLStatements("-- ; comment\nINSERT INTO t VALUES('one;two'); /* ; block */ SELECT 2;")
	if len(statements) != 2 || !strings.Contains(statements[0], "one;two") {
		t.Fatal(statements)
	}
}
func TestHTTPRouteContract(t *testing.T) {
	data, err := os.ReadFile("../../testdata/http-routes.json")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, route := range New(config.Config{}, nil).Routes {
		got = append(got, route.Method+" "+route.Pattern)
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("route contract changed\ngot=%v\nwant=%v", got, want)
	}
}

func TestAdminRoleViewsKeepAccountIdentity(t *testing.T) {
	r := &Request{User: Object{"id": "admin-id", "username": "admin", "display_name": "管理员", "platform_admin": true}, Session: &Session{ActiveRole: "DESIGN"}}
	view := r.authView()
	if view.String("id") != "admin-id" || view.String("username") != "admin" || view.String("roleAccountName") != "admin_ui" || view.Bool("platformAdmin") || !view.Bool("canSwitchRole") {
		t.Fatal("role view replaced the real account or platform permissions")
	}
	if r.administratorHasRole("MANAGER") || !r.administratorHasRole("DESIGN") {
		t.Fatal("selected role did not constrain permissions")
	}
	r.Session.ActiveRole = "ALL"
	if !r.authView().Bool("platformAdmin") || len(adminRoles("ALL")) != 5 {
		t.Fatal("administrator cannot restore all roles")
	}
	r.User["platform_admin"] = false
	if r.authView().Bool("canSwitchRole") || r.activeAdminRole() != "" || r.administratorHasRole("MANAGER") {
		t.Fatal("stored role retained revoked administrator privileges")
	}
	expectError(t, 403, "PLATFORM_ADMIN_REQUIRED", func() { r.switchAdminRole() })
}
