# 批 3 · 账户、权限与验证收据

[专题索引](../00-index.md) · [分批门禁](../10-batches-and-gates.md)

账户、资料、邀请码、RBAC 和验证各自拥有 Mongo 与 SQLite 适配。头像通过原业务入口验证。六个身份业务根及其普通子包的生产与测试依赖闭包均经过检查。生产 server、data-maintenance、mail-delivery-ops 已重新生成选集并以 Go 1.27.4、linux/amd64、CGO_ENABLED=0 构建。

## 场景 A

两种子发行均启动生产 server 和 mail-delivery-ops。独立 SMTP 对端暂停在 DATA 阶段时，另一连接已能读到预约和收据。覆盖上游接受、明确拒绝、应答断线，以及旧发送结束时已有新一代验证码。核查进程以只读权限列出收据，确认使用期望修订号，重开文件或数据库后保留结果。邮箱、验证码与恢复前像只留在挑战所属的私有存储。投递端口升为 `mail.delivery@2`，使“已接受、未发送、明确拒绝、结果未知”成为显式返回值。[双发行进程测试](../../../../backend/tests/editions/identity_test.go) · [收据核查](../../../../backend/extensions/domains/identity/verification)

注册成功时独立读回账户、UID 水位、资料、设置及邀请码受让人，同时核对五个 Cookie。两次注册争抢同一邀请码时只有一组写入提交。资料写失败使整笔注册回滚。两个后端都在真实事务提交后注入确认丢失，核对 HTTP 失败、未发 Cookie、账户仍然存在，审计只留一条指向该账户的 unconfirmed 事实。角色经 HTTP 授予、即时访问、撤销及重启后拒绝。符合年龄条件的成员可以签发新邀请码。[确认丢失及独立数据库读回](../../../../backend/tests/editions/identity_fault_test.go)

## 实现裁决与回滚

- 注册显式依赖 `accounts.uid-sequence`，注销使用 `accounts.session-rotation` 区分匹配、未匹配与结果未决。SQLite 的有序成员表保留角色次序与历史重复，另存数组的缺失、null、空和旧标量形态。
- 跨域联合查询只消费所有者发布的具名、字段受限读视图。Mongo 在启动时核对视图来源、投影与排序规则，SQLite 每次打开都会核对视图定义。端点分别保留邀请缺值与显式 null、自助资料多行歧义、审核总数和页内过滤的原有语义。[SQLite 视图校验](../../../../backend/extensions/system/sqlite/internal/pool/projections_test.go) · [Mongo 视图校验](../../../../backend/extensions/system/mongo/internal/projections)
- 已批准退役的旧 Go 包装和仅为它们服务的签名断言随身份叶移出。业务行为回归保留在普通包、适配的原生测试或跨发行测试中。Mongo 可回部署批 2 的制品。保留新版 mail-delivery-ops 直至当前目的地的未决收据处理完毕，新关系文件与 Mongo 数据分别保留。

## L2 实测

按包名和测试名去重。修复并定向复验了具名发号测试装配、旧 SMTP 对端的结果接口，以及跨叶集成测试的归属。所有执行的测试均通过，未跳过用例。

| 验收范围 | 顶层通过 | 子测试通过 |
|---|---:|---:|
| 身份域、宿主投影与 SQLite 池 | 172 | 201 |
| 架构守卫 | 7 | 0 |
| 生产选集 | 13 | 8 |
| Mongo HTTP 与 CLI | 15 | 67 |
| 双发行与独立角色关系测试 | 3 | 4 |

| 本机生产制品 | SHA-256 |
|---|---|
| server | `8b82719d7c96069f6bb9459ae43ebf9ac4d569827d28acc801466b5eb3e7f086` |
| data-maintenance | `ab99186ab5d49887dad2c34505cd69396fc3a4cedca5643d0e5399fc6547afdf` |
| mail-delivery-ops | `cb1fb72a78ee7833aa7504f97a3227669584e1ef18a3a8a01bca3c43444cbd6a` |
