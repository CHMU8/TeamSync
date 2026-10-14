# 第一阶段 API 契约

所有接口位于 `/api/v1`。成功读取和普通写入使用 `{ "data": ... }`；登录、退出、改密、重置密码和删除成员成功返回 HTTP 204。失败返回适当的 HTTP 状态，以及 `code`、`message`、`requestId`、`fields`，不暴露数据库异常正文。除注册、登录、CSRF 和系统信息外均需登录；POST、PUT、DELETE 必须携带 CSRF 请求头。

## 账号

| 方法 | 路径                         | 权限与行为                                                           |
| ---- | ---------------------------- | -------------------------------------------------------------------- |
| GET  | `/system/info`               | 产品名称与 API 版本，不含服务器或数据库配置                          |
| GET  | `/auth/csrf`                 | 返回 `headerName`、`token`                                           |
| POST | `/auth/login`                | URL 编码表单 `username/password`，需 CSRF                            |
| POST | `/auth/register`             | 访客提交 `username/displayName/password` 自助注册普通账号，需 CSRF   |
| GET  | `/auth/me`                   | 当前账号、当前角色及管理员可切换角色列表                             |
| POST | `/auth/role`                 | 平台管理员提交 `role`，切换当前会话的业务角色并返回账号视图          |
| POST | `/auth/logout`               | 注销当前会话                                                         |
| POST | `/auth/change-password`      | 本人提供 `currentPassword/newPassword`；成功后所有旧会话失效         |
| GET  | `/users?page=1&size=20`      | 平台管理员查看账号，`size` 不超过 100                                |
| POST | `/users`                     | 平台管理员创建普通账号，字段 `username/displayName/password`         |
| PUT  | `/users/{id}/name`           | 平台管理员修改 `displayName`                                         |
| PUT  | `/users/{id}/enabled`        | 平台管理员设置 `enabled`，不能停用自己、项目负责人或项目唯一可用经理 |
| PUT  | `/users/{id}/platform-admin` | 平台管理员设置 `platformAdmin`，不能撤销自己的权限                   |
| POST | `/users/{id}/reset-password` | 平台管理员设置 `password`；目标账号旧会话失效                        |

新用户名统一转为小写，只接受 3—64 位字母或数字；已有账号的用户名不作批量改写。新密码至少 6 位，纯数字可以使用，UTF-8 编码不超过 72 字节。注册成功返回 201 和不含密码的账号摘要；用户名重复返回 409。新注册用户无平台管理员权限，也不会自动加入任何项目，需由项目经理或管理员添加到项目。空库尚无可用平台管理员时，自助注册暂不可用，先执行首个管理员初始化。账号列表与创建响应不包含密码或哈希；至少保留一个可用的平台管理员。

管理员默认采用 `ALL`，在已加入、已授权的项目与子系统中具备全部五类业务角色能力。右上角可切换 `PRODUCT/DESIGN/DEVELOPMENT/TEST/MANAGER`，对应显示别名 `admin_product/admin_ui/admin_dev/admin_test/admin_manager`；`ALL` 显示为 `admin`。显示别名不创建新账号，登录名、账号 ID 和审计操作人保持原账号。

`/auth/me` 与 `/auth/role` 返回原账号字段，并追加 `canSwitchRole`、`activeRole`、`roleLabel`、`roleAccountName`、`roleOptions`。每个角色选项包含 `role/label/accountName`。`platformAdmin` 表示当前视图是否启用平台管理能力：只有 `ALL` 为 true；业务角色视图保留 `canSwitchRole=true`，可随时恢复 `ALL`。普通账号不能切换角色，返回 403；未知角色返回 400。

角色选择保存在当前服务端会话，刷新后保留；其他登录会话不受影响。切换成功轮换会话 ID 与 CSRF，前端更新账号视图、重新加载当前业务页面并刷新项目目录；离开平台管理视图时，账号管理页返回项目空间。管理员停用、密码变更和管理员权限撤销仍实时生效。切换不会改变项目成员关系、持久角色或受限子系统授权。

## 项目和成员

| 方法   | 路径                                       | 权限与行为                                                       |
| ------ | ------------------------------------------ | ---------------------------------------------------------------- |
| GET    | `/projects?page=1&size=20`                 | 当前用户参与的项目；`size` 不超过 100                            |
| GET    | `/projects/tree`                           | 当前用户可访问的完整项目目录及每个节点的下级创建权限             |
| GET    | `/projects/{id}`                           | 可访问的项目及本人角色；非成员与不存在均返回 404                 |
| POST   | `/projects`                                | 创建根项目或子项目；按名称自动生成唯一编号                       |
| PUT    | `/projects/{id}`                           | 项目经理编辑 `name/description/priority/status/ownerId/revision` |
| GET    | `/projects/{id}/deletion-preview`          | 创建者或平台管理员查看级联删除范围与确认令牌                     |
| DELETE | `/projects/{id}`                           | 创建者或平台管理员二次确认后删除项目及全部下级、业务内容         |
| POST   | `/projects/{id}/archive`                   | 项目经理提交 `revision`，归档项目并保留原状态                    |
| POST   | `/projects/{id}/restore`                   | 项目经理提交 `revision`，恢复归档前状态                          |
| GET    | `/projects/{id}/members`                   | 项目成员查看成员及项目角色                                       |
| GET    | `/projects/{id}/candidate-users?query=...` | 项目经理按至少 2 个字符搜索可用且未加入的账号                    |
| POST   | `/projects/{id}/members`                   | 项目经理提交 `userId/roles` 加入成员                             |
| PUT    | `/projects/{id}/members/{userId}/roles`    | 项目经理提交 `roles` 替换角色集合                                |
| DELETE | `/projects/{id}/members/{userId}`          | 项目经理移出成员，受限授权同步撤销                               |

创建项目只需 `name`（非空，最多 100 字）；可选 `parentId`、`description`（最多 2000 字）和 `priority`（整数 0—3，默认 2）。无 `parentId` 时仅平台管理员可创建根项目；有 `parentId` 时须为父项目经理，且父项目未归档。编号由名称首字母生成大写缩写，重号自动追加数字，最多 12 位。子项目复制父项目创建当时的启用成员及角色，此后独立维护权限。项目列表每项包含字符串 `id`、`parentId`、`projectKey`、`name`、`description`、`priority`、`status`、`ownerId`、`createdAt`、`revision`。更新必须提供当前 `revision`，过期返回 409。

`/projects/tree` 返回数组，每项为 `{project, canCreateChild}`。左侧项目树依据 `parentId` 展开，只有可创建下级的节点显示“＋”；创建弹窗展示从根到父项目的路径，顶层创建单独标明“项目目录顶层”。

项目及子系统响应追加 `creatorId/creatorName/canDelete`，子系统另有 `createdAt`。创建者与可转交的负责人分开保存。新对象立即返回实际创建者；旧对象通过 V8 按创建审计恢复，缺少创建事件时显示“待核验”，不推断为当前负责人。

项目成员的 `roles` 为账号可承担的业务角色，启用的管理员为全部五类角色；`assignedRoles` 为项目中持久保存的角色。编辑成员角色与创建子项目继承成员时使用 `assignedRoles`。项目详情的本人 `roles` 按当前会话所选角色返回，用于页面与服务端操作权限校验。

状态可设置为 `PLANNING/ACTIVE/PAUSED/COMPLETED`；`ARCHIVED` 通过独立归档接口进入。有未归档子项目时不能归档父项目。归档后项目仍可读，但成员、子系统和项目设置不可写。负责人必须是可用项目成员；移出负责人前要先转交。项目至少保留一名可用经理。项目角色为 `PRODUCT/DESIGN/DEVELOPMENT/TEST/MANAGER`，一个成员可有多个。

## 子系统

| 方法   | 路径                                                       | 权限与行为                                 |
| ------ | ---------------------------------------------------------- | ------------------------------------------ |
| GET    | `/projects/{id}/subsystems`                                | 返回当前成员可访问的子系统                 |
| GET    | `/projects/{id}/subsystems/{subsystemId}`                  | 仅可访问成员读取；未授权与不存在均返回 404 |
| GET    | `/projects/{id}/subsystems/manage`                         | 项目经理查看全部子系统设置和授权名单       |
| POST   | `/projects/{id}/subsystems`                                | 项目经理创建子系统                         |
| PUT    | `/projects/{id}/subsystems/{subsystemId}`                  | 项目经理整体更新设置与授权名单             |
| GET    | `/projects/{id}/subsystems/{subsystemId}/deletion-preview` | 创建者或平台管理员查看子系统删除范围       |
| DELETE | `/projects/{id}/subsystems/{subsystemId}`                  | 二次确认后删除子系统及其工作项、资料和附件 |

创建和更新字段：`name`（非空，最多 100 字）、`description`（最多 2000 字）、`ownerId`（可为空，指定时须为可用项目成员）、`restricted`、`memberIds`。普通子系统继承项目成员访问，不使用单独授权名单；受限子系统只允许 `memberIds` 中的可用项目成员读取，至少授权一人，负责人也必须在名单内。改动授权、移出项目或停用账号后，后续请求立即按当前权限重新判断。项目经理可维护受限子系统设置，但不因经理角色自动获得该子系统的读取权限。

子系统工作空间路径为 `/projects/{id}/subsystems/{subsystemId}`。页面按 `subsystemId` 请求工作项，创建表单固定当前归属；受限子系统仍需读取授权。

删除预览返回 `name/kind/childProjectCount/subsystemCount/workItemCount/documentCount/attachmentCount/confirmationToken`。DELETE 的 JSON 正文须包含完整匹配的 `confirmName` 与本次预览的 `confirmationToken`，并携带 CSRF。令牌绑定当前会话和目标、级联项目、工作项、资料、附件快照；这些对象发生变化时返回 409，须重新预览和确认。仅负责人或项目经理身份不足以删除，删除资格依据独立创建者或真实平台管理员身份。

项目删除包含全部下级项目及其工作项、资料版本、评论、通知、排期关联和附件；子系统删除仅清理本子系统内容及指向已删除内容的关联，不删除其他范围的工作项。数据库处理在同一事务完成，附件在提交成功后清理。成功返回 204；真实操作者和删除对象 ID 保留在账号审计中。

前端登录流程：获取 CSRF → 登录 → 读取当前用户；每次写操作带当前 CSRF 令牌。收到 401 后需重新登录；收到 403 后重新确认权限或刷新令牌。客户端不会自动重放写请求。

资料发布、固定版本、附件、评论与通知待办接口见 [第二阶段 API](./document-collaboration.md)；需求、任务与 BUG 接口见 [第三阶段 API](./work-items.md)；人员排期与看板接口见 [排期 API](./scheduling.md) 和 [看板 API](./boards.md)。

GitLab 代码记录、可选评论引用、Webhook 与后台同步接口见 [代码关联 API](git-code-links.md)。GitLab Webhook 仅在其专用路由使用 Secret 验证，其他网页写入继续要求 CSRF。

评论创建和代码关联写入支持 `manualCodeReferences` 字符串数组，无需 Git 仓库；与 `codeReferences` 每次合计最多 10 条。读取结果中的手动引用为 `kind=MANUAL`、`verification=UNVERIFIED`，原文在 `manualInput`。普通评论省略两个数组即可。
