# 批次 13 · 隔离备份与恢复演练手册

本次在同一台 Windows 主机上新建两个开启认证的单节点 MongoDB 副本集。源实例真实下线后才创建恢复实例，两者的数据目录、成员进程、复制集身份和 Mongo 运维凭据独立。故障到完整服务可用且对账结束用时 **2.0511426 秒**，恢复点距故障 **3.0026851 秒**，达到本次隔离演练获准的 RTO ≤ 30 分钟、RPO ≤ 15 分钟。[演练入口](../../../../backend/tools/recoverydrill/drill_test.go) · [数据治理 D5](../data-execution.md) · [部署治理 E4](../configuration-delivery.md)

## 准备与参数

演练配置需要显式给出四个独立字段。解析器拒绝缺失、重复、未知字段、无效时长及尾随内容。生产发行没有该配置加载器，演练工具也不接收源或目标 URI。生产目标、周期、数据量、隔离账户、密钥托管和备份保留期由部署方另行批准。[示例配置](../../../../backend/tools/recoverydrill/isolated.example.json) · [校验与阈值边界](../../../../backend/tools/recoverydrill/policy_test.go)

| 字段 | 本次样例 | 用途 |
| --- | --- | --- |
| `scope` | `fresh-loopback-replicas` | 只允许测试进程亲自创建的回环副本集。既有本地部署及共享测试库都不能成为目标。 |
| `rpo` | `15m` | 比较故障时刻与备份内最近一次可恢复的、经 majority 和 journal 确认的业务水位。 |
| `rto` | `30m` | 从发出真实停机命令开始，计入确认离线、目标分配、授权、恢复、修复、服务启动和最终对账。 |
| `backupInterval` | `4s` | 两次备份开始的计划间隔。小样本选 4 秒，让两个备份和落在下一周期四分之三处的故障都能在一次测试中实际发生。报告同时显示计划触发点、实测间隔、调度延迟与两个备份是否在各自周期内完成。 |

需要本地兼容的 `mongod`、`mongodump`、`mongorestore`、本仓库 Go 工具链以及两个临时 WiredTiger 数据目录的空间。此次使用 MongoDB 8.0.38、MongoDB Database Tools 100.20.1。工具包准备和数据演练分别执行；演练本身仅使用回环网络。Windows x64 ZIP 的 SHA-256 与 MongoDB 官方版本清单一致，值为 `5a1a8aa2c87ca0685ffdcad403601b110d495d44afe579473b8f75ec46621c80`。[MongoDB 官方下载](https://www.mongodb.com/try/download/database-tools/releases/archive) · [官方版本与 SHA-256 清单](https://downloads.mongodb.org/tools/db/release.json)

在仓库根运行下列命令。将三个本地路径换为本机已核验的位置。PowerShell 入口调用带 `recoverydrill` 标签的实体演练，传入缺失的参数会报错；普通 `go test` 只运行配置与目标边界单测。`RunnerTimeout` 仅约束测试进程总时长，可按主机资源与自定义周期独立设置。[运行脚本](../../../../backend/tools/recoverydrill/run.ps1)

```powershell
$evidence = Join-Path (Resolve-Path backend/.cache).Path 'architecture-evidence/foundation-review/13'
[IO.Directory]::CreateDirectory($evidence) | Out-Null
$maintenance = Join-Path $evidence 'data-maintenance.exe'
.\backend\tools\go.ps1 run ./tools/extcatalog check -profile datamaintain
.\backend\tools\go.ps1 build -o $maintenance ./cmd/data-maintenance
.\backend\tools\recoverydrill\run.ps1 -PolicyFile backend/tools/recoverydrill/isolated.example.json -Mongod backend/.cache/batch2-mongo/mongod.exe -DatabaseToolsDirectory backend/.cache/mongo-database-tools-100.20.1 -MaintenanceExecutable $maintenance -RunnerTimeout 45m
```

其他受支持平台可直接从仓库根调用 Go 入口，显式传入 `DOKIDOKI_TEST_MONGOD_EXE`、对应平台的工具目录、配置路径和维护二进制。原生 Go 参数为 `-C tools/recoverydrill test -tags recoverydrill -count=1 -v . -args -drill-config <绝对路径> -drill-tools <绝对目录> -drill-maintenance <绝对路径>`。[数据库工具备份方式](https://www.mongodb.com/docs/manual/tutorial/backup-and-restore-tools/) · [MongoDB 私密配置文件](https://www.mongodb.com/docs/database-tools/mongodump/)

## 介质、权限与操作顺序

1. 创建只监听 IPv4 回环地址的源副本集。拥有者先从自己的空目录确认子进程已完成绑定，再进行本地引导认证。应用账号仅获业务库 `readWrite`，备份账号仅获该库 `read`。维护修复账号可列举与读取数据，只能更新序列和检查点两张表。通过 `usersInfo` 核对实际授予角色。合成数据包括旧会话、角色、权限、浏览历史、公开与待审视频、归档视频、评论及归档楼层。真实运行原发行与 `accounts.uid` 修复，确认账本已有终态，随后人为制造视频序号缺口。[隔离副本集](../../../../backend/tests/support/mongotest/auth_replica.go) · [账号与介质](../../../../backend/tools/recoverydrill/media_test.go) · [存量夹具](../../../../backend/tools/recoverydrill/inventory_test.go)
2. 停止演练的应用写入，以 Mongo 服务器时钟写入有顺序的 majority+j 水位。源库从该确认到本次 dump 完成保持静默。官方 `mongodump --archive --gzip` 输出通过内存管道加密为 AES-256-GCM 介质；关闭前执行文件同步。第二代备份单独保存。密钥在控制进程内，介质与临时工具 URI 文件使用受限目录。Windows 目录使用专用 DACL，Unix 目录使用 0700。工具参数仅包含配置文件路径及公开开关，子进程的环境按白名单构造。[加密与工具启动](../../../../backend/tools/recoverydrill/media_test.go) · [Windows 目录权限](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/support/mongotest/private_dir_windows.go)
3. 第二次备份后再提交一个有编号的标记，到达计划故障点后向自己创建的源实例发出停机命令，记录时间并确认源端口失去连通。新建目标副本集，核实其 `replicaSetId` 与源不同、业务库为空，单独配置目标服务、检查、修复及恢复账号。恢复主体使用目标实例的内建 `restore` 角色；源备份主体无目标账号。目标使用相同业务库名以便原发行原样运行。程序先校验介质 SHA-256 和 GCM 认证标签，再将解密后的管道交给官方 `mongorestore --archive --gzip --nsInclude recovery_drill.* --stopOnError`。恢复命令无需覆盖已有数据库。[恢复工具语义](https://www.mongodb.com/docs/database-tools/mongorestore/) · [受限维护账号](../../../../backend/tools/recoverydrill/maintenance_test.go)
4. 在启动业务之前逐集合比较按主键排序的原始 BSON 摘要、文档数量和索引规格，核验旧 BSON 类型、历史记录、归档、角色和迁移检查点。确认备份后提交的标记未进入恢复点。仅在新目标中移除本次创建的 `videos.pending` 普通查询索引，实跑 `inspect` 报缺失；只读账号的 `plan` 找出序列落后，`verify` 非零退出。修复账号执行两次 `apply videos.id`，都将有效序列维持在归档上界 88；随后只读 `verify` 通过。业务启动走原有 setup 修复缺失索引，专属历史复合索引仍可核对。[维护命令](../../../../backend/cmd/data-maintenance/main.go) · [诊断、验证和两次 apply](../../../../backend/tools/recoverydrill/drill_test.go)
5. 使用独立 TLS 证书启动真实 `serverfull`。HTTPS 就绪、旧会话获准的 RBAC 查询、匿名拒绝均须符合旧 wire。搜索供应端仅在回环地址实现本例使用的 ES 协议。先注入公开、待审、已归档候选，真实搜索仍只返回 Mongo 确认公开的一条。清空隔离检索状态后，按恢复库枚举已公开视频，通过真实获准的审核接口重新发出 ES 写入，再验证供应端 ID 集、HTTPS 搜索与恢复库完全一致。SMTP、CF、AWS 的外发凭据均未注入。此步骤测量应用与索引的可见性对账；生产 Elasticsearch 引擎、分片恢复及集群快照需另行演练。[检索与授权对账](../../../../backend/tools/recoverydrill/search_test.go) · [测试发行接线](../../../../backend/tests/compat/fixtures/server.go)

## 本次恢复时线

| UTC 时刻（2026-12-02） | 观测 |
| --- | --- |
| 20:06:33.1479183 | 第一代备份开始。 |
| 20:06:37.1481647 | 第二代备份开始。两次间隔 4.0002464 秒，调度晚于计划 246.4 微秒。 |
| 20:06:37.149 | 第二代介质内最后的持久水位。 |
| 20:06:37.2534966 | 第二代加密介质完成，3218 字节。 |
| 20:06:40.149 | 第三个标记在源端确认，后续从目标查询可证实该标记丢失。 |
| 20:06:40.1516851 | 开始制造真实故障，作为 RTO 起点及 RPO 终点。 |
| 20:06:40.2587275 | 确认源节点无法连接。 |
| 20:06:41.7476228 | 新目标完成介质恢复。 |
| 20:06:42.2028277 | 25 个集合、16 条记录与 74 个索引的原始库存已核验，维护修复、服务与索引对账均通过，作为 RTO 终点。 |

实测介质摘要 `6e5c61fae5ab59a72fc9951f5c6f8e1107366f34ddd5dc669bbb119cfbaffdd0`，维护二进制 SHA-256 为 `7dfeb3209d76400153ccb42b4840464511f0c61785c1f0dbaef270b75af3ed91`。输出位于 `backend/.cache/architecture-evidence/foundation-review/13/recovery-final.txt` 和 `recovery-tools.json`。复跑时随机合成凭据、加密随机数、端口和实际时刻会产生新的介质与摘要。

任一步失败即停止，已获准的 RPO、RTO 分别判断，任何一个超标都返回非零。另以专用测试配置将 RPO 收紧为 1 毫秒、周期调整为 2 秒，RTO 仍取 30 分钟。实体复跑测得 RPO 1.5053823 秒、RTO 2.3572106 秒，正确给出 RPO 失败、RTO 通过及非零退出。结果保存在同目录的 `recovery-negative.txt`。

确认失败点后，从两个全新副本集重跑。测试清理自己创建的进程、私有文件与本次密钥。此实现用于同主机小样本逻辑备份，内存中单份归档设有 16 MiB 上限；持续写入下的 oplog/PITR、跨故障域副本、脱离控制进程的密钥恢复、生产容量和生产授权清单需要独立的部署方案。[实施门禁](../implementation.md)
