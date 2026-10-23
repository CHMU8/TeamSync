package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Only server-created contexts may select a principal without a bearer secret.
// An MCP call still rechecks this token and the current account on every API call.
type aiContextKey struct{}
type aiInvocation struct {
	TokenID, Origin, Tool, Client, RequestID, InputHash string
}

func aiContext(h *http.Request) *aiInvocation {
	v, _ := h.Context().Value(aiContextKey{}).(*aiInvocation)
	return v
}

func secretHash(secret string) string {
	digest := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(digest[:])
}

func aiTokenView(row, user Object) Object {
	view := selected(row, "id", "name", "token_prefix", "can_write", "active_role", "created_at", "expires_at", "last_used_at", "revoked_at")
	view["status"] = "ACTIVE"
	expires, err := time.Parse(time.RFC3339Nano, row.String("expires_at"))
	switch {
	case row["revoked_at"] != nil:
		view["status"] = "REVOKED"
	case row.Int("credential_revision") != user.Int("credential_revision"):
		view["status"] = "INVALIDATED"
	case err != nil || !expires.After(now()):
		view["status"] = "EXPIRED"
	}
	return view
}

func (a *App) aiTokenRoutes() {
	a.route("GET", "/api/v1/ai/tokens", false, func(r *Request) any {
		r.Headers.Set("Cache-Control", "no-store")
		items := Rows{}
		for _, row := range r.query("SELECT * FROM ts_ai_token WHERE user_id=? ORDER BY CASE WHEN revoked_at IS NULL AND expires_at>? AND credential_revision=? THEN 0 ELSE 1 END,created_at DESC,id DESC LIMIT 100", r.actor(), now(), r.User.Int("credential_revision")) {
			items = append(items, aiTokenView(row, r.User))
		}
		return Object{"items": items, "mcpPath": "/mcp", "publicUrl": a.Config.PublicURL}
	})
	a.route("POST", "/api/v1/ai/tokens", false, func(r *Request) any {
		b := r.body()
		name := required(b.Text("name"), 80, "请填写连接名称")
		mode := b.Text("accessMode")
		if mode != "read" && mode != "read-write" {
			invalid("AI_ACCESS_MODE_INVALID", "请选择只读或读写权限")
		}
		days := b.Integer("expiresInDays", 1, 365)
		if r.count("SELECT COUNT(*) FROM ts_ai_token WHERE user_id=? AND revoked_at IS NULL AND expires_at>? AND credential_revision=?", r.actor(), now(), r.User.Int("credential_revision")) >= 10 {
			invalid("AI_TOKEN_LIMIT", "最多保留 10 个有效连接，请先撤销不再使用的令牌")
		}
		secret, tid, created := "ts_pat_"+token(), id(), now()
		r.exec(`INSERT INTO ts_ai_token(id,user_id,name,token_prefix,token_hash,can_write,active_role,credential_revision,created_at,expires_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, tid, r.actor(), name, secret[:15], secretHash(secret), mode == "read-write", r.activeAdminRole(), r.User.Int("credential_revision"), created, created.Add(time.Duration(days)*24*time.Hour))
		r.accountAudit(r.actor(), "AI_TOKEN_CREATED_"+tid)
		r.Status = 201
		r.Headers.Set("Cache-Control", "no-store")
		return Object{"secret": secret, "token": aiTokenView(r.one("SELECT * FROM ts_ai_token WHERE id=?", tid), r.User)}
	})
	a.route("DELETE", "/api/v1/ai/tokens/{tokenId}", false, func(r *Request) any {
		tid := r.Params["tokenId"]
		if r.one("SELECT id FROM ts_ai_token WHERE id=? AND user_id=?", tid, r.actor()) == nil {
			missing()
		}
		if r.exec("UPDATE ts_ai_token SET revoked_at=? WHERE id=? AND user_id=? AND revoked_at IS NULL", now(), tid, r.actor()) != 0 {
			r.accountAudit(r.actor(), "AI_TOKEN_REVOKED_"+tid)
		}
		r.Headers.Set("Cache-Control", "no-store")
		r.Status = 204
		return nil
	})
}

func (r *Request) aiUnauthorized() {
	r.Writer.Header().Set("WWW-Authenticate", `Bearer realm="TeamSync"`)
	abort(401, "AI_TOKEN_INVALID", "AI 连接令牌缺失、已过期或已撤销，请在合拍的 AI 连接页面重新配置")
}

func (r *Request) loadAIToken() {
	key, value := "token_hash", ""
	if invocation := aiContext(r.HTTP); invocation != nil {
		key, value = "id", invocation.TokenID
	} else {
		headers := r.HTTP.Header.Values("Authorization")
		if len(headers) != 1 {
			r.aiUnauthorized()
		}
		parts := strings.Fields(headers[0])
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || !regexp.MustCompile(`^ts_pat_[A-Za-z0-9_-]{43}$`).MatchString(parts[1]) {
			r.aiUnauthorized()
		}
		value = secretHash(parts[1])
	}
	var q runner = r.App.Store.DB
	if r.Tx != nil {
		q = r.Tx
	}
	row := r.App.Store.One(r.HTTP.Context(), q, "SELECT * FROM ts_ai_token WHERE "+key+"=? AND revoked_at IS NULL AND expires_at>?", value, now())
	if row == nil {
		r.aiUnauthorized()
	}
	user := r.App.Store.One(r.HTTP.Context(), q, "SELECT * FROM ts_user WHERE id=?", row.String("user_id"))
	if user == nil || !user.Bool("enabled") || user.Int("credential_revision") != row.Int("credential_revision") {
		r.aiUnauthorized()
	}
	r.User, r.AIToken = user, row
	// Bearer credentials never borrow a browser cookie's identity or role.
	r.Session = nil
}

// Adding a web route does not implicitly make it a programmatic capability.
// In particular tokens cannot mint tokens, switch roles, manage accounts or
// delete projects. Business handlers remain responsible for object permissions.
var aiReadRoutes = map[string]bool{
	"/api/v1/projects/{projectId}/code-settings":                            true,
	"/api/v1/projects/{projectId}/code":                                     true,
	"/api/v1/code/search":                                                   true,
	"/api/v1/projects/{projectId}/work-items/{itemId}/code-references":      true,
	"/api/v1/projects/{projectId}/work-items/{itemId}/comments/{commentId}": true,
	"/api/v1/skills":                                                                          true,
	"/api/v1/skills/{skillId}":                                                                true,
	"/api/v1/skill-versions/{versionId}":                                                      true,
	"/api/v1/skill-versions/{versionId}/download":                                             true,
	"/api/v1/projects/{projectId}/skills":                                                     true,
	"/api/v1/projects/{projectId}/work-items/tree":                                            true,
	"/api/v1/reports/weekly":                                                                  true,
	"/api/v1/projects/{projectId}/releases/{releaseId}/draft-notes":                           true,
	"/api/v1/auth/me":                                                                         true,
	"/api/v1/projects":                                                                        true,
	"/api/v1/projects/tree":                                                                   true,
	"/api/v1/projects/{projectId}":                                                            true,
	"/api/v1/projects/{projectId}/summary":                                                    true,
	"/api/v1/projects/{projectId}/members":                                                    true,
	"/api/v1/projects/{projectId}/subsystems":                                                 true,
	"/api/v1/projects/{projectId}/subsystems/{subsystemId}":                                   true,
	"/api/v1/projects/{projectId}/work-items":                                                 true,
	"/api/v1/projects/{projectId}/work-items/eligible-members":                                true,
	"/api/v1/projects/{projectId}/work-items/{itemId}":                                        true,
	"/api/v1/projects/{projectId}/work-items/{itemId}/comments":                               true,
	"/api/v1/projects/{projectId}/work-items/{itemId}/attachments/{attachmentId}/download":    true,
	"/api/v1/projects/{projectId}/work-items/{itemId}/attachments/{attachmentId}/preview":     true,
	"/api/v1/projects/{projectId}/documents":                                                  true,
	"/api/v1/projects/{projectId}/documents/{documentId}":                                     true,
	"/api/v1/projects/{projectId}/documents/{documentId}/versions":                            true,
	"/api/v1/projects/{projectId}/documents/{documentId}/versions/{versionId}":                true,
	"/api/v1/projects/{projectId}/documents/{documentId}/versions/{versionId}/content":        true,
	"/api/v1/projects/{projectId}/documents/{documentId}/versions/{versionId}/openapi":        true,
	"/api/v1/projects/{projectId}/documents/{documentId}/comments":                            true,
	"/api/v1/projects/{projectId}/documents/{documentId}/attachments/{attachmentId}/download": true,
	"/api/v1/projects/{projectId}/documents/{documentId}/attachments/{attachmentId}/preview":  true,
	"/api/v1/projects/{projectId}/releases":                                                   true,
	"/api/v1/projects/{projectId}/releases/options":                                           true,
	"/api/v1/projects/{projectId}/releases/{releaseId}":                                       true,
	"/api/v1/projects/{projectId}/gantt":                                                      true,
	"/api/v1/projects/{projectId}/gantt/plans":                                                true,
	"/api/v1/projects/{projectId}/gantt/plans/{planId}":                                       true,
	"/api/v1/projects/{projectId}/schedule":                                                   true,
	"/api/v1/projects/{projectId}/schedule/capacity":                                          true,
	"/api/v1/search":                       true,
	"/api/v1/work-items/mine":              true,
	"/api/v1/work-items/{reference}":       true,
	"/api/v1/inbox/counts":                 true,
	"/api/v1/inbox/todos":                  true,
	"/api/v1/inbox/notifications":          true,
	"/api/v1/inbox/work-notifications":     true,
	"/api/v1/inbox/schedule-notifications": true,
}

var aiWriteRoutes = map[string]bool{
	"POST /api/v1/projects/{projectId}/code/resolve":                                             true,
	"POST /api/v1/projects/{projectId}/work-items/{itemId}/code-references":                      true,
	"POST /api/v1/projects/{projectId}/work-items/{itemId}/code-references/{referenceId}/unlink": true,
	"POST /api/v1/skills":                                              true,
	"PUT /api/v1/skills/{skillId}":                                     true,
	"POST /api/v1/skills/{skillId}/versions":                           true,
	"POST /api/v1/skill-versions/{versionId}/adopt":                    true,
	"POST /api/v1/projects/{projectId}/work-items/apply":               true,
	"POST /api/v1/projects/{projectId}/work-items":                     true,
	"PUT /api/v1/projects/{projectId}/work-items/{itemId}":             true,
	"POST /api/v1/projects/{projectId}/work-items/{itemId}/transition": true,
	"POST /api/v1/projects/{projectId}/work-items/{itemId}/comments":   true,
	"PUT /api/v1/projects/{projectId}/work-items/{itemId}/blocked":     true,
	"POST /api/v1/inbox/todos/{id}/complete":                           true,
}

// These POST endpoints inspect supplied content without creating business data.
var aiReadPostRoutes = map[string]bool{
	"/api/v1/projects/{projectId}/work-items/validate": true,
	"/api/v1/projects/{projectId}/work-items/preview":  true,
}

func (r *Request) aiReadPost() bool {
	if r.HTTP.Method != "POST" {
		return false
	}
	for pattern := range aiReadPostRoutes {
		if _, ok := pathMatch(pattern, r.HTTP.URL.Path); ok {
			return true
		}
	}
	return false
}

func (r *Request) checkAIEndpoint(route *Route) {
	if route == nil {
		missing()
	}
	if r.HTTP.Method == "GET" || r.HTTP.Method == "HEAD" {
		if aiReadRoutes[route.Pattern] {
			return
		}
	} else if (r.HTTP.Method == "POST" && aiReadPostRoutes[route.Pattern]) || (r.AIToken.Bool("can_write") && aiWriteRoutes[r.HTTP.Method+" "+route.Pattern]) {
		return
	}
	abort(403, "AI_SCOPE_DENIED", "此 AI 连接没有执行该操作的权限")
}

func (r *Request) replayAIMutation() (any, bool) {
	if r.AIToken == nil || r.HTTP.Method == "GET" || r.HTTP.Method == "HEAD" || r.aiReadPost() {
		return nil, false
	}
	r.AIRequestKey = r.HTTP.Header.Get("Idempotency-Key")
	if !regexp.MustCompile(`^[A-Za-z0-9._:-]{8,64}$`).MatchString(r.AIRequestKey) {
		invalid("AI_REQUEST_KEY_REQUIRED", "写操作需要 8 至 64 位 Idempotency-Key；仅重试同一操作时复用")
	}
	encoded, err := json.Marshal(r.body())
	must(err)
	r.AIRequestHash = secretHash(r.HTTP.Method + " " + r.HTTP.URL.RequestURI() + "\n" + string(encoded))
	if invocation := aiContext(r.HTTP); invocation != nil && invocation.InputHash != "" {
		// MCP partial updates merge current fields before calling the existing
		// PUT endpoint. Retries identify the user's original tool arguments,
		// not unrelated fields that another user may have changed afterwards.
		r.AIRequestHash = secretHash(r.HTTP.Method + " " + r.HTTP.URL.RequestURI() + "\n" + invocation.InputHash)
	}
	receipt := r.one("SELECT * FROM ts_ai_mutation WHERE actor_id=? AND request_key=?", r.actor(), r.AIRequestKey)
	if receipt == nil {
		return nil, false
	}
	if receipt.String("request_hash") != r.AIRequestHash {
		conflict("AI_REQUEST_KEY_REUSED", "此请求标识已经用于不同的操作，请为新操作生成新标识")
	}
	if receipt.String("item_id") != "" {
		r.workRow(receipt.String("project_id"), receipt.String("item_id"), false)
	} else if receipt.String("todo_id") != "" {
		r.checkAITodo(receipt.String("todo_id"))
	}
	var data any
	d := json.NewDecoder(strings.NewReader(receipt.String("response_json")))
	d.UseNumber()
	must(d.Decode(&data))
	if view := asObject(data); view != nil {
		r.checkSkillReplay(view)
		r.checkCodeReplay(view)
	}
	r.Status = int(receipt.Int("response_status"))
	r.Headers.Set("Idempotency-Replayed", "true")
	return data, true
}

func (r *Request) checkAITodo(tid string) {
	q, args, _, _ := r.inboxScope("todos")
	if r.one("SELECT t.id"+q+" AND t.id=?", append(args, tid)...) == nil {
		missing()
	}
}

func (r *Request) saveAIMutation(data any) {
	if r.AIRequestKey == "" || r.Headers.Get("Idempotency-Replayed") == "true" {
		return
	}
	item, project, todo := r.Params["itemId"], r.Params["projectId"], ""
	if item == "" {
		if view := asObject(data); view != nil {
			item = asObject(view["item"]).String("id")
		}
	}
	if strings.HasPrefix(r.HTTP.URL.Path, "/api/v1/inbox/todos/") {
		todo = r.Params["id"]
	}
	encoded, err := json.Marshal(data)
	must(err)
	r.exec(`INSERT INTO ts_ai_mutation(id,actor_id,request_key,request_hash,project_id,item_id,todo_id,response_json,response_status,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, id(), r.actor(), r.AIRequestKey, r.AIRequestHash, nullable(project), nullable(item), nullable(todo), string(encoded), r.Status, now())
}

func asObject(value any) Object {
	switch v := value.(type) {
	case Object:
		return v
	case map[string]any:
		return Object(v)
	}
	return nil
}

func auditLabel(value string, limit int) string {
	value = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, value)
	chars := []rune(value)
	if len(chars) > limit {
		value = string(chars[:limit])
	}
	return value
}

func (r *Request) aiAudit(ctx context.Context, q runner, status int) {
	if r.AIToken == nil {
		return
	}
	client, operation := r.HTTP.Header.Get("X-Teamsync-Client"), "api"
	if invocation := aiContext(r.HTTP); invocation != nil {
		client, operation = invocation.Client, invocation.Tool
	}
	r.App.Store.Exec(ctx, q, `INSERT INTO ts_ai_audit_event(id,actor_id,token_id,request_id,client_name,operation,method,path,status,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, id(), r.actor(), r.AIToken.String("id"), r.RequestID, auditLabel(client, 120), auditLabel(operation, 100), r.HTTP.Method, auditLabel(r.HTTP.URL.Path, 500), status, now())
}

func (r *Request) aiFailureAudit(status int) {
	if r.AIToken == nil {
		return
	}
	// Preserve the original error even if the database is unavailable.
	defer func() { _ = recover() }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r.aiAudit(ctx, r.App.Store.DB, status)
}

type aiRateEntry struct {
	limiter *rate.Limiter
	seen    time.Time
}
type aiRateLimiter struct {
	mu      sync.Mutex
	entries map[string]*aiRateEntry
}

func (l *aiRateLimiter) allow(tid string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	stamp := now()
	entry := l.entries[tid]
	if entry == nil {
		if len(l.entries) >= 4096 {
			for key, old := range l.entries {
				if stamp.Sub(old.seen) > 10*time.Minute {
					delete(l.entries, key)
				}
			}
			if len(l.entries) >= 4096 {
				return false
			}
		}
		entry = &aiRateEntry{limiter: rate.NewLimiter(2, 30)}
		l.entries[tid] = entry
	}
	entry.seen = stamp
	return entry.limiter.AllowN(stamp, 1)
}

func (r *Request) limitAIRequest() {
	if !r.App.AIRate.allow(r.AIToken.String("id")) {
		r.Writer.Header().Set("Retry-After", "1")
		abort(429, "AI_RATE_LIMITED", "AI 请求过于频繁，请稍后重试")
	}
}
