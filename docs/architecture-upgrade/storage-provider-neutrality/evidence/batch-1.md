# 批 1 · 真实事务宿主与首个双后端用例

[专题索引](../00-index.md) · [批次门禁](../10-batches-and-gates.md) · [原版运行基线](batch-0.md)

收藏夹创建是第一个双后端事务消费者。Mongo 与 SQLite 均由原 server 入口和原 HTTP 用例受理，通过真实账户会话校验后，在同一事务内发号、写入，再经另一连接读回。SQLite 账户适配完整实现现有 accounts.subject 的五个方法。两种发行均能跨进程重开，SQLite 的只读账号形态拒绝写入，写就绪探针返回 503。

具体适配注册子包只能位于所属叶的 adapters/提供者，声明使用本叶限定 ID 和无条件 v2 具名绑定。根业务包不导入具体适配，内部采用所属叶的窄类型和标准 context。Mongo 在自动重试结束后分类错误，保留原生原因；驱动允许显式中止后回调返回 nil 的情况，宿主会拒绝成功应答。文件型 SQLite 使用 modernc.org/sqlite v1.64.0，按同文件事务及所有者验证连接、准备摘要和写就绪。

## L2 于 linux/amd64、Go 1.27.4、CGO_ENABLED=0 实测

| 测试组 | 包通过 | 顶层通过 | 子测试通过 |
|---|---:|---:|---:|
| 变更模块及两套薄适配 | 16 | 35 | 15 |
| 选择器与注册签名指纹 | 1 | 3 | 0 |
| 绑定、贡献和启动前拒绝 | 1 | 3 | 17 |
| 本批定向架构守卫 | 1 | 5 | 6 |
| 已发完整选集的收藏夹、路由和缺提供者 | 1 | 3 | 2 |
| 审计结果与故障分类 | 4 | 6 | 17 |
| 两个小选集经真实 cmd/server 运行 | 1 | 1 | 2 |

各组失败、跳过均为零。五个受影响的生产选集分别通过 extcatalog check 和本机 go build。Mongo 完整 server 的收藏夹线协议使用批 0 的原始期望。SQLite 小发行的命令闭包和共享验收程序（含测试）均未引入 Mongo。两种引擎各使用两个同时运行的 server 检查并发发号，并分别验证写入失败后状态和计数器一起回滚。

[实际两端的选集与进程测试](../../../../backend/tests/editions) · [收藏夹多连接与历史值测试](../../../../backend/extensions/domains/library/favorites/adapters/sqlite/repository_test.go) · [宿主许可、准备、故障与生命周期](../../../../backend/extensions/system/sqlite) · [实际 Mongo 事务边界](../../../../backend/extensions/system/mongo/internal/pool/neutral_boundary_test.go) · [注册发现负例](../../../../backend/tools/extcatalog/internal/scan/adapter_test.go)

回滚时可重新部署批 0 的五件 Mongo 制品。Mongo 的收藏夹集合、索引、字段、编号高水位和 HTTP 保持兼容。SQLite 用独立文件，在受控验证环境启用，不承担线上双写。后续批次继续扩大该发行的真实消费者。
