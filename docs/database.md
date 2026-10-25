# 数据库初始化与权限

## V20：协作交接与加入申请

V20 新增 `ts_project_join_link`、`ts_project_join_request`、`ts_project_join_event`、`ts_project_join_notification`，并扩展工作项通知类型。申请链接只保存哈希；批准加入仍由项目经理明确指定角色，不自动授权受限子系统或平台管理员权限。申请处理历史只追加，运行账号对 `ts_project_join_event` 仅授予 SELECT、INSERT，其余新表使用常规业务读写权限。MySQL 新表显式沿用 `utf8mb4_bin`，避免旧库默认排序规则不同造成外键不兼容。迁移、使用流程及接口见[协作交接与成员加入](协作交接与成员加入-2026-10-25.md)。

## 部署选择

`SPRING_PROFILES_ACTIVE` 选择 `postgresql` 或 `mysql`，显式提供运行账号和迁移账号。这里的版本与地址均为示例，不绑定任何团队的服务器，也不代表所有历史版本已通过测试。

运行账号只应具有业务表读写及会话表权限；迁移账号用于结构变更。应用的项目权限由服务端按成员范围检查，与数据库账号权限是两层不同的控制。

## PostgreSQL

约定业务数据库为 `teamsync`（名称可在 JDBC URL 调整），业务 schema 为 `teamsync`，迁移元数据 schema 为 `teamsync_meta`。迁移脚本中的 schema 目前固定为这两个名字。

参考角色分工：

- `teamsync_owner`：不可登录，拥有该数据库及两个 schema。
- `teamsync_migrator`：可以登录并 `SET ROLE teamsync_owner`，不能建其他库或管理其他角色。
- `teamsync_app`：只有 `teamsync` 的 USAGE 和业务表读写/序列权限，不授予 `teamsync_meta` 权限。

`TEAMSYNC_MIGRATION_INIT_SQL='SET ROLE teamsync_owner'` 使迁移创建的对象属于一致的所有者。运行连接的 JDBC URL 设置 `currentSchema=teamsync`。管理员需预先给所有者配置在业务 schema 内创建对象的默认权限；元数据 schema 不应对运行账号开放。

V2 会新建 `teamsync.ts_account_audit`。迁移后需确认运行账号可向该表 INSERT；若既有默认权限没有覆盖新表，先由所有者按最小权限补充授权，再启动新版应用。

V3 新建资料、版本、附件、关注、评论、通知与待办表。迁移后同样核对运行账号对新表的业务读写权限；版本表只需读取与插入，不能允许应用覆盖已发布版本。真实附件文件存放在 `TEAMSYNC_FILE_DIR` 指定的私有持久目录，数据库仅保存元数据和随机存储键。数据库备份必须与附件目录备份成套恢复。

V4 新建工作项、协作者、事件、资料固定版本引用、依赖、复现附件、评论与工作项通知表，并为资料表增加项目内组合唯一约束。迁移后逐表补充运行账号的业务读写权限，再启动新服务；证据文件与资料附件共用私有持久目录，备份时保持数据库和文件一致。

V5 新建 `ts_schedule_settings`、`ts_capacity_day`、`ts_schedule_plan`、`ts_schedule_draft`、`ts_schedule_version`、`ts_schedule_allocation`、`ts_schedule_notification`；V6 为项目和工作项追加目标日期、目标版本字段及索引。版本和正式分配是历史记录，应用只新增，不覆盖旧版。迁移后核对运行账号对新表的最小读写权限，再启动带 V5/V6 代码的服务。

V7 为 `ts_project` 添加可空的 `parent_id` 自引用外键与索引。既有项目保持根项目；迁移不搬动已有项目或修改成员关系。项目树仍按各项目成员权限读取，子项目创建时复制父项目当前启用成员和角色。

## MySQL

运行和迁移连接使用同一个 database，字符集使用 utf8mb4。迁移账号可管理该 database 内的表结构；运行账号按业务表授权。不要给运行账号整个 database 的写权限，否则它也能改写 Flyway 历史表。

V1 的运行表白名单：ts_bootstrap_lock、ts_user、ts_project、ts_project_member、ts_project_role、ts_subsystem、ts_subsystem_member、ts_audit_event、TS_SESSION、TS_SESSION_ATTRIBUTES。V2 新增 `ts_account_audit`，部署迁移后需为运行账号补充该表的 INSERT 权限；已有表新增列不改变表级授权。新业务表随新迁移版本补充授权；不向运行账号授予 flyway_schema_history 的写权限。

V3 新增 `ts_document`、`ts_document_version`、`ts_document_attachment`、`ts_document_follow`、`ts_document_comment`、`ts_notification`、`ts_todo`。运行账号对版本表使用 SELECT/INSERT；对资料、附件、关注、评论、通知和待办表按接口实际读写补充 SELECT/INSERT/UPDATE/DELETE，避免给整个 database 授权。为这些表核对授权后，再启动带 V3 代码的服务。

V4 新增 `ts_work_item`、`ts_work_collaborator`、`ts_work_event`、`ts_work_document`、`ts_work_dependency`、`ts_work_attachment`、`ts_work_comment`、`ts_work_notification`。运行账号按接口实际读写补充 SELECT/INSERT/UPDATE/DELETE，不向 Flyway 元数据表授权。已有 `ts_document` 新增组合唯一约束；升级有真实业务数据的库前应先备份并在副本演练。

V5 新增 `ts_schedule_settings`、`ts_capacity_day`、`ts_schedule_plan`、`ts_schedule_draft`、`ts_schedule_version`、`ts_schedule_allocation`、`ts_schedule_notification`。运行账号对设置、容量、草案与计划表按接口读写授权；对发布版本和历史分配表只需 SELECT/INSERT，不能覆盖已发布记录。V6 给已有项目和工作项表增加字段及索引，不改变表级授权。实际升级前仍应备份并在副本演练。

V7 为 `ts_project` 添加可空的 `parent_id` 自引用外键与索引，不新增业务表；既有项目保持根项目。部署前仍需备份并在副本核对迁移。

MySQL 使用区分大小写的 utf8mb4_bin 排序规则；应用对用户名与项目代号做统一格式处理。JDBC URL 设置 UTC 连接时区。使用大小写敏感文件系统时，Go 会话表名与历史脚本中的 TS_SESSION / TS_SESSION_ATTRIBUTES 保持一致。

## V13 AI 连接权限

V13 在 PostgreSQL 和 MySQL 中新增个人令牌、写入回执和 AI 调用审计。`ts_ai_token` 需要 SELECT/INSERT/UPDATE；`ts_ai_mutation` 与 `ts_ai_audit_event` 只需 SELECT/INSERT，不应允许运行账号直接修改或删除。工作项和待办删除时，数据库外键负责级联清理相关回执。既有只追加表的权限约束继续保留。

## V15 工单编号权限

V15 在工作项中新增唯一、不可修改的 `work_number`，并用 `ts_work_number_counter` 保存全系统最后分配的编号。已有数据保留 UUID 和原项目编号，按创建时间、UUID 顺序回填；新建使用事务锁分配，删除业务数据不回收编号。

运行账号对 `ts_work_number_counter` 仅授予 SELECT、UPDATE。PostgreSQL 示例：`GRANT SELECT,UPDATE ON teamsync.ts_work_number_counter TO teamsync_app; REVOKE INSERT,DELETE ON teamsync.ts_work_number_counter FROM teamsync_app;`。MySQL 使用部署时实际的账号及 host 授权。备份、恢复和升级须包含计数器；迁移验证在独立副本进行，正式库升级需与应用版本切换一同执行。

升级前先备份并在副本验证迁移。运行账号权限核对后再启动新版应用；具体接入行为见 [AI 连接与 MCP](ai-mcp.md)。

## 显式执行迁移

1. 从 `.env.example` 复制本地 `.env` 并填写真实连接信息，确认是获准操作的目标。
2. 设置 `TEAMSYNC_ALLOW_MIGRATIONS=yes`。
3. 执行 `npm run db:migrate`。该命令不启动 Web 服务器，失败返回非零退出码。
4. 完成后将允许迁移开关恢复为 no；普通启动不会迁移。
5. 首次迁移完成并核对运行账号权限后，再显式初始化首个管理员。

不要对已经有不明数据的数据库设置 baseline-on-migrate 或执行 clean；当前工程默认禁止这两类自动处理。数据库切换需要数据迁移，不能只改连接地址。

## 本地验证

`FoundationIT` 只接受 localhost/127.0.0.1 上名字以 teamsync_test_ 开头的数据库。它测试真实迁移、账号/项目/资料/工作项流程、排期跨项目容量及看板权限隔离。临时库初始化使用其独立所有者账号，因此这组测试验证应用业务隔离，不替代部署时对实际运行账号数据库权限的验证。

第五阶段的 `--recovery` 验证另外创建受限运行账号，禁止修改正式版本/排期历史、禁止访问迁移元数据，并以该账号启动恢复后的应用执行真实读写。恢复工具会核对业务数据内容和附件哈希、清除旧会话；流程见 [备份恢复文档](./backup-restore.md)。这仍不替代实际开发服务器的账号与授权核验。

MySQL 9.6.0 的本机测试已通过，但当前 Flyway 会提示它高于上游标注的最高验证版本 9.4。保留该提示，在 CI 中以 MySQL 8.4 再验证；不把本次通过解释为对全部 MySQL 版本的保证。

## V14 Skill 库

新增 Skill、不可变发布版本、个人固定引用、项目规范和版本使用回执五张表；内置三个公开教学模板，不初始化业务记录。运行账号对 `ts_skill_version` 仅授 SELECT/INSERT 与列级 UPDATE(withdrawn)，禁止改写已发布文件；`ts_skill_work_receipt` 仅 SELECT/INSERT。网页、MCP、CLI 共用写入校验与事务回执。迁移和格式说明见 [Skill 库](skills.md)。

## V16 GitLab 代码关联权限

新增仓库、项目授权、映射、变更、范围快照、关联、历史、同步任务八张表。`ts_code_link_event` 为只追加表，运行账号仅授 SELECT/INSERT，禁止直接 UPDATE/DELETE；其余新表按部署工具设置业务所需权限。项目/系统/工作项删除由外键级联清理，解除代码关联保留原记录。仓库令牌使用实例外部密钥加密，恢复数据库时必须保留同一私有密钥。配置与 API 见 [GitLab 代码关联](git-code-links.md)。

V17 支持 Git 远程地址直接登记：新增 `ts_code_repository.remote_url` 并从既有实例／路径回填，`gitlab_project_id` 改为可空，以区分仅保存地址和已经验证的 GitLab 连接。已有数字 ID、加密令牌及关联保持原值。

V18 为 `ts_code_reference` 增加 `manual_value/manual_key/manual_sha`，并允许手动引用的 `scope_id` 为空。新增来源互斥约束、工作项／评论内手动输入去重索引和 SHA 查询索引；沿用只追加的关联历史表。

## V19 多张项目计划表

`ts_gantt_plan` 增加独立 `id`、名称及可空的 `active_slot`。每项目 `active_slot=1` 最多一行，未使用表为 `NULL`，唯一约束和项目事务锁共同保护并发启用。原计划使用项目编号作为表编号，并标为使用中，原有修订和保存信息保持。

`ts_gantt_task/ts_gantt_dependency` 增加 `plan_id`，复合外键保证任务、父级及依赖属于同一项目和同一计划表。原任务编号、日期、进度、备注及层级保持。复制表为可见任务生成新编号，保存按计划表隔离。表级管理沿用现有业务表权限；迁移须与后端版本一起切换，详见[项目甘特计划](project-gantt.md)。
