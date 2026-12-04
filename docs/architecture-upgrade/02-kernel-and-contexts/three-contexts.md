# 三种上下文与强类型绑定

[索引](../README.md) · [生命周期](kernel-primitives.md) · [跨域契约](../03-extension-ecosystem/contract-ownership.md)

| 生命周期 | 谁持有，何时失效 | 允许内容 | 明确的反例 |
|---|---|---|---|
| Binding scope | 生成装配器在一次装配内创建，每 owner 一对受限读写视图，构造完成封存 | 声明过的能力、输入配置快照、静态贡献、校验结果 | handler 持有 Resolver、构造器缓存整个作用域、按用户输入的字符串查服务 |
| Runtime host | 单个 app 的根生命周期至停止 | 资源账本、只读状态、故障通知、任务所有权和取消 | Runtime.DB、Runtime.Resolve、跨 app 的包级默认实例 |
| `context.Context` | 一次请求、任务或回调，作为参数第一项 | 取消、deadline、不可变操作标识、追踪 span、驱动要求的事务/session | 客户端、整份配置、权限服务、HTTP 响应器、注册表放入 Value |

### 绑定 API

现行强类型键由包级泛型函数 NewKey、Provide、Require 操作。装配时 Scope.For 给每一单元受限 Writer/Reader，Finish 检查该 owner 的输出并撤销视图，最终 Seal 封存整次绑定。[键与槽](../../../backend/kernel/bind/key.go) · [按所有者发放视图](../../../backend/kernel/bind/scope.go) · [封存](../../../backend/kernel/bind/seal.go)

`cell[T]` 解决接口值的静态类型被擦除问题。唯一写入口按 `reflect.TypeFor[T]()` 产生槽和对应的 cell，读取时对同一槽取值，因此内部断言有封闭不变量。生产实现对无效视图、零值 key、空名字与同名不同类型报错；生成绑定按所选能力与提供单元创建类型槽。提供接口值时还校验其底层 typed nil。声明中的名字、版本、签名与提供函数生成结果不一致时在启动前失败。多实现需在发行选择处指定，替换普通实现通过换选 profile 提供者完成。写入同一个槽永远报重复。集合贡献单列及排序。所有视图共享一个封存标志，即使复制了 Writer，封存后调用也报错；随后断开存储引用。启动热路径不含反射查找。

域内注入使用普通 Go：例如 `stagingsecrets.RegisterHTTP(cfg, routes, deps)`（[入口与 Ports 类型](../../../backend/extensions/domains/site/stagingsecrets/extension.go)）；Reader、Guard、JSON 在构造期固定，测试用窄接口传 fake。需要延后到 Mongo 初始化的 repository 可存只读 DB 访问器字段；此对象只能取该池就绪的句柄，对象表和写权限都不可见。在 handler/service/repo 出现 `Require`、`*bind.Reader` 或 `Runtime` 字段均应触发守卫。业务主体的认证结果在 handler 到 use case 间当显式参数传递，不在内核定义 UID/UUID。

### 传播样例

1. HTTP 宿主从受监督任务派生 `Server.BaseContext`，请求进入路由器时分配独立的 128 位关联 ID。网络断开和 20 秒路由截止沿 `req.Context()` 传播。命中后，`transport.Dispatch` 更新 Owner、Name，保留 CorrelationID、TraceLink。外层 access 和 recovery 用 `CompletionContext` 读取实际分派结果。未匹配路径和方法协商使用固定操作名。[路由器](../../../backend/extensions/system/http/internal/router/build.go) · [请求操作](../../../backend/contracts/transport/operation.go)
2. 构造器注入本实例的 logger，使用 Context 方法写事件。最终 handler 仅接受登记的操作名及事件允许的字段；访问完成有 method、status、duration，原始 URL、请求正文、任意错误对象不进入输出。独立 host 任务有自己的关联 ID，bus 承接发布者关联。HTTP 和出站使用实例 observer，受信直连来源的 W3C 父级可延续到明确允许的目标。成功探针仅计数。可选的 Zipkin 导出和 Prometheus 抓取见[产品实测](../foundation-review/evidence/03-sdk-isolation.md)。[日志写出](../../../backend/extensions/system/telemetry/internal/logging/handler.go) · [任务监督](../../../backend/kernel/host/supervisor.go)
3. 业务写入使用 `type Transactor interface { Within(context.Context, func(context.Context) error) error }`。Mongo adapter 由同一 client 创建 session，在驱动返回的事务 ctx 中执行整个闭包；所有 repository 参数传 **tx**。驱动 session 透传依靠标准 ctx，不把 session 类型抬入内核。嵌套调用同一事务时使用已传入的 tx，不在内部重新启动事务。不同 client 的 repo 遇到外部 session 报绑定错误；同一次事务不得并发使用 session。当前 Mongo 的 Within 保留 snapshot read concern、primary read preference、majority write concern。[事务实现](../../../backend/extensions/system/database/internal/session/transaction.go)
4. 例如旧 `repo.Feed.Change` 一次写入的多份关系数据，或更改角色时清理关联，传同一 tx；短期跨切片的持久化端口也接 tx。事务提交前不得向内存 bus 发布“已完成”。视频现有索引同步/补偿与邮件投递的失败影响 HTTP 回复，准确时点详见[视频一致性](../01-current-state/video-consistency.md)、[身份底账](../01-current-state/identity-files.md)。驱动可能重试事务闭包，严禁把现有已设计的幂等处理改成无保护的重复外部写入。
5. 请求取消后的显式补偿只在拥有该一致性流程的域里做：新建 `WithoutCancel` 派生、加 3 秒视频或 5 秒验证码撤销上限，不保留已完成的事务 session。若原 ctx 在事务内，保留其关联信息另起干净的上下文，不复用 session。临时任务不得直接用 `Background()` 抹掉请求关联；长期订阅任务从运行根开始，用关联 ID/trace link 衔接两个操作。
