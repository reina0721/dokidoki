# 批次 10　账户密码、验证码与认证后来源裁决

**阶段实测。** 完整发行将账户密码策略绑定到实例。默认写入成本仍为 8。隔离验收使用 9 检查更改和回切，生产成本维持原配置。浏览器提交的 `passwordHash` 沿用客户端计算出的 SHA-256 十六进制字符串。服务端对该输入使用 bcrypt，读取历史 `passwordHashHash` 时按摘要自带成本验证。只有注册、改密和找回成功时才向账户写入密码摘要。[账户能力声明](../../../../backend/extensions/domains/identity/accounts/extension.json) · [固定服务端](../../../../.references/backend/src/service/UserService.ts) · [网页接口](../../../../.references/web/composables/api/User/UserController.ts) · [控制台登录](../../../../.references/console/src/pages/index.vue)

## 认证顺序与实际消费者

| 操作 | 来源、预算与业务副作用 |
|---|---|
| 注册 | 请求输入合法后按 `register` 检查来源与匿名入口预算，再查邀请码和重复邮箱。若启用了 bcrypt 并发上限，先预留本实例席位，再调用 `VerifyEmail` 消耗注册证明，随后散列并进入原事务。满载时可以继续使用原验证码。[注册](../../../../backend/extensions/domains/identity/accounts/internal/registration/register.go) · [满载回归](../../../../backend/extensions/domains/identity/accounts/internal/registration/audit_test.go) |
| 登录 | 按 `login` 检查来源与匿名预算后查账户。按存量成本比较密码，需要时继续检查原邮箱或 TOTP 证明。守卫不把请求里的邮箱视作已验证身份。正常登录写回原五个响应 Cookie，库中摘要、token、hint、时间戳保持原值。[登录用例](../../../../backend/extensions/domains/identity/accounts/internal/session/login.go) · [Cookie 写出](../../../../backend/extensions/domains/identity/accounts/internal/http/login.go) |
| 改邮箱、改密、找回与登出 | 改邮箱和改密先以 Cookie 会话找到真实账户，再按 `credentials` 检查来源。改邮箱比较口令后依次验证旧、新邮箱。改密在消耗账户证明前预留席位，再比较旧口令、散列新口令。找回先检查输入与来源，保留查账户、核销找回证明、换密的顺序。旧 GET 登出在条件撤销前检查来源，拒绝时使用原失败回包，Cookie 仍在。写入的 CAS 条件、原审计归因及成功后的 token/hint 轮换见各用例。[凭据变更](../../../../backend/extensions/domains/identity/accounts/internal/credentials/change.go) · [登出](../../../../backend/extensions/domains/identity/accounts/internal/session/login.go) · [条件写入](../../../../backend/extensions/domains/identity/accounts/internal/store/credentials.go) |
| 创建、确认与关闭 2FA | 创建与确认在查到有效会话后、准备或启用设备前检查 `credentials` 来源。关闭设备在会话核验后检查来源，再按原顺序校验方式、账户密码与一次性证明。完整发行中的设备只取得账户密码比较视图。TOTP 备份码与恢复码继续使用验证域自身的散列与核销规则。只装配证明能力的发行仍可独立运行。[验证域接线](../../../../backend/extensions/domains/identity/verification/extension.go) · [准备与确认](../../../../backend/extensions/domains/identity/verification/internal/devices/provision.go) · [关闭及恢复码](../../../../backend/extensions/domains/identity/verification/internal/devices/recovery.go) |
| 普通与绑定邮箱发码 | 两个入口均先完成原参数检查。绑定邮箱要求已验证的会话。普通邮箱带齐 UUID 与 token 时也先验证，未带齐时使用匿名主体。仅将仓储确认的 UUID 投影为预算键。按 `mail` 检查来源及预算后再生成验证码、渲染、预约并投递。入口拒绝时，冷却、每日签发上限、每日尝试上限三个字段均为原初值，Mongo 预约与 SMTP 投递次数均为零。实际配额仍由对应的领域事务设置；邮件模板和语言选择沿用批次 07。[发码](../../../../backend/extensions/domains/identity/verification/internal/email/send.go) · [限额和预约回归](../../../../backend/extensions/domains/identity/verification/internal/email/delivery_test.go) · [语言与期限](07-mail-locale.md) |
| 关注、取消关注与邀请码 | 关注声明 `CookieMutation`。原 actor 路径许可、目标许可及输入准备、会话验证通过后，Guard 检查 `guarded` 来源，再运行写操作。取消关注在事务内拿到 `LockSession` 且目标有效后检查。邀请码在事务内拿到 `LockIssuer` 后检查。后两者缓存本次请求的来源裁决供事务重试，拒绝返回事务以回滚临时锁。原配额、关系归档及错误回包由各业务域决定。[关注入口](../../../../backend/extensions/domains/community/relationships/internal/http/follow.go) · [取消关注](../../../../backend/extensions/domains/community/relationships/internal/store/mutation.go) · [邀请码](../../../../backend/extensions/domains/identity/invitations/internal/store/issue.go) |

## 部署配置与回切

- `domains.accounts.passwords` 独占 `ACCOUNTS_BCRYPT_COST` 与 `ACCOUNTS_BCRYPT_MAX_IN_FLIGHT`。前者缺省或留空取 8，显式整数遵循库支持的 4–31；该范围表示可解析的成本。后者缺省、留空或为 0 时只观察，正数启用该实例共同的并发准入，满载立即沿原业务失败格式返回。注册、改密、找回在证明消耗前作的预留计入同一上限。需要调整成本或拒绝阈值时，由部署负责人依据本实例实测独立批准。回切时恢复原成本并移除显式并发上限，滚动重启。已写入的新旧摘要可同时读取，无需批量改密、回放注册或再次投递验证码。[配置加载](../../../../backend/extensions/domains/identity/accounts/passwords.go) · [并发及同步计算](../../../../backend/extensions/domains/identity/accounts/internal/credentials/work.go)
- 账户输入最多取前 72 **字节**，即使边界位于一个多字节字符中间，也保留相同字节前缀。bcrypt 已经开始的一轮运行在当前调用中，持有席位直至计算结束；取消或期限到达后丢弃计算结果。没有存活于调用之外的派生计算。私有 `bcrypt.work` 只按 `hash/compare` 和闭合结果分类，评估耗时可参考本机批次 00 的 cost 8 热路径。线上容量需单独测量。[字节边界](../../../../backend/extensions/domains/identity/accounts/internal/credentials/password.go) · [指标字典](../../../../backend/extensions/system/observability/internal/metrics/labels.go) · [容量基线](00-baseline.md)
- 登录、注册、发码的入口策略分别由 `ADMISSION_LOGIN_POLICY`、`ADMISSION_REGISTER_POLICY`、`ADMISSION_MAIL_POLICY` 指定。允许的浏览器来源另配 `ADMISSION_ALLOWED_ORIGINS`，只有 `ADMISSION_ENFORCE_ORIGIN` 列出的类别执行拒绝。来源按协议、主机和有效端口判断。无 Origin 且无跨站请求证据的既有 SSR 请求可通过；可信转发网段由 `ADMISSION_TRUSTED_PROXIES` 单独声明。CORS 响应名单及遥测接收追踪的网段各有自己的用途。回切时对相应类别恢复 `observe` 或清空入口预算，从来源执行列表移除相应类别，滚动重启。公开配置样例和验收域名不能授权实际生产浏览器或代理。[私有配置声明](../../../../backend/extensions/platform/webpolicy/extension.json) · [入站来源](../../../../backend/extensions/platform/webpolicy/internal/ingress/source.go) · [预算与来源执行](../../../../backend/extensions/platform/webpolicy/internal/ingress/budget.go)

## 定向证据

| 测试 | 实际断言 |
|---|---|
| `TestPasswordPolicyCanRollBackWithoutRewritingOldOrNewHashes` | 同一专用 Mongo 库先后启动两个完整 HTTPS 实例。初始 `$2b$` cost 8 账户在配置 9 的实例可登录；找回后持久摘要成本为 9；回切默认实例仍可登录。每次登录比较账户整条 BSON，字节完全一致，并核对响应 Cookie 数。[完整发行回切](../../../../backend/extensions/domains/identity/accounts/internal/acceptance/password_policy_test.go) |
| `TestPasswordBudgetRetainsSlotUntilSynchronousWorkEnds`、`TestPasswordCostsAndLegacyHashesSurviveRollback` | 一个实例占用唯一席位，取消后直到计算返回才释放。期间 12 次请求返回满载，另一实例仍可执行；收尾在途值为 0。不同配置可互验不同成本的摘要，72 字节后的差异不影响比较。[工作量与兼容测试](../../../../backend/extensions/domains/identity/accounts/internal/credentials/work_test.go) |
| `TestDeniedMailBudgetPreservesReservationAndSessionOrder` | 未证明、已证明、伪造的会话各走原分支。拒绝时两套验证码集合均无预约、投递次数为零；放行后一次投递、一次释放。[验证码测试](../../../../backend/extensions/domains/identity/verification/internal/email/delivery_test.go) |
| `TestFollowOriginFollowsBothPathChecksAndUnfollowLocks`、`TestInvitationOriginChecksOnlyLockedIssuerAndRestoresPreimage` | 真实 HTTPS 与 Mongo 事务。被拒目标仍返回原 403；来源拒绝时关注边、历史归档及邀请码数不变，锁字段回到原值。可信来源仍能创建邀请码、关注及取消关注。[关注与归档](../../../../backend/extensions/domains/community/relationships/internal/acceptance/origin_test.go) · [邀请码与锁](../../../../backend/extensions/domains/identity/invitations/internal/acceptance/origin_test.go) |

本地脱敏输出在 `backend/.cache/architecture-evidence/foundation-review/10/identity-policy-wire.txt` 和 `bcrypt-checks.txt`。08 冻结了公开错误投影，09 验证了高风险动作的事实归因，10 仅在显式部署策略下增设准入。统一验收仍按共同门禁执行。[错误投影](08-wire-failures.md) · [审计与回切](09-audit-policy.md) · [批次计划](../implementation.md)
