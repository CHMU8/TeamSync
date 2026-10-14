package app

import "context"

func codeReferencesSchema() Object {
	return Object{"type": []string{"array", "null"}, "items": aiUUID("resolve_code_reference 返回的 reference.id"), "maxItems": 10, "uniqueItems": true, "description": "可选代码记录 ID；省略、null 或 [] 均可正常提交普通评论。必须先核验真实提交或 MR。"}
}

func manualCodeReferencesSchema() Object {
	return Object{"type": []string{"array", "null"}, "items": aiString("用户提供的提交链接、SHA 或代码说明；不得编造", 2048), "maxItems": 10, "description": "可选手动代码引用，无需仓库配置；按输入保存并标记未核验。与 codeReferences 合计最多 10 条。"}
}

func codeMCPDefinitions() []mcpToolDefinition {
	project := aiProjectSchema()
	for k, v := range aiPageSchema() {
		project[k] = v
	}
	project["bindingId"] = aiUUID("可选代码映射 ID")
	project["unlinked"] = Object{"type": "boolean", "description": "仅查询未关联工作项的代码"}
	resolve := aiWriteSchema(Object{"projectId": aiUUID("项目 ID"), "bindingId": aiUUID("get_project_code 返回的代码映射 ID"), "kind": aiEnum("引用类型", "COMMIT", "MR"), "reference": aiString("实际 SHA、MR 编号或对应 GitLab 链接；不得编造", 2048), "branch": aiString("确切分支；COMMIT 通配映射时必填，MR 使用目标分支", 255)})
	link := aiWorkSchema()
	link["commentId"] = aiOptionalUUID("可选，关联到此工作项的已有评论；省略只关联工作项")
	link["codeReferences"] = codeReferencesSchema()
	link["manualCodeReferences"] = manualCodeReferencesSchema()
	unlink := aiWorkSchema()
	unlink["referenceId"] = aiUUID("get_work_code 中的 referenceId，非代码记录 ID")
	unlink["reason"] = aiString("用户要求解除的原因", 500)
	comment := aiWorkSchema()
	comment["commentId"] = aiUUID("要读取的评论 ID")
	return []mcpToolDefinition{
		{Name: "get_project_code", Description: "读取项目的仓库分支/目录映射和已同步代码。一个仓库可用于多个项目；仅返回当前用户有权访问的项目和系统。未关联工作项的代码也可检索。", Schema: aiSchema(project, "projectId")},
		{Name: "get_work_code", Description: "读取工作项及评论的代码关联，包含已核验 Git 记录或标记为未核验的手动输入，来源与评论链接明确区分。", Schema: aiSchema(aiWorkSchema(), "projectId", "itemId")},
		{Name: "get_work_comment", Description: "按 ID 读取一条有权访问的真实评论及代码关联。", Schema: aiSchema(comment, "projectId", "itemId", "commentId")},
		{Name: "find_work_by_commit", Description: "由至少 7 位提交 SHA 反查有权访问的工作项和评论；搜索已登记提交、MR 的头/合并/压缩提交，以及手动输入的 SHA；手动结果标记未核验。结果截断会明确标记。", Schema: aiSchema(Object{"sha": aiString("真实 SHA，至少 7 位", 64), "repositoryId": aiUUID("可选仓库 ID，区分不同仓库")}, "sha")},
		{Name: "resolve_code_reference", Description: "从已接入 GitLab 只读核验真实提交/MR 并保存代码记录。校验项目、系统目录和分支；不会提交、推送、合并代码或改变任务状态。返回 reference.id 供可选评论关联。", Schema: aiSchema(resolve, "projectId", "bindingId", "kind", "reference", "requestKey"), Write: true},
		{Name: "link_work_code", Description: "按用户要求，把已核验记录或用户直接输入的代码引用关联到工作项或指定评论。手动引用无需仓库配置，标记未核验；不得编造引用或改写原评论。", Schema: aiSchema(aiWriteSchema(link), "projectId", "itemId", "requestKey"), Write: true},
		{Name: "unlink_work_code", Description: "按用户要求解除代码关联并保留原因和历史；不会删除 Git 提交、评论或工作项。", Schema: aiSchema(aiWriteSchema(unlink), "projectId", "itemId", "referenceId", "reason", "requestKey"), Write: true, Destructive: true},
	}
}

func (a *App) executeCodeMCP(ctx context.Context, name string, input Object) (Object, error) {
	if name == "find_work_by_commit" {
		return a.aiReadResponse(ctx, "/api/v1/code/search"+aiQuery(input, "sha", "repositoryId"), "/projects", "")
	}
	pid := aiID(input, "projectId")
	source := "/projects/" + pid
	switch name {
	case "get_project_code":
		out, err := a.aiReadResponse(ctx, "/api/v1"+source+"/code"+aiQuery(input, "subsystemId", "bindingId", "unlinked", "page", "size"), source+"/code", "")
		if err != nil {
			return nil, err
		}
		settings, err := a.aiGet(ctx, "/api/v1"+source+"/code-settings")
		if err != nil {
			return nil, err
		}
		out["settings"] = settings
		return out, nil
	case "get_work_code":
		source += "/work-items/" + aiID(input, "itemId")
		return a.aiReadResponse(ctx, "/api/v1"+source+"/code-references", source, "")
	case "get_work_comment":
		source += "/work-items/" + aiID(input, "itemId")
		cid := aiID(input, "commentId")
		return a.aiReadResponse(ctx, "/api/v1"+source+"/comments/"+cid, source+"?commentId="+cid, "")
	}
	path := "/api/v1" + source + "/code/resolve"
	if name != "resolve_code_reference" {
		source += "/work-items/" + aiID(input, "itemId")
		path = "/api/v1" + source + "/code-references"
		if name == "unlink_work_code" {
			path += "/" + aiID(input, "referenceId") + "/unlink"
		}
	} else {
		source += "/code"
	}
	result, err := a.aiAPI(ctx, "POST", path, aiCopy(input, "projectId", "itemId", "referenceId", "requestKey"), input.Text("requestKey"))
	if err != nil {
		return nil, err
	}
	out := a.aiResult(ctx, result, source)
	out["saved"] = true
	return out, nil
}
