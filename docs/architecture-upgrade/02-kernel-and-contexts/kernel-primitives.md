# 可独立运行的微内核

[总览](../README.md) · [资源监督](fault-and-resources.md) · [装配与执行上下文](three-contexts.md)

## 内核暴露什么

`graph` 接受节点与有理由的有向边。`bind` 提供签名校验与短期绑定槽。`host` 接收已构好的执行计划，推进状态并负责归还资源。`operation` 只在上下文保存小值的副本。`bus` 是可由实例持有的通知分发器。每个包均能以标准库为唯一导入集合独立测试。协议层向这些执行原语翻译扩展声明，内核无需知道有四类目录、Mongo、HTTP、Cookie、权限、产品路由或环境变量。

下列为目标 `host` 包公开面的一组 Go 类型声明；`context` 为标准库，构造、调度和状态转移实现在对应文件。薄入口接收节点而不加载任何扩展包。

```go
type StopFunc func(context.Context) error
type ResourceScope interface {
    Defer(name string, close StopFunc) error
}
type TaskScope interface {
    Go(name string, critical bool, run func(context.Context) error) error
}
type Step func(context.Context, ResourceScope, TaskScope) error

type Unit struct {
    ID      string
    Init    Step
    Start   Step
    Quiesce StopFunc
}
type Edge struct { From, To, Reason string }
type Plan struct { Units []Unit; Edges []Edge }
type Snapshot struct { ID, State, Health string }
type View interface { Snapshot() []Snapshot; Done() <-chan struct{} }
```

`From` 表示供给者或需先完成的前驱。`Unit` 可只有元信息，可把纯数据能力随构造器绑定，无需伪造空回调。`Quiesce` 只代表停止接收新工作。通用释放操作在取得资源时通过 `Defer` 登记，支持一次初始化内取得多个资源。`host.New(plan, options)` 拷贝计划、验证函数和选项，`Start(ctx) error`、`Wait(ctx) error`、`Stop(ctx) error` 分别实现启动、等待信号或致命状态、收敛释放。`View` 只返快照副本，不提供查对象接口。健康快照中的原因归因到 owner、阶段和类别。

## 从声明得出拓扑

1. 发现器按稳定路径解析元信息，整棵扩展树检查重复 ID。发行显式选择启用集合。只对入选集合解析所需能力。一个能力由命名空间、名字、主版本、Go 类型指纹确定；小版本范围与多提供者策略在协议层校验。普通单值槽要求唯一提供者。集合贡献按类型和命名空间编组，每项有 owner 与本地唯一 ID。
2. 对每个已选且需要的提供者加边 `provider → consumer`，记录 `consumer.requires(cap@major)`。可选项只在已选匹配提供者时建边。排序约束使用显式 `After`，引用未选目标时，严格约束报错，条件约束仅对双方都入选生效。环境、文件遍历顺序与 Fx value group 顺序均不参与计算。未声明的获取或贡献在绑定前后两次比对中拒绝。
3. 能力依赖、入口就绪和被动贡献要区分。声明索引或路由只提交描述符/工厂；存储可以承接域贡献而不以域的运行时作为启动前置。域 repository 依赖存储，HTTP 服务的开放节点依赖已选路由所属域就绪。若同一 owner 提供宿主和消费贡献，拆为以 owner 为前缀的 `prepare` 与 `accept` 两个执行节点。静态贡献接收不构成反向运行边。例：`mongo.pool → videos.runtime → http.accept`，索引回调在 `mongo.pool` 私有初始化内执行，只接当前候选 DB；不得通过域的运行时回读 pool。
4. 合并等价边并保留诊断理由。校验空 ID、自环、缺前驱、重复 owner、模糊提供者，报告发行/消费者/能力/候选者。Kahn 算法用按稳定 ID 的最小堆择取零入度节点。删除出边并递减入度。成功条件为出列数等于节点数。余图按 ID 再做有色 DFS，用父边还原一条封闭环，如 `a —needs:q→ b —after→ a`；不以余图中所有阻塞点充作环。排序后输出诊断边，时间上界 `O((V+E) log V)`，空间 `O(V+E)`。同输入、反转发现顺序应产生完全相同计划与报错文本。
5. 生成的构造函数短暂使用绑定槽，先验证图再做纯构造，每个 owner 得到的依赖直接成为对象字段。需要数据库的构造器接受限的 pool 接口；Mongo 单元负责在自己的 Init 完成连接与准备，在依赖者的 Init 前发布就绪句柄。若依赖实际在 Start 才就绪，消费者把首次调用放在其 Start，由执行边保证前后关系。模块顶级变量不缓存实例，构造期不开端口、不连数据库、不发邮件。产品配置来源的读取是预检后的显式输入阶段，详见[贡献协议](../03-extension-ecosystem/contribution-protocol.md)。

## 状态流转与屏障

| 作用域 | 转移与触发 | 允许副作用或失败结果 |
|---|---|---|
| 发现/发行 | Declared → Selected → Validated | 仅读描述与检查图。缺能力、错版本、重复项、环在此终止。 |
| 装配 | Validated → Bound | 构造具体对象与纯贡献，校验签名、集合和精确入口清单，封存绑定作用域。 |
| 初始化 | Bound → Initializing → Initialized | 沿正拓扑逐个 Init。每次取得资源立即登记关闭。索引/模板/私有依赖预热成功后才能越过全体初始化屏障。 |
| 启动 | Initialized → Starting → Ready | 正拓扑逐个 Start。先依赖后消费者；HTTP 在私有 prepare 构建路由，accept 最后监听。任务发行没有路由阶段。只有全部必需节点已就绪才发布全局 ready。 |
| 关停 | Ready → Quiescing → Stopping → Stopped | 并发 Stop 共享同一个完成结果，逐步关入口、排空、释放。 |
| 异常 | Initializing/Starting → Failed → RollingBack → Stopped | 失败节点已登记资源也要回收。原因与清理失败同时返回。ready 前收到取消等同启动失败。 |
| 运行异常 | Ready → Degraded 或 Quiescing | 可选观察任务可降级。关键任务交给 supervisor 发起全局停止。 |

`used` 和状态锁拒绝重复 Start，Stop 可在未启动或部分启动时调用。同一实例启动失败后创建新宿主重试。状态锁只保护转移/日志，不跨用户回调持锁；自有串行调度协程按结果提交状态。启动期间的 Stop 先取消启动令牌，再等待同一回滚结果。没有启动回调的节点也由调度器标记完成。只在 Start 成功与重新检查调用方取消之间提交就绪，防止最后一个回调成功时的取消丢失。

**评审反例**：若把 `MountRoutes` 置于 `Unit`，独立的计时任务就要伪造传输概念。若把“系统→平台→域→集成”写成排序规则，域的同步签名器会晚于消费者启动。这两种依赖均应由独立宿主和缺边测试拦截。
