# 资源、监督和失败边界

[索引](../README.md) · [状态机](kernel-primitives.md) · [故障注入实验](../06-migration-and-acceptance/removability-matrix.md)

## 请求失败与领域文案

领域所有者决定对客户端公开的状态、字段和文案。在替换依赖边界，`contracts/infra/fault` 通过标准错误链匹配本域认可的原因。第三方匹配方法异常时按未知处理。真实驱动错误链保留给原事务调用方。宿主故障通道继续处理单元和任务的生命周期。[安全匹配](../../../backend/contracts/infra/fault/match.go) · [验证域错误链](../../../backend/extensions/domains/identity/verification/internal/proof/failure.go)

请求完成时，`transport.Result` 汇总用例、编码器和连接的结果。业务拒绝和依赖故障可以对应相同的公开正文。子调用超时或取消有各自的内部类别，编码失败、实际写出失败和 panic 各有独立的优先级。一个请求向访问观测器交付一个最终结果。完整发行通过实例内的可选绑定关联 v1 JSON writer 和当前请求。[有限结果](../../../backend/contracts/transport/operation.go) · [访问观测](../../../backend/extensions/platform/webpolicy/internal/access/log.go)

## 资源账本

每个宿主实例拥有单独的运行根、失败通知和节点账本；订阅队列由各自的 bus.Topic 实例管理。资源条目标记 owner、节点、Init/Start 阶段、获得序号、清理函数和结果。连接池、listener、消费者 goroutine、队列以及外部 SDK 自建的 transport 分别有确定所有者。借用者仅持有业务所需的窄接口。`outboundhttp` 只关闭自己克隆的池，借用自定义 `RoundTripper` 时不得调用其关闭。Mongo driver 和 SDK 由创建者清理，模板只需释放实例引用。

取得方在 `ResourceScope.Defer` 成功时转交关闭责任。重复名字、已封存 scope、nil closer 导致失败且仍由取得方清理。登记清理后才执行下一次可能失败的操作。例如 Mongo 连接创建后先登记 Disconnect，再 Ping primary 和运行 setup；HTTP 启动受监督的 Serve，Start 返回后登记幂等 Stop；启动或登记失败分别由 listener 或 HTTP 单元清理。[HTTP 单元](../../../backend/extensions/system/http/extension.go) · [监听启动](../../../backend/extensions/system/http/internal/listener/server.go)清理项支持启动中止，幂等封装防止 Shutdown 和 Close 重复归还。初始化完成只发布通过全部检查的句柄，未就绪使用返回具名错误。

## 故障传播与退出

| 起点 | 第一动作 | 下游、退场和错误归属 |
|---|---|---|
| 静态图、声明、绑定冲突 | 汇出 owner、能力、路径及期望类型，退出装配 | 结构预检先于配置源读取，绑定阶段错误先于应用资源初始化。 |
| 初始化中途失败或 panic | 停后继，收集该节点的部分取得项 | 先回滚已尝试的 Start 阶段，再逆拓扑关闭各 Init 阶段，同一节点同阶段 LIFO。原错误为主，清理错误用 `errors.Join` 附加。 |
| 最后 listener 启动失败、抢占端口、启动上下文取消 | 禁止发布 ready，已开的入口先关接入 | 保留仍在使用的底层资源直至消费者退出。成功返回但启动令牌已取消也走全套回滚。 |
| 意外 Serve 返回、关键 worker 退出 | 节点进入 Failed，唤醒 Wait，取消启动或进入 Quiescing | 运行根与失败信号分开，先阻止新工作；已有请求可完成补偿。`http.ErrServerClosed` 在正常关停忽略。 |
| 订阅者失败或队列已满 | `Publish` 返回本次提交给各订阅者的 `Receipt` 和错误。`Stats` 返回各订阅的累计计数与当前健康。 | 消费回调异步执行。`Critical` 决定订阅故障是否唤醒该 Topic 的 `Wait`，`WaitForSpace` 控制入队时是否等待空间。当前 full 没有将 Topic 故障接入 host 的关键任务。[发布回执](../../../backend/kernel/bus/dispatch.go) · [订阅状态与 Wait](../../../backend/kernel/bus/topic.go) |
| 收到 SIGTERM/Interrupt | cmd 唤醒发行的 Wait，host 开始 Quiescing | 反向调 Quiesce，暂停生产者，等待已接的请求和任务。有 Topic 的使用方负责 Drain。full 默认按依赖检查作答并比较 host 状态，显式启用严格模式时在排空阶段返回 503；应用逆序释放资源后取消运行根。 |
| 某个 closer 超时或 panic | 给诊断标注 owner、资源、阶段 | 继续其余可释放项；按总期限终止等待，上报仍占用资源与活跃数量；进程退出交给外层 supervisor。 |

资源账本按条目释放一次。HTTP 的 Quiesce 和登记的 closer 都会走幂等 Stop。先让 **所有** 已启动入口暂停并排空，之后逆拓扑撤销 Start 取得的资源，再逆拓扑撤销 Init 取得的资源；这样消费者停止前始终能用提供者。资源账本同样保留中途失败节点已登记的条目。对不会阻塞请求但拥有后台扫描的任务，Quiesce 停止生产，已受理的工作使用原 ctx 在宽限期内结束。统一截止时间限制全部阶段，分项 budget 截断到剩余总时间。独立的 `context.WithTimeout(context.WithoutCancel(startCtx), budget)` 仅用于补偿和释放。若用户回调忽略 ctx，不能安全地强杀 Go goroutine；到总期仍有使用者的资源不报告整洁关闭，保留超时诊断供进程重启。不可把进程内 recover 当作保护共享内存、恶意插件、死锁、OOM 或进程崩溃的边界。需要真正隔离的外部执行器通过独立进程、传输协议和部署监督接入。

## 后台任务与有界事件

Topic、Offer、Subscriptions、Options、Receipt 和 Stats 的公开字段见 [bus/topic.go](../../../backend/kernel/bus/topic.go)。每个 Topic 属于其创建实例；Ordered 要求单 worker，Critical 与 WaitForSpace 分别处理故障和背压。

注册符号只得到 `Subscriptions[Payload]`，产生事件的对象只注入 `Offer[Payload]`。装配器不向运行对象暴露订阅列表。启动时拒绝重复订阅、容量或 Workers 小于 1、声明“按主题保持顺序”却选并发 workers 的组合。健康事件引发的观测错误只更新快照和计数；同一事件源不得循环产生自身的降级事件。

`TaskScope.Go` 为节点登记唯一任务名，先计数再启动，自带派生取消与 panic 转错。拒绝停止后新任务。不同 app 实例不可共享计数器或通道。关键任务非预期返回为 fatal；短任务显式按一次性完成分类。退出等待任务确认，`Wait` 保留首个致命 cause，后续错误归并。对有重试语义的外部消费，由适配器声明幂等键、次数、截止时间和退避；内核不自动重启有副作用的工作。

`bus` 以泛型自由函数形成强类型主题，订阅在绑定期声明 owner、事件版本、容量、工作协程数和失败策略。发布复制不可变载荷，只接受值语义或由发布边界复制可变字段。每订阅必须显式设置 Workers；Ordered 要求单 worker，跨订阅无顺序保证。若需业务同步判断，调用显式接口。发布有两种显式策略：在调用方 deadline 内等待容量，或立即报告订阅 ID 与 `ErrFull`。多订阅的回执列出每项 accepted/full/stopped，调用方不得因部分成功盲目重发全部。关键事实若需跨进程至少一次投递，另走持久 outbox + 幂等消费的扩展位。当前内存通知只有入队确认，不保证进程崩溃后可恢复。

排空先封存订阅并拒绝新发布，在互斥保护下登记/撤销进行中的发送，待发送归零后由唯一 owner 关 channel。按 deadline 消费已接受事件，超期取消 worker，报未处理数。worker 不继承 HTTP 请求或 Mongo session，取自其运行根的新 ctx，仅显式复制事件 ID、操作关联和追踪 link。指标只记录类别与数量。验收以容量一、两个争用发布者、关停竞态、订阅 panic、长阻塞和双实例互不串号为最小集合。
