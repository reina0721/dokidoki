# 一套接入协议，多个受约束的贡献口

[索引](../README.md) · [契约所有权](contract-ownership.md) · [全景扩展位](extension-points.md) · [发行发现](../04-discovery-and-governance/discovery-and-build.md)

## 叶子如何接入

一个叶子提交 `extension.json`、薄 `extension.go` 和实现/测试。静态声明描述 ID、扩展版本、支持的 SPI 版本、单元、提供/需要的能力、注册符号和条件。注册符号把已验证的配置与依赖传给私有构造器，向当前单元受限的 sink 提交贡献。每个声明单元可以拆开目标，例如 accounts 的主体查询、注册编排和 HTTP 各有各自的依赖。分离后无 HTTP 的消费者可只选查询。构造器生产的类型要通过 Go 编译器检查。生成器对照声明及其实际绑定，拒绝重复、未声明和声明但未提供的输出。

`contracts/spi` 的目标声明形状如下。`host` 指独立微内核的 host 包。json 字段与 SPI Go 类型由生成器映射。SDK 接口只描述静态数据与回调，不在 contracts 实现选择、调度或 I/O。

```go
type Version struct { Major, Minor, Patch uint16 }
type Span struct { Major, MinMinor, MaxMinor uint16 }
type Capability struct { Name string; Version Version }
type Need struct { Name string; Range Span; Optional bool }
type Manifest struct {
    ID string
    Version Version
    SPI Span
    Units []Declaration
}
type Contribution struct { Slot string; Major uint16 }
type Declaration struct {
    ID, Register string
    Provides []Capability
    Requires []Need
    Contributes []Contribution
    After []string
}
type UnitSink interface { Add(host.Unit) error }
```

`Span` 的上下界均含端点，跨主版本须显式分别绑定。集合贡献不由一个 `map[string]any` 派发。每种贡献的公开协议定义它的具体类型、重复键规则与校验者，生成绑定把所选项交给该宿主；所有 sink 都被装配器限制在当前 owner、预声明 ID 和绑定时间内。使用单个非泛型的 sink 方法 `Add(T)`，可由不同接口各自定义。以下是 `contracts/transport` 内的 Go 声明，依赖标准库 `context/net/http`，域无法操作 chi.Mux。

```go
type Route struct {
    ID, Method, Path string
    OperationOwner, OperationName string
    Handle http.Handler
}
type Layer struct {
    ID string
    Order int
    Wrap func(http.Handler) http.Handler
}
type Probe struct { ID string; Check func(context.Context) error }

type Routes interface { AddRoute(Route) error }
type Layers interface { AddLayer(Layer) error }
type Probes interface { AddProbe(Probe) error }
```

资源单元的 ID 与既有 route operation owner 可以不同。完整发行保留旧 operation 所能观察的 owner/name，包括 `video-read` 等值。新域的注册符号可具有不同且具体的 Go 形参，例如 `func RegisterHTTP(out transport.Routes, deps HTTPDeps) error`、`func RegisterResources(out spi.UnitSink, deps Resources) error`，由生成代码静态调用。无强制统一的 HTTP 方法。`HTTPDeps` 中只列所需的强类型端口，私有 service 的构造与适配由本扩展负责。入口函数不解析 JSON、不查库、不判断权限、不实现计数器或逐一手写全部路由。几十个端点的声明按子域委托私有文件；单一 greeting 的胶水直接调用其处理函数即可。

## 各种贡献何时兑现

| 贡献 | 生产方、消费方及校验 | 初始化/运行边界 |
|---|---|---|
| 配置字段与快照 | 系统 config 负责 dotenv+env 源；选中的扩展声明自己读取的键、别名与私有解析。绑定时只暴露所选 section 的只读视图。 | 先做与配置无关的选择、缺能力、版本、图预检，再读取配置输入。完整发行按旧优先级合并、解析成私有结构后送入纯构造。缺/错按 owner+字段报错，不输出值，未通过不得连库/监听。 |
| 单值能力 | 注册符号经构造返回接口，生成器用显式参数调用消费者。每个单元都用相同的签名和版本规则。 | 纯对象可在绑定期建立；带资源对象由 Init 取得/发布底层句柄。出现等价候选时 profile 必须择一，禁最后覆盖。 |
| 数据连接、事务、准备项 | system/mongo 自有 `api.Setup{ID,Order,Ensure(ctx,*mongo.Database)}` 和原生池只读 facet。业务持久化适配器贡献无副作用描述，配合 contract 的 `Within`。 | Ensure 只在候选 DB 上跑，按原顺序排序、验重，全部成功后才发布数据库。域路由构造无需提前拿裸 client。SQL 扩展可实现相同事务契约，原生查询只在选用该实现的私有 repository。 |
| 路由 | 业务单元向 Routes 提交其 method/path、兼容操作 ID 与 handler；HTTP 私有 router 验参数模式合并冲突，保留方法协商。 | 绑定期可完成纯声明预检，私有 prepare 在依赖可用后编成 handler，accept 只在全部已选必需 preparation 成功后监听。分组属于声明语法，只在宿主内部调用框架的路由注册方法。 |
| 全局管线与局部 guard | platform/webpolicy 提交五个稳定 ID。Order 唯一；保留 10 access-log、20 recover、30 CORS、40 HEAD、50 timeout。若通过 Before/After 插槽扩展，以相对边验证拓扑和指定位置；相同独占位置或环报告双方 owner。 | 先组全局链，然后绑定每个 route 的操作身份，最后执行该路由指定的 guard/DTO/action。空选集的非 HTTP 发行无此链。完整发行 golden 检查内置顺序，附加层需显式选择。 |
| 就绪、事件、后台任务 | 资源提供 `Probe` 并在 host 上登记 owner/健康。probes 域组合选定检查。事件按主题、版本、队列和 overflow 策略订阅；任务由拥有它的单元登记。 | full 保留 Mongo primary 2 秒与既有 HTTP status/body。新健康详情可走运行时视角或其他形态，不改 /healthz、/readyz。 |
| 第三方集成 | 云图片按三个最小签名接口供应 avatar、封面、分组封面；Stream、ES 的读写面、AWS 与 SMTP 各自持有配置和 adapter，基于需求选择。 | 出站 HTTP 只复用 transport，API 状态码、重试、权限、补偿决策仍由对应集成与领域处理。现有接口需要云端返回的结果，必须同步交还。 |

## 一次装配的可追踪输出

以 `serverfull` 为例，记录“声明单元 → 必需能力和版本 → 实际提供者 → 执行前驱 → 贡献 ID 与 owner → 释放责任”。图校验先于读取任何业务凭据或打开资源。凡缺能力者退出；仅配置缺失时已经通过图校验，配置读取仍发生在资源初始化前。生成器扫描不执行注册函数，也不获取运行时对象。`extensions/assemble` 在合成结束前收回所有写视图，启动时只交付已构造的 Unit 列表与资源图。新增领域的业务代码变更收在一个叶目录，发行选择及其可重建生成文件是装配层的两处可审计变更。
