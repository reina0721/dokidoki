# 完整扩展位与一期交付边界

[总览](../README.md) · [贡献协议](contribution-protocol.md) · [实施里程碑](../06-migration-and-acceptance/phased-roadmap.md)

本表按当前代码区分类型、已绑定的提供者、真实消费与验收条件。P1–P6 是上一轮迁移；本轮新增工作及五类处置见[底座审阅](../foundation-review/README.md)。

| 已声明类型或静态边界 | 已绑定提供者／实现 | 当前消费 | 守卫与后续接入条件 |
|---|---|---|---|
| host.Unit、TaskScope.Go、host.Once | serverfull 使用 host，系统 HTTP 用受监督的 serve 任务 | 站点、数据维护、视频修复工作进程、视频运维及邮件运维共用 host。archive 与 kernel-only 是独立消费实验，minimal 选集为空 | 新形态用实际 profile 验启动、失败和排空。[交付形态](../../../backend/cmd/README.md) |
| transport.Route、Layer、Probe、Codec[T] | system.http.accept 收 routes 和 layers；domains.probes.http 收 probes。webpolicy 提供 JSON 能力；没有基于 Codec[T] 的 codec 选择器 | 业务叶贡献路由，webpolicy 贡献五层，完整发行的 require-primary 提交可选 Mongo 桥产出的检查。HTTP/chi 处理 JSON、文本、空体、HEAD/TUS | 额外传输有实际消费者时独立声明协议，验卸除 HTTP 后仍可运行。 |
| `webpolicy.response-observation@1`、`transport.Result` | 完整发行的 `platform.webpolicy.json` 提供原 JSON 能力及可选写出观测接口 | access 在请求期间登记本实例的 writer，JSON 失败时提交固定分类。旧 `webpolicy.json@1` 的 v1 提供者可独立使用 | 成功时沿用原 writer；错误区分编码、写出、取消和超时。已提交的状态与字节保留。[写出边界](../../../backend/extensions/platform/webpolicy/internal/codec/write.go) · [请求结果](../../../backend/contracts/transport/operation.go) |
| config.Section、Revision、Watcher | system/config 提供启动快照；当前无 Watcher provider | 所选叶的 Load 读取声明键，自持私有配置 | 需实时消费的本地调级见[配置发布治理](../foundation-review/configuration-delivery.md)；驱动重载要验失败保旧及释放。 |
| *slog.Logger、telemetry.Tracer、Counter、operation.Info | system.telemetry.logger 管理安全 slog，system.observability.runtime 提供实例 Observer/Tracer 和私有指标 handler | HTTP、webpolicy、videos 使用 logger。请求在分派前取得独立关联 ID，Mongo、SMTP 和 HTTP 边界可选消费观察端 | 日志脱敏、关联、真实指标、追踪与导出排空有当前消费，按[运行专题](../foundation-review/runtime-security.md)验收。 |
| transaction.Transactor、Mongo 原生 Setup/Database | system.database.pool 负责池、primary ping、setup、事务、TLS，并可选绑定驱动观察器 | repository 和业务事务显式使用。完整发行显式选 Mongo 就绪桥，池本身可在无 HTTP 的发行运行 | 对慢查询、池等待和无 HTTP 的 Mongo 使用分别验证；新存储按自身需求声明。 |
| outboundhttp.client 能力及各集成协议 | 系统提供借用的 *http.Client，克隆池由所有者关闭。CF 同源创建、AWS 签名、ES 节点控制保留独立客户端策略，SMTP 持独立 STARTTLS 连接。五个通道均可选逻辑操作预算与熔断 | CF、ES、AWS 消费 HTTP；SMTP 交付确认和 ES 节点重试各有特征测试 | 按通道验证父 deadline、重复次数、故障隔离与凭据目的地，保留已有协议。 |
| `expression.Resource`、`Renderer`、`View` | `platform.expression.renderer` 收集已选资源，发布 `expression.renderer@1`。完整发行的 `domains.verification.resources` 提交邮件布局和九语词条 | `domains.verification.templates` 取得 `verification.mail` 视图，`domains.verification.mail` 通过 `verification.templates@1` 渲染后投递 | 同资源 ID 冲突在装配时报错，损坏的资源在开放请求前失败。用独立公告发行验证物理移除邮件资源后的文本与 HTML。[删叶实验](../../../backend/tests/arch/expression_removal_test.go) |
| host.Unit 的阶段、ResourceScope.Defer、SPI 生产贡献槽 | 完整发行的贡献包括路由、管线、探针、database.setup 准备项、校验规则和文本资源 | receiver 核验提交 ID 和归属。`afterContributors` 声明接收单元在贡献者后执行 | 新增贡献沿用现有 SPI，验证冲突、缺接收者和清退后的依赖闭包。[槽位清单断言](../../../backend/extensions/catalog/serverfull/catalog_test.go) |
| bus.Topic、lifecycle.StateChanged、health.HealthChanged | kernel 提供独立有界 Topic 和 host 快照；full 没有把两类载荷接成生产通知 | 关键/可选任务的监督走 host；/readyz 执行探针集合 | 如接状态输出，要验证观察失败隔离；可靠修复的实际用途与内存回执的边界见[数据与执行](../foundation-review/data-execution.md)。 |
| 会话与路径权限、签发、邮件等业务端口 | sessionguard、accounts、rbac、cfimages、smtp 等由所选发行绑定 | 受保护路由同步取得权限或证明；媒体和发码用例等待上游结果 | 以外部身份/供应商替换实验验拒绝顺序、Cookie 和副作用。 |
| spi.Manifest、Profile、Declaration 及版本范围 | extcatalog 生成具体 profile 绑定，assemble.Resolve/Build 预检并封存 | serverfull 选中当前站点能力，其他发行只接自身所需的叶 | 验陈旧绑定、错型、不可满足选择、物理删叶与模块闭包。 |

## 已声明类型与未来提供者的约定

签名分别由 [config.Revision/Watcher](../../../backend/contracts/infra/config/config.go)、[telemetry.Tracer/Counter](../../../backend/contracts/infra/telemetry/telemetry.go)、[transport.Codec](../../../backend/contracts/transport/codec.go) 及 [lifecycle](../../../backend/contracts/events/lifecycle/lifecycle.go)、[health](../../../backend/contracts/events/health/health.go) 的载荷定义。下列约定用于验收将来出现的具体提供者。

- Watch 的回调按单个 owner 串行接收单调 revision。校验或替换失败时不推进已应用修订；宿主继续提供上一个快照，记录失败修订。ctx 取消后退出并释放订阅。域私有快照无跨 owner 读入口。
- `Tracer.Start` 只接受静态操作名称，返回的结束函数由调用者执行一次。Counter 某个 instrument 的名称、单位、允许标签在注册时冻结。远程地址、邮箱及自由输入不能成为 label。拒绝导出不得改变原成功的业务响应。
- codec 的 reader/writer 均由传输宿主借出，实现在调用期使用，遵守 ctx 与端点字节预算。HTTP 端沿用现有 decoder 的空 body、413/400、领域错误三路判别，具体状态仍由 HTTP 入口选择。消息、流式协议可以有独立 framing，遵守相同的 owner、取消、排空契约。
- 持久事件与内存通知使用不同能力键。持久发布契约需明确“事务内写入后返回”“提交后才可见”；持久消费者的 ack 表示处理成功，重投使用相同 event ID，死信和游标归适配器。内存 bus 的 Receipt 仅报告每个订阅队列是否接收，两者不可用同一键直接替换。

## 高风险操作的审计

各受影响的叶在真实裁决处按需注入 `audit.recorder@1`。`platform.audit.recorder` 校验事实并向 `audit.sink@1` 请求持久确认，`system.auditstore.sink` 拥有审计库、独占补投文件和恢复任务。应用普通日志与 HTTP 完成状态不提供持久审计回执。实例级调级经独立环回 mTLS 入口调用受控级别接口，需审计确认。[事实协议](../../../backend/contracts/infra/audit/event.go) · [消费及部署边界](../foundation-review/evidence/09-audit-operations.md)

## 换到无关项目的演示发行

假定另一团队开发“离线归档校验器”。它只选文件源、摘要计算、报告输出和任务驱动四个自有扩展。输入源提供 `Next(ctx)`，校验模块接收源与输出端，驱动提交一个受监督任务。项目可接入观测与系统生命周期订阅，完全不选 DokiDoki、Mongo、HTTP。另一发行用 HTTP 暴露同一校验用例时只另选传输宿主与入口贡献。两种发行共享的只有 kernel、通用 contracts 和可选通用系统扩展；运行时不会读取产品数据库变量。此例保留当时的设计意图。现有可复跑的跨模块实验见[独立消费者](../../../backend/tests/arch/archive_consumer_test.go)和[归档程序](../../../backend/tests/compat/testdata/archive/cmd/archive/main.go)。
