# 外部 Go 嵌入调用者的版本边界

[总览与已定边界](README.md) · [产品注册与标签](05-catalog-architecture.md) · [数据库实现边界](04-database-design.md) · [HTTP 契约](06-http-compat.md) · [实施批次](08-rollout-gates.md)

Go 调用者可以导入当前产品模块的叶根和 api。使用既有 HTTP 或五个命令的部署可以沿用旧输入；直接编译 `func(history.Database, history.CollectionSource)…` 的程序还有一个独立的源码兼容问题。Go 包路径、具名类型、方法集和函数参数次序都是可观察面。在同一公共包保留一个返回 `*mongo.Database` 的方法，仍会向新调用者暴露原生类型。目录移动且不保留旧包时，即使函数形参全中立，旧 import 也要改。[旧入口的实际外部调用](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/testdata/nativeidentity/history_test.go) · [生产中立方向约束](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/imports_test.go)

## 基线调用证据

以下 38 项是架构守卫所读取的外部测试夹具中，显式将导出函数赋给具体函数类型的断言。数字描述源码引用，不代表有 38 个在用部署，也不表示每项都直接包含驱动类型。完整签名见每行源文件；此外有普通调用式夹具和系统/集成已导出的旧 API。

| 夹具、数量 | 被固定的入口 | 影响裁决 |
|---|---|---|
| [contentlegacy](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/testdata/contentlegacy/registration_test.go#L35)，27 | blocking.RegisterHTTP/BindHTTP；comments.RegisterRead/RegisterHTTP/BindHTTP；danmaku.RegisterRead/RegisterHTTP；favorites.RegisterHTTP/BindPolicyHTTP；feedgroups.RegisterAuthors/RegisterHTTP/BindHTTP/BindAdmission；history.RegisterHTTP/BindHTTP/BindPolicyHTTP；relationships.RegisterHTTP/BindHTTP；tags.RegisterHTTP/BindHTTP；videos.RegisterReadHTTP/BindReadHTTP/RegisterManagementHTTP/BindManagementHTTP/BindManagementSources；votes.RegisterSummary/RegisterHTTP | **局部重构**。区分直接含原生形参、通过命名 record 间接泄露、完全中立三类；前两类按窄口迁移，第三类保留。真实的 4 条视频管理路由注册仍须核对 owner、方法和处理器。 |
| [history](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/testdata/nativeidentity/history_test.go)、[profiles](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/testdata/nativeidentity/profiles_test.go)、[rbac](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/testdata/nativeidentity/rbac_test.go)、[relationships](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/testdata/nativeidentity/relationships_test.go)，合计 5 | RegisterWatch、RegisterHTTP、RegisterPath/RegisterHTTP、RegisterRead | **局部重构**。保留各自成功值、日历记录、路由个数和未授权行为；由外部编译包证明它只注入中立的读/决策端口，代价是旧 native 参数调用处改写。 |
| [identitystorageembed](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/testdata/identitystorageembed/registration_test.go#L27)，6 | accounts.RegisterStore、invitations.RegisterHTTP、verification.RegisterRuntime/RegisterDeliveryStatements/BindMailWait/BindReliableMail | **增量补齐**。覆盖身份事务、模板、时钟和投递收据之间的真实调用。架构守卫会读出这里的签名，普通 `./...` 不自动枚举 testdata，现有 [native_registration_test](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/native_registration_test.go) 显式启动的是另两个目录。实施时让分代外部夹具真正编译并执行。 |
| [filterconsumers](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/testdata/filterconsumers/policy_test.go)、[mongoadapters](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/testdata/mongoadapters/fixture.go) 等普通调用 | 包括阻止规则进入视频、评论、弹幕三种读模型，及 per-database 的 native 夹具 | **局部重构**。保留行为断言和相同数据，新的公开入口由测试外部包使用；真实 Mongo 建数/故障断言可以留在私有实现测试。类型赋值通过仍不足以证明这些回归。 |
| 物理移动的系统、集成和读模型导入，以及其导出的旧帮手 | system/mongo/api 的 Database/Setups/Adapters、mongomaintenance 的 legacy Register、各集成的 Register/Bind、feedmongo/api.Reader | **重新设计**。为明确迁移的调用提供旧路径、旧签名、新契约和相应编译样例；保留已中立业务返回形状的可赋值性。不能把旧名重导出别名算作通用根已经纯净。详见[系统](01-system-contracts.md)、[集成](02-integrations-platform.md)、[业务域](03-domain-ledger.md)。 |
| 既有外部 v1 manifest、profile 与生成器 archive 指纹 | 生产 43 叶为 v2，归档消费者仍在仓库中验证另一格式 | **保持现状**。新字段按需可选；保存既有输入的解析、选择/指纹契约并运行已有归档消费用例。代价是继续维护生成器的两代格式。并非要求继续提供原生 Go 根入口。[归档读取](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/archive_reader_test.go) · [归档消费](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/archive_consumer_test.go) · [指纹](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/extcatalog/fingerprint_test.go) |

## 清退与回切

已裁定直接清退具有原生参数的签名、旧包路径和存储构建标签。保留中立且有实际消费者的入口。将外部测试包迁至新用例接口或私有仓储测试，逐项保住权限、原子性、路由、原始字节和副作用断言。

回退使用相匹配的旧二进制和配置。HTTP、五命令、存量数据、部署键及可观察出口分别验收；旧符号、未执行的签名断言和旧条件标签不能作为永久兼容层。
