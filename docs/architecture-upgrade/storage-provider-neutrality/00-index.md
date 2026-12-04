# 主存储与外部能力解耦 · 架构审阅稿

批 0 至批 8 已完成。Mongo 和纯 Go 文件型 SQLite 均已运行五种负载及六条业务链，发布制品、缺提供者诊断和物理删源结果见[批 8 终验](evidence/batch-8.md)。审阅正文保留起始提交 `b5b21ea320bffaa4575b11cf595c19c86957f74f` 的取证和逐项设计。线上迁移、原生高可用和切主按生产专项实施。[对外历史规格](../../distill-spec.md) · [基线选集](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog) · [架构守卫](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch)

## 审阅顺序与完整清单

| 要回答的问题 | 主文档 | 逐项底账 |
|---|---|---|
| 哪里与 Mongo 绑定，哪些是真正的生产入口 | [01　存储耦合与构建根因](01-storage-inventory.md) | [清单每条边](01a-manifest-edges.md) · [构建标签与诊断](01b-build-closure.md) · [根包注册 ABI](01c-root-abi.md) · [原生类型传播](01d-native-types.md) · [直接驱动导入](01e-driver-imports.md) |
| 通用机制和原生驱动如何分界 | [02　存储契约、包拓扑与系统宿主](02-storage-contracts.md) | [106 个能力与 12 个槽](08-binding-ledger.md) |
| 每个业务叶的用例、模型、仓储和跨叶读如何迁移 | [03　21 叶逐项裁决](03-domain-ports.md) · [04　PostgreSQL / MySQL 等价设计](04-relational-equivalence.md) | [域源文件、联查和隐式能力](03a-domain-evidence.md) |
| 哪些外部协议可以替换，哪些必须继续兼容 | [05　图片、流媒体、搜索、机密与信使](05-provider-boundaries.md) · [06　部署配置与四个运维进程](06-config-cli.md) | [121 个配置声明](06a-config-register.md) |
| 线上客户端和其他叶如何观察结果 | [07　HTTP 兼容判据](07-http-compatibility.md) · [08　跨叶协议与绑定](08-internal-matrix.md) | [111 路由逐行状态、头与实体](07-route-ledger.md) · [111 路由成功分支与取样缺口](07a-authenticated-coverage.md) · [跨叶提供者与消费者](08-binding-ledger.md) |
| 哪些进程一起跑、何时可放行和撤回 | [09　六条跨进程业务链](09-end-to-end.md) · [10　批次、双发行与删换门禁](10-batches-and-gates.md) · [11　生产基础设施、CDC 与切主条件](11-production-roadmap.md) | 每条业务链的前置数据、失败窗口和独立读回断言见 09；每批的消费者、通过条件及回滚界线见 10。 |

## 可复核的基数

- 四象限共 43 份正式扩展清单、156 个不同单元，六个 profile 的选择并集覆盖 156 个单元。五个非空形态分别选 124、28、5、5、11 个，`minimal` 选 0。共有 22 个物理业务叶；把 feedmongo 的实现归回 feed 后，五组分别有 6、4、3、5、3 个逻辑叶，共 21 个。greeting、probes、avatars 等保留其真实职责。[逐叶清点](03a-domain-evidence.md) · [逐选集清点](10-batches-and-gates.md)
- 对五个 `mongo.*` 能力/槽名，生产清单逐角色计数得 112 项；业务域为 91 次 requires 与 12 次 setup 贡献，系统为 9 项。测试清单另有一项。域生产 Go 的 480 个文件中 147 个直接 import Mongo 驱动。公开 API 即使不 import 驱动也可能把它的 12 字节、错误标签或持久化行形状写成语义。[逐边数据](01a-manifest-edges.md) · [逐文件数据](01e-driver-imports.md) · [协议证据](01-storage-inventory.md)
- 65 个 Go 文件在首行使用否定存储标签，其中 53 个是域生产文件，7 个是域测试，5 个是默认 catalog；另有 5 个正条件的诊断 catalog。启用该标签时生成分支携带 `missing registration symbol`，Build 在开资源前拒绝。只检查能否编出二进制会漏报。根包 223 个 Register*/Bind* 里有 150 个由发行清单直接点名，剩下 73 个含 6 个有生产调用链的函数，不能一刀切。[生成分支](01b-build-closure.md) · [ABI 逐函数](01c-root-abi.md)
- 111 个方法/路径都能对齐清单、操作归属和匿名响应。匿名样本不能证明 111 条成功写路径都成立。管理员删除分组成功后实际可返回 `success:false` 和“管理员通过动态分组信息更新审核成功”；HTTP、业务效果及审计要分别验证。[实际投影](../../../backend/extensions/domains/community/feedgroups/internal/http/members.go#L143) · [逐路由成功证据](07a-authenticated-coverage.md)

## 文档验收与历史证据

本专题的源码审计以 `b5b21ea320bffaa4575b11cf595c19c86957f74f` 为基线。旧归档中已迁出的源码、专题中有行号的已变实现均链接到当时的完整 Git 提交。离线阅读可在仓库根执行 `git archive --format=zip -o historical-source-b5b21ea.zip b5b21ea` 并解压。doccheck 需从 Git 工作树运行，通过 `git ls-tree` 与 `git cat-file` 校验本仓永久链接的对象类型、路径、行号及 Markdown 锚点。CI 检出完整历史。仅含源码文件的压缩包可以阅读，离线执行门禁时请同时提供包含相应提交的 Git 仓库。[审计时的源码](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend) · [链接核验实现](../../../backend/tools/doccheck/history.mjs)

历史批次 10 和 11 的原记录存于忽略目录 `backend/.cache/architecture-evidence/foundation-review/`。两份原始日志均未随仓提供。本专题在历史提交 `142908c623abd573bf72ae14a5c212aea559058c` 单独复跑相关测试，附件保存本次命令、环境及逐项结果。原筛选条件已无法从仓库完整还原。

- 输入与查询原记录为 41 包、71 次顶层测试。本次复跑为 42 包、83 次通过，零失败、零跳过。[输入与查询复跑记录](evidence/input-query-tests.txt)
- 序列与自然键原记录为 9 包、66 次。本次复跑为 9 包、39 个不同顶层测试各两轮，共 78 次通过，零失败、零跳过。[序列与自然键复跑记录](evidence/mongo-tests.txt)

## 核心架构裁决

**局部重构**三模块与四象限内的依赖边。继续使用 extcatalog 静态生成、SPI 具名输入输出和 kernel/host 资源生命周期。业务叶根仅导出语义用例与传输入口；需要具体存储时，由选集显式选择本叶可导入的薄注册子包 `adapters/<provider>`，它的独立子清单获准借用原生宿主，实际代码仍由本叶 `internal/store/<provider>` 隔离。编译器只会按包裁剪，因此生成器要能发现并校验物理注册包及其指纹。所有相邻叶仅经消费方窄端口、共享中立值类型及装配器赋值交互。[生成器的根包假设](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/extcatalog/internal/scan/discover.go#L186) · [目标拓扑](02-storage-contracts.md)

**重新设计**维护执行、审计后端与外部副作用的提交边界。域持有计数、租约动作、会话写互斥、带版本的索引意图与媒体资产引用。维护调度器只调域动作；审计保留本地持久收据并注入落盘后端；业务用例明确哪一段需要同库事务，哪一段必须有根事务完成的证明。保留现网“审核时搜索写失败可以影响业务提交”的同步语义。发布、删除或邮件不允许被数据库自动重试回调重复触发。[当前外呼位置](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/publication/review.go#L57) · [审核、邮件与补偿设计](04-relational-equivalence.md)

**增量补齐**双路径验证。继续使用真实 Mongo 副本集、受限角色和生产进程，另以文件型关系实现同时承接五种负载，从真实 HTTP/CLI 到数据库及外部协议端点。通过清单、类型、监督/排空、实际消费四项证据，再加无标签冷编译和物理删换实验。已有带标签的身份替换验证只覆盖局部，也已有无标签的 feed 读模型替换，两项均可复用。[身份实验](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/identity_storage_replacement_test.go#L16) · [feed 实验](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/feed_reader_replacement_test.go#L152) · [验收规程](10-batches-and-gates.md)

**保持现状**的边界包括 111 个对外方法/路径、写就绪的能力名、按目的限流的既有预算键、驱动宿主的专有配置和经验证的供应商线协议。**全景预留**的内容包括生产 PG/MySQL HA、跨库 CDC、Redis 背板、长连接网关、转码 worker 与第二云的生产部署。每项预留列出第一个消费者、最小行为契约、可量化的启动和退出条件。[外部能力](05-provider-boundaries.md) · [生产启动与回切](11-production-roadmap.md)

## 审批用命名对照

| 现有边界或键 | 建议目标 | 真实消费者 |
|---|---|---|
| 业务清单索取 `mongo.database`、`mongo.adapters`，向 `mongo.setup` 送 DDL | 业务只取 `accounts.credentials`、`blocking.list-page` 等所属域端口；Mongo 原生借用和准备留在其适配/宿主，SQL 自有准备 | 身份用例、屏蔽列表、索引工作者等，各自消费窄方法 |
| `domains.feedmongo.read`、`domains.blocking.mongo-list` | feed 与 blocking 的具名适配单元提供原 `feed.content-page`、`blocking.list-page`；如 `domains.blocking.adapter.sqlite.list` | 现有 `domains.feed.http`、`domains.blocking.list-http` |
| `system.mongomaintenance.run`、`mongo.maintenance-reader`、`mongo.repair-step` | `system.maintenance.run`＋`maintenance.checkpoints`＋三种现有 `maintenance.*` 动作槽；各方言私有实现 | data-maintenance 同一 CLI 的 inspect/plan/apply/verify/retention |
| `MONGO_MAINTENANCE_MODE/REPAIR/REPORT` | `MAINTENANCE_MODE/REPAIR/REPORT`，旧部署双读；实际 pool 继续拥有 `MONGODB_*` | 维护选集及既有脚本 |
| `audit.WriteFailure` 探测驱动标签、可选 `IndexCompletionContext` | `transaction.within` 延用；`transaction.boundary` 与 `ErrCommitUnknown/ErrUnique/ErrNotFound/ErrConflict` 提供显式语义 | 注册、会话锁、媒体引用、视频审核、邮件预留与审计 |
| `system.auditstore.sink` 同包打开 journal、写 Mongo/校验角色 | `audit.sink` 仍供 platform 使用，增加 `audit.destination` 指向可插拔目标；`AUDIT_DESTINATION_ID` 绑定本地日志谱系 | platform.audit、私有运维控制、受监督的审计补投 |
| `naturalkey.Digest12`、跨叶 `ObjectID` | 域内逻辑键/兼容别名；Mongo 保留历史键编码，SQL 用逻辑元组唯一约束 | feedgroups、history、评论/视频的 HTTP 投影与查询 |
| `images.planned`、字符串式 `media.resumable-upload` | `media.image-upload`、`media.resumable-upload@2`；旧 TUS 只在兼容入口和数据端 | assets 的图片/视频预约、avatars、feedgroups、videos |
| 搜索映射 `kvid`、AWS 内置站点逻辑名、SMTP 可选投递阶段 | `video-search.candidates/projection`、`secrets.read`、`mail.delivery@2`；`SECRET_RESOURCE_BINDINGS`、`MAIL_FROM_ADDRESS` | 视频搜索/恢复、站点机密 HTTP、verification 与邮件核查 |
| 服务目的与 `LegacyMetric` 混在一起 | 服务目的留在通用出站预算，存量厂商标签在观测兼容投影；写探针沿用 `storage.write-readiness` | 五个出站适配、观察器；probes 消费写就绪 |

能力的每条原始声明、选择器和真实对端在 [跨叶绑定底账](08-binding-ledger.md)，字段别名、空值、冲突报错及退役期限在 [部署配置](06-config-cli.md)。

## 审阅结论（2026-12-04）

五项均已确认。仓外没有旧 Go 嵌入消费者，业务根可以移除原生签名，仓内调用和行为回归随所属批次迁移。历史分页与 ID、同步审核、文件型 SQLite 完整替代发行和部署双读窗口采用下列建议。实施使用每批一次 L2、批 8 一次 L3 的分层验证。

1. **旧 Go 嵌入的支持范围。** 建议冻结已部署 HTTP/CLI/配置，已知仍支持的嵌入放入显式 opt-in 的独立兼容包；清单未直选且仓内无调用的包装在查清仓外使用后退役。若要求原 import path 和所有旧签名继续编译，原根包就不能达到零 Mongo 闭包，须另行安排旧版制品/模块版本。特别需要决定视频外层事务未提交时已发生远端写的旧嵌入是否随兼容包保留。[ABI 底账](01c-root-abi.md) · [外层回滚测试](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/publication/durable_review_test.go#L221)
2. **历史分页与 ID 的解释。** 建议兼容版冻结已有窗口、缺/空语义和异常：feed 的旧候选没有全局排序，迁移时记录观测顺序并持久化 tie-break；迁移快照之后的新写使用明确的稳定顺序。history 的 `$toInt` 与 53 位 KVID 存在缺口，保留旧响应，把扩展范围/新的全局排序作为显式版本变更。生产计划变化下无序集合不存在唯一可证明的逐页相等值，需要您批准确定性约定。[窗口](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/internal/store/page.go#L51) · [32 位转换](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/internal/store/filter.go#L45)
3. **审核的同步保证与代价。** 建议 HTTP 保持目前上游失败可导致审核失败的承诺，采用持久预留 → 事务外写索引 → 有版本条件的业务提交，旧写晚到以已提交真值纠偏。成本是额外往返、修复队列及短暂的跨系统不一致。若另择“业务先成功、索引最终一致”，需作为线上产品协议变更决定，不能在此次迁移中静默落地。[六条链路](09-end-to-end.md)
4. **验证引擎以及生产启用条件。** 建议本轮用文件型 SQLite、两个独立进程/连接和可持久化外部协议对端跑五种负载；PG/MySQL 的原生角色、行锁、HA、CDC 分别在部署立项后实测。提请确认完整替代发行是本轮退出条件，以及生产启用/安全回切的量化门槛。[双路径](10-batches-and-gates.md) · [生产门槛](11-production-roadmap.md)
5. **部署兼容窗口。** 建议每类新旧键至少双读两个正常发行周期、全部部署已覆盖且连续 30 天无旧键使用后再公告退役。新旧显式不一致报字段不显示值；历史仅旧键的优先级和错误仍按原 loader。旧票据有效期、审计目的地确认及未决收据的处理是回滚约束，同一批需由运维确认。[详细兼容规则](06-config-cli.md)

逐批提交及实测记录随实现归档。[分批执行表](10-batches-and-gates.md) · [批 0 运行基线](evidence/batch-0.md) · [批 1 双后端事务](evidence/batch-1.md) · [批 2 维护与审计](evidence/batch-2.md) · [批 3 身份与邮件收据](evidence/batch-3.md) · [批 4 社区与动态](evidence/batch-4.md)

[批 5 资产、个人库与互动验收记录](evidence/batch-5.md) · [批 6 投稿、审核、恢复与归档](evidence/batch-6.md) · [批 7 双发行与上游替换](evidence/batch-7.md) · [批 8 清债及终验](evidence/batch-8.md)
