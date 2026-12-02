# 通用后端底座审计与实施计划

**实施蓝图 · 2026-12-02 · 审计基线 `83a3c613`。** 全站仍采用三个 Go 模块、静态选集与生成绑定、实例级宿主和四类扩展。本段记录审计提交的优先项。该提交中，日志出口无法统一兜底，路由会覆盖关联字段，邮件渲染引擎与验证域的专属文案绑在同一实现中，Mongo 池必须向 HTTP 探针槽贡献，视频索引在 Mongo 事务与 ES 之间缺少跨重启的修复证据。五个问题分别需要不同处置。

**[打开全景预览](panorama.md)**，可直接查看工程树、本轮能力、全部预留项与进入条件。“未实现” 只标当前缺失的部分，实际消费者接入并通过验收后，在同一变更中摘除。

**00–16 已完成并集中验收。** 五个本地命令、六个发行选集的消费关系和 14 项预留见全景。部署方仅批准隔离恢复目标，生产 RPO、RTO 和备份周期由正式部署指定。[最终验收汇总](evidence/16-final.md) · [全景预览](panorama.md) · [逐批实施与回切](implementation.md)

## 审阅顺序

| 文档 | 审阅时要决定的事 |
|---|---|
| [1 · 代码与文档漂移对账](drift-ledger.md) | 先看当前树、稳定 ID、真实贡献口与守卫，再看附图和旧文档哪里需更正。含断链底数与修订去向。 |
| [2 · 运行、可观测与安全](runtime-security.md) | 日志归属、关联、脱敏、调级、排空；观测与审计的不同消费方；入站防卫、并发、出站、凭据和健康边界。 |
| [3 · 表达、身份与协议兼容](expression-contracts.md) | 贡献式语言资源、编译与请求级语言，技术错误分类、领域展示、许可与 Cookie，以及固定 Web/控制台实际读什么。 |
| [4 · 数据、运行原语与后台执行](data-execution.md) | 事务、索引和迁移，时间、ID、CAS、缓存与协调；用视频与邮件两类真实副作用界定工作者、调度和可靠事件。 |
| [5 · 配置、发布与持续运营](configuration-delivery.md) | 配置演进、开关/灰度、凭据和测试隔离、数据保留与灾备、容量、供应链、发布证据及候选库。 |
| [6 · 分批实施计划](implementation.md) | 00–16 的前置、文件范围、消费迁移、旧实现退出、兼容验收和回切。按真实依赖推进，先交付可独立使用的小批。 |
| [7 · 工程门禁与回切规程](gates.md) | 三模块、六个实际 profile、架构正反夹具、全站契约、真实副本集、双架构、证据留存和常驻文档的唯一入口。 |

判定按能力的可单验收边界给出，每项仅取“保持现状、增量补齐、局部重构、重新设计、全景预留”之一。专题有交叉时，以列出的同一 owner/同一实施批次交付。例如 D5 和 E4 共用一次恢复演练，W5 和 E8 的第二传输只有一条进入条件。所有“全景预留”均列当前无消费者的依据、归属、接入边界和触发条件，不计入本轮新建端口。保持项有测试义务；补齐、重构、重设计项均进入实施批次。

## 从真实消费者看影响范围

下表使用现有叶目录简称。业务叶均位于 `backend/extensions/domains/<大类>/<叶名>/`。数字是清单中声明的显式路由项，含 HEAD 和 probe；对应 owner 名称由当前 Go 注册决定。全站请求通过横切入口获得安全访问记录、关联、预算和错误写出观测。现行消费证据与预留触发条件见全景预览；显式依赖只在实际需要该能力的单元增加。

| 当前所有者 | 本轮应消费或提供的具体能力 |
|---|---|
| identity/accounts（8）、verification（9）、invitations（4） | 登录/发信的防刷与并发、凭据/验证审计、可控时间与安全随机、CAS 和稳定错误。仅 verification 贡献九语邮件资源并显式消费渲染，invitations 保留自己的占用语义。 |
| identity/profiles（14）、rbac（9）、avatars（1） | profiles/RBAC 管理动作审计、权限失败顺序、资料最少投影、全量 hint 轮换预算；avatars 借 Images 签发消费出站策略，文件名格式冻结。 |
| community/blocking（11）、relationships（5）、feed（1）、feedgroups（9） | blocking 的正则/可见性与查询预算，关系的双主体权限，feed 的分页顺序与容量；分组审核/删除按真实写入审计、封面签发按 Images 策略。 |
| library/history（2）、favorites（2） | 历史稳定 ObjectID/业务日、幂等进度合并；收藏夹用原序列与事务。二者保持独立可选和既有空值/排序，不能用缓存绕开数据 owner。 |
| video/videos（12）、tags（3）、votes（4）、comments（8）、danmaku（2） | videos 需要检索/索引/媒体出站、可靠索引恢复和序列修复。tags、votes、comments 分别保留标签投影、投票事务与评论幂等/权限语义；danmaku 保留正文与可见性。五者共用已有传输入口，只有实际工作者消费恢复任务。 |
| site/greeting（4）、probes（2）、stagingsecrets（1） | greeting 是验证显式 HEAD 与无业务依赖的样本；probes 从真实状态/主库检查回答；机密读取必须有明确授权、审计及不可回显原始错误的边界。 |
| integrations 的五叶 | cfimages、cfstream、elasticvideo、awssecrets 显式接已选 HTTP 能力；传递关联、限制凭据目的地、预算/重试按协议决定。smtp 用 STARTTLS 与单次投递结果，保持独立协议。 |
| platform 的六叶 | webpolicy 提交访问/recovery/CORS/HEAD/超时层并提供 JSON；sessionguard 消费路径许可及主体证明；validation 接收规则；patterncheck 分类正则。expression 接收选中的资源并为验证码邮件提供独立视图。audit 记录安全事实并执行部署策略。新增平台策略不改变域专属可见性、验证码配额及文案。 |
| system 的十叶、发行与 kernel | config 读来源，telemetry 管输出，http 管监听/路由，mongo 管连接/事务，outboundhttp 管传输资源，observability 管实例级度量与追踪，dependency 管五个具名出站通道，primitives 提供时钟和安全随机，auditstore 管持久补投，mongomaintenance 只由独立维护发行消费。发行选择并关联生命周期，kernel 只保留执行事实。构建、漏洞检查、证据归档、演练由工程入口消费。 |

审计基线 83a3c613 按 34 份产品清单核对，76 个选中单元，111 条显式路由、5 层 HTTP、12 个 Mongo 准备项、1 个主库探测、1 个验证规则。独立静态集合比对表明固定 TS router 的 107 个方法/路径均被覆盖，Go 多出的恰好是两个 HEAD 和两个探针，111 条与独立 Go 冻结表的差集为空。此结论不代表逐项运行了 111 个端到端用例。[参考路由](../../../.references/backend/src/route/router.ts) · [完整发行选集](../../../backend/extensions/catalog/serverfull/profile.json) · [冻结表](../../../backend/tests/compat/route_inventory_test.go)

## 审计快照与实施证据

审阅阶段执行过双 profile 检查和 kernel、contracts、assemble、config、telemetry、mailcopy、extcatalog、testgate 定向测试，并静态核对源码、绑定与固定参考树。当时未配置专用副本集。这些历史结果只描述审阅阶段的取证范围。

实施阶段已使用专用可写副本集。每个批次按共同门禁记录本轮工作树、实际验证项和回切条件。测试结果、容量样本与待验项随批次归档。[批次 00 验收记录](evidence/00-baseline.md) · [标记核销规则](panorama.md#实现后如何摘标)
