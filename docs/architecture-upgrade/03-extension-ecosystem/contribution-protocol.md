# 一套接入协议，多个受约束的贡献口

[索引](../README.md) · [契约所有权](contract-ownership.md) · [全景扩展位](extension-points.md) · [发行发现](../04-discovery-and-governance/discovery-and-build.md)

## 叶子如何接入

一个叶子提交 `extension.json`、薄 `extension.go` 和实现/测试。声明描述 ID、扩展版本、支持的 SPI 版本、单元、提供或需要的能力、配置输入及注册符号。注册符号把已验证的配置与依赖传给私有构造器，向当前单元受限的 sink 提交贡献。accounts 的主体查询、注册编排和 HTTP 各有各自的依赖。独立发行可以单选 Mongo pool，完整站点通过单独的 readiness 单元和站点探针接入主库检查。构造器的输入输出通过 Go 编译器检查，生成器核对重复、未声明和声明但未提供的输出。[Mongo 单元声明](../../../backend/extensions/system/database/extension.json)

现行 SPI 为 1.0，manifest/profile 的文件格式均为 1。Declaration 的 ConfigSource、Load、Config 描述配置输入，Provides/Requires 描述能力，Need.Fallback 随可选需求声明。After 与 AfterIfSelected 的缺项处理不同。Contributes/Accepts 指定 slot、major、贡献 ID，receiver 另有 Factory、Method、Identity，可指定 OwnedMethod 和 AfterContributors。发行 Profile 选择单元并可在 Providers 明确选择提供者。字段定义和金样见 [SPI 声明](../../../backend/contracts/spi/manifest.go)、[版本解析](../../../backend/contracts/spi/version.go)与 [v1 样本](../../../backend/contracts/spi/testdata)。

`Span` 的上下界均含端点，跨主版本须显式分别绑定。集合贡献不由一个 `map[string]any` 派发。每种贡献的公开协议定义它的具体类型、重复键规则与校验者，生成绑定把所选项交给该宿主；所有 sink 都被装配器限制在当前 owner、预声明 ID 和绑定时间内。不同 receiver 使用自己的方法名，生成器按声明生成限制 owner 和 ID 的视图。以下是 `contracts/transport` 内的 Go 声明，依赖标准库 `context/net/http`，域无法操作 chi.Mux。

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
| 数据连接、事务、准备项 | system/mongo 自有 `api.Setup`（ID、Order、Suborder、Ensure） 和原生池只读 facet。业务持久化适配器贡献无副作用描述，配合 contract 的 `Within`。 | Ensure 只在候选 DB 上跑，按原顺序排序、验重，全部成功后才发布数据库。域路由构造无需提前拿裸 client。SQL 扩展可实现相同事务契约，原生查询只在选用该实现的私有 repository。 |
| 路由 | 业务单元向 Routes 提交其 method/path、兼容操作 ID 与 handler；HTTP 私有 router 验参数模式合并冲突，保留方法协商。 | system.http 的 Register 在绑定期调用 Routes.Build，Start 在初始化屏障后监听。 |
| 文本与 HTML 资源 | 资源单元向 `expression.resources@1` 的 `AddResource` 提交 `expression.Resource{ID, Load}`。接收者的 `ResourceID` 校验声明 ID，`AddOwnedResource` 记录贡献单元。每个资源 ID 在实例中唯一，词条键按资源隔离。 | `platform.expression.renderer` 声明 `afterContributors`，在 Init 加载并编译，所有资源成功后才发布视图。完整发行的 `domains.verification.templates` 初始化时调用 `Scope("verification.mail")`，只向邮件用例提供自己的渲染端口。[平台槽](../../../backend/extensions/platform/expression/extension.json) · [域绑定](../../../backend/extensions/domains/identity/verification/extension.go) |
| 全局管线与局部 guard | platform/webpolicy 提交五个稳定 ID。Order 唯一；按 10 access-log、20 recovery、30 cors、40 head、50 request-timeout 排列。同 Order 或 ID 会报告冲突；Layer 没有 Before/After 字段。 | 先组全局链，然后绑定每个 route 的操作身份，最后执行该路由指定的 guard/DTO/action。空选集的非 HTTP 发行无此链。完整发行 golden 检查内置顺序，附加层需显式选择。 |
| 就绪、事件、后台任务 | 可选的 system.database.readiness 生成 mongo.primary 检查。完整发行的 domains.probes.require-primary 将它提交给站点 probes，池可独立使用。probes 在 Init 取得宿主就绪函数，默认双读并记录比较结果。事件按主题、版本、队列和 overflow 策略订阅；任务由拥有它的单元登记。 | full 保留 Mongo primary 2 秒与既有 HTTP status/body。新健康详情可走运行时视角或其他形态，不改 /healthz、/readyz。 |
| 第三方集成 | 资产域按头像与两类封面用途分配资源，图片签发只接收对象名和期限。视频上传、候选搜索、索引投影、逻辑机密与邮件投递按实际需要选择，每个上游保留自己的配置和协议。 | 出站 HTTP 借用系统提供的 http.Client 及其底层池，API 状态码、重试、权限、补偿决策仍由对应集成与领域处理。现有接口需要云端返回的结果，必须同步交还。 |

## 一次装配的可追踪输出

以 `serverfull` 为例，记录“声明单元 → 必需能力和版本 → 实际提供者 → 执行前驱 → 贡献 ID 与 owner → 释放责任”。图校验先于读取任何业务凭据或打开资源。凡缺能力者退出；仅配置缺失时已经通过图校验，配置读取仍发生在资源初始化前。生成器扫描不执行注册函数，也不获取运行时对象。`extensions/assemble` 在合成结束前收回所有写视图，启动时只交付已构造的 Unit 列表与资源图。新增领域的业务代码变更收在一个叶目录，发行选择及其可重建生成文件是装配层的两处可审计变更。
