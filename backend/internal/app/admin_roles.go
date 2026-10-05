package app

import "time"

type AdminRoleOption struct {
	Role        string `json:"role"`
	Label       string `json:"label"`
	AccountName string `json:"accountName"`
}

var adminRoleOptions = []AdminRoleOption{
	{"ALL", "管理员 · 全部角色", "admin"},
	{"PRODUCT", "产品", "admin_product"},
	{"DESIGN", "UI 设计", "admin_ui"},
	{"DEVELOPMENT", "研发", "admin_dev"},
	{"TEST", "测试", "admin_test"},
	{"MANAGER", "项目经理", "admin_manager"},
}

func adminRoles(mode string) []string {
	if mode == "ALL" {
		return append([]string{}, projectRoles...)
	}
	if contains(projectRoles, mode) {
		return []string{mode}
	}
	return []string{}
}

func (r *Request) administrator() bool { return r.User.Bool("platform_admin") }

func (r *Request) activeAdminRole() string {
	if !r.administrator() {
		return ""
	}
	if r.Session != nil && contains(projectRoles, r.Session.ActiveRole) {
		return r.Session.ActiveRole
	}
	if r.AIToken != nil && contains(projectRoles, r.AIToken.String("active_role")) {
		return r.AIToken.String("active_role")
	}
	return "ALL"
}

func (r *Request) administratorHasRole(role string) bool {
	return r.administrator() && contains(adminRoles(r.activeAdminRole()), role)
}

func (r *Request) authView() Object {
	view := accountView(r.User)
	view["canSwitchRole"] = r.administrator()
	view["activeRole"] = r.activeAdminRole()
	view["roleLabel"] = ""
	view["roleAccountName"] = r.User.String("username")
	view["roleOptions"] = []AdminRoleOption{}
	view["platformAdmin"] = r.administrator() && r.activeAdminRole() == "ALL"
	if r.administrator() {
		view["roleOptions"] = adminRoleOptions
		for _, option := range adminRoleOptions {
			if option.Role == r.activeAdminRole() {
				view["roleLabel"], view["roleAccountName"] = option.Label, option.AccountName
				break
			}
		}
	}
	return view
}

func (r *Request) rotateSession(role string) {
	previous := ""
	if r.Session != nil {
		previous = r.Session.PrimaryID
	}
	r.Session = &Session{ID: id(), PrimaryID: id(), PreviousID: previous, UserID: r.actor(), CredentialRevision: r.User.Int("credential_revision"), ActiveRole: role, CSRF: token(), Created: time.Now().UnixMilli(), Fresh: true}
	r.cookie(r.Session.ID, false)
}

func (r *Request) switchAdminRole() any {
	if !r.administrator() {
		abort(403, "PLATFORM_ADMIN_REQUIRED", "只有平台管理员可以切换角色")
	}
	role := r.body().Text("role")
	if role != "ALL" && !contains(projectRoles, role) {
		invalid("ADMIN_ROLE_INVALID", "请选择有效的管理员角色")
	}
	if role != r.activeAdminRole() {
		r.rotateSession(role)
		r.accountAudit(r.actor(), "ADMIN_ROLE_SWITCHED_"+role)
	}
	r.Headers.Set("Cache-Control", "no-store")
	return r.authView()
}
