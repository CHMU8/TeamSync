package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/url"
	"sort"
	"strings"
)

// Business capabilities share the application's route registry and its object
// permissions. Session bootstrap and role switching cannot change a PAT's
// principal; webhooks have their own authentication protocol.
func aiPlatformRoute(route *Route) bool {
	if route == nil || route.Pattern == "/api/v1/auth/role" {
		return false
	}
	return !route.Public || route.Pattern == "/api/v1/system/info"
}

func aiRouteReadOnly(route *Route) bool {
	return route.Method == "GET" || route.Method == "HEAD" || (route.Method == "POST" && aiReadPostRoutes[route.Pattern])
}

const maxMCPRequest = (maxAttachment+2)/3*4 + 1024*1024
const aiDownloadChunk = 256 * 1024

type aiDownloadOptions struct{ Offset, Length int }
type aiDownloadContextKey struct{}

func aiDownloadResult(ctx context.Context, w *aiResponse) Object {
	data := w.body.Bytes()
	options, ok := ctx.Value(aiDownloadContextKey{}).(aiDownloadOptions)
	if !ok {
		options.Length = aiDownloadChunk
	}
	if options.Offset < 0 || options.Offset > len(data) || options.Length < 1 || options.Length > aiDownloadChunk {
		invalid("AI_DOWNLOAD_RANGE_INVALID", "下载偏移超出文件范围，单次最多读取 256 KiB")
	}
	end := min(options.Offset+options.Length, len(data))
	_, params, _ := mime.ParseMediaType(w.header.Get("Content-Disposition"))
	out := Object{"fileName": params["filename"], "mimeType": w.header.Get("Content-Type"), "byteSize": len(data), "sha256": secretHash(string(data)), "offset": options.Offset, "contentBase64": base64.StdEncoding.EncodeToString(data[options.Offset:end]), "complete": end == len(data)}
	if end < len(data) {
		out["nextOffset"] = end
	}
	return out
}

func aiMultipartRoute(route *Route) bool {
	return route != nil && route.Method != "GET" && route.Method != "DELETE" && (strings.HasSuffix(route.Pattern, "/attachments") || strings.HasSuffix(route.Pattern, "/with-attachments"))
}

// File bytes come from the client, never from a server path or arbitrary URL.
// Reuse the normal multipart handlers, MIME checks, storage and rollback hooks.
func aiMultipartBody(input Object) (*bytes.Buffer, string) {
	files := aiRows(input["files"])
	if len(files) < 1 || len(files) > 8 {
		invalid("ATTACHMENT_INVALID", "请提供 1 至 8 个附件")
	}
	buffer := &bytes.Buffer{}
	w := multipart.NewWriter(buffer)
	fields := asObject(input["fields"])
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value, ok := fields[key].(string)
		if !ok {
			invalid("INVALID_REQUEST", "multipart fields 的值必须是字符串；payload 使用 JSON 字符串")
		}
		must(w.WriteField(key, value))
	}
	total := 0
	for _, file := range files {
		encoded := file.Text("contentBase64")
		if len(encoded) > (maxAttachment+2)/3*4 {
			invalid("ATTACHMENT_INVALID", "附件总大小不能超过 20 MiB")
		}
		data, err := base64.StdEncoding.Strict().DecodeString(encoded)
		if err != nil || len(data) == 0 {
			invalid("ATTACHMENT_INVALID", "附件内容必须是有效的非空 Base64")
		}
		total += len(data)
		if total > maxAttachment {
			invalid("ATTACHMENT_INVALID", "附件总大小不能超过 20 MiB")
		}
		field := file.Text("field")
		if field == "" {
			field = "file"
		}
		if field != "file" && field != "files" {
			invalid("ATTACHMENT_INVALID", "附件字段只支持 file 或 files")
		}
		part, err := w.CreateFormFile(field, safeFileName(required(file.Text("fileName"), 200, "请提供文件名")))
		must(err)
		_, err = part.Write(data)
		must(err)
	}
	must(w.Close())
	return buffer, w.FormDataContentType()
}

func (r *Request) aiMutationInput() []byte {
	if strings.HasPrefix(r.HTTP.Header.Get("Content-Type"), "multipart/form-data") {
		r.multipart()
		files := Object{}
		for field, headers := range r.HTTP.MultipartForm.File {
			items := Rows{}
			for _, header := range headers {
				f, err := header.Open()
				must(err)
				data, err := io.ReadAll(io.LimitReader(f, maxAttachment+1))
				_ = f.Close()
				must(err)
				items = append(items, Object{"name": header.Filename, "size": len(data), "sha256": secretHash(string(data))})
			}
			files[field] = items
		}
		encoded, err := json.Marshal(Object{"fields": r.HTTP.MultipartForm.Value, "files": files})
		must(err)
		return encoded
	}
	if r.HTTP.Body == nil || r.HTTP.ContentLength == 0 {
		r.Input = Object{}
	}
	encoded, err := json.Marshal(r.body())
	must(err)
	return encoded
}

func aiOperationCategory(path string) string {
	for _, pair := range [][2]string{{"/ai/tokens", "令牌 tokens"}, {"/documents", "资料文档附件 documents"}, {"/schedule", "工时排期容量 schedule"}, {"/planning", "工时设置 planning"}, {"/gantt", "甘特计划 gantt"}, {"/releases", "交付版本 releases"}, {"/code", "代码仓库 code"}, {"/skill", "Skill 库"}, {"/work-items", "工作项任务需求BUG work-items"}, {"/subsystems", "子系统 subsystems"}, {"/members", "项目成员 members"}, {"join-", "项目加入审批 join"}, {"project-join", "项目加入审批 join"}, {"/users", "账号 users"}, {"/auth", "身份账号 auth"}, {"/inbox", "通知待办 inbox"}, {"/boards", "看板 boards"}, {"/reports", "报告 reports"}, {"/projects", "项目 projects"}} {
		if strings.Contains(path, pair[0]) {
			return pair[1]
		}
	}
	return "系统 system"
}

func aiOperationView(route *Route, writable, detail bool) Object {
	readOnly := aiRouteReadOnly(route)
	view := Object{"operationId": route.Method + " " + route.Pattern, "method": route.Method, "pathTemplate": route.Pattern, "category": aiOperationCategory(route.Pattern), "readOnly": readOnly, "availableWithToken": readOnly || writable, "tool": "read_platform"}
	if !readOnly {
		view["tool"] = "write_platform"
	}
	if !detail {
		return view
	}
	params := Object{}
	required := []string{}
	for _, part := range strings.Split(route.Pattern, "/") {
		if strings.HasPrefix(part, "{") {
			name := strings.Trim(part, "{}")
			params[name] = aiString("从查询结果取得的真实路径参数", 200)
			required = append(required, name)
		}
	}
	view["pathParamsSchema"] = aiSchema(params, required...)
	view["requestGuide"] = aiPlatformGuide(route)
	view["permissions"] = "使用当前令牌的账号与固定角色，沿用网页对象权限、归档限制和 revision 校验。availableWithToken 不代表拥有目标对象的操作权限。"
	view["encoding"] = "json"
	if aiMultipartRoute(route) {
		view["encoding"] = "multipart"
		view["fileLimitBytes"] = maxAttachment
	}
	if !readOnly {
		view["requestKeyRequired"] = true
		view["retry"] = "相同操作复用 requestKey。扩展操作的重试返回已完成回执及 resultId，详情需重新查询；密钥只在首次响应中返回。"
	}
	return view
}

func (a *App) platformOperation(operationID string) *Route {
	for i := range a.Routes {
		route := &a.Routes[i]
		if route.Method+" "+route.Pattern == operationID && aiPlatformRoute(route) {
			return route
		}
	}
	invalid("AI_OPERATION_UNKNOWN", "请先调用 list_platform_operations 获取有效 operationId")
	return nil
}

func aiOperationPath(route *Route, input Object) string {
	parts := strings.Split(route.Pattern, "/")
	params, used := asObject(input["pathParams"]), map[string]bool{}
	for i, part := range parts {
		if !strings.HasPrefix(part, "{") {
			continue
		}
		key := strings.Trim(part, "{}")
		value := params.Text(key)
		if value == "" || value == "." || value == ".." || strings.ContainsAny(value, "/\\%?#\r\n\x00") || strings.TrimSpace(value) != value {
			invalid("AI_PATH_PARAMETER_INVALID", "路径参数不正确 "+key)
		}
		used[key] = true
		parts[i] = url.PathEscape(value)
	}
	for key := range params {
		if !used[key] {
			invalid("AI_PATH_PARAMETER_INVALID", "未知路径参数 "+key)
		}
	}
	path := strings.Join(parts, "/")
	query := url.Values{}
	for key, value := range asObject(input["query"]) {
		switch value.(type) {
		case nil:
			query.Set(key, "")
		case string, bool, json.Number, float64, int, int64:
			query.Set(key, fmt.Sprint(value))
		default:
			invalid("INVALID_REQUEST", "query 仅接受字符串、数字、布尔值或 null")
		}
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return path
}

func (a *App) executePlatformMCP(ctx context.Context, name string, input Object) (Object, error) {
	writable, _ := ctx.Value(aiWriteContextKey{}).(bool)
	if name == "list_platform_operations" {
		items := Rows{}
		q := strings.ToLower(input.Text("q"))
		for i := range a.Routes {
			route := &a.Routes[i]
			if !aiPlatformRoute(route) || (input.Text("method") != "" && input.Text("method") != route.Method) {
				continue
			}
			view := aiOperationView(route, writable, false)
			if q == "" || strings.Contains(strings.ToLower(view.String("category")+" "+view.String("operationId")), q) {
				items = append(items, view)
			}
		}
		page, size := 1, 30
		if input["page"] != nil {
			page = int(input.Integer("page", 1, 100000))
		}
		if input["size"] != nil {
			size = int(input.Integer("size", 1, 100))
		}
		start := min((page-1)*size, len(items))
		return Object{"data": paged(items[start:min(start+size, len(items))], int64(len(items)), page, size), "note": "目录来自当前服务实际注册的业务接口。先用 get_platform_operation 查看参数。网页登录、CSRF、会话角色切换及 Webhook 使用各自认证入口。"}, nil
	}
	route := a.platformOperation(input.Text("operationId"))
	if name == "get_platform_operation" {
		return aiOperationView(route, writable, true), nil
	}
	readOnly := aiRouteReadOnly(route)
	if (name == "read_platform" && !readOnly) || (name == "write_platform" && (readOnly || !writable)) {
		return nil, &aiAPIError{403, Object{"code": "AI_SCOPE_DENIED", "message": "操作与工具读写范围不符"}}
	}
	path := aiOperationPath(route, input)
	// A parameter cannot select a different registered static route (for
	// example projectId=tree). Discovery and execution must refer to one route.
	parsed, err := url.Parse(path)
	must(err)
	for i := range a.Routes {
		candidate := &a.Routes[i]
		if candidate.Method != route.Method {
			continue
		}
		if _, matches := pathMatch(candidate.Pattern, parsed.Path); matches {
			if candidate != route {
				invalid("AI_PATH_PARAMETER_INVALID", "路径参数命中了不同的操作")
			}
			break
		}
	}
	if name == "read_platform" {
		length := aiDownloadChunk
		if input["length"] != nil {
			length = int(input.Integer("length", 1, aiDownloadChunk))
		}
		offset := int(input.OptionalInteger("offset", 0, 1<<31, 0))
		ctx = context.WithValue(ctx, aiDownloadContextKey{}, aiDownloadOptions{offset, length})
	}
	var result aiAPIResult
	if aiMultipartRoute(route) {
		if input["body"] != nil {
			invalid("INVALID_REQUEST", "附件接口使用 fields 和 files，不接受 JSON body")
		}
		body, contentType := aiMultipartBody(input)
		result, err = a.aiHTTPRequest(ctx, route.Method, path, body, contentType, input.Text("requestKey"))
	} else {
		if input["files"] != nil || input["fields"] != nil {
			invalid("INVALID_REQUEST", "此操作只接受 JSON body")
		}
		body := asObject(input["body"])
		if body == nil {
			body = Object{}
		}
		if !readOnly {
			body = aiCopy(body)
			if supplied := body.Text("requestKey"); supplied != "" && supplied != input.Text("requestKey") {
				invalid("AI_REQUEST_KEY_REUSED", "body.requestKey 必须与工具 requestKey 相同")
			}
			body["requestKey"] = input["requestKey"]
		}
		result, err = a.aiAPI(ctx, route.Method, path, body, input.Text("requestKey"))
	}
	if err != nil {
		return nil, err
	}
	out := a.aiResult(ctx, result, path)
	out["operationId"] = input["operationId"]
	if !readOnly {
		out["saved"] = true
	}
	return out, nil
}
