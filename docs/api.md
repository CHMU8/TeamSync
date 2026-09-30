# 第一阶段 API 契约

所有接口位于 `/api/v1`。成功读取和普通写入使用 `{ "data": ... }`；登录、退出、改密、重置密码和删除成员成功返回 HTTP 204。失败返回适当的 HTTP 状态，以及 `code`、`message`、`requestId`、`fields`，不暴露数据库异常正文。除注册、登录、CSRF 和系统信息外均需登录；POST、PUT、DELETE 必须携带 CSRF 请求头。

## 账号

| 方法 | 路径                         | 权限与行为                                                           |
| ---- | ---------------------------- | -------------------------------------------------------------------- |
| GET  | `/system/info`               | 产品名称与 API 版本，不含服务器或数据库配置                          |
| GET  | `/auth/csrf`                 | 返回 `headerName`、`token`                                           |
| POST | `/auth/login`                | URL 编码表单 `username/password`，需 CSRF                            |
| POST | `/auth/register`             | 访客提交 `username/displayName/password` 自助注册普通账号，需 CSRF   |
| GET  | `/auth/me`                   | 当前用户 `id/username/displayName/platformAdmin`                     |
| POST | `/auth/logout`               | 注销当前会话                                                         |
| POST | `/auth/change-password`      | 本人提供 `currentPassword/newPassword`；成功后所有旧会话失效         |
| GET  | `/users?page=1&size=20`      | 平台管理员查看账号，`size` 不超过 100                                |
| POST | `/users`                     | 平台管理员创建普通账号，字段 `username/displayName/password`         |
| PUT  | `/users/{id}/name`           | 平台管理员修改 `displayName`                                         |
| PUT  | `/users/{id}/enabled`        | 平台管理员设置 `enabled`，不能停用自己、项目负责人或项目唯一可用经理 |
| PUT  | `/users/{id}/platform-admin` | 平台管理员设置 `platformAdmin`，不能撤销自己的权限                   |
| POST | `/users/{id}/reset-password` | 平台管理员设置 `password`；目标账号旧会话失效                        |

新用户名统一转为小写，只接受 3—64 位字母或数字；已有账号的用户名不作批量改写。新密码至少 6 位，纯数字可以使用，UTF-8 编码不超过 72 字节。注册成功返回 201 和不含密码的账号摘要；用户名重复返回 409。新注册用户无平台管理员权限，也不会自动加入任何项目，需由项目经理或管理员添加到项目。空库尚无可用平台管理员时，自助注册暂不可用，先执行首个管理员初始化。账号列表与创建响应不包含密码或哈希；至少保留一个可用的平台管理员。

## 项目和成员

| 方法   | 路径                                       | 权限与行为                                                       |
| ------ | ------------------------------------------ | ---------------------------------------------------------------- |
| GET    | `/projects?page=1&size=20`                 | 当前用户参与的项目；`size` 不超过 100                            |
| GET    | `/projects/tree`                           | 当前用户可访问的完整项目目录及每个节点的下级创建权限             |
| GET    | `/projects/{id}`                           | 可访问的项目及本人角色；非成员与不存在均返回 404                 |
| POST   | `/projects`                                | 创建根项目或子项目；按名称自动生成唯一编号                       |
| PUT    | `/projects/{id}`                           | 项目经理编辑 `name/description/priority/status/ownerId/revision` |
| POST   | `/projects/{id}/archive`                   | 项目经理提交 `revision`，归档项目并保留原状态                    |
| POST   | `/projects/{id}/restore`                   | 项目经理提交 `revision`，恢复归档前状态                          |
| GET    | `/projects/{id}/members`                   | 项目成员查看成员及项目角色                                       |
| GET    | `/projects/{id}/candidate-users?query=...` | 项目经理按至少 2 个字符搜索可用且未加入的账号                    |
| POST   | `/projects/{id}/members`                   | 项目经理提交 `userId/roles` 加入成员                             |
| PUT    | `/projects/{id}/members/{userId}/roles`    | 项目经理提交 `roles` 替换角色集合                                |
| DELETE | `/projects/{id}/members/{userId}`          | 项目经理移出成员，受限授权同步撤销                               |

创建项目只需 `name`（非空，最多 100 字）；可选 `parentId`、`description`（最多 2000 字）和 `priority`（整数 0—3，默认 2）。无 `parentId` 时仅平台管理员可创建根项目；有 `parentId` 时须为父项目经理，且父项目未归档。编号由名称首字母生成大写缩写，重号自动追加数字，最多 12 位。子项目复制父项目创建当时的启用成员及角色，此后独立维护权限。项目列表每项包含字符串 `id`、`parentId`、`projectKey`、`name`、`description`、`priority`、`status`、`ownerId`、`createdAt`、`revision`。更新必须提供当前 `revision`，过期返回 409。

`/projects/tree` 返回数组，每项为 `{project, canCreateChild}`。左侧项目树依据 `parentId` 展开，只有可创建下级的节点显示“＋”；创建弹窗展示从根到父项目的路径，顶层创建单独标明“项目目录顶层”。

状态可设置为 `PLANNING/ACTIVE/PAUSED/COMPLETED`；`ARCHIVED` 通过独立归档接口进入。有未归档子项目时不能归档父项目。归档后项目仍可读，但成员、子系统和项目设置不可写。负责人必须是可用项目成员；移出负责人前要先转交。项目至少保留一名可用经理。项目角色为 `PRODUCT/DESIGN/DEVELOPMENT/TEST/MANAGER`，一个成员可有多个。

## 子系统

| 方法 | 路径                                      | 权限与行为                                 |
| ---- | ----------------------------------------- | ------------------------------------------ |
| GET  | `/projects/{id}/subsystems`               | 返回当前成员可访问的子系统                 |
| GET  | `/projects/{id}/subsystems/{subsystemId}` | 仅可访问成员读取；未授权与不存在均返回 404 |
| GET  | `/projects/{id}/subsystems/manage`        | 项目经理查看全部子系统设置和授权名单       |
| POST | `/projects/{id}/subsystems`               | 项目经理创建子系统                         |
| PUT  | `/projects/{id}/subsystems/{subsystemId}` | 项目经理整体更新设置与授权名单             |

创建和更新字段：`name`（非空，最多 100 字）、`description`（最多 2000 字）、`ownerId`（可为空，指定时须为可用项目成员）、`restricted`、`memberIds`。普通子系统继承项目成员访问，不使用单独授权名单；受限子系统只允许 `memberIds` 中的可用项目成员读取，至少授权一人，负责人也必须在名单内。改动授权、移出项目或停用账号后，后续请求立即按当前权限重新判断。项目经理可维护受限子系统设置，但不因经理角色自动获得该子系统的读取权限。

前端登录流程：获取 CSRF → 登录 → 读取当前用户；每次写操作带当前 CSRF 令牌。收到 401 后需重新登录；收到 403 后重新确认权限或刷新令牌。客户端不会自动重放写请求。

资料发布、固定版本、附件、评论与通知待办接口见 [第二阶段 API](./document-collaboration.md)；需求、任务与 BUG 接口见 [第三阶段 API](./work-items.md)；人员排期与看板接口见 [排期 API](./scheduling.md) 和 [看板 API](./boards.md)。
