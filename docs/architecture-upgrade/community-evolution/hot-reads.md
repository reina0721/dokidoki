# 热读路径、回源合并与缓存一致性

[审阅总览](README.md) · [池与互动写入](concurrency.md) · [集群与实时](realtime.md) · [分批实施](rollout.md)

首页、详情、评论、弹幕均有网页调用。动态有服务端路由，固定两端未见动态内容调用。仓库能证明每次请求执行什么，不能给出生产热度排名。既有七组容量夹具已经通过索引、投影与分页压低扫描量；评论实验仍执行独立计数与列表查询。保留这些工作量基线，再测并发重叠与跨用户可共享比例。[接口与客户端底账](../../distill-spec.md) · [仓储容量夹具](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/read_capacity_test.go) · [原验收环境与数据](../foundation-review/evidence/12-read-capacity.md)

## 哪些数据可以共享

| 真实读链 | 裁决 | 可复用的部分、写入者与兼容代价 |
|---|---|---|
| sessionguard → accounts.ValidSession；RBAC → RolePathSource → 角色表 | 保持现状 | token 与 UID/UUID 在主库精确计数，重复也失败；权限按实际路径联查角色。改密、登出、改角色/权限必须即时生效。保留权威读取与遇错拒绝。角色定义可在未来按事务版本缓存，使用前仍须证明主体与当前授权版本。权限失败、拒绝和允许须保持三类独立结果。[会话](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/session_check.go) · [权限](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/rbac/internal/store/path_permission.go) |
| 首页 Home → HomepageFilter → videos / profiles | 局部重构 | 匿名与有效 hint 产生不同候选。先过滤再 limit 100，然后 unwind 作者和排序；先缓存全站前 100 再剔除屏蔽项会改变条数与成员。可合并同一已确定匿名分支的同时读取。收录跨请求结果前须覆盖视频发布/下架、作者改名或清理等依赖版本。[实际管线](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/card.go) · [hint 与规则](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/internal/store/visibility/viewer.go) |
| 视频 Detail → Store.Detail → session / blocking / following / votes / history | 增量补齐 | 首个业务热点取此处的公共基础投影，冷读合并、按版本有界 L1。可见视频与作者存在性决定基础行。用例会改内层 uploaderInfo 并添加个人投票字段；交付不可变快照，由每个调用者单独构造视图。命中后仍跑原会话、双向屏蔽、跟随、投票、观看写入与降级分支，保持执行次序。[基础查询](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/detail.go) · [详情副作用](../../../backend/extensions/domains/video/videos/internal/read/detail.go) |
| feed.Content → Authors → Content + profiles | 保持现状 | 按主体、分组、关注集合；独立 count 与分页项放在一个 facet 内，页窗口在 unwind 和页内排序前，缺作者时总数仍可含该条。无证据支撑按用户大规模缓存；先记录页深、作者数、回源并发。分组改名/成员变化/取消关注均可能使旧结果失效。[用例](../../../backend/extensions/domains/community/feed/internal/content/query.go) · [聚合](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/internal/store/page.go) |
| 评论列表 → 会话证明 → CommentFilter → 计数、资料与本人投票 | 局部重构 | 两处会话证明有意隔开，授权可在其间轮换。保留拒绝/匿名与再次校验的实际行为；未来仅合并匿名同页同代际的读取。增删改、回复数、票数、资料和反向屏蔽均会改投影。对整页登录态缓存的失效成本高于当前收益。[用例](../../../backend/extensions/domains/video/comments/internal/discussion/list.go) · [列表](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/list.go) · [二次校验证据](../foundation-review/evidence/10-comment-visibility-decision.md) |
| 弹幕 → DanmakuFilter → 指定视频全量排序、投影 | 局部重构 | 旧读取无分页；已验证 hint 会影响匹配与标记。只对确定的匿名读合并，按字节拒收超大值。保留 editDateTime 排序、字体回退、UUID/uuid、历史 ID；未来网关通过新游标补读，原列表保持全量。[弹幕列表](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/danmaku/internal/persistence/list.go) · [反向屏蔽](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/community/blocking/internal/visibility/pipeline.go) |
| readiness / ES 索引发现 / 模板和 DTO | 保持现状 | 探针已有一名监督 worker，合并在途 Ping，完成后重新判断宿主；ES 已有成功名称缓存及单次发现，最后等待者离开会取消。模板按所选资源预编译；validator 实例可复用。生命周期、失效范围各异，迁入通用缓存会丢掉这些语义。[探针](../../../backend/extensions/domains/site/probes/internal/readiness.go) · [发现](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/index/discovery.go) · [资源](../../../backend/extensions/platform/expression/internal/catalog/resources.go) · [校验](../../../backend/extensions/platform/validation/internal/binding/validate.go) |

## 单机先交付什么

第一批把重复工作的边界放在 videos 的基础行读取。保留原始 reader 作为未启用时的实现。短期若没有可证明的版本，限于在途合并，写开始后进入的新读不能加入写前的旧 flight；多写者环境需要可验证代际，无法证明时走原链。下列接口名仅描述未来实现，首个消费者与其装饰器都在本叶，依赖由选集注入，不给 20 个域各加一个缓存单元。

1. 将公共基础行变成有所有权的快照。在包内实现 `LoadPublicDetail(ctx, id)` 及修订检查；作者、审核可见性和视频均须进入版本。以域/发行数据源/投影格式/ID/修订号组成键；库重建、切主数据源或 schema 变化更换命名空间。内存记录只含允许公开的投影，剥离可变 map、凭据和请求上下文。返回深拷贝或不可变值与新建的个性化外壳。
2. 一个键只有一个 loader；分别限制全局进行中的不同键数、每键等待者、总等待者、条目数、字节总量、单条尺寸和回源时长。等待者只取消自己，最后离开时取消 loader。共享工作用宿主监督上下文与明确的时间预算；从请求复制必要的追踪元信息。旧代际迟到、新发布后负值迟到、全员退出的结果一律丢弃。预算用尽走有独立上限的原读通道或原路由的超时分支，禁止在失败时无上限并发直通。
3. 无中间件的 L1 采用分片加锁和按字节逐出；TTL 加抖动约束占用，正确性取决于版本。单写进程可以在开始写时隔离旧 flight、提交/不确定结果时递增代际，并在读后重核。存在后台写、旧二进制或直接维护时须退回权威校验。可选择在同一事务内单调推进视频/作者修订，读主库的可见标记和修订后查 L1，miss 用同一一致性视图构建；兼容期未带修订或无法证明旧写者被围住的记录按原查询返回。现行 Detail 经 Documents 读取，未单独覆盖池的 SecondaryPreferred。主库校验是拟议的新读策略，需要单独验收；缺可靠同步视图时直接用历史读链，不能据此声称当前已有即时下架保证。防止主库新版本配上副本旧正文。版本校验增加一次轻读，若开销超过收益则停在在途合并。
4. 明确查无数据且允许暂存的公开读才可短时负缓存；权限、数据库故障、超时、重复身份、审核状态未知均绕过。旧的无版本缺项直接回源。先校验输入范围；高基数随机 ID 设独立负值容量和回源并发。对权限、屏蔽、下架无“过期照发”的窗口。以真实 workload 对照新旧响应及 DB 命令数，再决定扩展至匿名首页、评论页、弹幕。

建议实验起点为单条 64 KiB、合计 32 MiB、最多 4,096 项、16 个并发 loader、每键最多 64 位等待者；按实际对象大小计费，另计 flight、元数据和返回副本。用 1、32、128 个并发读者、1 热键/1,000 冷键、失效中读和 10 倍键基数分别压测。启动值待目标机器上的分配和 DB 命令收益确认。装配在 reader 构造时完成，停止接新请求后排空 loader，随后释放 L1、DB；纯值缓存无后台清理任务时直接随实例回收。[池化验收](concurrency.md) · [门禁](gates.md)

## L2 与跨节点失效的启动条件

**全景预留。** 至少两个 API 副本，并在相同读模型的两个高峰窗口各持续 15 分钟出现重复回源；建议以源库读 CPU 超过约定容量 70% 或 p99 超预算、且采样预测 L2 可再减少至少 25% 相关回源为试点门槛。阈值是评审参数。单节点加 L1 与索引以后达标，可以一直使用当前选集。

| 归位 | 最窄行为与故障处置 |
|---|---|
| integrations 下的 Redis 适配 | 仅在真实 L2 消费者就绪时绑定 `Get(ctx, scopedKey) → value/revision/hit/error`、`PutIfCurrent(ctx, key, revision, value, ttl)`；有界连接/请求池、超时和熔断由适配内部负责。Redis 中的比较必须同时考虑失效水位；旧值不可在删键后复活。 |
| 域写端与平台失效处理 | 主事务记录业务修订与 outbox；已提交进度可重放，事件含 namespace、entity、revision。乱序取较大 revision，重复无副作用。消费者断线后依据持久水位补放；水位不连续先废弃整个命名空间或关闭缓存重建。Pub/Sub 只缩短发现时间，跨进程即时权限仍检查权威数据。共用策略到第二个实消费者再提取到 platform。 |
| 二级缺失与回切 | 本机合并后查 L2，再有限回源；短租约只减少跨节点重复回源，所有权过期不会覆盖高代际数据。L2 不可用时保留有界单机路径。分 0%、影子比对、少量实例、全量切读；切回读源并继续消费水位直至飞行中的旧版本排完。 |

每条读链记录命中/负命中、回源合并比、源库操作数、过期代际拒收、被取消等待、逐出字节和 p95/p99。标签限制为读模型、层、结果；热键、用户、token 和原始搜索词不上报。跨节点试验覆盖 A 改权限、B 命中旧值，及修订 12 先于 11 到达。任何一次越权、串用户、下架后泄露或丢失 GET 副作用均撤回该读策略。
