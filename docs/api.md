# 基础 API 契约

所有接口位于 `/api/v1`。成功响应使用 `{ "data": ... }`；登录、退出成功返回 HTTP 204。失败返回适当的 HTTP 状态，以及 `code`、`message`、`requestId`、`fields`，不暴露数据库异常正文。

| 方法 | 路径                     | 说明                                                     |
| ---- | ------------------------ | -------------------------------------------------------- |
| GET  | /system/info             | 产品名称与 API 版本，不含服务器或数据库配置              |
| GET  | /auth/csrf               | 返回 headerName、token；浏览器需保留会话 Cookie          |
| POST | /auth/login              | URL 编码表单 username/password，必须带 CSRF 请求头       |
| GET  | /auth/me                 | 当前用户 id、username、displayName、platformAdmin        |
| POST | /auth/logout             | 带 CSRF 请求头，注销当前会话                             |
| GET  | /projects?page=1&size=20 | 当前用户参与的项目，size 不超过 100                      |
| GET  | /projects/{id}           | 当前用户可访问的项目及其角色；不可访问与不存在均返回 404 |
| POST | /projects                | 平台管理员创建项目，并自动加入项目、获得 MANAGER 角色    |

创建项目的 JSON 字段：key（字母开头，1—12 位字母或数字）、name（非空，最多 100 字）、description（可选，最多 2000 字）、priority（必填整数 0—3）。项目代号统一转为大写；重复代号返回 409。

项目列表返回 items、total、page、size。每项包含字符串 id、projectKey、name、description、priority、status、ownerId、createdAt、revision。项目详情返回 project 与 roles。

初始状态为 PLANNING。此阶段尚未提供项目修改、删除、成员管理或其他业务模块接口。

前端正常流程：获取 CSRF → 登录 → 再获取当前用户；每次写操作带当前 CSRF 令牌。收到 401 后需要重新登录；收到 403 后重新确认权限或刷新令牌，客户端不会自动重试原写请求。
