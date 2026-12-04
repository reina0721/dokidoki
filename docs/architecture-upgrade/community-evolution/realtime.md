# 从单实例准入到跨节点实时互动

[审阅总览](README.md) · [热读与失效](hot-reads.md) · [池化与背压](concurrency.md) · [批次与门禁](rollout.md)

## 先解开两种“租约”

| 现状 | 裁决 | 设计与代价 |
|---|---|---|
| `admission.Subject` 的 digest 私有，结构可比较；`Policy.Begin(ctx, class, subject) (func(), bool)`、`AllowOrigin`；SourceScope 只在一个实例内识别受信来源 | 局部重构 | 当前本地桶可以直接用 Subject 作 map key；独立的分布式 provider 没有稳定、受支持的键编码，也不能把远端故障细分给现有业务。先增加窄的版本化 `QuotaKey() (key [32]byte, present bool)`，现有 ingress 直接以此组织 actor 桶，两次独立构造得到同键，UID、UUID、匿名、peer 命名空间有反例。键不含 token，不作日志或指标维度。维持本地来源采集与实例私印，不把任意客户端自报的 origin 当可信。[主体与 Policy](../../../backend/contracts/infra/admission/admission.go) · [来源](../../../backend/contracts/infra/admission/source.go) · [真实本地消费者](../../../backend/extensions/platform/webpolicy/internal/ingress/budget.go) |
| release 无 ctx、错误或凭证；一个 bool 决定是否走旧拒绝分支 | 保持现状 | 对业务侧它表示结束本次操作，适合保留。分布式准入由 platform 在内层拿短时 permit，远端申请区分拒绝、不可用、取消；本地 release 幂等地交还，远端释放比较 owner token，使用独立短预算，失败靠 TTL 兜底并统计。旧端口不能取消调用方的 ctx，也不能撤回已开始的对外副作用。软配额可让期限覆盖已知执行预算；硬配额需要真实写入者使用能返回 operationCtx 和 permit 的窄端口、续租失败停止新工作，最终提交方原子核验 fence。允许的最大超额、故障时拒绝/退回本地观察须逐类签批，不能隐式把 bool 解释为严格全局互斥。 |
| `indexrepair.Claim` 是域内 Mongo 原生结构；服务端时间、generation + token + attempts + 到期条件决定谁能确认 | 局部重构 | 集群接管已经存在；跨重启试验应保留。仅在本叶 worker 与持久化之间把令牌与失败类别改为不透明领域值，ledger 负责 CAS、服务端时间和 DB/网络故障分类。当前 worker 自己认识 mongo.ServerError。泛化为公共 Lease 会掩盖意图持久化、事务内 Fence 以及晚到外部写后的 Recheck。[领取与完成](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/indexrepair/claim.go) · [worker](../../../backend/extensions/domains/video/videos/internal/indexworker/worker.go) · [恢复试验](../../../backend/tests/compat/video_repair_release_test.go) |
| 进程级限流与集群预算 | 全景预留 | 当启用至少两个副本且部署需要同一主体或来源的总预算时再选 Redis。逻辑端口限定 `Acquire(ctx, bucket, cost, limit, ttl) → permit, decision, err`，`Renew/Release(ctx, permit)`；只在真正需要分布式在途配额时启用后两项。适配按 class 把 peer/actor 桶和在途计数放入同一 Redis hash slot，用一次原子操作设 TTL 和核销，明确热点类的单分片上限。需要跨槽分片时另评估分配局部额度与超额界限。时钟以同一权威源计，策略决定耗费与释放。平台消费配额，域仍只调用 Policy。两个 API 同时突发、节点掉电、过期持有者迟退及 Redis 隔离均要验证。 |

## 网关承担的工作

**全景预留。** 当前弹幕链是 POST 鉴权、验证投稿对象、写入后返回，以及 GET 按视频和屏蔽条件查表。已有 HTTP listener 有 25 秒 WriteTimeout，webpolicy 有 20 秒请求超时；普通 HTTP Shutdown 和请求追踪不能替升级后的连接完成排空。生产 profile 清单中没有房间、在线会话、WebSocket 帧或跨节点订阅能力。视频索引 worker、运维命令已能独立选择，提供了网关另设命令与 profile 的实物样例。[弹幕发送](../../../backend/extensions/domains/video/danmaku/internal/playback/emit.go) · [实际路由](../../../backend/extensions/domains/video/danmaku/extension.json) · [监听器](../../../backend/extensions/system/http/internal/listener/server.go) · [交付形态](../../../backend/cmd/README.md)

| 归位（达到条件后创建） | 被调用的最窄行为 | 占用与退出 |
|---|---|---|
| domains/video/danmaku 及未来真正消费通知的领域 | `PublishDanmaku(ctx, actor, command)` 返回已提交事实和业务裁决。房间为视频稳定 ID，公开事件携 eventID、room、cursor、schema、业务负载；提交与可重放 outbox 同事务。既有 HTTP 与新帧适配共同调用用例，语义事实不依赖 socket。 | 未提交零广播，已提交即使客户端超时也须发布。对支持重试的新命令，按主体与 commandID 在同一事务去重、允许查回原结果；未知提交只按持久事实结算。投递至少一次，按 eventID 去重。私信/通知的收件箱和已读游标由业务持久化，以游标补缺口。 |
| system 下的实时传输宿主，由独立 cmd 与 profile 选入 | 握手与连接由协议适配负责，按 room hash 分片注册/取消/派送；每个 socket 一个写者；连接上下文、帧大小、心跳、deadline 有上限。platform 作认证、重授权、限流与可见性策略，业务叶被动贡献房间动作。 | admission 先于分配大缓冲；每节点限连接、每用户/房间限订阅、每连接同时按字节和帧数限队列。广播快照在锁内建立、锁外派送；热房间再细分扇出。 |
| integrations 下的 Pub/Sub 适配，由网关与发布 worker 选用 | `Publish(ctx, envelope)`、`Subscribe(ctx, partition, deliver)`；共享背板只负责通知节点，本地 hub 负责实际连接。outbox 补发或持久流负责断线重读。游标定义于业务分区并可检测缺口。 | 跨节点延迟、重复、乱序与订阅迁移通过 eventID/游标处理。未知 schema 挂起或走降级补读，不确认未识别的持久记录；断线可退回旧 GET。 |
| platform 的会话和房间策略 | 鉴权覆盖握手、加入房间、发写命令；登出、封禁、屏蔽变化使旧会话重新校验或关闭。个人投票与屏蔽后的负载按接收者选择；只对可见性相同的组共享编码。 | 在线状态使用短 TTL 和递增 session generation，旧节点迟到的离线事件不能让新会话下线。瞬时位置/心跳可覆盖，持久通知或弹幕溢出时提示游标补读或断开重连。 |

**启动门槛。** 至少一个有版本化帧和重连需求的实际客户端，以及一个持久事件生产者。一个网关时先用本机 hub；当需要两个活动网关、跨节点房间交付时引入背板。容量实验建议从 2 节点、1 万合成连接、单热房间 1,000 接收者、5% 故意慢读开始，记录握手/广播 p99、最后一跳延迟、FD、内存、落后游标与掉线率。每连接 64 KiB 排队预算 × 1 万连接就有约 625 MiB 的队列上界，另计 socket、TLS、房间索引与编码。先给节点内存预算再定队列，高 fanout 下实际慢端必须隔离。上述数是压测输入，生产 SLO 由部署方给出。

**装配与回切。** Gateway 独立 profile 只选传输/准入/身份/订阅/少量业务命令；`serverfull` 保持普通请求生命周期，媒体重任务独立。网关按命名绑定拿到端口，Start 监督 accept、订阅与固定写出工作，禁止按帧查服务字典。Quiesce 摘就绪、停握手和新订阅、向已连接端发送重连提示、在预算内排完或关闭、持久化消费游标，然后停止背板、回收池。演练网关 A 被终止、客户端重连 B、持久事实重复但显示一次；发布侧回退时保留 outbox 读取者。物理去除网关和背板后重编 HTTP 发行，依然可以 POST/GET 弹幕；独立网关实物没有 HTTP 站点管理、视频索引或媒体供应商客户端的无关闭包。[验收规程](gates.md)
