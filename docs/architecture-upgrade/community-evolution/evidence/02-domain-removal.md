# 批次 2 · 二十个域的物理移除、提供者替换与旧 Go 调用

2026-12-03 在 Windows amd64 对具名接线提交 `f3e7a09a3b69014d14e3a76359106b8afae3ca74` 做独立验收。冻结快照有 41 个 v2 叶，其中 20 个是域叶。比对 kernel、contracts、extensions、cmd、工具 extcatalog 和 arch、compat、support 测试的 1217 个文件，将文本行尾规范化后，各文件与接线候选一致。655 个生产文件按相对路径排序，以路径和文件摘要组成的 SHA-256 为 `efff20304e532818f020fe0d64e34c4091e2827bdd020e002c7dd5e06f44e68b`。快照内从源码重新生成并校验六份发行。[各叶复验](02-community-video-library.md) · [验收规程](../gates.md)

## 实际删叶与替换

五项仓内测试串行共耗时 317.000 秒，全部通过。测试自行建立临时产品工程，使用专用可写 MongoDB 副本集，数据库用例使用各自的新库。

| 仓内测试 | 时间 | 观测 |
|---|---:|---|
| TestProductWithoutDomains | 19.16 秒 | 物理上不存在整个 domains 目录。冷编译并运行幸存的内存任务，依赖闭包排除业务域、HTTP、Mongo 与 serverfull。保留原 full 选集的实物在 assemble 阶段退出 1，其公开缺件列表与移走叶的声明逐项相符。[全域删除](../../../../backend/tests/arch/p2_platform_test.go) |
| TestFavoritesPhysicalRemoval | 151.32 秒 | 从存在收藏、未选择收藏的对照起步。分别物理删除收藏和新可选叶，重新生成、冷编译和真实 HTTP 请求。检查工厂是否被调用、集合摘要、无关源码及测试闭包。RemoveFavorites 50.64 秒，RemoveNewOptionalLeaf 51.48 秒。[收藏删除](../../../../backend/tests/arch/favorites_removal_test.go) |
| TestProductAcceptsExternalIdentityAndVerification | 36.10 秒 | 将 accounts.subject、profiles.names、verification.proof 三个键显式选到外部提供者，实际运行 HTTP 与 Mongo 对照，随后换入仅提供旧 JSON 能力的外部 v1 叶。消费者源码指纹在两轮前后相同。[身份替换](../../../../backend/tests/arch/identity_replacement_test.go) |
| TestFullProfileRequiresPathPermissionBeforeIO | 80.91 秒 | 匹配的路径权限实例进入配置、listener、pool、SMTP 各一次。物理移走与不兼容 major 两种实际命令均在上述四项及 SMTP 连接计数为零时拒绝。三个子场景分别用时 18.32、35.50、27.09 秒。[权限与资源探针](../../../../backend/tests/arch/permission_provider_test.go) |
| TestGeneratedPrimitivesAcrossInstances | 29.27 秒 | 临时工程移走原时钟、随机数叶，改接替代者。两个真实实例实际消费替换来源，覆盖业务时钟回拨和安全随机源失败。[基础来源替换](../../../../backend/tests/arch/primitives_replacement_test.go) |

## 逐个移出源目录

额外在同一快照内复用仓内测试夹具，对 20 个域逐个运行。每次将一个完整域目录搬到模块外，独立从原清单与 full 选集计算缺失 ID。重新生成并编译的 minimal 任务实际完成一次，退出 0；其 `go list -deps -test` 闭包没有业务域。继续使用原 full 选集的 `check` 退出 1，重新编译的真实 server 也退出 1。每次 server 仅发一条 assemble 阶段终止记录，其缺失列表与独立预期完全相等。每个子场景随后恢复原目录，再验证下一个域。此项复用编译缓存，用时 123.952 秒，累计核销 full 选中的 65 个域单元。全域与收藏的独立冷构建数据列于上表。

| 移走的所有者 | full 实际缺失单元数 | 子场景时间（秒） |
|---|---:|---:|
| domains.blocking | 3 | 6.18 |
| domains.feed | 1 | 2.85 |
| domains.feedgroups | 2 | 8.73 |
| domains.relationships | 2 | 14.38 |
| domains.accounts | 7 | 6.70 |
| domains.avatars | 1 | 5.16 |
| domains.invitations | 3 | 4.84 |
| domains.profiles | 6 | 5.41 |
| domains.rbac | 3 | 10.34 |
| domains.verification | 8 | 8.25 |
| domains.favorites | 2 | 7.81 |
| domains.history | 3 | 6.58 |
| domains.greeting | 1 | 7.10 |
| domains.probes | 2 | 5.14 |
| domains.stagingsecrets | 1 | 3.38 |
| domains.comments | 3 | 3.13 |
| domains.danmaku | 2 | 2.55 |
| domains.tags | 3 | 2.49 |
| domains.videos | 9 | 4.81 |
| domains.votes | 3 | 3.40 |

## 聚合消费与公开签名

`TestNamedBindingConsumerAcrossFormats` 在 9.29 秒内验证逆序具名端点、旧提供者/接收者、旧消费者读具名输出与同型输出交换四项。独立 feed 注册断言通过，真实 HTTP 的 `TestContentFeedMissingProfileWire` 用时 1.29 秒，仍区分缺作者投影与统计数。[具名消费对照](../../../../backend/tools/extcatalog/named_wiring_test.go) · [feed HTTP 金样](../../../../backend/tests/compat/content_wire_test.go)

复查上一轮承诺后，9 个域叶补回 19 个公开注册转接及其所需的 6 个输入类型，再次各跑六发行校验和真实用例。对另一个域叶及已留用函数一并校验，独立外部夹具按原参数类型和顺序编译 23 种公开签名，实际分别调用三个旧视频管理入口，各自注册全部四条路由并保留 operation owner。该夹具在 `testdata` 中单独编译，缩减发行的普通测试闭包保留自己的实际依赖。独立运行用时 5.826 秒；视频本叶的第二次正式消费组包含此用例、观看与历史、TUS、库存恢复和匿名 wire，用时 26.429 秒。[历史时间入口](../../foundation-review/evidence/11-time.md) · [历史同步管理入口](../../foundation-review/evidence/14-sync.md) · [外部消费者](../../../../backend/tests/compat/testdata/contentlegacy/registration_test.go)

首次冷矩阵在收藏子项编译时耗尽系统盘空间，后续编译又与共享 Go 缓存清理重叠，发生缺缓存文件。该轮退出 1。恢复磁盘空间后，使用同一冻结快照、新的证据目录和完整的原测试列表重跑，得到上表的通过结果。

逐条原始日志、冻结快照比对结果、20 叶循环测试源码与仓内矩阵 JSON 保存在本机 `backend/.cache/architecture-evidence/community-evolution/02/domain-removal-f3e7a09/`。其中 `domain-gates.log` 留有首轮失败，`domain-gates-after-cache-clean.log` 与 `individual-domain-removals.log` 对应两组成功结果。[专题总览](../README.md)
