# 架构演进与决策记录（ADR）

[← 文档首页](../README.md) · [下一篇：历史清退对照台账 →](legacy-retirement-ledger.md)

记录 DokiDoki 后端从初始复刻演进至三模块微内核、四象限单叶自治、`/api/v1` 协议、多语种协商及实时多副本扩容的关键架构跃迁与核心决策（ADR）。各历史阶段的原始过程记录与测试快照通过同仓 Git 提交永久链接离线溯源（由 `doccheck` 自动校验对象存在性）。

---

## 一、架构演进时间线

| 阶段 | 核心演进目标 | 解决的根本工程问题与里程碑成果 | 历史档案 Git 永久链接 |
|---|---|---|---|
| **阶段一：原 TS 契约蒸馏与 Go 初始复刻** | 从旧 TypeScript（KIRAKIRA）三端源码提炼行为契约并用 Go 重写 | 梳理 107 个历史业务接口、旧五枚 Cookie、Mongoose 集合模型与边缘行为，完成从 Node.js/Koa 向静态编译 Go 服务的首轮迁移。 | [接口蒸馏契约](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/docs/distill-spec.md) · [组件替换计划](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/docs/wheel-replace-plan.md) |
| **阶段二：三模块微内核与四象限生态拆解** | 消除横向大单体耦合，确立编译期可证伪的模块化边界 | 拆分为 `kernel`（纯标准库微内核）、`contracts`（窄协议）与 `backend`（产品扩展）三模块；确立 `system` / `platform` / `domains` / `integrations` 四象限与静态 `catalog_gen.go` 装配，落地 `tests/arch` 导入与物理删叶冷构建守卫。 | [微内核升级总纲](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/docs/architecture-upgrade-plan.md) · [01–06 架构专题归档](https://github.com/reina0721/dokidoki/tree/e82dc0a549695549b03bd27789f343b90a937462/docs/architecture-upgrade) |
| **阶段三：通用底座安全、审计与可靠恢复加固** | 补齐生产级安全防线、可观测性与跨进程最终一致性 | 形成 5 个独立可交付进程（新增 `data-maintenance`、`video-index-worker`、`video-index-ops`、`mail-delivery-ops`）；落地独立审计专库与本机持久卷补投、环回 mTLS 动态日志调级、五路出站预算熔断、STARTTLS 邮件投递账本与双架构供应链审计。 | [底座审计与 00–16 批次证据归档](https://github.com/reina0721/dokidoki/tree/e82dc0a549695549b03bd27789f343b90a937462/docs/architecture-upgrade/foundation-review) |
| **阶段四：具名清单 v2、媒体双账本与热读演进** | 消除位置参数错接风险，建立大文件零控制面流量的资产生命周期 | 升级全仓生产扩展至 Manifest Format 2（`to` / `from` 具名绑定）；落地 `library/assets` 预留/引用双账本、视频详情单飞与有界 L1 缓存，以及观看历史分片合并确认机制。 | [社区与媒体演进及批次证据归档](https://github.com/reina0721/dokidoki/tree/e82dc0a549695549b03bd27789f343b90a937462/docs/architecture-upgrade/community-evolution) |
| **阶段五：数据库与外部集成中立能力边界** | 收回裸数据库句柄泄漏，完成外部集成去厂商命名中立化 | 将 `system/mongo` 重构为不透明连接宿主 `system/database`；将五个集成原位中立化为 `imageupload`、`videoupload`、`videosearch`、`maildelivery`、`secretreader`，收紧单池可见性与架构中立守卫。 | [能力语义重构与终验归档](https://github.com/reina0721/dokidoki/tree/45c76241f0177eda8b4f11188ed013069b571d7b/docs/architecture-upgrade/capability-semantics) |
| **阶段六：现代 `/api/v1`、去中心化全量 i18n 与单叶自治** | 彻底卸除历史逐字节兼容包袱，面向重做的新 `web`/`console` 与多人并行研发重塑协议 | 清退全部 `PREVIOUS_*` 双读桥、旧厂商监控投影、5 枚旧 Cookie 与 HTTP 200 吞错怪癖；落地 `/api/v1` 统一双轨信封、单 Cookie + Argon2id + 逻辑权限码 RBAC、叶内轻量 `Catalog` + 富模板双轨 i18n、UUIDv7 内外主键解耦与按选集 OpenAPI 3.1 拼装。 | 现行架构与契约见 [`architecture/`](../architecture/overview.md) 与 [`specs/`](../specs/http-and-auth.md) |
| **阶段七：社区闭环风控与单机高并发底座** | 补齐在线视频社区业务闭环、风控拦截与热点读/写性能底座（零新中间件） | 新增 `system/hotcache` 有界 L1 + Singleflight；打通异步攒批去重播放量、8 类双键限流与真实 `Retry-After`、缓存化 `regexp2` 屏蔽与无环取关、阶梯禁言/封禁拦截与 `RequireBearerOnly` 直读主库；重构赞踩/关注预聚合非负计数、无锁评论抢楼、Feed 游标分页与 `datamaintain` 离线对账。 | 决策归档见 [ADR：阶段一社区闭环与单机高并发底座](adr/2026-12-06-phase1-closed-loop-and-hot-concurrency.md) |
| **阶段八：异步作业、多体裁载体、实时多副本扩容与开放生态** | 补全媒体/重任务/实时三类独立守护进程、动态控制台配置、社区治理增长与开放平台 | 扩展至四象限 97 叶、10 份选集与 9 个进程（新增 `cmd/media-worker`、`cmd/realtime-gateway`、`cmd/async-worker`）；落盘 `site/runtimeconfig` 动态配置与 Feature Flags、多副本无代码切换适配（`pubsub`/`cachestore`/`ratestore`）、全仓强制 5 语种门禁及 211 项后端能力（716 条 OpenAPI 3.1 1:1 路由）。 | 决策归档见 [ADR：异步任务与多体裁底座](adr/2026-12-06-media-worker-jobs-and-polymorphic-community-foundations.md) · [ADR：实时扩容、社区治理与开放平台](adr/2026-12-07-realtime-scaling-growth-governance-and-openplatform.md) |
| **阶段九：多库存储拓扑、无密码通行密钥、多元视觉/知识共创、跨体裁标签与商业化生态** | 确立引擎中立多库存储与控制面，打通 FIDO2 通行密钥、视觉/问答/百科/共创、全站标签联邦与商业化变现三叶集群 | 扩展至四象限 108 叶（7 大业务域 64 叶，新增 `commerce/` 域组）；落盘 `accounts.session-issuer@1`、EXIF/色板/无损擦除管线、`growth.escrow@1` 原子托管、`tags.content-sources@1` 无环跨体裁联邦、`contracts/infra/{billing,entitlement}` 结算与统一权益聚合守卫，累计落地 235 项后端能力。 | 决策归档见 [ADR：多库存储拓扑与控制面](adr/2026-12-07-multi-store-topology-and-dynamic-control-plane.md) · [ADR：通行密钥、多元共创、标签联邦与商业化生态](adr/2026-12-08-passkeys-visualworks-knowledge-tags-and-commerce.md) |
| **阶段十：零配置启动、动态基础设施控制面与引擎无关多存储重构** | 彻底解除业务持久层对 MongoDB 的硬耦合，实现单机零配置隔离 SQLite 启动、Console 动态热切换与在线跨引擎迁移 | 退场 `docstore`/`sqlstore`/`docconn`/`sqlconn`，落地 `contracts/infra/{datastore,eventbus}`、`system/{datastore,eventbus}` 与三路对等可插拔驱动 `integrations/datastore_{sqlite,postgres,mongo}`；64 个业务域全量引擎无关化并新增零 Mongo 依赖选集 `serverlite`；打通 Console 存储探针、凭据加密增删、动态热切换、在线跨引擎迁移与无状态集群脑裂熔断。 | 决策归档见 [ADR：零配置启动、动态基础设施控制面与引擎无关多存储架构](adr/2026-12-08-stalwart-zero-config-dynamic-datastore.md) |

---

## 二、核心架构决策记录（ADR 摘要）

### ADR-01：双轨表达分治（叶内轻量 `Catalog` + 富模板 `platform/expression`）
- **背景**：全仓 20 个业务叶需要多语言 API 错误与提示输出，而既有 `platform/expression` 采用“资源贡献单元 + 模板消费单元 + `html/template` 编译”模型。
- **决策**：拒绝将全部业务叶 API 短句塞入 `platform/expression`（否则凭空膨胀 40+ 个清单单元，且 `html/template` 会把 JSON 文本中的撇号等字符误转义为 HTML 实体）。在 `contracts/expression` 增设零全局注册表、零额外单元的纯标准库轻量词条目录 `Catalog` 处理 JSON API 短句；`platform/expression` 专职服务多段 HTML/纯文本验证邮件与未来富报表。

### ADR-02（D1）：保留独立非 Cookie（Bearer-Only）的受控密钥只读能力
- **背景**：旧 `stagingsecrets` 通过浏览器 Cookie 在缺省环境下暴露预生产全量机密，存在跨站与浏览器面泄密风险，但 `integrations/secretreader` 本身具备合规受控密钥读取价值。
- **决策**：保留 `integrations/secretreader` 与 `contracts/infra/secrets`（维持五个中立集成目录均有真实消费者），清退旧 Cookie 路由与发行特例桥，重塑为 `domains/site/secrets`（`GET /api/v1/admin/secrets/{resource}`），强制 `RequireBearerOnly()` 拒收 Cookie、强制逻辑权限码 `admin.secrets.read`、强制 `SECRET_RESOURCE_BINDINGS` 显式白名单与持久审计。

### ADR-03（D2）：无状态 BCP-47 语言协商与全站固定保底英文（`en`）
- **背景**：历史代码在 HTTP 层硬编码简体中文，邮件模块使用大小写敏感且含错误映射的私有语言表。
- **决策**：由 `platform/webpolicy` 统一执行无状态 BCP-47 协商（`?locale=` → `Accept-Language` → 保底 `en`，HTTP 请求路径绝不查库读用户设置）；以各叶 `internal/locales/en.json` 作为键集与占位符基准真相源，由 `i18n_guard_test.go` 静态强校验多语种完备性。

### ADR-04（D3）：单枚不透明会话 Cookie + Argon2id + 五段正序鉴权管线
- **背景**：旧版下发 5 枚明文/令牌混合 Cookie、接受前端 SHA-256 预哈希并截断 72 字节 bcrypt，且守卫先用未验证 Cookie 查原始 URL 路径权限再解码最后验令牌。
- **决策**：收敛为 1 枚 `HttpOnly` 的 `dokidoki_session` Cookie（服务端 `user_sessions` 存令牌哈希）+ 可选 `Bearer` 通道；密码升级为服务端 Argon2id；鉴权管线严格固定为“认证（401）→ Cookie 写 CSRF（403）→ 逻辑权限码 RBAC（403）→ 解码校验（400/422）→ 业务用例”。

### ADR-05（D4）：内外业务主键彻底解耦（UUIDv7 内部外键 + `int64` 公开短号）
- **背景**：旧版混用 24 位 nanoid、UUIDv4、MongoDB `_id` 与浮点 `uid`/`kvid`，且视频草稿提前占号、硬编码梗号跳过列表。
- **决策**：全站内部稳定主键与跨叶存储外键统一绑定小写 **UUIDv7**（`accountId`、`videoUuid` 等）；公开社区短号保留正整数 `int64`（`uid`、`videoId`、`tagId`、`favoriteId`），视频在过审发布时经策略化 O(1) 跳跃发号器分配 `videoId`（配 `{videoId: {$gt: 0}}` 部分唯一索引）并支持无状态 `DK1` 可逆短码。

### ADR-06（D5）：极简成功信封与强制双轨错误信封
- **背景**：旧版无论成功或业务报错一律返回 HTTP 200 `{success: bool, message: string}`，客户端被迫靠脆弱文本或混合布尔字段判断结果。
- **决策**：彻底采用标准 HTTP 状态码；成功响应统一为极简 `{"data": ..., "meta"?: ...}`（默认不写冗余成功提示，按需使用 `meta.notice`）；错误响应 100% 强制返回双轨 `{"error": {"code", "message", "params"?, "details"?, "requestId"}}`。

### ADR-07：阶段一社区业务闭环与单机高并发底座
- 完整架构决策、备选方案与权衡边界见独立归档：[2026-12-06-phase1-closed-loop-and-hot-concurrency.md](adr/2026-12-06-phase1-closed-loop-and-hot-concurrency.md)。

### ADR-08：万能更新源 Schema v2、角色中立多目标驱动、白名单脚本钩子与统一生命周期回执
- 完整架构决策、备选方案与权衡边界见独立归档：[2026-12-14-universal-schema-script-hooks-and-lifecycle-receipts.md](adr/2026-12-14-universal-schema-script-hooks-and-lifecycle-receipts.md)。

### ADR-09：异步任务队列、独立媒体处理进程与多体裁社区内容/互动底座
- 完整架构决策、备选方案与权衡边界见独立归档：[2026-12-06-media-worker-jobs-and-polymorphic-community-foundations.md](adr/2026-12-06-media-worker-jobs-and-polymorphic-community-foundations.md)。

### ADR-10：动态控制台配置、独立实时网关与多副本扩容、全栈社区互动治理与开放平台底座
- 完整架构决策、备选方案与权衡边界见独立归档：[2026-12-07-realtime-scaling-growth-governance-and-openplatform.md](adr/2026-12-07-realtime-scaling-growth-governance-and-openplatform.md)。

### ADR-11：多库存储拓扑与无状态集群动态配置控制面
- 完整架构决策、备选方案与权衡边界见独立归档：[2026-12-07-multi-store-topology-and-dynamic-control-plane.md](adr/2026-12-07-multi-store-topology-and-dynamic-control-plane.md)。

### ADR-12：通行密钥、多元视觉与知识共创、跨体裁标签与商业化生态底座
- 完整架构决策、备选方案与权衡边界见独立归档：[2026-12-08-passkeys-visualworks-knowledge-tags-and-commerce.md](adr/2026-12-08-passkeys-visualworks-knowledge-tags-and-commerce.md)。

### ADR-13：零配置启动、动态基础设施控制面与引擎无关多存储架构
- 完整架构决策、备选方案与权衡边界见独立归档：[2026-12-08-stalwart-zero-config-dynamic-datastore.md](adr/2026-12-08-stalwart-zero-config-dynamic-datastore.md)。

### ADR-14：自治存储池、远端控制库引导信标、混合列投影、动态配额与数据生命周期治理
- 完整架构决策、备选方案与权衡边界见独立归档：[2026-12-14-autonomous-storage-pool-and-data-governance.md](adr/2026-12-14-autonomous-storage-pool-and-data-governance.md)。

---

[← 文档中心](../README.md) · [下一篇：历史包袱清退对照台账 →](legacy-retirement-ledger.md)
