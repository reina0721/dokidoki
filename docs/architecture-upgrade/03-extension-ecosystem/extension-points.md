# 完整扩展位与一期交付边界

[总览](../README.md) · [贡献协议](contribution-protocol.md) · [实施里程碑](../06-migration-and-acceptance/phased-roadmap.md)

这套协议面向不同后端产品。DokiDoki 的全量发行只是其中一个消费者。下表中“一期”指 P1–P6 的实装和对应验收；“预留”是本蓝图作出的接口、时序、所有权与启用条件约定。后续扩展沿同一条发现、选择、绑定和生命周期路径进入系统。第一期为预留位建立协议说明与契约样例，不交付返回成功的空适配器、不强制启动无消费者的组件。

| 扩展位与所有权 | 跨边界形状与时序承诺 | 一期真实实现 | 后续进入条件与独立验证 |
|---|---|---|---|
| 多形态宿主与任务入口，系统级或独立发行 | `host.Unit` + `TaskScope.Go`；任务签名 `func(context.Context) error`。`catalog/minimal` 编译包只选自身所需能力。启动、背压、就绪和停机沿同一状态机。 | 生产 server、无 HTTP 的独立任务验收宿主 | 队列消费、定时 worker、一次性 CLI 各建自己的发行和薄入口。worker fixture 处理一项任务，退出携带 cause；新命令不得 import 服务器清单。 |
| 新传输、协议编解码，系统/公开传输协议 | 每种 transport 定义自己的入口描述及 contribution key；`Codec` 约定媒体类型与读写限额，宿主消费对应多值集合。路由无关的业务用例由构造注入。 | HTTP/chi 及现有 JSON、文本、空响应、HEAD/TUS | RPC、消息消费端可用 `Handle(context.Context, Request) (Reply,error)` 型端口；定义独立协议与版本。给相同用例绑定两种传输，移除 HTTP 后另一宿主照常装配。 |
| 私有配置段、远程配置和重载，系统 | 选定 owner 的静态键集合，`Lookup(key) (string,bool)`；预留 `Watch(ctx, apply func(Revision) error) error`。Revision 是同一 owner 的不可变版本快照。 | env/.env 冻结、各扩展私有 parse/校验 | 实现文件监听或远程配置时，先校验新值，成功原子发布，失败保留旧 revision 并报告。连接迁移需显式资源轮换；密钥禁止广播。 |
| 日志、metrics、trace、关联标识与传播，系统/横切 | 日志实例与 `context.Context`；统计器按稳定 instrument 名与低基数维度记录；span `Start(ctx,name) (context.Context, EndFunc)`。横切拦截按 transport 槽位挂入。 | 当前 slog JSON、请求身份和访问/恢复记录 | 出现导出目的地后选 OTel SDK/exporter。验收跨两种传输的关联、敏感字段脱敏、导出失败降级、Flush 在 stop budget 内结束。 |
| 存储池、事务与命令观察，系统 | 通用 `Within(ctx,fn)`；原生能力用实现扩展公开适配 API。setup 各 owner 贡献，同 client 的 session 经回调传播。预留只读的 `Observe(ctx, OperationSummary)`，只含耗时/命令类别/成功位。 | Mongo pool、primary ping、索引、已有事务/最大池与 TLS 配置 | 新 SQL/键值存储与读模型按自身能力声明；可比较 UoW 的契约，业务 repository 逐实现替换。接入慢查询 observer 不改消费方、不获取原始凭据或查询参数。 |
| 出站连接、凭据、退避与熔断，系统/集成 | `http.RoundTripper` 或窄 client，经构造注入。预留 call policy `Do(ctx, op, next) error`，op 显式幂等且带 deadline、资源预算。 | 共享 Transport、现有 CF/ES/AWS/SMTP 每通道的超时与恢复语义 | 新 provider 显式选择策略；非幂等创建不隐式重试。假后端验证次数、截止、熔断恢复以及连接谁关闭。 |
| 执行阶段贡献与横切钩子，微内核执行/协议定义 | 回调携 owner、阶段、条件、排序边、critical 标记。在初始化前冻结，回调同样有上下文、超时、panic 边界；入口链只作用于声明的 transport。 | Init/Start/Quiesce/Stop 账本、HTTP middleware、Mongo setup、就绪检查 | 新 transport 或租户级插件以独立 contribution 类型加入；需要的 pre/post observer 经宿主 hook sink 注册，拒绝回调再注册。用乱序注册、优先级冲突、异常 observer 验证。 |
| 事件、健康与监督，内核/公共系统事件 | `StateChanged{Owner,From,To}`、`HealthChanged{Owner,Status,ReasonCode}` 为公共事实；业务事实按域版本。轻量 bus 支持有界异步投递，必须有回值的交互走同步端口。 | 实例状态、健康快照、资源故障、进程内排空和事件机制，用真实宿主状态改变作为生产者 | 跨进程投递、重放、幂等消费、outbox 由系统/集成扩展实现。用断线重连、重放、积压与崩溃恢复单独验证发布语义。 |
| 策略、身份、权限与资源服务，平台/域/集成 | 横切 guard 只消费路径许可/会话证明窄接口；媒体签名、邮件投递等通过消费者声明调用，需同步收到结果。 | DokiDoki sessionguard、域 RBAC、图片签名、SMTP 等 | 无账户的项目可无身份；新认证机制或权限引擎提交同一 facet。验证应用码、Cookie/wire 和错误分流均等价。 |
| 扩展注册、版本和发布，生态装配入口 | 支持单值、多值、有选择的替换、版本化事件、发行预检、可复现生成、缺失诊断和架构门禁。 | 四分类、生成清单、full/minimal、构造期注入、单独内核与契约模块 | 第三方落地为源码静态发行，需注册和重建；对不可信或独立更新的代码，部署外部服务，经集成能力接入并设进程边界。 |

## 预留协议的签名与失败约定

下列是分属不同公开协议包的 Go 声明摘录。v1 固定输入、失败边界与资源所有权。未来适配器可以改变内部实现；改变这些承诺需按[版本策略](protocol-evolution.md)发布新协议。每个实例只看到自己声明并获选的能力。

```go
// contracts/infra/config：Revision 的实现只提供只读方法。
type Revision interface {
    Number() uint64
    Lookup(key string) (string, bool)
}
type Watcher interface {
    Watch(context.Context, func(Revision) error) error
}

// contracts/infra/telemetry：标签使用值语义；采样与 exporter 自有生命周期。
type Attr struct { Name, Value string }
type Tracer interface {
    Start(context.Context, string) (context.Context, func(error))
}
type Counter interface {
    Add(context.Context, int64, ...Attr)
}

// transport：新的媒体类型只能在选定的宿主选定的入口使用。
type Codec[T any] interface {
    MediaType() string
    Decode(context.Context, io.Reader) (T, error)
    Encode(context.Context, io.Writer, T) error
}

// 系统事件。通过 kernel/bus 的 Offer[T] 与 Subscriptions[T] 进入调度。
type StateChanged struct { Owner, From, To string }
type HealthChanged struct { Owner, Status, ReasonCode string }
```

- Watch 的回调按单个 owner 串行接收单调 revision。校验或替换失败时不推进已应用修订；宿主继续提供上一个快照，记录失败修订。ctx 取消后退出并释放订阅。域私有快照无跨 owner 读入口。
- `Tracer.Start` 只接受静态操作名称，返回的结束函数由调用者执行一次。Counter 某个 instrument 的名称、单位、允许标签在注册时冻结。远程地址、邮箱及自由输入不能成为 label。拒绝导出不得改变原成功的业务响应。
- codec 的 reader/writer 均由传输宿主借出，实现在调用期使用，遵守 ctx 与端点字节预算。HTTP 端沿用现有 decoder 的空 body、413/400、领域错误三路判别，具体状态仍由 HTTP 入口选择。消息、流式协议可以有独立 framing，遵守相同的 owner、取消、排空契约。
- 持久事件与内存通知使用不同能力键。持久发布契约需明确“事务内写入后返回”“提交后才可见”；持久消费者的 ack 表示处理成功，重投使用相同 event ID，死信和游标归适配器。内存 bus 的 Receipt 仅报告每个订阅队列是否接收，两者不可用同一键直接替换。

## 换到无关项目的演示发行

假定另一团队开发“离线归档校验器”。它只选文件源、摘要计算、报告输出和任务驱动四个自有扩展。输入源提供 `Next(ctx)`，校验模块接收源与输出端，驱动提交一个受监督任务。项目可接入观测与系统生命周期订阅，完全不选 DokiDoki、Mongo、HTTP。另一发行用 HTTP 暴露同一校验用例时只另选传输宿主与入口贡献。两种发行共享的只有 kernel、通用 contracts 和可选通用系统扩展；运行时不会读取产品数据库变量。此例是 P1 可执行独立性验收的设计，后续不在产品目录建立示例业务空壳。
