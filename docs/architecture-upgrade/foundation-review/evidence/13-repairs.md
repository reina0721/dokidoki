# 批次 13 · 恢复后的序列巡检、修复与复核

只恢复业务文档会使后续取号遇到旧记录。已有账户注册从 `user` 序列递增；已存在但落后的评论计数器也会绕过创建时的归档检查。批次 13 的独立维护发行读取当前库，按领域声明比较高水位，并在显式执行 `apply` 时安全上调。全发行继续使用原有取号、事务、保留号和启动准备顺序。[原协议及集合](../../../distill-spec.md) · [批次 11 的原取号边界](11-mongo.md) · [维护发行选集](../../../../backend/extensions/catalog/datamaintain/profile.json)

## 三个真实贡献

| 修复 ID，版本均为 1 | 输入、有效范围与动作 |
|---|---|
| `accounts.uid` | 从 `user-auths.uid` 取得正整型最大值。比较 `sequence-values` 的 `_id="user"`。源库为空且计数器缺失时沿用正常注册的 upsert。支持 BSON int64 的完整正值范围，实测大于 JavaScript 安全上界的旧整数仍逐位保留。[账号声明](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/repair_maintenance.go) · [取号实现](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/account.go) |
| `videos.id` | 同时读取 `videos.videoId` 和 `removed-videos.videoId`，比较 `_id="video"`。空库需为原取号器预置 0。有效 KVID 的上限为 2⁵³−1，实际发号继续由视频域跳过 8 个保留号。维护命令不会领取号码。[视频声明](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/repair_maintenance.go) · [启动维护](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/indexes.go) · [视频取号](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/sequence.go) |
| `comments.floor` | 按 `videoId` 分组，从 `video-comments`、`removed-video-comments` 的 `commentIndex` 取得该视频历史最高楼层。当前领域将合法的正整型 KVID 转为 `KVID-<十进制视频号>`，按键独立比较。只有归档数据也能产生待修复项。已经领先、只剩旧计数器且形态合法时保留原值和 BSON 类型。非规范前缀内的键、越界数、缺字段及错误 BSON 类型都计入异常数。[评论声明](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/repair_maintenance.go) · [在线取楼层](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/floor.go) |

源整数接受 BSON int32、int64 和在相应用途范围内的整值 double。计数器初始值可为 0。小数、字符串、对象、NaN 等旧数据只报告聚合计数。某个声明在预检中发现错型时，其序列表不作修改，运维可按提示核对对应域的历史记录后重跑。不同声明的执行边界各自独立。输出只含静态声明 ID、版本、状态与数量。[声明契约](../../../../backend/contracts/infra/maintenance/repair.go) · [原生读取与校核](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/step.go)

## 执行步骤与结果口径

1. 在隔离维护进程指定数据库、`MONGO_MAINTENANCE_MODE=plan`，需要定向时指定 `MONGO_MAINTENANCE_REPAIR=accounts.uid` 等静态 ID。计划直接读取主库和原序列表，既不创建集合也不登记检查点。无额外模式配置时，命令的默认入口是只读索引检查 `inspect`。[命令设置](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/maintenance/run.go)
2. 核对计划的 `pending`、`invalid` 及影响域，确认使用维护身份后运行 `apply`。每个缺失或落后的计数器只从当前主库取值并上调。各步的写入和进度确认在同一快照事务中提交。运行中的旧服务仍可正常按原流程取号。任一键的领先值、未选域的计数器及业务源文档保持原值。[执行器](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/run.go) · [主读、快照及多数派提交](../../../../backend/extensions/system/mongo/internal/session/transaction.go)
3. 以只读身份运行 `verify`。每次都重新扫描存量数据，即使账本曾记为完成也能发现新恢复的旧行。`pending`、`invalid` 或执行失败都会使复核未通过；`clean` 表示本次逐步校核通过。计划、应用、复核分多次短事务读取；在维护期间绕过正常取号并并发导入早已检查的旧分组，需在导入结束后重新复核。原数据持续写入时，这项检查不能提供一次冻结全库的恢复点。[命令退出规则](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/maintenance/run.go)

| 字段/状态 | 运维解释 |
|---|---|
| `checked`、`pending`、`changed`、`invalid` | 分别计已比较的逻辑计数器、发现缺失或落后的计数器、实际完成的上调、预检命中的异常行。单视频可以有任意多条评论，但只比较该视频的一个楼层计数器。异常行计数和计数器数使用不同单位。|
| `clean`、`pending`、`applied`、`invalid` | 对应当前无需动作、有待上调、运行完成并已上调、发现需人工处理的旧数据。新发现的故障或不兼容的同版本声明会以固定失败类别退出；不会把 BSON 文档、原键、token、UUID 或连接字符串写进报告。|

## 检查点、接管与成本

- `maintenance-checkpoints._id` 为固定修复 ID。账本保存 `version`、声明摘要 `digest`、拥有者 `owner`、单调 `fence`、`leaseUntil`、`stage`、`cursor`、`pageAfter`、`status` 和计数。摘要覆盖有序源定义、用途上限、命名空间与空库策略。改变回调的业务含义须由贡献者提升版本；同一版本的声明字段变化、旧版降级都不能覆盖进度。[账本实现](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/ledger.go)
- 初检按源集合和原 `_id` 分页，每页最多取 128 项，只投影当前业务数值和主键。分页比较覆盖 BSON 的完整排序，避免跨页时漏掉另一种主键类型。页尾保存原生主键的 BSON 字节，新阶段会清除它。该字段只属于受限的数据库账本。评论的后续比对按数值分组续跑，每次事务最多写一个序列；它同时登记这一分组的进度。当源集合缺少可用的业务排序索引时，数据库可能执行扫描或排序，长分组的查询仍受数据库事务时限和调用上下文约束。可用 `inspect` 先核对该部署的索引。[分页与分组](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/step.go)
- 同一修复使用数据库服务器时间和一分钟租期，每步成功后续租。两个进程争领相同版本，只有一方取得新的 fence。任务遇取消会用至多两秒释放本次租约；崩溃时等待其自然过期。迟到进程即使已经为一个计数器发出 insert，账本的拥有者、版本、fence、进度和有效租约若不匹配，整个步骤回滚。已完成且现状仍正确时，再次 apply 只读核对。对于新增旧数据重新产生的偏差，会从头重建检查进度。[领取、提交与释放](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/ledger.go)
- 只读身份需能对贡献声明的源集合和 `sequence-values` 执行 find；`inspect` 另有索引诊断的权限需求。apply 还需要读取、插入、更新本域计数器和维护账本，并能在所用 Mongo 部署执行事务。空库建账本或计数器涉及集合创建能力，预建集合时可再缩小维护身份的建集合权限。本次专项用真实数据库 read 角色验证只读操作、拒绝受限 apply，完整命令用独立读写身份验证。在线服务无需装配或调用维护执行器。[发行隔离回归](../../../../backend/extensions/catalog/datamaintain/catalog_test.go) · [实际子进程与身份](../../../../backend/tests/compat/maintenance_command_test.go)

## 可重复的检查

真实 Mongo 专项连续三轮通过。较早测试发现同一轮争领中，驱动重试后的失败回调可能携带上一尝试的临时拥有者；失败返回清空该句柄后，实测每轮恰有一个成功、一个繁忙。以下断言使用隔离库和受测试进程控制的本地资源。[五项仓库测试](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/run_test.go)

| 可执行测试 | 验证内容 |
|---|---|
| `TestLegacySourcesReadOnlyPlanAndMonotonicRepairs` | plan/verify 无写命令、无账本。归档最大值、生效中的大 int64 UID、领先的整值 double 不被改型。重复 apply 无写；再导入历史高楼层能重新发现偏差。|
| `TestInvalidLegacyTypesAreReportedWithoutRepairOrSensitiveValues` | 九个异常覆盖源字段和计数器，三种模式都只报告汇总计数。没有泄露旧文本，也没有为原本有效的其他行写入前缀结果。|
| `TestFencesRejectLateWritesAndResumeNumericCursor` | 首次双实例并发领取、取消、模拟失联后接管、旧实例尝试插入时回滚、新进程自上个分组继续、同版本摘要冲突和版本降级拒绝。|
| `TestValidationResumesWithinMixedBSONPrimaryKeys` | 从 128 行页尾重启；后续文档主键跨过 string 到嵌套 BSON 文档或 ObjectID，仍能发现错误字段。|
| `TestRepairReaderNeedsOnlyReadPrivileges` | 全新、启用了认证的本地副本集上，数据库 read 身份运行 plan/verify 成功。对同库 apply 确实失败，序列与账本均没有记录。|

在仓库根设置 `DOKIDOKI_TEST_MONGODB_URI` 为专用可写副本集。权限用例需本地 `mongod`，可设置 `DOKIDOKI_TEST_MONGOD_EXE` 为受控可执行文件的路径。本次测试均执行，原始记录位于 `backend/.cache/architecture-evidence/foundation-review/13/repair-tests.txt`。

```powershell
.\backend\tools\go.ps1 test -v -count=3 ./extensions/system/mongomaintenance/internal/migrations
.\backend\tools\go.ps1 test -v -count=1 -run '^TestDataMaintenanceCommandUsesOnlySelectedDatabaseWork$' ./tests/compat
```

另以生成的 Windows 维护实物 `7dfeb3209d76400153ccb42b4840464511f0c61785c1f0dbaef270b75af3ed91` 对同一临时库运行完整命令。空库连续两次 apply/verify，恢复数据后再 plan/apply/verify/apply。三个真实声明分别恢复了大于 2⁵³ 的账号序列、归档视频号 1201、归档评论楼层 25。第四个已领先的 int32 楼层值保持原型，重跑变化数为 0。归档的 `13/repair_profile_test.go` 读取 `DOKI_MAINTENANCE_BINARY` 指向的实物，输出归入 `13/repair-profile.txt`。回切普通服务时保留已上调的序列和检查点；旧服务消费原集合与原字段，不需要撤回高水位。

