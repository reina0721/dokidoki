# 批次 2 · 身份、站点与平台的具名注册

[分批次序](../rollout.md) · [身份与站点原始 HTTP 金样](00-identity.md) · [具名绑定约定](../binding-design.md)

本组从批次 1 的 `ee98b00` 清单盘点起步，在首迁提交 `f83ce30` 之后逐叶接入。十四个叶共有 49 个单元、132 项 requires、33 项 provides、25 项贡献和 3 项接收。五个生命周期注册显式声明 `unitSink`，十一个加载器均接收 context 和该单元的 Section。选项、fallback、slot major 和贡献 ID 继续由原持有者声明。

| 叶 / 单元数 | 从注册到真实消费的核对点 | 完整站点的定向测试 |
|---|---|---|
| accounts / 10 | `Subjects` 做会话查询，`RoleSource` 供应权限查询前缀，`ProfileProjection` 属于资料读侧。写库实例分别提供凭据、因子、引导、角色写、会话锁和邀请签发锁。注册与登录分别注入证明及口令端口。注册金样从提交的账户重新取得 UUID 和 token。 | `TestRegistrationWireCredentialsMatchStoredAccount`、`TestIdentityWireEntitiesAndCookies` |
| avatars / 1 | 公开头像预签发依赖主体、图片签发器、Cookie、JSON 和准入。受准入限制的已验证请求继续经完整站点进入。 | `TestServerfullAdmissionProtectsVerifiedIssuers` |
| invitations / 4 | 同一仓储提供邀请码认领及资料查询投影。注册成功后检查数据库已认领。查询接口另验空列表、冷却、不可用。 | `TestRegistrationWireCredentialsMatchStoredAccount`、`TestIdentityWireEntitiesAndCookies` |
| profiles / 7 | `Subjects`、`AccountProjection`、`Bootstrap` 分别供验证、资料合并与轮换。审核的列表、编辑及清空逐次与已提交行比对。 | `TestProfileWireReviewAndPersistence` |
| rbac / 4 | `RoleSource` 为读，`RoleWriter` 为写，`ProfileProjection` 为角色详情。颜色校验、随机字节和时钟各有独立字段。完整 HTTPS 请求验证给角色/用户授权及撤权，并检查删除回滚。 | `TestRBACWireGrantsAndRevocation` |
| verification / 11 | 证明依赖由 `Runtime` 提供，设备动作分别读取安全字节和随机串。邮件接收器取得模板、真实投递口、可取消等待和记录账本。旧嵌入者的邮件签名与其原投递语义保留。 | `TestFullSiteTOTPRemovalIsSingleUse`、`TestIdentityWireEntitiesAndCookies` |
| probes / 2 | `HTTPInputs.Routes` 提交路由，`Checks` 接收按 owner 登记的探针，`Units` 登记受监督的后台检查。`RequirePrimary` 把选中的 primary 能力提交给探针接收者。 | `TestIdentityWireEntitiesAndCookies`、`TestGeneratedHTTPObservation` |
| stagingsecrets / 1 | 配置、JSON、机密 reader、权限、审计、准入直接进入已有处理器。已授权但缺少供应商的站点仍保留旧失败实体与空对象。 | `TestBatchHTTPMongo`、`TestServerfullHTTPSAuditFacts` |
| audit / 1 | `Sink` 接受事实，`Logger` 负责审计记录异常。时钟独立注入，使用完整 HTTPS 的管理员操作核对实际审计事实。 | `TestServerfullHTTPSAuditFacts` |
| expression / 1 | `Units` 注册资源的初始化，`Resources` 收齐每个 owner 的条目，输出 renderer 供 verification 取得本实例的模板视图。 | `TestFullSiteTOTPRemovalIsSingleUse`、`TestIdentityWireEntitiesAndCookies` |
| patterncheck / 1 | 分类器通过单一输入接可选 observer。给 block 正则、视频标签的两条边保留原接口。 | `TestContentHTTPMemberWire` |
| sessionguard / 2 | 登录主体与路径授权分别进入 `Subjects`、`Permissions`。Cookie 策略取配置域名和时钟。撤权测试复用同一会话，另检查成功/失败响应的 Cookie 顺序与来源约束。 | `TestRBACWireGrantsAndRevocation`、`TestCookieOriginForDirectWritesAndSelfRefresh` |
| validation / 1 | `Rules` 接受贡献，`Settings` 提供观测预算，`Observer` 保持选配。RBAC 的合法颜色写请求通过该接口检查。 | `TestRBACWireGrantsAndRevocation` |
| webpolicy / 3 | `Policy` 和 `RequestSource` 由同一准入实例提供，JSON 与响应观测读侧是不同值。访问日志实际消费 `Responses`，请求中间件实际消费 `RequestSource`。 | `TestGeneratedHTTPObservation`、`TestLoginRejectsMalformedBytesBeforeAccountAccess` |

多输出函数直接构造具名结果。现有 `tests/compat/testdata/principals`、`profileprojection`、`pathpermission`、`guardtest` 等仍有调用的公开签名转接到同一实现。单元内只为旧参数列表存在的中间包装已随相应叶清除。临时 checkout 的 HTTP 观测 fixture 与所属叶使用同一 manifest 格式，夹具自行声明依赖和输出。独立 JSON 替换场景让当前工具读入原 v1 单能力清单，临时外部 provider 调用原公开 `RegisterJSON`。[外部身份替换](../../../../backend/tests/arch/identity_replacement_test.go) · [HTTP 观测夹具](../../../../backend/tests/compat/http_observation_test.go)

身份域的原公开注册签名另有书面兼容承诺。在 `83a3c61` 的公开入口和本次改造前的签名之间核对后，accounts 的 `RegisterRegistration` 及 invitations、rbac、verification 的 `RegisterHTTP` 各以一次具名构造保留默认来源，四个原型均有独立编译断言。[身份域兼容承诺](../../foundation-review/evidence/11-identity.md) · [邮件嵌入兼容承诺](../../foundation-review/evidence/15-sync.md)

## 执行记录

逐叶运行工作区 `backend/.cache/architecture-evidence/community-evolution/02/validate-leaf.ps1`。命令在同一发布锁内复制该叶文件，逐一生成、检查六个选集，运行叶及子包、六个生成包和显式选中的真实消费测试。`02/<叶 ID>.txt` 保存具体命令、退出状态和完成时间。暂存候选用 Go overlay 编译全部十四个叶及子包，十四个叶根包在专用本机 Mongo 副本集上单独以 `-count=1` 全部通过。

十四个叶的最终一轮各完成六次 generate 和六次 check，表中每组均同时通过 `TestFullHTTPAnonymousWire`。本组共 54 份暂存文件与最终工作树逐字节相符。签名修订后的 rbac 与 verification 分别于 2026-12-03 11:26:52、11:27:43（UTC−05:00）完成。汇总结果和逐叶命令保存在 `identity-platform-leaf-gates.json`。patterncheck 首次发布遇到 Windows 暂时拒绝替换 datamaintain 生成文件，从头重跑同一门禁后通过。

另将各清单与 `f83ce30` 逐字段对照，仅还原 manifest 格式、具名选择器及注册符号后，十四个原清单均深度相等。核对范围包括版本、顺序、可选项、贡献 ID、接收者工厂和配置键。记录在同目录的 `identity-platform-protocol.json`。

在 expression 和 patterncheck 通过逐叶门禁后，另在同一发布锁中运行以下实测。倒序选集经完整 HTTP 发起两个并发注册发码请求，模板实际渲染，一次投递，另一个请求冷却。屏蔽设置对合法正则和无法解析的正则分别断言原协议结果。两项顶层测试及五个屏蔽子场景全部通过，原始记录为 `identity-platform-consumers.jsonl`。[完整 HTTP 编排](../../../../backend/tests/compat/reverse_http_test.go) · [邮件消费断言](../../../../backend/tests/compat/mail_registration_test.go) · [正则与持久屏蔽规则](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/internal/acceptance/settings_routes_test.go)

```powershell
.\backend\tools\go.ps1 test -count=1 -timeout 15m -json -run '^(TestReverseProductOverHTTP|TestBlockSettingsRoutesMongo)$' ./tests/compat ./extensions/domains/community/blocking/internal/acceptance
```

webpolicy 最终候选另用 `go.ps1 test ./tests/arch -count=1 -run '^TestProductAcceptsExternalIdentityAndVerification$'` 通过隔离替换实验，用时 26.62 秒。第一次生成实际外部身份、用户名与证明提供者，第二次改选只发布 JSON 能力的 v1 外部提供者。两次均通过真实 HTTP 身份替换、未知证明错误脱敏及错误观测计数的断言。原始记录为 `identity-platform-legacy-provider.jsonl`。
