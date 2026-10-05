package app

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type Session struct {
	ID, PrimaryID, UserID, CSRF, PreviousID string
	ActiveRole                              string `json:"activeRole,omitempty"`
	CredentialRevision                      int64
	Created                                 int64
	Fresh, Deleted                          bool
}

func token() string {
	b := make([]byte, 32)
	must(func() error { _, err := rand.Read(b); return err }())
	return base64.RawURLEncoding.EncodeToString(b)
}
func (r *Request) cookie(value string, expired bool) {
	c := &http.Cookie{Name: "TEAMSYNC_SESSION", Value: value, Path: "/", HttpOnly: true, Secure: r.App.Config.SecureCookie, SameSite: http.SameSiteLaxMode}
	if expired {
		c.MaxAge = -1
		c.Expires = time.Unix(1, 0)
	}
	r.Cookies = append(r.Cookies, c)
}
func (r *Request) loadSession() {
	c, err := r.HTTP.Cookie("TEAMSYNC_SESSION")
	if err != nil || len(c.Value) > 100 {
		return
	}
	row := r.App.Store.One(r.HTTP.Context(), r.App.Store.DB, `SELECT s.primary_id,s.session_id,s.creation_time,a.attribute_bytes FROM ts_session s JOIN ts_session_attributes a ON a.session_primary_id=s.primary_id AND a.attribute_name='GO_SECURITY_CONTEXT' WHERE s.session_id=? AND s.expiry_time>?`, c.Value, time.Now().UnixMilli())
	if row == nil {
		return
	}
	data, ok := row["attribute_bytes"].([]byte)
	if !ok {
		return
	}
	var s Session
	if json.Unmarshal(data, &s) != nil {
		return
	}
	s.ID = row.String("session_id")
	s.PrimaryID = row.String("primary_id")
	s.Created = row.Int("creation_time")
	s.Fresh = false
	s.Deleted = false
	s.PreviousID = ""
	r.Session = &s
	if s.UserID != "" {
		u := r.App.Store.One(r.HTTP.Context(), r.App.Store.DB, "SELECT * FROM ts_user WHERE id=?", s.UserID)
		if u == nil || !u.Bool("enabled") || u.Int("credential_revision") != s.CredentialRevision {
			r.App.Store.Exec(r.HTTP.Context(), r.App.Store.DB, "DELETE FROM ts_session WHERE primary_id=?", s.PrimaryID)
			http.SetCookie(r.Writer, &http.Cookie{Name: "TEAMSYNC_SESSION", Path: "/", MaxAge: -1, HttpOnly: true, Secure: r.App.Config.SecureCookie, SameSite: http.SameSiteLaxMode})
			abort(401, "SESSION_REVOKED", "账号状态或密码已变更，请重新登录")
		}
		r.User = u
	}
}
func (r *Request) ensureSession() {
	if r.Session == nil {
		r.Session = &Session{ID: id(), PrimaryID: id(), CSRF: token(), Created: time.Now().UnixMilli(), Fresh: true}
		r.cookie(r.Session.ID, false)
	}
}
func (r *Request) checkCSRF() {
	if r.Session == nil || subtle.ConstantTimeCompare([]byte(r.HTTP.Header.Get("X-CSRF-TOKEN")), []byte(r.Session.CSRF)) != 1 {
		forbidden("请求未获授权，请刷新后重试")
	}
}
func (r *Request) saveSession() {
	s := r.Session
	if s == nil {
		return
	}
	if s.Deleted {
		r.exec("DELETE FROM ts_session WHERE primary_id=?", s.PrimaryID)
		return
	}
	if s.PreviousID != "" {
		r.exec("DELETE FROM ts_session WHERE primary_id=?", s.PreviousID)
	}
	stamp := time.Now().UnixMilli()
	if s.Fresh {
		r.exec(`INSERT INTO ts_session(primary_id,session_id,creation_time,last_access_time,max_inactive_interval,expiry_time,principal_name) VALUES(?,?,?,?,?,?,?)`, s.PrimaryID, s.ID, s.Created, stamp, int(r.App.Config.SessionTTL.Seconds()), stamp+r.App.Config.SessionTTL.Milliseconds(), nullable(r.User.String("username")))
	} else {
		if r.exec("UPDATE ts_session SET last_access_time=?,expiry_time=? WHERE primary_id=?", stamp, stamp+r.App.Config.SessionTTL.Milliseconds(), s.PrimaryID) == 0 {
			return
		}
		r.exec("DELETE FROM ts_session_attributes WHERE session_primary_id=? AND attribute_name='GO_SECURITY_CONTEXT'", s.PrimaryID)
	}
	data, err := json.Marshal(s)
	must(err)
	r.exec("INSERT INTO ts_session_attributes(session_primary_id,attribute_name,attribute_bytes) VALUES(?,'GO_SECURITY_CONTEXT',?)", s.PrimaryID, data)
}
func (r *Request) admin() {
	if !r.administrator() {
		abort(403, "PLATFORM_ADMIN_REQUIRED", "需要平台管理员权限")
	}
	if r.activeAdminRole() != "ALL" {
		abort(403, "PLATFORM_ADMIN_REQUIRED", "请先切换为管理员（全部角色）再操作")
	}
}
func managedAccount(u Object) Object {
	return selected(u, "id", "username", "display_name", "enabled", "platform_admin", "created_at")
}
func accountView(u Object) Object {
	return selected(u, "id", "username", "display_name", "platform_admin")
}
func validatePassword(s string) {
	if length(s) < 6 || len([]byte(s)) > 72 {
		invalid("PASSWORD_INVALID", "密码至少 6 个字符，且不超过 72 字节")
	}
}
func passwordHash(s string) string {
	validatePassword(s)
	b, err := bcrypt.GenerateFromPassword([]byte(s), 12)
	must(err)
	return string(b)
}
func (r *Request) accountAudit(target, action string) {
	r.exec("INSERT INTO ts_account_audit(id,actor_id,target_id,action,created_at) VALUES(?,?,?,?,?)", id(), r.actor(), target, action, now())
}
func (r *Request) createAccount(register bool) Object {
	if register {
		if r.count("SELECT COUNT(*) FROM ts_user WHERE enabled=TRUE AND platform_admin=TRUE") == 0 {
			abort(503, "REGISTRATION_UNAVAILABLE", "注册暂不可用，请联系管理员")
		}
	} else {
		r.admin()
	}
	b := r.body()
	username := strings.ToLower(strings.TrimSpace(b.Text("username")))
	if !regexp.MustCompile(`^[a-z0-9]{3,64}$`).MatchString(username) {
		invalid("USERNAME_INVALID", "用户名需为 3 至 64 位字母或数字")
	}
	name := strings.TrimSpace(b.Text("displayName"))
	if name == "" || length(name) > 100 {
		invalid("DISPLAY_NAME_INVALID", "姓名应为 1 至 100 个字符")
	}
	hash := passwordHash(b.Text("password"))
	if r.count("SELECT COUNT(*) FROM ts_user WHERE username=?", username) > 0 {
		conflict("USERNAME_TAKEN", "用户名已被使用")
	}
	uid := id()
	r.exec("INSERT INTO ts_user(id,username,display_name,password_hash,enabled,platform_admin,credential_revision,created_at) VALUES(?,?,?,?,TRUE,FALSE,0,?)", uid, username, name, hash, now())
	u := r.one("SELECT * FROM ts_user WHERE id=?", uid)
	if register {
		r.exec("INSERT INTO ts_account_audit(id,actor_id,target_id,action,created_at) VALUES(?,?,?,'ACCOUNT_REGISTERED',?)", id(), uid, uid, now())
		r.Status = 201
		return accountView(u)
	}
	r.accountAudit(uid, "ACCOUNT_CREATED")
	r.Status = 201
	r.Headers.Set("Location", "/api/v1/users/"+uid)
	return managedAccount(u)
}
func (a *App) identityRoutes() {
	a.route("GET", "/api/v1/auth/csrf", true, func(r *Request) any {
		r.ensureSession()
		r.Headers.Set("Cache-Control", "no-store")
		return Object{"headerName": "X-CSRF-TOKEN", "token": r.Session.CSRF}
	})
	a.route("POST", "/api/v1/auth/login", true, func(r *Request) any {
		must(r.HTTP.ParseForm())
		username := strings.ToLower(strings.TrimSpace(r.HTTP.PostForm.Get("username")))
		u := r.one("SELECT * FROM ts_user WHERE username=? FOR UPDATE", username)
		if u == nil || !u.Bool("enabled") || bcrypt.CompareHashAndPassword([]byte(u.String("password_hash")), []byte(r.HTTP.PostForm.Get("password"))) != nil {
			abort(401, "INVALID_CREDENTIALS", "用户名或密码不正确")
		}
		r.User = u
		r.rotateSession("")
		r.Status = 204
		return nil
	})
	a.route("POST", "/api/v1/auth/logout", true, func(r *Request) any {
		if r.Session != nil {
			r.Session.Deleted = true
		}
		r.cookie("", true)
		r.Status = 204
		return nil
	})
	a.route("POST", "/api/v1/auth/register", true, func(r *Request) any { return r.createAccount(true) })
	a.route("GET", "/api/v1/auth/me", false, func(r *Request) any {
		r.Headers.Set("Cache-Control", "no-store")
		view := r.authView()
		if r.AIToken != nil {
			view["aiAccess"] = selected(r.AIToken, "id", "name", "can_write", "expires_at")
			view["canSwitchRole"] = false
		}
		return view
	})
	a.route("POST", "/api/v1/auth/role", false, func(r *Request) any { return r.switchAdminRole() })
	a.route("POST", "/api/v1/auth/change-password", false, func(r *Request) any {
		b := r.body()
		u := r.one("SELECT * FROM ts_user WHERE id=? FOR UPDATE", r.actor())
		if bcrypt.CompareHashAndPassword([]byte(u.String("password_hash")), []byte(b.Text("currentPassword"))) != nil {
			invalid("PASSWORD_MISMATCH", "当前密码不正确")
		}
		password := b.Text("newPassword")
		validatePassword(password)
		if bcrypt.CompareHashAndPassword([]byte(u.String("password_hash")), []byte(password)) == nil {
			invalid("PASSWORD_UNCHANGED", "新密码不能与当前密码相同")
		}
		r.exec("UPDATE ts_user SET password_hash=?,credential_revision=credential_revision+1 WHERE id=?", passwordHash(password), r.actor())
		r.accountAudit(r.actor(), "PASSWORD_CHANGED")
		r.Status = 204
		return nil
	})
	a.route("GET", "/api/v1/users", false, func(r *Request) any {
		r.admin()
		page, size := r.page()
		out := Rows{}
		for _, u := range r.query("SELECT * FROM ts_user ORDER BY created_at DESC,id ASC LIMIT ? OFFSET ?", size, (page-1)*size) {
			out = append(out, managedAccount(u))
		}
		r.attachAccountProjects(out)
		return paged(out, r.count("SELECT COUNT(*) FROM ts_user"), page, size)
	})
	a.route("POST", "/api/v1/users", false, func(r *Request) any { return r.createAccount(false) })
	for _, kind := range []string{"name", "enabled", "platform-admin", "reset-password"} {
		k := kind
		method := "PUT"
		if k == "reset-password" {
			method = "POST"
		}
		a.route(method, "/api/v1/users/{id}/"+k, false, func(r *Request) any {
			r.admin()
			uid := r.Params["id"]
			u := r.one("SELECT * FROM ts_user WHERE id=? FOR UPDATE", uid)
			if u == nil {
				missing()
			}
			b := r.body()
			action := ""
			switch k {
			case "name":
				name := strings.TrimSpace(b.Text("displayName"))
				if name == "" || length(name) > 100 {
					invalid("DISPLAY_NAME_INVALID", "姓名应为 1 至 100 个字符")
				}
				r.exec("UPDATE ts_user SET display_name=? WHERE id=?", name, uid)
				action = "ACCOUNT_RENAMED"
			case "enabled":
				enabled := b.Boolean("enabled")
				if !enabled && uid == r.actor() {
					invalid("SELF_DISABLE", "不能停用当前登录账号")
				}
				if enabled == u.Bool("enabled") {
					return managedAccount(u)
				}
				if !enabled {
					if u.Bool("platform_admin") && r.count("SELECT COUNT(*) FROM ts_user WHERE enabled=TRUE AND platform_admin=TRUE") <= 1 {
						invalid("LAST_ADMIN", "必须保留至少一个可用的平台管理员")
					}
					if r.count(`SELECT COUNT(*) FROM ts_project_role r WHERE r.user_id=? AND r.role_code='MANAGER' AND NOT EXISTS (SELECT 1 FROM ts_project_role other JOIN ts_user u ON u.id=other.user_id WHERE other.project_id=r.project_id AND other.role_code='MANAGER' AND other.user_id<>? AND u.enabled=TRUE)`, uid, uid) > 0 {
						invalid("SOLE_PROJECT_MANAGER", "请先为其负责的项目指定另一名可用经理")
					}
					if r.count("SELECT COUNT(*) FROM ts_project WHERE owner_id=?", uid) > 0 {
						invalid("PROJECT_OWNER", "请先转交其负责的项目")
					}
					if r.count(`SELECT COUNT(*) FROM ts_work_item w JOIN ts_project p ON p.id=w.project_id WHERE p.status<>'ARCHIVED' AND (w.owner_id=? OR w.reviewer_id=?) AND w.status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')`, uid, uid) > 0 {
						invalid("ACTIVE_WORK_ASSIGNMENT", "请先转交其负责或待验收的工作项")
					}
					r.exec("UPDATE ts_todo SET status='CANCELLED' WHERE user_id=? AND status='OPEN'", uid)
				}
				r.exec("UPDATE ts_user SET enabled=?,credential_revision=credential_revision+1 WHERE id=?", enabled, uid)
				action = "ACCOUNT_DISABLED"
				if enabled {
					action = "ACCOUNT_ENABLED"
				}
			case "platform-admin":
				admin := b.Boolean("platformAdmin")
				if !admin && uid == r.actor() {
					invalid("SELF_DEMOTION", "不能撤销自己的平台管理员权限")
				}
				if admin == u.Bool("platform_admin") {
					return managedAccount(u)
				}
				if !admin && u.Bool("enabled") && r.count("SELECT COUNT(*) FROM ts_user WHERE enabled=TRUE AND platform_admin=TRUE") <= 1 {
					invalid("LAST_ADMIN", "必须保留至少一个可用的平台管理员")
				}
				r.exec("UPDATE ts_user SET platform_admin=? WHERE id=?", admin, uid)
				action = "PLATFORM_ADMIN_GRANTED"
				if !admin {
					action = "PLATFORM_ADMIN_REVOKED"
				}
			case "reset-password":
				r.exec("UPDATE ts_user SET password_hash=?,credential_revision=credential_revision+1 WHERE id=?", passwordHash(b.Text("password")), uid)
				action = "PASSWORD_RESET"
				r.Status = 204
			}
			r.accountAudit(uid, action)
			return managedAccount(r.one("SELECT * FROM ts_user WHERE id=?", uid))
		})
	}
	a.route("GET", "/api/v1/system/info", true, func(r *Request) any {
		return Object{"name": "TeamSync", "displayName": "合拍团队协作平台", "apiVersion": "v1"}
	})
}
