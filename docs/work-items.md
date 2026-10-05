# 第三阶段：需求、任务与 BUG

本阶段实现从需求拆分、任务分派到 BUG 修复和测试回归的工作链。页面使用真实后端数据。人员容量、正式排期和看板已在第四阶段补齐。2026-10-01 的业务与体验改进见[产品业务与操作体验梳理](./product-experience-review.md)，以该文档的验证记录区分本地完成与线上部署状态。

## 页面与流程

- 项目详情进入“需求、任务与 BUG”，可按类型、状态和负责人筛选；需求详情的“拆分任务”会预选父需求。工作项详情同页展示内容、附件、评论和状态历史。新建任务默认只展示类型、优先级、标题、描述、主负责人和附件；验收人、关联层级、排期等放在“更多设置”，从需求拆分任务时会展开关联设置。任务表单不展示单独验收标准，任务详情不展示固定资料引用和前置依赖；这些数据接口仍保留给既有工作流，需求和 BUG 页面仍可查看相关信息。
- 项目详情有“发起工作项”入口，默认创建任务，也可在表单选择 BUG。五类项目业务角色均可在自己有权访问的项目和子系统内发起任务，并指派该范围内的主负责人、验收人及协作者；任务发起人被指派给他人后仍可编辑并调整指派。BUG 修复负责人为研发或经理，回归验证人默认报告人，也可指定测试或经理；需求仍由产品或项目经理创建。负责人收到分配通知。
- 需求：草稿 → 待评审 → 已确认 → 实施中 → 待验收 → 已完成；评审或验收可退回。任务：待处理 → 进行中 → 待验收 → 已完成；验收可退回。取消需填写原因。
- BUG：未修复 → 修复中 → 待测试 → 待部署 → 已关闭；测试退回或关闭后重新打开回到未修复，需填写原因。测试通过须填写回归记录，之后由负责人或经理确认部署并关闭。新增 BUG 可选择上述五种初始状态；复现步骤、预期结果、实际结果紧接标题，不显示描述、估算工时与目标日期，回归验证人默认本人。修复提交时仍需填写修复说明及可验证版本。
- “我的工作项”聚合本人负责的未结束工作，以及待本人评审、验收和验证的工作。未指定接收人时，任务验收由当前范围内的经理接手，需求评审／验收由产品或经理接手，BUG 回归由测试或经理接手；受限范围内无人可接手时先补充指派或授权，再提交。工作项通知在“通知与待办”单独显示，已读不改变业务状态。评论支持回复、@ 和请求幂等键。
- 需求无需填写验收标准；旧需求已经保存的验收标准仍可查看。工作项说明、BUG 复现内容、讨论与流转说明使用 Markdown 富文本编辑器。可直接粘贴 Markdown 或 PNG/JPEG/WebP 图片，使用行内/块级 LaTeX 公式，并从表单添加 PDF、MP4、图片或 UTF-8 日志。新建/编辑时所选文件与工作项内容一并提交；详情页按权限展示内嵌图片和附件下载。
- 人员下拉框可输入姓名或账号即时筛选。长表单在当前视口显示固定错误提示，工作项创建/编辑的本地校验也在提交按钮附近显示；图片和附件错误不需要回到表单顶部查找。富文本正文采用紧凑内边距，公式能力保留。

所有对象受项目与受限子系统权限控制。工作项可以指派主负责人、验收人和协作者。需求负责人须为产品或经理；BUG 修复负责人须为研发或经理，验证人可为报告人、测试或经理。活动工作项的负责人/验证人须先转派或结束工作项，才能停用账号、移出项目或撤销受限子系统授权。资料关联指向已发布的固定版本，后续有新版时显示提示但不自动改写引用。前置依赖只能属于同项目、同子系统，并拒绝环路。

## API

所有接口以 `/api/v1` 为前缀，使用登录会话和 CSRF；读取、写入与错误格式遵循[基础 API](./api.md)。工作项 `id` 和项目 `id` 均为字符串 UUID。更新、流转、阻塞变更及附件上传需提交当前 `revision`，过期返回 409；列表分页默认 20 条。

| 方法      | 路径                                                                            | 作用                                                                                                               |
| --------- | ------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| GET       | `/projects/{projectId}/work-items`                                              | 按 `type/status/ownerId/subsystemId/page/size` 列出当前有权访问的工作项                                            |
| GET       | `/projects/{projectId}/work-items/eligible-members?subsystemId=...`             | 列出当前范围可指派成员                                                                                             |
| POST      | `/projects/{projectId}/work-items`                                              | 创建需求、任务或 BUG；BUG 可提交初始 `status`，任务可提交 `parentId`                                               |
| POST      | `/projects/{projectId}/work-items/with-attachments`                             | multipart 创建工作项与首批图片/附件，同一事务提交                                                                  |
| GET       | `/projects/{projectId}/work-items/{itemId}`                                     | 详情、父子工作项、历史、资料版本、依赖、附件及允许流转                                                             |
| PUT       | `/projects/{projectId}/work-items/{itemId}`                                     | 修改内容、负责人、验收人、协作者等；父关系创建后不可更改                                                           |
| PUT       | `/projects/{projectId}/work-items/{itemId}/with-attachments`                    | multipart 编辑长文本并添加图片/附件，同一事务提交                                                                  |
| POST      | `/projects/{projectId}/work-items/{itemId}/transition`                          | 提交 `toStatus/revision/note/fixSummary/fixVersion/verificationNote/dispositionType/dispositionReason/duplicateOf` |
| PUT       | `/projects/{projectId}/work-items/{itemId}/blocked`                             | 提交 `blocked/reason/revision`，标记或解除阻塞                                                                     |
| POST      | `/projects/{projectId}/work-items/{itemId}/document-links`                      | 提交 `documentId/versionId`，关联正式资料固定版本                                                                  |
| POST      | `/projects/{projectId}/work-items/{itemId}/dependencies`                        | 提交 `predecessorId`，添加前置工作项                                                                               |
| GET、POST | `/projects/{projectId}/work-items/{itemId}/comments`                            | 分页阅读；提交 `body/parentId/requestKey/mentionUserIds`                                                           |
| POST      | `/projects/{projectId}/work-items/{itemId}/attachments?revision=...`            | multipart `file` 上传复现材料                                                                                      |
| GET       | `/projects/{projectId}/work-items/{itemId}/attachments/{attachmentId}/download` | 鉴权下载原件                                                                                                       |
| GET       | `/projects/{projectId}/work-items/{itemId}/attachments/{attachmentId}/preview`  | 仅鉴权内联预览图片                                                                                                 |
| GET       | `/work-items/mine`                                                              | 跨本人参与项目聚合当前工作项                                                                                       |
| GET       | `/inbox/work-notifications`                                                     | 当前仍有权访问的工作项通知                                                                                         |
| POST      | `/inbox/work-notifications/{id}/read`                                           | 标记工作项通知已读，不改变业务状态                                                                                 |

子系统可从项目概览进入独立工作空间，列表和创建请求固定当前 `subsystemId`。列表省略该参数时返回当前可见的各范围工作项；明确传空字符串仅返回项目公共区。无受限子系统授权的筛选请求返回 404。

BUG 五种状态对应 `NEW/FIXING/VERIFYING/READY_TO_DEPLOY/CLOSED`，新增时默认 `NEW`，省略验证人时默认为当前报告人。创建需求不再强制 `acceptanceCriteria`。既有工作项的状态通过 `/transition` 按权限流转，编辑接口不能直接改写状态。V8 将旧 `TRIAGE/REOPENED` 归并为 `NEW`，旧 `WONT_FIX/CANCELLED` 归并为 `CLOSED`，保留原正文、处置说明和操作历史。

证据附件接受 PNG、JPEG、WebP、PDF、MP4、UTF-8 `.txt/.log`，单件不超过 20 MiB。服务端校验文件内容，私有目录存储，非图片仅下载。数据库保存附件元数据，部署备份需包含 `TEAMSYNC_FILE_DIR`。

富文本创建和编辑接口接收 JSON `payload`（包含 `item` 与按顺序排列的 `files: [{id, inline}]`）以及同顺序的 multipart `files`。内嵌图片在 Markdown 中使用 `teamsync-pending:{id}` 临时引用；服务端校验图片内容后替换为当前工作项的鉴权预览路径。一次最多 8 个文件、合计 20 MiB。任一文件或最终内容校验失败时，数据库和已保存的文件均回滚；无新增文件时沿用普通 JSON 接口。已存在工作项中的评论或状态说明直接粘贴图片时，图片立即加入该工作项的附件。任务看板的状态流转弹窗也能添加文件，页面会标明附件立即保存；取消流转不会删除已经上传的附件。

## 批量修改与交付纳入（2026-10-05）

项目工作项列表提供“批量处理”。仅可选择本页当前有编辑权限且未结束的工作项；列表返回的 `canEdit` 用于控制选框，服务端仍会重新校验。勾选负责人、目标日期或目标版本后，先预览每项的原值和新值，再提交。未勾选字段保留；清空字段需要明确选择清空操作。负责人候选取所选工作项可访问成员的交集，并按需求／任务／BUG 的角色规则筛选。

- `POST /projects/{projectId}/work-items/batch-preview`：提交 `items: [{id, revision}]` 和 `changes`，校验权限、修订号及字段规则，返回逐项 `before/after/changed` 和改动数量，不写业务数据。
- `POST /projects/{projectId}/work-items/batch`：提交相同结构，最多 100 项。`changes` 只接受 `ownerId/targetDate/targetVersion`，`null` 表示清空；不能通过批量接口改状态、范围或其他字段。整批锁定并校验通过后才写入，任意权限或修订冲突均整体回滚；保留正常操作历史和负责人分派通知，无变化项不增加修订。
- `POST /projects/{projectId}/releases/{releaseId}/work-items/batch`：项目经理提交交付版本 `revision` 和工作项 `items: [{id, revision}]`，统一调整目标版本。交付页面提供多选和变更清单；任一项目范围、权限或修订校验失败则整批不保存。已发布版本保持只读。

项目和工作项的编辑、反馈、流转及关联弹窗在切换对象前检查未保存内容。选择继续填写保留原对象；明确放弃后关闭旧弹窗并清空输入。富文本在浏览器返回、角色切换和页面卸载检查前同步最新内容，避免刚输入就离开时漏掉保护。“我的工作”的工作项、资料待办和通知标签分别保留筛选与页码。

## 需求—任务—BUG 树（2026-10-05）

项目工作项页面可切换“列表”和“需求—任务—BUG 树”，地址中的 `view=tree` 保留当前视图；切换保留现有筛选并回到第一页。树沿用已保存的 `parentId`，可展开／收起分支或全部层级，需求与任务旁的菜单可拆分子任务、关联 BUG。创建时继承父项、子系统、优先级和目标版本，子任务另继承目标日期；BUG 保持自身类型和默认状态。父级创建后仍不可原地移动。

`GET /projects/{projectId}/work-items/tree` 接受与列表相同的筛选和 `page/size`，返回嵌套 `items`。每个节点有 `children`、`matchesFilter` 和 `canEdit`。`total` 为筛选后的顶层分组数，`matchedTotal` 为匹配工作项数，分页按顶层分组，子项跟随父项。类型、关键词等筛选会保留可见祖先作“层级上下文”，不带入未匹配的兄弟项；不可见或缺失的父级不会输出，子项作为顶层展示。旧数据的环路仅在响应中断开，不修改数据库关系。

树形批量选择只包含匹配且可编辑的未结束工作项，上下文不可选。全选包含本页收起的匹配子项，最多 100 项；超过上限时改为逐项选择。服务端沿用原批量接口逐项重验权限和修订号。

## 运行边界

V4 工作项结构及 V8 创建者、BUG 状态升级均提供 PostgreSQL 与 MySQL 迁移。已有库升级须先备份并在副本演练；运行账号要补充 V4 新业务表权限。两种数据库的本地隔离测试与开发服务器的部署记录见[工程验证记录](./verification.md)；真实团队试用仍需单独验收。
