# 01 系统能力与公共契约底账

[专题总览](README.md) · [领域所有者](03-domain-ledger.md) · [数据库落位设计](04-database-design.md) · [进程与配置](07-process-config.md)

审读基线为 `b5b21ea`。从 `backend/contracts` 的生产文件、十个 `extensions/system` 叶的 format 2 声明和对应注册函数，追到五个 `cmd` 与各自选集。仅计产品清单，排除 `testdata`、测试伪提供者和生成目录的副本。全产品有 43 份扩展清单、156 个单元，系统占 10 份、17 个单元。下表中的目标名是改造提案。HTTP 字节、运维输出和已发布 Go 函数各有独立的兼容面。[产品扩展目录](../../../backend/extensions) · [V2 声明](../../../backend/contracts/spi/manifest.go) · [选择与生成](05-catalog-architecture.md)

## 系统单元的职责与裁决

| 现有单元及边 | 裁决 | 收益、成本与兼容边界 | 现场 |
|---|---|---|---|
| `system.mongo.pool` 提供 `mongo.database`、`transaction.within`；接收 `mongo.setup`，可选 `telemetry.observe` | 重新设计 | `system.database.pool` 独占同一客户、准备顺序和资源释放。回调仍走 `transaction.within@1`。95 条原生请求边要按消费者重绑，现有原生 embedding 是独立的 Go ABI 决策。连接协议、认证、池大小、超时和 TLS 配置归这个实现。 | [清单](../../../backend/extensions/system/mongo/extension.json) · [注册](../../../backend/extensions/system/mongo/extension.go) · [池](../../../backend/extensions/system/mongo/internal/pool/state.go) · [客户端配置](../../../backend/extensions/system/mongo/internal/pool/client.go) |
| `system.mongo.readiness` 由 `mongo.database → database` 产出 `storage.write-readiness → check` | 局部重构 | `system.database.readiness` 向同一实例申请主节点探测，原消费者 `domains.probes.require-writer`、`storage.write` 检查 ID 及 HTTP 结果保持。实现需区别未发布、主节点失联、取消及关停，原生检查是 primary ping，没有一次永久业务写入。 | [检查注册](../../../backend/extensions/system/mongo/extension.go) · [主节点探测](../../../backend/extensions/system/mongo/internal/pool/state.go) · [实际消费者](../../../backend/extensions/domains/site/probes/extension.go) |
| `system.mongo.adapters` 发布 `mongo.adapters → adapters`；另有导出 `api.Database/Setup/Documents/Within` | 重新设计 | AggregateRows、Documents、collation、index 的签名公开了 BSON、集合、泛型 options。拆成已选事实查询与私有编码/索引函数，删旧能力；成本是逐处核实投影、缺字段、历史值及排序，保留返回字节与查询窗口。 | [声明](../../../backend/extensions/system/mongo/adapters.go) · [方法集](../../../backend/extensions/system/mongo/api/adapters.go) · [历史原生函数](../../../backend/extensions/system/mongo/api/native.go) · [文档解码](../../../backend/extensions/system/mongo/internal/bson/registry.go) |
| `system.mongo.maintenance-reader` 由 `mongo.database → db` 产出 `mongo.maintenance-reader → reader` | 重新设计 | 保留主库读与检查覆盖，将自选 view/collection、表达式、索引描述改成所有者已登记的具体只读检查和计数。迁移需要验证旧脏值分组和计数；不能提高读取账号权限。 | [绑定](../../../backend/extensions/system/mongo/maintenance.go) · [表达式入口](../../../backend/extensions/system/mongo/internal/diagnostics/reader.go) · [索引检查](../../../backend/extensions/system/mongo/internal/diagnostics/inspect_reader.go) · [保留计数](../../../backend/extensions/system/mongo/internal/diagnostics/retention.go) |
| `system.mongomaintenance.repair-step` 读 `mongo.database → in.Database` 和 `transaction.within → in.Transactor`，导出 `mongo.repair-step → result.Builder` 与 `maintenance.repair-runner → result.Runner` | 重新设计 | 执行器迁入 `system.database.repair-runner`，保留 `maintenance.repair-runner@1`。三个序列修复调用方各得固定事实动作。建设成本是核对旧检查点、排序、租约和事务 CAS；保持已有任务 ID、版本、退出结果。 | [清单](../../../backend/extensions/system/mongomaintenance/extension.json) · [生成修复动作](../../../backend/extensions/system/mongomaintenance/repair.go) · [进度与围栏](../../../backend/extensions/system/mongomaintenance/internal/migrations/ledger.go) |
| `system.mongomaintenance.run` 可选 `maintenance.repair-runner → in.Runner`，接收 `maintenance.inspect/repair/retention` | 局部重构 | `system.maintenance.run` 保留三个有身份和顺序的槽、模式/筛选/输出和单次进程语义。原三个环境键按语义双读迁移。执行方缺失时针对实际选中操作报错，保留禁用/无所选报告的原行为。 | [运行注册](../../../backend/extensions/system/mongomaintenance/extension.go) · [操作分发](../../../backend/extensions/system/mongomaintenance/internal/maintenance/run.go) · [校验和排序](../../../backend/extensions/system/mongomaintenance/internal/maintenance/registry.go) |
| `system.auditstore.sink` 读 `mongo.database → in.Database`、logger、可选 observer/clock；导出 `audit.sink → sink` | 重新设计 | bbolt 本地 journal、限流、重放与告警保留在此；数据库确认与最小权限移入 `system.database.audit-facts` 对外的 `audit.destination@1`。新接线保留禁用、事务 staged、非事务持久入列三种事实。成本是准入检查、旧 journal 中 `destination/database` 的库名比对、平台原有 2 秒上下文与逐字段诊断兼容。 | [清单](../../../backend/extensions/system/auditstore/extension.json) · [Store](../../../backend/extensions/system/auditstore/internal/ledger/store.go) · [目的地](../../../backend/extensions/system/auditstore/internal/ledger/mongo.go) · [权限](../../../backend/extensions/system/auditstore/internal/ledger/permissions.go) |
| `system.config.source` 读取 dotenv/环境，按已选单元声明的字段投影 section | 保持现状 | 保留缺失/空值及配置源顺序，避免无关发行被迫持有机密。迁移期间两个受理名称都须进入实际加载单元的声明，冲突诊断只给键。无需额外配置中心。 | [声明](../../../backend/extensions/system/config/extension.json) · [section 选择](../../../backend/extensions/system/config/internal/section/select.go) · [环境](../../../backend/extensions/system/config/internal/source/environment.go) |
| `system.dependency.channels` 提供 `dependency.gates`，可选 observer；Factory.Open 私下断言 RegisterDependency | 局部重构 | Gate、实例内预算、canonical purpose、并发限制保留。把受支持的指标映射改成有界、具名观测接线，使更换提供者无需知道旧标签；对已部署指标的投影必须按实际选中实现并验证旧数值，不允许一个 purpose 拆出独立配额。 | [清单](../../../backend/extensions/system/dependency/extension.json) · [别名注册点](../../../backend/extensions/system/dependency/extension.go) · [实际通道](../../../backend/extensions/system/dependency/internal/channel/gate.go) |
| `system.http.accept` 接收 `transport.http.routes/layers`；`system.http.metrics` 消费 logger/metrics；`system.http.log-control` 接收 `http.private.log-command` | 保持现状 | 三者分别拥有公开监听/路由、指标监听、私有级别控制。保留 listener、method/路径冲突、TLS、drain、私有命令的认证和真实写入；成本是测试需分别启动正确监听，不得把 log-control 混入公开路由。 | [三个单元](../../../backend/extensions/system/http/extension.json) · [路由冲突](../../../backend/extensions/system/http/internal/router/conflict.go) · [私有控制](../../../backend/extensions/system/http/log_control.go) · [关闭与排空](../../../backend/extensions/system/http/internal/listener/drain.go) |
| `system.observability.runtime` 发布 `telemetry.observe/metrics`；`system.telemetry.logger` 发布 `telemetry.logger/level-binding` | 局部重构 | 观察、记录及级别控制的现有能力键可保留。metrics 把 `input.work/query_pattern` 输出为 `mongo_regex`，labels 与 tracer 还识别 mongo/smtp/bcrypt 的实现信号。区分协议私有指标与业务可消费的操作，旧 dashboard 由实际 exporter 兼容。需要双跑比较样本、时序和基数。保留允许的传播起点、私有级别租约。 | [观测清单](../../../backend/extensions/system/observability/extension.json) · [映射](../../../backend/extensions/system/observability/internal/metrics/registry.go) · [固定标签](../../../backend/extensions/system/observability/internal/metrics/labels.go) · [跟踪](../../../backend/extensions/system/observability/internal/tracing/tracer.go) · [logger](../../../backend/extensions/system/telemetry/control.go) |
| `system.outboundhttp.client` 发布 `outboundhttp.client`，可选 observer | 保持现状 | HTTP 是实际边界协议。共享出站 Transport、超时与目标传播约束继续托管；请求签名、外部资源路径与响应解释属于调用者。验证关停与客户端复用即可。 | [声明](../../../backend/extensions/system/outboundhttp/extension.json) · [连接复用](../../../backend/extensions/system/outboundhttp/internal/pool/client.go) · [观测](../../../backend/extensions/system/outboundhttp/internal/pool/observation.go) |
| `system.primitives.clock/random` 发布 `time.clock/time.wait/random.bytes/random.strings` | 保持现状 | 生产和测试可替换，稳定时钟及随机源已用于真实调用。值随实例绑定；成本是保留时间/熵失败与可取消等待的约定。 | [原语声明](../../../backend/extensions/system/primitives/extension.json) · [绑定](../../../backend/extensions/system/primitives/extension.go) |

## 公共模块逐包核对

`contracts/go.mod` 依赖仓内 kernel。公共生产包没有 MongoDB SDK import，`audit.WriteFailure` 仍按 Mongo 错误标签识别未决，这一处即使通过依赖图检查也存在协议渗漏。[模块依赖](../../../backend/contracts/go.mod) · [未决分类代码](../../../backend/contracts/infra/audit/event.go)

| 契约、事实 | 裁决 | 利弊及对消费者的影响 | 实物 |
|---|---|---|---|
| SPI Manifest/Profile、版本范围、按 major 选择、具名 `from/to` 与 slot factory/identity/ownedMethod、UnitSink | 保持现状 | 现有机制可表达静态窄端和被动准备。需要分别测试 v1 位置语义、v2 字段、循环与重复项；版本与格式继续独立演进。 | [清单](../../../backend/contracts/spi/manifest.go) · [绑定](../../../backend/contracts/spi/bindings.go) · [单元](../../../backend/contracts/spi/extension.go) · [版本](../../../backend/contracts/spi/version.go) |
| events.health 与 lifecycle，expression 编译和表达 | 保持现状 | 生命周期与健康事件无需数据库。expression 是已有领域表达协议，不接收存储查询；保留编译校验和可删除的表达来源。 | [健康](../../../backend/contracts/events/health/health.go) · [生命周期](../../../backend/contracts/events/lifecycle/lifecycle.go) · [表达](../../../backend/contracts/expression/expression.go) · [编译](../../../backend/contracts/expression/compile.go) |
| `transaction.Transactor.Within(ctx,fn)` 与原文注释 “driver's transaction context” | 增量补齐 | 方法签名与能力不改，写明嵌套、所有者、取消、返回确认以及独立提交的前提。未确认在私有端映射到中立标记；错误需保留原 cause 供私有驱动重试。 | [回调](../../../backend/contracts/infra/transaction/transaction.go) · [实现](../../../backend/extensions/system/mongo/internal/session/transaction.go) |
| `audit.Action/Reference/Outcome/Event/Fact/Recorder/Sink`、`LevelCommand` | 局部重构 | 固定 action、散列化引用、时间和确认语义保留。将 `HasErrorLabel("UnknownTransactionCommitResult")` 迁到私有端，公共分类使用中立提交结果；现有拒绝、未确认、禁用和级别命令的调用者需保持相同结果。 | [事件与事实](../../../backend/contracts/infra/audit/event.go) · [私有命令协议](../../../backend/contracts/infra/audit/level.go) · [决策所有者](../../../backend/extensions/platform/audit/internal/logcontrol/policy.go) |
| `maintenance.Inspection/Finding`、`Retention/Tally`、`Repair/Checkpoint/Batch` | 保持现状 | 现有非负计数、有限标签、owner/version/definition 校验和 token 复制能表达旧检查点。16 MiB token 是兼容上限，128 条是每批上限。代价是继续验证固定 ID、单调进度、只读计划和旧 token 边界。 | [检查](../../../backend/contracts/infra/maintenance/index.go) · [租约之外的动作约定](../../../backend/contracts/infra/maintenance/repair.go) · [保留报告](../../../backend/contracts/infra/maintenance/retention.go) |
| `dependency.Gate/Policy/Factory` 与 `Descriptor{Purpose, LegacyMetric}` | 局部重构 | 预算以 purpose 归属，Open 的无提供者/有非零策略错误保持；去掉新提供者填写历史指标名的义务，旧 env 值按已解析数值判等。现有 Go 结构字段被移除需单列源码兼容。 | [Gate](../../../backend/contracts/infra/dependency/dependency.go) · [描述符](../../../backend/contracts/infra/dependency/factory.go) · [双读策略](../../../backend/contracts/infra/dependency/policy.go) |
| `telemetry.Observer/Sample`、`RecordWork/PageWindow/RecordQueryWork` | 增量补齐 | 语义操作 `query_pattern` 已在使用。只对真实旧系列补充有界的来源声明或 exporter 内映射。不可用 URL、collection、地址、原始异常作为 label。保留无 observer/no-op 与观测失败不影响业务。 | [信号与上下文](../../../backend/contracts/infra/telemetry/telemetry.go) · [工作量](../../../backend/contracts/infra/telemetry/work.go) · [实际导出](../../../backend/extensions/system/observability/internal/metrics/registry.go) |
| `access.Subject/SessionProof/PathProof`、`admission`、`secrets.Reader` | 保持现状 | 无 UID 与 UID 零不同，身份和授权证据独立。令牌/机密仅通过相应已选来源，缺席、未配置和已配置的现有语义保留。实例边界与脱敏仍需验收。 | [权限证据](../../../backend/contracts/infra/access/proof.go) · [准入声明](../../../backend/contracts/infra/admission/admission.go) · [来源](../../../backend/contracts/infra/admission/source.go) · [机密](../../../backend/contracts/infra/secrets/reader.go) |
| `clock.Source`、`entropy`、`config.Section/FieldError`、`fault`、`naturalkey.Digest12` | 保持现状 | 时钟、等待、字节和字符串熵、键级错误、有限故障分类均有协议含义。12 字节摘要由有序键输入产生，不能改变已有对象 ID；位宽相似不足以认定协议绑定 BSON。 | [时间](../../../backend/contracts/infra/clock/clock.go) · [随机](../../../backend/contracts/infra/entropy/entropy.go) · [配置](../../../backend/contracts/infra/config/config.go) · [错误分类](../../../backend/contracts/infra/fault/classify.go) · [错误匹配](../../../backend/contracts/infra/fault/match.go) · [摘要](../../../backend/contracts/infra/naturalkey/digest.go) |
| `media.Reference/Reader` | 保持现状 | 引用比对与 owner 审阅结果是资产使用事实。保留有界翻页与指纹；远程签发和传输细节在集成叶。 | [媒体契约](../../../backend/contracts/infra/media/reference.go) · [具体集成](02-integrations-platform.md) |
| `transport` 的 Route、Middleware、Probe、请求归属、编解码与同源出站客户端 | 保持现状 | `http.Handler`、状态/头/重定向和 origin 属于实际 HTTP 线协议。统一存储不能改变 handler 选择、旧 JSON 缺项或 TLS/来源限制。 | [路由](../../../backend/contracts/transport/route.go) · [中间件](../../../backend/contracts/transport/middleware.go) · [探针](../../../backend/contracts/transport/probe.go) · [操作](../../../backend/contracts/transport/operation.go) · [编解码](../../../backend/contracts/transport/codec.go) · [同源客户端](../../../backend/contracts/transport/httpclient.go) |

**局部重构包说明与断言文字。** naturalkey 的包注释提到 Mongo/BSON/ObjectID，测试失败文案也写有 BSON。这些技术说明应移至数据库私有转换点；有序字符串经 JSON 编码、SHA-256 取前 12 字节的算法和既有测试向量必须保留。这样可让 contracts 连注释和例子都使用中立语义，且不重写存量主键。[包说明与算法](../../../backend/contracts/infra/naturalkey/digest.go) · [固定输入](../../../backend/contracts/infra/naturalkey/digest_test.go)

## 请求边与候选准备

下列 95 是产品 manifest 的 **requires 条目**，不把提供者或槽加进该数。系统四条均在首表列出，余 91 条归领域叶。另有 12 个单元各向 `mongo.setup@1` 贡献一次，池接收一次。四个提供的旧键分别由 pool、adapters、maintenance-reader、repair-step 单元各发布一个。已中立的 `transaction.within@1` 有 17 次 requires，`storage.write-readiness@1` 有一次。把所有带 “mongo” 的文件合并改名会同时漏掉没有该前缀的审计分类及保留不该公开的函数型 setup。[原生能力及接收槽](../../../backend/extensions/system/mongo/extension.json) · [修复提供者](../../../backend/extensions/system/mongomaintenance/extension.json) · [业务分账](03-domain-ledger.md)

| 请求键 | 条数 | 边界与裁决 |
|---|---:|---|
| `mongo.database@1` | 50 | 重新设计。取句柄能读写任意集合，按实际消费者换有限读写事实。 |
| `mongo.adapters@1` | 26 | 重新设计。文档解码、聚合、索引动作连同原生 options 留在数据库实现。 |
| `mongo.maintenance-reader@1` | 16 | 重新设计。每个使用者声明其固定检查/计数输入和返回的有限诊断事实。 |
| `mongo.repair-step@1` | 3 | 重新设计。序列构造细节与游标留在数据库实现，领域继续选择修复定义及权限。 |

原准备顺序也是数据兼容证据。下列均为 **ID(order, suborder)**，省略在源码中的 suborder 默认值在这里写成 0。迁移后准备须按选集启用，维护和只读工具不能因与写单元同包而执行 DDL。

| 顺序 | 声明 owner 和源码 |
|---|---|
| `rbac(10,0)` | [rbac](../../../backend/extensions/domains/identity/rbac/mongo.go) |
| `accounts(20,0)`、`profiles(20,1)`、`invitations(20,2)` | [accounts](../../../backend/extensions/domains/identity/accounts/persistence.go) · [profiles](../../../backend/extensions/domains/identity/profiles/extension.go) · [invitations](../../../backend/extensions/domains/identity/invitations/extension.go) |
| `factors(30,0)`、`block(40,0)`、`video-management(50,0)` | [verification](../../../backend/extensions/domains/identity/verification/mongo.go) · [blocking](../../../backend/extensions/domains/community/blocking/extension.go) · [videos](../../../backend/extensions/domains/video/videos/extension.go) |
| `video-tag(60,0)`、`video-vote(70,0)`、`history(80,0)` | [tags](../../../backend/extensions/domains/video/tags/mongo.go) · [votes](../../../backend/extensions/domains/video/votes/setup.go) · [history](../../../backend/extensions/domains/library/history/mongo.go) |
| `video-comment(90,0)`、`favorites(100,0)` | [comments](../../../backend/extensions/domains/video/comments/setup.go) · [favorites](../../../backend/extensions/domains/library/favorites/mongo.go) |

## 五个进程与六个选集

以下裁决均为 **保持现状**。进程入口只负责信号、选择对应发行与失败退出，业务策略和数据库参数位于所选单元。每行的成本是迁移后仍需分别核对构建闭包、 stderr、退出和释放路径。最小发行用于证明未选依赖无需存在。完整配置别名和运维动作见[进程与配置](07-process-config.md)。

| 入口 | 基线选集（单元数）与存储接线 |
|---|---|
| [server](../../../backend/cmd/server/main.go) | [serverfull](../../../backend/extensions/catalog/serverfull/profile.json)（124）。pool、readiness、adapters、auditstore.sink 供 HTTP/平台使用。 |
| [data-maintenance](../../../backend/cmd/data-maintenance/main.go) | [datamaintain](../../../backend/extensions/catalog/datamaintain/profile.json)（28）。pool、maintenance-reader、repair-step、run 及已选动作，单次完成后退出。 |
| [mail-delivery-ops](../../../backend/cmd/mail-delivery-ops/main.go) | [maildeliveryops](../../../backend/extensions/catalog/maildeliveryops/profile.json)（5）。pool 和邮件交付处置单元，不借用 server 的初始化清单。 |
| [video-index-ops](../../../backend/cmd/video-index-ops/main.go) | [videoindexops](../../../backend/extensions/catalog/videoindexops/profile.json)（5）。pool 和视频索引的运维单元。 |
| [video-index-worker](../../../backend/cmd/video-index-worker/main.go) | [videoindexworker](../../../backend/extensions/catalog/videoindexworker/profile.json)（11）。pool、adapters 与索引恢复 worker 有独立存活和停机要求。 |
| 无对应 `cmd` | [minimal](../../../backend/extensions/catalog/minimal/profile.json)（0）。为将来扩展预留的验证基点，不引入空数据库实现。 |

下一步的工程决策落在[数据库、事务与动作落位](04-database-design.md)，字段与依赖接线可对照[绑定账](09-binding-ledger.md)。
