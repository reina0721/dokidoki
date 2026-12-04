# 后端底座全景预览

审计基线为 `83a3c613`。**未实现只标明还缺的那一段能力。** “本轮”表中的标记随落地摘除；“全景预留”表中的标记表示尚无生产消费方，等表内条件成立再立项。专题里的“五种处置”是审计结论，与交付状态分开维护。

**00–16 已完成集中验收。** 四个专题共有 68 行判定，9 项原有能力继续验证，45 项补齐、重构或重新设计已接入并有验收证据。下方 14 行预留保留触发条件和未实现标记。[最终验收](evidence/16-final.md) · [逐批记录](implementation.md)

## 工程全景

下图按当前目录列出实际命令、选集、所有者及涉及的守卫。各专题保留审计时的缺口和设计依据。

```text
backend/
├─ cmd/server → catalog/serverfull                   站点 HTTP 入口
├─ cmd/data-maintenance → catalog/datamaintain       13 的索引诊断、序列计划与受控应用
├─ cmd/video-index-worker → catalog/videoindexworker   监督视频索引修复，定量扫描在库、归档与已核对的业务键
├─ cmd/video-index-ops → catalog/videoindexops         查询积压、登记一页库存或按 ID 重启人工项
├─ cmd/mail-delivery-ops → catalog/maildeliveryops     查询未决验证码投递与人工复核，仅访问收据集合
│  └─ 五个命令分别通过本机或本机模拟器实物启动
├─ kernel/{graph,bind,host,operation,bus}            图、绑定、资源和任务、操作标识、进程内通知
├─ contracts/{spi,transport,infra,events,expression}            版本、贡献、传输和基础协议
│  └─ Watcher、Tracer、Counter、Codec[T]、健康/生命周期载荷已有类型；生产接线见下表
├─ extensions/
│  ├─ catalog + assemble                            serverfull 选 94 个、minimal 选 0 个、datamaintain 选 22 个
│  │                                                videoindexworker 选 9 个，videoindexops 选 4 个，maildeliveryops 选 5 个
│  ├─ system/                                       资源、传输与观测的所有者
│  │  ├─ config                                     启动快照、私有 Section、按选集限定 SMTP 别名（01 已接入）
│  │  ├─ telemetry                                  slog 安全写出与请求关联，实例调级有审计并限时复位
│  │  ├─ auditstore                                 已确认事实入审计专库，未确认事实进独占持久卷
│  │  ├─ observability                              实例指标、Zipkin 导出、W3C 传播
│  │  ├─ http                                       公共监听、请求关联、可选的私有环回指标监听和独立双向 TLS 调级监听
│  │  ├─ mongo                                      池、事务、setup、驱动观察、原子取号与稳定 BSON 键
│  │  ├─ mongomaintenance                           离线诊断、受控迁移与按 owner 汇总的保留报告
│  │  ├─ primitives                                 业务时钟、可取消等待、安全随机串与随机字节
│  │  ├─ outboundhttp                               共享连接池与按请求目标隔离的追踪
│  │  └─ dependency                                 五个具名通道各自的总预算、并发限制与故障恢复
│  ├─ platform/{webpolicy,sessionguard,validation,patterncheck,expression,audit}
│  │  └─ HTTP、会话、输入策略、资源渲染与审计、高风险操作审计和敏感入口准入
│  ├─ domains/                                      业务契约、策略、资源与副作用的所有者
│  │  ├─ identity/{accounts,invitations,verification,profiles,avatars,rbac}
│  │  ├─ community/{blocking,relationships,feed,feedgroups}
│  │  ├─ library/{history,favorites}
│  │  ├─ video/{videos,tags,votes,comments,danmaku}
│  │  └─ site/{greeting,probes,stagingsecrets}
│  └─ integrations/{cfimages,cfstream,elasticvideo,smtp,awssecrets}
│     └─ 各自持有供应商协议；五个具名通道已接入独立预算和故障观测
└─ tests/{arch,compat,support} + tools/{extcatalog,workspace,testgate}
   └─ 六选集生成校验、三模块门禁、物理删叶、进程回切与隔离恢复演练
```

当前完整发行有 **40 个叶扩展、94 个单元、111 条显式路由**。111 条由 107 个业务方法/路径、2 个显式 HEAD、2 个探针组成。选集由 profile 决定，跨叶调用通过生成绑定把提供者输出注入消费方窄接口。领域不直接导入别叶，kernel 不接入业务 SDK。[发行选集](../../../backend/extensions/catalog/serverfull/profile.json) · [路由冻结表](../../../backend/tests/compat/route_inventory_test.go) · [导入守卫](../../../backend/tests/arch/imports_test.go)

## 本轮交付全景

| 能力面 | 实际落地 | 消费与验收 | 批次 |
|---|---|---|---|
| 日志、指标、追踪 | 实例 slog 按事件脱敏。HTTP 分派保留请求关联，Mongo、HTTP 出站和 SMTP 提交有限维度观测 | 运维可从独立双向 TLS 入口限时调级，审计保留并按期复位。[日志](evidence/02-logging.md) · [跨服务追踪](evidence/03-sdk-isolation.md) · [调级](evidence/09-audit-operations.md) | 02、03、09 |
| 流量、出站与降级 | 登录、注册、发码、签发按实例配置准入。五个逻辑通道分别承担超时、并发、失败与恢复 | 平台在敏感入口执行准入，集成 owner 保留供应商重试和凭据同源规则。[出站](evidence/05-redirect-policy.md) · [准入](evidence/10-admission.md) | 05、10 |
| 安全与凭据 | 路径许可、主体证明、来源判定、业务复核及持久审计分别由对应所有者执行 | 验证、账号、RBAC、评论和签发按原顺序执行各自裁决。部署分开持有业务、审计和人工核查凭据。[入口与权限](evidence/10-ingress-security.md) · [四域保留报告](evidence/16-data-governance.md) | 01、09、10、16 |
| 语言、模板与错误 | 验证码域拥有九语八场景与布局，平台按实例编译。发码传递请求语言和对应期限 | 各叶投影稳定错误，写出层区分编码失败、断连与超时。[资源与删叶](evidence/06-expression.md) · [双实例邮件](evidence/07-mail-locale.md) · [公开契约](evidence/08-wire-failures.md) | 06–08 |
| 生命周期、健康与协议 | 宿主监督任务及排空，主库检查独立贡献。无 HTTP 的维护发行使用自己的 Mongo 池 | 五个命令分别启动，独立发行在物理删叶后能再生成、再构建。[就绪](evidence/04-readiness.md) · [独立消费](evidence/16-guards.md) | 00、04、16 |
| 数据与通用原语 | 实例时钟、安全随机、序列和稳定键已接入业务。ES 元数据查询按实例合并，在库数据保持权威 | 数据所有者贡献诊断、可恢复迁移和只读保留报告。部署配置驱动隔离备份与恢复。[原语](evidence/11-primitives.md) · [容量](evidence/12-capacity.md) · [维护](evidence/13-maintenance.md) · [恢复](evidence/16-data-governance.md) | 11–13、16 |
| 后台执行与可靠副作用 | 视频先持久登记意图，再执行原同步审核，工作进程按代际重读 Mongo。邮件原子保存投递收据并只调用一次 SMTP | 视频运维可恢复人工项，邮件运维只复核收据。旧程序可回切并继续消费兼容数据。[视频恢复](evidence/14-video-index.md) · [邮件投递](evidence/15-delivery.md) | 14、15 |
| 配置、发布与持续运营 | 各 owner 读启动快照，发布方按实例灰度。本地五个命令生成二进制、SBOM 和源码指纹 | 工程入口实跑三模块、race、文档与架构守卫，对本机和两个 Linux 架构核对实物。[灰度与故障响应](evidence/16-operations.md) · [供应链](evidence/16-local-release.md) · [总验收](evidence/16-final.md) | 00、01、10、13、16 |

五种处置按四个专题的**判定行**汇总。同一能力涉及多个所有者时可能出现于两行。数字反映审计口径，不代表要新建同等数量的扩展。

| 专题 | 保持现状 | 增量补齐 | 局部重构 | 重新设计 | 全景预留 |
|---|---:|---:|---:|---:|---:|
| [运行与安全](runtime-security.md) | 2 | 12 | 4 | 0 | 2 |
| [表达与契约](expression-contracts.md) | 2 | 4 | 2 | 0 | 5 |
| [数据与执行](data-execution.md) | 3 | 8 | 4 | 1 | 4 |
| [配置与发布](configuration-delivery.md) | 2 | 8 | 2 | 0 | 3 |
| **合计** | **9** | **32** | **12** | **1** | **14** |

唯一判为**重新设计**的是视频索引可靠恢复。Mongo 的可重试事务回调内会调用 ES；远端已写、本地提交结果未定时若进程退出，现有三秒补偿无法再运行。现有同步审核/删除保留客户端结果。videos 的意图、带代际领取的修复工作与 elasticvideo 的远端确认已分别实测。[当前事务边界](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/moderation.go) · [恢复设计](data-execution.md)

## 全景预留及进入条件

下列 14 行对应专题里的 14 条预留判定。第二传输在 W5 和 E8 交叉出现；E8 另含第三方插件。预留不创建占位目录、接口、队列或配置项。

| 预留能力 | 当下依据 | 何时接入、由谁消费 |
|---|---|---|
| 【未实现】租户配额与计费 | 现有主体为账号、角色等，缺租户归属和计量合同 | 有可验证的租户身份、额度口径及一致性要求后，平台向使用该额度的域显式提供准入判断 |
| 【未实现】专有 SIEM、法务冻结与合规归档 | 已有需审计的业务动作，尚无指定外部接收方或冻结流程 | 确认接收方、保留和回执要求后，由 integrations 投递筛选过的审计记录 |
| 【未实现】L5 远程语言包热换 | 现有译文随 verification 和二进制交付 | 有独立翻译发布与回滚时限后，渲染端接收校验过的版本，单次请求固定版本 |
| 【未实现】L6 通用语言协商 | 现有发码调用显式传 body 语言 | 有按 Accept-Language 返回不同内容的端点后，由其 HTTP 入口选择语言及缓存变体 |
| 【未实现】W5 第二传输入口 | Codec[T] 已声明，生产只有 HTTP | 有具名 RPC 或长连接客户端后，system 传输叶接收贡献，显式调用既有用例 |
| 【未实现】W6 统一公开错误格式 | Web/控制台消费既有 success、字段、头和正文 | 有客户端承诺迁移并需要稳定公开错误码后，由对应 API owner 提供版本化映射 |
| 【未实现】W7 联邦认证与机器主体 | 现有会话与 2FA 可用，尚无外部 issuer 或机器账号调用方 | 有明确身份提供方和凭据交换需求后，集成验证证明，平台只在选定入口接入 |
| 【未实现】D13 分布式业务读缓存 | 缺少跨节点失效与可接受陈旧度契约，部分读取伴随写入 | 实测瓶颈且数据 owner 定义隔离键、TTL 和失效时序后，仅该查询显式接入 |
| 【未实现】D14 全站 HTTP 重放键 | 当前客户端未约定请求指纹及重放结果；重复评论可合法 | 首个端点与客户端约定键、有效期及结果后，在该操作边界实现去重 |
| 【未实现】D19 日历调度、通用锁与选主 | 自然日配额在请求内计算；按记录恢复已有更窄的领取需求 | 出现时区/漏跑合同才接日历触发器；出现数据库条件写无法保护的排他资源才接锁与持有者代际校验 |
| 【未实现】D20 跨服务消息代理与重放 | 视频修复和邮件恢复各有单一责任域，未出现独立订阅方 | 有具名跨服务消费者、版本/确认/重放合同后，由发布域持久记录事实、集成适配代理、消费方去重 |
| 【未实现】C5 远程配置中心与通用资源热切 | Revision/Watcher 已声明，无 owner 按修订号轮换池或监听器 | 滚动重启无法满足某个资源的轮换时限后，由 system/config 提供修订，资源 owner 验证、交换并排空 |
| 【未实现】C7 账号分桶、实验平台与租户策略 | 当前部署灰度无需分桶；没有曝光事件和实验结果消费者 | 有明确目标人群、实验指标及隔离约束后，由平台向目标用例提供决策 |
| 【未实现】E8 第三方动态插件；第二传输同 W5 | 现有扩展静态编译，未见独立升级的第三方代码 | 有具名提供方、独立发布和权限隔离要求后，经受限集成端口及独立进程接入 |

## 实现后如何摘标

1. 找到专题的具体未交付能力和实施批次。若一行含多个增量，只给仍缺的部分保留 “未实现”。
2. 实际消费者已接入选定发行、该批共同门禁和独立验收均通过并有脱敏证据后，在同一变更更新专题和本页，摘除对应标记，链接实现和通过的测试。新建目录、仅声明协议或只有测试替身时继续保留标记。
3. 对预留项，出现消费场景时先补 owner、边界和批次；实际交付后再摘标并移入已实现栏。专题、预览和批次状态一同核对。

[漂移对账](drift-ledger.md) · [分批实施计划](implementation.md) · [工程门禁](gates.md) · [审阅总览](README.md)
