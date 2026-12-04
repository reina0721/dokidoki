# 批六身份存储验收

[批次顺序](../rollout.md) · [数据边界](../domain-storage.md) · [验收规程](../gates.md)

## 资料与角色消费者先取得账号缺失原因

从 `8f87b34` 起，`ProfileAccount` 与 `SetRoles` 保持既有方法签名。账号域通过可包装的 `AccountAbsent() bool` 暴露未匹配结果。原生实现保留 `errors.Is(err, mongo.ErrNoDocuments)`。资料查找沿用 UUID 或 UID 的单主体约束、可选令牌、字段投影和 simple collation。角色更新继续要求账号数据库所属客户端的活动事务。后续资料、视频和权限消费者可以用同一个判定区分未命中与存储失效。[账号原因](../../../../backend/extensions/domains/identity/accounts/api/missing.go) · [读取](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/session_check.go) · [角色写入](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/roles.go)

专用副本集用 UID 42 检验空主体、双主体、有效主体缺失、现存账号错误令牌、正确令牌及已取消请求。在同一原生事务内给缺失账号设角色时，同时验证中立判定与旧驱动原因。首刀继续提供原账号资料投影、角色来源与相同选集绑定，供尚在切换中的实际消费者使用。六个发行分别重新生成并严格检查，并运行账号 API、原生仓储和统一边界守卫。[可执行断言](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/absence_test.go)


## 三个身份域的默认绑定

| 叶 | 默认消费与确认点 |
|---|---|
| 注册和登录 | 账号仓储输出注册、会话、凭据、角色写入、验证码账户和主体寻址。资料、关系和 RBAC 的组合读自己构造原生 statement，账号不再输出跨域 pipeline。注册、邀请码声明和资料创建共用一个事务，上下文取消与账号缺失保留不同原因。 |
| 邀请 | HTTP 只接签发、本人列表和校验等业务操作。私有仓储在原发行者锁内判断周配额，注册接收窄化的 claim。兼容层把旧 BSON 标识还原成既有 JSON 值，覆盖 null、标量和文档标识。 |
| 验证 | proof、邮件及设备操作接受语义记录。原生适配在私有目录中解析设备和挑战 ID，验证码占用、消费、回执及补偿延用同一事务条件。站点通过 committed-delivery 选择持久投递，邮件审阅命令只选择回执读取。调用者取消、记录缺失、超时与业务拒绝分别保留审计结果。 |

[账号选择](../../../../backend/extensions/domains/identity/accounts/extension.json) · [邀请操作](../../../../backend/extensions/domains/identity/invitations/api/repository.go) · [证明与回执端口](../../../../backend/extensions/domains/identity/verification/api/storage.go) · [原生设备标识与挑战验证](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/factor/repository_test.go)

## 独立存储、旧嵌入与真实下游

物理替代实验移除账号、邀请、验证的六个 store/mongo 目录，先验证默认闭包确实会依赖它们。撤掉独立身份提供者后，严格 check 失败，启动退出 2 并指出缺失的 verification.factor-storage，持久文件尚未创建。恢复替代后冷编译成功，Go 依赖闭包与可执行文件都不含被移除的实现或 Mongo 驱动。真实注册路由将新 UID、凭据和已领取邀请码一起提交；模拟资料写失败可整笔回滚。第二次运行从文件恢复结果。隔离验收耗时 36.95 秒。[冷删及重启用例](../../../../backend/tests/arch/identity_storage_replacement_test.go) · [独立实现与请求程序](../../../../backend/tests/arch/testdata/identity-storage)

旧嵌入在专用副本集上实际运行账号 RegisterStore、邀请 RegisterHTTP、验证 RegisterRuntime、RegisterDeliveryStatements、BindMailWait 与 BindReliableMail。它验证旧调用者还能同时观察原生与领域缺失原因、四条邀请路由顺序，以及仅可靠模式启动回执账本。账号与验证包另行覆盖机密输入的 JSON 隐匿、审计 disposition、动作完成态、歧义设备不扣次数与非法外部设备 ID 提前拒绝。[嵌入消费](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/testdata/identitystorageembed/registration_test.go) · [设备条件](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/devices/claim_test.go)

以下四叶以 serverfull 的真实 assemble.Resolve 结果与匿名 HTTP 字节夹具核对。每行列出请求及其主要实际下游。

| 叶 | 实际请求 | 选集下游 |
|---|---|---|
| avatars | /user/avatar/preUpload | accounts.subject、cfimages 的 images.avatar、签发准入、Cookie 与 JSON 表达。 |
| greeting | /02/koa/hello | 仅注册静态响应，没有读取能力。 |
| probes | /healthz、/readyz | 存活与就绪接口消费观测，require-writer 通过 system.mongo.readiness 报告当前写者就绪事实。 |
| stagingsecrets | /secret/getStgEnvBackEndSecret | 受环境与授权约束的 secrets.read 由 AWS 适配供给，选择会话、审计、准入及 JSON 表达。 |

[站点请求矩阵](../../../../backend/tests/compat/route_wire_test.go) · [完整选集](../../../../backend/extensions/catalog/serverfull/profile.json) · [注册凭据、Cookie、撤权和资料审核的字节证据](../../../../backend/tests/compat/identity_wire_test.go)

主树复跑身份三叶和旧嵌入、注册、撤权、资料审核、身份与全部匿名路由的实际 HTTP 断言；受影响的 serverfull、datamaintain、maildeliveryops 已分别生成并严格检查。清退三条无默认读者的跨域工厂和其余社交叶后，统一中立边界守卫报告 0 个待迁位置、0 个未覆盖问题。[统一守卫](../../../../backend/tests/arch/neutral_debt_test.go)

