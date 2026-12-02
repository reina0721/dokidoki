# 配置演进、发布与持续运营

本页处理会跨越“写代码—构建—部署—恢复”边界的能力。路径默认相对 `backend/`。每行的处置只对应所列范围；同一种技术的不同使用场景可以有不同结论。新配置和新工具均是待实施建议。

## 配置与受控发布

| 能力及处置 | 代码事实与最佳归属 | 实际消费、接入和依赖红线 | 交付与验收 |
|---|---|---|---|
| C1 单次读取和 owner 隔离 · **保持现状** | system/config.Source 读 .env 和进程环境；assemble.build 求已选单元键并分发私有 Section，configurationFailure 限制错误披露；scope.finish 后失效。48 个不同配置键来自当前产品清单。 | 选中且声明键的 HTTP、Mongo、webpolicy、sessionguard、verification 和集成显式 Load。minimal 无键就不应读配置。kernel 和运行期 handler 禁读全局环境。 | 保留空值覆盖、Windows 大小写、上下文取消、非法字段先于 Start 失败等已有用例。共享名字如 SERVER_ENV 允许各 owner 声明，授权粒度是单元。 |
| C2 发件地址历史别名 · **局部重构** | `system/config/internal/source/environment.go:merge/deploymentSender` 在全源合并时认识产品的 `*_EMAIL_SENDER_ADDRESS`，即使没有 SMTP 消费者也执行。简单地把这段移到 SMTP 会逼它枚举环境，破坏 Section。 | 唯一消费者是 integrations.smtp.delivery；来源层负责匹配/选择通用别名，匹配规则及冲突语义归 SMTP 选中项。可在配置源构建时以受限声明应用，或发行端提供选中 owner 的纯映射。只传解析后的单一键给 Load。域、SMTP 自身禁获取全量环境；内核禁识别发信。 | 先锁定 canonical 非空优先、同值多别名可接受、不同值不猜、显式空值与 .env 合并顺序；切换唯一解析点后删旧产品分支。无 SMTP 的发行置入哨兵别名，不触发其解析；SMTP 配置不完整仍维持现有路由级行为。 |
| C3 配置版本、校验、弃用 · **增量补齐** | `verification/internal/limits.go` 从整数转 duration 后给缺省值，极大正数可能乘法溢出。Mongo 的 Parse 混用普通错误和 FieldError，装配器会对普通错误只报 owner。`.env.example` 仅列部分键；同一 SERVER_ENV 为空时，TLS/CORS 看成 dev，awssecrets/stagingsecrets 只在 key 不存在时用 dev。 | 各叶负责有效域、单位、缺省/显式空、敏感、别名和停用条件，system/config 负责来源优先级；工具从选定 profile 整理对照，数据只含键名和规则。禁把值注册到 telemetry，禁根配置结构聚合所有 SDK。 | 为现用字段建 owner 测试（缺失/空/错/极大/旧别名/冲突）；用除法前置界限验证秒、毫秒转换。非法字段只报已声明键名。示例明确“最小可运行子集”，完整表链接真实 loader，两个环境的历史差异用金样保留。新增键先有兼容缺省，弃用跨一个并行运行窗口，消费计数不含值，最后再删。 |
| C4 线上调级与运行配置 · **增量补齐** | LOG_LEVEL 在 telemetry.Load 固化为 slog.Level，已有记录器是真实消费方。进程全局 Watcher 无实现，所需改动可以按 owner 收敛。 | 仅 telemetry 的实例级 level 接受受控变更、原子更新和旧值恢复；由已授权运维渠道（部署配置修订或本机受控入口）驱动，只接受 level/期限/修订，操作进独立审计。HTTP/SDK/域均通过派生 logger 自动生效。禁在业务请求暴露调级器。 | 同进程两个实例互不串级，坏修订拒绝，调低后调回，可设临时级别到期。访问审计与敏感过滤在任何级别均有效。没有可信输入通道的部署使用原有重启配置。 |
| C5 通用远程配置/任意资源热重载 · **全景预留** | `contracts/infra/config` 有 Revision/Watcher；当前没有订阅者按 revision 重建 Mongo pool、listener 或云客户端。C4 只需要一个受控字段。 | 将来由 system/config 接入来源，具体 owner 显式申请可重载字段、校验/交换/关闭自己的资源。禁止广播 secret、跨叶依赖来源 SDK 或让 kernel 实现 watcher。 | 触发条件为实际 owner 有不中断轮换期限且滚动重启不能满足。最小试验只选一个 owner，验并发读同一 revision、失败保旧、旧连接排空和撤订；此前不加总线、代理或空配置中心。 |
| C6 功能开关、兼容开关与灰度 · **增量补齐** | 现有 profile/providers 是构建与装配期选择，`TLSMode` 等是部署配置，均未提供请求级灰度。首批真实消费是本计划的防刷观察/执行、外部调用预算及新恢复任务启停。 | 先由对应 owner 通过私有 Section 显式接入有限模式及安全缺省，按部署实例或独立测试流量切换，在现有发行层分批放量。一次请求冻结其决策。用相同产物回退配置和旧版二进制；minimal 无需开关包。禁止把身份检查、授权/屏蔽判断、事务一致性设为故障时放行。 | 模式默认等价旧版，观察阶段不增加拒绝或上游副作用，超限演练验证执行模式。每个开关列 owner、启用/回退条件、配置修订和清退批次，稳定后删迁移开关；长期运维策略如限额是有所有者的正常配置。 |
| C7 账号分桶、实验平台、租户级策略 · **全景预留** | 全站有账号和角色。当前 profile、路由、凭据和业务接口没有租户边界/实验分组、跨请求曝光计数或 A/B 结果消费者。C6 能覆盖目前发布需求。 | 真有并行产品策略和明确人群/指标时，平台提供只计算决策的窄端口，目标用例显式调用；业务拥有实验含义，协议按需区分租户、主体。kernel、DB pool、无关域不得引用产品分桶。 | 触发时先证明分桶稳定、匿名和登录转换、隔离、撤回、审计最小化。多租户先定隔离键/索引/访问约束，再引入跨租户缓存。 |

证据可从选集回溯到单元读取权限、缺省测试和具体消费。[装配过程](../../../backend/extensions/assemble/start.go) · [源合并测试](../../../backend/extensions/system/config/internal/source/load_test.go) · [验证码配置](../../../backend/extensions/domains/identity/verification/internal/limits.go) · [日志](../../../backend/extensions/system/telemetry/internal/logging/log.go)

## 恢复能力、隐私和工程治理

| 能力及处置 | 当前证据、痛点 | 谁接入、谁不应依赖 | 成果与验收门槛 |
|---|---|---|---|
| E1 可复现的生成和跨架构构建 · **保持现状** | `tools/workspace` 在 .cache 固定三个模块，按目录枚举 profile；extcatalog check 验证生成结果；CI 比对 dist 与 OCI 内同架构二进制。 | cmd、CI、发布者消费工程工具；运行时不携带生成器，不手改 catalog_gen。 | 正反样本验证过期 binding 报到 profile，两个 Linux 架构的镜像字节比对及无 HTTP 的发行闭包继续执行。 |
| E2 软件供应链、交付证据 · **增量补齐** | Dockerfile 和 CI 中有基础镜像与 Actions 的标签，Windows Task 下载校验固定摘要，Make 固定安装脚本修订；已有 go.sum、readonly build、distroless nonroot，CI 尚无依赖漏洞可达性检查、每次发布的组件清单和镜像启动验收。 | 仅构建/发布工作流消费。按模块及实际产物核查，生成包含版本、校验和、构建参数、架构、profile 输入摘要、基础镜像 digest 的清单。操作方保存摘要、来源证明以及上一可用产物。kernel、contracts、产品二进制禁引扫描 SDK。 | 在相同 CI 入口复用固定版本的 govulncheck、标准构建信息及现成 SBOM 工具；依赖镜像和动作锁可验证修订且有更新流程。可达风险有修复或具名到期豁免；扫描工具/数据库不可用留失败证据。CI 对非 root 镜像用专用库启动，验 ready、SIGTERM、退出，再按旧 digest 回切。ARM 架构的运行结果须来自实机或明确记录的模拟器。 |
| E3 落库凭据与数据保留 · **增量补齐** | `accounts/internal/store/account.go` 有 token、密码摘要；登录依赖取回原 token。verification 的挑战记录含 code，pending TOTP 存 secret 和含该 secret 的 otpAuth，部分唯一索引以其为键。视频删除归档整份 BSON；隐私、可见性及审核链依赖这些数据。敏感范围远超 .env。 | 身份/验证域明确读取、写入、用途、撤销和最少字段；数据所有者定义保留/归档/擦除规则及与备份的关系。运维以隔离账号、传输及存储/快照加密、分权取钥验证现库部署。观察系统仅得分类/结果。不能把正常登录改为不可逆哈希后仍假定能返回旧 token。 | 必交现状字段/备份/权限矩阵、凭据轮换与撤销演练、日志/归档访问审计、过期挑战最小暴露。先验证旧库、活跃 2FA、统计自然日和旧节点的读写；获得产品保留期与部署授权前不批删、更改存量索引或宣称已加密。需要进一步字段保护时分离可逆取密和等值匹配，由 owner 验混合版本、密钥轮换和可回读备份；归档内容不经日志转储。 |
| E4 备份、恢复、数据灾难演练 · **增量补齐** | 副本集事务防部分提交；`publication/reconcile.go` 和 `persistence/indexes.go` 表明 ES 与主库存储可分歧，序列还依赖 removed-videos。现有 CI 用临时库验功能，无法说明可用备份或恢复时间。 | 部署方负责备份/加密/隔离演练，Mongo 和各数据 owner 校验集合、索引、序列、旧 BSON；videos 与 elasticvideo 验权威状态和索引恢复。应用启动不执行备份、不碰生产数据。 | 选取受控恢复点到隔离库，断开生产 ES/SMTP/签发，核对角色、旧登录、历史与归档，模拟补建索引/最大序号和恢复重跑，恢复搜索后核对可见性。交付可复跑手册、实测恢复点和耗时，与部署方商定的 RPO/RTO 比较。不能从源码推断生产备份、权限或 SLO。 |
| E5 测试环境凭据边界 · **局部重构** | `tests/compat/checkout_test.go:prepareCheckout` 枚举 backend 根，仅排除 .cache、.git、dist；本地 .env 若存在即被复制到临时 checkout。子进程多基于 os.Environ。CI 和本地配置来源条件不同。 | tests/compat 和 tests/arch 的 checkout 建造者按运行所需源码/fixtures 选择文件；显式传测试 URI、Go/cache/平台必需变量和测试哨兵，其他应用凭据默认不继承。运行代码禁依赖测试工具。 | 用含假 token 的 .env、本机假环境变量及嵌套 fixture 验副本、日志、产物均无哨兵；保留 PATH、Windows 系统变量、代理/工具链等确有需要的引导项，专用副本集隔离 DB 仍工作。替换原来的宽复制和无选择继承；真实 .env 不用于测试。 |
| E6 性能、容量和运行告警 · **增量补齐** | `tests/compat/composition_test.go` 的 benchmark 测装配；请求热路径包括 bcrypt、Mongo 分页/聚合/正则、上游响应、模板渲染。feed 会在 $skip/$limit 后做局部排序，不能为吞吐擅改含义。 | CI/运维用合成数据测登录、首页/屏蔽、发信渲染、搜索、关停和本轮新增后台积压；各 owner 提供低基数信号。业务端不依赖压测或告警平台。 | 同硬件同数据比较变更前后 p50/p95/p99、分配、池等待、错误与排空耗时；先记录参考波动区间，再固定门槛。业务拒绝与基础设施错误分计；至少做依赖慢/不可用与高并发回落、观察告警解除。告警含信号、owner、影响、处置、恢复判据，无用户值。 |
| E7 扩展可移除性、CI 与指引一致性 · **增量补齐** | 已有 typed AST/closure/physical removal/外部发行实验、12 份文档出现失效文件链接。现有 ownership 检查关注 serverfull、字面键和 embed 边界，对 `s.Lookup(variable)`、动态 collection 和新资源贡献的语义不会自动证明所有权。 | 工具与测试消费 manifest、实际代码、产物和独立冻结的 oracle；外部使用者通过可交付 README 与 template 演练。禁止生成器同时生成预期结果和被测行为；领域不反向依赖测试清单。 | 加 fixture 实测新贡献、动态键、当前/旧版本；逐 profile 验可拔、路由/设置/资源消失。CI 检文件和页内锚，区分本机参考链接；本地 AGENTS 仅链接同一常驻指引。 |
| E8 新传输、动态第三方插件 · **全景预留** | 目前唯一生产 handler 是 HTTP；TUS 只是签发转交。archive 是测试任务。未见外部 RPC/message wire、第三方在线加载或隔离执行的真实消费者。 | 有具体协议和部署后，新 transport 由 system 所有，领域显式贡献 handler，复用现有用例、操作标识和 host。第三方独立升级、隔离的场景用集成端口和进程边界。HTTP、领域和内核不依赖第二协议/插件运行时。 | 触发时用同一用例跑两种入口，移除一个后另一个启动并排空；不可信扩展须先验独立资源/权限限制。 |

架构证据和工程入口可直接核查。[构建与镜像](../../../backend/Dockerfile) · [CI 工作流](../../../.github/workflows/backend.yml) · [测试副本](../../../backend/tests/compat/checkout_test.go) · [Mongo 资源归属守卫](../../../backend/tests/arch/ownership_test.go) · [视频归档](../../../backend/extensions/domains/video/videos/internal/persistence/archive.go) · [TOTP 存储](../../../backend/extensions/domains/identity/verification/internal/devices/enrollment.go)

## 库选择与依赖预算

- 保留 godotenv、env/v11 与现有 Section；多来源配置中心的网络 I/O、订阅失败和凭据分发成本目前没有对应消费者。C2 的历史合并规则、C3 的字段边界由现有输入特征测试决定。
- 日志首选标准库 slog Handler/LevelVar；已有 httpsnoop 负责响应观测。指标和追踪优先评估 OTel Go 的实例级 provider、传播器、内存测试和有界排空；go.mod 仅间接列 API。新增 SDK 由具体系统实现引入，落地时按同一版本组验证 exporter、依赖闭包及丢失预算。[OpenTelemetry Go 插桩文档](https://opentelemetry.io/docs/languages/go/instrumentation/)
- 本地速度配额优先比较标准并发原语和现成 token bucket；`x/time/rate` 是候选，不能实现全副本业务额度。多语言优先沿用已直接依赖的 x/text 与标准模板，先证明别名、回退和历史输出等价。各主题列出算法及不适用处。[rate](https://pkg.go.dev/golang.org/x/time/rate) · [language](https://pkg.go.dev/golang.org/x/text/language)
- E2 优先复用 Go 官方漏洞工具及已有镜像工具链。评估新增依赖时留下模块与许可证、维护与安全状态、Go 版本约束、传递大小、跨架构、失败行为、回退成本和本仓库基准；选择记录留在实现批次，不能把网上版本号当成本仓库锁定版本。[Go 官方漏洞管理](https://go.dev/doc/security/vuln/) · [当前依赖](../../../backend/go.mod)

[返回审阅总览](README.md) · [实施与验收](implementation.md)
