# 批次 12 · 全员 bootstrap hint 轮换

全发行继续以 `POST /user/adminRotationAllUserDataBootstrapHintController` 同步轮换全部账户。操作需通过真实路径授权、会话证明和写请求的来源决策。正常响应是 HTTP 200 和当次事务实际修改的总数。事务失败仍返回原业务失败正文。601 个账户、4 个同时到达的管理员请求，每轮均完成全部轮换；相同的 20 个请求在本机的事务写错误从 74 次降至 0 次。[原接口清单](../../../distill-spec.md) · [路由及成功响应](../../../../backend/extensions/domains/identity/profiles/internal/review/commands.go) · [真实 HTTP/Mongo 回归](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/internal/acceptance/profile_http_test.go)

## 兼容依据与责任边界

固定服务端的路由经过 RBAC，服务复核管理员 UUID 和 token，逐条生成 64 位安全随机值，更新编辑时间并返回总数。网页源码定义了该响应 DTO，静态查找网页、控制台均未发现调用该精确路径的页面。Go 的冻结实现已将所有写入放进一个 Mongo 事务。当前以这层已经生效的全成全败语义为准。账号集合、字段、既有 hash、Cookie 及修改计数均沿用原实现。[固定版本](../../../../.references/AGENTS.md) · [服务端实现](../../../../.references/backend/src/service/UserService.ts) · [网页 DTO](../../../../.references/web/composables/api/User/UserControllerDto.d.ts) · [批次 11 原子回归](11-identity.md)

| 所有者 | 现有消费与本批变动 |
|---|---|
| `domains.profiles.http` | 每份路由持有自己的一个执行名额。先执行原 Guard，通过来源检查才可占用或等待。立即取到名额的请求执行一次。等候取到名额后，使用原 Guard 重新读取角色权限和会话。此时用原请求，只作这两项复核。权限过期沿原 403 文本返回，会话过期沿原 HTTP 200 业务失败返回。每次进入轮换的请求保留一个终局审计。其他路由和其他实例有独立执行路径。[接入](../../../../backend/extensions/domains/identity/profiles/internal/http/rotation.go) · [实际 Guard 顺序](../../../../backend/extensions/platform/sessionguard/internal/guard/prepare.go) |
| `accounts.bootstrap@1` | 旧 `RotateHints` 与 `RotateHintsWith` 均在同一个事务内工作。游标投影只含 `_id`，按主键排序并把读取和批写均限制为最多 200 项。Mongo 自行选计划。每个原始 BSON 主键复制到独立存储，确保保留其类型和内容。每项在生成 hint 前检查事务上下文，避免请求取消后仍在已缓冲的批中继续取熵。每次重试重新读取、计数和生成，最终返回一次提交的 `ModifiedCount`。[实现](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/rotate_hints.go) |
| 实例、数据库和部署 | 等候使用原请求协程，排队期间没有开启 Mongo 会话或事务。完整发行已有 20 秒请求期限。人数上限取决于上游已接纳的并发请求；当前部署没有配置一个固定的授权等待人数上限。Ctx 可以提前结束等待，嵌入调用方使用无期限上下文时需要自行管理调用寿命。直接使用 bootstrap 存储的调用方可显式管理并发；HTTP 名额不跨进程，多个实例或其他实体写入仍可触发 Mongo 原有事务重试。管理员在最终复核之后到写入之间的时序与原接口相同。[现有请求期限](../../../../backend/extensions/platform/webpolicy/extension.go) · [事务提供者](../../../../backend/extensions/system/mongo/internal/session/transaction.go) |

## 同负载工作量

使用专用副本集，构造 601 行，每行附加 2,048 字节业务字段。单事务先预热一轮，再连续运行 24 次。每次用原字符表生成 64 位安全值并真实提交。采集器只记录命令名称、项数和 `EXPLAIN executionStats`。数据和耗时原始摘要位于本地 `backend/.cache/architecture-evidence/foundation-review/12/hints-before.txt` 与 `hints-after.txt`。

| 指标 | 批次 11 | 批次 12 |
|---|---:|---:|
| 实际 find 返回行数 / examined docs / examined keys | 601 / 601 / 0 | 601 / 0 / 601 |
| 游标执行计划 | PROJECTION_SIMPLE / COLLSCAN | PROJECTION_COVERED / IXSCAN |
| 每轮 find / getMore / bulk update / commit | 1 / 1 / 4 / 1 | 1 / 3 / 4 / 1 |
| 每轮精确的写模型数 | 601 | 601 |
| 每轮 Go 总分配 / 分配次数 | 5,939,188 B / 35,978 | 2,571,821 B / 23,317 |
| 24 轮单事务 p50 / p95 / p99（毫秒） | 63.68 / 78.28 / 79.62 | 54.54 / 70.27 / 104.40 |

先对三个查询做同数据对照。原查询扫描整个账户文档，按主键排序和强制指定主键索引均可得到同一覆盖计划，因此采用排序并保留规划器选择。增加的两次 getMore 对应有界的客户端读取批量。全部账户仍各需一次随机生成、一次更新时间和一项写入。样本量为 24，p99 对应最大值，单事务最慢样本出现回升。Go 总分配是两次进程内存统计之差，不能替代峰值工作集。现有历史字段、数字、字符串、嵌套文档、二进制主键均以真实库验证。[查询与批写门禁](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/rotate_capacity_test.go)

同一 601 行数据上另测生成的全发行、真实 TLS 与四并发管理员操作，5 轮共 20 次。两版均 20/20 返回完整相同总数。服务私有指标取运行前后差值，仅按既有固定类别统计。原版普通权限/会话读 40 次、事务读 188 次、事务写成功 80 次、事务写错误 74 次、提交 20 次。候选普通读增至 70 次，对应 15 个排队请求的两项重验；事务读 80 次、事务写成功 80 次、事务写错误 0 次、提交 20 次。连接池取得连接的累计耗时分别为 10.62 与 20.70 毫秒，此值受测试环境调度影响。真实冲突仍交给驱动的既有事务机制处理。

## 进程峰值与开发门禁

在同一个临时数据库以相同种子和固定的四并发轮换真实执行 Windows/amd64 进程。两个进程均完成就绪、20 次有权限的请求、601 行完整更新和优雅退出。这里按部署支持的反代模式在本机回环发送 HTTP；上一组全发行采样单独覆盖直接 TLS。峰值是 Windows 进程累计工作集，包含宿主和 Go 运行时，数据库在另一个进程。

| 实物 | SHA-256 | p50 / p95 / p99（毫秒） | 就绪时及运行后进程峰值（字节） |
|---|---|---:|---:|
| 11 | `8cba820078a947511f9489029d0502a7f3f8022b021b0aa962c9af3d651e9e4b` | 142.80 / 278.33 / 380.45 | 26,796,032 / 34,951,168 |
| 12 | `08789d503ae1f77a429e312eaeb3b3cee3189d8ec379acddd214588310ae77fd` | 111.56 / 214.15 / 224.29 | 26,759,168 / 31,301,632 |

在上表实物对照前，用三份独立的旧版进程采样，按本批既定公式冻结 p95、p99 和进程峰值的本机报警线。对应上限为 807.04 毫秒、937.37 毫秒、69,713,920 字节，候选通过。20 个样本的 p99 使用当轮最大值。依据该局部数据只设置开发回归门禁。完整命令记录为 `12/hints-frozen11.txt` 和 `12/hints-binaries.txt`。[共同容量口径](12-capacity.md)

## 取消、权限与回切验证

- `TestHintRotationBoundedBatchesAndCancellation` 在第 201 次随机生成时取消，随后没有第 202 次取熵，实际修改为 0，401 行原值与时间均保留。成功重跑固定 1 次 find、2 次 getMore、200/200/1 写模型、1 次提交，复验覆盖索引的 0 文档与 401 键。另一个原有测试在写完第一批后注入熵源错误，确认全量回滚。[取消与有界工作](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/rotate_capacity_test.go) · [跨批错误回滚](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/rotate_hints_test.go)
- `TestHintRotationUsesCollectionFindAndUpdateOnly` 启动独立的启用认证的本地副本集。只读角色收到 Mongo 权限错误码 13、计数为 0、201 行均未修改。只授予该集合 find/update 的角色一次提交全部 201 行。轮换无须管理索引、枚举集合或写其他集合。[最小权限测试](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/rotate_capacity_test.go)
- `TestQueuedHintRotationRechecksCurrentRoleAndSession` 以真实 Mongo 事务占住一行制造冲突。在首请求尚未完成时，新无权限请求立即收到 403，过期会话收到原失败正文；独立实例完成自己的轮换，同实例 ready 正常。让 8 名已验证的等待者取消，另撤销两名等待者的权限或会话。释放冲突后只产生一次成功提交，两名失权者按原接口拒绝，随后一次合法请求可继续提交。入站指标核实，12 次通过初次会话验证的请求各裁决一次 Origin。该测试与既有资料 HTTP 回归连续运行三次。[真实双实例、撤权和取消](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/internal/acceptance/rotation_queue_test.go)
- 回切终止新实例时，已提交的 hint 和编辑时间能被旧版本直接使用。未提交的事务由 Mongo 处理，等待者继续服从原请求期限和关停。轮换没有新索引、集合、配置开关或持久队列。上述两个实物先后复用一个业务库；全批次的多次实物往返与认证写验证另见总记录。[实物回切](12-capacity.md)

在仓库根设置专用可写副本集的 `DOKIDOKI_TEST_MONGODB_URI`。运行权限测试另设 `DOKIDOKI_TEST_MONGOD_EXE` 为本机私有 mongod 路径；未设置时测试会在找不到可执行文件的环境标记跳过。本次 Windows 运行已明确指定该程序，收到 PASS。归档目录下的 `hints_capacity_test.go` 可复测当前源码的命令计数、EXPLAIN、Go 分配和全发行并发负载。`hints_binary_test.go` 与同目录 `rollback_test.go`、`windows_harness_test.go` 一起运行，使用 `DOKI_ROLLBACK_EVIDENCE` 指定绝对目录，并通过 `DOKI_ROTATION_EXPECTED` 核对候选的完整 SHA。

```powershell
.\backend\tools\go.ps1 test -v -count=1 -run 'TestHintRotation|TestRotateHints' ./extensions/domains/identity/accounts/internal/store
.\backend\tools\go.ps1 test -v -count=3 -run 'TestQueuedHintRotationRechecksCurrentRoleAndSession|TestUserProfileMongoRoutes' ./extensions/domains/identity/profiles/internal/acceptance
.\backend\tools\go.ps1 test -v -count=1 ./.cache/architecture-evidence/foundation-review/12/hints_capacity_test.go
```

