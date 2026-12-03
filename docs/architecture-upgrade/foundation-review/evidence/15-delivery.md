# 批次 15 · 验证码投递与人工核查

普通邮件和账号绑定的二次验证邮件继续先校验输入、身份和限次，渲染原模板，再在原领域事务内预留验证码和计数。此事务新增一条随机 ID 的收据。预留或收据任一写入失败时事务回滚，SMTP 调用次数为零。收据没有邮箱、UUID、验证码、正文、供应商诊断文本或可逆的前镜像。前镜像只由正在执行该次发送的内存闭包持有。[预留和代际条件写](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/reserve.go) · [台账与持久字段](15-ledger.md)

| 观察到的事实 | 当前请求返回前的动作 | 后续核查 |
|---|---|---|
| 模板、随机码生成或预留以前失败 | 沿原路径返回，尚未提交预留，发件数为零。 | 没有投递收据。 |
| 发件调用返回错误 | SMTP 证据分为发送前失败、明确拒绝、结果未知。三种情况都先用本次原 CAS 和原时限尝试还原；记录是否成功、是否遇到后来的代际、或是否出错。 | 还原失败或供应商结果未知可查，后台不投递。缺少阶段证据的旧适配器返回错误时记为 unknown。 |
| SMTP 已确认 DATA | 回传原成功应答并完成当前收据。连接清理失败仍按原已投递语义处理。 | 原有效期、校验次数及冷却窗口生效。 |
| 预留提交后进程退出，或无法写入终态 | 保留最后持久事实。未记下最终结果的收据显示 reserved。 | 运维读取实际状态并确认自己查看的版本；确认不会伪造 SMTP 结果、核销挑战或触发另一封邮件。 |

进程仍存活期间的所有 SMTP 错误均沿用原还原语义，供应商接受与否单独记录。对同一地址并发发码，成功保留的旧前镜像、后发代际和当天计数均按原规则处理。切回早期二进制前先排空在途发送。持久收据与未知字段留存，旧实例发出的邮件没有本版收据。[原接口、故障及嵌入边界](15-sync.md) · [真实 STARTTLS 与 DATA/QUIT 回执](15-smtp.md)

## 运维发行

`cmd/mail-delivery-ops` 启动独立的 `maildeliveryops` 选集，接入 Mongo 池、实例时钟与验证域收据。只读账号仅需对该部署的 `verification-delivery-statements` 集合有 find，确认账号在同一集合另需 update。Mongo 角色粒度为集合，运维确认凭据交给受控命令执行。示例中截止时间是需查看的 UTC 时间点，应结合本部署 SMTP 时限和还原预算选择。[独立选集](../../../../backend/extensions/catalog/maildeliveryops/profile.json) · [配置和命令输出](../../../../backend/extensions/domains/identity/verification/internal/deliveryops/ops.go)

```powershell
$env:VERIFICATION_DELIVERY_ACTION = 'list'
$env:VERIFICATION_DELIVERY_BEFORE = (Get-Date).ToUniversalTime().ToString('o')
.\backend\tools\go.ps1 run ./cmd/mail-delivery-ops
```

每页最多 32 项。读取下一页时沿用报告中的 `before`，把 `nextAfter` 作为 `VERIFICATION_DELIVERY_ID`。确认一项时设置 `VERIFICATION_DELIVERY_ACTION=acknowledge`、该项的 `VERIFICATION_DELIVERY_ID` 和 `VERIFICATION_DELIVERY_REVISION`，保留相同截止时间。并发处理或迟到的真实结果令观察版本失效时返回 `changed_or_closed` 并以非零退出。下一次读取后再决定是否确认。运维命令不获得挑战集合或 SMTP 凭据。无获批的生产收据保留周期，当前持久表不自动过期；生产启用清理前须由部署方指定周期及权限。[游标与并发确认](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/statement/ops.go)

## 中断与回切

在独立 Linux 虚拟机中，真实候选通过 STARTTLS 与认证发送完整 DATA。一封邮件已到达本地 SMTP 对端，在对端确认之前终止本次测试实例。旧 Windows 发行使用同一数据库，经原 HTTPS 流程消费了这封邮件中的实际验证码。反向回切时，旧进程在收到 SMTP greeting 以前结束；已提交的旧格式挑战由新发行的同一验证流程成功消费。两个 Windows 发行的冷却及密码重置应答逐字节相同。受限运维身份确认未决收据后，挑战 BSON 与发送次数均未改变。证书只在隔离测试进程内建立信任。[进程中断与跨版实物](15-rollback.md)

## 可重复的验证

隔离副本集上创建对单个收据集合分别只有 find、find/update 权限的两个角色。两者均被拒绝读取验证码集合。用实际二进制从 35 条数据中按同一截止时间读出 32 条和 2 条，另 1 条保留给较晚的时间窗口。只读账号提交确认被拒绝，旧版本号和双重确认都退出非零。正确版本只确认一次；确认前后的真实挑战原始 BSON 逐字节一致。输出投影没有测试中附加的私有字段或连接凭据。[真实角色及命令测试](../../../../backend/tests/compat/mail_delivery_ops_test.go) · [发行依赖守卫](../../../../backend/extensions/catalog/maildeliveryops/catalog_test.go)
