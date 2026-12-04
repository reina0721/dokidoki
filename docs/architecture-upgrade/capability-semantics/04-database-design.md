# 04 数据库边界、事务与维护设计

[专题总览](README.md) · [系统底账](01-system-contracts.md) · [领域所有者](03-domain-ledger.md) · [目录、生成与守卫](05-catalog-architecture.md) · [迁移验收](08-rollout-gates.md)

本章是针对 `b5b21ea` 的设计，不代表实现已经迁移。目标是在原有四象限和五个进程内，将当前数据库的驱动、连接池、事务原语、方言及物理查询封在同一系统叶。现有唯一引擎、业务数据、恢复记录、读者权限及线上 HTTP/CLI 均作为兼容输入。数据库系统单元只实现已选用例需要的事实操作，领域决定哪些事实可读写、什么时候允许执行以及对外如何呈现。[系统 Mongo](../../../backend/extensions/system/mongo) · [领域示例](../../../backend/extensions/domains/library/favorites/extension.go) · [发行装配](../../../backend/extensions/assemble/start.go)

## 一、迁移映射与代价

| 现有 | 目标位置、能力与真实消费者 | 裁决、收益、代价和兼容 |
|---|---|---|
| `extensions/system/mongo`、`system.mongo.pool` | `extensions/system/database`、`system.database.pool`。提供 `transaction.within@1`，接收同叶被动槽 `database.bindings@1`。 | **重新设计**。每个 App 只有一个已选池。持有原生数据库的对象、方法、类型别名和可执行回调移入 `system/database/internal`。成本是改所有声明和生成输入。原连接数据和事务语义沿用。 |
| `system.mongo.readiness` | `system.database.readiness → storage.write-readiness@1`，函数仍为 `func(context.Context) error`，供 probes 的 `in.Writable` 使用。 | **局部重构**。内侧固定探测同一池的写主机，消费侧无需修改。保留 published、primary、timeout、cancel 的现有可见结果。 |
| `mongo.database@1`、`mongo.adapters@1`、`system.mongo.adapters` | 删除原生公共端；按真实用例产出一个或一组关联的事实。例如 `system.database.favorite-folders → favorites.folder-records@1 → domains.favorites.repository → favorites.repository@1`。 | **重新设计**。权限缩小为固定读写；驱动仅在本叶私有实现出现。代价是区分策略、物理条件更新、历史编码；不能只重命名这两个键或者用泛型 wrapper 原样转发。 |
| `mongo.setup@1` 接收 `Ensure(ctx,*mongo.Database)` | 12 个已登记动作的物理准备归所属记录的数据库单元；通过 `database.bindings@1` 的准备项按 ID/rank/suborder 执行。需要独立选用的准备保留独立选择项。 | **重新设计**。仅已选动作可接触候选连接。拒绝同 ID/顺序和越权操作。迁移需逐个处理返回错误和旧索引，不能把全部准备塞进 pool.Init。 |
| `system.mongo.maintenance-reader`、`mongo.maintenance-reader@1` | 私有索引/类型/计数实现返回 `[]maintenance.Finding` / `[]maintenance.Tally`；各领域的固定检查/保留动作仍交到 `maintenance.inspect@1`、`maintenance.retention@1`。 | **重新设计**。查何集合、字段或聚合保留在静态实现，运维端得到原报告。成本为 16 个原调用方的投影、权限与脏值对照。 |
| `system.mongomaintenance.repair-step`、`mongo.repair-step@1` | `system.database.repair-runner → maintenance.repair-runner@1`，与 accounts/comments/videos 实际修复页分别配对。领域继续向 `maintenance.repair@1` 提交具名动作。 | **重新设计**。物理 ledger、CAS 与修复页使用同一客户和事务；旧版本指纹、lease、报告及存量 bson token 必须读回。 |
| `extensions/system/mongomaintenance`、`system.mongomaintenance.run` | `extensions/system/maintenance`、`system.maintenance.run`。保留 inspect/repair/retention 三槽和可选 runner。 | **局部重构**。独立维护 CLI 只做动作选择、排序与汇总，迁移成本是对齐名称、配置错误及顺序，既有输出模式和状态不变。 |
| `system.auditstore.sink → mongo.database` 与 ledger 内置目的地 | `system.database.audit-facts → audit.destination@1 → system.auditstore.sink → audit.sink@1 → platform.audit.recorder`。 | **重新设计**。journal 仍独立于业务库，数据库目的地使用同一客户访问隔离审计库。保留强事务与普通请求不同的确认条件；需核实旧 journal 的原数据库名匹配和受限账户部署。 |
| 另一种引擎、统一任意查询语言、将每个领域复制一遍的注册树 | 本轮不创建。按本章的真实窄端可替换一个选中的提供者。 | **全景预留**。保留将来证明等价实现的可能。代价由真正需要第二实现的单独工作承受；本次不要求引入库、转换全表或增设命令。 |

上述旧边可逐项核对四个系统实时提供者、收藏夹仓库和三个 repair-step 请求者。[数据库清单](../../../backend/extensions/system/mongo/extension.json) · [维护清单](../../../backend/extensions/system/mongomaintenance/extension.json) · [审计清单](../../../backend/extensions/system/auditstore/extension.json) · [收藏夹](../../../backend/extensions/domains/library/favorites/extension.json) · [账号](../../../backend/extensions/domains/identity/accounts/extension.json) · [评论](../../../backend/extensions/domains/video/comments/extension.json) · [视频](../../../backend/extensions/domains/video/videos/extension.json)

## 二、一条能接入当前 Go 模块的实现路径

**公开签名与所有权。** 收藏夹今天有 `Folders(ctx,uid)` 和 `Save(ctx,NewFolder)`。内部按 creator 精确匹配，恢复计数时读取历史最大 favoritesId 并与当前 sequenceValue 比较，递增和插入在同一回调。HTTP 和 `folders.Service` 保留认证、默认输入、标题、可见性、返回包装与错误分支。数据库事实方法固定了查询或写入的字段和动作。以下是目标参与方可以直接声明的 Go 类型形状；序列化的命名 JSON 字段仍由领域 API 掌握。[仓库](../../../backend/extensions/domains/library/favorites/api/folder.go) · [复合写](../../../backend/extensions/domains/library/favorites/internal/store/folders.go) · [计数器恢复](../../../backend/extensions/domains/library/favorites/internal/store/sequence.go) · [历史值投影](../../../backend/extensions/domains/library/favorites/internal/store/projection.go)

```go
// 生产方和消费方可以分别声明这些别名。嵌套到方法里的类型也必须同形。
type FolderRow = struct {
    ID, Revision, Number, Creator, Editors, Title json.RawMessage
    Bio, Cover, Visibility, Opened, Created, Edited json.RawMessage
}
type TextField = struct {
    Present bool
    Value *string
}
type FolderInsert = struct {
    Creator, At int64
    Title string
    Bio, Cover TextField
    Visibility *float64
}
type FolderRecords interface {
    FoldersByCreator(context.Context, int64) ([]FolderRow, error)
    InsertWithNextNumber(context.Context, FolderInsert) (FolderRow, error)
}
```

`domains.favorites.repository` 用两方法实施原 `api.Repository`，把 `NewFolder.Visibility` 的可选状态传给 Insert。基线未提供该值时先将 Go `int(-1)` 放进文档，显式传入 `-1` 时则写入 Go `float64(-1)`。数据库私有映射须保留这一区别。验收在同一连接配置下分别创建缺省、显式 `-1` 和小数三笔记录，直接比较旧版、新版 `bson.Raw` 中 `favoritesVisibility` 的类型标记与值：缺省为 BSON int32，后两笔为 BSON double；另对照 HTTP 返回。可空文字继续区分未提供、显式 null 和实际值。数据库私有实现生成物理主键、写入已有字段、拉取当前事务内 key/sequence。读侧每列 `nil` 与原文 `null` 分开保留，禁止先转 `float64` 造成历史大整数丢失。数据库包与领域包之间无需 Go import。两个命名 struct 即使字段相同也属于不同 Go 类型，这里用结构别名保障静态赋值；如相同 DTO 已有至少两个独立公共消费者，可提升最小形状到既有 contracts 专题。不能把上例扩大为接收字段名、投影或排序字符串的 CRUD API。[既有结构](../../../backend/extensions/domains/library/favorites/api/folder.go) · [实际读写](../../../backend/extensions/domains/library/favorites/internal/store/projection.go) · [具名端类型生成](../../../backend/tools/extcatalog/internal/emit/named.go)

**驱动持有者。** 目标 `extensions/system/database/internal/driver` 拥有每次 Build 的 Cell 和候选连接。操作端在绑定时只获得本实例的 Cell 引用，在执行操作时才读取已发布状态。公开的登记项采用只有一个无参数、无返回值、未导出标记方法的接口。真正保存 ID、Prepare 及关联 Cell 所需函数的是该 internal 包内未导出的具体类型 `attachment`。同包导出的 `NewAttachment` 创建 `*attachment`，返回下面的 `Attachment` 接口。同叶 `internal/folderrows` 可以导入 driver 调用构造函数，其他叶不具备这个 Go 导入权限。 [现有被动接收端](../../../backend/extensions/system/mongo/extension.go) · [候选准备](../../../backend/extensions/system/mongo/internal/setup/run.go) · [现有类型遍历](../../../backend/tests/arch/neutral_ports_test.go)

```go
// package driver，位于 system/database/internal/driver。
type Attachment interface { databaseAttachment() }
func (*attachment) databaseAttachment() {}
```

```go
// package database（公开根）。driver 为同叶 internal/driver。
type Attachment = driver.Attachment
type BindingSink interface { AddBinding(Attachment) error }
type Bindings interface {
    AddBinding(Attachment) error
    Identity(Attachment) string
    AddOwnedBinding(string, Attachment) error
}

func NewBindings() Bindings { return driver.NewBindings() }
```

`driver.NewBindings()` 为每次 Build 构造未导出的 `*registry`，它满足 `database.Bindings`。pool 注册的 `in.Bindings` 取这个窄接口。池的内部构造仅接纳本实例由工厂创建的实际 registry，Cell、准备表和连接只保存在其私有实现中。factory 返回类型、具名输入、输出及方法参数均不出现具体 registry/attachment。生成代码仅引用根包可见的 `database.Attachment`、`database.Bindings` 及参与绑定的公开记录，绝不能把别名展开为指向 internal 的 import。生成器可以利用方法值推断接收项类型。业务叶仅接收自己的 `FolderRecords` 等事实端，不能跨叶注册数据库私有动作。 [具名接收端校验](../../../backend/tools/extcatalog/internal/validate/named.go) · [静态生成](../../../backend/tools/extcatalog/internal/emit/named.go)

未导出标记能阻止外包直接实现方法，但外包仍可嵌入该接口取得其方法集。私有 registry 的 Identity 和 Add 系列都先检查动态值确为非 nil 的 `*attachment`，字段完整且处于本次合法登记状态，再检查声明的 owner/项 ID、重复与封存情况。Identity 遇伪值返回空 ID，Add 报错；不调用来路不明的标记或回调。这样可以拒绝嵌入伪值、typed nil 及错 owner。`nativeTypes` 会展开别名并遍历 struct 的所有字段，包括未导出字段；这里只暴露上述接口，守卫无需给具体类型开例外。门禁正例覆盖真实同叶构造与 field/method 类型赋值，反例覆盖把含原生回调的 struct 直接 alias 到根、接收端工厂返回含 Cell 的具体指针以及伪造登记项。 [端口类型守卫](../../../backend/tests/arch/neutral_ports_test.go) · [贡献者受限作用域](../../../backend/extensions/assemble/bind.go)

**可物理删除的装配。** pool/readiness 与小的共用连接对象在 `system/database` 根；根源码不 import 业务叶或可选重查询包。需要独立从二进制依赖中移除的事实包，使用同一 database 叶的中立局部注册入口。以 `system/database/folderfacts` 为例，其 Bind 获得 `in.Registrations BindingSink`，调用 `system/database/internal/folderrows` 的具体构造，得到 `FolderRecords` 与 `driver.Attachment`，调用 AddBinding 后返回 `out.Records`。私有 folderrows 可导入 sibling `internal/driver`，根和领域均无须导入 folderrows。生成文件只 import 已选的公开 `folderfacts`；外部 catalog 直接 import `…/database/internal/folderrows` 会被 Go 拒绝。无物理闭包隔离要求的共用池功能可留根包，不能为每个方法新建一个目录。[当前扫描深度](../../../backend/tools/extcatalog/internal/scan/discover.go) · [现有 generated import 的来源](../../../backend/tools/extcatalog/internal/emit/source.go) · [物理移除验收基础](../../../backend/tests/arch/favorites_removal_test.go)

局部入口的具名函数可以直接写成下面的形式。`folderrows.New` 只创建带空 Cell 引用的私有记录对象和登记项，执行存储方法时才读已发布状态。若登记失败，返回零输出，生成绑定不会发布半成品。

```go
// package folderfacts。database 为同叶公开根，folderrows 为同叶 internal 包。
type Inputs struct { Registrations database.BindingSink }
type Outputs struct { Records FolderRecords }

func Bind(in Inputs) (out Outputs, err error) {
    records, item := folderrows.New()
    if err := in.Registrations.AddBinding(item); err != nil {
        return Outputs{}, err
    }
    return Outputs{Records: records}, nil
}
```

当前 extcatalog 默认只查叶根注册符号。上述局部入口要在同份 v2 unit 声明增加受限可选 `registerPackage`（如 `folderfacts`），缺省仍为叶根。扫描器仅接受本叶下显式列出的可导入相对目录，拒绝绝对路径、点段、符号链接绕出、internal、testdata、跨叶以及重复归属。该处的 register/load、输入输出、贡献槽的实际 Go 声明和 build constraints 同样进入发现、平台分区、规范化指纹和 stale check；不得为取到声明而执行 init。所删拥有者的可选单元、局部入口及其 descriptor 条目一并退出发现；仍被其他单元引用的 package/符号必须报错。若仅删业务叶而保留一个未选提供者，能构建仅证明业务叶无编译依赖；要另删该事实实现及其局部注册/描述再构建，才证明物理闭包。已发现并编译同一包、profile 入选/Bind 调用、二进制实际依赖及存储动作是不同证据。Go 链接器裁掉未用函数，不能证明可删除整个依赖包。[扫描入口](../../../backend/tools/extcatalog/internal/scan/discover.go) · [生成指纹](../../../backend/tools/extcatalog/internal/emit/fingerprint.go) · [物理删除夹具](../../../backend/tests/arch/favorites_removal_test.go) · [生成与门禁](05-catalog-architecture.md)

## 三、具名绑定、候选连接与逆序停机

| 目标单元 | v2 接线草图 | 时序及拒绝条件 |
|---|---|---|
| `system.database.pool` | load 解析本单元的 settings；`accepts database.bindings@1 → in.Bindings`，factory `NewBindings`、method `AddBinding`、identity `Identity`、ownedMethod `AddOwnedBinding`。提供 `transaction.within@1 ← out.Transactor`。 | 该槽为被动贡献，`afterContributors` 缺省 false。每次 `Catalog.NewBindings` 构造新 receiver、Cell 和排序表。无包全局 pool、可变 client map 或启动时反射扫描。 |
| `system.database.favorite-folders` | `after:["system.database.pool"]`，`contributes database.bindings@1 → in.Registrations`，固定 item ID 如 `favorites.records`；`provides favorites.folder-records@1 ← out.Records`。 | Bind 只构造空读端和附件并提交；同叶 receiver 验证注册 owner/项 ID 一一匹配，将操作端关联到本 App 唯一 Cell。读端本身不触发 DDL。若某个能力真实需要 `transaction.within@1`，其必需边也可建立同方向依赖。 |
| 收藏夹的索引准备 | 原 `domains.favorites.setup` 的候选操作落到 `system.database.favorite-setup`。profile 显式选择它，它 `after` 同叶 pool，贡献 `database.bindings@1` 的 `favorites` 项，保留 (100,0)。 | 域权属与受准索引按固定操作登记，由架构检查对照 owner、实现与所选组合。系统无任何针对域声明的主动 requires。需要该准备的写入发行选它，仅作检查的维护发行单独选择读取端。[象限方向](../../../backend/tests/arch/quadrant_graph_test.go) |
| `domains.favorites.repository`、`domains.favorites.http` | 前者 `requires favorites.folder-records@1 → in.Records`，`provides favorites.repository@1 ← result`。后者保留 `favorites.repository@1 → in.Store`。 | 静态可知 pool → facts → repository → HTTP 的生命周期方向。改一个 DTO 类型、去掉 pool、删 facts 或双选提供者无明确 choice，生成/Resolve 阶段就应失败，不能等到第一个真实请求。 |

所有绑定结束后再启动生命周期。pool.Init 冻结本次选中的附件和准备，检查所有附件的 ID 和 owner，仅对含 Prepare 的项检查重复的 (order, suborder) 与已选准备的前置条件。纯事实读端没有 DDL rank。在原有三倍 timeout 预算内创建单一候选 client，先把 disconnect 登记到当前 ResourceScope，再认证/ping primary，按原 12 个 ID 的 rank/suborder 执行候选准备。候选只作为数据库 internal 内部调用参数，任何业务 reader 都只能见 published Cell。全部步骤完成才对该 Cell 执行一次原子发布。其间任何一步失败都使公开读端维持 unavailable；Defer 尚未成功时自行关闭，已登记时交 host 逆序清理。已成功建立的索引可能已持久化，不能声称资源回滚会撤销 DDL，重启须幂等重验并将不相容的唯一性报给运维。[准备顺序底账](01-system-contracts.md) · [超时](../../../backend/extensions/system/mongo/internal/pool/config.go) · [现行池](../../../backend/extensions/system/mongo/internal/pool/state.go) · [资源登记](../../../backend/kernel/host/resources.go)

`after` 或实际 requires 建成的 host 边必须保留。单有 Bind 的先后不能保护关停资源。正常 Stop 先停监听和依赖任务，关闭 journal/读者，最后原子 CompareAndSwap 清空当前 Cell，释放 client。若任务未退出，host 按前驱关系保留它仍使用的资源并给出持有原因；不能在这种情况下预先清空全局句柄。若 Bind 中途失败，该次未发布的 Cell 和附件随失败的 Build 独立丢弃；启动失败由本实例逆序释放，另一个并发 App 的 pool、任务、准备和告警均不受影响。将 pool 设为 afterContributors 与事实端 `after pool` 同时出现会形成环，Resolve 必须报出问题。[建图](../../../backend/extensions/assemble/plan.go) · [独立 bindings](../../../backend/extensions/assemble/start.go) · [被阻塞资源](../../../backend/kernel/host/drain.go) · [回滚实例](../../../backend/kernel/host/rollback_test.go)

## 四、事务、就绪与错误分类

| 情形 | 裁决与实施 | 必须保住的判别 |
|---|---|---|
| 同实例普通事务、嵌套、因果 session | **增量补齐**。保留 `Within(context.Context, func(context.Context) error) error`。无 session 时私有驱动启会话；同客户空闲 session 可在其上开事务；同客户 active 直接以同一 ctx 加入。已有实现用 primary、snapshot、majority。 | 业务/仓库全程传回调给的 ctx。相同或不同 database 名称不能证明同一客户；来自另一 client 即使 idle 也拒绝。回调的写、中途错误、取消及 commit 均由同一所有者处理。 |
| 回调重试与生命周期 | **保持现状**。驱动可重试回调。保留每次尝试的输入、检查、作用域及补偿时机，不引入另一种会话、隐式事务或新的运行时上下文封装。 | 回调中的仓库方法接收该次 tx ctx。将其保存到后台任务或在回调返回后复用不属于 Within 的调用协议。worker 和 journal 的独立 bookkeeping 保留目前的专用 ctx。 |
| 预约独立确认与业务同事务 | **保持现状**。邮件预约、资产签发预约须先得到原来的独立确认；资产 Attach/Mark/Detach 则使用当前同客户业务事务。审计沿用其原有两种持久分支。 | 拒绝外层活跃事务中签发可用的邮件/媒体预约，拒绝脱离有效事务修改资产引用。该前置条件只适用于原有这些操作。视频审核及恢复有自己的回调协议。 |
| 未确认、取消、冲突、缺失 | **局部重构**。向 `contracts/infra/transaction` 补充 `ErrCommitUnconfirmed`。Mongo 私有层将 commit 阶段的现有 labeled error（含 wrap）映射为可被 `errors.Is` 判定的中立故障并保留 Unwrap。唯一冲突/条件失配/无记录按真实用例映射，取消和超时保留 ctx cause。 | 审计 `WriteFailure` 检查中立错误，不再在公共代码 duck type `HasErrorLabel`。明确写入未决优先于“可能没写”；真正的用户拒绝不能被普通缺行替换。公开错误不输出 URI、命令、原始文档。 |
| 存储写就绪 | **保持现状**。稳定的 `storage.write-readiness@1` 从选中 pool 的 live check 获得；只读 select 不自动要求写探针。 | 基线是 published handle 上 `Ping(readpref.Primary())`。报告写主节点可达，不承诺每个业务集合的写权限，也不往业务库写一条试探记录。历史 Go Register/Bind 另会贡献 `mongo.primary`，与现行 HTTP `storage.write` 区分。 |

三处真实的事务分支可从下列源码与夹具追到。驱动自身传递 session 的实现细节留在数据库内部；公共 context 的使用规则只有传递请求期限、取消、追踪及正确的事务生命周期。禁止新增 `ctx.Value` 下挂原生 handle、`any` 后断言、包级全局和“缺 context 就自己开池”。[同一客户事务](../../../backend/extensions/system/mongo/internal/session/transaction.go) · [资产独立/同事务双语义](../../../backend/extensions/domains/library/assets/internal/mongo/journal.go) · [邮件预约独立确认](../../../backend/extensions/domains/identity/verification/internal/mongo/challenge/reserve.go) · [分类现状](../../../backend/contracts/infra/audit/event.go) · [就绪消费](../../../backend/extensions/domains/site/probes/extension.go)

视频发布是另一个有意保留的时序。当前 `Review` 由 `ChangeIndex` 在业务事务回调中调用 `Fence`、用独立 bookkeeping 上下文登记 generation，再 `syncIndex(tx, …)`；确认只在持有最外层提交时执行。恢复由 `RestoreIndex → ChangeIndex(Reconcile)` 从主库推导权威结果，worker 在外呼前验证 fence/Owns，完成后 Finish/Fail，已发出但失权时 Recheck。中立化只移固定数据库操作，保留 review/restore 的回调位置、重试、归属及远端不明确认处理。把发布改为事务外独立投送将改变外部可观察顺序，属于另一项设计。 [审核逻辑](../../../backend/extensions/domains/video/videos/internal/publication/review.go) · [恢复逻辑](../../../backend/extensions/domains/video/videos/internal/publication/reconcile.go) · [提交归属](../../../backend/extensions/domains/video/videos/internal/persistence/moderation.go) · [worker](../../../backend/extensions/domains/video/videos/internal/indexworker/worker.go)

## 五、索引、投影与物理写权

1. **局部重构，保留约束强弱。** 本叶私有代码按固定 owner 的原资源取集合。必需唯一索引要满足字段顺序、完整唯一性、非 sparse、无 partial、默认/simple collation；不同索引名可等价，已有冲突或重复数据必须阻止 ready。仅用于读加速的建索引请求在现有指定错误码 13、85、86、171 且 ctx 有效时容忍；列举索引时原处理的 namespace 不存在与其余命令/网络故障分开，不能吞掉任意错误。领域的读写选择仍决定某个准备是否选中。代价是逐个旧索引定义在兼容库实测。[索引规则](../../../backend/extensions/system/mongo/internal/indexes/ensure.go) · [领域收藏夹准备](../../../backend/extensions/domains/library/favorites/internal/store/indexes.go)
2. **重新设计，跨域查询限定到真实投影。** 基线 feed 先用作者集合及 `pendingReview:false` 过滤，再在一个 facet 中计数，页分支 `lookup → skip → limit → unwind → sort → project`。无资料的作者可占窗口但不产生卡片，重复资料可展开；总数不随展开减少，空字段与 null 以及大整数有不同结果。保持 `feed.content-page@1` 的 Page 输入、content DTO，并让视频与资料的逻辑 owner 各自授权所需固定字段。发布源仅给予视频业务已经公开的内容，资料源仅给予 UUID/username/userNickname。读取方不得获任意 pipeline、集合名或可作为写目标的 source。[原投影](../../../backend/extensions/domains/community/feedmongo/internal/store/page.go) · [原 DTO](../../../backend/extensions/domains/community/feedmongo/api/page.go) · [真实行为证据](../../../backend/extensions/domains/community/feedmongo/api/page_test.go)
3. **重新设计，所有者可执行约束。** 跨源查询需要等价单快照时，数据库私有组合操作固定可读集合、字段、谓词及返回形状。同叶的 `system.database.feed-page` 输出定型页事实，`domains.feed.read/BindPage` 向下消费该端，继续提供 `feed.content-page@1`。真实 profile 显式选该读取者，架构守卫按领域授权的固定投影核对系统操作与字段，不让系统主动依赖视频/资料的业务单元。服务选择作者、验证会话和分组权限。每个物理写操作登记一个逻辑 owner；审计事实、修复 ledger、各域集合分别归原权属。沿已选构造函数到最终 Collection 与批量操作核验实际读写；对查询越权字段、未登记的集合、跨域写入、动态名称分别提供拒绝样例。代价是逐项维护交叉 owner 的最小读面。 [feed 组装](../../../backend/extensions/domains/community/feed/extension.go) · [象限方向](../../../backend/tests/arch/quadrant_graph_test.go) · [已有唯一所有者校验](../../../backend/tests/arch/ownership_test.go) · [原只读证明](../../../backend/tests/arch/projection_ownership_test.go)
4. **保持现状，历史编码。** `bson.M/D/A/Raw`、ObjectID、WriteConcern、物理集合名字和 TTL 是现有引擎/存量数据事实，允许在 database/internal 私有实现、针对它的测试与显式兼容样本中出现。JSON 对象/数组、原协议字段和公开 ID 的字节沿用，转换点在返回真实事实时明确映射。成本是保存历史混合类型、缺字段、空数组和边界大数测试。[原解码](../../../backend/extensions/system/mongo/internal/bson/registry.go) · [历史摘要](../../../backend/contracts/infra/naturalkey/digest.go) · [语义核验](06-http-compat.md)

## 六、维护动作与审计落地

**维护。** `system.maintenance.run` 用既有 `Inspection`, `Repair`, `Retention`。inspect/report 只调用对应 owner 的读方法；plan/verify 在 primary snapshot 内以 `Apply:false` 翻页，不能创建索引、采集写租约或修改业务行。apply 才调用 `RunRepairs(ctx, mode, actions)` 领取服务端时间一分钟的 lease，以 `owner/fence/version/digest/status` 和未过期条件保护推进，业务修复与 checkpoint 在同一事务；过时调用返回 `ErrLost`。每批最多 128、16 MiB 原 token 仅在私有解释器恢复为历史 `_id`，支持跨 BSON 类型的比较；旧记录完成态仍会复查。取消、lease busy/lost、定义不兼容、重试一次的并发计数器插入冲突须分别核对原报告。CLI 默认 inspect，支持 inspect/plan/apply/verify/retention 和原选择器，stdout 的有限事实及 stderr 错误保持。持久进度数据继续按旧 ID/版本/指纹解析。收益是运维进程不需任何原生查询描述；成本是三类修复和 16 个读取者需逐个接入真数据。[维护遍历及模式](../../../backend/extensions/system/mongomaintenance/internal/maintenance/run.go) · [lease/围栏](../../../backend/extensions/system/mongomaintenance/internal/migrations/ledger.go) · [事务页](../../../backend/extensions/system/mongomaintenance/internal/migrations/run.go) · [原游标](../../../backend/extensions/system/mongomaintenance/internal/migrations/step.go) · [公开限制](../../../backend/contracts/infra/maintenance/repair.go)

**审计。** 保留平台 `Recorder` 决定事件、引用哈希和关联 ID，保留 auditstore 的 bbolt 文件、容量、重放、告警与 `audit.sink`。建议将目标签名固定在已有 `contracts/infra/audit`，由 `system.database.audit-facts` 提供，`system.auditstore.sink` 通过 `requires audit.destination@1 → in.Destination` 获得。以下方法只暴露配置验证结果、事务状态和固定事实追加；不得外加任意写/删除或索引创建方法。名称与类型为提案。[事件](../../../backend/contracts/infra/audit/event.go) · [原目的地](../../../backend/extensions/system/auditstore/internal/ledger/mongo.go) · [原开关与绑定](../../../backend/extensions/system/auditstore/extension.go)

```go
// package audit
type Destination interface {
    // Ready 在原 sink.Init 阶段完成既有目的地准备，返回所验证的审计库名。
    Ready(context.Context) (string, error)
    // Active 识别已活跃事务，Append 保留同客户校验及其原始错误。
    Active(context.Context) (bool, error)
    // Append 对同一已确认事实幂等，对冲突使用可识别的错误。
    Append(context.Context, Fact) error
}
```

- **准备、权限与目的地隔离，局部重构。** 数据库目的地使用同一 business.Client 派生不同审计库的 primary/majority 访问，保留原 12 秒 sink.Init 预算及顺序。先检查认证、reader 仅能读指定 `audit-facts.find`、writer 无改/删权限，再建立 `expiresAt` 的 0 秒 TTL。可由 sink.Init 调用目的地 Ready，内部实现访问已发布的池并完成原有准备，成功时才打开 journal。Ready 返回的名称沿用原 `destination/database` 值；已有文件按旧字段、比较规则和容量检查直接打开，没有新身份键、授权或升级动作。全空禁用时不打开目的地与文件。收益是可以移除审计叶的原生签名，代价是需复验受限 writer、reader 和现有非空 journal。 [部署权限](../../../backend/extensions/system/auditstore/internal/ledger/permissions.go) · [TTL 与同客户](../../../backend/extensions/system/auditstore/internal/ledger/mongo.go) · [旧目标绑定](../../../backend/extensions/system/auditstore/internal/ledger/journal.go) · [启动预算](../../../backend/extensions/system/auditstore/extension.go)
- **请求场景，保持现状。** 平台 Recorder 先用 `WithTimeout(WithoutCancel(ctx), 2*time.Second)` 调用 Store，保留 correlation、既有会话关联及原来的取消隔离时点。在这个 ctx 上，私有实现检查真实会话是否活跃。活跃事务只 staged，Append 校验同一客户，失败原样保留可供重试的 cause 并由外层事务决定提交。普通分支沿用 750 ms 目的地尝试，原 `errConflict` 明确返回未确认；其他原可入列失败走持久 journal，队满或无法持久化按原结果上报。原代码对重复键的 existing 查询也区分 session 缺席和 active 预查。不可更改取消、失败优先级或允许本地 journal 替 active 业务事务确认。 [当前 recorder](../../../backend/extensions/platform/audit/extension.go) · [当前 staged/queue](../../../backend/extensions/system/auditstore/internal/ledger/store.go) · [有界提交](../../../backend/extensions/system/auditstore/internal/ledger/submit.go) · [原重复比较](../../../backend/extensions/system/auditstore/internal/ledger/mongo.go)
- **重放、时间与幂等，保持现状。** writer 最多 32 个在途，bbolt 需校验私有路径/文件、sync 和容量；监督任务每 2 秒或被唤醒，每批 32，确认目标写入后才删除本地记录。重复 ID 只比既有 ID/correlation/action/actor/object/outcome，相同事件应维持首次确认；冲突保留原记录且报错。Occurred/confirmed 按 UTC 毫秒，expires 从确认日 AddDate(+days)，基于确认而非初次决策时间。进程可在 DB 成功与 journal 删除之间退出，重放必须收敛到一条事实。[时间与幂等](../../../backend/extensions/system/auditstore/internal/ledger/mongo.go) · [成功后移除](../../../backend/extensions/system/auditstore/internal/ledger/replay.go) · [journal 计数](../../../backend/extensions/system/auditstore/internal/ledger/journal.go)
- **控制面的实际消费者，保持现状。** `system.http.log-control` 的私有监听通过 `http.private.log-command` 到 `platform.audit.log-control`，持有级别执行器、可选 recorder 并处理成功/拒绝/回滚。用受限真实账户及 journal 验证 HTTP 改级、事实写入、临时后端中断、重放、恢复后的级别和审计 ID。仅启动内存 sink 无法证明目的地权限、TTL 和 strong/standalone 分支。[监听器](../../../backend/extensions/system/http/log_control.go) · [命令绑定](../../../backend/extensions/platform/audit/log_control.go) · [控制策略](../../../backend/extensions/platform/audit/internal/logcontrol/policy.go)

配置中 11 个 `MONGODB_*` 在对外部署说明中按对应的 `DATABASE_*` 迁移，3 个 `MONGO_MAINTENANCE_*` 对应 `MAINTENANCE_*`；旧名过渡双读、冲突诊断、原解析/优先级按进程表。URI 里的真实协议、连接字符串和 TLS 保留。6 个 `AUDIT_*` 原名沿用，全空禁用；激活时依次校验 database、reader、role、journal 路径、days、capacity。若拆分多个 Load，应让拥有同一兼容校验的纯逻辑在声明允许的键集合内保留首错和字段归属，不能改变受限部署的启动条件。注册无网络、无文件打开；所有资源获得在 host 生命周期内。[旧连接配置](../../../backend/extensions/system/mongo/internal/pool/config.go) · [原审计顺序](../../../backend/extensions/system/auditstore/config.go) · [维护选择条件](../../../backend/extensions/system/mongomaintenance/internal/maintenance/run.go) · [全量配置和别名](07-process-config.md)

## 七、进入实施前的取舍与回滚

| 决策点 | 裁决、可验证反例与回滚线 |
|---|---|
| 历史 Go embedding | **重新设计，需明确批准**。例如 `favorites.RegisterHTTP(... Database, Documents, ...)`、`mongo.Register/Bind` 直接写入旧类型。保留原导入路径及原 Go 函数类型，会强制普通包编译引入 native；仅删标签和保留 ABI 无法同时使标准闭包纯净。推荐受影响调用方固定旧版本，逐符号迁移到中立 Register/ports，发布注明源码破坏。若必须继续在新版本编译旧 Go 客户，则不能宣称收敛通过；不创建永久 shim、另一棵目录或换一个 build tag。HTTP、CLI、数据兼容另行验证。可按原二进制、配置与数据格式回退；未确认能读旧 journal/ledger 前不切换。 [真实 wrapper](../../../backend/extensions/domains/library/favorites/mongo.go) · [系统 wrapper](../../../backend/extensions/system/mongo/extension.go) · [外部签名守卫](../../../backend/tests/arch/native_embedding_test.go) |
| 固定权属 vs 通用数据库 | **保持现状**。按领域现有读写事实建立一一可追踪的声明与实现。拒绝 `OpenCollection(name)`、`Run(query,values)`、把 bson 编成 JSON 再传、返回任意函数/数据库执行业务逻辑；数据库不选择用户、权限、配额、审计 action 或响应文案。若某次真实改造只能通过万能端口连接，应暂缓该叶收口并列出具体依赖。 |
| 验证分层 | **增量补齐**。正例是真实收藏夹双写同一事务、恢复老序号、feed 缺资料分页、真实审计写入/重放、维护抢占后拒绝旧围栏；负例是候选准备失败后读取、跨客户事务、把旧回调 ctx 交给后台、重复准备 rank、物理删 provider、仅删除 public DTO/所选 facts 或错配实际字段、未选写准备却产生索引。分别记录无 tag 业务闭包、含测试闭包、选中 generated imports/profile、host 启停事件、旧数据读写及 HTTP/CLI 证据。设计阶段没有以运行结果代替验收。 [物理删除](../../../backend/tests/arch/favorites_removal_test.go) · [探针替换](../../../backend/tests/arch/storage_readiness_replacement_test.go) · [维护替换](../../../backend/tests/arch/maintenance_action_replacement_test.go) · [后续门禁](08-rollout-gates.md) |

回到[专题总览](README.md)，或继续[生成、选集与架构约束](05-catalog-architecture.md)。
