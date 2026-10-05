# 第二阶段：资料发布与研发协作

当前实现以项目和可选子系统为资料范围。原型、UI、Markdown 文档与接口文档都先保存可编辑草稿，正式发布时产生不可覆盖的版本。资料类型和归属范围创建后不允许原地改变，避免旧版内容被改挂到更宽的权限范围。草稿保存不通知；正式发布才写入通知和指定成员的版本确认待办。

## 权限与版本

- 项目成员只能读取所在项目且已获授权子系统的正式资料。受限子系统的经理也须显式获得读取授权。
- 未发布草稿只供作者或有范围访问权的项目经理查看。作者或项目经理可编辑草稿；发布原型/UI 需要产品、设计或经理角色，发布接口文档需要研发或经理角色，Markdown 文档允许项目成员发布。
- 归档项目仍可读，但不能保存草稿、上传附件、发布、评论或调整讨论状态。
- 正式版记录版本号、发布时的标题/摘要/正文/外链类型、变更说明、发布者、时间和该版附件。固定版本链接不会被后续草稿覆盖。标为“实时链接”的外部页面可能自行变化；本平台固定的是发布记录和附件，不替外部工具冻结页面。
- 评论绑定具体版本，可绑定正文行号；回复挂在讨论根评论下。评论写入使用调用方提供的 `requestKey`，同一作者重试同一内容返回原评论，重用键但改变内容返回 409。
- @ 只允许选择当前能访问资料的可用项目成员。通知已读与待办完成分别操作。项目或子系统授权撤销后，资料、附件、通知与待办在后续请求中不再返回。
- 项目归档、成员移出、账号停用或受限子系统授权被撤销时，相关开放待办转为 `CANCELLED`，保留记录；以后恢复访问不会把旧待办重新放回待处理列表。

## API

以下路径均以 `/api/v1` 开头。除系统信息、登录和 CSRF 外均需登录；写请求必须带 CSRF。普通 JSON 成功响应为 `{ "data": ... }`。

| 方法          | 路径                                                       | 说明                                                                                |
| ------------- | ---------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| GET           | `/projects/{p}/documents?page=1&size=20`                   | 按权限分页列出资料；未发布草稿仅作者/可访问经理可见                                 |
| POST          | `/projects/{p}/documents`                                  | 新建草稿，字段 `subsystemId/type/title/summary/body/linkUrl/linkKind/openApiSource` |
| GET           | `/projects/{p}/documents/{d}`                              | 当前正式版和本人可编辑草稿；返回当前固定版本 ID                                     |
| PUT           | `/projects/{p}/documents/{d}/draft`                        | 带 `revision` 保存草稿；陈旧版本返回 409                                            |
| POST          | `/projects/{p}/documents/{d}/publish`                      | 带 `revision/versionLabel/changeSummary/notifyUserIds/confirmUserIds` 正式发布      |
| GET           | `/projects/{p}/documents/{d}/versions`                     | 版本历史                                                                            |
| GET           | `/projects/{p}/documents/{d}/versions/{v}`                 | 固定版本的 JSON 正文与附件清单                                                      |
| GET           | `/projects/{p}/documents/{d}/versions/{v}/content`         | 固定版本 Markdown 原文                                                              |
| GET           | `/projects/{p}/documents/{d}/versions/{v}/openapi`         | 导出已保存的 OpenAPI JSON；无契约返回 404                                           |
| POST          | `/projects/{p}/documents/{d}/attachments?revision=...`     | 上传草稿 PNG/JPEG/WebP/PDF，multipart 字段 `file`                                   |
| DELETE        | `/projects/{p}/documents/{d}/attachments/{a}?revision=...` | 移除尚未发布的草稿附件                                                              |
| GET           | `/projects/{p}/documents/{d}/attachments/{a}/download`     | 鉴权下载原件                                                                        |
| GET           | `/projects/{p}/documents/{d}/attachments/{a}/preview`      | 鉴权预览 PNG/JPEG/WebP；PDF 不以内联方式预览                                        |
| GET           | `/projects/{p}/documents/{d}/mention-candidates`           | 可访问本资料的 @ 候选成员                                                           |
| GET           | `/projects/{p}/documents/{d}/comments?versionId=...`       | 分页读取固定版本评论与回复                                                          |
| POST          | `/projects/{p}/documents/{d}/comments`                     | 提交 `versionId/parentId/anchorLine/body/requestKey/mentionUserIds`                 |
| POST          | `/projects/{p}/documents/{d}/comments/{c}/resolve`         | 讨论发起人或经理提交 `resolved`                                                     |
| POST / DELETE | `/projects/{p}/documents/{d}/follow`                       | 关注或取消关注正式资料                                                              |
| GET           | `/inbox/counts`                                            | 当前可访问的未读通知数和开放待办数                                                  |
| GET           | `/inbox/notifications?page=1&size=20`                      | 当前可访问的站内通知                                                                |
| POST          | `/inbox/notifications/{n}/read`                            | 标记通知已读，不完成待办                                                            |
| GET           | `/inbox/todos?status=OPEN&page=1&size=20`                  | 个人待办；可用 `DONE` 查看已完成、`CANCELLED` 查看已取消                            |
| POST          | `/inbox/todos/{t}/complete`                                | 本人明确标记待办已处理                                                              |

发布默认通知资料范围内的研发、测试项目成员，并合并发布者额外选定的成员及关注者；发布者本人不收自己的更新通知。只有 `confirmUserIds` 中的成员获得版本确认待办。@ 评论生成提及通知和独立待办；回复原评论作者会生成回复通知。收件人按资料范围校验，单次发布或评论对同一人的通知去重。

## 内容与附件

- 资料摘要、正文和版本变更说明使用 Markdown 富文本编辑器，支持公式、直接粘贴 PNG/JPEG/WebP 图片；图片先上传到受权限保护的草稿附件，正文仍需保存。原始 HTML 被清理，外链只允许安全的 HTTP/HTTPS。正式版正文段落仍可关联行号评论。资料讨论也支持 Markdown 和公式；评论暂不提供直接上传图片的附件入口。
- 项目/子系统说明与排期发布原因也采用富文本，保留原有字数限制。OpenAPI JSON/YAML 契约继续使用源码输入，避免富文本改写契约语法。
- 接口资料可导入 JSON 或 YAML 格式的 OpenAPI 3.x。保存时检查根结构、`info`、`paths`、接口响应和内部 `$ref` 指向；拒绝外部 `$ref`，服务端不会抓取用户给出的 URL。导出为 JSON。当前是结构校验，不包含完整规范语义或接口兼容性判定。
- 单文件上限为 20 MiB，只接收 PNG、JPEG、WebP 和 PDF。后端依据文件头判断类型，不相信上传者声明的 MIME。文件用随机存储键保存在 `TEAMSYNC_FILE_DIR` 私有目录，数据库保存元数据和 SHA-256；无论下载还是图片预览都重新鉴权。每个正式版固定本次草稿附件；新版本若要沿用旧附件，需要重新上传。
- 生产部署必须给附件目录配置持久化和备份，并与数据库恢复点匹配。默认本地目录只供开发使用。HTML/ZIP 原型静态托管及完整在线设计工具能力尚未实现；若实际原型交付依赖 HTML/ZIP，须另设隔离预览域名和安全处理流程。

本地验证范围与未验证事项见 [工程验证记录](./verification.md)。

## 通知筛选与批量已读（2026-10-05）

资料、工作项、排期三类通知均支持 `projectId` 和 `readState=all|unread|read`，过滤在服务端执行并返回过滤后的分页总数。页面提供项目筛选、只看未读、本页多选及“标记选中已读”；进入工作项或资料后返回仍保留通知筛选。

分别调用 `POST /inbox/notifications/read-batch`、`POST /inbox/work-notifications/read-batch`、`POST /inbox/schedule-notifications/read-batch`，请求为 `{ "ids": ["通知ID"] }`，每次 1—100 条，返回 `{ "updated": 实际更新数量 }`。整组选中通知必须属于本人且当前可访问，否则全部不修改；重复标记已读返回 0。没有资料待办的批量完成接口，通知已读不会替代阅读确认或改变工作项状态。

固定版本页面的页头标题和摘要均使用该版本发布时的数据；历史版本的空摘要显示“暂无摘要”，不回退到最新资料摘要。

## 沿用正式版本附件

草稿提供“沿用上一版附件”，调用 `POST /api/v1/projects/{projectId}/documents/{documentId}/attachments/reuse`，提交 `revision` 和 `versionId`。仅当前资料作者或有范围访问权的经理可以操作，归档项目只读；源版本须属于同一资料。附件复制为独立草稿文件，更新对应正文和摘要图片引用，旧版不变。同名同 SHA-256 的草稿附件复用当前项，重复沿用不新增附件或无意义修订；失败回滚复制的文件和数据。尚未保存的本地编辑先保存草稿后再沿用。
