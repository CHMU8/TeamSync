# Skill 库与规范化工作项

Skill 保存整理方法、输出模板和操作步骤。合拍保存、共享和校验文件；模型在用户自己的客户端运行，通过 MCP 或业务 CLI 读取项目资料并提交结果。平台不执行 Skill 脚本，不保存模型密钥，也不把候选业务内容写入共享 Skill。

## 网页使用

从右上角「账号设置 → Skill 库」进入，可浏览共享 Skill、自己的草稿和固定引用，以及三个内置示例：需求整理、需求拆解成任务、BUG 整理。Skill 库与「MCP连接」位于同一个账号设置菜单中。

- 查看详情并选择固定版本。「引用此版本」保存个人引用；作者更新后提示新版本，原引用保持不变。
- 「使用此版本」提供 MCP 调用说明、CLI 安装命令，以及候选工作项校验和提交入口。
- 「复制后修改」创建自己的私有草稿，保留来源版本和元数据；修改不影响原作者。
- 新建或导入 `SKILL.md` / 文本 Skill ZIP 后，可用表单编辑用途、步骤、模板和 Schema，或用源码模式维护文件。导入不会立即保存或共享。
- 保存草稿仅作者可读取。发布固定版本后，按选择的范围供其他用户引用。版本使用 `1.0.0` 等标签，已发布内容不可覆盖。
- 作者可下架未被项目配置引用的版本。下架停止新引用、下载和执行，不删除已下载的本地副本。

共享范围为仅本人、指定项目成员、当前实例所有用户。项目共享按当前成员权限重新检查；撤权后版本读取和下载立即失效。引用使用引用者自己的身份和令牌，不提供作者凭据。

## 文件格式

采用 [Agent Skills 格式](https://agentskills.io/specification)：

```text
requirement-to-tasks/
├── SKILL.md
├── assets/template.md
├── assets/output.schema.json
└── references/examples.md
```

`SKILL.md` 需要 YAML 元数据（`name`、`description`）与 Markdown 正文。标识为最多 64 字符的小写字母、数字和连字符，须与 `name` 一致。表单编辑保留其他元数据；源码切回表单前会校验，格式错误时保持输入。

首期包接受最多 32 个 UTF-8 文本文件，总文本不超过 768 KiB。ZIP 拒绝绝对路径、目录穿越、重复文件、符号链接和超限解压。脚本可作为文本保存、下载，但平台不会执行。图片和其他二进制资源暂不接受。

## 项目规范

项目经理从「项目设置 → Skill 配置」分别为需求、任务、BUG 指定固定版本，可选实例共享或本项目共享的同类型 Skill。

- 推荐使用：向模型提供模板，写入继续遵守现有业务规则。
- 必需规范：版本必须含 `assets/output.schema.json`，实际创建和修改时强制校验。网页、单条 MCP 写入、批量提交和 CLI 共用检查。

项目规范与用户额外指定的 Skill 同时生效，选择其他 Skill 不能绕过项目规范。被项目配置引用的版本不能下架或收缩共享范围，须先解除或更换配置。更新固定版本必须明确重新选择并保存。

输出 Schema 对每个工作项内容对象校验。支持内联 Draft 2020-12 / Draft 7 的类型、必填字段、长度、正则、数值范围、数组、对象和组合条件；拒绝未知关键字、拼写错误和引用，不加载远程 Schema。首期不支持 `format` / `content*` 校验，格式需要时使用 `pattern`。建议保持 `additionalProperties: true`，兼容网页传入的其他合法业务字段。

```json
{
  "type": "object",
  "required": ["type", "title", "description", "acceptanceCriteria"],
  "properties": {
    "type": { "const": "TASK" },
    "title": { "type": "string", "minLength": 6 },
    "description": { "type": "string", "minLength": 20 },
    "acceptanceCriteria": { "type": "string", "minLength": 12 }
  },
  "additionalProperties": true
}
```

检查只能证明输入满足指定约束，不能证明事实真实、任务拆解合理或模型遵守了全部步骤。预览另提示可见范围内的相同标题、批内重复和缺少验收标准；用户仍需检查内容。

## MCP 使用

现有连接无需重新建立令牌。刷新工具发现后，读取连接包含 18 个工具，读写连接另有 7 个写工具。

| 新工具                | 用途                                                                 |
| --------------------- | -------------------------------------------------------------------- |
| `list_skills`         | 按用途、关键词和范围发现 Skill、发布版本及本人固定引用               |
| `get_skill`           | 按真实 `versionId` 获取固定版本的文件、模板和 Schema                 |
| `get_project_skills`  | 查询项目规范；`get_project_context` 也包含同一配置                   |
| `validate_work_items` | 只读校验 1—20 个候选，返回逐项问题                                   |
| `preview_work_items`  | 只读预览内容、规范版本、问题和 `previewHash`                         |
| `apply_work_items`    | 用户确认后凭相同内容、`previewHash`、`requestKey` 原子创建整批工作项 |

读取和预览可使用只读令牌；提交需要读写令牌及已有业务权限。`create_work_item` / `update_work_item` 可额外指定 `skillVersionId`。`read_url` 支持 Skill 固定版本和项目配置链接。

典型请求：「使用这个固定版本的 Skill 整理需求。先读取项目上下文和原始材料，补充需要澄清的信息，生成候选并预览；我确认后再提交。」

MCP 提供 Skill 文本，由模型执行步骤。获取文本或在回执中关联版本，不等于自动安装，也不证明模型遵守了全部指令。用户授权与现有权限仍然有效。

## 业务 CLI

Go 二进制新增 `skill`、`work` 命令，只访问 HTTP API，无需数据库连接配置。开发环境先执行 `npm run build:api`，使用 `.runtime/go/teamsync`；正式二进制名为 `teamsync`。

从「MCP连接」页面配置自己的个人令牌至 `TEAMSYNC_AI_TOKEN`，站点根地址至 `TEAMSYNC_URL`。令牌不写入命令参数、Skill、URL 或共享配置。HTTP 客户端拒绝重定向转发，超限遵守 `Retry-After`。

```bash
teamsync skill list --scope builtin
teamsync skill get <固定版本ID>
teamsync skill install <固定版本ID> --dir ./my-skills
teamsync skill publish --dir ./my-skill --title "团队任务模板" --type TASK --visibility PRIVATE --version 1.0.0
```

安装校验版本内容指纹，写到指定根目录的 Skill 名称目录，已有目录不覆盖。按 AI 客户端要求配置该目录。发布现有 Skill 添加 `--skill <SkillID>`；项目共享添加 `--visibility PROJECT --project <项目ID>`。发布失败返回已保存的草稿 ID，草稿保存不代表版本发布成功。

候选文件结构如下；ID 必须从真实项目上下文获取，示例文字不代表业务事实：

```json
{
  "projectId": "实际项目ID",
  "subsystemId": null,
  "skillVersionId": "实际固定版本ID",
  "items": [
    {
      "type": "TASK",
      "title": "根据真实需求填写具体任务标题",
      "description": "根据用户材料填写目标、实施范围和来源。",
      "acceptanceCriteria": "填写可观察的输入、操作和预期结果。",
      "priority": 2
    }
  ]
}
```

```bash
teamsync work validate --file candidates.json
teamsync work preview --file candidates.json --out preview.json
teamsync work apply --file candidates.json --preview-hash <预览返回值> --request-key <本次唯一编号> --yes
```

每批最多 20 个创建候选，同属一个项目和子系统；父关系只引用已有、同范围的需求或任务。BUG 字段和成员权限与网页一致。更新已有工作项继续使用现有 MCP 工具和真实修订号。

预览不创建工作项。任一候选错误时整批不写入；输入或项目规范变化返回 `SKILL_PREVIEW_CHANGED`，需重新预览。业务变化、通知、版本使用记录和幂等回执在同一事务保存。网络错误后以完全相同内容和请求编号重试，不为未知结果生成新编号。`previewHash` 检测输入和配置变化，不是人工确认的安全凭证。

## 数据与部署

V14 在两种数据库新增 `ts_skill`、`ts_skill_version`、`ts_skill_adoption`、`ts_project_skill`、`ts_skill_work_receipt`。三项内置示例随迁移加入，没有创建账号、项目或业务工作项。

运行账号对 Skill、引用和项目配置需要正常 CRUD；版本仅 SELECT/INSERT 和 UPDATE(`withdrawn`)，禁止修改正文或直接 DELETE；版本使用回执仅 SELECT/INSERT。删除项目时相关数据按外键级联清理，其他人的私有复制 Skill 保留、失效来源引用置空。

升级包括后端与 V14 迁移，单独更换前端不足以启用功能。按发布流程先备份、验证副本升级及恢复，再补运行账号授权和切换程序。数据库进程无需重启；远端应用切换遵守既有重启审批。
