package app

import (
	"context"
	"sort"
	"strings"
)

const platformMCPInstructions = `平台业务操作通过 list_platform_operations 搜索、get_platform_operation 查看参数，再用 read_platform 或 write_platform 执行。目录覆盖当前服务业务接口，权限以实际业务校验为准。令牌管理、资料创建/编辑/发布、附件上传、计划工时填写有直接工具。工时为计划投入，不能声称是实际工时。附件传入客户端读取的 Base64，不能传服务器文件路径；单次总大小最多 20 MiB。下载按 offset 分片，使用 nextOffset 继续并核对 sha256。扩展写入重试返回完成回执和 resultId，详情需重新读取，不重复执行；新密钥只在首次响应返回，不写进聊天转述、日志或配置示例。创建的令牌沿用本人角色且有效期不超过当前连接。正式发布、删除和撤销令牌仅在用户明确要求时执行；删除必须读取预览并按业务要求提交确认名称与 confirmationToken。`

type platformShortcut struct {
	Definition          mcpToolDefinition
	Operation           string
	PathKeys, QueryKeys []string
	Upload              bool
}

func platformShortcuts() map[string]platformShortcut {
	result := map[string]platformShortcut{}
	add := func(name, description, method, path string, fields Object, required []string, pathKeys, queryKeys []string, upload bool) {
		write := method != "GET"
		if write {
			aiWriteSchema(fields)
			required = append(required, "requestKey")
		}
		result[name] = platformShortcut{mcpToolDefinition{Name: name, Description: description, Schema: aiSchema(fields, required...), Write: write, Destructive: write}, method + " " + path, pathKeys, queryKeys, upload}
	}
	p := []string{"projectId"}
	d := []string{"projectId", "documentId"}
	w := []string{"projectId", "itemId"}
	docPath := "/api/v1/projects/{projectId}/documents"
	schedulePath := "/api/v1/projects/{projectId}/schedule"
	rev := func() Object {
		return aiNumber("刚读取的 revision；冲突时重新读取并评估", 0, 2147483647)
	}
	day := func() Object { return aiString("日期 YYYY-MM-DD", 10) }
	hours := func() Object {
		return Object{"type": "number", "minimum": 0, "maximum": 24, "multipleOf": 0.01, "description": "计划小时数，0 至 24，最多两位小数；0 清除该日分配"}
	}
	document := func() Object { return Object{"projectId": aiUUID("项目 ID"), "documentId": aiUUID("资料 ID")} }
	docFields := func() Object {
		return Object{"title": aiString("资料标题", 200), "summary": aiString("摘要；省略为空", 2000), "body": aiString("Markdown 正文；省略为空", 200000), "linkUrl": aiString("原型或设计链接", 2000), "linkKind": Object{"type": []string{"string", "null"}, "enum": []any{"FIXED", "LIVE", nil}}, "openApiSource": aiString("API 资料的 OpenAPI JSON/YAML", 200000)}
	}
	add("list_tokens", "查询本人的连接令牌状态及元数据，不返回密钥。", "GET", "/api/v1/ai/tokens", Object{}, nil, nil, nil, false)
	add("create_token", "按用户要求创建本人连接令牌；继承当前角色，有效期不超过当前连接。密钥仅首次返回，应直接保存到客户端安全配置。", "POST", "/api/v1/ai/tokens", Object{"name": aiString("连接名称", 80), "accessMode": aiEnum("连接权限", "read", "read-write"), "expiresInDays": aiNumber("有效天数，最终到期不晚于当前连接", 1, 365)}, []string{"name", "accessMode", "expiresInDays"}, nil, nil, false)
	add("revoke_token", "按用户要求撤销本人的指定令牌；撤销当前连接后后续调用立即失效。", "DELETE", "/api/v1/ai/tokens/{tokenId}", Object{"tokenId": aiUUID("要撤销的本人令牌 ID")}, []string{"tokenId"}, []string{"tokenId"}, nil, false)
	fields := docFields()
	fields["projectId"], fields["subsystemId"], fields["type"] = aiUUID("项目 ID"), aiOptionalUUID("子系统 ID；null 为公共范围"), aiEnum("资料类型", "MARKDOWN", "API", "PROTOTYPE", "UI")
	add("create_document", "创建资料草稿；发布是独立操作。", "POST", docPath, fields, []string{"projectId", "type", "title"}, p, nil, false)
	fields = docFields()
	fields["projectId"], fields["documentId"], fields["revision"] = aiUUID("项目 ID"), aiUUID("资料 ID"), rev()
	add("save_document_draft", "整体保存资料草稿，需读取 includeDraft=true 后保留原有字段；省略的正文、摘要和链接会清空。", "PUT", docPath+"/{documentId}/draft", fields, []string{"projectId", "documentId", "revision", "title"}, d, nil, false)
	fields = document()
	fields["revision"], fields["versionLabel"], fields["changeSummary"] = rev(), aiString("版本标签", 64), aiString("真实变更说明", 2000)
	for _, k := range []string{"notifyUserIds", "confirmUserIds"} {
		fields[k] = Object{"type": "array", "items": aiUUID("范围内成员 ID"), "maxItems": 100}
	}
	add("publish_document", "按用户要求将资料草稿发布为固定版本，可通知成员并创建确认待办。", "POST", docPath+"/{documentId}/publish", fields, []string{"projectId", "documentId", "revision", "versionLabel", "changeSummary"}, d, nil, false)
	for _, kind := range []string{"document", "work"} {
		fields = document()
		path, keys := docPath+"/{documentId}/attachments", d
		if kind == "work" {
			fields = aiWorkSchema()
			path = "/api/v1/projects/{projectId}/work-items/{itemId}/attachments"
			keys = w
		}
		fields["revision"], fields["fileName"], fields["contentBase64"] = rev(), aiString("原始文件名", 200), aiString("客户端读取的文件内容，标准 Base64；总大小最多 20 MiB", (maxAttachment+2)/3*4)
		add("upload_"+kind+"_attachment", "上传"+map[string]string{"document": "资料草稿", "work": "工作项"}[kind]+"附件，沿用网页格式与权限检查；需当前 revision。资料支持 PNG/JPEG/WebP/PDF，工作项另支持 MP4/TXT/LOG。", "POST", path, fields, append(append([]string{}, keys...), "revision", "fileName", "contentBase64"), keys, []string{"revision"}, true)
		fields = Object{"projectId": aiUUID("项目 ID"), "attachmentId": aiUUID("附件 ID"), "offset": aiNumber("起始字节，默认 0", 0, maxAttachment), "length": aiNumber("单片字节数，默认 262144", 1, aiDownloadChunk)}
		fields[keys[1]] = aiUUID("对象 ID")
		add("download_"+kind+"_attachment", "读取有权访问的附件 Base64 分片，按 nextOffset 继续并核对完整文件 sha256。", "GET", path+"/{attachmentId}/download", fields, append(append([]string{}, keys...), "attachmentId"), append(append([]string{}, keys...), "attachmentId"), nil, false)
	}
	fields = Object{"projectId": aiUUID("项目 ID"), "weekStart": day()}
	add("get_schedule", "读取某一周的计划工时、draftRevision 与正式排期；weekStart 必须为周一。", "GET", schedulePath, fields, []string{"projectId", "weekStart"}, p, []string{"weekStart"}, false)
	fields = Object{"projectId": aiUUID("项目 ID"), "revision": rev(), "itemId": aiUUID("TASK 或 BUG 的 ID"), "userId": aiUUID("当前范围成员 ID"), "workDate": day(), "hours": hours()}
	add("set_schedule_hours", "填写成员在工作项某一天的计划工时草稿；使用 get_schedule 返回的 draftRevision。0 清除该分配，正式发布另行操作。", "PUT", schedulePath+"/draft", fields, []string{"projectId", "revision", "itemId", "userId", "workDate", "hours"}, p, nil, false)
	add("preview_schedule_publish", "预览计划工时变化与容量冲突，取得发布 previewToken。", "GET", schedulePath+"/publish-preview", Object{"projectId": aiUUID("项目 ID")}, p, p, nil, false)
	add("publish_schedule", "项目经理按用户要求发布正式工时分配，需刚读取的 revision、previewToken 及真实说明。", "POST", schedulePath+"/publish", Object{"projectId": aiUUID("项目 ID"), "revision": rev(), "previewToken": aiString("发布预览返回的 previewToken", 64), "reason": aiString("发布说明", 2000), "conflictReason": aiString("存在可覆盖冲突时的说明", 2000)}, []string{"projectId", "revision", "previewToken", "reason"}, p, nil, false)
	add("get_capacity", "项目经理读取某一周的人员容量、请假、预留与已分配工时；weekStart 为周一。", "GET", schedulePath+"/capacity", Object{"projectId": aiUUID("项目 ID"), "weekStart": day()}, []string{"projectId", "weekStart"}, p, []string{"weekStart"}, false)
	return result
}

func (a *App) executePlatformShortcut(ctx context.Context, shortcut platformShortcut, input Object) (Object, error) {
	params, query := Object{}, Object{}
	for _, key := range shortcut.PathKeys {
		params[key] = input[key]
	}
	for _, key := range shortcut.QueryKeys {
		if v, ok := input[key]; ok {
			query[key] = v
		}
	}
	exclude := append(append([]string{"requestKey", "offset", "length"}, shortcut.PathKeys...), shortcut.QueryKeys...)
	args := Object{"operationId": shortcut.Operation, "pathParams": params, "query": query, "requestKey": input["requestKey"]}
	if shortcut.Upload {
		args["files"] = []any{Object{"fileName": input["fileName"], "contentBase64": input["contentBase64"]}}
	} else {
		args["body"] = aiCopy(input, exclude...)
	}
	tool := "read_platform"
	if shortcut.Definition.Write {
		tool = "write_platform"
	} else {
		for _, key := range []string{"offset", "length"} {
			if v, ok := input[key]; ok {
				args[key] = v
			}
		}
	}
	return a.executePlatformMCP(ctx, tool, args)
}

func platformMCPDefinitions() []mcpToolDefinition {
	openObject := func(description string) Object {
		return Object{"type": "object", "additionalProperties": true, "description": description}
	}
	common := func() Object {
		return Object{"operationId": aiString("list_platform_operations 返回的 operationId，原样使用", 300), "pathParams": openObject("路径模板的参数；从读取结果取得真实值"), "query": openObject("查询参数；字符串、数字、布尔值或 null"), "body": openObject("业务 JSON 请求体；先用 get_platform_operation 查看参数")}
	}
	read := common()
	read["offset"], read["length"] = aiNumber("下载字节偏移，默认 0", 0, maxAttachment), aiNumber("下载每片字节数，默认 262144", 1, aiDownloadChunk)
	write := common()
	write["fields"] = openObject("multipart 文本字段；所有值为字符串。with-attachments 的 payload 为 JSON 字符串")
	write["files"] = Object{"type": "array", "maxItems": 8, "minItems": 1, "items": aiSchema(Object{"field": aiEnum("默认 file；组合工作项上传使用 files", "file", "files"), "fileName": aiString("文件名", 200), "contentBase64": aiString("标准 Base64 文件内容", (maxAttachment+2)/3*4)}, "fileName", "contentBase64")}
	list := aiPageSchema()
	list["q"], list["method"] = aiString("按中文分类或路径搜索，例如 工时、令牌、文档、成员、gantt", 120), aiEnum("可选 HTTP 方法", "GET", "POST", "PUT", "DELETE")
	definitions := []mcpToolDefinition{
		{Name: "list_platform_operations", Description: "发现当前服务的完整业务操作目录，含令牌、账号、项目、成员、文档、附件、工时、甘特、交付、通知和 Skill 管理。按关键词分页搜索。", Schema: aiSchema(list)},
		{Name: "get_platform_operation", Description: "获取指定平台操作的路径参数、请求说明、读写类别与附件格式。调用通用工具前先读取。", Schema: aiSchema(Object{"operationId": aiString("目录中的 operationId", 300)}, "operationId")},
		{Name: "read_platform", Description: "执行目录中的只读业务操作（包含只读 POST 校验）。复用网页权限，文件返回 Base64 分片。", Schema: aiSchema(read, "operationId")},
		{Name: "write_platform", Description: "按用户要求执行目录中的写操作，复用网页权限、revision、发布预览和删除确认。上传用 files/fields，普通操作用 body。需唯一 requestKey。", Schema: aiSchema(aiWriteSchema(write), "operationId", "requestKey"), Write: true, Destructive: true},
	}
	shortcuts := platformShortcuts()
	keys := make([]string, 0, len(shortcuts))
	for name := range shortcuts {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		definitions = append(definitions, shortcuts[name].Definition)
	}
	return definitions
}

func aiPlatformGuide(route *Route) string {
	if guide := platformRequestGuides[route.Method+" "+route.Pattern]; guide != "" {
		return guide
	}
	if aiMultipartRoute(route) {
		if strings.HasSuffix(route.Pattern, "/with-attachments") {
			return "fields.payload 为 JSON 字符串 {item: 工作项创建/更新字段, files: [{id: UUID, inline: boolean}]}，files 按相同顺序传 field=files。item 更新需 revision。内嵌图片正文引用 teamsync-pending:<id>。附件总大小不超过 20 MiB。"
		}
		return "query.revision 为刚读取的修订号，files 为单个 {field: file, fileName, contentBase64}。文件上限 20 MiB；资料支持 PNG/JPEG/WebP/PDF，工作项另支持 MP4/TXT/LOG。"
	}
	if strings.HasSuffix(route.Pattern, "/deletion-preview") {
		return "读取删除影响范围、确认名称和 confirmationToken，确认后提交 DELETE。令牌绑定当前凭据和对象快照。"
	}
	if route.Method == "DELETE" && (route.Pattern == "/api/v1/projects/{projectId}" || strings.HasSuffix(route.Pattern, "/subsystems/{subsystemId}")) {
		return "body 必须包含 confirmName 和 confirmationToken，先读取同一对象的 /deletion-preview。对象或关联内容变化后需要重新预览。"
	}
	if aiRouteReadOnly(route) {
		return "pathParams 按路径模板填写。列表常用 query.page（从 1 开始）/size（1 至 100）；筛选可用 q、projectId、subsystemId、type、status、state。schedule/capacity 必须提供 weekStart（周一 YYYY-MM-DD）。固定资料评论需要 versionId。附件下载可用工具顶层 offset/length 分片。实际支持的筛选以该业务接口为准。"
	}
	return "body 使用与网页相同的业务 JSON。更新前读取对象并传入 revision，数组字段通常为完整集合。状态操作使用读取结果的 allowedTransitions；请求字段和例子见对应专用工具。未提供的字段可能清空，请保留读取到的值。"
}
