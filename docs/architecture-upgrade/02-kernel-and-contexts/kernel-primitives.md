# 可独立运行的微内核

[总览](../README.md) · [资源监督](fault-and-resources.md) · [装配与执行上下文](three-contexts.md)

## 内核暴露什么

`graph` 接受节点与有理由的有向边。`bind` 提供签名校验与短期绑定槽。`host` 接收已构好的执行计划，推进状态并负责归还资源。`operation` 只在上下文保存小值的副本。`bus` 是可由实例持有的通知分发器。内核模块的外部依赖限于标准库。产品装配器将扩展声明翻译为执行计划，内核无需知道有四类目录、Mongo、HTTP、Cookie、权限、产品路由或环境变量。

公开签名见 [host.Unit、Plan、Step 与只读 View](../../../backend/kernel/host/app.go) 和 [graph.Edge](../../../backend/kernel/graph/graph.go)。Unit 除 Init、Start、Quiesce 外还声明 InitBudget，完整发行汇总各单元的初始化预算。View 的两个方法是 Snapshot 和 Done。

`From` 表示供给者或需先完成的前驱。`Unit` 可只有元信息，可把纯数据能力随构造器绑定，无需伪造空回调。`Quiesce` 只代表停止接收新工作。通用释放操作在取得资源时通过 `Defer` 登记，支持一次初始化内取得多个资源。`host.New(plan, options)` 拷贝计划、验证函数和选项，`Start(ctx) error`、`Wait(ctx) error`、`Stop(ctx) error` 分别实现启动、等待信号或致命状态、收敛释放。`View` 提供快照副本和停止通知。健康快照中的原因归因到 owner、阶段和类别。

## 从声明得出拓扑

1. 发现器遍历扩展树并检查重复 ID。发行显式选择单元，装配器用能力全名与主版本组成选择键（如 `name@major`），再按消费者的次版本范围及 profile 的提供者选择筛出唯一匹配。生成绑定将提供者的 Go 值赋给消费者参数，绑定槽记录名字、主版本与实际 Go 类型。集合以 `slot@major` 定位唯一接收单元，贡献项归提交单元及其声明 ID。[能力与集合解析](../../../backend/extensions/assemble/plan.go) · [类型化绑定槽](../../../backend/kernel/bind/key.go)
2. 对每个已选且需要的提供者加边 `provider → consumer`，记录 `consumer.requires(cap@major)`。可选项只在已选匹配提供者时建边。排序约束使用显式 `After`，引用未选目标时，严格约束报错，条件约束仅对双方都入选生效。环境、文件遍历顺序与 Fx value group 顺序均不参与计算。未声明的获取或贡献在绑定前后两次比对中拒绝。
3. 能力依赖、入口就绪和被动贡献要区分。声明索引或路由只提交描述符/工厂；存储可以承接域贡献而不以域的运行时作为启动前置。域 repository 依赖存储，HTTP receiver 在声明中使用 afterContributors，让贡献者成为前驱；Mongo setup receiver 没有该标记，因此没有从 setup 贡献者指向池的生命周期边。索引回调在 `mongo.pool` 私有初始化内执行，只接当前候选 DB；不得通过域的运行时回读 pool。
4. 装配器合并同一对节点的约束，保留各条理由。内核按节点 ID 与边的起点、终点、理由排序，校验端点后计算入度。Kahn 算法用最小堆选择零入度节点，若仍有节点未出列，按确定顺序在余图内用 DFS 还原一条具体的闭合环。反转发现顺序应得到相同计划与诊断。[邻接表](../../../backend/kernel/graph/graph.go) · [拓扑排序](../../../backend/kernel/graph/sort.go) · [带原因的环](../../../backend/kernel/graph/cycle.go)
5. 生成的构造函数短暂使用绑定槽，先验证图再做纯构造，每个 owner 得到的依赖直接成为对象字段。需要数据库的构造器接受限的 pool 接口；Mongo 单元负责在自己的 Init 完成连接与准备，在依赖者的 Init 前发布就绪句柄。若依赖实际在 Start 才就绪，消费者把首次调用放在其 Start，由执行边保证前后关系。模块顶级变量不缓存实例，构造期不开端口、不连数据库、不发邮件。产品配置来源的读取是预检后的显式输入阶段，详见[贡献协议](../03-extension-ecosystem/contribution-protocol.md)。

## 状态流转与屏障

| 作用域 | 转移与触发 | 允许副作用或失败结果 |
|---|---|---|
| 发现/发行 | Declared → Selected → Validated | 仅读描述与检查图。缺能力、错版本、重复项、环在此终止。 |
| 装配 | Validated → Bound | 构造具体对象与纯贡献，校验签名、集合和精确入口清单，封存绑定作用域。 |
| 节点初始化 | 节点由 Bound 经 Initializing 到 Initialized；宿主保持 Initializing | 沿正拓扑逐个 Init。每次取得资源立即登记关闭。索引/模板/私有依赖预热成功后才能越过全体初始化屏障。 |
| 节点与宿主启动 | 节点由 Initialized 转入 Starting；宿主从 Initializing 转入 Starting。启动完成后发布 Ready，带降级故障时可发布 Degraded | 正拓扑逐个 Start。先依赖后消费者；HTTP 在绑定期编完路由，accept 的 Start 打开 listener。任务发行没有路由阶段。只有全部必需节点已就绪才发布全局 ready。 |
| 关停 | Ready → Quiescing → Stopping → Stopped | 并发 Stop 共享同一个完成结果，逐步关入口、排空、释放。 |
| 异常 | 节点进入 Failed，应用进入 RollingBack 并最终 Stopped | 失败节点已登记资源也要回收。原因与清理失败同时返回。ready 前收到取消等同启动失败。 |
| 运行异常 | Ready → Degraded 或 Quiescing | 可选观察任务可降级。关键任务交给 supervisor 发起全局停止。 |

Start 在状态锁内只接受 Bound，Stop 可在未启动或部分启动时调用。同一实例启动失败后创建新宿主重试。状态锁只保护转移/日志，不跨用户回调持锁；Start 串行推进节点，阶段回调在受保护的 goroutine 内执行。启动期间的 Stop 先取消启动令牌，再等待同一回滚结果。没有启动回调的节点也由调度器标记完成。只在 Start 成功与重新检查调用方取消之间提交就绪，防止最后一个回调成功时的取消丢失。

**评审反例**：若把 `MountRoutes` 置于 `Unit`，独立的计时任务就要伪造传输概念。若把“系统→平台→域→集成”写成排序规则，域的同步签名器会晚于消费者启动。这两种依赖均应由独立宿主和缺边测试拦截。
