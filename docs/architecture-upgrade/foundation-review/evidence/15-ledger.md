# 批次 15 · 验证邮件的逐代投递事实

普通邮箱和绑定邮箱的发送各沿原事务扣减本次可用额度。可靠发行在**同一个事务、同一个数据库**插入一条投递收据。SMTP 调用仍发生在提交之后。数据库可以证明预留已经提交，供应商最终是否收到邮件要等发送端给出证据；两者之间进程退出，会留下可查的未决行。[原接口与额度](../../../distill-spec.md#user--2fa) · [预留事务](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/reserve.go) · [发送顺序](../../../../backend/extensions/domains/identity/verification/internal/email/delivery.go)

## 数据与代际

- 既有两个挑战集合继续持有地址或用户标识、六位码、签发毫秒、尝试计数和使用状态。可靠发送为本次挑战增加 `deliveryGeneration`。值为新 BSON ObjectID，同一次事务回调重试复用该值。既有用途校验、核销、唯一索引均沿用原字段。若调用者已有未提交 Mongo 事务，可靠入口在扣额和发信前返回原存储失败分支，避免向外部交付仍可能回滚的验证码。[挑战预留](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/reserve.go) · [核销](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/challenge/consume.go) · [原索引](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/store/indexes.go)
- 新集合 `verification-delivery-statements` 每代一行。初始字段只有 `_id`、`kind`、`reservedAt`、`outcome`、`restoration`、`open`、`revision`。类型只区分 `general` 和 `factor`。收据缺少发送所需的邮箱、验证码、模板、正文或任意请求标识。异步接手的进程仅凭收据无法发送或还原验证码。收据 ID 可供受权人员查一代，权限由实际 Mongo 身份控制。[收据写入](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/statement/ledger.go)
- 当前请求继续只在内存闭包保留原始 BSON。发送失败时，原本不存在的挑战按代删除，原有挑战按代替换回原 BSON。原裁决所需的 owner、签发时间、验证码、未使用、尝试次数均须匹配；可靠路径还匹配新代号。一次已得到数据库确定答复的 CAS 会释放内存前镜像，重入返回上次结果。未确认写入时，只有仍持有该闭包的请求有条件重试。终端与重启后的进程均无该闭包。[补偿](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/challenge/restore.go) · [内存收据](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/store/delivery.go)

## 如何解释一行

| 已有证据 | outcome | restoration | 运维处置 |
|---|---|---|---|
| 扣额提交后尚未记录最终结果，含发送中、崩溃、发送后最终记账失败 | reserved | pending | 达到指定年龄可见；不能据此判断是否投递或退款 |
| SMTP 已确认接受正文 | accepted | none | 关闭；之后的 QUIT 错误不推翻接受事实 |
| 发送前失败或供应商明确拒绝；原请求的还原获确认 | pre_send / rejected | restored / superseded | 关闭。superseded 表示原 CAS 未匹配，可由新代、已尝试、已使用或行消失造成 |
| 发送前失败或明确拒绝；还原返回错误 | pre_send / rejected | failed | 保留待查；原挑战状态可能无法判定 |
| 上游结果未知，含旧式发件替身返回任意错误 | unknown | restored / superseded / failed | 三种均待查；还原成功不能证明供应商没有收件 |

原请求先用独立于客户端取消的五秒预算执行旧还原，然后才写入上游结果和还原结果。后两项作为一次更新落盘。写入失败会保留较保守的已知状态，成功与业务原有错误响应仍取决于 SMTP 和还原。数据库通过固定枚举记录结果，原始错误文字始终留在边界之外。[发送结果](../../../../backend/extensions/domains/identity/verification/internal/email/delivery.go) · [台账状态机](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/statement/ledger.go)

## 只读清单与人工确认

`Pending` 使用 `open=true` 和指定的 `reservedAt` 截止点，只取确认需要的六个字段，校验固定枚举。顺序为 `reservedAt, _id`，一次最多 33 行，第 33 行用于提示下一页。上一页第 32 行的不可变时间和 ID 构成游标，即使该行已被另一位操作人确认，下一页仍能继续。集合变动期间，一次分页不是历史快照，应定期从第一页重新巡检新近重新打开的早期收据。[有限投影](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/statement/ops.go)

人工确认同时匹配代、阅读到的版本、仍待查与原截止日期。成功更新 `reviewedAt`、`reviewedRevision`、`open` 和 `revision`，保留既有投递及还原字段。原请求随后得到的新实证仍可写入，更晚的未知结果会重新打开该行。重复呈报同一最终事实不会重新打开已确认的版本。权限建议由部署方分开授予本集合的 `find` 与 `update`，核销验证码、补发邮件均没有相应的命令入口。MongoDB 原生 `update` 是集合级权限，若允许操作员直接使用该身份连接数据库，数据库不会代为限制其只能写确认字段，应把确认身份交给受控命令。[人工确认](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/statement/ops.go) · [命令绑定](../../../../backend/extensions/domains/identity/verification/delivery_ops.go)

## 上线与回切前提

可靠 mail 单元启动后检查普通、非 capped、无过期策略、简单排序规则的集合与完整的 `{open:1,reservedAt:1,_id:1}` 索引。完整的同形自定义名索引可直接复用。首次部署需要建集合、建索引权限，也可由发布角色预建；在线初始化需能执行指定集合的元数据与索引检查。正常原子预留需要挑战集合的原读写及新表的插入权限，记账需要更新权限，重复终态复核需对新表查询。独立运维选集不会调用 Prepare。任何现有 TTL 均导致可靠发送的初始化明确失败，当前没有经批准的生产保留期限。部署方需评估每次成功预留增加一行形成的长期存储成本，再另行批准清理规则。[集合准备](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/statement/prepare.go) · [注册](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/delivery_statements.go) · [可靠发行绑定](../../../../backend/extensions/domains/identity/verification/mail_binding.go)

回切到兼容绑定可停止新增收据，原有未决行仍可用独立工具查看。当前兼容发送遇到可靠路径写过的挑战，会在新预留时撤下旧代号。更早的未升级二进制只认识原 CAS 字段，同毫秒、同验证码、相同使用状态与校验次数的双写无法借代号区分。混合版本切换应先排空旧进程的在途发送，再让另一版承接发码，不使用台账重播请求。[兼容与可靠两条入口](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/reserve.go) · [同毫秒回归](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/delivery_test.go)

## 专用副本集实测

通过仓库的 Go 入口运行下列命令，`DOKIDOKI_TEST_MONGODB_URI` 使用隔离的可写副本集。两包连续两轮通过。每个测试建独立数据库并在退出时清理。原始去值结果在 `backend/.cache/architecture-evidence/foundation-review/15/ledger-tests.txt`。

```powershell
.\backend\tools\go.ps1 -C extensions test -p 1 -count=2 -v ./domains/identity/verification/internal/challenge ./domains/identity/verification/internal/statement
```

| 场景 | 实测结果 |
|---|---|
| 普通与绑定邮件事务 | 提交前独立读双集合均为零；回滚均为零；先回滚后重入只提交一份挑战与一份收据；配额拒绝和嵌套未提交事务均无可发送收据。初始文档精确七个字段，字段值未出现测试邮箱、目的、actor 或六位码。[两类事务](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/delivery_test.go) |
| 原 CAS、ABA 与回切 | 已取消的还原未假报成功，同一存活请求重试恢复完整旧 BSON。固定同毫秒、同码、同尝试计数下旧代不能还原新代；挑战已尝试或已消费也不会被还原。已完成的旧 CAS 再次被调用不会改写已回切的代。[还原与核销](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/delivery_test.go) |
| 遗留未决与迟到结果 | 新建独立台账实例可读原未决；八个并发操作员确认同一版本仅一胜。迟到 unknown + restored 重新进入清单，旧版本无法确认；第二次确认留存事实，重复报告不再开启。失败还原随后得到确定 CAS 结果也可收束。[重启与人工处理](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/statement/ledger_test.go) |
| 分页、授权保留边界 | 45 条达到截止时间、1 条过新，页一取 32+1，确认游标本身后页二仍取得余下 13 条，无重复或遗漏。异常枚举只能返回固定数据错误。完整自定义索引名保持，额外 TTL 在初始化时被拒。[索引与有限查询](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/statement/ledger_test.go) |
