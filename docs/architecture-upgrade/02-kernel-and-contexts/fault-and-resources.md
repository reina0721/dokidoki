# 资源、监督和失败边界

[索引](../README.md) · [状态机](kernel-primitives.md) · [故障注入实验](../06-migration-and-acceptance/removability-matrix.md)

## 资源账本

每个宿主实例拥有单独的运行根、失败通知、节点账本和事件队列。资源条目标记 owner、节点、Init/Start 阶段、获得序号、清理函数和结果。连接池、listener、证书的临时私钥、消费者 goroutine、队列以及外部 SDK 自建的 transport 分别有确定所有者。借用者仅持有业务所需的窄接口。`outboundhttp` 只关闭自己克隆的池，借用自定义 `RoundTripper` 时不得调用其关闭。Mongo driver 和 SDK 由创建者清理，模板只需释放实例引用。

取得资源的同一回调先挂 `defer` 本地兜底，再登记 `ResourceScope.Defer`，登记成功即转交唯一关闭责任。重复名字、已封存 scope、nil closer 导致失败且仍由取得方清理。登记清理后才执行下一次可能失败的操作。例如 Mongo 连接创建后先登记 Disconnect，再 Ping primary 和运行 setup；监听成功后立刻登记 Close，再开始 Serve。清理项支持启动中止，幂等封装防止 Shutdown 和 Close 重复归还。初始化完成只发布通过全部检查的句柄，未就绪使用返回具名错误。

## 故障传播与退出

| 起点 | 第一动作 | 下游、退场和错误归属 |
|---|---|---|
| 静态图、声明、绑定冲突 | 汇出 owner、能力、路径及期望类型，退出装配 | 无 I/O、无回滚，无密钥值输出。 |
| 初始化中途失败或 panic | 停后继，收集该节点的部分取得项 | 先回滚已尝试的 Start 阶段，再逆拓扑关闭各 Init 阶段，同一节点同阶段 LIFO。原错误为主，清理错误用 `errors.Join` 附加。 |
| 最后 listener 启动失败、抢占端口、启动上下文取消 | 禁止发布 ready，已开的入口先关接入 | 保留仍在使用的底层资源直至消费者退出。成功返回但启动令牌已取消也走全套回滚。 |
| 意外 Serve 返回、关键 worker 退出 | 状态 failed，唤醒 Wait、取消启动或通知停机 | 运行根与失败信号分开，先阻止新工作；已有请求可完成补偿。`http.ErrServerClosed` 在正常关停忽略。 |
| 可选订阅者失败或订阅队列已满 | 记录 owner、topic 和计数，订阅变 degraded | 不影响无依赖的扩展。关键队列声明强制背压，拒绝交付或提升为关键故障。必需提供者失效时按图标记依赖不可用。 |
| 收到 SIGTERM/Interrupt | cmd 请求关停，ready 立即清除 | 反向调 Quiesce，暂停生产者，等待已接的请求和任务。关闭/排空订阅后逆序释放资源，最终取消运行根。 |
| 某个 closer 超时或 panic | 给诊断标注 owner、资源、阶段 | 继续其余可释放项；按总期限终止等待，上报仍占用资源与活跃数量；进程退出交给外层 supervisor。 |

同一资源的关闭函数只调一次。先让 **所有** 已启动入口暂停并排空，之后逆拓扑撤销 Start 取得的资源，再逆拓扑撤销 Init 取得的资源；这样消费者停止前始终能用提供者。部分失败节点也在两个日志中。对不会阻塞请求但拥有后台扫描的任务，Quiesce 停止生产，已受理的工作使用原 ctx 在宽限期内结束。统一截止时间限制全部阶段，分项 budget 截断到剩余总时间。独立的 `context.WithTimeout(context.WithoutCancel(startCtx), budget)` 仅用于补偿和释放。若用户回调忽略 ctx，不能安全地强杀 Go goroutine；到总期仍有使用者的资源不报告整洁关闭，保留超时诊断供进程重启。不可把进程内 recover 当作保护共享内存、恶意插件、死锁、OOM 或进程崩溃的边界。需要真正隔离的外部执行器通过独立进程、传输协议和部署监督接入。

## 后台任务与有界事件

在 `kernel/bus` 中使用参数化类型配合普通方法：同一个 Topic 的发布和订阅共享同一个 `T`，每次 app 构造创建新的主题实例。以下为目标 Go 声明，主题的具体调度器实现这些接口。

```go
type Outcome struct { Subscriber, Result string }
type Receipt struct { Deliveries []Outcome }
type Offer[T any] interface {
    Publish(context.Context, T) (Receipt, error)
}
type Consumer[T any] func(context.Context, T) error
type Options struct {
    Owner, ID string
    Capacity, Workers int
    WaitForSpace bool
    Critical bool
}
type Subscriptions[T any] interface {
    Subscribe(Options, Consumer[T]) error
}
```

注册符号只得到 `Subscriptions[Payload]`，产生事件的对象只注入 `Offer[Payload]`。装配器不向运行对象暴露订阅列表。启动时拒绝重复订阅、容量或 Workers 小于 1、声明“按主题保持顺序”却选并发 workers 的组合。健康事件引发的观测错误只更新快照和计数；同一事件源不得循环产生自身的降级事件。

`TaskScope.Go` 只在存活的节点登记唯一任务名，先计数再启动，自带派生取消与 panic 转错。拒绝停止后新任务。不同 app 实例不可共享计数器或通道。关键任务非预期返回为 fatal；短任务显式按一次性完成分类。退出等待任务确认，`Wait` 保留首个致命 cause，后续错误归并。对有重试语义的外部消费，由适配器声明幂等键、次数、截止时间和退避；内核不自动重启有副作用的工作。

`bus` 以泛型自由函数形成强类型主题，订阅在绑定期声明 owner、事件版本、容量、工作协程数和失败策略。发布复制不可变载荷，只接受值语义或由发布边界复制可变字段。每订阅默认单 worker 保序，跨订阅无顺序保证。若需业务同步判断，调用显式接口。发布有两种显式策略：在调用方 deadline 内等待容量，或立即报告订阅 ID 与 `ErrFull`。多订阅的回执列出每项 accepted/full/stopped，调用方不得因部分成功盲目重发全部。关键事实若需跨进程至少一次投递，另走持久 outbox + 幂等消费的扩展位。当前内存通知只有入队确认，不保证进程崩溃后可恢复。

排空先封存订阅并拒绝新发布，在互斥保护下登记/撤销进行中的发送，待发送归零后由唯一 owner 关 channel。按 deadline 消费已接受事件，超期取消 worker，报未处理数。worker 不继承 HTTP 请求或 Mongo session，取自其运行根的新 ctx，仅显式复制事件 ID、操作关联和追踪 link。指标只记录类别与数量。验收以容量一、两个争用发布者、关停竞态、订阅 panic、长阻塞和双实例互不串号为最小集合。
