# 社区演进全景与交付状态

2026-12-03 已选定四项默认方案。旧 HTTP 短句归叶，独立富邮件发行继续受支持；生产叶统一采用具名 v2，外部 v1 保留严格读者。公开基础行有可靠修订后才启用 L1，权威鉴权和互动写确认点保持原语义。换库先验证社区组合读，强事务组保持单写主。媒体先串通签发、引用与盘点，旧网页 TUS/MPD 和历史外链继续可用。[设计索引](README.md) · [实施顺序](rollout.md) · [签收规程](gates.md)

## 终态仓库树

下图对应批次 10 已签收的仓库。五个进程和六个选集均有实物或生成检查记录，逐批结果见下表。[合流提交终验](evidence/10-final.md)

```text
dokidoki/
├── backend/
│   ├── cmd/
│   │   ├── server/                    HTTP API、上传控制面
│   │   ├── data-maintenance/          存储维护、资产只读盘点
│   │   ├── mail-delivery-ops/         邮件未决收据
│   │   ├── video-index-ops/           积压检查与恢复
│   │   └── video-index-worker/        持久索引修复
│   ├── kernel/{bind,graph,host,operation,bus}/   具名槽、任务监督、逆序释放
│   ├── contracts/{spi,transport,infra,events,expression}/
│   ├── extensions/
│   │   ├── assemble/                  装配期类型赋值、冻结与预检
│   │   ├── catalog/                   serverfull、minimal、datamaintain、
│   │   │                              maildeliveryops、videoindexops、videoindexworker
│   │   ├── system/                    原生池、HTTP 宿主、出站预算、观测
│   │   ├── integrations/              云图片、视频直传、搜索、邮件及机密适配
│   │   ├── platform/                  准入、审计、表达、校验等跨业务策略
│   │   └── domains/
│   │       ├── identity/              账号、头像、邀请、资料、RBAC、验证
│   │       ├── community/             屏蔽、动态、分组与社交关系
│   │       ├── library/
│   │       │   ├── favorites/
│   │       │   ├── history/           确认落库后返回的观看写合并
│   │       │   └── assets/            签发、未决、引用和盘点事实
│   │       ├── video/                 视频公共投影有界缓存，标签、票、评论、弹幕
│   │       └── site/                  站点问候、探针、控制台机密入口
│   ├── tools/{extcatalog,workspace,testgate,doccheck,localrelease}/
│   ├── tests/{arch,compat,support}/
│   ├── .cache/                        本地构建与隔离验收数据
│   └── dist/                          已核验的分目标实物
├── docs/architecture-upgrade/community-evolution/evidence/   分批实测记录
└── .references/{backend,web,console}/                       固定参考树
```

业务叶的根入口只接线；按实际协议需要公开语义 API。HTTP 适配、词条、用例、持久化以及热点读写的状态留在本叶 internal。单纯计算、静态呈现不增加 worker 或通用资源注册表。[归位判断](boundaries.md) · [领域表](domain-storage.md)

## 批次签收

| 批次 | 交付点 | 状态与证据 |
|---|---|---|
| 0 | 111 条路由及分支、真实值流向、容量与回归反例 | **已签收**。六发行检查和完整 compat 在原版生产代码上通过，后续变更逐分支补候选对照。[路由](evidence/00-route-branches.md) · [身份](evidence/00-identity.md) · [内容](evidence/00-content.md) · [接线](evidence/00-binding.md) · [发行与容量](evidence/00-baseline.md) · [视频并发](evidence/00-video-capacity.md) · [原生回切](evidence/00-rollback.md) |
| 1 | 严格 v1/v2 读者、具名角色预检及旧发行重生成 | **已签收**。六份 v1 生成文件一致，混合代际接通；外部归档的三种错误选集在应用 I/O 前拒绝，成套回切成功。[读者证据](evidence/01-readers.md) |
| 2 | 全部生产叶具名输入/输出/槽，六发行瘦身与编译 | **已签收**。41 叶、117 单元逐叶落地，六发行解析图与原版一致。94 单元站点 161,742 B，20 域逐域物理移除；三个目标 15 件实物、同库四轮新旧回切通过。[首迁](evidence/02-binding.md) · [身份与平台](evidence/02-identity-platform.md) · [社区、视频与个人库](evidence/02-community-video-library.md) · [系统与集成](evidence/02-system-integrations.md) · [瘦身](evidence/02-compaction.md) · [物理移除](evidence/02-domain-removal.md) · [发行与回切](evidence/02-release.md) |
| 3 | 20 域语义用例、旧字节呈现与删叶表达净退 | **已签收**。20 域、392 个生产 Go 文件通过表达守卫；逐叶物理移除、冷编译、检查词条及请求幸存路由，20/20 通过。完整兼容套件 318 条测试事件全部通过，五个命令完成同库四轮回切。[身份](evidence/03-identity.md) · [社区、视频与个人库](evidence/03-content.md) · [站点](evidence/03-site.md) · [源码与实物守卫](evidence/03-guards.md) · [回切](evidence/03-release.md) |
| 4 | 消除三条主动折返，供应商端口与预算中立 | **已签收**。三条实际折返清零，包含未选单元的声明图及六发行解析图通过。被动证明、审计日志命令、按适配器归属的预算、逻辑机密及图片、上传、搜索、索引替换均经实际消费者验证。完整兼容套件 319 条测试通过，五个原生命令同库四轮回切通过。[证明与日志](evidence/04-controls.md) · [预算与机密](evidence/04-vendor.md) · [媒体协议](evidence/04-media-ports.md) · [图与类型守卫](evidence/04-guards.md) · [发行回切](evidence/04-release.md) |
| 5 | 存储维护动作、就绪、取号与原生适配边界 | **已签收**。写库探针、保留与索引报告、可恢复修复和七个域内取号或历史键消费者完成迁移。六发行通过，五个命令同库四轮回切；两个方向强杀后均从第一组续作并实查全部 90 组楼层。批次 5 限期条目归零。[就绪](evidence/05-readiness.md) · [报告](evidence/05-maintenance-actions.md) · [修复与权限](evidence/05-repair.md) · [取号与摘要](evidence/05-native-storage.md) · [实物及中断恢复](evidence/05-release.md) |
| 6 | 私有仓储、跨域组合查询及物理替换 | **已签收**。20 个原业务叶全部通过物理删叶，三个原生投影工厂退场，临时类型豁免清零。动态页的两个集合读者及其写入所有者分别核实。修订 `b5a1a61` 的六选集、三模块 verify/race、15 件实物和四轮同库回切通过。[先行四域](evidence/06-read-models.md) · [关系、历史、权限](evidence/06-joined-ports.md) · [六个内容叶](evidence/06-social.md) · [身份与无存储路由](evidence/06-identity.md) · [旧投影退场](evidence/06-projection-retirement.md) · [集合归属](evidence/06-ownership.md) · [三模块与删叶](evidence/linux-full-gates.md#批次-6) · [实物与回切](evidence/06-release.md) |
| 7 | 视频公共读模型、回源合并及有界 L1 | **已签收**。五轮共 19,200 个视频请求通过响应与副作用核对。128 并发登录场景的 L1 p99 高于直读，默认保留 direct。正式站点的收藏和历史在准入饱和时均未触发存储。修订 `f857139` 的六选集、verify/race、15 件实物与四轮回切全部通过。[热读与写者覆盖](evidence/07-hot-reads.md) · [资源预算](evidence/07-budgets.md) · [五轮容量](evidence/07-performance.md) · [三模块与删叶](evidence/linux-full-gates.md#批次-7) · [实物与回切](evidence/07-release.md) |
| 8 | 观看记录的有界合并与持久确认 | **已签收**。同键 128 次请求的一组实测中，观看写入由 128 次降至 4 次，独立浏览历史仍写入 128 次。修订 `d67e933` 的六选集、三模块 verify/race、15 件实物与四轮回切通过。三个强杀时点的持久事实符合预期，四轮显式进度依次为 18、4、2、1。[并发与持久确认](evidence/08-watches.md) · [逐轮样本](evidence/08-watch-samples.txt) · [三模块与删叶](evidence/linux-full-gates.md#批次-8) · [实物与强杀](evidence/08-release.md) |
| 9 | library/assets 接通头像、两类封面、TUS、引用及维护盘点 | **已签收**。签发先记账，业务引用随原事务提交。认证只读盘点覆盖跨页资料、归档分片和批次 8 实物写入的旧头像。两种相差十倍的上传各跑五轮，API 十次均接收零字节文件正文。末片 `77af2fc` 的六选集、三模块 verify/race、21 域物理删叶、15 件实物和四轮回切通过。[资产账本](evidence/09-media.md) · [直传样本](evidence/09-transfer-samples.txt) · [替换夹具](evidence/09-removal.md) · [三模块与删叶](evidence/linux-full-gates.md#批次-9) · [实物与旧写者](evidence/09-release.md) |
| 10 | 旧入口清退，六发行、verify、race、release、doccheck 集中验收 | **已签收**。冻结提交 `17fc6a3` 合入主干 `b8012d8`，43 个生产叶全部使用 v2 具名绑定。156 个单元均进入至少一个选集，106 个提供端点均有消费者，六发行共 425 条接线。最终主干的六发行生成与检查、三模块零跳过 verify/race、21 域物理删叶、三目标 15 件实物、同库四轮回切及 doccheck 全部通过。[退役与兼容](evidence/10-retirements.md) · [接线清单](evidence/10-bindings.md) · [合流提交终验](evidence/10-final.md) · [实物与四轮回切](evidence/10-release.md) |

## 预留能力何时启动

| 能力 | 进入条件 |
|---|---|
| Redis L2 / 共享配额 | 至少两个 API 副本；经两段 15 分钟窗口验证源库压力和额外收益，或有明确的跨实例总配额。[热读门槛](hot-reads.md) |
| PostgreSQL / MySQL 宿主 | 已有迁移事务组、真实隔离目标、两次水位一致的全量对账及反向回放能力，先影子读。[切换与回退](storage-migration.md) |
| 实时网关 / 背板 | 一个持久生产者和实际版本化客户端；两个活动网关后接背板并验证断线补读。[实时交付](realtime.md) |
| 第二对象存储 / 独立媒体 worker / 远端销毁 | 有真实协议验证或持续积压；清理需覆盖全部写者、两轮无误判且宽限期确认。当前批次负责账本和只读盘点。[媒体状态机](media.md) |
