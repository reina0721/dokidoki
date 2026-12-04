# 批次 15 · 验证码同步投递与 HTTP 兼容

普通邮箱和绑定邮箱 2FA 仍在邮件适配器返回后给出原响应。完整发行在同一 Mongo 事务写入挑战和一张投递记录。后者回答“本进程已得到什么投递结果、同步恢复做到了哪一步”。它仅含不透明代号、类别、时间及处理状态，不带验证码、邮箱、身份、业务用途、邮件正文或旧挑战副本。[同步用例](../../../../backend/extensions/domains/identity/verification/internal/email/send.go) · [预留事务](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/reserve.go) · [记录结构](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/statement/ledger.go)

## 原协议和装配

- `POST /user/sendGeneralEmailVerificationCode` 仍读正文中的目标邮箱、用途、语言和可选模板。绑定端点 `POST /user/sendGeneral2FAEmailVerificationCode` 依据已验证的会话取收件地址；响应多出 `isUsingOtherVerificationMethodOtherThanEmail`。两者的 HTTP 200、中文消息、三个限额布尔字段与所用 Cookie 保持原形。网页注册、修改邮箱和登录沿用这些接口。固定控制台工作树未找到这两条发码调用。历史 TS 控制器用于核实消费者协议；当前 Go 执行顺序由下述事务和测试界定。[路由与基线](../../../distill-spec.md) · [固定提交](../../../../.references/AGENTS.md) · [TS 控制器](../../../../.references/backend/src/controller/UserController.ts) · [网页发送组件](../../../../.references/web/components/Business/SendVerificationCode.vue) · [登录页面](../../../../.references/web/components/Login/LoginWindow.vue)
- `serverfull` 中 `domains.verification.mail` 通过 `BindReliableMail` 接到必需的 `verification.delivery-statements@1`。邮件单元在 Init 准备集合；证明服务没有新增运行依赖。直接调用 `RegisterMail`、`BindMail` 或 `BindMailWait` 的嵌入者仍走原预留和原 `SendVerification(...) error`。定向测试查询旧装配的集合清单，确认两种接口均用过以后仍没有投递记录集合。[清单](../../../../backend/extensions/domains/identity/verification/extension.json) · [邮件装配](../../../../backend/extensions/domains/identity/verification/mail_binding.go) · [原公开签名](../../../../backend/extensions/domains/identity/verification/extension.go) · [实际发行](../../../../backend/extensions/catalog/serverfull/profile.json)
- 会话、来源、预算、六位随机数和模板渲染仍先于事务。每次事务重试重新按本用途核对本地自然日计数、尝试上限、冷却与有效期。若获准才写挑战和投递记录，二者任何一笔失败均回滚；模板失败、冷却和事务失败均发送零封邮件。可靠入口遇到调用者已有未提交 Mongo 事务时沿“存储验证码失败”退出，防止发往 SMTP 的代码随后被外层回滚。两个产品 HTTP 入口均由自己完成预留事务。[计数](../../../../backend/extensions/domains/identity/verification/internal/email/limits.go) · [语言选择](../../../../backend/extensions/domains/identity/verification/internal/http/send.go) · [原子预留断言](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/delivery_test.go)

## 单次发送与崩溃窗口

邮件适配器可实现 `SendVerificationResult(context.Context,string,string,string)(string,error)`；选中此方法时只调用一次。原签名替代者返回 nil 即表示已接受，返回 error 则记为未明。适配器报告的未识别结果和错误详情不会成为持久字段。HTTP 继续以原 error 决定成功或补偿。[邮件调用](../../../../backend/extensions/domains/identity/verification/internal/email/delivery.go) · [原 mailer 约定](../../../../backend/extensions/domains/identity/verification/api/mailer.go) · [SMTP 判定](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/delivery/send.go)

| 收到的确定事实 | 投递记录 | 本次请求的行为 |
|---|---|---|
| 渲染失败，或预留事务被拒绝 | 没有新记录 | 沿“获取邮件模板失败”、原限额消息或“存储验证码失败”返回，未进入 SMTP。 |
| 预留已提交，SMTP 尚未返回 | `reserved / pending` | 当前挑战已经占用其原配额和有效期。进程此时退出，留下可查记录。 |
| 消息提交前失败 `pre_send`，或 SMTP 明确拒绝 `rejected` | 记录该分类以及 `restored`、`superseded` 或 `failed` | 按原规则尝试一次恢复。CAS 命中或已被新代替换，均返回“邮件发送失败”；恢复存储报错时返回“邮件发送和状态恢复失败”。 |
| DATA 得到接受确认 `accepted` | `accepted / none` | 保留挑战，返回原“成功”。此确认指 SMTP 中继已接受，邮箱最终到达不在本协议的可观察范围内。 |
| 已交出邮件正文，最终确认丢失 `unknown`；仅旧接口返回 error | `unknown` 加实际恢复结果，保留待核查状态 | 与原 sender 一样尝试一次恢复并返回原错误分支。即使 CAS 已恢复，SMTP 是否接受依旧未明。 |

恢复沿用原独立五秒预算，保留请求关联与脱离客户端取消的行为。原 CAS 检查拥有者、创建毫秒、验证码、未使用及尝试数。可靠写方另加不透明 `deliveryGeneration`。首次挑战命中则删除，已有挑战命中则从内存还原原始 BSON。若稍后的请求已取得新代、挑战已消费或尝试数变动，恢复不会覆写新状态。原始 BSON 仅在本次活进程内保留。[恢复写操作](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/challenge/restore.go) · [同代与前镜像测试](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/delivery_test.go) · [取消后原字段字节比对](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/email/compensation_test.go)

活进程先完成同步恢复，再以另一个有界预算记录投递和恢复两个事实。成功投递只记接受。若最后这次记录未写成，客户端仍获得既有投递或恢复结果。若进程死在 relay 接受与入账之间、收到拒绝与恢复之间、或恢复完成与入账之间，持久可见状态都可能是 `reserved / pending`。记录本身无法区分这三种情况。运维复核只能依据可验证事实处理待核查条目；没有自动发信、自动重置配额或重建旧验证码的路径。[状态转换](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/statement/ledger.go) · [运维动作](../../../../backend/extensions/domains/identity/verification/internal/deliveryops/ops.go)

## 实测覆盖与复跑

| 测试 | 本批观察 |
|---|---|
| `TestDeliveryStatementsPreserveBothMailRoutes` | 对旧与可靠装配的两个真实 HTTP handler 分别注入发送前失败、明确拒绝、结果不明、接受四种结局。逐字比对 JSON，实查数据库中普通与 2FA 的挑战、计数、投递及恢复状态；每个经准入且有结果的请求只有一次发件调用。未知模板及冷却均没有新记录。 |
| `TestDeliveryStatementOldSenderCannotUndoNewGeneration` | 挂起旧式 Mailer 的第一次发送，取消其请求。另一次向同一邮箱发码成功后，前一调用才返回 error。数据库各有一条 `accepted/none` 和 `unknown/superseded`，后一次的六位码和发送计数 2 都保留。 |
| `TestTwoLiveMailFailuresRestoreSecondReservationsBeforeImage` | 旧和可靠装配均在 A 已发起、B 过冷却预留后，依次让 A、B 返回 error。A 的同步恢复遇 B 失配；B 的同步恢复命中并还原 B 预留前持有的 A。A 保留原始签发毫秒、发送数 1、已尝试 0；测试时距原签发两分钟，仍处于原 30 分钟有效期，可通过原 proof 使用一次，重复使用被拒。总共调用两次 SMTP。只有各活请求内存持有的原前镜像能走这条路径；运维核查和崩溃后的人工确认均没有挑战写入能力。 |
| `TestDeliveryStatementReservationFailureDoesNotSend`、`TestReliableMailRejectsUncommittedCallerTransaction` | 对投递记录插入配置 Mongo 验证失败，及从实际活动事务发起调用。两种用途均返回原存储失败响应，挑战数、记录数和 SMTP 次数均为零。 |
| `TestStatementWriteFailurePreservesLiveReturnAndCompensation`、`TestDeliveryAndRestorationFailureRetainDistinctWireMessage` | 通过 Mongo validator 分别阻止最终状态写入与旧 BSON 替换。前者保留实际 SMTP 成败及原挑战结果，留下两条开放记录。后者确实得到“邮件发送和状态恢复失败”，当前挑战仍在，账本为 `rejected/failed` 待核查。 |
| `TestUnrecognizedSenderStageBecomesUnknown`、`TestSMTPResultUsesSingleAuthenticatedDataExchange` | 非枚举结果只进入 `unknown`。独立 SMTP 专项用本地 STARTTLS/AUTH 中继覆盖 RCPT/DATA 拒绝、最终确认丢失/超期，以及接受后 QUIT 断开，核对每次 DATA 数量和既有 error。 |
| `TestGeneratedMailLocalePolicy`、`TestTemplateCapabilityUsesOnlyItsInitializedScope` | 已生成的 full 发行注入旧签名邮件适配器，两个实例分别走普通及 2FA，语言、各自有效期和 v1 回切继续按原邮件金样工作。作用域专项逐项比对九语八场景共 72 组主题与 HTML。 |

[HTTP 与真实 Mongo 专项](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/reliable_mail_test.go) · [SMTP 协议专项](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/acceptance/result_test.go) · [全发行邮件语言外圈](../../../../backend/tests/arch/mail_locale_test.go) · [72 组原邮件金样](../../../../backend/extensions/domains/identity/verification/extension_test.go)

从仓库根运行，环境变量 `DOKIDOKI_TEST_MONGODB_URI` 指向专用可写副本集。此次两条命令退出码均为 0，输出在 `backend/.cache/architecture-evidence/foundation-review/15/sync-domain.txt` 和 `sync-wire.txt`。

```powershell
.\backend\tools\go.ps1 -C extensions/domains/identity/verification test -count=1 -v ./...
.\backend\tools\go.ps1 test -count=1 -v -run '^TestGeneratedMailLocalePolicy$' ./tests/arch
```

14 版读取同库挑战时依旧使用旧字段，对 15 的新代号没有写入约定。跨实物回切先结束仍在接收请求的发行、保留当前挑战与账本，再启用目标发行。两个可靠 15 实例之间按新代核对；冻结的 14 写方若与活跃的 15 同时覆写同一地址，且创建毫秒、六位码、计数及使用状态恰好相同，仅靠 14 旧字段无法区分两次写入。相关部署时序须与实物回切记录一起阅读。

