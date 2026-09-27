# 第三阶段：需求、任务与 BUG

本阶段实现从需求拆分、任务分派到 BUG 修复和测试回归的工作链。页面使用真实后端数据。当前已在开发服务器部署，生产服务器尚未部署；人员容量、正式排期、项目优先级看板在后续阶段补齐。

## 页面与流程

- 项目详情进入“需求、任务与 BUG”，可按类型、状态和负责人筛选；需求详情的“拆分任务”会预选父需求。工作项详情展示父子关系、负责人、验收人、估算工时、目标日期、目标版本文字标识、状态历史、固定资料引用、前置依赖和讨论。
- 项目详情有“发起工作项”入口，默认创建任务，也可在表单选择 BUG。研发成员可在自己有权访问的项目和子系统内创建任务或 BUG，并指定有权访问该范围的主负责人、验收人和协作者；创建需求仍由产品或项目经理负责。负责人收到分配通知。
- 需求：草稿 → 待评审 → 已确认 → 实施中 → 待验收 → 已完成；评审或验收可退回。任务：待处理 → 进行中 → 待验收 → 已完成；验收可退回。取消需填写原因。
- BUG：新建 → 待分派 → 修复中 → 待验证 → 已关闭；回归失败可重新打开，研发再次修复后重新提交验证。不处理须选择类别并填写原因；选择“重复缺陷”时必须关联当前可访问的原 BUG。不处理后可重新打开。提交 BUG 时需填写严重程度、发现环境、复现步骤、预期和实际结果；修复提交时需填写修复说明及可验证版本，验证通过或失败均需填写回归记录。
- “我的工作项”聚合本人负责的需求和任务及待本人验证的 BUG；工作项通知在“我的待办”单独显示。通知已读不会改变工作项状态。评论支持回复、@ 和请求幂等键。

所有对象受项目与受限子系统权限控制。工作项可以指派主负责人、验收人和协作者。需求负责人须为产品或经理；BUG 修复负责人须为研发或经理、验证人须为测试或经理。活动工作项的负责人/验证人须先转派或结束工作项，才能停用账号、移出项目或撤销受限子系统授权。资料关联指向已发布的固定版本，后续有新版时显示提示但不自动改写引用。前置依赖只能属于同项目、同子系统，并拒绝环路。

## API

所有接口以 `/api/v1` 为前缀，使用登录会话和 CSRF；读取、写入与错误格式遵循[基础 API](./api.md)。工作项 `id` 和项目 `id` 均为字符串 UUID。更新、流转、阻塞变更及附件上传需提交当前 `revision`，过期返回 409；列表分页默认 20 条。

| 方法      | 路径                                                                            | 作用                                                                                                               |
| --------- | ------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| GET       | `/projects/{projectId}/work-items`                                              | 按 `type/status/ownerId/page/size` 列出当前有权访问的工作项                                                        |
| GET       | `/projects/{projectId}/work-items/eligible-members?subsystemId=...`             | 列出当前范围可指派成员                                                                                             |
| POST      | `/projects/{projectId}/work-items`                                              | 创建需求、任务或 BUG；任务可提交 `parentId`                                                                        |
| GET       | `/projects/{projectId}/work-items/{itemId}`                                     | 详情、父子工作项、历史、资料版本、依赖、附件及允许流转                                                             |
| PUT       | `/projects/{projectId}/work-items/{itemId}`                                     | 修改内容、负责人、验收人、协作者等；父关系创建后不可更改                                                           |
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

证据附件接受 PNG、JPEG、WebP、PDF、MP4、UTF-8 `.txt/.log`，单件不超过 20 MiB。服务端校验文件内容，私有目录存储，非图片仅下载。数据库保存附件元数据，部署备份需包含 `TEAMSYNC_FILE_DIR`。

## 运行边界

V4 同时提供 PostgreSQL 与 MySQL 迁移。已有库升级须先备份并在副本演练；运行账号要补充 V4 新业务表权限。当前只对脚本建立的本机隔离临时库做集成验证；实际服务器迁移、附件备份恢复和团队试用另需验收。
