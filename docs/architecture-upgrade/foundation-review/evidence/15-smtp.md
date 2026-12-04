# 批次 15 · 单次 SMTP 投递的可证结果

验证码服务在模板渲染和预留提交后同步调用一次 `mail.delivery@1`。SMTP 继续使用 mandatory STARTTLS、原 TLS 校验、加密通道中的 AUTH PLAIN、原 MIME 生成器及一次 `DialAndSendWithContext`。新增可选的 `SendVerificationResult` 从这次调用返回分类及原错误；既有 `SendVerification` 委托同一实现并保留原错误对象。邮件发送器的注册方式、配置、通道预算和观测标签均沿用现有机制。[发送入口](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/extension.go) · [连接设置](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/client/connect.go) · [域调用路径](../../../../backend/extensions/domains/identity/verification/internal/email/delivery.go)

| 实际证据 | 结果 | 旧调用的行为 |
| --- | --- | --- |
| 本地配置不完整、收发地址或主题正文无效、通道拒绝、拨号或 TLS 握手失败；未开始提交正文且服务器未给出可证的否定回执 | `pre_send` | 返回原错误。业务译文或模板自身失败发生在预留前，发件器调用次数为零。 |
| 有真实 SMTP 4xx 或 5xx 否定答复，例如拒绝问候、AUTH、RCPT、DATA 命令，或完整收完 DATA 后明确返回 451 或 554 | `rejected` | 返回原错误，临时错误也只发这一次。 |
| 当前消息 `Msg.IsDelivered()` 为真，go-mail 已在关闭 DATA writer 时读到预期的 250 | `accepted` | 返回 nil。随后 QUIT 断线或预算到期仍为成功。证据只覆盖本跳 SMTP 服务器接受，最终邮箱是否收到要由邮件系统另行确认。 |
| 正文可能已提交，但 DATA 最终确认丢失、超时、回复格式异常，或 SDK 阶段不足以证明明确接受或拒绝 | `unknown` | 保留原错误和活进程原有补偿分支；运维不能从错误信息、超时或消息 ID 推断远端结果。 |

实现只读取单条消息的 `SendError.Reason`、库公开的数值 `ErrorCode()`、握手错误链中的标准 `textproto.Error.Code` 和 `IsDelivered()`。DATA 的结果与随后的 QUIT 错误独立判定。所选 go-mail v0.8.2 在 `sendSingleMsg` 中先调用 `DataCloser.Close` 读取 250，后设置消息的 delivered 标记；换库或升级时应复验这个顺序。调用者从未提供分类的旧替代实现收到非 nil 错误时，只能登记 `unknown`。[依赖版本](../../../../backend/go.mod) · [分类实现](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/delivery/send.go) · [对照 D18](../data-execution.md)

SMTP 端继续只记录 `smtp.send/send` 的 ok、error、timeout、canceled 及耗时。消息、验证码、收发地址、AUTH 内容、供应商回执文本和错误字符串均不进入该分类输出。域的持久声明只接收固定结果，后续人工确认或查询没有发信端口。[观测专项](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/acceptance/observation_test.go) · [业务发送边界](../../../../backend/extensions/domains/identity/verification/internal/email/send.go)

在回环地址启动真实 TCP 服务器，使用测试证书协商 STARTTLS、校验 AUTH 并读到实际 MIME 正文。其中 11 个加密会话分支逐一检查认证次数、收到完整正文的次数、通道/观测结果和监听端没有第二次连接。服务器读完正文但未确认时制造断线、超时和畸形回复；已给出 250 后再制造 QUIT 断线和超时。另有 3 个问候分支、发件前本地校验与原错误身份、认证轮换、实例隔离和旧接口测试。6 个包连续 3 轮通过，未连接真实邮箱服务。复跑命令为 `.\backend\tools\go.ps1 -C extensions/integrations/smtp test -count=3 -timeout=100s -v ./...`，输出存于 `backend/.cache/architecture-evidence/foundation-review/15/smtp-tests.txt`。[结果专项](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/acceptance/result_test.go) · [原协议金样](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/acceptance/starttls_test.go)
