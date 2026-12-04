# 批 5 可恢复修复

`f8eee0e99eb6fcfa7b7d789fc3fa10795a36c81a` 把 `accounts.uid`、`comments.floor`、`videos.id` 迁到 `maintenance.repair@1`。三项工作分别由账号、评论和视频的私有适配持有。生产 datamaintain 选择 24 个单元，接收 19 项域贡献，六种发行均通过生成与校验。[只读维护动作](05-maintenance-actions.md) · [验收规程](../gates.md)

## 工作、账本与历史检查点

域用 `NewRepair` 提供 ID、版本、定义摘要、位置验证和一页操作。公开 `Step` 先校验 owner、版本、位置和批限，之后检查计数单调、只读结果和非终止状态的进展。每次读取 1 至 128 条，原生分组修复每个事务最多变动一个计数器。检查点最多保留 16 MiB 的续读键，以兼容历史主键。Mongo 适配只接受含一个 `_id` 的合法 BSON 键，并以字面值继续混合类型的排序。报告只使用汇总计数。[工作契约](../../../../backend/contracts/infra/maintenance/repair.go) · [原生序列适配](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/sequence.go)

命令只依赖所选 `maintenance.repair-runner@1`。对其私有主机包执行 `go list -deps`，结果中 Mongo/SQL 驱动及原生 migrations 包均为零。默认原生运行器沿用 `maintenance-checkpoints` 的 owner、version、digest、fence、leaseUntil、status、stage、cursor、pageAfter 与计数布局，源页和台账推进使用同一事务上下文。并发领取只成功一次，超时旧所有者的计数器插入与失败的台账更新一起回滚。重新领取从已提交的组或混合 BSON 键所在页继续。重复 apply 检查后来恢复的历史记录，保持计数器只增。[台账](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/ledger.go) · [竞争与恢复试验](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/run_test.go)

## 真实验证

| 验证 | 生产候选结果 |
| --- | --- |
| 原生修复和认证副本集 | 7 项通过，耗时 7.537 秒。验证现役和历史归档、超出 JS 安全范围的 UID、错误类型脱敏、取消、双抢、停页续跑和完成后的重试。 |
| 有界私有动作 | 3 条记录设置 limit=2，第一次停在键 2，第二次完成该阶段。错 owner、版本、越界批限、不前进、篡改 owner 和只读声称写入均被拒绝。替代 owner 写后返回不合法进度时，实际业务记录数为零。 |
| 权限 | 带认证的独立副本集中，只读账号可 plan/verify，apply 被拒且无业务或台账写。修复角色可读两张源表，只能在目标计数器与台账集合执行 find/insert/update。实际修复成功，直接修改归档源记录和删除台账均被服务器拒绝。 |
| 原始命令与架构 | `TestDataMaintenanceCommandUsesOnlySelectedDatabaseWork` 通过，耗时 10.268 秒。源边界、维护主机闭包、中立端口与六发行解析守卫通过，耗时 20.480 秒。两个旧公共存储形状退出延期表，当时剩余 466 个位置、未记录问题为零。 |

冷替换从源码副本物理移除 Mongo 池与 accounts、comments、videos 四个叶。独立叶提供新的 `fixture.rows` 和账本运行器，使用原命令、原配置单元与原维护主机。重新生成并 check 后从空编译缓存构建，在不可达的数据库地址下实际执行 verify。CLI 精确返回一行 JSON，结果为 `fixture.rows / clean / checked=2`，其余计数为零，末尾保留换行。隔离候选完整复验耗时 47.977 秒，生产提交重复冷建与执行耗时 54.939 秒。[冷替换试验](../../../../backend/tests/arch/maintenance_actions_test.go) · [独立提供者](../../../../backend/tests/arch/testdata/repair-action/extension.go)

在仓库根运行下列命令复验。原生权限与历史台账用例使用专用副本集，认证测试另启本机临时副本集。原始输出在 `backend/.cache/architecture-evidence/community-evolution/05/repair-production-*.txt`。本机供跨代 CLI 试验使用的 `05/repair-current-maintenance.exe` 的 SHA-256 为 `9b0a42dd9204396cf9efd14b0825aa3e59060d51e9612bdc77669476839f92c4`。

```powershell
.\backend\tools\go.ps1 -C contracts test -count=1 ./infra/maintenance
.\backend\tools\go.ps1 test -count=1 ./extensions/system/mongomaintenance/... ./extensions/catalog/datamaintain
.\backend\tools\go.ps1 -C tests/arch test -count=1 -timeout=8m -run '^Test(MaintenanceHostUsesNeutralActions|DataMaintenanceReplacesRepairOwnerAndLedger)$' .
.\backend\tools\go.ps1 -C tests/compat test -count=1 -run '^TestDataMaintenanceCommandUsesOnlySelectedDatabaseWork$' .
```
