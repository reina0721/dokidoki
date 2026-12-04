# 契约所有权、跨域调用与物理删除

[总览](../README.md) · [贡献协议](contribution-protocol.md) · [演进](protocol-evolution.md) · [卸除验收](../06-migration-and-acceptance/removability-matrix.md)

## 哪些类型可以越过哪一道边

| 所有者 | 公开内容 | 留在内部 |
|---|---|---|
| kernel | 操作值、执行节点、依赖边、资源账本协议、任务、类型化主题和绑定键原语 | 状态锁、排空队列、类型擦除槽、故障计时器 |
| contracts | `spi` 声明；`transport` 的路由/管线/探针；`infra` 的配置、Tracer/Counter、事务回调等通用端口；当前日志绑定使用标准库 `*slog.Logger`；系统级状态事件 | 协议层还持有版本文本编解码和字段错误等紧邻协议的行为。发行选择、路由执行与配置加载各归对应实现。 |
| system/*、platform/* | 专属类型可在本叶 `api/` 定义，如 Mongo 的 `Setup`、sessionguard 的 `Auth`。已有类型可直接返回，如 telemetry 提供的 `*slog.Logger` | 驱动、数据库连接、chi、TLS socket、HTTP header 处理、校验引擎只在对应实现和使用其专属协议的 adapter |
| `domains/<业务大类>/<扩展名>` | 叶目录的 `api/` 可声明显式输入输出与稳定错误，能力版本见叶清单。request DTO 只有确属跨域公开边界才提升 | Mongo 文档、字段掩码、RBAC 规则、私有配置、回包形状、领域状态机和 fixture |
| integrations/* | 向所选消费者的公开契约提供实现，必要时仅暴露代表供应商的独立 API | token、SDK、HTTP payload、错误类型、重试和连接适配 |
| catalog / assemble | 发布选集、生成绑定和可操作的缺依赖诊断 | 不解释业务动作，不写 Mongo 过滤器或补偿逻辑 |

`internal/` 利用 Go 导入规则封住实现。跨域公开 ABI 允许同步互操作，但需把四种关系分开：源码导入、装配期选择、运行期依赖和持久化数据引用。取消某个 profile 的选项只改变装配；物理删除时还必须能编译剩余发行。

### 同步调用清单

| 协作与端口归属 | 同步的具体原因及约束 |
|---|---|
| accounts 的 Subjects 提供 ValidSession 与主体读面；RBAC 提供路径判定；sessionguard 只组合所选 verifier 与 permission | 先许可 actor，再准备/目标判定，再会话验证。调用者需要立即返回正确状态、头与文案。accounts 中纯身份读单元独立于带 guard 的 HTTP 单元，消除互依。 |
| accounts 注册用例 → invitations 认领、verification 消费 proof、profiles 创建初始资料 | 依原语义区分 proof 消费的实际时点和 Mongo 注册事务；认领邀请码、序列号、user-auths、user-infos、user-settings 在一个驱动事务内。拆写者后传同一 tx，任何一步失败全部撤销。反向需要验证会话时依赖 accounts 身份读单元，避免依赖注册用例。 |
| verification → 资源视图与 SMTP 投递 | `contracts/expression` 定义资源、视图和编译操作。`platform.expression.renderer` 按实例持有已选资源。`verification` 持有邮件场景、语言别名、品牌与布局，邮件端口只接收收件人和已渲染的主题、HTML。旧发行可选 `domains.verification.templates` 并省去平台与资源贡献单元，由域兼容视图调用同一编译实现。[域清单与回退声明](../../../backend/extensions/domains/identity/verification/extension.json) |
| avatars/feedgroups/videos → 图片签名；videos → Stream 上传 | 响应需要供应商返回上传地址或失败。上传凭证归适配器，调用方同步消费签发结果。 |
| stagingsecrets → awssecrets；rbac → 账户主体查询 | 前者受环境与现有权限检查，回复需等待上游结果。后者需按原主节点语义查身份与角色，不在后台订阅中滞后判定。 |
| relationships、feedgroups → profiles/身份；feed → 关系与分组作者及视频读投影 | 返回值参与同一响应或资格判断；批量读端口限制页大小，保证顺序、筛选、空数组与总数。不要按行新增远程调用。 |
| blocking → patterncheck；videos/danmaku → blocking 可见性规则；history、favorites、comments → 身份或资料读面 | 用户个性化读取与权限需在本次响应体现；完整发行中实有依赖按必需项声明。未启用时不可默许公开本应过滤的数据。 |
| videos 审核/删除 → elasticvideo 读/写面；votes/comments/tags → 视频存在性或更新端口 | 审核、删除、重复投票和序列分配有事务、同步失败与补偿。现有流程详见[视频一致性](../01-current-state/video-consistency.md)。 |

**跨集合读取**：当前若在同一聚合中 `$lookup` 其它域集合，迁移首先由拥有集合的扩展供应版本化读投影或批量端口。若分页/排序/快照依赖同一个服务端管线，保留一次聚合：由参与方私有 Mongo adapter 提供经过限定的投影片段并由查询 owner 组装；只在 Mongo 适配边界公开原生表示，声明字段、索引、事务和协议版本。领域服务只接业务视图。对照历史数据、两页交界、缺行、重复作者、删除中间态及执行计划后才可换实现。物理存储共库是当前产品的真实约束，不能把公开的跨扩展端口冒充成已经支持跨数据库原子事务。

### 异步事件何时合适

当前 permission、验证码发送、标签/投票计数、视频审核/索引、资料更新的响应和事务保持原先同步或受控补偿。宿主当前提供状态和健康快照。contracts 已定义状态/健康事件，full 尚未发布这些类型到 bus。未来领域事实（例 `domains/video/videos/api.VideoApprovedV1`）由数据 owner 定义，含不可变 event ID、aggregate ID、已提交版本和发生时间；订阅只能做无需影响本次回复的独立观察，如异步审计副本或派生统计。订阅者收到事件后独立查询公开读面，不能拿到领域 repo。生产入口在提交成功之后；若审计不可丢，事务中写 outbox，单独投递和去重，明确积压和恢复语义，避免误用内存总线担任可靠队列。

### 保证“移除目录”有工程意义

不同叶之间的手写 import（含对方的 api）由 importViolation 拒绝。消费者声明本叶所需端口，提供者持有实现，由生成的 profile 同时引用两端，在编译期完成类型赋值。例：integrations.secretreader.read 提供的 Client 满足 domains.stagingsecrets.http 所需的 Reader，绑定写入 Ports.Reader。两个不同包的具名 DTO 即使字段相同也不能直接作为方法参数互换；按协议采用共同的基础类型、类型别名，或在各自边界显式转换。生成器不会推断字段。按能力选择和物理移除仍需通过独立构建、行为测试。[导入守卫](../../../backend/tests/arch/imports_test.go) · [完整绑定](../../../backend/extensions/catalog/serverfull/catalog_gen.go) · [机密读取入口](../../../backend/extensions/domains/site/stagingsecrets/extension.go)

例：把外部签名服务替换为测试实现，只改发行绑定，avatar、视频、分组三个消费者的源码哈希必须不变。删除 greeting 时，测试 profile 不含其 import；保留它的 full 仍报告缺失 owner。删除产品所有域后，kernel 的状态消息及任务执行仍自足。
