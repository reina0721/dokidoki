# 连接预算、背压、对象分配与互动写入

[审阅总览](README.md) · [热读](hot-reads.md) · [实时与租约](realtime.md) · [实施门禁](gates.md)

## 已经由谁限制并发

| 机制与源码 | 裁决 | 运行边界与代价 |
|---|---|---|
| [Mongo 池](../../../backend/extensions/system/mongo/internal/pool/client.go)及[发布与回收](../../../backend/extensions/system/mongo/internal/pool/state.go) | 保持现状 | 每个所选进程有自己的 client，配置缺省最大 100、最小 0、空闲 90 秒。驱动池按拓扑节点工作；另计监控连接。连接后先登记 Defer，再 ping 主节点、执行 setup、发布。多个 HTTP/索引/维护进程的连接上限须合算，不可把 100 当作全站容量。默认读偏好 SecondaryPreferred，身份等路径另选主库。 |
| [出站 HTTP](../../../backend/extensions/system/outboundhttp/internal/pool/client.go)、[同源客户端](../../../backend/contracts/transport/httpclient.go)、[ES](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/extension.go)、[机密读取](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/awssecrets/internal/client/get_value.go)、[SMTP](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/delivery/send.go) | 增量补齐 | 克隆默认 Transport 并独占其空闲连接回收；图片、流、搜索和 SDK 借用传输。它们会有独立协议客户端，SMTP 有自身投递连接与 DATA 确认边界。显式调优 MaxIdleConns、每 host 空闲/总连接与 dial/响应头预算，需用慢上游与正常上游混合验证。缓存和通用对象存储的池等到真实适配上线再托管。 |
| [逻辑出站舱壁](../../../backend/extensions/system/dependency/internal/channel/gate.go)及[五类配置](../../../backend/extensions/system/dependency/extension.go) | 局部重构 | 非阻塞槽、一次性 finish、超时 cause、连续失败断路与半开探测均已实现；零预算时不强制限制。现在 system 预先知道五类适配名，向中立逻辑通道迁移并保留部署配置兼容。分开关键签发与可延迟库存/清理流量，复用现有 gate；申请覆盖一次逻辑操作含重试，释放在真实结束之后。[依赖裁决](boundaries.md) |
| [入口桶](../../../backend/extensions/platform/webpolicy/internal/ingress/budget.go)、[来源与预算配置](../../../backend/extensions/platform/webpolicy/internal/ingress/settings.go)、[bcrypt](../../../backend/extensions/domains/identity/accounts/internal/credentials/work.go) | 保持现状 | 4 类速率/在途预算，类内按 peer 与已证主体共用有限条目，满表走 overflow 桶；来源策略还管其他类。观察模式允许超额，默认没有站点级硬并发上限。bcrypt 单独在执行者持槽，先预留再消耗一次性证明。观测限流、连接池、CPU 在途数应分别计量。 |
| [本地总线](../../../backend/kernel/bus/topic.go)、[派送](../../../backend/kernel/bus/dispatch.go)、[索引 worker](../../../backend/extensions/domains/video/videos/internal/indexworker/worker.go) | 保持现状 | 每订阅有容量、worker 数与阻塞/拒绝策略；调用者等待空间受 ctx 约束。索引进程按领取循环和 attempt timeout 顺序修复。一个队列不等于每一种负载都有隔离；内核任务监督也不等于请求工作池。先在实际 loader/写缓冲/领域任务里固定工作者数。 |
| [审计落账](../../../backend/extensions/system/auditstore/internal/ledger/store.go)、[观测 reporter](../../../backend/extensions/system/observability/internal/tracing/reporter.go) | 保持现状 | 审计有 32 个 admission 槽、独占 journal 和重放；追踪队列 256，批次 32、250 ms 刷出，超载可丢并计数。安全事实、可采样 span 与互动账务使用不同确认语义；把它们合成“万能队列”会丢失这种保证。 |
| [资料全量轮换](../../../backend/extensions/domains/identity/profiles/internal/http/rotation.go)、[一次恢复](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/challenge/restore.go)、探针与索引发现 | 保持现状 | 前者本地大小 1 的串行槽，后者让同一收据的恢复只结算一次。探针及索引名发现已有合并。实例边界之外的互斥、可接管的业务任务需使用持久代际。[热读底账](hot-reads.md) |
| [监听参数](../../../backend/extensions/system/http/internal/listener/server.go)、[排空](../../../backend/extensions/system/http/internal/listener/drain.go)、[读写编解码](../../../backend/extensions/platform/webpolicy/internal/codec/decode.go) | 增量补齐 | 入站有 64 KiB header、5 秒读头、15 秒读、25 秒写、75 秒空闲；JSON 入口对 body 设 1 MiB。慢读、大响应、连接数与并发编码的总占用仍需混压。为昂贵读建独立并发预算，排队者也要有限；硬拒绝必须有路由原有失败映射及部署批准。 |

连接预算先由部署可用上限减去管理保留、监控连接与非 API 进程需求，再按最坏拓扑和副本数分配给每个进程；慢上游独占槽和等待上限应低于进程可用连接/FD 与内存预算。闭包内的所有借用者排空后由单一 owner 关闭。连接用尽时比较 checkout 等待、超时率、上游工作完成率与请求排队；盲目增大池会把拥堵推给数据库。

## 编码、字节复用与工作池

**局部重构。** 评论列表、弹幕和视频行使用多层 map，详情还要原地加个人字段。先在一个真实高分配读模型中换为窄类型/只读快照，对原来 map 的键序、HTML 转义、缺项和换行进行原始正文比对。既有 `json.Encoder` 先准备整个文档再写，favorites 后段 NaN 时可留下 200 和空正文。整段改流式输出会让前半份成功数据泄露到原来原子失败的路径。[输出](../../../backend/extensions/platform/webpolicy/internal/codec/write.go) · [晚失败夹具](../../../backend/tests/compat/read_capacity_test.go)

同一负载测 allocs/op、B/op、存活堆、GC CPU、RSS 与 p99。若现有编码器已复用缓冲，再包一层 `bytes.Buffer` 会产生整份复制。仅在分配剖析指向可重用 scratch 时，在 codec 私有实现对小字节块分级；归还前清理引用、去除机密、丢弃超限容量。需要硬内存界限时用有容量的 free list 和在途信号量；`sync.Pool` 可被 GC 清空，也不能给出硬字节上限。绝不池化跨请求可变 map、带 token 的 DTO 或整份视频字节。实时广播若出现，只对同一可见组编码一次；发送完成或断开后释放最后一个引用。[媒体字节路径](media.md)

**增量补齐。** 热读 loader 和合并写分别用固定数量 worker、有限队列及每项 deadline。进入队列先检查请求与租期，到队首再检查，记录入队/拒绝/取消/等待/在途。按任务类别隔离，拒绝时不得新开 goroutine 绕过容量。关闭顺序为停止入队、结束已接工作、supervisor 收到退出、释放依赖；超期保留未决事实供核验。基于 host 的 Start/Quiesce 给需要后台工作的单元托管；同步 bcrypt 和共享 Transport 无需为了“工作池”再包任务。出现第二个语义相同消费者后再抽公共调度机制。[监督](../../../backend/kernel/host/supervisor.go) · [逆序与 retained 状态](../../../backend/kernel/host/drain.go)

**全量列表的单请求峰值。** 收藏和历史的读接口产出完整数组。Mongo 的 AggregateRows 用 cursor.All 聚集行，编码器随后准备完整 JSON，只给缓冲池设上限仍无法约束一次请求的峰值。批次 7 先限制并发编码并保留旧 wire；若单个实际列表就超过内存预算，单独试验“游标逐行 → 有界内存块，溢出到受配额的私有临时文件 → 完成编码后提交响应”。游标和文件均有单一关闭者，取消即清理；某行解码或编码失败时丢弃尚未交付的字节，走该路由原失败分支。临时文件可能含个人数据，须验证权限、生命周期、独立磁盘预算及磁盘写满的行为。以 128、512、1,024 和更大返回行数核对相同正文摘要与 RSS 曲线。分页可供新客户端选用；旧入口自动截行会改变返回结果。[收藏读口](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/internal/store/folders.go) · [Mongo 行物化](../../../backend/extensions/system/mongo/internal/bson/registry.go) · [增长与晚失败测试](../../../backend/tests/compat/read_capacity_test.go)

## 哪些写能合并

| 路径与锁 | 裁决 | 当批动作与不得丢失的行为 |
|---|---|---|
| 视频详情 GET → RecordWatch / RecordHistory | 增量补齐 | 前者按 UUID、UID、视频和本地日界去重，时间上下界当前含下一天零点；后者更新最后时间且不给 anchor 赋值。实际观看路径没有对 videos.watchedCount 逐次递增的代码，不能凭此设计异步 +1。先对同一键同一有效日的重叠 RecordWatch 做确认后返回的合并，保留原时间、自然键和已有旧行。两项仍按原顺序执行与独立降级。[副作用调用者](../../../backend/extensions/domains/video/videos/internal/read/detail.go) · [仓储](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/internal/store/watch.go) |
| POST /history/merge → save，返回更新后的文档 | 保持现状 | 显式 anchor 与未提供 anchor、老文档字段、当前响应、读后可见性均有语义。进度可回退，不能用最大播放位置合并。只读型触碰与显式更新相碰时按原存储顺序执行。若将来接受持久入队的异步进度，另起有序版本的写契约。[合并更新](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/internal/store/upsert.go) |
| 视频投票 → 账号写锁 → 对立票撤销、旧 UID 票归并、同步计数 | 保持现状 | 同主体跨操作争用 user-auths 行，锁还负责与 token 轮换冲突。重投要保留原投票时间，存在与不存在的撤销、精确返回 count 都有区别。先量化 owner 冲突和计数扫描。用 RAM +1/-1 会漏掉互斥与撤权；后续需在一笔事务内维护可靠投票事实及分片计数，再对旧行回填比对。[票据](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/votes/internal/persistence/change.go) · [会话栅栏](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/session_lock.go) |
| 评论投票 → 同一条评论上的 voteRevision → 重新汇总 | 局部重构 | 热点是同评论，不同于视频投票的主体热点。先压 1 个热评论/多评论，分开冲突重试与 count 时间。现存异常票与历史大小写 ID 兼容后，方可试“事务内凭实际状态转换更新计数”，保留离线重算、撤销和删除竞态。若不能证明同一终态，保留原写。[修订](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/vote_revision.go) |
| 顺序分配与楼层 | 局部重构 | 按逻辑序列分开争用，不是全站一行。视频跳保留号且在 JS 安全整数内，评论用 KVID-视频号并从活表和删除表恢复楼层，标签/收藏还看存量高水位。先移走透传更新表达式的 API；在首个受限序列量化事务重试。号段分配会产生空洞、改变顺序与回滚语义，需业务签字，不能直接上全域雪花 ID。[视频](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/sequence.go) · [楼层](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/floor.go) · [标签](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags/internal/persistence/create_sequence.go) |
| 在线心跳、通知已读、可丢的浏览遥测 | 全景预留 | 目前没有长连接入口及该类写契约。成员存在性可按 session generation、序号和 TTL 合并，消息投递仍要持久游标。与每日观看事实、票据和进度分别设计。[实时蓝图](realtime.md) |

**单机写缓冲的确认点。** 以 history 的每日观看为第一个试点。按自然键散列到固定分片，每片有限待写键和等待者；仅合并能由同次已持久写满足的重叠请求，同键采用第一位已接请求的观察时间。若所有请求已取消且尚未发往库，丢弃待办；已提交/结果未决按可重读的幂等自然键查实。每个调用者等自己的上下文或落库结果再继续原流程。批量写按单条映射成功、重复、失败与结果未知，不用整批一个成功位。日界按原观察时间的 Location 和当地零点 Unix 毫秒求得，保留起止两端的包含关系；分别测试两端零点、跨夏令时 23/25 小时的日以及两个不同 Location。跨日边界、涉及事务上下文、旧重复行或无法证明等价的更新走原同步路径。先做单键合并，再验证多键 BulkWrite 的部分失败，性能收益不足时停在前一阶段。

实验参数建议 16 分片、每片最多 64 个待写键、32 条或 2 ms 触发，限制等待总字节。满队列用同一有界持久通道等待原请求预算；禁止无限回退写。停机先停新入队，再 flush 并逐项结算。强杀后未确认的请求可以没有成功，确认过的记录必须重启可见。若业务要提前确认，需引入持久日志/幂等事件、恢复 worker 和可操作的积压视图，另交付并评估延迟与磁盘成本。当前以确认后返回实现单机优化，业务对外仍是同步持久语义。[实施批次](rollout.md)
