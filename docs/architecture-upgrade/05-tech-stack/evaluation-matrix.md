# 依赖评估与选型矩阵

**历史选型快照（2026-12-01）。** 以当时 `backend/go.mod` 的直接、间接声明为基线，以 Go 官方发行清单和各模块在官方代理的 `/@latest` 及对应版本的 `.mod` 为可用版本依据。下表当时的 22 个直接依赖在**各自模块路径**上均与本次查询的最新版本一致；预发布主线和间接依赖另列。此处的“保留”表示延续当前行为的迁移决定。新增候选均未经本轮编译、负载或协议验证。 [现有依赖](../../../backend/go.mod) · [Go 发行清单](https://go.dev/dl/?mode=json) · [Go 模块版本查询](https://go.dev/ref/mod#version-queries)

当前架构以三个模块与产品 go.mod 为准。五个出站通道复用 `github.com/sony/gobreaker/v2 v2.4.0` 的两步准入接口，在完整逻辑操作后确认结果。限并发和总预算使用标准库，未选择供应方的替代发行无断路器编译依赖。[批次 05 实测](../foundation-review/evidence/05-redirect-policy.md)。完整版的观测 owner 选择 Zipkin Go 的实例 tracer 和 Prometheus 私有 Registry，借用 OTel 的 W3C 传播 API。下文的 SDK 和 OTLP exporter 为历史候选。实际选型、两代 SDK 的环境隔离试验及收集端实测见[批次 03 记录](../foundation-review/evidence/03-sdk-isolation.md)。[模块边界](../04-discovery-and-governance/module-boundaries.md) · [实际依赖](../../../backend/go.mod)

## 采用准则

**可复核证据。** 本次还对 22 个直接依赖及下文 18 个候选模块逐个请求了 `https://proxy.golang.org/<转义的模块路径>/@v/<版本>.info` 和同路径下的 `@latest`。截至 2026-12-01，返回的版本与各自表项一致。模块路径中的大写字母按代理协议转义，例如 Watermill 的路径包含 `!three!dots!labs`。前者保留相应提交的版本信息和 UTC 时间，后者是查询当时的可变结果。下面列出容易混淆的样本；这项比对仅证明版本可查询，不等于实际集成过、可代替现有驱动或没有漏洞。风险及安全状态需在实施时重新核对。 [代理请求规范](https://go.dev/ref/mod#goproxy-protocol)

| 模块样本 | 固定版本记录的 UTC 时间 | 核验解释 |
|---|---|---|
| Fx v1.24.0 | 2025-05-13 22:11:49 | 当时为直接依赖；现行模块已退役 Fx/dig。 [固定记录](https://proxy.golang.org/go.uber.org/fx/@v/v1.24.0.info) |
| MongoDB Driver v2.10.1 | 2026-11-19 16:37:57 | 是驱动模块的 v2 标签，与 MongoDB 服务端版本分开。 [固定记录](https://proxy.golang.org/go.mongodb.org/mongo-driver/v2/@v/v2.10.1.info) |
| OTel metric SDK v1.47.0 | 2026-10-02 08:10:46 | 属于正式评估的独立 SDK 模块。当前项目锁的是间接 API v1.29.0。 [SDK 固定记录](https://proxy.golang.org/go.opentelemetry.io/otel/sdk/metric/@v/v1.47.0.info) |
| Resty v3.0.0-rc.4 | 2026-09-06 18:23:22 | 新路径的代理结果包含发布候选标记；仍保留原有 v2 稳定路径。 [固定记录](https://proxy.golang.org/resty.dev/v3/@v/v3.0.0-rc.4.info) |

先检查库能否限制在所属扩展，以及能否维持权限、事务重试、副作用和 wire 兼容。其次检查替换时会波及哪些消费者、最低 Go 版本、传递依赖和测试质量。最后比较接口表达、运行时开销和维护成本。星数或发版时间不足以证明正确性。保留版本也须经过新的模块边界、目标架构、真实监听与副本集测试。库升级与业务目录迁移应能分别定位和回退。

**执行边界。** Go 1.27.4 是仓库声明的工具链，官方清单列为稳定版。kernel 只使用标准库，contracts 最多依赖标准库和 kernel。候选库可以在构建工具、系统/平台扩展、业务域或第三方集成使用。可观测扩展可以消费内核的有限视角，内核不依赖观测 SDK。 [Go 1.27 发行说明](https://go.dev/doc/go1.27) · [模块边界](../04-discovery-and-governance/module-boundaries.md)

## 上一轮直接依赖的处置

表内链接指向相应版本的 API。替代项若使用标准库，基准版本均为 Go 1.27.4。版本已锁与版本升级各有独立的验证成本。

| 当时的 module 与版本 | 决定与所属能力 | 主要风险、替代和选择依据 |
|---|---|---|
| [go.uber.org/fx v1.24.0](https://pkg.go.dev/go.uber.org/fx@v1.24.0) | P1–P5 仅用于仍由旧桥拥有的装配。显式构造输出成熟后，P6 清退 Fx 并检查最终依赖图。当前间接的 dig 为 v1.19.0。 | 反射私有图与新 DAG 同时管理同一资源，会造成重复初始化与逆序释放失真。每个资源仅由一条链路管理。目标替代是静态 Go 绑定与一个资源执行计划。 |
| [go.mongodb.org/mongo-driver/v2 v2.10.1](https://pkg.go.dev/go.mongodb.org/mongo-driver/v2@v2.10.1/mongo) | 系统 Mongo 扩展拥有客户端、连接池和官方事务执行。集合和索引定义归数据所有者。 | 会话上下文、错误标签、读偏好和提交重试都需实测。另一驱动/数据库必须重新验证 BSON 与事务契约，不在切目录时引入。 |
| [github.com/go-chi/chi/v5 v5.5.0](https://pkg.go.dev/github.com/go-chi/chi/v5@v5.5.0) | 系统 HTTP 适配器继续使用 chi 树、路由匹配和中间件。公共入口贡献保持可适配。 | 参数模板碰撞与 HEAD/405 可能静默变更。替代 `net/http.ServeMux` 前须复跑方法协商与所有路由的差分。 |
| [github.com/felixge/httpsnoop v1.1.0](https://pkg.go.dev/github.com/felixge/httpsnoop@v1.1.0) | 访问日志保留响应码和耗时采集。 | 手写 ResponseWriter 容易改变 Flush/Hijack 等可选能力。替代可用服务端外部日志，精度与请求归因需要重新确认。 |
| [github.com/rs/cors v1.11.1](https://pkg.go.dev/github.com/rs/cors@v1.11.1) | 平台 Web 策略使用其预检、Origin 和凭据处理。域名与允许策略由本站选择。 | 凭据跨域与暴露 Location 具有协议含义。替代由受控反向代理统一承担，需要验证正常 OPTIONS、204 与拒绝路径。 |
| [github.com/unrolled/recovery v0.0.0-20201216141505-359eb4ae5e4b](https://pkg.go.dev/github.com/unrolled/recovery@v0.0.0-20201216141505-359eb4ae5e4b) | 保留现行 HTTP panic 恢复行为。当前上游是固定伪版本。 | 行为较旧，需验证已写响应、日志和 panic 信息处理。可替换为 chi 的 recoverer 或极小的标准库边界，输出先做差分。 |
| [github.com/ggicci/httpin v0.21.0](https://pkg.go.dev/github.com/ggicci/httpin@v0.21.0) | 保留现用的 HTTP 参数绑定。私有 wire DTO 和预检归路由所有者。 | 参数缺省、重复值与解码失败的顺序不同会改变回包。简单接口可用 `net/url`、`strconv` 显式解析。 |
| [github.com/go-playground/validator/v10 v10.30.6](https://pkg.go.dev/github.com/go-playground/validator/v10@v10.30.6) | 延续已有字段校验；错误翻译及涉及主体的规则由域处理。 | 空值、零值和条件必填难用统一标签覆盖。复杂规则的替代为本域显式约束和对照测试。 |
| [github.com/caarlos0/env/v11 v11.4.2](https://pkg.go.dev/github.com/caarlos0/env/v11@v11.4.2) | 用于各扩展的小配置结构和显式键校验。 | 对所有叶子一次性解析会迫使未选扩展也具备凭据。仅向启用且确有需要的资源提供配置，特殊键可用 `os.LookupEnv`。 |
| [github.com/joho/godotenv v1.5.1](https://pkg.go.dev/github.com/joho/godotenv@v1.5.1) | 产品配置入口读取 .env 后与环境快照合并，沿用当前优先级。 | 多模块重复加载会污染进程环境及并行测试。可替代为部署系统直接注入环境，前提是保持本地启动能力。 |
| [github.com/go-resty/resty/v2 v2.17.2](https://pkg.go.dev/github.com/go-resty/resty/v2@v2.17.2) | 外部签发适配器复用按应用构造的客户端。 | TUS 的 Location、成功文本、空体与上下文取消要精确保留。可改用标准 `http.Client`；不同模块路径 [resty.dev/v3 v3.0.0-rc.4](https://proxy.golang.org/resty.dev/v3/@latest) 本次仍为候选预发布。 |
| [github.com/elastic/elastic-transport-go/v8 v8.11.0](https://pkg.go.dev/github.com/elastic/elastic-transport-go/v8@v8.11.0/elastictransport) | 视频搜索适配器复用节点轮询、连接、重试，领域自己维护索引语义与对账。 | 误重试非幂等请求或把索引解析缓存跨应用共享会产生偏差。替代是专用 `net/http` 适配器，但需重验多节点、超时和错误行为。 |
| [github.com/aws/aws-sdk-go-v2 v1.49.0](https://pkg.go.dev/github.com/aws/aws-sdk-go-v2@v1.49.0/aws) | Secrets 外部适配器沿用 SDK 基础配置与签名链。 | SDK 进入公共契约会向全站扩散依赖。替代是同一消费端口后的托管密钥服务，需保留授权与失败回包。 |
| [github.com/aws/aws-sdk-go-v2/credentials v1.21.7](https://pkg.go.dev/github.com/aws/aws-sdk-go-v2/credentials@v1.21.7) | 只在 AWS 适配器构造时处理现有部署凭据。 | 配置诊断和日志不能暴露密钥。将来可接部署角色凭据提供者，凭据源切换要单验。 |
| [github.com/aws/aws-sdk-go-v2/service/secretsmanager v1.51.3](https://pkg.go.dev/github.com/aws/aws-sdk-go-v2/service/secretsmanager@v1.51.3) | 集成层消费 GetSecretValue，控制台域维护获准访问的条件和响应。 | 远端错误、字符串/解析失败不能改变接口形状。替代提供方只需实现消费端口，测试用本地替身。 |
| [github.com/wneessen/go-mail v0.8.2](https://pkg.go.dev/github.com/wneessen/go-mail@v0.8.2) | SMTP 适配器维持 STARTTLS 及信件交付语义。 | DATA 已接受、QUIT 失败不能重复发信。替代邮件 HTTP API 时，需明确交付确认点和是否可安全重试。 |
| [github.com/dlclark/regexp2/v2 v2.14.0](https://pkg.go.dev/github.com/dlclark/regexp2/v2@v2.14.0/syntax) | 复用现行正则语法分析，让标签和屏蔽规则各自采用相应策略。 | 编译通过不代表输入安全，嵌套量词和长度仍由业务判断。替代 Go `regexp/syntax` 的语法范围不同，要对存量规则做差分。 |
| [github.com/google/uuid v1.6.0](https://pkg.go.dev/github.com/google/uuid@v1.6.0) | 领域生成已约定的 UUID 标识。 | 不能随目录迁移改变 UUID 形式或持久化类型。替代为同一领域 ID 生成端口后的兼容实现。 |
| [github.com/matoous/go-nanoid/v2 v2.1.0](https://pkg.go.dev/github.com/matoous/go-nanoid/v2@v2.1.0) | 账号、验证码等沿用既有字母表和长度。 | 偏置或熵退化可影响凭据。替代应基于 `crypto/rand` 并验证分布、长度、并发与安全边界。 |
| [github.com/pquerna/otp v1.5.0](https://pkg.go.dev/github.com/pquerna/otp@v1.5.0/totp) | 2FA 适配保留 OTP 配置、验证窗口与既有设备记录。 | 窗口或时钟策略变化会破坏旧设备登录。替代验证器需通过固定时钟、旧密钥与重放用例。 |
| [golang.org/x/crypto v0.59.0](https://pkg.go.dev/golang.org/x/crypto@v0.59.0/bcrypt) | 账号域保留 bcrypt 密码验证与更新。 | bcrypt 输入字节数及旧 hash 兼容性有业务影响。可扩展带版本的校验策略，旧 hash 仍须能登录。 |
| [golang.org/x/text v0.44.0](https://pkg.go.dev/golang.org/x/text@v0.44.0/unicode/norm) | 账号资料等功能延续 Unicode 规范化。 | 规范化形式变化会改变用户名唯一性。替代须保持既有 NFC 结果，不能直接以简单大小写转换代替。 |

## 拟增加与明确放弃的候选

| 能力 | 目标选择与核验版本 | 风险、替代与决策 |
|---|---|---|
| 装配与生命周期 | P6 使用 Go 1.27.4 的静态绑定与 kernel 执行计划。对照 [Fx v1.24.0](https://github.com/uber-go/fx/releases/tag/v1.24.0)、[github.com/samber/do/v2 v2.1.0](https://pkg.go.dev/github.com/samber/do/v2@v2.1.0)、[github.com/cilium/hive v1.0.6](https://pkg.go.dev/github.com/cilium/hive@v1.0.6)。 | Fx/dig 强于动态类型组合，do 提供类型容器，Hive 自带工作组与生命周期。三者均会扩大内核导入闭包，且单靠容器不能发现源码、选发行形态或证明可物理删除。禁止另造反射 DI、运行期服务查询或第二个生命周期系统。 |
| DAG | kernel 基于标准库 `slices`、`container/heap` 等实现所需的稳定拓扑序和环诊断。比较 [github.com/dominikbraun/graph v0.23.0](https://pkg.go.dev/github.com/dominikbraun/graph@v0.23.0#StableTopologicalSort) 及 [gonum.org/v1/gonum v0.17.0](https://pkg.go.dev/gonum.org/v1/gonum@v0.17.0/graph/topo#SortStabilized)。 | 两个库均支持稳定排序，适合复杂图需求。目前部署图只需排序、重复/缺边校验及环路径；为这一步把图论库带入内核违背依赖边界。若日后需要图分析，可在工具中消费导出的只读计划。 |
| 发现与代码生成 | 生成器复用 Go 1.27.4 的 `io/fs`、`encoding/json`、`go/parser`、`go/format` 和 Go 编译器。必要时工具可用 [golang.org/x/mod v0.43.0](https://pkg.go.dev/golang.org/x/mod@v0.43.0/modfile) 读取 go.mod。 | 不承诺自己实现类型检查、Go 模块解析或插件加载。复杂的构建标签及跨包符号分析可选 [golang.org/x/tools v0.53.0](https://pkg.go.dev/golang.org/x/tools@v0.53.0/go/packages)，引入前测全库分析代价；产品热路径无需这些包。 |
| 进程内事件 | 使用 Go 1.27.4 标准库，事件键及订阅按实例管理，载荷归域。 | 本地通知没有持久化保证，不能承担权限判断或事务提交证明。未来若有跨进程可靠交付场景，另立集成可评估 [github.com/nats-io/nats.go v1.56.0](https://pkg.go.dev/github.com/nats-io/nats.go@v1.56.0/jetstream) 或 [github.com/ThreeDotsLabs/watermill v1.5.3](https://pkg.go.dev/github.com/ThreeDotsLabs/watermill@v1.5.3)。两者都需要明确提交时机、重复投递和停机行为，目前不安装。 |
| 观测 | 此表评估时 `go.opentelemetry.io/otel`、`go.opentelemetry.io/otel/trace`、`go.opentelemetry.io/otel/metric` **均为间接 v1.29.0**。拟用的三项 API、[go.opentelemetry.io/otel/sdk v1.47.0](https://pkg.go.dev/go.opentelemetry.io/otel/sdk@v1.47.0/trace) 及 [go.opentelemetry.io/otel/sdk/metric v1.47.0](https://pkg.go.dev/go.opentelemetry.io/otel/sdk/metric@v1.47.0) 的代理最新版本均为 v1.47.0。 | 启用观测时引入平台扩展，分别注入按应用构造的 TracerProvider、MeterProvider、传播器；追踪 SDK 的 `sdk/trace` 是 sdk 模块中的包。控制采样、指标标签基数与资源预算。基础形态可只用 `log/slog` 和本地计数，保持无后端依赖。 [官方仪表化指南](https://opentelemetry.io/docs/languages/go/instrumentation/) |
| 观测输出 | OTLP/HTTP 模块 [go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp v1.47.0](https://pkg.go.dev/go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp@v1.47.0)、[go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp v1.47.0](https://pkg.go.dev/go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp@v1.47.0)。可选 HTTP 插桩 [go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.72.0](https://pkg.go.dev/go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp@v0.72.0)。此组最低 Go 版本为 1.26.0。 | 批处理 trace 与周期读 metrics 用独立退出预算，排空发生在 HTTP 停止后。验证 exporter 断连、丢弃计数、trace 跨调用传递，避免 token/URL 参数及高基数 UID 入标签。可替换为内存导出器做测试，输出协议由观测扩展选择。 |
| 配置 | 保留 env/v11 和 godotenv。对照多来源配置 [github.com/knadh/koanf/v2 v2.4.1](https://pkg.go.dev/github.com/knadh/koanf/v2@v2.4.1)。 | 首期需要每应用一次环境快照、私有解析和所有者校验。动态远端加载、热重载目前没有消费方，新增优先级合并器会扩大验证面。 |

**上一轮验收口径。** P1 比较静态绑定与当时 Fx 的错误定位、缺能力失败时机及构图耗时。P2 分别测 HTTP 形态和无 HTTP 最小形态的依赖闭包。观测开关应在相同负载下单独比较请求延迟、分配与关停。P3–P5 重跑上游协议与数据库测试。P6 再核对最终 `go.mod`、双架构 `go version -m` 和正常进程行为。不得以版本核验、上游星数或上一轮跑分替代这些实施结果。 [Go 模块代理协议](https://go.dev/ref/mod#module-proxy) · [须自写的边界](minimal-custom-scope.md)

