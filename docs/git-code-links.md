# GitLab 代码关联

合拍项目的「代码」页集中查看仓库映射、代码记录和同步状态。工作项与每条评论都可直接填写代码引用，也可关联已核验的提交或合并请求。**Git 信息始终选填**：普通评论、回复、讨论和验收反馈不要求代码修改；缺省、`null`、`[]` 均可，GitLab 未配置或不可用不影响普通评论。

## 仓库、项目、系统的关系

仓库由平台管理员登记一次，再授权给需要使用它的合拍项目。项目经理为本项目配置一个或多个映射：

`合拍项目 + 项目公共 / 指定系统 → 仓库 + 分支规则 + 相对目录`

以下名称仅作示例：

| 合拍项目 | 系统范围 | GitLab 仓库        | 分支规则     | 目录                      |
| -------- | -------- | ------------------ | ------------ | ------------------------- |
| 客户甲   | 教学系统 | `company/monorepo` | `customer-a` | `apps/teaching`、`shared` |
| 客户甲   | 资源系统 | 同一仓库           | `customer-a` | `apps/resource`、`shared` |
| 客户乙   | 教学系统 | 同一仓库           | `customer-b` | `apps/teaching`、`shared` |

- 分支可用确切名称，或末尾 `/*` 的前缀，例如 `release/customer-a/*`。通配映射核验提交时必须再指定确切分支。
- 目录按完整路径段匹配；`apps/student` 不会命中 `apps/student2`。每条映射支持 1—32 个目录，目录可重叠；覆盖整个仓库须明确填写 `.`。目录与分支是否命中真实变更，在核验代码时检查。
- 公共工作项只能使用「项目公共」映射，系统工作项只能使用本系统映射。一个共享目录提交可以命中多条映射，各自保留项目、系统和分支上下文。
- MR 按 **目标分支** 匹配，提交按 GitLab 返回的所属分支核验。仓库身份使用实例地址和 GitLab 项目数字 ID，提交使用完整 SHA；同一提交出现在不同分支或项目时不会覆盖已有关系。
- 映射的仓库和所属系统创建后不可替换；变更分支、目录、名称或启用状态需要当前 `revision`。已有记录保留首次匹配的规则和路径，后续规则调整不篡改历史。

## 使用方式

评论编辑器的「关联代码（可选）」默认收起。展开后直接输入提交链接、SHA、MR 链接或代码说明，一行一条。**无需关联 Git 仓库、访问令牌或分支映射即可保存**；已有评论的「关联代码」和工作项的「关联到工作项」使用同一输入方式。

手动输入按填写值保存，卡片明确显示 **“手动填写 · 未核验”**，不补造仓库、分支、提交作者或已合并状态，也不请求外部地址。HTTP／HTTPS 链接可打开，其他文本原样显示；含账号密码的 HTTP 链接、控制字符和超长内容会被拒绝。每条最多 2048 个字符，手动引用与已核验记录每次合计最多 10 条，空行忽略，重复引用去重。

已接入 GitLab 时，可展开「从已接入的仓库获取（可选）」选择已有记录，或核验真实 SHA／MR。新评论、手动引用和已核验引用在同一事务提交；任一引用无效时整次提交失败，前端保留正文和输入。普通评论不填写引用即可照常发表，省略、null 或空数组沿用旧幂等规则。

已有评论追加引用时保留原正文。解除需填写原因，原评论与关联历史保留；重复请求不重复产生关联或历史。手动引用按工作项／评论的当前访问权限显示，已核验记录同时遵守仓库与系统权限。GitLab 作者和平台关联人分开显示，自动同步标记为 `GITLAB`，手动填写标记为 `MANUAL_INPUT`，不冒用 Git 作者身份。

「复制评论链接」得到 `/tasks/128?commentId=<真实评论 UUID>`，打开时服务端定位正确分页并高亮该评论。「复制提交标记」可获得真实工单号和评论 ID：

```text
fix: TS-128 修复学生端提交异常

TeamSync-Comment: <从评论复制的真实 UUID>
```

自动关联以明确的 `TS-128` 工单号定位工作项，再校验项目、系统、分支和目录。若同时有 `TeamSync-Comment:` 独立行，仅关联确实属于该工单的评论；不猜测最近评论。只有工单号时挂到工作项；没有工单号时，命中映射的代码留在项目的「未关联工作项」记录中。标题和正文中的数字、其他系统的 issue 编号不会被当成合拍工单。

可在项目「代码」页按 SHA 反查工作项和评论。只搜索已有记录，支持至少 7 位 SHA；MR 可按已记录的 head、merge 或 squash SHA 查找，结果遵循当前项目、系统和仓库授权。手动填写的 SHA 及提交链接中的 SHA 也可反查，但结果仍标记未核验；短 SHA 只代表前缀匹配，不能作为已确认提交的证明。指定仓库筛选时不返回尚未核验仓库身份的手动引用。手动引用在对应工作项与评论中查看，项目代码记录列表保持为已核验／同步的记录。cherry-pick 产生的新 SHA 需要另行登记，不根据相似标题推断关系。

## 直接配置仓库

平台管理员进入项目「代码 → 仓库与映射 → 添加仓库」，直接粘贴 HTTPS 或 SSH Git 远程地址，例如 `https://gitlab.example.com/group/repository.git` 或 `git@gitlab.example.com:group/repository.git`。仓库名称可留空，默认使用地址中的仓库名。无需先配置服务器环境变量，也无需填写 GitLab 项目数字 ID。

1. **先保存地址**：访问令牌留空即可保存，随后为项目／系统添加分支和目录映射。此时状态为“地址已保存 · 尚未配置 GitLab 同步”，不发起网络连接，也不声称已经验证提交。SSH 地址只用于记录和识别仓库，不读取本机 SSH 私钥或运行 Git 命令。
2. **按需启用 GitLab 同步**：在「配置仓库」中填写可读取该仓库 API 的令牌，例如专用项目访问令牌及 `read_api` 权限。服务端根据仓库完整路径读取 GitLab 项目，自动取得数字 ID，核验成功后加密保存令牌。已有连接的令牌留空表示保留；普通名称／启用状态修改不依赖 GitLab 在线。
3. **特殊实例**：通常无需填写「高级连接设置」。GitLab 使用自定义 HTTP 端口或相对部署路径时填写实例地址；SSH 地址默认使用同一主机的 HTTPS API，可在高级设置中调整。实例地址与仓库地址须使用同一主机。
4. **Webhook**：首次启用同步后复制本次显示的 Webhook URL 和 Secret，配置到 GitLab 项目，勾选 Push 与 Merge Request。Secret 仅显示一次，数据库只保存摘要；重置后旧 Secret 立即失效，需在 GitLab 同步替换。
5. **分支与系统**：项目经理配置对应分支、系统和目录映射，再检查同步状态、核验提交及关联评论。同一仓库可授权给多个项目；管理员重复输入等价 HTTPS／SSH 地址时复用已登记仓库，不覆盖已有凭据。

仓库地址不能包含密码或访问令牌。仅保存地址适用于记录远程仓库；当前自动同步适配 GitLab。已启用同步的仓库身份固定，不能改成另一仓库并沿用历史关联。

## 可选服务端策略与凭据恢复

首次保存访问令牌时，应用自动生成私有加密密钥，原子保存到持久目录 `TEAMSYNC_FILE_DIR/.keys/gitlab-token.key`（目录 0700、文件 0600）。多进程并发创建只会采用同一份完整密钥；后续启动读取该文件。密钥不通过业务接口或附件接口返回，损坏或丢失时不会自动覆盖已有密钥。只保存地址不需要此文件。

默认配置允许管理员在页面登记 GitLab，连接会校验实际拨号 IP，拒绝回环、链路本地及已知元数据地址，并拒绝重定向；企业内网 GitLab 地址可用。部署方仍可用 `TEAMSYNC_GITLAB_BASE_URLS` 限制允许的确切实例地址，但它不再是页面登记仓库的前置条件。测试回环实例需要显式列入该允许列表。

已有部署的 `TEAMSYNC_GITLAB_TOKEN_KEY`（32 个随机字节的标准 Base64）继续优先使用。启用环境变量覆盖前应确认它与现有密钥一致；不能直接换值，否则旧令牌无法解密。默认密钥随完整持久文件目录备份恢复，环境变量密钥则须独立备份。密钥和凭据只能放在私有存储，不写入源码、前端配置、Skill 或日志。

自建 GitLab 如需回调 `http://172.31.169.114:3459`，由 GitLab 管理员核对网络可达性及出站请求白名单，可只允许此内网主机和端口。无需为此开放合拍公网入口。参见 [GitLab Webhook 安全配置](https://docs.gitlab.com/security/webhooks/)。

可选开启 GitLab **Custom issue tracker**，将 Issue URL 设为当前合拍地址的 `/tasks/:id`，使 GitLab 中的 `TS-128` 链接跳回合拍。此设置负责链接展示，自动关联仍需 Webhook 和映射。[GitLab 官方说明](https://docs.gitlab.com/user/project/integrations/custom_issue_tracker/)

未设置可选环境变量时，管理员仍可直接登记仓库并按需配置同步，普通业务照常使用。关闭仓库可阻止新核验和同步；关闭某项目的仓库授权会立即隐藏该项目的代码数据。恢复授权后可再次读取原记录。受限系统仍需独立系统成员权限，平台管理员和项目经理也不绕过这一限制。归档项目只读。

## 同步与范围边界

Webhook 入口为 `POST /api/v1/integrations/gitlab/{repositoryId}/webhook`，只在此确切路由使用 `X-Gitlab-Token` 验证并豁免会话 CSRF。验证项目数字 ID、事件类型、分支及 SHA；限制正文 2 MiB、每仓库平均每秒 2 次、突发 30 次。成功返回 202 和持久化任务 ID。使用事件 UUID 去重，旧 GitLab 缺少 UUID 时使用完整正文摘要，保留不同 MR 更新；不保存原始正文或 Secret。

后台任务有租约、提交游标和指数退避，最多尝试 5 次；GitLab 429 会尊重 `Retry-After`。外部请求不占用数据库事务或全局写锁，结果写入前再次核对当前权限或配置，进程退出后可继续未完成工作。项目经理可以查看失败原因并重试；重复处理不重复生成关系或历史。

- GitLab 推送事件最多包含最近 20 个提交，合拍在必要时通过 Compare API 补拉并逐条核验。单次最多 200 个提交；超过上限、新分支的事件列表截断等情况明确失败，使用「按提交 / MR 补同步」补充需要的真实 SHA。[Webhook 事件说明](https://docs.gitlab.com/user/project/integrations/webhook_events/)
- GitLab 一次推送多个分支可能不发出部分事件，当前版本没有全仓库定时对账。漏发事件、接入前历史或上限之外的变更通过页面/MCP/CLI 按 SHA 或 MR 补同步，不能把「已接入」等同于全部历史已同步。
- GitLab 差异 API 受实例的文件数量/大小上限影响，分页结束也不能证明完整路径覆盖。合拍只按实际返回路径匹配，界面展示首次匹配快照；超大变更可能未覆盖全部系统，需要在 GitLab 核对并拆分后补同步。不会抓取或执行仓库源码。[Commits API](https://docs.gitlab.com/api/commits/)
- MR 更新读取当前标题、描述、提交消息、状态及返回路径。强推、revert、MR 关闭或再次打开不会抹去已有追溯关系。自动关系不会因为 MR 标记被编辑而静默解除，错误关系由成员填写原因解除。
- 推送、MR 合并、部署、任务验收是不同事实；本功能不会自动完成任务或 BUG，不声称已经部署、测试或验收，也不会以自动普通评论和通知刷屏。

## HTTP、MCP 与 CLI

会话写操作保留 CSRF。个人令牌仅获准使用查询、核验、评论与关联业务接口，不开放仓库凭据、授权、映射管理或 Webhook Secret 管理。

| 方法     | API（前缀 `/api/v1`）                                                            | 用途                                                                             |
| -------- | -------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| GET      | `/projects/{projectId}/code-settings`                                            | 当前授权仓库与可见映射                                                           |
| GET      | `/projects/{projectId}/code`                                                     | 分页记录，可按 `subsystemId`、`bindingId`、`unlinked=true` 筛选                  |
| POST     | `/projects/{projectId}/code/resolve`                                             | `bindingId/kind/reference/branch/requestKey`，返回 `reference.id`                |
| GET/POST | `/projects/{projectId}/work-items/{itemId}/code-references`                      | 读取/关联，POST 使用 `codeReferences`／`manualCodeReferences` 及可选 `commentId` |
| POST     | `/projects/{projectId}/work-items/{itemId}/code-references/{referenceId}/unlink` | `reason/requestKey`，保留历史                                                    |
| GET      | `/projects/{projectId}/work-items/{itemId}/code-references/events`               | 分页操作历史，仅网页会话                                                         |
| GET      | `/code/search?sha=...&repositoryId=...`                                          | 反查已登记关联，可省略仓库筛选                                                   |
| GET      | `/projects/{projectId}/work-items/{itemId}/comments/{commentId}`                 | 精确读取评论及代码卡片                                                           |
| GET      | `/projects/{projectId}/work-items/{itemId}/comments?commentId=...`               | 按评论定位分页                                                                   |
| GET/POST | `/projects/{projectId}/code-jobs`、`/code-jobs/{jobId}/retry`                    | 项目经理查看近期同步/重试，仅网页会话                                            |

`POST .../comments` 支持可选 `codeReferences`（已核验 scope ID 数组）和 `manualCodeReferences`（手动文本数组）。单独关联接口两者至少提供一条，手动引用不需要 scope ID。省略、null 或空数组保留原有普通评论幂等规则。已有评论正文不改写。核验/关联/解除均要求固定 `requestKey`；程序调用同时使用 `Idempotency-Key`，重试仍重新检查访问权。

MCP 新增只读 `get_project_code`、`get_work_code`、`get_work_comment`、`find_work_by_commit`；读写连接增加 `resolve_code_reference`、`link_work_code`、`unlink_work_code`。`get_work_item` 包含代码关联，`read_url` 支持评论链接，`add_work_comment` 和 `link_work_code` 都可通过 `manualCodeReferences` 直接记录用户输入；不得把未核验引用描述成已确认的 Git 事实。

CLI 使用个人连接 `TEAMSYNC_URL`、`TEAMSYNC_AI_TOKEN`，通过真实 JSON 文件输入，不推断本机 Git 当前分支和任务。

```sh
teamsync code mappings --project <真实合拍项目 UUID>
teamsync code resolve --file resolve.json --request-key <本次操作 UUID>
teamsync work comment --file comment.json --request-key <本次评论 UUID>
teamsync work link-code --file link.json --request-key <本次关联 UUID>
teamsync work unlink-code --file unlink.json --request-key <本次解除 UUID>
teamsync code find --sha <真实 SHA>
```

`resolve.json` 提供 `projectId/bindingId/kind/reference` 及需要时的 `branch`。`comment.json` 提供 `projectId/itemId/body`，可选 `parentId/mentionUserIds/codeReferences/manualCodeReferences`。`link.json` 提供 `projectId/itemId` 和 `codeReferences`／`manualCodeReferences` 中至少一种，`commentId` 可选。`unlink.json` 提供 `projectId/itemId/referenceId/reason`。`requestKey` 也可放入文件；只在重试相同输入时复用。

## 数据库与部署

V16 同时覆盖 PostgreSQL/MySQL，新增仓库、项目授权、代码映射、变更元信息、范围快照、关联、只追加历史和后台任务八张表。旧工单编号、评论正文、通知和 Skill 数据保持原状。`ts_code_link_event` 运行账号仅授 SELECT/INSERT，其余新表按部署工具授予所需 CRUD；关联移除使用软解除。迁移、备份和恢复必须包括全部新表。

V17 为仓库增加原始远程地址，并允许尚未启用同步的仓库不填写 GitLab 数字 ID；已有仓库地址按原实例和项目路径回填，令牌与关联保留。先在隔离副本演练迁移和旧版本读取兼容，核对原业务数据与附件，再按既有部署流程切换应用。数据库与持久文件目录（含自动生成的密钥）须一同恢复；若使用环境变量密钥，还需恢复该私有配置。正式服务或数据库重启仍遵循仓库授权约定。

V18 在 `ts_code_reference` 增加手动输入、去重摘要和可反查的 SHA，允许手动引用的 `scope_id` 为空；数据库约束保证一条引用属于已核验范围或手动输入之一。旧关联、评论正文和审计记录保留，手动引用同样使用软解除与只追加历史。
