package app

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func (a *App) executeMCPTool(ctx context.Context, name string, input Object) (Object, error) {
	if shortcut, ok := platformShortcuts()[name]; ok {
		return a.executePlatformShortcut(ctx, shortcut, input)
	}
	switch name {
	case "list_platform_operations", "get_platform_operation", "read_platform", "write_platform":
		return a.executePlatformMCP(ctx, name, input)
	case "get_project_code", "get_work_code", "get_work_comment", "find_work_by_commit", "resolve_code_reference", "link_work_code", "unlink_work_code":
		return a.executeCodeMCP(ctx, name, input)
	case "list_skills", "get_skill", "get_project_skills", "validate_work_items", "preview_work_items", "apply_work_items":
		return a.executeSkillMCP(ctx, name, input)
	case "get_work_tree":
		path := "/projects/" + aiID(input, "projectId") + "/work-items"
		query := aiQuery(input, "type", "status", "state", "ownerId", "subsystemId", "q", "risk", "targetVersion", "page", "size")
		sourceQuery := "?view=tree"
		if query != "" {
			sourceQuery += "&" + strings.TrimPrefix(query, "?")
		}
		out, err := a.aiReadResponse(ctx, "/api/v1"+path+"/tree"+query, path+sourceQuery, "")
		if err == nil {
			stack := aiRows(asObject(out["data"])["items"])
			for len(stack) > 0 {
				node := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				node["sourceUrl"] = a.aiOrigin(ctx) + path + "/" + node.String("id")
				stack = append(stack, aiRows(node["children"])...)
			}
		}
		return out, err
	case "draft_weekly_report":
		if input["projectId"] != nil {
			aiID(input, "projectId")
		}
		return a.aiReadResponse(ctx, "/api/v1/reports/weekly"+reportQuery(input), "/my-work", "")
	case "draft_release_notes":
		path := "/projects/" + aiID(input, "projectId") + "/releases/" + aiID(input, "releaseId")
		return a.aiReadResponse(ctx, "/api/v1"+path+"/draft-notes", path, "")
	case "get_current_user":
		return a.aiReadResponse(ctx, "/api/v1/auth/me", "/settings/ai", "")
	case "list_projects":
		return a.aiReadResponse(ctx, "/api/v1/projects"+aiQuery(input, "page", "size"), "/projects", "PROJECT")
	case "get_my_work":
		return a.aiMyWork(ctx, input)
	case "search":
		query := aiQuery(input, "q", "kind", "projectId", "subsystemId", "page", "size")
		// Search distinguishes PUBLIC from all scopes; its API accepts null as
		// an explicit public filter via the empty query parameter too.
		return a.aiReadResponse(ctx, "/api/v1/search"+query, "/search"+query, "search")
	case "get_project_context":
		return a.aiProjectContext(ctx, input)
	case "list_work_items":
		path := "/projects/" + aiID(input, "projectId") + "/work-items"
		query := aiQuery(input, "type", "status", "state", "ownerId", "subsystemId", "q", "risk", "targetVersion", "page", "size")
		return a.aiReadResponse(ctx, "/api/v1"+path+query, path+query, "WORK")
	case "get_work_item":
		return a.aiWorkItem(ctx, input)
	case "list_documents":
		path := "/projects/" + aiID(input, "projectId") + "/documents"
		query := aiQuery(input, "q", "type", "subsystemId", "page", "size")
		return a.aiReadResponse(ctx, "/api/v1"+path+query, path+query, "DOCUMENT")
	case "get_document":
		return a.aiDocument(ctx, input)
	case "read_url":
		return a.aiReadURL(ctx, input.Text("url"))
	case "create_work_item", "update_work_item", "transition_work_item", "add_work_comment", "set_work_blocked", "complete_todo":
		return a.aiWrite(ctx, name, input)
	default:
		return nil, &aiAPIError{404, Object{"code": "AI_TOOL_NOT_FOUND", "message": "没有此合拍工具"}}
	}
}

func (a *App) aiMyWork(ctx context.Context, input Object) (Object, error) {
	query := aiQuery(input, "mode", "state", "projectId", "type", "status", "ownerId", "risk", "q", "targetVersion", "page", "size")
	work, err := a.aiGet(ctx, "/api/v1/work-items/mine"+query)
	if err != nil {
		return nil, err
	}
	todoQuery := url.Values{"status": {"OPEN"}, "page": {"1"}}
	if input.Text("projectId") != "" {
		todoQuery.Set("projectId", input.Text("projectId"))
	}
	if input["todoPage"] != nil {
		todoQuery.Set("page", input.String("todoPage"))
	}
	if input["size"] != nil {
		todoQuery.Set("size", input.String("size"))
	}
	todos, err := a.aiGet(ctx, "/api/v1/inbox/todos?"+todoQuery.Encode())
	if err != nil {
		return nil, err
	}
	counts, err := a.aiGet(ctx, "/api/v1/inbox/counts")
	if err != nil {
		return nil, err
	}
	a.aiPageLinks(ctx, work, "WORK")
	a.aiPageLinks(ctx, todos, "TODO")
	notifications := asObject(counts)
	delete(notifications, "openTodos")
	return Object{
		"workItems": work, "documentTodos": todos, "notificationCounts": notifications,
		"projectId": input["projectId"], "sourceUrl": a.aiOrigin(ctx) + "/my-work", "observedAt": now(),
		"note": "工作项和资料待办独立分页，均遵循项目筛选；通知计数是全局未读数量，不是待办数量。",
	}, nil
}

func (a *App) aiProjectContext(ctx context.Context, input Object) (Object, error) {
	path := "/projects/" + aiID(input, "projectId")
	project, err := a.aiGet(ctx, "/api/v1"+path)
	if err != nil {
		return nil, err
	}
	subsystems, err := a.aiGet(ctx, "/api/v1"+path+"/subsystems")
	if err != nil {
		return nil, err
	}
	members, err := a.aiGet(ctx, "/api/v1"+path+"/members")
	if err != nil {
		return nil, err
	}
	if _, scoped := input["subsystemId"]; scoped {
		eligible, err := a.aiGet(ctx, "/api/v1"+path+"/work-items/eligible-members"+aiQuery(input, "subsystemId"))
		if err != nil {
			return nil, err
		}
		allowed := map[string]bool{}
		for _, member := range aiRows(eligible) {
			allowed[member.String("id")] = true
		}
		filtered := Rows{}
		for _, member := range aiRows(members) {
			if allowed[member.String("id")] {
				filtered = append(filtered, member)
			}
		}
		members = filtered
	}
	out := Object{"project": project, "subsystems": subsystems, "members": members, "sourceUrl": a.aiOrigin(ctx) + path}
	skills, err := a.aiGet(ctx, "/api/v1"+path+"/skills")
	if err != nil {
		return nil, err
	}
	out["skills"] = skills
	if _, scoped := input["subsystemId"]; !scoped {
		summary, err := a.aiGet(ctx, "/api/v1"+path+"/summary?scope=descendants")
		if err != nil {
			return nil, err
		}
		out["summary"] = summary
	}
	return out, nil
}

func (a *App) aiWorkItem(ctx context.Context, input Object) (Object, error) {
	path := "/projects/" + aiID(input, "projectId") + "/work-items/" + aiID(input, "itemId")
	result, err := a.aiAPI(ctx, "GET", "/api/v1"+path, nil, "")
	if err != nil {
		return nil, err
	}
	page := input.String("commentPage")
	if page == "" {
		page = "1"
	}
	commentPath := "/api/v1" + path + "/comments?page=" + url.QueryEscape(page) + "&size=20"
	if input.Text("commentId") != "" {
		commentPath += "&commentId=" + aiID(input, "commentId")
	}
	comments, err := a.aiGet(ctx, commentPath)
	if err != nil {
		return nil, err
	}
	view := asObject(result.Data)
	view["comments"] = comments
	code, err := a.aiGet(ctx, "/api/v1"+path+"/code-references")
	if err != nil {
		return nil, err
	}
	view["codeReferences"] = asObject(code)["codeReferences"]
	for _, doc := range aiRows(view["documents"]) {
		doc["sourceUrl"] = a.aiOrigin(ctx) + "/projects/" + input.Text("projectId") + "/documents/" + doc.String("documentId") + "/versions/" + doc.String("versionId")
	}
	for _, child := range aiRows(view["children"]) {
		child["sourceUrl"] = a.aiOrigin(ctx) + "/projects/" + input.Text("projectId") + "/work-items/" + child.String("id")
	}
	return a.aiResult(ctx, result, path), nil
}

func (a *App) aiDocument(ctx context.Context, input Object) (Object, error) {
	path := "/projects/" + aiID(input, "projectId") + "/documents/" + aiID(input, "documentId")
	if input.Bool("includeDraft") && input.Text("versionId") != "" {
		invalid("AI_DOCUMENT_MODE_INVALID", "固定版本和草稿不能同时选择")
	}
	if input.Text("versionId") != "" {
		path += "/versions/" + aiID(input, "versionId")
		out, err := a.aiReadResponse(ctx, "/api/v1"+path, path, "")
		if err != nil {
			return nil, err
		}
		out["contentState"] = "published"
		return out, nil
	}
	result, err := a.aiAPI(ctx, "GET", "/api/v1"+path, nil, "")
	if err != nil {
		return nil, err
	}
	view := asObject(result.Data)
	state := "unpublished"
	data := Object{"document": view["document"], "currentVersion": view["currentVersion"]}
	if input.Bool("includeDraft") {
		if view["draft"] == nil {
			forbidden("只有资料作者或当前范围内有权限的经理可以读取草稿")
		}
		data["draft"], state = view["draft"], "draft_included"
	} else if version := asObject(view["currentVersion"]); version != nil {
		metadata := asObject(data["document"])
		metadata["title"], metadata["summary"] = version["title"], version["summary"]
		path += "/versions/" + version.String("id")
		state = "published"
	} else {
		data["note"] = "此资料尚无正式版本；如需读取本人有权限的草稿，请显式指定 includeDraft=true。"
	}
	result.Data = data
	out := a.aiResult(ctx, result, path)
	out["contentState"] = state
	return out, nil
}

func (a *App) aiWrite(ctx context.Context, name string, input Object) (Object, error) {
	method, path, source := "POST", "", ""
	body := aiCopy(input, "projectId", "itemId", "requestKey", "todoId")
	if name == "complete_todo" {
		path, source = "/api/v1/inbox/todos/"+aiID(input, "todoId")+"/complete", "/my-work?tab=todos"
		body = Object{}
	} else {
		source = "/projects/" + aiID(input, "projectId") + "/work-items"
		if name != "create_work_item" {
			source += "/" + aiID(input, "itemId")
		}
		path = "/api/v1" + source
		switch name {
		case "create_work_item":
			if body["priority"] == nil {
				body["priority"] = 2
			}
		case "update_work_item":
			current, err := a.aiGet(ctx, path)
			if err != nil {
				return nil, err
			}
			view := asObject(current)
			item := asObject(view["item"])
			body = Object{"type": item["type"], "subsystemId": item["subsystemId"], "revision": input["revision"], "parentId": item["parentId"]}
			for key := range aiEditableFields() {
				body[key] = item[key]
			}
			body["collaboratorIds"] = view["collaboratorIds"]
			if input["skillVersionId"] != nil {
				body["skillVersionId"] = input["skillVersionId"]
			}
			for key, value := range asObject(input["changes"]) {
				body[key] = value
			}
			method = "PUT"
		case "transition_work_item":
			path += "/transition"
		case "add_work_comment":
			path += "/comments"
			body["requestKey"] = input["requestKey"]
		case "set_work_blocked":
			method, path = "PUT", path+"/blocked"
		}
	}
	result, err := a.aiAPI(ctx, method, path, body, input.Text("requestKey"))
	if err != nil {
		return nil, err
	}
	if name == "create_work_item" {
		source += "/" + asObject(asObject(result.Data)["item"]).String("id")
	}
	if name == "add_work_comment" {
		source += "?commentId=" + asObject(result.Data).String("id")
	}
	out := a.aiResult(ctx, result, source)
	out["saved"] = true
	return out, nil
}

// Resolve links into known business routes only. There is intentionally no
// network fetch and no forwarding of credentials to a user-supplied address.
func resolveAIURL(raw, origin, publicURL string) (*url.URL, error) {
	if len(raw) > 2048 || strings.TrimSpace(raw) != raw || raw == "" || strings.Contains(raw, "\\") {
		return nil, &aiAPIError{400, Object{"code": "AI_URL_INVALID", "message": "请提供有效的合拍页面链接"}}
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Opaque != "" || (u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https") {
		return nil, &aiAPIError{400, Object{"code": "AI_URL_INVALID", "message": "只支持不含凭据的合拍 HTTP/HTTPS 页面链接"}}
	}
	if u.Host != "" || u.Scheme != "" {
		actual := u.Scheme + "://" + u.Host
		if actual != origin && (publicURL == "" || actual != publicURL) {
			return nil, &aiAPIError{400, Object{"code": "AI_URL_OUTSIDE_INSTANCE", "message": "链接不属于当前合拍实例，请使用该实例的页面地址"}}
		}
	} else if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(raw, "//") {
		return nil, &aiAPIError{400, Object{"code": "AI_URL_INVALID", "message": "相对页面链接必须以单个 / 开头"}}
	}
	if strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") || strings.Contains(strings.ToLower(u.EscapedPath()), "%5c") {
		return nil, &aiAPIError{400, Object{"code": "AI_URL_INVALID", "message": "页面路径不正确"}}
	}
	return u, nil
}

func (a *App) aiReadURL(ctx context.Context, raw string) (Object, error) {
	invocation, _ := ctx.Value(aiContextKey{}).(*aiInvocation)
	u, err := resolveAIURL(raw, invocation.Origin, a.Config.PublicURL)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	input := Object{}
	for _, key := range []string{"q", "type", "status", "state", "mode", "risk", "ownerId", "projectId", "subsystemId", "targetVersion", "kind", "view", "commentId"} {
		if values, ok := u.Query()[key]; ok {
			input[key] = values[0]
		}
	}
	for _, key := range []string{"page", "size"} {
		if value := u.Query().Get(key); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				invalid("AI_PAGE_INVALID", "页码或分页数量不正确")
			}
			input[key] = n
		}
	}
	if u.Path == "/" || u.Path == "/projects" {
		return a.executeMCPTool(ctx, "list_projects", input)
	}
	if u.Path == "/my-work" || u.Path == "/inbox" || u.Path == "/work-items/mine" {
		return a.aiMyWork(ctx, input)
	}
	if u.Path == "/search" {
		return a.executeMCPTool(ctx, "search", input)
	}
	if u.Path == "/skills" {
		if vid := u.Query().Get("versionId"); vid != "" {
			return a.executeSkillMCP(ctx, "get_skill", Object{"versionId": vid})
		}
		return a.executeSkillMCP(ctx, "list_skills", input)
	}
	if len(parts) == 2 && parts[0] == "tasks" {
		current, err := a.aiGet(ctx, "/api/v1/work-items/"+url.PathEscape(parts[1]))
		if err != nil {
			return nil, err
		}
		item := asObject(asObject(current)["item"])
		return a.aiWorkItem(ctx, Object{"projectId": item["projectId"], "itemId": item["id"], "commentId": input["commentId"]})
	}
	if len(parts) >= 2 && parts[0] == "projects" {
		input["projectId"] = parts[1]
		pid := aiID(input, "projectId")
		base := "/projects/" + pid
		switch {
		case len(parts) == 3 && parts[2] == "code":
			return a.executeCodeMCP(ctx, "get_project_code", input)
		case len(parts) == 3 && parts[2] == "skills":
			return a.executeSkillMCP(ctx, "get_project_skills", input)
		case len(parts) == 2:
			return a.aiProjectContext(ctx, input)
		case len(parts) == 3 && parts[2] == "work-items":
			if input.Text("view") == "tree" {
				return a.executeMCPTool(ctx, "get_work_tree", input)
			}
			return a.executeMCPTool(ctx, "list_work_items", input)
		case len(parts) == 4 && parts[2] == "work-items":
			input["itemId"] = parts[3]
			return a.aiWorkItem(ctx, input)
		case len(parts) == 4 && parts[2] == "subsystems":
			input["subsystemId"] = parts[3]
			aiID(input, "subsystemId")
			out, err := a.executeMCPTool(ctx, "list_work_items", input)
			if err == nil {
				out["sourceUrl"] = a.aiOrigin(ctx) + base + "/subsystems/" + parts[3]
			}
			return out, err
		case len(parts) == 3 && parts[2] == "documents":
			return a.executeMCPTool(ctx, "list_documents", input)
		case len(parts) == 4 && parts[2] == "documents":
			return a.aiDocument(ctx, Object{"projectId": pid, "documentId": parts[3]})
		case len(parts) == 6 && parts[2] == "documents" && parts[4] == "versions":
			return a.aiDocument(ctx, Object{"projectId": pid, "documentId": parts[3], "versionId": parts[5]})
		case len(parts) == 3 && parts[2] == "releases":
			return a.aiReadResponse(ctx, "/api/v1"+base+"/releases"+aiQuery(input, "page", "size"), base+"/releases", "RELEASE")
		case len(parts) == 4 && parts[2] == "releases":
			rid := aiID(Object{"releaseId": parts[3]}, "releaseId")
			return a.aiReadResponse(ctx, "/api/v1"+base+"/releases/"+rid, base+"/releases/"+rid, "")
		case (len(parts) == 3 && (parts[2] == "gantt" || parts[2] == "plan")) || (len(parts) == 4 && parts[2] == "plan" && parts[3] == "timeline"):
			if planID := u.Query().Get("planId"); planID != "" {
				planID = aiID(Object{"planId": planID}, "planId")
				return a.aiReadResponse(ctx, "/api/v1"+base+"/gantt/plans/"+planID, base+"/plan/timeline?planId="+url.QueryEscape(planID), "")
			}
			return a.aiReadResponse(ctx, "/api/v1"+base+"/gantt", base+"/plan/timeline", "")
		case (len(parts) == 3 && parts[2] == "schedule") || (len(parts) == 4 && parts[2] == "plan" && parts[3] == "workload"):
			week := u.Query().Get("weekStart")
			if week == "" {
				stamp := now()
				days := (int(stamp.Weekday()) + 6) % 7
				week = stamp.AddDate(0, 0, -days).Format(time.DateOnly)
			}
			query := "?weekStart=" + url.QueryEscape(week)
			return a.aiReadResponse(ctx, "/api/v1"+base+"/schedule"+query, base+"/plan/workload"+query, "")
		}
	}
	return nil, &aiAPIError{400, Object{"code": "AI_URL_UNSUPPORTED", "message": "此链接尚不支持直接读取，请提供项目、工作项、资料、交付版本或计划页面链接"}}
}
