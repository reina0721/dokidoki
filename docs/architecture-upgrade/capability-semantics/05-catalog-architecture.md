# 六个发行选集、条件编译与架构红线

[总览](README.md) · [具名绑定底账](09-binding-ledger.md) · [数据库设计](04-database-design.md) · [批次与验收](08-rollout-gates.md)

## 可从 Git 树复算的选集

在 `b5b21ea` 按生产发现深度读取四象限清单，取 `profile.selected` 与所有声明 ID 做集合差，再对照每个正常生成文件里 `c.Bindings`、`c.Loaders`、`c.SectionLoaders` 的实际赋值。43 份清单均为 format 2，六份 profile 均为 format 1。156 个不同声明都有至少一个发行选择，没有悬空 ID。下表“正常绑定”是源文件的静态计数；本次未启动这些发行。

| Profile 与选集源 | 单元 / 叶 / 正常绑定 | 职责与禁止多装的内容 | 旧标签区域的第一处诊断 |
|---|---:|---|---|
| [serverfull](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/serverfull/profile.json) | 124 / 42 / 124 | 95 个域单元、10 个平台、5 个集成、14 个系统单元；26 个贡献者提供 111 条产品路由。 | [accounts.setup 缺 RegisterSetups](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/serverfull/catalog_c615d0c3f78980e5_gen.go) |
| [datamaintain](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/datamaintain/profile.json) | 28 / 17 / 28 | 23 个域贡献单元、5 个系统单元；需要报告、巡检和修复，不能启动 HTTP 或上游客户端。 | [accounts.retention 缺 RegisterRetention](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/datamaintain/catalog_c615d0c3f78980e5_gen.go) |
| [maildeliveryops](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/maildeliveryops/profile.json) | 5 / 4 / 5 | 读/处置投递收据，含时钟；没有邮件发送器、验证码挑战端或 HTTP。 | [verification.delivery-statements 缺 BindReceiptReview](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/maildeliveryops/catalog_c615d0c3f78980e5_gen.go) |
| [videoindexops](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/videoindexops/profile.json) | 5 / 3 / 5 | 库存、意图及人工处置，不载入外部搜索或 HTTP。 | [videos.index-intents 缺 RegisterIndexIntents](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/videoindexops/catalog_c615d0c3f78980e5_gen.go) |
| [videoindexworker](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/videoindexworker/profile.json) | 11 / 7 / 11 | 有搜索投影、出站 HTTP、依赖保护和时钟；没有站点监听或图片签发。 | [同一 RegisterIndexIntents 缺失](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/videoindexworker/catalog_c615d0c3f78980e5_gen.go) |
| [minimal](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/minimal/profile.json) | 0 / 0 / 0 | 无进程入口，是可编译空选择的对照；解析、装配后为空计划。 | [唯一且无条件的生成文件](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/minimal/catalog_gen.go) |

**裁决：保持现状。** 保留六种发行的用途、五个入口和三模块边界。新单元由真实消费者及资源所有权驱动，迁移后计数可以变化；冻结的是能力覆盖与禁止依赖。将来每次按声明求并集，再用可执行绑定与物理编译闭包对照；仅数目录会漏掉“选了却不能运行”。[包闭包与最小发行测试](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/closure_test.go)

## 为什么会生成能编译的失败发行

1. `scan.Discover` 按叶根发现 `extension.go`、收集注册和加载符号、具名记录及 `api` 签名。扫描器读取文件名和 build constraint，按目标区域求可见符号。[发现](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/extcatalog/internal/scan/discover.go) · [平台条件](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/extcatalog/internal/scan/platform.go)
2. `emit.Generate` 在各区域验证并渲染，然后按结果聚合。唯一可运行区域保留 `catalog_gen.go` 名字，其他区域可输出带哈希的文件。`render` 在错误分支写入声明和 `Diagnostics`；抽样从五个文件均能直接看到这一分支，没有正常绑定。文件名的同一串哈希表示同一条件表达式，并不表示五种发行的错误相同。[生成与诊断](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/extcatalog/internal/emit/source.go)
3. `assemble.Build` 先看 `c.Diagnostics`，有诊断即在配置和构造前返回；`generate` 能落盘这一诊断变体，针对坏区域的 `check` 会报错。普通 `go build` 成功不能替代装配验证。五个非空发行各有一正一反文件，minimal 仅一个，全仓生产目录合计 11 个生成文件。[构建分支](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/assemble/start.go#L178) · [check](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/extcatalog/main.go)
4. 60 个业务 Go 文件首部精确为 `//go:build !dokidoki_independent_store`，含 53 个非测试文件和 7 个测试文件。下表列全文件；路径均相对各叶，取消标签也要迁移测试内容和旧嵌入签名。

| 域叶与基线目录 | 被该条件排除的文件 |
|---|---|
| [community/blocking](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking) | `extension.go`、`extension_test.go`、`index_maintenance.go`、`native_register.go` |
| [community/feedgroups](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedgroups) | `asset_uses.go`、`mongo.go` |
| [community/relationships](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/relationships) | `mongo.go`、`mongo_test.go` |
| [identity/accounts](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts) | `index_maintenance.go`、`persistence.go`、`repair_maintenance.go`、`retention.go` |
| [identity/invitations](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/invitations) | `extension.go`、`index_maintenance.go`、`native_embedding.go` |
| [identity/profiles](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles) | `asset_uses.go`、`extension.go`、`extension_test.go`、`index_maintenance.go`、`native_register.go` |
| [identity/rbac](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/rbac) | `index_maintenance.go`、`mongo.go`、`path.go` |
| [identity/verification](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification) | `delivery_statements.go`、`embedded_mail.go`、`index_maintenance.go`、`mongo.go`、`retention.go` |
| [library/assets](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/assets) | `store.go` |
| [library/favorites](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites) | `index_maintenance.go`、`mongo.go` |
| [library/history](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history) | `extension_test.go`、`index_maintenance.go`、`mongo.go` |
| [video/comments](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments) | `api/read.go`、`http.go`、`index_maintenance.go`、`mongo.go`、`repair_maintenance.go`、`retention.go`、`setup.go` |
| [video/danmaku](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/danmaku) | `api/read.go`、`http.go`、`mongo.go` |
| [video/tags](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags) | `index_maintenance.go`、`mongo.go` |
| [video/videos](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos) | `asset_uses.go`、`extension.go`、`extension_test.go`、`index_maintenance.go`、`internal/indexstate/facts_test.go`、`native_index_worker.go`、`repair_intents.go`、`repair_intents_test.go`、`repair_maintenance.go`、`retention.go` |
| [video/votes](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/votes) | `http.go`、`index_maintenance.go`、`mongo.go`、`setup.go` |

**裁决：局部重构。** 逐叶先拿掉根包及公开 `api` 对原生文件的无条件编译依赖，把已确认的注册改成真实、无标签的具名调用，再移除那个叶的测试标签。让生成器从新输入重算所有受影响输出，由 `Reconcile` 删除过期托管文件。不手删仍受输入条件驱动的产物。清退完成时六选集各一份无条件 `catalog_gen.go`；正式发布清单中出现缺注册、非空诊断或哈希旁路一律失败。[托管文件校验与清退](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/extcatalog/internal/emit/files.go)

**裁决：保持现状。** 保留通用生成器处理真实 GOOS/GOARCH、独立消费方和非法输入报错的能力。操作系统文件锁、审计 journal 的安全路径、测试用副本集目录权限，以及显式灾备演练的测试标签具有实际平台或操作理由。验收应扫描生产注册的条件来源，不能把所有 Go build tag 一刀删除。[生成器锁](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/extcatalog/internal/emit/lock_unix.go) · [journal 平台实现](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/auditstore/internal/ledger/path_unix.go) · [独立演练](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/recoverydrill/drill_test.go) · [生成器条件性回归](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/extcatalog/fingerprint_test.go)

## 现有测试为何接受了这些边界

| 基线规则与命中证据 | 裁决 | 替代证明与成本 |
|---|---|---|
| [native_embedding_test](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/native_embedding_test.go) 的 `nativeEmbeddingFile` 精确识别该负标签；`embeddedSignatures` 从外部夹具的函数类型赋值回推历史 ABI，`embeddingTypes` 与 `portDeclaration` 给特定签名放行。 | 重新设计 | [旧 ABI 与调用清册](10-go-consumers.md)中的变更须先由审阅人批准；将仍中立的函数保留并测之。对含 native 参数的外部调用输出逐符号迁移表，保留基线版本供老调用方固定。取消从标签自动推导豁免。 |
| [identity store](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/identity_storage_replacement_test.go)、[social](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/social_repository_replacement_test.go)、[blocking](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/block_page_replacement_test.go)、[history](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/history_reader_replacement_test.go)、[roles](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/rbac_reader_replacement_test.go)、[relationships](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/relationship_reader_replacement_test.go)、[profile/video](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/joined_view_replacement_test.go) 共 7 个测试文件通过 `-tags` 删除真实实现，有的特意断言默认构建失败。加上上一行共 8 个引用该标签的架构测试文件。 | 局部重构 | 复用现有夹具与响应/事务断言，去掉标签及“默认必须坏”的断言。用普通选择、从干净副本移除原 provider 并重生选集，同时检查缺供给时早于 I/O 失败。正常产品仍只有原实现。 |
| [中立口扫描](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/neutral_ports_test.go) 的 `nativeAdapter` 给三个系统叶全部、集成除 api 外的包及若干域私有路径豁免；`nativeRegistrations` 识别 `mongo.*` 和维护槽；[声明检查](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/neutral_debt_test.go) 仅对部分历史键及 HTTP 原生依赖明确拦截。 | 重新设计 | 保护叶根、所有 api、contracts 与生成公开签名；仅在确认的内部实现路径检验并允许方言。禁用 engine 前缀作为放行凭证。负例含包装/别名、匿名字段和注释掉的注册；正例含私有驱动查询、协议头及历史线字段。 |
| [物理所有权](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/ownership_test.go)、[投影读证明](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/projection_ownership_test.go) 将只读投影特判绑在“整叶仅一个 unit 且需要 mongo.database”；feed 合并后前提消失。 | 重新设计 | 按选中单元、具体构造与物理调用图定位只读投影，只授予实际读的集合；有写、未知集合或布局调用一律失败。业务写权与唯一 owner 按物理动作逐项维持，不能因为多种查询共用数据库目录就通过。 |
| [具名调用](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/named_production_test.go)、[注册不可执行 I/O](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/thin_entry_test.go)、[声明与选集方向](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/quadrant_graph_test.go)、[源和包边界](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/imports_test.go) 已验证多层约束。 | 增量补齐 | 保留现有规则与负例，附加以下结构断言。代价集中在跨目标静态分析，放在最终架构门禁，常规变更执行单规则和夹具。 |

### 升级后的可执行红线

| 守卫输入 | 拒绝条件 | 必须通过的对照与诊断 |
|---|---|---|
| 路径（含目录名、文件名、包名）、真实生产清单与 profile | 四象限、五域的层深改变；集成集合与五能力目录不一致；业务顶层含引擎/厂商；多出没有 manifest/消费者的叶或另一套引擎。对 ID、register、load、to/from、factory/method/identity、requires/provides、accepts/contributes、after、providers、配置选择器逐字段查词。 | 分割大小写、连字符、下划线与已知复合词；涵盖 mongo/mongodb/bson、Cloudflare/CF Images/CF Stream、AWS/Secrets Manager、Elastic/Elasticsearch、SMTP 以及常见数据库产品拼写。明确技术词与品牌词域，不用裸子串误报普通词。输出路径、字段、owner、unit、证据及替代方向。 |
| 全包 AST、go/types 与非默认构建的源文件 | 通用边界出现原生句柄/回调或导出别名、错误标签、方言、any/ctx 偷渡、不同叶直接导入。只在私有仓储和宿主驱动实现中允许有类型的底层连接访问。 | 沿类型别名、嵌入和方法集跟踪到对象定义；对直接调用、保存获取函数、测试标签藏代码分别放反例。审计目的库须在 auditstore 私有层。 |
| 宣告图、生成源码、编译包闭包、宿主图 | 六发行之外的生产 profile，选择非法或孤立，声明未入任何产品且无经审阅用途，注册符号缺失，诊断-only，注册带存储条件、伪生成文件或无消费的通用数据库方法。主动需用逆流，资源依赖与宿主图不一致。 | 各正式 profile 重新生成/检查，比较选择集、实际绑定/加载与 go list 闭包；空选集应零业务叶、零第三方驱动。普通装配跑缺供给负例、正向业务路径和两实例隔离；无标签。不能以生成物里有 ID 字面量算执行成功。 |
| 环境、遥测、第三方与既有落盘边缘 | 新的厂商拼写出现在通用 selector/指标维度/错误协议；旧键逃逸出所属兼容转换，物理资源跨叶硬编码。 | 单测语义事件到既有指标/告警的输出映射；精确到持久字段/CLI 输出/线 DTO 兼容项。实驱动依赖在产品模块、还原演练或测试工具里按职责出现是预期；kernel、contracts 模块连测试闭包都不得引入它们。 |

### 历史档案与活文档

**裁决为增量补齐。** 基线至少有 51 份 Markdown 的 162 个相对链接指向当时的两个系统目录、五个集成目录及 feedmongo。署有历史版本的不可变页按已登记 Git blob 和基线树核验，读者从固定版本浏览正文及相对路径。本专题的审计源码链接使用取证提交的完整对象 ID。活文档逐次核对工作树的新位置。运行文档门禁需要取得相应 Git 提交及其 blob；使用浅克隆或源码压缩包时，可在完整 Git 副本运行检查。[固定版历史目录](https://github.com/reina0721/dokidoki/tree/e82dc0a549695549b03bd27789f343b90a937462/docs/architecture-upgrade) · [现行实现指南](../../../backend/extensions/README.md) · [本地链接检查](../../../backend/tools/doccheck/check.mjs)

### 根注册与物理删除

沿用 v2 的既有叶根 register/load。删叶演练移除整个数据 owner，剔除其 profile 选择，并对余下选集重新生成、检查、编译、真实运行。替换同叶可选仓储时，实验同时物理移除其注册源和仓储实现，再验证 HTTP/纯用例的编译闭包与响应。失去必要贡献的反例必须在构造前失败。避免以编译标签或额外的注册包发现机制模拟移除。[自治仓储](04-database-design.md) · [选集验证](08-rollout-gates.md)
