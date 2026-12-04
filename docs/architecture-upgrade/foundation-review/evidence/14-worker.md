# 批次 14 · 视频索引修复与人工处置

视频修复以 Mongo 主库的当前状态决定搜索可见性。已审核且仍存在的视频按 KVID 写入索引，待审、已归档或已消失的视频从索引移除。HTTP 的同步审核和删除继续走原事务及 ES 调用。后台发行可以在进程中断后接管，处理已经返回给客户端却未确认完成的外部效果，也覆盖仍在运行的旧 HTTP 进程没有登记的修改。[同步入口](../../../../backend/extensions/domains/video/videos/internal/publication/review.go) · [权威投影](../../../../backend/extensions/domains/video/videos/internal/publication/reconcile.go) · [实施门禁](../implementation.md)

## 运行与授权

| 入口 | 实际能力与数据访问 |
| --- | --- |
| `cmd/video-index-worker`，profile `videoindexworker` | 常驻。启动时检查真实索引写适配器启用，并准备台账。Mongo 账号需能读取视频与归档、在事务内获取并恢复视频行锁、写 `video-index-fences`，领取和更新 `video-index-repairs`，以及读写库存游标 `video-index-repair-inventory`。首次准备还需相应建集权限。可先由 DDL 账号按源码准备索引。ES 使用该业务索引的写入及按 KVID 清除权限。 |
| `cmd/video-index-ops`，profile `videoindexops` | 每次执行一次后退出。状态和人工清单仅查询台账及库存游标，可配独立只读 Mongo 账号；重放需更新人工记录，库存登记还需读视频、归档并更新台账及游标。该选集只装配配置源、Mongo 池和两个 videos 单元。 |

两个 profile 都从选定配置源获得实例参数。为各自进程提供已有 `MONGODB_URI`、`MONGODB_NAME`，只向 worker 注入本环境的索引连接及权限。若使用索引自动发现，按原适配器授予所需的只读元数据权限。固定索引使用已有 `ELASTICSEARCH_VIDEO_INDEX`。凭据沿既有进程配置注入，运维命令和报告均不需要打印 URI。[worker 选集](../../../../backend/extensions/catalog/videoindexworker/profile.json) · [运维选集](../../../../backend/extensions/catalog/videoindexops/profile.json) · [域绑定](../../../../backend/extensions/domains/video/videos/repair_worker.go)

下列技术默认只决定调度与重试节奏。部署方按本环境数据量、ES 写入预算、可接受的修复积压时长和排空窗口设置并测量其服务目标。[台账选项](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/repair_intents.go) · [worker 与运维选项](../../../../backend/extensions/domains/video/videos/internal/indexworker/settings.go)

| 配置键（共同前缀 `VIDEO_INDEX_REPAIR_`） | 默认 | 作用 |
| --- | --- | --- |
| `HOLD`、`LEASE` | 各 30s | 同步写后留给确认的等待窗口、单次领取租约。租约和领取时间以 Mongo primary 为准。 |
| `BACKOFF`、`MAX_BACKOFF`、`MAX_ATTEMPTS` | 1s、1m、8 次 | 失败后指数退避并封顶。耗尽预算转人工，进程退出后未完成的领取也受尝试预算约束。 |
| `POLL`、`ATTEMPT_TIMEOUT` | 1s、10s | 空闲或选取失败后的轮询、单次修复期限。每个 worker 同时处理一个 KVID。`ATTEMPT_TIMEOUT` 必须小于同实例台账的 `LEASE`；两个值都要给 Mongo/ES 留足时间。 |
| `INVENTORY_INTERVAL` | 1m | 每个运行实例在上一次库存页结束后经过该间隔再扫描一页，最多 64 条；处理繁忙时在两次修复之间检查是否到期。单个正在执行的修复、数据库响应时间和部署的 worker 数量影响实际巡检速度。 |
| `ACTION`、`ID` | `status`、空 | 运维动作取 `status`、`manual`、`replay`、`inventory`。`ID` 用于重放单条 KVID，或人工列表可选的排他性分页起点。 |

## 查积压、重放与旧版回切

在仓库根执行下列示例，进程凭据由对应的运维环境提供。PowerShell 会话内的 `ID` 是上一步受管运维命令实际返回的 KVID。[运维命令](../../../../backend/cmd/video-index-ops/main.go) · [报告及分页](../../../../backend/extensions/domains/video/videos/internal/indexworker/ops.go)

```powershell
$env:VIDEO_INDEX_REPAIR_ACTION = 'status'
Remove-Item Env:VIDEO_INDEX_REPAIR_ID -ErrorAction SilentlyContinue
.\backend\tools\go.ps1 run ./cmd/video-index-ops

$env:VIDEO_INDEX_REPAIR_ACTION = 'manual'
$page = .\backend\tools\go.ps1 run ./cmd/video-index-ops | ConvertFrom-Json
$page.manual.items
```

1. 核对退出状态及 `status.waiting/running/manual/clean`。积压量为前三项之和，`clean` 计数代表保留的代际记录。`oldestWaiting` 给出当前等待段的最早时间，退避重新入队会更新该时刻；结合连续采样与人工计数判断长期滞留。`status.inventory` 报下一来源、游标版本和上次成功写游标的 UTC 时刻 `advancedAt`。全新库仅查询，版本为 0。部署侧对 worker 进程退出、命令非零、人工数大于零、等待量持续增长，以及版本在预计间隔加操作预算后持续不前进分别配置告警。
2. 用 `manual` 找到具体任务。单页最多 32 项，仅返回 KVID、尝试数和固定原因分类。有 `nextAfter` 时把它作为 `VIDEO_INDEX_REPAIR_ID` 再执行 `manual`。当前原因包括 `upstream`、`timeout`、`canceled`、`database`、`uncertain`、`expired` 和 `unknown`。确认 Mongo 主库、ES 可写、相关权限和通道预算已恢复，再将 `ACTION` 设为 `replay`，`ID` 设为选中的 KVID，调用同一命令。只有仍在人工状态的任务返回 `replayed=true`；重复执行返回 `false`。该动作登记新代际并重置尝试数，真正的投影仍由受监管 worker 完成。[人工记录投影](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexrepair/manual.go)
3. 用 `status` 观察积压和游标，按原授权搜索接口对照 Mongo 当前可见性。若 Mongo 在运维动作中断连，命令可能输出 `failure=operation_failed` 并退出非零。若连接在宿主初始化阶段即失败，只会得到发行入口的安全诊断及非零退出。两种情况均表示未取得有效采样，不能把缺失报告解释为零积压。
4. 启用旧版 HTTP 或暂停 worker 时，先令新 worker 接收中断信号。Quiesce 停止领取、取消正在执行的调用，并在宿主给定期限内等待其退出。未确认工作保存在原库，仍在租约中的记录到期可以接管。恢复 worker 后观察当前积压，并以 `ACTION=inventory`、清空 `ID` 一次推进一页，直到看见 `page.cycleComplete=true`。并发 worker 也可推进同一检查点；`advanced=false` 表示本次没有取得游标更新。旧写入与巡检重叠时，继续保留后续巡检并复核业务可见性。[worker 入口](../../../../backend/cmd/video-index-worker/main.go) · [领取、停机与终态](../../../../backend/extensions/domains/video/videos/internal/indexworker/worker.go)

## 持久边界与验证

同步路径和 worker 统一使用“锁定视频或确认缺失 → 在同一事务获取该 KVID 的独立 fence → 核对领取或登记代际 → 按 Mongo 当前态投影”的顺序。只有事务成功提交才允许按领取 token、代际、尝试数和未过期租约确认完成。外部调用可能已经发生而完成 CAS 未命中时，重新登记检查；旧代无法清理新代。终端已应用、响应丢失或请求超时后，远端仍可能迟到改变可见性，下一轮库存按当前权威态再投影。恢复时间受下一次达到该 KVID 的巡检时刻约束。[台账与 fence](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/indexrepair/ledger.go) · [领取与退避](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexrepair/claim.go)

库存依次检查 `videos.videoId`、`removed-videos.videoId` 和台账的 clean 墓碑。每个来源首次读出本轮最高 KVID，以固定上界及排他游标分批推进。扫描期间出现的更高 KVID 自动留到下一轮。Mongo 合法整值 int32、int64、double 使用同一数值顺序，分数不会被截断登记。每页先持久登记、后更新版本游标；中断后从上次确认位置重读，waiting/running/manual 状态保持，两个实例竞争时只有一个可以推进同一版游标。若一页长期超时，`advancedAt` 会停滞，可按实测单页耗时增加 `ATTEMPT_TIMEOUT` 并同步检查租约，再执行单页库存复核。保留 clean 墓碑可覆盖源行与归档均已清退后的迟到写入；该表容量、归档周期和 ES 可再现的来源要一并纳入部署保留规划。[库存实现](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexworker/inventory.go)

专项以专用 MongoDB 副本集和真实宿主执行。9 个测试连续 3 轮通过，覆盖只读 status 对空库零建集、两个实例竞争同一检查点、部分页中断重启、32+3 行人工分页与历史原因去敏、已发布/待审/缺行投影、重试耗尽后从清单取 ID 重放且积压归零、过期领取接管、晚完成触发复核、旧写入与仅余墓碑时的周期修正。专项的投影端由测试控制，跨进程真实 HTTP、旧版回切及本地 ES 协议验证记录在当批总体证据。复跑须提供专用可写的 `DOKIDOKI_TEST_MONGODB_URI`，执行 `.\backend\tools\go.ps1 -C extensions/domains/video/videos test -count=3 -timeout=120s -v ./internal/indexworker`。本次原始输出位于 `backend/.cache/architecture-evidence/foundation-review/14/worker-tests.txt`。[生命周期专项](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/indexworker/worker_test.go) · [库存与操作专项](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/indexworker/inventory_test.go)
