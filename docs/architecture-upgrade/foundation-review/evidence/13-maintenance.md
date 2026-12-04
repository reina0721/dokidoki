# 批次 13 · 独立数据维护发行

`cmd/data-maintenance` 用生成的 `datamaintain` 选集启动一次宿主。先用所属发行的 Mongo 池连接主节点，再运行选定的检查或修复，输出 JSON，最后关闭客户端。18 个选中单元中有 12 个域贡献索引检查，三个贡献序列修复，其余分别是配置源、Mongo 池和执行者。该发行的 `mongo.setup` 集合为空，不执行站点的 12 项启动准备。普通 HTTP 服务继续执行原来的准备顺序。Linux amd64、Linux arm64 与 Windows amd64 的 Go 依赖闭包都已核对；HTTP 命令和最小发行均不包含维护执行器。[维护命令](../../../../backend/cmd/data-maintenance/main.go) · [发行选集](../../../../backend/extensions/catalog/datamaintain/profile.json) · [运行与排空](../../../../backend/extensions/catalog/datamaintain/run.go) · [闭包守卫](../../../../backend/tests/arch/closure_test.go)

## 操作

从仓库根运行以下命令。为维护进程单独提供 `MONGODB_URI` 与 `MONGODB_NAME`；以只读身份做检查和复核。应用修复时使用有权操作目标序列和 `maintenance-checkpoints` 的独立身份。报表只输出声明 ID、字段、计数、类别、版本或有限状态。stderr 的错误摘要含发行、阶段及已知配置字段。

```powershell
.\backend\tools\go.ps1 run ./tools/extcatalog check -profile datamaintain
$env:MONGO_MAINTENANCE_MODE = 'inspect'
.\backend\tools\go.ps1 run ./cmd/data-maintenance

$env:MONGO_MAINTENANCE_MODE = 'plan'
$env:MONGO_MAINTENANCE_REPAIR = 'accounts.uid'
.\backend\tools\go.ps1 run ./cmd/data-maintenance
```

| 模式 | 权限、输出及退出 |
|---|---|
| `inspect` | 缺省模式。检查选中域的全部 49 项声明，列出约束、索引可见性、查询方向、旧 BSON 类型和可确认的数据分布。发现漂移时输出报告。调用或配置失败时退出非零。 |
| `plan` | 仅读取。省略目标时核对全部三个修复 ID；指定 `MONGO_MAINTENANCE_REPAIR` 时只检查对应声明。可见 `clean`、`pending` 或 `invalid` 等状态。 |
| `apply` | 显式选择写入。只提高对应的持久序列，按步骤记录租约、栅栏和游标；中断后可用同一 ID 接续。不能安全处理的值进入报告并使进程退出非零。完成后再次运行可核对有无新增工作。 |
| `verify` | 只读复核。选中修复均为 `clean` 时成功，仍有待修或无效数据时先输出结果、再退出非零。 |

三个真实修复 ID 为 `accounts.uid`、`videos.id`、`comments.floor`。运维检查可以限定到单域。再次切换到全量 `inspect` 时须清除 `MONGO_MAINTENANCE_REPAIR`。出现租约占用，先看同 ID 和版本的检查点及当前运行者，待其结束或租约到期后重跑。出现错误 BSON 类型时，保留原记录并核查后另行处理。[贡献契约](../../../../backend/contracts/infra/maintenance/repair.go) · [主读、输出及退出判定](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/maintenance/run.go) · [租约和检查点](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/migrations/ledger.go)

## 专项证据与回切

- 私有启用认证的副本集上，实际命令以只读身份完成 `inspect`、`plan` 和 `verify`，用同一角色申请写入被拒绝。初始集合清单不变。写入身份实际申请一次修复，再以只读身份确认；重复应用的变更数量为零。CLI 输出未出现合成的会话、口令和 URI。[真实命令回归](../../../../backend/tests/compat/maintenance_command_test.go)
- 同一个数据库中保留旧账号 UID 41，并将旧计数器置为 2。在批次 12 HTTP 进程正常运行时，批次 13 的维护命令报告缺口并修复。随后 12 → 13 → 12 → 13 四次真实 HTTP 启动都能读取旧账号，各自通过原注册接口核销不同的邀请码与验证码，依次分配 42、43、44、45。维护账本维持一行。四次正常退出。同一实物的本机日志在 `backend/.cache/architecture-evidence/foundation-review/13/rollback-run.txt`。旧 HTTP 可回切，维护工具和检查点保留用于处理未决工作。
- 隔离演练的作用域、RPO、RTO、备份周期由单独配置提供。当前获批 RPO ≤ 15 分钟、RTO ≤ 30 分钟；样例采用 4 秒备份周期以在小型隔离数据集上实际运行两次备份。正式部署单独配置。这些参数由演练在运行时读取。[隔离演练配置](../../../../backend/tools/recoverydrill/isolated.example.json) · [配置解析及目标判定](../../../../backend/tools/recoverydrill/policy.go)

本次故障前最近可恢复的已确认水位距故障 3.0026851 秒，故障至新副本集通过 HTTPS 授权、搜索及索引复核耗时 2.0511426 秒；快照后确认的一条标记未恢复。两次备份实际间隔 4.0002464 秒。核对 25 个集合、16 条基线记录与 74 个索引。上述结果适用于本次隔离数据规模。[索引核对](13-indexes.md) · [修复与续跑](13-repairs.md) · [恢复实测与复现](13-recovery.md)

将三个 profile 的生成检查与维护编译放在同一次复核。只需日常查询的账号用原 HTTP 命令。维护发行从 profile 取走后，站点、普通请求及运行原语均无需读取维护配置。命令演练需要专用 Mongo 副本集与独立、可用的 `mongod` 可执行文件。[选集核对](../../../../backend/extensions/catalog/datamaintain/catalog_test.go) · [交付形态](../../../../backend/cmd/README.md) · [全景预览](../panorama.md)
