# 微内核原语与生命周期

[← 上一篇：模块与发行架构](overview.md) · [文档首页](../README.md) · [下一篇：单叶自治与具名扩展协议 →](extension-autonomy.md)

[`backend/kernel/`](../../kernel/go.mod) 是整个后端的执行底座，除 Go 标准库外无任何外部依赖。它只理解五种抽象：**节点与有向边（`graph`）、强类型短寿命绑定槽（`bind`）、宿主状态机与资源账本（`host`）、不可变操作标识（`operation`）以及实例级有界事件总线（`bus`）**。

---

## 一、从扩展声明到确定性拓扑计划（`graph` + `assemble`）

装配器 [`extensions/assemble`](../../extensions/assemble/plan.go) 将发行选集中的单元声明翻译为微内核 [`graph`](../../kernel/graph/graph.go) 的节点与带原因的有向边：

1. **边推导规则**：
   - **能力依赖边**：消费者声明 `requires: cap@major` 时，建立 `provider → consumer` 有向边；`optional: true` 仅在提供者同时入选当前选集时建边。
   - **集合贡献顺序边**：若接收槽声明 `afterContributors: true`（例如 HTTP 路由接收器或 `platform.expression.renderer`），则建立 `contributor → receiver` 边，确保所有贡献提交完毕后接收器才初始化；反之，被动准备槽（如 `datastore.schemas`）不设 `afterContributors`，由对应存储协调器在自身 `Init` 内按消费者作用域主动调度各叶建表与索引准备，避免循环依赖。
   - **显式时序边**：`after` 在目标未入选时直接报错；`afterIfSelected` 仅在双方均入选当前发行时建立前驱约束。
2. **确定性拓扑排序与环证据还原**：
   - 内核对节点 ID 与边集合规范化排序后，使用带最小堆（Min-Heap）的 **Kahn 算法**（[`sort.go`](../../kernel/graph/sort.go)）产出唯一确定的执行序列——即便把文件系统遍历顺序完全反转，产出的计划与诊断也逐字节一致。
   - 若存在未出列节点，内核在余图内通过确定性 DFS（[`cycle.go`](../../kernel/graph/cycle.go)）精确还原一条包含具体节点与依赖原因的闭合环证据（如 `A --requires(x@1)--> B --after--> A`），在读取任何业务配置或打开网络连接之前直接阻断启动。

---

## 二、三种上下文的严格职责边界

系统严格隔离装配期、实例运行期与单次请求/任务期的上下文，严禁混用或跨期持有引用：

| 上下文类型 | 持有者与存活窗口 | 允许承载的内容 | 静态守卫强制拦截的反模式 |
|---|---|---|---|
| **Binding Scope**（[`kernel/bind`](../../kernel/bind/scope.go)） | 仅在 `assemble.Build` 装配阶段存活；装配器为每个单元签发受限 `Writer`/`Reader`，全部构造完成后立即调用 [`Seal`](../../kernel/bind/seal.go) 永久封存并断开底层引用。 | 已声明的强类型能力值、私有配置快照、受限集合贡献 Sink。 | 在 HTTP Handler、业务 Service 或 Repository 字段中保存 `*bind.Reader`、服务定位器 `Resolve(string)` 或封存后继续读写槽位。 |
| **Runtime Host**（[`kernel/host`](../../kernel/host/app.go)） | 单个应用实例从 `host.New` 到 `Stop` 返回的完整生命周期；支持同一进程内并行启动多个互不干扰的独立实例。 | 节点状态表、资源清理账本（`ResourceScope`）、受监督任务组（`TaskScope`）、只读健康快照 `View`。 | 包级全局单例（`var defaultApp`、`var globalMap`）、跨实例共享可变计数器或将数据库句柄挂在宿主对象上。 |
| **`context.Context`**（标准库 + [`kernel/operation`](../../kernel/operation/context.go)） | 单次 HTTP 请求、单次后台任务迭代或一次数据库事务回调，始终作为函数首个参数显式传递。 | 取消信号、截止时间（Deadline）、不可变操作元信息（`Owner`/`Name`/`CorrelationID`/`TraceLink`）、语言回退链（`transport.AcceptedLocales`）、数据库驱动事务会话。 | 业务叶直接调用 `context.WithValue` / `ctx.Value`（由 `thin_entry_test.go` 封禁），或通过 `ctx` 暗传 Logger、Config、HTTP Responder、权限客户端。 |

### 强类型绑定槽原理（零运行期反射查找）
`bind.NewKey[T](name, major)` 利用 `reflect.TypeFor[T]()` 在装配期建立具名类型槽 `cell[T]`（[`key.go`](../../kernel/bind/key.go)），并在 `Provide` 时校验接口底层非 `typed nil`。构造一旦完成，所有依赖均已成为各业务对象的普通 Go 结构体字段——**请求处理与任务运行热路径上 0 次反射查找、0 次哈希表锁竞争**。

---

## 三、宿主状态机、屏障与资源逆序回收（`host`）

```mermaid
stateDiagram-v2
    [*] --> Bound: assemble.Build 静态预检与纯构造通过
    Bound --> Initializing: host.Start 沿正拓扑逐节点 Init
    Initializing --> Starting: 全体节点越过 Init 屏障
    Starting --> Ready: 全体必需节点完成 Start
    Starting --> Degraded: 可选非关键观察节点降级
    Ready --> Quiescing: 收到 SIGTERM 或关键任务失败
    Degraded --> Quiescing: 收到关停信号
    Initializing --> RollingBack: 任一节点 Init 失败或取消
    Starting --> RollingBack: 任一必需节点 Start 失败
    Quiescing --> Stopping: 入口停止接新流量并排空在途工作
    Stopping --> Stopped: 逆拓扑 + 同节点 LIFO 释放全部资源
    RollingBack --> Stopped: 逆序回收已取得的部分资源
```

### 1. 资源账本（`ResourceScope.Defer`）
- **先登记后执行下一步**：单元在 `Init` 或 `Start` 中每取得一项底层资源（如打开数据库连接池、绑定监听套接字），必须立即调用 `ResourceScope.Defer(name, closer)` 移交关闭责任（[`resources.go`](../../kernel/host/resources.go)），然后再执行下一步可能失败的操作（如 `Ping` 主库或运行索引准备）。
- **两阶段逆序释放**：关停或中途回滚时，宿主严格遵循 **“先让所有已启动入口执行 `Quiesce` 停止接新活并排空 → 再逆拓扑顺序执行各节点 `Start` 阶段登记的释放函数 → 最后逆拓扑顺序执行各节点 `Init` 阶段登记的释放函数（同一节点同阶段内按 LIFO 逆序）”**。这保证了业务消费者协程完全退出之前，其依赖的数据库连接池与出站 HTTP 池始终处于可用状态。

### 2. 任务监督与事务/补偿上下文纪律
- **受监督协程（`TaskScope.Go`）与单次模式（`OneShot`）**：后台任务必须在所属单元登记唯一名称（[`supervisor.go`](../../kernel/host/supervisor.go)），自动接入实例取消根与 Panic 捕获转错；关键任务非预期退出将主动触发宿主进入 `Quiescing` 安全停机。常驻监听与定时同步任务可挂接于 `Unit.Background`，当运维或离线命令经 `assemble.RunOnce` 以 `host.Options{OneShot: true}` 启动时自动跳过 `Background` 步骤。
- **事务透传与归属防火墙**：单叶写操作通过 [`transaction.Transactor`](../../contracts/infra/transaction/transaction.go) 的 `Within(ctx, func(txCtx context.Context) error)` 执行，仓储层方法一律使用回调给出的 `txCtx`，同一扩展叶内的嵌套调用自动复用同一事务会话；跨扩展叶共享底层数据库事务由归属隔离防火墙直接拦截（返回 `ErrCrossOwnerTransaction`），且**严禁在事务提交确认前向内存总线发布已完成事件**。
- **取消后的有界补偿**：当客户端中途断开导致请求 `ctx` 取消、但业务域需执行显式回滚/撤销补偿时，仅允许在拥有该流程的域内使用 `context.WithoutCancel(reqCtx)` 配合严格短超时（如 3–5 秒）派生补偿上下文，既保留原请求 `CorrelationID` 审计链路，又防止无限挂起。

---

## 四、实例级有界进程内总线（`bus`）

[`kernel/bus`](../../kernel/bus/topic.go) 提供与具体宿主实例生命周期绑定的强类型泛型发布/订阅通道：
- **所有权隔离**：注册期仅向订阅方暴露只写注册口 `Subscriptions[Payload]`，向发布方仅注入只发端口 `Offer[Payload]`，运行期任何组件均无法遍历或篡改他方订阅表。
- **显式背压与顺序约束**：每个订阅者必须显式声明队列容量、`Workers >= 1`、`Ordered`（要求单 Worker）、`Critical`（故障是否升级为关键错误）与 `WaitForSpace`（满队时等待调用方 Deadline 还是立即返回 `ErrFull`）。
- **确定性排空**：关停排空（[`drain.go`](../../kernel/bus/drain.go)）时先封存主题拒绝新发布，等待在途发送归零后关闭底层队列，并在截止时间内排空已入队消息；Worker 协程始终从宿主运行根派生独立上下文，绝不窃取或延长某次 HTTP 请求连接与数据库事务会话的寿命。

---

[← 上一篇：模块与发行架构](overview.md) · [文档首页](../README.md) · [下一篇：单叶自治与具名扩展协议 →](extension-autonomy.md)
