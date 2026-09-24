# TeamSync
合拍（TeamSync）是一款面向中小型研发团队的项目协作平台，连接产品、设计、研发与测试，围绕项目统一组织需求、原型、接口文档、任务、缺陷和排期，让信息同步、责任清晰、交付有序，让团队更合拍。让团队更合拍，让协作更顺畅。

## 当前工程

前后端单仓：Vue 3 + TypeScript + Vite + Element Plus；Java 21 + Spring Boot 4.1 + MyBatis-Plus；PostgreSQL / MySQL 双数据库与 Flyway 迁移；Spring Security + JDBC Session。

已建立登录会话、项目创建和成员范围读取这条最小链路。资料、工作项、通知与排期模块已划分边界，完整业务将在后续迭代开发。页面只读取后端数据，不使用演示数据兜底。

## 快速开始

推荐按照 [启动页面与服务](docs/running.md) 完成一次性配置。使用现有开发数据库时，依次运行：

```bash
npm ci
npm run dev:configure -- root@你的开发服务器
```

随后在三个终端分别保持 `npm run dev:tunnel`、`npm run dev:api`、`npm run dev:web`。首次运行前还需按启动指南显式迁移并创建管理员；默认页面地址为 `http://127.0.0.1:5173`。

使用其他数据库时可复制 `.env.example` 手动配置，详见 [数据库初始化说明](docs/database.md)。

## 验证

```bash
npm run verify:web
./scripts/maven.sh -B verify
```

真实数据库集成验证、临时库工具和 CI 使用方式见 [开发文档](docs/development.md)。

## 文档

- [产品需求与目标架构](docs/product-requirements.md)
- [工程架构与模块边界](docs/architecture.md)
- [基础 API 契约](docs/api.md)
- [数据库与权限](docs/database.md)
- [启动页面与服务](docs/running.md)
- [开发与验证](docs/development.md)
- [本轮验证记录](docs/verification.md)

仓库不保存实际部署服务器地址、真实账号密码、私钥或环境运维记录。默认不自动迁移、初始化管理员或部署；这些动作需要显式配置与命令。
