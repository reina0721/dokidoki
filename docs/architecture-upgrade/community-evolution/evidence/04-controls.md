# 批次 4 · 被动证明与私有日志控制

生产候选 `cf4c4f3132f77a3e0d13bd8601fbe29b29a2f40c` 在批次 3 签收后接通了两个证明提供者和私有日志命令。所有六个发行逐项 generate/check，24 个具备测试的相关包均通过。[四象限裁决](../boundaries.md) · [发行选集](../../../../backend/extensions/catalog/serverfull/profile.json)

| 已清退的主动索取 | 生产绑定与生命周期 | 实际验证 |
|---|---|---|
| platform.sessionguard 向账号、RBAC 索取业务提供者 | 账号和 RBAC 各自解析其可替换的数据源，然后分别贡献 `sessionguard.sessions@1` 和 `sessionguard.paths@1`。两个角色分别有单独的 Go 类型与具名接收字段，接收者冻结每种证明后形成请求闭包。 | 外部身份/证明替代站点 28.03 秒。完整发行的正确选择、缺 RBAC 源、源版本不匹配、缺贡献及贡献版本不匹配共 103.29 秒，异常选择均在首次配置/DB/监听调用前失败。[两个证明](../../../../backend/extensions/platform/sessionguard/proofs.go) · [前置实验](../../../../backend/tests/arch/permission_provider_test.go) |
| system.telemetry.control 向 platform.audit 索取审计 | 系统日志只授予与所选实例配对的级别设置函数。platform.audit 负责准入、前后审计、TTL、恢复与关闭；平台把绑定后的命令提交给系统 HTTP 的私有槽。监听者仍负责回环地址、独立 TLS 和客户端证书。 | 私有 mTLS 请求确认调级、到期还原及出现在审计库的事实。无已确认审计、命令缺席或实例不匹配时不能启用私有调级接口；禁用监听仍可正常装配。注入设置失败时，检查还原尝试和审计终态。[策略](../../../../backend/extensions/platform/audit/internal/logcontrol/policy.go) · [真实监听](../../../../backend/extensions/system/http/log_control.go) |

v2 接收者可声明基数 `1` 或 `0..1`。两项会话证明各需一个贡献者，私有日志命令可为零或一。贡献方还须声明恰好一个项目。Resolve 分辨缺失、重复、项目个数与孤立版本；字段不能用于旧清单、提交方或未知基数。合法缺席、正确依赖顺序和错误输入零配置 I/O 均有直接断言。[解析器](../../../../backend/extensions/assemble/plan.go) · [基数实验](../../../../backend/extensions/assemble/single_slot_test.go)

复验独立发行时，HTTP 观测专用的旧测试 profile 遗漏了两个贡献者。其原观察站点在 `extcatalog check -reverse` 时报出两个具体槽位缺项。将真实的账号与 RBAC 贡献单元都选入该发行后，保持原测试数据源并恢复了真实观测、断连与恢复试验。合计 40.880 秒内通过五项完整发行测试，包括原始匿名路由、准入、HTTPS 审计、两个观测发行、反向构建后发请求。阶段原始记录为 `backend/.cache/architecture-evidence/community-evolution/04/controls-production-{catalog,unit,wire,preflight}.txt`，旧失配记录为 `controls-missing-fixture-contributions.txt`。[测试发行](../../../../backend/tests/compat/testdata/httpobservation/extensions/catalog/httpobserved/profile.json)
