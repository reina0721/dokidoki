# 批次 5 的保留期报告与索引检查

## 四个保留期报告

`datamaintain` 接收 accounts、comments、verification、videos 四个 `maintenance.retention@1` 动作。命令选择所有者，并向每个选中动作传入同一个 `asOf` 和调用方 context。动作返回分组、分类和数量。视图名、过期条件和聚合表达式归各领域私有 Mongo 适配器。读取器只在已安装、可见的视图上执行只读聚合。若后一个动作失败，命令丢弃前一个动作的结果，输出原有失败类别。[动作契约](../../../../backend/contracts/infra/maintenance/retention.go) · [命令与失败边界测试](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/maintenance/retention_test.go)

`MONGO_MAINTENANCE_MODE`、`MONGO_MAINTENANCE_REPAIR`、`MONGO_MAINTENANCE_REPORT` 归命令。verification 只读取两类验证码的 TTL。宿主把字段错误绑定到签发配置段的所有者和已声明字段。选择 verification 时，无效 TTL 在启动资源前返回，标准输出为空，错误指出旧字段且不显原值。选择 accounts 或 inspect 时，相同无效 TTL 对完整输出没有影响。旧命令和新命令都通过这些路径。[配置选择](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/retention.go) · [配置段边界](../../../../backend/extensions/assemble/plan_test.go)

在独立带认证的副本集上，用 `e2b9f05` 构建的旧 `data-maintenance` 生成以下基准。每行包含一个完整实体及末尾换行。保留期先解析实际 RFC3339Nano 时间，只把 `asOf` 的值替换成固定占位文本，其他字节原样计算 SHA-256。inspect 使用原始字节。新旧各自构建的命令均由子进程接收相同的投影、角色和输入。测试断言旧 49 个检查 ID 的数量和次序。[独立字节测试](../../../../backend/tools/retentionviews/report_wire_test.go)

| 模式与选择 | 字节数 | SHA-256 |
| --- | ---: | --- |
| inspect 全部 | 17744 | `8ccbbddfa9736fda0c298535345f519b4a5ab8fee7f8edbe805bbde6e28dc75d` |
| retention 全部 | 4703 | `01337bcd5e862975e0aec84b691de165843002917c7ff328c60189d371fcba67` |
| accounts | 600 | `0caccf07f28c63b02948ef5b215ae4cf34b8da5b88e02f2614061e41c14dc0aa` |
| comments | 693 | `368286d2d3bdfab07f3db5eb5043cac078de2844b74d9eab95e2cbe2defb310b` |
| verification | 2998 | `bad6e7608e3995cf282b13a753d2a419f7ea990ee8678eeb3ee8ffe43574f981` |
| videos | 577 | `de35ebb204202cf248bc37585b8562b86e277b6450b4392b1f98d367c291e0e8` |

运维读者仅获 DBA 预装视图的 `find`。真实角色试验涵盖旧、新身份并行、旧授权撤回、只授权 verification 的身份越界查询 accounts、六个原表拒绝读取和写操作被拒。复验后原验证码记录仍在，报告与日志均无测试秘密。生产首刀的实际命令与轮转合计 5.547 秒，宿主、配置、命令与原生诊断包全部通过。六发行均完成 generate/check。原生债务表从 472 降至 469，未登记项为零。命令、宿主及守卫日志保存在本机批次证据目录的 `retention-production-wire.log`、`retention-production-owners.log`、`retention-neutral.log` 下。重新运行旧二进制即可恢复旧执行路径，两个版本使用同一套视图与授权，无数据迁移。[真实权限与轮转测试](../../../../backend/tools/retentionviews/roles_test.go)

## 十二个索引检查动作

在保留期提交 `ed5945a` 上，真实 `datamaintain` 发布选择十二个 `maintenance.inspect@1` 动作。原 49 个检查 ID 分属 accounts 5、blocking 3、comments 5、favorites 2、history 6、invitations 1、profiles 5、rbac 4、tags 2、verification 7、videos 3、votes 6。每个动作在本所有者内按集合合并元数据读取与字段类型统计。只有各自的私有原生代码与 Mongo 读取器交换有序键、唯一性、历史定义和字段清单。命令接收带数量、分类、维度和表示类型的事实，按旧四字段顺序排序并写出旧 JSON。任一动作失败时丢弃前面已收集的行。[版本化检查契约](../../../../backend/contracts/infra/maintenance/index.go) · [命令投影](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/maintenance/inspection.go) · [history 的私有计划](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/internal/mongo/maintenance/inspect.go)

带认证的真实副本集用 `read` 角色运行 history 动作，核对历史稀有索引、缺失与混合 BSON 类型、完整唯一约束、缺失定义和数据数量。插入行和建索引都得到 Mongo 权限码 13。撤离授权库后，动作返回固定拒绝原因与空结果。前后比对原索引和行数一致。另测嵌套数组重复、缺视图、视图同名普通集合、旧 CLI inspect/plan/apply/verify 的数据库工作边界。生产二进制输出上述六个独立固定实体，轮转与字节检查共 6.245 秒，真实 CLI 独立验收共 3.844 秒。六发行 generate/check 全部通过。跨源导入、资源所有权与原生债务守卫通过，原生债务从 469 降至 468，未登记项为零。[授权角色与历史数据](../../../../backend/extensions/system/mongo/internal/diagnostics/access_test.go) · [多值字段](../../../../backend/extensions/system/mongo/internal/diagnostics/multikey_test.go) · [独立命令验收](../../../../backend/tests/compat/maintenance_command_test.go)

另从完整发布的命令依赖确认原生 history 已链接，随后在隔离检出物理删除整个 domains。原 profile 缺失贡献者的诊断被命中。重新选择独立命名的 papertrail 提供者，并从选集去掉原生 maintenance-reader。新提供者只依赖公共动作契约。空缓存编译出的真实 data-maintenance 子进程逐字节给出检查项 `papertrail.gap/missing=2` 和保留期计数 `receipts/closed=5`。包依赖表和可执行文件均无已删领域包。整个物理删除、冷编译和两个实际模式的试验耗时 43.32 秒。[可独立重跑的替换测试](../../../../backend/tests/arch/maintenance_action_replacement_test.go)
