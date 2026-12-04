# 生产清单逐单元索引

[总览](README.md) · [数据库契约与源码](01-system-contracts.md) · [业务叶底账](03-domain-ledger.md) · [端口替换设计](04-database-design.md) · [六选集](05-catalog-architecture.md)

本页是 `b5b21ea` 的静态接线账。按四象限真实叶深度枚举 `extension.json`，读取每个 unit 的 `requires/provides/contributes/accepts`；以产品名前缀命中的**声明边**为单位，重复选入多个发行只算一次。43 份 format 2 清单、156 个不同单元中，有 83 个单元直接声明下表的边。除此之外，顶层/单元 ID、配置声明与跨叶词汇还须看[五个集成及平台](02-integrations-platform.md)和[部署字段清册](07-process-config.md)。`domains.blocking.mongo-list` 和 `domains.feedmongo.read` 同时有 ID 与边两类问题。

| 类型 | 键 | 提供或接收声明数 | 需用或贡献声明数 | 裁决及收益与代价 |
|---|---|---:|---:|---|
| 能力 | `mongo.database` | 1 | 50 | 重新设计。按本表每个消费者真实取用的记录或投影建立窄端，物理句柄只在连接宿主及各叶最内层仓储可见。代价是注册与接收双方必须同批迁移。 |
| 能力 | `mongo.adapters` | 1 | 26 | 重新设计。集合、索引、聚合和方言方法退回已有实现，共享同一实现内的助手；逐个解除输入。换一个通用名字仍会暴露原生类型。 |
| 能力 | `mongo.maintenance-reader` | 1 | 16 | 重新设计。交付选中 owner 的检查结果或保留报告，保住只读权限与原查询，需按报告形状逐项对照。 |
| 能力 | `mongo.repair-step` | 1 | 3 | 重新设计。三份有限修复动作与版本/继续位置归各 owner；原实现执行既有修复与记账事务。代价是校验每个动作的幂等、恢复和授权。 |
| 槽 | `mongo.setup` | 1 | 12 | 重新设计。保留 12 项的执行 ID、先后次序与失败边界，候选库只在实现内可见。逐个用确定的初始化动作取代带原生参数的闭包。 |

表中“原有业务出口”用于找到应保留的消费行为，例如 `feed.content-page`、`audit.sink`、维护动作与认证事务；这一列不是用来填充新共用数据库接口的方法表。S、D、M、O、W 依次为 serverfull、datamaintain、maildeliveryops、videoindexops、videoindexworker；minimal 未选这些单元。“需/供”后为 v2 的 `to/from`，“投/收”后为绑定目标。点击每个单元可复核签名、版本、其他必选和可选依赖。每行原生边沿用上表对应裁决；同一单元的多个角色分别裁决。

## 系统存储与维护

| 基线单元 | 注册符号 | 原生声明边与具名字段 | 原有非原生出口或槽 | 入选 |
|---|---|---|---|---|
| [`system.auditstore.sink`](../../../backend/extensions/system/auditstore/extension.json#L8) | `BindClock` | 需 `mongo.database` in.Database | `audit.sink` | S |
| [`system.mongo.maintenance-reader`](../../../backend/extensions/system/mongo/extension.json#L8) | `BindMaintenanceReader` | 需 `mongo.database` db<br>供 `mongo.maintenance-reader` reader | — | D |
| [`system.mongo.pool`](../../../backend/extensions/system/mongo/extension.json#L26) | `RegisterPool` | 供 `mongo.database` result.Database<br>收 `mongo.setup` in.Setups | `transaction.within` | S D M O W |
| [`system.mongo.readiness`](../../../backend/extensions/system/mongo/extension.json#L78) | `RegisterWriteReadiness` | 需 `mongo.database` database | `storage.write-readiness` | S |
| [`system.mongo.adapters`](../../../backend/extensions/system/mongo/extension.json#L96) | `RegisterAdapters` | 供 `mongo.adapters` adapters | — | S W |
| [`system.mongomaintenance.repair-step`](../../../backend/extensions/system/mongomaintenance/extension.json#L12) | `BindRepairStep` | 需 `mongo.database` in.Database<br>供 `mongo.repair-step` result.Builder | `maintenance.repair-runner` | D |

## 业务单元

| 基线单元 | 注册符号 | 原生声明边与具名字段 | 原有非原生出口或槽 | 入选 |
|---|---|---|---|---|
| [`domains.blocking.setup`](../../../backend/extensions/domains/community/blocking/extension.json#L12) | `RegisterSetup` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (block) | — | S |
| [`domains.blocking.index-inspections`](../../../backend/extensions/domains/community/blocking/extension.json#L78) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.blocking.mutations`](../../../backend/extensions/domains/community/blocking/extension.json#L99) | `BindMutations` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `blocking.mutations` | S |
| [`domains.blocking.mongo-list`](../../../backend/extensions/domains/community/blocking/extension.json#L187) | `BindMongoList` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `blocking.list-page` | S |
| [`domains.blocking.content-policy`](../../../backend/extensions/domains/community/blocking/extension.json#L217) | `BindContentPolicy` | 需 `mongo.database` in.Database | `blocking.content-policy` | S |
| [`domains.blocking.relations`](../../../backend/extensions/domains/community/blocking/extension.json#L247) | `BindRelations` | 需 `mongo.database` in.Database | `blocking.relations` | S |
| [`domains.feedgroups.authors`](../../../backend/extensions/domains/community/feedgroups/extension.json#L12) | `BindAuthors` | 需 `mongo.database` db | `feedgroups.authors` | S |
| [`domains.feedgroups.repository`](../../../backend/extensions/domains/community/feedgroups/extension.json#L110) | `BindRepository` | 需 `mongo.database` in.Database | `feedgroups.repository` | S |
| [`domains.feedgroups.asset-uses`](../../../backend/extensions/domains/community/feedgroups/extension.json#L150) | `BindAssetInspection` | 需 `mongo.database` db | `assets.uses-feedgroups` | D |
| [`domains.feedmongo.read`](../../../backend/extensions/domains/community/feedmongo/extension.json#L12) | `Bind` | 需 `mongo.database` in.Database | `feed.content-page` | S |
| [`domains.relationships.read`](../../../backend/extensions/domains/community/relationships/extension.json#L12) | `BindRead` | 需 `mongo.database` db | `relationships.following`、`relationships.feed-authors` | S |
| [`domains.relationships.changes`](../../../backend/extensions/domains/community/relationships/extension.json#L35) | `BindChanges` | 需 `mongo.database` in.Database | `relationships.changes` | S |
| [`domains.relationships.pages`](../../../backend/extensions/domains/community/relationships/extension.json#L119) | `BindPages` | 需 `mongo.database` in.Database | `relationships.pages` | S |
| [`domains.accounts.retention`](../../../backend/extensions/domains/identity/accounts/extension.json#L12) | `RegisterRetention` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.retention` | D |
| [`domains.accounts.setup`](../../../backend/extensions/domains/identity/accounts/extension.json#L74) | `RegisterSetups` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (accounts) | — | S |
| [`domains.accounts.subject`](../../../backend/extensions/domains/identity/accounts/extension.json#L95) | `BindSubject` | 需 `mongo.database` db | `accounts.subject` | S |
| [`domains.accounts.store`](../../../backend/extensions/domains/identity/accounts/extension.json#L113) | `BindStore` | 需 `mongo.database` in.Database | `accounts.credentials`、`account.factor`、`accounts.bootstrap`、`accounts.roles`、`accounts.session-lock`、`accounts.issuer` | S |
| [`domains.accounts.index-inspections`](../../../backend/extensions/domains/identity/accounts/extension.json#L322) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.accounts.repair`](../../../backend/extensions/domains/identity/accounts/extension.json#L343) | `RegisterRepair` | 需 `mongo.repair-step` in.Native | `maintenance.repair` | D |
| [`domains.invitations.setup`](../../../backend/extensions/domains/identity/invitations/extension.json#L12) | `RegisterSetups` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (invitations) | — | S |
| [`domains.invitations.claim`](../../../backend/extensions/domains/identity/invitations/extension.json#L33) | `BindClaim` | 需 `mongo.database` db | `invitations.claim` | S |
| [`domains.invitations.repository`](../../../backend/extensions/domains/identity/invitations/extension.json#L51) | `BindRepository` | 需 `mongo.database` in.Database | `invitations.repository` | S |
| [`domains.invitations.index-inspections`](../../../backend/extensions/domains/identity/invitations/extension.json#L144) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.profiles.setup`](../../../backend/extensions/domains/identity/profiles/extension.json#L12) | `RegisterSetups` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (profiles) | — | S |
| [`domains.profiles.seed`](../../../backend/extensions/domains/identity/profiles/extension.json#L33) | `RegisterSeed` | 需 `mongo.database` database | `profiles.seed` | S |
| [`domains.profiles.names`](../../../backend/extensions/domains/identity/profiles/extension.json#L51) | `RegisterNames` | 需 `mongo.database` database | `profiles.names` | S |
| [`domains.profiles.relationship-privacy`](../../../backend/extensions/domains/identity/profiles/extension.json#L69) | `RegisterRelationshipPrivacy` | 需 `mongo.database` database | `profiles.relationship-privacy` | S |
| [`domains.profiles.index-inspections`](../../../backend/extensions/domains/identity/profiles/extension.json#L175) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.profiles.composite`](../../../backend/extensions/domains/identity/profiles/extension.json#L196) | `BindComposite` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `profiles.composite-views` | S |
| [`domains.profiles.operations`](../../../backend/extensions/domains/identity/profiles/extension.json#L219) | `BindOperations` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `profiles.operations` | S |
| [`domains.profiles.public`](../../../backend/extensions/domains/identity/profiles/extension.json#L272) | `BindPublic` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `profiles.comment-sender`、`profiles.uploader-check` | S |
| [`domains.profiles.asset-uses`](../../../backend/extensions/domains/identity/profiles/extension.json#L353) | `BindAssetInspection` | 需 `mongo.database` db | `assets.uses-profiles` | D |
| [`domains.rbac.setup`](../../../backend/extensions/domains/identity/rbac/extension.json#L12) | `RegisterSetup` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (rbac) | — | S |
| [`domains.rbac.effective-paths`](../../../backend/extensions/domains/identity/rbac/extension.json#L33) | `OpenPath` | 需 `mongo.database` in.Database | `rbac.effective-paths` | S |
| [`domains.rbac.repository`](../../../backend/extensions/domains/identity/rbac/extension.json#L69) | `BindRepository` | 需 `mongo.database` in.Database | `rbac.repository` | S |
| [`domains.rbac.index-inspections`](../../../backend/extensions/domains/identity/rbac/extension.json#L174) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.verification.retention`](../../../backend/extensions/domains/identity/verification/extension.json#L14) | `RegisterRetention` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.retention` | D |
| [`domains.verification.setup`](../../../backend/extensions/domains/identity/verification/extension.json#L266) | `RegisterSetup` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (factors) | — | S |
| [`domains.verification.index-inspections`](../../../backend/extensions/domains/identity/verification/extension.json#L287) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.verification.delivery-statements`](../../../backend/extensions/domains/identity/verification/extension.json#L308) | `BindReceiptReview` | 需 `mongo.database` db | `verification.delivery-statements` | M |
| [`domains.verification.factor-storage`](../../../backend/extensions/domains/identity/verification/extension.json#L354) | `BindFactorStorage` | 需 `mongo.database` in.Database | `verification.factor-storage` | S |
| [`domains.verification.committed-delivery`](../../../backend/extensions/domains/identity/verification/extension.json#L382) | `BindDeliveryStore` | 需 `mongo.database` in.Database | `verification.committed-delivery` | S |
| [`domains.assets.store`](../../../backend/extensions/domains/library/assets/extension.json#L12) | `BindStore` | 需 `mongo.database` db | `assets.journal`、`assets.references` | S |
| [`domains.assets.inventory`](../../../backend/extensions/domains/library/assets/extension.json#L58) | `RegisterReport` | 需 `mongo.database` in.Pool | `maintenance.retention` | D |
| [`domains.favorites.setup`](../../../backend/extensions/domains/library/favorites/extension.json#L12) | `RegisterSetups` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (favorites) | — | S |
| [`domains.favorites.index-inspections`](../../../backend/extensions/domains/library/favorites/extension.json#L91) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.favorites.repository`](../../../backend/extensions/domains/library/favorites/extension.json#L112) | `BindRepository` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `favorites.repository` | S |
| [`domains.history.setup`](../../../backend/extensions/domains/library/history/extension.json#L12) | `RegisterSetups` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (history) | — | S |
| [`domains.history.watch`](../../../backend/extensions/domains/library/history/extension.json#L33) | `BindWatch` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `history.watch`、`history.merge` | S |
| [`domains.history.index-inspections`](../../../backend/extensions/domains/library/history/extension.json#L130) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.history.filter`](../../../backend/extensions/domains/library/history/extension.json#L151) | `BindFilter` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `history.search` | S |
| [`domains.comments.retention`](../../../backend/extensions/domains/video/comments/extension.json#L12) | `RegisterRetention` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.retention` | D |
| [`domains.comments.read`](../../../backend/extensions/domains/video/comments/extension.json#L33) | `BindPage` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `comments.list` | S |
| [`domains.comments.setup`](../../../backend/extensions/domains/video/comments/extension.json#L68) | `RegisterSetup` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (video-comment) | — | S |
| [`domains.comments.index-inspections`](../../../backend/extensions/domains/video/comments/extension.json#L164) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.comments.repair`](../../../backend/extensions/domains/video/comments/extension.json#L185) | `RegisterRepair` | 需 `mongo.repair-step` in.Native | `maintenance.repair` | D |
| [`domains.comments.write-store`](../../../backend/extensions/domains/video/comments/extension.json#L206) | `BindStore` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `comments.write-store` | S |
| [`domains.danmaku.read`](../../../backend/extensions/domains/video/danmaku/extension.json#L12) | `BindPage` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `danmaku.list` | S |
| [`domains.danmaku.write-store`](../../../backend/extensions/domains/video/danmaku/extension.json#L102) | `BindStore` | 需 `mongo.database` in.Database | `danmaku.write-store` | S |
| [`domains.tags.setup`](../../../backend/extensions/domains/video/tags/extension.json#L23) | `RegisterSetup` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (video-tag) | — | S |
| [`domains.tags.index-inspections`](../../../backend/extensions/domains/video/tags/extension.json#L87) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.tags.repository`](../../../backend/extensions/domains/video/tags/extension.json#L108) | `BindRepository` | 需 `mongo.database` in.Database | `tags.repository` | S |
| [`domains.videos.retention`](../../../backend/extensions/domains/video/videos/extension.json#L12) | `RegisterRetention` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.retention` | D |
| [`domains.videos.setup`](../../../backend/extensions/domains/video/videos/extension.json#L33) | `RegisterSetup` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (video-management) | — | S |
| [`domains.videos.subject`](../../../backend/extensions/domains/video/videos/extension.json#L54) | `RegisterSubject` | 需 `mongo.database` database | `videos.posting-author` | S |
| [`domains.videos.read`](../../../backend/extensions/domains/video/videos/extension.json#L72) | `RegisterRead` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `videos.card-views` | S |
| [`domains.videos.index-inspections`](../../../backend/extensions/domains/video/videos/extension.json#L336) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.videos.repair`](../../../backend/extensions/domains/video/videos/extension.json#L357) | `RegisterRepair` | 需 `mongo.repair-step` in.Native | `maintenance.repair` | D |
| [`domains.videos.index-intents`](../../../backend/extensions/domains/video/videos/extension.json#L378) | `RegisterIndexIntents` | 需 `mongo.database` in.Database | `videos.index-intents`、`videos.index-preparation`、`videos.index-claims`、`videos.index-operator`、`videos.index-enrollment` | S O W |
| [`domains.videos.publication`](../../../backend/extensions/domains/video/videos/extension.json#L509) | `BindWriter` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `videos.publication` | S |
| [`domains.videos.index-restorer`](../../../backend/extensions/domains/video/videos/extension.json#L559) | `BindRestorer` | 需 `mongo.database` in.Database<br>需 `mongo.adapters` in.Documents | `videos.index-restorer` | W |
| [`domains.videos.index-inventory`](../../../backend/extensions/domains/video/videos/extension.json#L592) | `BindInventory` | 需 `mongo.database` in.Database | `videos.index-inventory` | O W |
| [`domains.videos.asset-uses`](../../../backend/extensions/domains/video/videos/extension.json#L615) | `BindAssetInspection` | 需 `mongo.database` db | `assets.uses-videos` | D |
| [`domains.votes.setup`](../../../backend/extensions/domains/video/votes/extension.json#L30) | `RegisterSetup` | 需 `mongo.adapters` in.Indexes<br>投 `mongo.setup` in.Setups (video-vote) | — | S |
| [`domains.votes.index-inspections`](../../../backend/extensions/domains/video/votes/extension.json#L90) | `RegisterIndexInspections` | 需 `mongo.maintenance-reader` in.Reader | `maintenance.inspect` | D |
| [`domains.votes.read-store`](../../../backend/extensions/domains/video/votes/extension.json#L111) | `BindVoteReader` | 需 `mongo.database` in.Database | `votes.read-store` | S |
| [`domains.votes.write-store`](../../../backend/extensions/domains/video/votes/extension.json#L134) | `BindVoteWriter` | 需 `mongo.database` in.Database | `votes.write-store` | S |

生产集成和平台均无以上五个原生键的声明边。可对照域、平台、集成、系统的[声明方向检查](../../../backend/tests/arch/quadrant_graph_test.go)；它能验证方向，还需增加[语义红线](05-catalog-architecture.md)才能约束拼写和实际类型。
