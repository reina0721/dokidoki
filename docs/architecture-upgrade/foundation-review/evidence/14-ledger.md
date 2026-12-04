# 批次 14 · 视频索引修复工单与代际确认

`domains.videos.index-intents` 提供 `videos.index-intents@1`。审核/删除只有在原鉴权、视频检查和事务写入越过各自的失败分支后，才在 ES 副作用以前写入工单。工单保存 KVID、代际、状态、尝试数和有限原因类别，不保存认证信息、视频内容、ES 文档或上游错误正文。恢复程序每次重新读取 Mongo 的当前视频状态。[提供者与配置](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/repair_intents.go) · [域清单](../../../../backend/extensions/domains/video/videos/extension.json) · [原事务入口](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/moderation.go)

## 两个集合、两个提交点

| 集合 | 时序和作用 |
|---|---|
| `video-index-fences` | 在审核、删除与恢复使用的原 Mongo 事务中，按 KVID 的 `_id` 原子更新 revision。业务路径和 worker 始终遵循同一顺序：读取/锁定视频，再写这条 fence，最后依据持锁的真值调用 ES。没有在用视频时仍有同一个 fence 可供争用；已过时的事务快照发生写冲突后重新读取。 |
| `video-index-repairs` | `Intent` 在 ES 之前原子提高对应 KVID 的 generation 并记录 waiting。使用独立隐式 Mongo 会话、primary、majority 写确认，继承请求上下文的取消、截止时间和操作关联。外层视频事务回滚时，工单仍可恢复。初始 hold 防止刚创建的同步请求就被 worker 抢走。提交成功后按代确认。 |

两个集合使用普通持久化存储与现有副本集。完成后保留一个紧凑的 clean 行和该 KVID 的最高代际，避免删除再建从头取号，也使已移除视频仍可参与后续对账。没有 TTL 或自动删除工单的业务路径。`PrepareStorage` 对同名已有集合核对类型、capped、time-series、集合级失效配置和索引 TTL；发现可能自动逐出的定义即拒绝准备，保留原有数据与索引供管理员核查。[独立会话与存储准备](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/indexrepair/ledger.go)

## 领取、失败与迟到

| 操作 | 可核查的条件和结果 |
|---|---|
| `Intent / Confirm` | 经过授权的下一次在线操作可以提高代际。同步确认只匹配同代、waiting 且没有迟到副作用标记的记录。旧提交确认遇到新代、正在处理或需要重读的工单时不能清理。 |
| `Claim / Owns` | 按到期时间、KVID 排序领取一个 waiting 或租约已到期的 running 项。单次 Mongo 条件写同时分配新的租约令牌、递增 attempts。比较和到期时间取自 primary 的 `$$NOW`，两个 worker 无需时钟同步来判断所有权。调用 ES 以前在视频事务栅栏内，用独立会话核对代际、令牌、尝试数、状态和租约。 |
| `Finish / Fail` | 成功和故障都必须匹配有效租约，过期后的旧令牌即使尚无人接管也不能写回。故障按有上限的指数退避回到 waiting，次数耗尽转 manual。若进程每次在获得租约后退出，已耗尽的过期工单同样进入 manual。 |
| `Recheck` | 旧请求或旧 worker 的远端副作用已经发生、或确认顺序不明时，随时可申请重新核对。若最新一代仍在等待，不改变其代际和最早领取时间，标记必须由 worker 重读；后续同步确认不能抹掉该标记。正在执行的代际会被替换，已用尝试数保留；clean 会重新排队。manual 保持等待运维裁决。 |
| `Enroll / Replay` | 库存扫描只给缺工单或 clean 的 KVID 登记新一代，保留 waiting、running、manual。人工 replay 只接收 manual，按新一代重新开放有限预算。重放同一人工请求不会重复领取。 |
| `Stats / Manual` | status 可读取四类数量和最久 waiting 时间，人工列表按 KVID 递增取 32 条加 1 条续页提示。只返回 ID、尝试次数及固定原因；未知的历史原因由 Mongo 投影转换为 unknown，原文不会发送给运维客户端。 |

原因类别包括 upstream、timeout、canceled、database、uncertain、unknown，以及租约耗尽的 expired。只有运维状态查询汇总整张工单表。在线路径只操作当前视频的键，不扫描队列。[领取与重试](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexrepair/claim.go) · [人工处置页](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexrepair/manual.go) · [worker](../../../../backend/extensions/domains/video/videos/internal/indexworker/worker.go) · [库存扫描](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexworker/inventory.go)

ES 仍沿用公开的同步写入和按 KVID 删除协议。Mongo 的令牌无法撤回已经递交给外部服务的请求。旧进程、失联调用或失去响应后的远端执行可能造成暂时偏差；共享 fence、代际检查、迟到重查和反复覆盖活跃视频、归档及 clean 工单的库存扫描共同收敛。持续不可用或长期超过预算的 KVID 在人工队列保留，恢复可接受时限、报警阈值及重放权限由部署方确定。[可靠恢复的故障窗口](../data-execution.md)

## 配置与部署边界

| 配置键 | 内置技术默认 | 作用 |
|---|---:|---|
| `VIDEO_INDEX_REPAIR_HOLD` | 30s | 第一次同步写意图和迟到唤醒后的领取缓冲。 |
| `VIDEO_INDEX_REPAIR_LEASE` | 30s | worker 的单次所有权期限。实际尝试超时必须小于租约。 |
| `VIDEO_INDEX_REPAIR_BACKOFF` | 1s | 第一次已确认失败后的等待。 |
| `VIDEO_INDEX_REPAIR_MAX_BACKOFF` | 1m | 退避上界，必须不小于首次退避。 |
| `VIDEO_INDEX_REPAIR_MAX_ATTEMPTS` | 8 | 每个新工作周期转入人工处置前的尝试预算。 |

时长须为至少 1 ms 的整毫秒值。以上是可覆盖的技术默认值，部署应按 ES、Mongo 故障时延和可接受积压核定配置。[工单配置](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/repair_intents.go) · [worker 时间预算](../../../../backend/extensions/domains/video/videos/internal/indexworker/settings.go)

完整发行沿独立生命周期 `domains.videos.index-preparation` 检查所选索引写适配器的 `Enabled()`。未配置 ES 时跳过准备，原 12 项 `mongo.setup` 不变。启用 ES 时，两张表须已安全预建，或由获准账号在初始化时建立；准备在首个需要跨会话确认的事务前完成。部署须限制后续 DDL 权限，防止运行中改变已核验的保留条件。

在隔离认证副本集上，预建集合后，应用角色只具备该测试库的 listCollections，以及两张表的 listIndexes、find、insert、update。这个角色能完成准备、登记、领取和确认，直接创建索引得到 Mongo 错误 13。worker 会尝试建立 `(state, dueAt, _id)` 普通性能索引；被拒绝创建或同名定义冲突时条件领取仍正确，部署可用独立 DDL 角色提前建立、用实际执行计划核查成本。真实业务数据与库存游标所需的其他权限由各自操作另行授予。status 不需要领取和更新权限。[受限角色与存储回归](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/indexrepair/storage_test.go)

## 专用副本集门禁

- 真实 Mongo 命令事件验证视频 fence 写与意图写使用不同的 lsid，工单命令携带 majority 且没有加入外层事务。主动回滚后，未提交的 fence 行消失，工单保留且缓冲期内不可领取。[会话与回滚](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexrepair/ledger_test.go)
- 两个独立客户端同时领取同一 KVID，只有一个成功。实测超时前后确认、接管、新代、迟到重查、人工处置、重复 replay 以及 clean 工单再次入队。测试只在自己的临时库推进到期字段，避免依赖进程睡眠。[双实例竞争](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexrepair/ledger_test.go)
- 暂停一个已经持 fence 并写入意图、尚未提交新视频的事务，让 worker 先读到“缺视频”。共享事务 fence 使恢复先等待事务结局，再重读到已提交视频，最终使用正确的外部可见性。另以连续失联和有迟到信号的工作验证尝试预算不会被绕过。[未决事务与预算](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/indexrepair/fence_test.go)
- 受限角色、已有 TTL、capped 集合、无 ES 时无存储调用、受控配置字段、人工列表的分页与脱敏均有定向断言。[存储与分页](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/indexrepair/storage_test.go) · [配置与启动边界](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/repair_intents_test.go)

从仓库根运行，`DOKIDOKI_TEST_MONGODB_URI` 指向专用可写副本集，`DOKIDOKI_TEST_MONGOD_EXE` 或 PATH 提供认证实验使用的本机 mongod。

```powershell
.\backend\tools\go.ps1 -C extensions test -p 1 -v -count=2 -run 'Test(IntentSurvives|TwoClientsGeneration|MissingVideoWorker|UnacknowledgedLeases|RetentionAndPreprovisioned|ManualPage|DisabledIndex)' ./domains/video/videos/internal/indexrepair ./domains/video/videos
```

本机脱敏结果为 `backend/.cache/architecture-evidence/foundation-review/14/ledger-tests.txt`。
