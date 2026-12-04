# 批次 09　审计记录保留期与读取权限决策

**2026-12-02 已批准选项 1。每个启用部署显式指定保留期和审计只读角色，30 天仅用于隔离副本集。** 08 已接入技术故障观测。09 要回答谁获准读取机密、哪次角色或凭据变更已提交、调级由谁发起。是否成功须在各操作的最终裁决点记录。现有 access 只记录请求结果，分组管理成功提交也可能返回 `success:false`。RBAC 的 `AllowedPath` 查询主体的路径许可，现有代码和部署样例均未指定可以检索新增审计记录的主体，也未给出保留天数。[访问记录](../../../../backend/extensions/platform/webpolicy/internal/access/log.go) · [路径许可](../../../../backend/extensions/domains/identity/rbac/internal/decision.go) · [配置样例](../../../../backend/.env.example) · [批次 08 实测](08-wire-failures.md)

### 决策时对照的两组选项

| 选项 | 已持久确认的主审计记录 | 审计记录检索 |
|---|---|---|
| 1　按部署指定 | 启用持久审计的部署由负责人明确填写保留天数，自持久确认起算。开发和验收专用副本集使用 30 天演练。生产上线前填入本部署的值。 | 由部署负责人显式绑定专用审计只读角色。隔离环境使用测试角色验证允许与拒绝，在生产启用前核对真实主体。 |
| 2　批准统一策略 | 已持久确认的主审计记录统一保留 90 天，自持久确认起算。 | 仅部署负责人绑定的专用审计只读角色可检索。 |

本轮实施采用第一项。演练天数不作为生产缺省。未确认的补投记录持续保留至确认，容量触线由 owner 告警并处理。已确认记录到期时只处理本批新增的审计数据。存量业务集合、备份及其他归档有各自的数据 owner 和保留规则。[数据保留 E3](../configuration-delivery.md) · [共同门禁中的部署输入](../gates.md)

### 本次授权的实施边界

**阶段实测。** 新选集、部署配置、实际读取权限、有限结果和回切步骤见[持久审计与实例日志调级](09-audit-operations.md)。

按 09 批次顺序接入 sessionguard、RBAC、stagingsecrets、账户与二次验证、管理动作和实例调级。各业务 owner 在裁决处提交最少事件字段；平台统一事件类型，选中部署的持久适配器负责写入、去重和补投。检索使用独立授权和只读身份；线上观测权限及一般业务管理权限均不自动获得该身份。默认兼容模式中，审计写入失败走原定持久补投和告警，业务保留原终态。隔离验收核对初次提交、重启补投、重复事件、读权限与仅对已确认记录执行的到期策略。[批次 09](../implementation.md) · [安全审计消费映射](../runtime-security.md)

## 定向证据

完整发行选中 **39 个叶、87 个单元**，19 个配置所有者声明 71 个不同字面键和 1 个已有的 SMTP 后缀选择器。111 条公开路由与冻结表双向差集为零，集合摘要仍为 `66883e9669f27c55378770d746fc27f552d66074ba2f97284e65cee1b00de293`。独立调级监听只接受环回地址和客户端证书。serverfull、minimal 的生成检查、架构边界、受影响包的 vet 和 Windows/amd64 构建已通过。[选集与消费关系](../../../../backend/extensions/catalog/serverfull/catalog_test.go) · [实际私有监听](../../../../backend/extensions/system/http/log_control.go)

| 核对范围 | 实际结果 |
|---|---|
| 完整发行、专用角色、真实 HTTPS | 在不同的隔离认证副本集上连续三次验证。每轮得到 11 条持久事实、8 个服务端请求关联。覆盖路径和会话拒绝、分组批准与重复删除、创建角色、获准读机密后的本地失败，以及 mTLS 调级和一秒到期恢复。普通端口不能调级，未认证客户端无法产生调级事实。读取主体可查审计，越库读取和修改均被拒绝。测试未向供应商请求真实机密。[端到端检查](../../../../backend/tests/compat/audit_wire_test.go) |
| 副本集事务、保留与补投 | 首轮权限夹具曾使用独立进程，已退出并清理。计入本批的权限、TTL、补投及事务结果均用开启认证、已选主的专用副本集重跑。验证了真实 TTL monitor、跨库提交和回滚、超宽读角色拒绝、丧失主写权限后落盘、重启后恢复，以及同一 ID 的重复补投。另用突然退出的子进程和阻塞的写入验证文件可恢复；80 个调用在给定等待预算内返回，一次迟到刷盘只保留一个可补投事实。Windows 对目录和现存文件的宽读取 ACL 都有拒绝用例。[授权和 TTL](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/auditstore/internal/ledger/permissions_test.go) · [补投与事务](../../../../backend/extensions/system/auditstore/internal/ledger/store_test.go) |
| 真实业务终态与观测 | 账户、验证、RBAC、资料四叶合计 39 个包通过；分组管理、视频事务与补偿的真实 Mongo 回归通过。账户或 2FA 在决定之前中断、写回执未知及普通拒绝分别核对。持久投递及重放只按有限结果计数，事务中暂存独立于最终确认。[身份决策](../../../../backend/extensions/domains/identity/verification/internal/devices/provision.go) · [投递度量](../../../../backend/extensions/system/observability/internal/metrics/registry_test.go) |
| 同库二进制回切 | 09 → 冻结 08 → 09 各真实启动一次。就绪和受权读取均返回 200，数据库只发生一次角色插入；已确认的 5 条事实逐条比对 BSON 一致。三进程均优雅退出，退出码为 0。09 Windows/amd64 候选 SHA-256 为 `fd86fc8bc5571e6034637eca9261fa826c815b8ba97dfdef1a6da6d5171c55b1`。08 候选与[原冻结记录](08-wire-failures.md)一致。 |

本机脱敏记录、临时演练程序及候选产物位于 `backend/.cache/architecture-evidence/foundation-review/09/`。重点复核 `full-audit-wire.txt`、`auditstore-tests.txt`、`architecture.txt`、`runtime-final.txt` 和 `rollback-run.txt`。部署采用实际保留天数与角色的上线核对仍由该部署负责人执行。
