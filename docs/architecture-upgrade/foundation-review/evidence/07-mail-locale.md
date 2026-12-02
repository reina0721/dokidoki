# 批次 07　验证码邮件的语言选择和有效期文案

普通邮箱与绑定 2FA 邮箱共用请求级的语言选择，各自使用验证域已经生效的过期时间。默认保留九种语言的原始邮件。正文版本由选择发信能力的部署决定。

| 路径 | 已接入的行为 |
|---|---|
| HTTP → 发码用例 | 两个发码端点解码 JSON 后从 `clientLanguage` 生成 `maillocale.Choice`，随输入值传递。缺失、空值、未知和 `EN-us` 均选简中，`ii`、`en_US` 选英文，`in_ID` 选印尼语。Header 和用户资料不参与这个接口。非 HTTP 旧入口以同一函数解释原始语言串。[入口](../../../../backend/extensions/domains/identity/verification/internal/http/send.go) · [别名表](../../../../backend/extensions/domains/identity/verification/internal/maillocale/choice.go) |
| 用例 → 模板 → SMTP | 普通发码选择 Email.TTL，绑定账号发码选择 FactorEmail.TTL。模板和证明用途仍由不同字段决定。先渲染再预留，预留提交后投递一次。版本化文案由九份域内译文提供，平台只渲染参数，SMTP 只收成品。[编排](../../../../backend/extensions/domains/identity/verification/internal/email/send.go) · [资源](../../../../backend/extensions/domains/identity/verification/internal/mailcopy/embed.go) |
| 发行 → 邮件配置 | 只有 `domains.verification.mail` 声明 `VERIFICATION_MAIL_EXPIRY_COPY`。仅选择证明能力的发行无需读取该字段。full 共 17 个配置 owner、61 个不同字面键和 1 个 SMTP 后缀选择器。原 `Settings` 和独立 `RegisterMail` 均可继续使用。[配置和启动检查](../../../../backend/extensions/domains/identity/verification/mail_binding.go) · [选集门禁](../../../../backend/extensions/catalog/serverfull/catalog_test.go) |

## 部署选择与回切

缺省、空值及 `v1` 沿用固定的 30 分钟正文。若本次部署的普通或 2FA 有效期偏离 30 分钟，full 在启动时按受影响的用途各记一次固定告警，日志没有收件人、配置值、验证码或正文。非法版本在开始服务前报配置 owner 与字段。

`v2` 按用途显示精确时限。能用整数分钟或秒表达时使用相应单位，其余用毫秒。30 分钟仍走旧版字节。恢复 `v1` 并滚动重启即可恢复旧文案，保留原数据库中的验证码、签发代际与冷却。仓库示例使用兼容默认值，生产部署切换公开正文需另行批准。

## 阶段实测

定向检查使用两个真实 HTTPS 实例、专用 Mongo 副本集及捕获投递的邮件适配。17 次请求中成功 8 次、触发冷却 9 次，响应状态和公开字段逐项匹配。8 封邮件各自对应数据库的一次预约。普通邮箱的英文 75 毫秒和绑定邮箱的日文 125 毫秒仅改变相应期限短语。同库回切后，刚发过的验证码仍受冷却保护。其他覆盖包括请求头与正文冲突、别名与异常大小写、同一实例并发选择和独立宿主隔离。[HTTPS 门禁](../../../../backend/tests/arch/mail_locale_test.go) · [独立期望和投递核对](../../../../backend/tests/arch/testdata/maillocale/mail_test.go)

九语的分数、单复数、默认输出及坏资源已在模板测试中验证。单独检查了无邮件选集、不认识的版本只能得到一次安全启动错误，以及两种实际用途的日志。serverfull、minimal 的生成检查和源码/绑定/所有权守卫通过。Windows/amd64 候选 SHA-256 为 `411d8a600fb465fe70af2fcc6cd3229f075a401c971d34d48fb223ad193425ca`。定向记录在 `backend/.cache/architecture-evidence/foundation-review/07/` 的 http-mail-locale、verification-owner、verification-packages、languages、configuration-binding 和 architecture 文本中。[资源回归](../../../../backend/extensions/domains/identity/verification/internal/mailcopy/render_test.go) · [启动告警](../../../../backend/extensions/domains/identity/verification/mail_binding_test.go)
