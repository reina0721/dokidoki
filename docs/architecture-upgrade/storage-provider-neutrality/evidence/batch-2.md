# 批 2 · 维护检查点与审计目的地

[专题索引](../00-index.md) · [分批门禁](../10-batches-and-gates.md)

两个子发行分别从相同的生产入口构建服务器和维护进程。Mongo 使用 Go 1.27.4、MongoDB 8.0.38 及受限读写身份，SQLite 使用同一工具链、CGO_ENABLED=0 和真实文件。生成清单、检查绑定及编译均在 linux/amd64 进行。

## 按测试名去重的 L2 结果

| 验证范围 | 顶层通过 | 子测试通过 |
|---|---:|---:|
| 单元与支持包 | 49 | 42 |
| 架构与正反例 | 8 | 0 |
| 生产选集 | 8 | 2 |
| Mongo CLI、配置与 HTTPS | 4 | 12 |
| 两套子发行和原生组合 | 3 | 4 |

当前结果没有失败或跳过。只对首次暴露的问题及受其影响的用例重新验收。旧 CLI 档案仍逐字节比对。serverfull 与 datamaintain 均通过 extcatalog check 及本机编译。

| 生产入口 | 二进制 SHA-256 |
|---|---|
| server | `dd2fb2ce775693e4c838d5d7eb33d313840dc7e8ea9c9bd78612e78dda72c363` |
| data-maintenance | `cfadeebbd9266f4b5a75f36f5670ab616bddad3e82e68c28de7d5938e17ebd13` |

## 维护

通用执行器持有域动作、事务边界和检查点端口。旧 Mongo 文档沿用既有字段、定义摘要、租约和版本，SQLite 在同一文件中原子提交一页业务写入与带 fence 的检查点。两个进程竞争过期租约时发现 SQLite 读事务升级写锁可能连续失败，SQLite 检查点现先预留写锁再执行该页。实进程覆盖 130 条账户跨页处理、旧水位、完整回滚、忙租约、停机接管及最大整数。inspect、plan、verify 和 retention 会在池打开之前收紧到 reader，缺失文件的 15 个组合均未创建文件。旧配置键、标准键及同值双键运行结果相同；冲突只报告字段。实测保持 Mongo 12 项巡检、3 项修复、5 项报告。[检查点契约](../../../../backend/contracts/infra/maintenance/checkpoints.go) · [原生实现](../../../../backend/extensions/system/maintenance) · [子进程与独立核查](../../../../backend/tests/editions/maintenance_test.go)

## 审计

通过私有 mTLS 日志控制请求产生 allowed 和 succeeded 两条审计事实。禁止目的地写入时，两条事实进入本地 journal；重新打开错误目的地时拒绝启动。恢复后从受限连接读取原事件、关联 ID、首次确认与到期时间，补投确认应答遗失仍保持原事实。已验证强事务回滚、旧 journal 显式认领、只读拒写和到期清理。Mongo 的目的地身份采用已验证的只读用户 UUID、数据库与角色，在原地轮换密码时保持稳定；同名重建用户需处理原账本。SQLite 用文件内的持久 lineage。旧 Mongo 选集的配置错误字段和优先级有生产进程回归。[私有入口双跑](../../../../backend/tests/editions/audit_test.go) · [目的地与账本](../../../../backend/extensions/system/auditstore) · [配置线协议](../../../../backend/tests/compat/storage_config_wire_test.go)

原收藏夹的跨叶测试移入显式 SQLite 组合夹具；测试驱动逐一要求两个原用例通过。架构守卫精确验证 SQLite 私有事务键只能携带 database/sql.Tx。回滚可部署批 1 Mongo 二进制。未决 journal 留在原卷，保持同一目的地和已有权限；正在修复的任务在接管前保留检查点和租约。
