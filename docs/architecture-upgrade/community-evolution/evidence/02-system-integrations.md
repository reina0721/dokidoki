# 批次 2　系统与第三方适配接线

本组接续问候、基础随机源和 feed 首迁，覆盖 14 个叶的 19 个单元。清单和 Go 声明核对出 31 项依赖（其中 16 项可选）、22 个发布能力、6 个聚合接收槽、11 个宿主单元接收端、14 个按 section 加载的设置和 1 个配置源。可选项维持各自原有零值与 fallback 策略。[首迁与门禁](02-binding.md) · [具名协议](../binding-design.md)

另取首迁提交 `f83ce30` 的 14 份原清单，逐份与具名候选作结构比对。剥去新格式号、角色与端点字段后，所有键值及数组顺序均相等，涵盖配置字段、版本、依赖范围、optional、fallback、贡献 ID 和排序策略。逐叶结果已写入本机批次记录 `02/system-integration-legacy-projection.txt`。

14 个叶的末次发布日志全部以 PASS 结束。每个候选都完成六个发行的 generate/check，共 168 次生成与校验，并通过该叶全部包、六个 catalog 及下表所列的完整站点消费测试。2026-12-03 11:28:26（UTC−05:00）完成最后一次图片兼容入口复验。核对 56 份暂存文件，其字节均与实际工作树中的已发布文件相同。逐叶原始日志位于 `backend/.cache/architecture-evidence/community-evolution/02/<叶 ID>.txt`。

| 叶 | 接线与保留的消费者 | 逐叶消费检查 |
|---|---|---|
| system.config | `Register()` 无输入输出，配置源继续通过 `Source` 提供。 | `TestFullSelectionPreflightsBeforeConfiguration` |
| system.auditstore | 将数据库、日志、观察器、时钟、宿主与设置一起交给审计存储。原来省略时钟的入口退出。 | `TestServerfullHTTPSAuditFacts` |
| system.dependency | 配置与可选观察器构造五组通道，搜索拥塞与主库就绪检查相互独立。 | `TestServerfullIsolatesSearchConcurrency` |
| system.http | 路由表与中间件分别进入 `Routes`、`Layers`。私有指标监听器和日志控制监听器各有自己的输入记录。观测夹具的五个单元也使用同一个生产分发入口。 | `TestGeneratedHTTPObservation` |
| system.mongo | 连接池分别发布 `Database` 与 `Transactor`；就绪探针接收已选数据库。三项原生适配能力各取一个输出字段。旧的联带探针注册、单输出 `RegisterAdapters` 仍有独立嵌入契约。 | `TestBatchHTTPMongo` |
| system.mongomaintenance | 检查、修复、保留报告各进入自己的接收槽；旧的嵌入检查入口显式构造空报告集合。 | `TestDataMaintenanceCommandUsesOnlySelectedDatabaseWork` |
| system.observability | 观察器与私有指标 handler 分别从 `Observer`、`Metrics` 取得。追踪测试沿正式记录取得观察器。 | `TestGeneratedHTTPObservation` |
| system.outboundhttp | 客户端的宿主所有者与可选观察器具名注入。原来省略观察器的短入口退出。 | `TestServerfullSearchObservation` |
| system.telemetry | 日志实例与可调级对象分别发布，控制单元具名接收所选 logger、绑定对象与审计记录器。省略第二输出的 `Bind` 已清退，宿主封存测试直接取 `Logger`。HTTP 观测夹具仍调用独立 `Register(level)` 创建测试日志。 | `TestInvalidLoggingPreventsSiteConstruction` |
| integrations.awssecrets | 凭据设置、借用的 HTTP 客户端和预算通道进入同一记录。`Register(Config, *http.Client)` 的旧签名有编译见证，内部转调具名入口。 | `TestGeneratedHTTPObservation` |
| integrations.cfimages | 头像、视频封面、分组封面分别取 `Avatar`、`VideoCover`、`GroupCover`。老 `Register(settings, client)` 和 `Bind(settings, client, channels)` 沿用系统时钟及安全随机源。外包测试分别从这两个签名实际发起三类上传与带预算的预约。 | `TestProfileWireReviewAndPersistence` |
| integrations.cfstream | 预约创建使用具名设置、HTTP 客户端和预算通道。省略通道的老包装退出。 | `TestContentTUSWireAndUpstream` |
| integrations.elasticvideo | 读索引与写索引分别发布，动态发现继续按原宿主管理。已发布的嵌入入口 `Register`、`Bind`、`BindAccess` 保留其私有连接策略。 | `TestVideoIndexOperatorAndWorkerRecoverLegacyInventory` |
| integrations.smtp | 具名设置、观察器、预算通道交给发件端。保留有编译见证的 `Register(Settings)`；此前仅传递可空通道的中间包装退出。 | `TestRegistrationWireCredentialsMatchStoredAccount` |

逐叶脚本还运行 `TestFullHTTPAnonymousWire`，使用完整选集与原始 HTTP 金样。原生 SMTP 的凭据判定、预算拒绝和真实 STARTTLS 发件由该叶对本机测试服务验证。镜像中的 HTTP 观测夹具另行生成并反向校验 httpbasic、httpobserved 两个 profile，编译后运行 10 个分发、恢复、探针和响应测试。[站点原始响应](../../../../backend/tests/compat/route_wire_test.go) · [SMTP 预算](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/acceptance/channel_test.go) · [STARTTLS 发件](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/acceptance/starttls_test.go) · [HTTP 观测夹具](../../../../backend/tests/compat/http_observation_test.go)

原工作树的出站 HTTP 重定向用例重复运行 8 次有 6 次失败。快速回环请求偶尔落在 Windows 的同一时钟刻度，旧测试要求样本耗时严格大于零。两处测试服务分别延迟 5 毫秒，并要求每份样本覆盖这段时间。独立重复 12 次全部通过。[计时见证](../../../../backend/extensions/system/outboundhttp/internal/pool/observation_test.go)

把本组 14 个叶合并到隔离工程后，六个 catalog 均重新生成并通过包测试。四项独立架构实验在 128.913 秒内通过，包括删除 HTTP 后启动 Mongo、删除观察 SDK 后运行服务、换出出站传输后运行协议探针与完整媒体 HTTP、删除无关 owner 后构建并运行投递检查器。[Mongo 单独运行](../../../../backend/tests/arch/mongo_only_test.go) · [观察 SDK 移除](../../../../backend/tests/arch/observation_removal_test.go) · [传输替换](../../../../backend/tests/arch/p2_outbound_test.go) · [投递检查器](../../../../backend/tests/arch/recovery_release_test.go)

嵌入方承诺另按旧验收逐条核对。Mongo 的数据库访问器、事务和主库检查覆盖联带探针旧入口，单输出适配器仍按原签名提供；ES 的旧读写注册继续支持共享或独立凭据。图片叶的旧构造器为组件提供默认时钟和安全随机源，生产 manifest 只选具名绑定。AWS 和 SMTP 各保留独立的函数类型断言。[Mongo 就绪](../../foundation-review/evidence/04-readiness.md) · [单项适配器](../../foundation-review/evidence/11-mongo.md) · [ES 读写](../../foundation-review/evidence/12-elastic.md) · [图片默认来源承诺](../../foundation-review/evidence/11-time.md) · [外部签名调用](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/api/sign_test.go) · [外部预算调用](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/reservation_test.go)
