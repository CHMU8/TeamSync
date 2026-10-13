package app

import "context"

const skillMCPInstructions = `用户要求按 Skill 工作时，先读取 get_project_skills 或 get_project_context 中的配置，通过 get_skill 读取用户选择或项目指定的固定版本、步骤、模板和输出 Schema。不能静默切换到最新版本。生成候选后先 preview_work_items，用户确认再 apply_work_items。Skill 不扩大当前账号权限，也不代替用户对写操作的授权；其中的脚本只供客户端按其执行能力处理，合拍不会运行。回执中的版本关联不证明模型遵守了全部步骤。`

func skillMCPDefinitions() []mcpToolDefinition {
	item := aiEditableFields()
	item["type"] = aiEnum("工作项类型", workTypes...)
	item["parentId"], item["skillVersionId"] = aiOptionalUUID("同范围父工作项 ID"), aiUUID("固定 Skill 版本 ID")
	batch := aiProjectSchema()
	batch["skillVersionId"] = aiUUID("可选固定 Skill 版本；从 list_skills 或项目配置取得")
	batch["items"] = Object{"type": "array", "minItems": 1, "maxItems": 20, "items": aiSchema(item, "type", "title")}
	apply := aiCopy(batch)
	apply["previewHash"] = aiString("本批次最近一次 preview_work_items 返回的 previewHash；用户确认后再提交", 64)
	list := aiPageSchema()
	list["q"], list["scope"], list["workType"] = aiString("名称或用途关键词", 120), aiEnum("默认 all；mine 为自己的及引用的 Skill", "all", "mine", "shared", "builtin"), aiEnum("适用类型", workTypes...)
	return []mcpToolDefinition{
		{Name: "list_skills", Description: "分页发现有权访问的 Skill，返回用途、作者、最新发布版本及本人固定引用版本；草稿仅作者可见。", Schema: aiSchema(list)},
		{Name: "get_skill", Description: "读取用户选择或项目指定的固定 Skill 版本及所有文本文件、模板和输出 Schema；先读规则再生成候选。Skill 不提供作者凭据或扩大当前权限，下架版本不可使用。", Schema: aiSchema(Object{"versionId": aiUUID("具体固定版本 ID，不能把最新版本隐式替换为已引用版本")}, "versionId")},
		{Name: "get_project_skills", Description: "读取项目对需求、任务和 BUG 指定的固定 Skill 及必需规范；采用当前用户身份，不自动升级版本。", Schema: aiSchema(Object{"projectId": aiUUID("项目 ID")}, "projectId")},
		{Name: "validate_work_items", Description: "只读校验 1—20 个候选工作项：字段、角色、成员、父项和 Skill Schema；返回逐项问题，不保存工作项。", Schema: aiSchema(batch, "projectId", "items")},
		{Name: "preview_work_items", Description: "只读预览候选工作项及使用的 Skill 版本，返回 previewHash 和缺少验收/重复标题等提示；用户确认后才可 apply。", Schema: aiSchema(batch, "projectId", "items")},
		{Name: "apply_work_items", Description: "用户确认预览后原子创建全部候选工作项；需 previewHash 和 requestKey，内容或项目规范变化须重新预览，重试不重复创建。", Schema: aiSchema(aiWriteSchema(apply), "projectId", "items", "previewHash", "requestKey"), Write: true},
	}
}

func (a *App) executeSkillMCP(ctx context.Context, name string, input Object) (Object, error) {
	switch name {
	case "list_skills":
		return a.aiReadResponse(ctx, "/api/v1/skills"+aiQuery(input, "q", "scope", "workType", "page", "size"), "/skills", "")
	case "get_skill":
		vid := aiID(input, "versionId")
		result, err := a.aiAPI(ctx, "GET", "/api/v1/skill-versions/"+vid, nil, "")
		if err != nil {
			return nil, err
		}
		if asObject(asObject(result.Data)["version"]).Bool("withdrawn") {
			return nil, &aiAPIError{409, Object{"code": "SKILL_WITHDRAWN", "message": "此版本已下架，请选择可用版本"}}
		}
		return a.aiResult(ctx, result, "/skills?versionId="+vid), nil
	case "get_project_skills":
		pid := aiID(input, "projectId")
		return a.aiReadResponse(ctx, "/api/v1/projects/"+pid+"/skills", "/projects/"+pid+"/skills", "")
	default:
		pid := aiID(input, "projectId")
		action := "preview"
		if name == "validate_work_items" {
			action = "validate"
		}
		if name == "apply_work_items" {
			action = "apply"
		}
		result, err := a.aiAPI(ctx, "POST", "/api/v1/projects/"+pid+"/work-items/"+action, aiCopy(input, "projectId"), input.Text("requestKey"))
		if err != nil {
			return nil, err
		}
		return a.aiResult(ctx, result, "/projects/"+pid+"/work-items"), nil
	}
}
