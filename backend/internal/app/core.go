package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/CHMU8/TeamSync/backend/internal/config"
	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
)

type Object map[string]any

func init() { decimal.MarshalJSONWithoutQuotes = true }

type Rows []Object
type Error struct {
	Status        int
	Code, Message string
	Fields        Object
}

func abort(status int, code, message string) {
	panic(Error{Status: status, Code: code, Message: message, Fields: Object{}})
}
func invalid(code, message string)  { abort(400, code, message) }
func forbidden(message string)      { abort(403, "ACCESS_DENIED", message) }
func missing()                      { abort(404, "RESOURCE_NOT_FOUND", "资源不存在或无权访问") }
func conflict(code, message string) { abort(409, code, message) }
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func (o Object) String(key string) string {
	v := o[key]
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return string(x)
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(v)
	}
}
func (o Object) Int(key string) int64 {
	v := o[key]
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	case decimal.Decimal:
		return x.IntPart()
	}
	n, err := strconv.ParseInt(o.String(key), 10, 64)
	if err != nil {
		return 0
	}
	return n
}
func (o Object) Bool(key string) bool {
	if x, ok := o[key].(bool); ok {
		return x
	}
	return o.String(key) == "true" || o.Int(key) == 1
}
func (o Object) Strings(key string) []string {
	v := o[key]
	out := []string{}
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		for _, value := range x {
			s, ok := value.(string)
			if !ok {
				invalid("INVALID_REQUEST", "请求参数不正确")
			}
			out = append(out, s)
		}
	case nil:
		return out
	default:
		invalid("INVALID_REQUEST", "请求参数不正确")
	}
	return out
}
func (o Object) Decimal(key string) *decimal.Decimal {
	if o[key] == nil || o.String(key) == "" {
		return nil
	}
	if value, ok := o[key].(decimal.Decimal); ok {
		return &value
	}
	value, err := decimal.NewFromString(o.String(key))
	if err != nil {
		invalid("INVALID_REQUEST", "数值格式不正确")
	}
	return &value
}
func (o Object) Text(key string) string {
	if o[key] == nil {
		return ""
	}
	v, ok := o[key].(string)
	if !ok {
		invalid("INVALID_REQUEST", "请求参数不正确")
	}
	return v
}
func (o Object) Boolean(key string) bool {
	v, ok := o[key].(bool)
	if !ok {
		panic(Error{400, "VALIDATION_ERROR", "请检查填写的内容", Object{key: "不能为空"}})
	}
	return v
}
func (o Object) Integer(key string, lo, hi int64) int64 {
	if o[key] == nil {
		panic(Error{400, "VALIDATION_ERROR", "请检查填写的内容", Object{key: "不能为空"}})
	}
	v, err := strconv.ParseInt(o.String(key), 10, 64)
	if err != nil {
		invalid("INVALID_REQUEST", "请求参数不正确")
	}
	if v < lo || v > hi {
		panic(Error{400, "VALIDATION_ERROR", "请检查填写的内容", Object{key: "数值超出范围"}})
	}
	return v
}
func (o Object) OptionalInteger(key string, lo, hi, fallback int64) int64 {
	if o[key] == nil {
		return fallback
	}
	return o.Integer(key, lo, hi)
}
func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}
func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
func unique(list []string) []string {
	out := []string{}
	for _, s := range list {
		if !contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
func length(s string) int { return len(utf16.Encode([]rune(s))) }
func trim(value string, max int) string {
	value = strings.TrimSpace(value)
	if length(value) > max {
		invalid("FIELD_TOO_LONG", "填写内容超过长度限制")
	}
	return value
}
func required(value string, max int, message string) string {
	value = trim(value, max)
	if value == "" {
		invalid("FIELD_REQUIRED", message)
	}
	return value
}
func date(value string) any {
	if value == "" {
		return nil
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		invalid("INVALID_REQUEST", "日期格式不正确")
	}
	return value
}
func now() time.Time { return time.Now().UTC() }
func id() string     { return uuid.NewString() }
func selected(row Object, fields ...string) Object {
	out := Object{}
	for _, field := range fields {
		key := camel(field)
		out[key] = row[field]
	}
	return out
}
func camel(s string) string {
	parts := strings.Split(strings.ToLower(s), "_")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

type runner interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}
type Store struct {
	DB     *sql.DB
	Vendor string
}

func Open(c config.Config) (*Store, error) {
	driver := "pgx"
	if c.Vendor == "mysql" {
		driver = "mysql"
	}
	db, err := sql.Open(driver, c.DSN)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(c.PoolSize)
	db.SetMaxIdleConns(c.PoolSize)
	db.SetConnMaxIdleTime(5 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, errors.New("无法连接数据库，请核对连接配置")
	}
	return &Store{db, c.Vendor}, nil
}
func (s *Store) SQL(query string) string {
	if s.Vendor == "mysql" {
		query = regexp.MustCompile(`\bts_session_attributes\b`).ReplaceAllString(query, "TS_SESSION_ATTRIBUTES")
		return regexp.MustCompile(`\bts_session\b`).ReplaceAllString(query, "TS_SESSION")
	}
	var out strings.Builder
	quote := byte(0)
	index := 0
	for i := 0; i < len(query); i++ {
		c := query[i]
		if quote != 0 {
			out.WriteByte(c)
			if c == quote {
				if i+1 < len(query) && query[i+1] == quote {
					out.WriteByte(query[i+1])
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			out.WriteByte(c)
		} else if c == '?' {
			index++
			fmt.Fprintf(&out, "$%d", index)
		} else {
			out.WriteByte(c)
		}
	}
	return out.String()
}
func (s *Store) Query(ctx context.Context, q runner, query string, args ...any) Rows {
	result, err := q.QueryContext(ctx, s.SQL(query), args...)
	must(err)
	defer result.Close()
	columns, err := result.Columns()
	must(err)
	types, err := result.ColumnTypes()
	must(err)
	out := Rows{}
	bools := []string{"enabled", "platform_admin", "restricted", "blocked", "resolved", "success", "draft_dirty", "milestone", "can_write"}
	for result.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		must(result.Scan(pointers...))
		row := Object{}
		for i, name := range columns {
			key := strings.ToLower(name)
			value := values[i]
			kind := strings.ToUpper(types[i].DatabaseTypeName())
			if value != nil {
				switch x := value.(type) {
				case []byte:
					if key != "attribute_bytes" {
						value = string(x)
					}
				case time.Time:
					if kind == "DATE" {
						value = x.Format("2006-01-02")
					} else {
						value = x.UTC().Format(time.RFC3339Nano)
					}
				}
				if kind == "NUMERIC" || kind == "DECIMAL" {
					d, err := decimal.NewFromString(fmt.Sprint(value))
					must(err)
					value = d
				}
				if contains(bools, key) {
					switch x := value.(type) {
					case bool:
						value = x
					case int64:
						value = x != 0
					case string:
						value = x == "1" || x == "true"
					}
				}
			}
			row[key] = value
		}
		out = append(out, row)
	}
	must(result.Err())
	return out
}
func (s *Store) One(ctx context.Context, q runner, query string, args ...any) Object {
	rows := s.Query(ctx, q, query, args...)
	if len(rows) == 0 {
		return nil
	}
	return rows[0]
}
func (s *Store) Exec(ctx context.Context, q runner, query string, args ...any) int64 {
	result, err := q.ExecContext(ctx, s.SQL(query), args...)
	must(err)
	n, err := result.RowsAffected()
	must(err)
	return n
}

type Route struct {
	Method, Pattern string
	Handler         func(*Request) any
	Public          bool
}
type App struct {
	Config config.Config
	Store  *Store
	Routes []Route
	MCP    http.Handler
	AIRate *aiRateLimiter
}
type Request struct {
	App                         *App
	HTTP                        *http.Request
	Writer                      http.ResponseWriter
	Tx                          *sql.Tx
	User                        Object
	Session                     *Session
	Params                      map[string]string
	Input                       Object
	Status                      int
	RequestID                   string
	Headers                     http.Header
	Rollback, After             []func()
	Cookies                     []*http.Cookie
	AIToken                     Object
	AIRequestKey, AIRequestHash string
	CodeRepository              Object
}

func New(c config.Config, s *Store) *App {
	a := &App{Config: c, Store: s, AIRate: &aiRateLimiter{entries: map[string]*aiRateEntry{}}}
	a.identityRoutes()
	a.aiTokenRoutes()
	a.projectRoutes()
	a.projectJoinRoutes()
	a.projectSummaryRoutes()
	a.documentRoutes()
	a.workRoutes()
	a.searchRoutes()
	a.releaseRoutes()
	a.planningRoutes()
	a.ganttRoutes()
	a.inboxRoutes()
	a.reportRoutes()
	a.skillRoutes()
	a.codeRoutes()
	a.MCP = a.newMCPHandler()
	return a
}
func (a *App) route(method, pattern string, public bool, handler func(*Request) any) {
	a.Routes = append(a.Routes, Route{method, pattern, handler, public})
}
func (r *Request) query(query string, args ...any) Rows {
	return r.App.Store.Query(r.HTTP.Context(), r.Tx, query, args...)
}
func (r *Request) one(query string, args ...any) Object {
	return r.App.Store.One(r.HTTP.Context(), r.Tx, query, args...)
}
func (r *Request) exec(query string, args ...any) int64 {
	return r.App.Store.Exec(r.HTTP.Context(), r.Tx, query, args...)
}
func (r *Request) count(query string, args ...any) int64 {
	row := r.one(query, args...)
	if row == nil {
		return 0
	}
	for key := range row {
		return row.Int(key)
	}
	return 0
}
func (r *Request) strings(query string, args ...any) []string {
	out := []string{}
	for _, row := range r.query(query, args...) {
		for key := range row {
			out = append(out, row.String(key))
			break
		}
	}
	return out
}
func (r *Request) actor() string { return r.User.String("id") }
func (r *Request) body() Object {
	if r.Input != nil {
		return r.Input
	}
	decoder := json.NewDecoder(io.LimitReader(r.HTTP.Body, 25*1024*1024))
	decoder.UseNumber()
	var body Object
	if err := decoder.Decode(&body); err != nil || body == nil {
		invalid("INVALID_REQUEST", "请求参数不正确")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		invalid("INVALID_REQUEST", "请求参数不正确")
	}
	r.Input = body
	return body
}
func (r *Request) page() (int, int) {
	page, size := 1, 20
	values := r.HTTP.URL.Query()
	if text := values.Get("page"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > 1000000 {
			invalid("INVALID_REQUEST", "页码不正确")
		}
		page = n
	}
	if text := values.Get("size"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > 100 {
			invalid("INVALID_REQUEST", "分页大小不正确")
		}
		size = n
	}
	return page, size
}
func paged(items any, total int64, page, size int) Object {
	return Object{"items": items, "total": total, "page": page, "size": size}
}
func (r *Request) serializePermissions() {
	if r.one("SELECT id FROM ts_bootstrap_lock WHERE id=1 FOR UPDATE") == nil {
		panic(errors.New("数据库尚未初始化"))
	}
	if r.User != nil {
		if r.AIToken != nil {
			r.loadAIToken()
		}
		current := r.one("SELECT * FROM ts_user WHERE id=?", r.actor())
		if current == nil || !current.Bool("enabled") || (r.Session != nil && current.Int("credential_revision") != r.Session.CredentialRevision) {
			abort(401, "SESSION_REVOKED", "账号状态或密码已变更，请重新登录")
		}
		r.User = current
		if r.Session != nil && !r.Session.Fresh && r.one("SELECT primary_id FROM ts_session WHERE primary_id=? AND session_id=? AND expiry_time>?", r.Session.PrimaryID, r.Session.ID, time.Now().UnixMilli()) == nil {
			abort(401, "SESSION_REVOKED", "会话已变更，请刷新后重试")
		}
	}
}
func pathMatch(pattern, path string) (map[string]string, bool) {
	want, got := strings.Split(strings.Trim(pattern, "/"), "/"), strings.Split(strings.Trim(path, "/"), "/")
	if len(want) != len(got) {
		return nil, false
	}
	params := map[string]string{}
	for i, value := range want {
		if strings.HasPrefix(value, "{") && strings.HasSuffix(value, "}") {
			params[value[1:len(value)-1]] = got[i]
		} else if value != got[i] {
			return nil, false
		}
	}
	return params, true
}

func (a *App) ServeHTTP(w http.ResponseWriter, h *http.Request) {
	requestID := h.Header.Get("X-Request-ID")
	if !regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`).MatchString(requestID) {
		requestID = id()
	}
	w.Header().Set("X-Request-ID", requestID)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
	if h.URL.Path == "/actuator/health" || strings.HasPrefix(h.URL.Path, "/actuator/health/") {
		a.health(w, h)
		return
	}
	if h.URL.Path == "/mcp" {
		a.serveMCP(w, h, requestID)
		return
	}
	if !strings.HasPrefix(h.URL.Path, "/api/") {
		a.static(w, h, requestID)
		return
	}
	r := &Request{App: a, HTTP: h, Writer: w, Status: 200, RequestID: requestID, Headers: make(http.Header)}
	committed := false
	defer func() {
		if r.Tx != nil && !committed {
			_ = r.Tx.Rollback()
			for _, cleanup := range r.Rollback {
				cleanup()
			}
		}
		if cause := recover(); cause != nil {
			status := 500
			if failure, ok := cause.(Error); ok {
				status = failure.Status
			}
			r.aiFailureAudit(status)
			a.writeError(w, requestID, cause)
		}
	}()
	var route *Route
	allowed := []string{}
	for index := range a.Routes {
		candidate := &a.Routes[index]
		if params, ok := pathMatch(candidate.Pattern, h.URL.Path); ok {
			allowed = append(allowed, candidate.Method)
			if candidate.Method == h.Method || (h.Method == "HEAD" && candidate.Method == "GET") {
				route = candidate
				r.Params = params
				break
			}
		}
	}
	codeHook := route != nil && route.Pattern == codeWebhookPath
	if codeHook {
		h.Body = http.MaxBytesReader(w, h.Body, 2<<20)
		r.authenticateCodeWebhook()
	} else if aiContext(h) != nil || len(h.Header.Values("Authorization")) > 0 {
		r.loadAIToken()
		r.checkAIEndpoint(route)
		// Match the browser JSON limit; uploads keep the shared file limit.
		limit := int64(25 * 1024 * 1024)
		if aiMultipartRoute(route) {
			limit = maxAttachment + 1024*1024
		}
		h.Body = http.MaxBytesReader(w, h.Body, limit)
		w.Header().Set("Cache-Control", "no-store")
		if aiContext(h) == nil {
			r.limitAIRequest()
		}
	} else {
		r.loadSession()
	}
	if !codeHook && r.AIToken == nil && h.Method != "GET" && h.Method != "HEAD" && h.Method != "OPTIONS" {
		r.checkCSRF()
	}
	if route == nil {
		if r.User == nil {
			abort(401, "UNAUTHENTICATED", "请先登录")
		}
		if len(allowed) > 0 {
			sort.Strings(allowed)
			w.Header().Set("Allow", strings.Join(unique(allowed), ", "))
			abort(405, "METHOD_NOT_ALLOWED", "此接口不支持当前请求方式")
		}
		missing()
	}
	if !route.Public && r.User == nil {
		abort(401, "UNAUTHENTICATED", "请先登录")
	}
	tx, err := a.Store.DB.BeginTx(h.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	must(err)
	r.Tx = tx
	if !codeHook && !codeRemoteRoute(route) && h.Method != "GET" && h.Method != "HEAD" && !contains([]string{"/api/v1/auth/login", "/api/v1/auth/logout", "/api/v1/auth/change-password"}, h.URL.Path) {
		r.serializePermissions()
	}
	data, replayed := r.replayAIMutation()
	if !replayed {
		data = route.Handler(r)
		r.saveAIMutation(data)
	}
	if r.AIToken != nil {
		r.aiAudit(h.Context(), r.Tx, r.Status)
		r.exec("UPDATE ts_ai_token SET last_used_at=? WHERE id=? AND (last_used_at IS NULL OR last_used_at<?)", now(), r.AIToken.String("id"), now().Add(-time.Minute))
	}
	r.saveSession()
	must(r.Tx.Commit())
	committed = true
	for _, cleanup := range r.After {
		cleanup()
	}
	for key, values := range r.Headers {
		w.Header()[key] = values
	}
	for _, cookie := range r.Cookies {
		http.SetCookie(w, cookie)
	}
	if stream, ok := data.(Download); ok {
		a.sendDownload(w, h, stream)
		return
	}
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")
	w.WriteHeader(r.Status)
	if r.Status != 204 {
		must(json.NewEncoder(w).Encode(Object{"data": data}))
	}
}

func (a *App) writeError(w http.ResponseWriter, requestID string, cause any) {
	failure, ok := cause.(Error)
	if !ok {
		failure = Error{500, "INTERNAL_ERROR", "服务暂时无法完成请求，请稍后重试", Object{}}
		if err, ok := cause.(error); ok {
			var pg *pgconn.PgError
			var my *mysql.MySQLError
			if (errors.As(err, &pg) && pg.Code == "23505") || (errors.As(err, &my) && my.Number == 1062) {
				failure = Error{409, "RESOURCE_CONFLICT", "项目代号或其他唯一标识已存在", Object{}}
			}
		}
		if failure.Status == 500 {
			slog.Error("request failed", "type", fmt.Sprintf("%T", cause), "requestId", requestID)
		}
	}
	if failure.Fields == nil {
		failure.Fields = Object{}
	}
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(failure.Status)
	_ = json.NewEncoder(w).Encode(Object{"code": failure.Code, "message": failure.Message, "requestId": requestID, "fields": failure.Fields})
}
func (a *App) health(w http.ResponseWriter, h *http.Request) {
	status := "UP"
	ctx, cancel := context.WithTimeout(h.Context(), 3*time.Second)
	defer cancel()
	if a.Store.DB.PingContext(ctx) != nil {
		status = "DOWN"
	}
	if err := a.storageReady(); err != nil {
		status = "DOWN"
	}
	if a.Config.WebDir != "" {
		if info, err := os.Stat(filepath.Join(a.Config.WebDir, "index.html")); err != nil || !info.Mode().IsRegular() {
			status = "DOWN"
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if status != "UP" {
		w.WriteHeader(503)
	}
	_ = json.NewEncoder(w).Encode(Object{"status": status})
}
func (a *App) storageReady() error {
	root := a.Config.FileDir
	if info, err := os.Lstat(root); err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
		return errors.New("附件目录不正确")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(root, ".health-")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err = file.Write([]byte("ok")); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}
func (a *App) static(w http.ResponseWriter, h *http.Request, requestID string) {
	if a.Config.WebDir == "" {
		a.writeError(w, requestID, Error{404, "RESOURCE_NOT_FOUND", "资源不存在或无权访问", Object{}})
		return
	}
	if h.Method != "GET" && h.Method != "HEAD" {
		a.writeError(w, requestID, Error{405, "METHOD_NOT_ALLOWED", "此接口不支持当前请求方式", Object{}})
		return
	}
	if strings.HasPrefix(h.URL.Path, "/assets/") || h.URL.Path == "/index.html" || h.URL.Path == "/favicon.ico" {
		root, err := filepath.EvalSymlinks(a.Config.WebDir)
		if err != nil {
			a.writeError(w, requestID, Error{404, "RESOURCE_NOT_FOUND", "资源不存在或无权访问", Object{}})
			return
		}
		name := filepath.Join(a.Config.WebDir, filepath.Clean(h.URL.Path))
		real, err := filepath.EvalSymlinks(name)
		if err != nil || !strings.HasPrefix(real, root+string(os.PathSeparator)) {
			a.writeError(w, requestID, Error{404, "RESOURCE_NOT_FOUND", "资源不存在或无权访问", Object{}})
			return
		}
		http.ServeFile(w, h, real)
		return
	}
	http.ServeFile(w, h, filepath.Join(a.Config.WebDir, "index.html"))
}
