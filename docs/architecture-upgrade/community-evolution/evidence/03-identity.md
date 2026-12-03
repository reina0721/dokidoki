# 批次 3 · 身份用例与旧 HTTP 投影

[分批次序](../rollout.md) · [原始响应金样](00-identity.md) · [逐域兼容底账](../wire-inventory.md)

## 注册、登录与二次验证状态

以批次 2 签收提交 `6816fb5` 为基线。账号的注册结果携带具名分支、私有原因和已提交的凭据。登录分别记录密码不符、校验依赖异常、需要证明和证明失败，只有认证通过才返回会话。邮箱查询与已认证会话查询分别调用 `StateByEmail`、`StateBySession`。设备状态保留缺失、未开启、已开启、设备数据不一致及可选创建时间。账号验码者继续依赖窄接口，两个 HTTP 适配器按操作选择兼容正文并上报观测结果。注册审计仍由注册操作在事务返回后发出。[注册](../../../../backend/extensions/domains/identity/accounts/internal/registration/register.go) · [登录](../../../../backend/extensions/domains/identity/accounts/internal/session/login.go) · [验证接口](../../../../backend/extensions/domains/identity/verification/api/proofs.go)

`accounts.registration@2` 和 `verification.proof@2` 替换本仓库发行选集中的旧约定。清单格式 2 的提供方和依赖方保留具名绑定与紧凑范围，外部清单格式 1 使用新的证明能力。外部实验分别使用系统 JSON 提供方，以及继续调用原有 `webpolicy.RegisterJSON` 的独立旧式嵌入者。两个实例都请求真实路由，检查拒绝时隐藏提供方错误、实际选择的实例一致且业务消费方源码摘要保持不变。[清单](../../../../backend/extensions/domains/identity/verification/extension.json) · [外部替代](../../../../backend/tests/arch/identity_replacement_test.go)

| 真实工作树检查 | 结果 |
|---|---|
| 六发行逐项 `extcatalog generate` 和 `check` | 12 项通过。只有 serverfull 的生成文件发生版本绑定变化 |
| `go test -count=1` 两叶、fault、transport、六个 catalog | 30 个有测试的包通过。直接用例覆盖邮箱小写、开启 TOTP 的零毫秒创建时间、设备缺失、会话取消、拒绝与依赖失败、超时、事务重试及未知提交 |
| 数据库对照注册凭据、身份实体和 Cookie、匿名全路由、并发单次消费、HTTP 结果观测、HTTPS 审计 | 6 个测试通过，39.286 秒。HTTPS 审计检查 8 个关联号内的 11 条事实 |
| `TestProductAcceptsExternalIdentityAndVerification` | 两个真实发行的 HTTP 实验通过，用例 53.64 秒 |

原始输出位于本地 `backend/.cache/architecture-evidence/community-evolution/03/first-production-{catalogs,unit,wire,external}.txt`。持久化仍使用测试专用本机副本集和各测试隔离库。后续身份操作按叶单独复验。
