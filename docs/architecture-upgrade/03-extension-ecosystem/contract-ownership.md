# 契约所有权、跨域调用与物理删除

[总览](../README.md) · [贡献协议](contribution-protocol.md) · [演进](protocol-evolution.md) · [卸除验收](../06-migration-and-acceptance/removability-matrix.md)

## 哪些类型可以越过哪一道边

| 所有者 | 公开内容 | 留在内部 |
|---|---|---|
| kernel | 操作值、执行节点、依赖边、资源账本协议、任务、类型化主题和绑定键原语 | 状态锁、排空队列、类型擦除槽、故障计时器 |
| contracts | `spi` 声明；`transport` 的路由/管线/探针；`infra` 的配置、日志、事务回调等通用端口；系统级状态事件 | 协议层只含接口、数据类型、常量。版本判定算法、路由执行与配置加载各有实现 owner。 |
| system/*、platform/* | 具体设施专属公开面放各自 `api/`，例 Mongo 的原生 setup/adapter、平台会话 guard 插槽 | 驱动、数据库连接、chi、TLS socket、HTTP header 处理、校验引擎只在对应实现和使用其专属协议的 adapter |
| `domains/<业务大类>/<扩展名>` | 叶目录的 `api/` 声明能力版本、显式输入输出、稳定错误和事件载荷。request DTO 只有确属跨域公开边界才提升 | Mongo 文档、字段掩码、RBAC 规则、私有配置、回包形状、领域状态机和 fixture |
| integrations/* | 向所选消费者的公开契约提供实现，必要时仅暴露代表供应商的独立 API | token、SDK、HTTP payload、错误类型、重试和连接适配 |
| catalog / assemble | 发布选集、生成绑定和可操作的缺依赖诊断 | 不解释业务动作，不写 Mongo 过滤器或补偿逻辑 |

`internal/` 利用 Go 导入规则封住实现。跨域公开 ABI 允许同步互操作，但需把四种关系分开：源码导入、装配期选择、运行期依赖和持久化数据引用。取消某个 profile 的选项只改变装配；物理删除时还必须能编译剩余发行。

### 同步调用清单

| 协作与端口归属 | 同步的具体原因及约束 |
|---|---|
| accounts 公开窄 SessionVerifier、主体读面；RBAC 提供路径判定；sessionguard 只组合所选 verifier 与 permission | 先许可 actor，再准备/目标判定，再会话验证。调用者需要立即返回正确状态、头与文案。accounts 中纯身份读单元独立于带 guard 的 HTTP 单元，消除互依。 |
| accounts 注册用例 → invitations 认领、verification 消费 proof、profiles 创建初始资料 | 依原语义区分 proof 消费的实际时点和 Mongo 注册事务；认领邀请码、序列号、user-auths、user-infos、user-settings 在一个驱动事务内。拆写者后传同一 tx，任何一步失败全部撤销。反向需要验证会话时依赖 accounts 身份读单元，避免依赖注册用例。 |
| verification → SMTP 投递；avatars/feedgroups/videos → 图片签名；videos → Stream 上传 | 响应需要供应商 URL/位置/失败或投递结果。模板归 verification，SMTP 网络实现归集成。不把验证码、令牌、上传凭证或原始地址放入事件。 |
| stagingsecrets → awssecrets；rbac → 账户主体查询 | 前者受环境与现有权限检查，回复需等待上游结果。后者需按原主节点语义查身份与角色，不在后台订阅中滞后判定。 |
| relationships、feedgroups → profiles/身份；feed → 关系与分组作者及视频读投影 | 返回值参与同一响应或资格判断；批量读端口限制页大小，保证顺序、筛选、空数组与总数。不要按行新增远程调用。 |
| blocking → patterncheck；videos/danmaku → blocking 可见性规则；history、favorites、comments → 身份或资料读面 | 用户个性化读取与权限需在本次响应体现；完整发行中实有依赖按必需项声明。未启用时不可默许公开本应过滤的数据。 |
| videos 审核/删除 → elasticvideo 读/写面；votes/comments/tags → 视频存在性或更新端口 | 审核、删除、重复投票和序列分配有事务、同步失败与补偿。现有流程详见[视频一致性](../01-current-state/video-consistency.md)。 |

**跨集合读取**：当前若在同一聚合中 `$lookup` 其它域集合，迁移首先由拥有集合的扩展供应版本化读投影或批量端口。若分页/排序/快照依赖同一个服务端管线，保留一次聚合：由参与方私有 Mongo adapter 提供经过限定的投影片段并由查询 owner 组装；只在 Mongo 适配边界公开原生表示，声明字段、索引、事务和协议版本。领域服务只接业务视图。对照历史数据、两页交界、缺行、重复作者、删除中间态及执行计划后才可换实现。物理存储共库是当前产品的真实约束，不能把公开的跨扩展端口冒充成已经支持跨数据库原子事务。

### 异步事件何时合适

当前 permission、验证码发送、标签/投票计数、视频审核/索引、资料更新的响应和事务保持原先同步或受控补偿。可作为一期 bus 真实生产者的是宿主状态与健康变化。未来领域事实（例 `domains/video/videos/api.VideoApprovedV1`）由数据 owner 定义，含不可变 event ID、aggregate ID、已提交版本和发生时间；订阅只能做无需影响本次回复的独立观察，如异步审计副本或派生统计。订阅者收到事件后独立查询公开读面，不能拿到领域 repo。生产入口在提交成功之后；若审计不可丢，事务中写 outbox，单独投递和去重，明确积压和恢复语义，避免误用内存总线担任可靠队列。

### 保证“移除目录”有工程意义

对可卸除边，长期保留的消费者不手写 import 可删提供者的实现或它的命名 DTO。消费者在自身定义所需窄接口/值类型，提供者拥有正式的版本化公开协议；二者使用相同基础类型时在生成绑定处用 Go 接口静态赋值。若两边都有自定义命名 DTO，方法参数的类型身份必须一致。此时使用在双方均选中时才编译的桥（由供契者或消费方提供明确字段映射，生成器只连接该桥），桥位于可与双方一起撤下的 profile 绑定组件；禁止靠泛型强转、反射字段猜测或 JSON 中转“自动适配”。兼容检查和转码要有双方 golden。对必需跨域公开 API 的显式 import，物理删除不应阻断无关发行：将导入隔离在含依赖的可选适配单元/子包，生成器仅链接完整闭包。若缺供应者，原发行生成诊断入口，预检报告缺项，其他发行仍能编译。CI 在临时副本实际删除目录并构建最小发行，检查手写剩余单元依赖闭包。

例：把外部签名服务替换为测试实现，只改发行绑定，avatar、视频、分组三个消费者的源码哈希必须不变。删除 greeting 时，测试 profile 不含其 import；保留它的 full 仍报告缺失 owner。删除产品所有域后，kernel 的状态消息及任务执行仍自足。
