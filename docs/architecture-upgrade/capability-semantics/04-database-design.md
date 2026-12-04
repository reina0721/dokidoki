# 数据库宿主与自治持久化

[专题总览](README.md) · [系统底账](01-system-contracts.md) · [领域所有者](03-domain-ledger.md) · [发行与守卫](05-catalog-architecture.md) · [批次与验收](08-rollout-gates.md)

**实施裁决。** 一个进程实例只有一个被选中的数据库连接池。查询、写入、索引定义、修复动作和审计目的库的具体操作，各自由拥有相应数据或用例的扩展维护。移除一个业务叶及它在发行中的选择，即同时移除其持久化代码和初始化贡献。宿主无需知道任何业务叶的名称。

## 所有权与具名接线

| 能力或动作 | 注册者与消费者 | 类型和运行边界 |
|---|---|---|
| `system.database.pool` | 宿主建立连接，按原 v2 requires/provides 注入受限连接能力、`transaction.within`；就绪单元继续提供 `storage.write-readiness`。 | 唯一池、候选连接、事务传播及提交未决翻译归宿主。连接能力的公开字段和方法不能取出原生句柄。 |
| `database.connection` | 只有具有真实持久化需求的叶注册入口接收。根包将它交给本叶仓储构造函数。 | 产品内部的有类型连接桥提供私有存储访问函数。编译期确定输入与返回类型；架构守卫用包路径和 Go 对象身份检查获取函数的调用或转存。根包、公共 API、HTTP、用例及平台均不得获取原生对象。 |
| `database.setup` | 各叶从既有根包贡献带身份、原顺序及作用域的准备动作。数据库宿主只接收、排序、执行。 | 动作通过受限候选连接进行本叶的原索引操作。启动注册阶段无 I/O。宿主先登记断连、校验所有准备，再发布连接；失败时撤销发布并逆序释放。只有选中写端才获得相应准备。 |
| 收藏夹、身份、社区等存储 | 继续通过原具名根注册、原域能力和用例连接本叶私有实现。例如 `domains.favorites.repository` 仍提供 `favorites.repository`。 | 同一叶拥有操作签名和存储实现，按实际调用抽取窄口。跨叶仅运送业务结果。单个 Go 类型由其归属方定义；无需为生产者和消费者抄写匿名记录。目录/清单不增加第二套引擎、每域注册子包或系统侧业务代码。 |
| 审计、维护 | `system.auditstore.sink` 拥有 journal、目的库确认和重放。维护 runner 拥有租约、检查点和报告调度，各数据 owner 提供具体检查、报告和修复。 | 角色、租约、索引及 TTL 行为以现有实现为准。普通数据连接、只读维护和获授权的修复有各自的运行权限。 |

扩展根仍由现有 extcatalog 扫描，使用已有 v2 的 register、load、to/from、accepts/contributes 和生命周期依赖。任何子包都不能取代所属叶的根注册入口。Go 依赖通过已有模块与编译期类型传递；运行期没有服务字典、隐式 context 取池或动态类型转换。当前只有一种生产驱动，私有仓储可以诚实使用它的查询和传输类型。血缘审查分别检查导出方法集、包接口、原生访问函数，以及源码与二进制的真实依赖。[现有清单](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongo/extension.json) · [初始顺序](01-system-contracts.md) · [宿主资源](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/kernel/host/resources.go)

## 以一个写入和一个读模型验证边界

收藏夹的编号恢复、复合写、BSON 数据形状和索引定义都归 `favorites/internal`。缺省可见性写入原 int32，显式传入 -1 写入 double；原用户、标题、空值及旧扩展字段的响应维持现状。选中该叶时在同一事务中恢复历史最大编号与入库，移除该叶后系统池仍能为其他叶启停。[存储投影](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/internal/store/projection.go) · [序号恢复](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/internal/store/sequence.go) · [物理删叶](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/favorites_removal_test.go)

feed 接收关注/群组的作者集合，在自己的私有只读投影内保留原有单次聚合。正式选集使用 `domains.feed.read → feed.content-page`。独立证明读取行为的单位是执行聚合的私有包，类型化检查应拒绝其中的写入、可外逸的集合句柄和未证实的管线。原生实现与选择可在隔离检出中物理删除；实际 HTTP 消费者继续通过已有窄接口运行相同请求。完整可编译的原选集和替换选集均须比较实际响应。[既有查询](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/internal/store/page.go#L46) · [替换验证](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/feed_reader_replacement_test.go)

## 事务、就绪与错误分类

| 情形 | 裁决与实施 | 必须保住的判别 |
|---|---|---|
| 同实例普通事务、嵌套、因果 session | **增量补齐**。保留 `Within(context.Context, func(context.Context) error) error`。无 session 时私有驱动启会话；同客户空闲 session 可在其上开事务；同客户 active 直接以同一 ctx 加入。已有实现用 primary、snapshot、majority。 | 业务/仓库全程传回调给的 ctx。相同或不同 database 名称不能证明同一客户；来自另一 client 即使 idle 也拒绝。回调的写、中途错误、取消及 commit 均由同一所有者处理。 |
| 回调重试与生命周期 | **保持现状**。驱动可重试回调。保留每次尝试的输入、检查、作用域及补偿时机，不引入另一种会话、隐式事务或新的运行时上下文封装。 | 回调中的仓库方法接收该次 tx ctx。将其保存到后台任务或在回调返回后复用不属于 Within 的调用协议。worker 和 journal 的独立 bookkeeping 保留目前的专用 ctx。 |
| 预约独立确认与业务同事务 | **保持现状**。邮件预约、资产签发预约须先得到原来的独立确认；资产 Attach/Mark/Detach 则使用当前同客户业务事务。审计沿用其原有两种持久分支。 | 拒绝外层活跃事务中签发可用的邮件/媒体预约，拒绝脱离有效事务修改资产引用。该前置条件只适用于原有这些操作。视频审核及恢复有自己的回调协议。 |
| 未确认、取消、冲突、缺失 | **局部重构**。向 `contracts/infra/transaction` 补充 `ErrCommitUnconfirmed`。Mongo 私有层将 commit 阶段的现有 labeled error（含 wrap）映射为可被 `errors.Is` 判定的中立故障并保留 Unwrap。唯一冲突/条件失配/无记录按真实用例映射，取消和超时保留 ctx cause。 | 审计 `WriteFailure` 检查中立错误，不再在公共代码 duck type `HasErrorLabel`。明确写入未决优先于“可能没写”；真正的用户拒绝不能被普通缺行替换。公开错误不输出 URI、命令、原始文档。 |
| 存储写就绪 | **保持现状**。稳定的 `storage.write-readiness@1` 从选中 pool 的 live check 获得；只读 select 不自动要求写探针。 | 基线是 published handle 上 `Ping(readpref.Primary())`。报告写主节点可达，不承诺每个业务集合的写权限，也不往业务库写一条试探记录。历史 Go Register/Bind 另会贡献 `mongo.primary`，与现行 HTTP `storage.write` 区分。 |

三处真实的事务分支可从下列源码与夹具追到。驱动自身传递 session 的实现细节留在数据库内部；公共 context 的使用规则只有传递请求期限、取消、追踪及正确的事务生命周期。禁止新增 `ctx.Value` 下挂原生 handle、`any` 后断言、包级全局和“缺 context 就自己开池”。[同一客户事务](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongo/internal/session/transaction.go) · [资产独立/同事务双语义](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/assets/internal/mongo/journal.go) · [邮件预约独立确认](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/challenge/reserve.go) · [分类现状](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/contracts/infra/audit/event.go) · [就绪消费](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/probes/extension.go)

视频发布是另一个有意保留的时序。当前 `Review` 由 `ChangeIndex` 在业务事务回调中调用 `Fence`、用独立 bookkeeping 上下文登记 generation，再 `syncIndex(tx, …)`；确认只在持有最外层提交时执行。恢复由 `RestoreIndex → ChangeIndex(Reconcile)` 从主库推导权威结果，worker 在外呼前验证 fence/Owns，完成后 Finish/Fail，已发出但失权时 Recheck。中立化只移固定数据库操作，保留 review/restore 的回调位置、重试、归属及远端不明确认处理。把发布改为事务外独立投送将改变外部可观察顺序，属于另一项设计。 [审核逻辑](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/publication/review.go) · [恢复逻辑](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/publication/reconcile.go) · [提交归属](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/moderation.go) · [worker](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/indexworker/worker.go)

## 索引与跨域投影

1. **局部重构，保留约束强弱。** 本叶私有代码按固定 owner 的原资源取集合。必需唯一索引要满足字段顺序、完整唯一性、非 sparse、无 partial、默认/simple collation；不同索引名可等价，已有冲突或重复数据必须阻止 ready。仅用于读加速的建索引请求在现有指定错误码 13、85、86、171 且 ctx 有效时容忍；列举索引时原处理的 namespace 不存在与其余命令/网络故障分开，不能吞掉任意错误。领域的读写选择仍决定某个准备是否选中。代价是逐个旧索引定义在兼容库实测。[索引规则](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongo/internal/indexes/ensure.go) · [领域收藏夹准备](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/internal/store/indexes.go)

2. **重新设计，跨域查询限定到真实投影。** 基线 feed 先用作者集合及 `pendingReview:false` 过滤，再在一个 facet 中计数，页分支 `lookup → skip → limit → unwind → sort → project`。无资料的作者可占窗口但不产生卡片，重复资料可展开；总数不随展开减少，空字段与 null 以及大整数有不同结果。保持 `feed.content-page@1` 的 Page 输入、content DTO，并让视频与资料的逻辑 owner 各自授权所需固定字段。发布源仅给予视频业务已经公开的内容，资料源仅给予 UUID/username/userNickname。读取方不得获任意 pipeline、集合名或可作为写目标的 source。[原投影](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/internal/store/page.go) · [原 DTO](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/api/page.go) · [真实行为证据](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/api/page_test.go)

## 维护、审计与回退

维护继续使用强约束的检查、报告和修复槽，确切的动作 ID、版本、起始顺序、批量、上界和权限随拥有叶测试。在服务器时钟下续租，以原 fence 和检查点拒绝旧进程的写入；命令依旧只执行选中的工作。审计重放仍使用本地持久 journal 及其既有库名、防重复 ID、UTC 毫秒和确认后 TTL。目标确认成功后才删除 journal 项，重启必须收敛到同一事实。[原子续租](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/ledger.go) · [目的库权限](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/auditstore/internal/ledger/permissions.go) · [重放](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/auditstore/internal/ledger/replay.go)

带原生参数的旧嵌入入口、其导出路径和存储条件标签随对应消费端迁完直接清退。保存原夹具的鉴权、输入、事务、持久结果和错误断言，用新接口执行；守卫同时检查被排除的源文件和未选的清单。[Go 调用底账](10-go-consumers.md)

各扩展 loader 在现有选定 section 内处理配置双读。对外可命名为能力的字段用能力名。只表达某驱动构造语法的协议或主机组合保留其真实含义，继续在连接边缘识别。相同有效输入接受，互相矛盾时报脱敏字段。迁移及回退均使用原 MongoDB、原数据和同一组部署输入。[部署配置](07-process-config.md) · [跨进程验收](11-workflows.md)
