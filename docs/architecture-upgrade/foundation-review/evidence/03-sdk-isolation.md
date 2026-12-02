# 批次 03　单进程观测的选型与配置隔离

**已选定方案 1，保留单进程交付。** 完整版由 `system.observability.runtime` 向 HTTP、出站、Mongo 和 SMTP 注入实例观察端，另向可选 `system.http.metrics` 提供私有指标 handler。本批已完成[集中验收](16-final.md)。[运行专题](../runtime-security.md) · [配置来源与所有权](../configuration-delivery.md) · [分批计划](../implementation.md)

## 实测差异

两版各运行 12 个独立子进程，使用相同的三种执行路径（仅导入、构造 tracer、构造 meter）和四种环境（空、非法采样、非法资源、额外合法资源属性）。运行环境里只放合成输入。显式提供 sampler、固定 service name 和资源后，比较 stderr 是否包含合成值、实际 span 或指标是否携带额外资源字段。试验没有启动服务器、创建网络导出器或连接 collector。

| 输入与观察 | v1.29.0 | v1.47.0 |
|---|---|---|
| 仅导入，包括官方 OTLP HTTP exporter | 四种环境均无 stderr | 四种环境均无 stderr |
| 非法采样配置 | 构造 tracer 时 stderr 含合成值 | 构造 tracer 时 stderr 含合成值 |
| 非法资源配置 | 构造 tracer、meter 时 stderr 均含合成值 | 构造 tracer、meter 时 stderr 均含合成值 |
| 合法且未在实例声明的额外资源属性 | 进入 span 资源，未进入本例 metric 资源 | 同时进入 span 和 metric 资源 |

v1.47.0 的 `sdk/trace/provider.go` 中，`NewTracerProvider` 在应用显式 options 前先执行 `applyTracerProviderEnvConfigs`。非法 sampler 经 `otel.Handle` 进入 SDK 的进程级错误出口。trace 和 metric 的资源构造还会合并进程环境。最终 exporter 过滤属性可以保护发出的载荷，无法收回构造时已经写出的字节。当前产品的旧间接 API 依赖没有构造这一候选导出链。[上游 tracer provider](https://github.com/open-telemetry/opentelemetry-go/blob/v1.47.0/sdk/trace/provider.go) · [上游 metric 配置](https://github.com/open-telemetry/opentelemetry-go/blob/v1.47.0/sdk/metric/config.go)

## 已审阅的两条路径

| 路径 | 对已有部署和嵌入方的影响 | 恢复本批后的首项验证 |
|---|---|---|
| 保留现有单进程交付，重选支持纯实例配置的维护中实现 | 保留 `serverfull.Run`、可替换配置源和现有宿主。需要重新论证依赖的采样、W3C 传播、指标分布及输出协议；继续优先复用已有库。 | 对新候选重跑同一环境矩阵，核对真实 collector 能解码、可读的指标和同一父子链，再对四个边界接线。 |
| 保留官方 SDK，给其独立进程和明确的环境白名单 | 增加一种受宿主管理的交付单元。必须说明由谁启动和停止、如何把观测数据有界传入、欠压或重启时丢弃如何计数，以及子进程凭据如何隔离。 | 用实际启动命令运行两个实例，确认只继承选定变量、stderr 和载荷均安全，断开、重启和排空不影响业务。 |

仅在启动时扫描一次私有 Section，无法证明同一进程里的 SDK 此后看到同一套变量。嵌入方可向 `assemble.Build` 传自有 Source，宿主也可能承载多个实例。方案 1 保留现有启动入口、配置源和 stderr 的所有权。部署方可继续使用原有启动配置。

## 单进程方案的实测结果

| 项目 | 取舍与证据 |
|---|---|
| 追踪 | 采用 `github.com/openzipkin/zipkin-go v0.4.3` 的 tracer、模型和官方 JSONSerializer。实例显式设置服务、采样和随机 ID 生成器。使用原有 OTel API 的 W3C TraceContext，高基数业务内容和 baggage 没有导出入口。官方 HTTP reporter 的无 ctx Close 与受管宿主排空不符，实际投递由本实例的独立 HTTP client 及有限缓冲承担。候选 10 个子进程核对环境哨兵和真实 JSON 父子关系。[实现与测试](../../../../backend/extensions/system/observability/internal/tracing) · [上游库](https://github.com/openzipkin/zipkin-go) |
| 指标 | 采用 `client_golang v1.25.0` 的私有 Registry、CounterVec、GaugeVec、HistogramVec。候选 12 个独立进程覆盖原环境矩阵，stderr 均为空。两个实例由同一读取方分别抓取，计数 3 和 7 可区分；增加 1000 个任意新值不增加时序。成功和失败的探针统一归到固定 probe 操作。指标采用拉取，长驻实例退出时由抓取方管理目标状态。[指标实现](../../../../backend/extensions/system/observability/internal/metrics) · [Prometheus 的使用说明](https://prometheus.io/docs/practices/pushing/) |
| 真实协议与发布成本 | 同一官方 Collector v0.166.0 成功解码 Zipkin 和 Prometheus 两种原生协议，并核对父子关系、直方图计数与分布。作为对照，试验也成功解码 pdata 生成的 OTLP；三种隔离试验程序（原生、pdata、两种模型加转换）体积分别为 7,244,800、12,443,648、13,088,768 字节。产品保留两种原生协议，省去模型转换。此处字节数仅针对同平台试验程序。 |
| 删除与故障隔离 | 仅在配置环回地址时开放私有指标监听，公共路由表保持 111 项。配置出口空时不投递；去选两个观测单元并物理取走观测叶后，完整业务发行仍可编译、连接专用副本集、启动探针并排空。构建闭包无 Zipkin 或 Prometheus 客户端。[删叶试验](../../../../backend/tests/arch/observation_removal_test.go) · [监听边界](../../../../backend/extensions/system/http/metrics.go) |

## 产品请求和运维读数

以真实 `serverfull.Run` 启动服务并连接本机专用 Mongo 副本集。一次带可信父级的 `GET /video/search` 保留了中文空列表 200 响应，ES 替身只接到一次 `POST /videos/_search`。Collector v0.166.0 解码的服务端 span 承接来路父级，出站 span 的父级是服务端 span，ES 收到的 W3C 头与出站 span 一致。成功就绪请求只增加探针计数，公共 `/metrics` 返回 404。Collector 从独立指标端口读到请求、出站和耗时直方图。测试同时核对查询词、凭据和 baggage 哨兵，退出后没有活动任务。可重复的兼容测试见[搜索链路](../../../../backend/tests/compat/search_observation_test.go)，同次 Collector 运行的布尔结果见本地 `03/product-collector-check/result.json`。

运维可按实例观察 `dokidoki_trace_export_spans_total{outcome="error"}` 和 `outcome="dropped"` 的增量。有采样流量却持续只有失败时，先查接收端协议、TLS 和可达性。出现丢弃时核对接收端响应时间和退出记录，两个实例的计数应分别判断。队列最多容纳 256 个等待 span，每批至多 32 个，导出不递归走业务池。HTTP 访问完成与指标共用一次计时，业务拒绝与操作失败由实际 owner 报告。负载告警的观测窗口、业务可用性目标和线上采样比例由部署方配置。这次定向实测没有更改线上策略。

试验最初另落了三项目录 `C:\modules`、`C:\gopath`、`C:\telemetry`。自动审批拒绝了递归清理，后续试验改用从仓库绝对路径解析的 `backend/.cache/`。三处外部目录的处置独立于产品构建。

## 可恢复的工作

本地证据根为 `backend/.cache/architecture-evidence/foundation-review/03/`。 `sdk-check/redacted-results.json` 保存 24 组布尔结果，SHA-256 为 `0b7eb3a89d9590435278afb6d027affe6694e5257f9941aa82667fc6923ae667`。同目录的 `probe.go`、`run.mjs` 保存同源试验。报告不包含原始 stderr 或部署值。

上次暂停时，03 的 14 个候选文件保存于 `parked/phase03.patch`。当时回到 02 后用仓库包装器重新构建 server，与启动 03 前的 Windows 候选逐字节一致，SHA-256 为 `c91698ecfe61f373db7dab7c897626a5641a9513d156217839e4e83012a8a179`。恢复后仅沿用其中与 SDK 无关的 12 个文件。原候选依赖清单不应在生产模块重放。新试验材料在同一证据根的 `zipkin-check/`、`prometheus-probe/` 与 `pdata-check/`。实际阶段进度见[全景预览](../panorama.md)。
