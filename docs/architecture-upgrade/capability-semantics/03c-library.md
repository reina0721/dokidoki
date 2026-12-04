# 个人库与资产域的逐叶声明与物理文件

[专题索引](README.md) · [五域裁决与统计](03-domain-ledger.md) · [数据库设计](04-database-design.md) · [全局绑定账](09-binding-ledger.md)

同册分域：[社区](03a-community.md) · [身份](03b-identity.md) · [个人库与资产](03c-library.md) · [站点](03d-site.md) · [视频](03e-video.md)

基线 `b5b21ea`，此域有 3 份生产叶清单、15 个具名单元。本页的直接 Mongo 导入清点覆盖 40 个生产 Go 文件，命中 14 个，排除测试及 testdata。S、D、W、I、M、∅ 代表 serverfull、datamaintain、videoindexworker、videoindexops、maildeliveryops、minimal。具名输入、输出及贡献点取自现有清单，迁移后的边界与兼容条件见[五域裁决](03-domain-ledger.md)。

### library/assets

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.assets.store](../../../backend/extensions/domains/library/assets/extension.json#L12) | [BindStore](../../../backend/extensions/domains/library/assets/store.go#L19) · `mongo.database@1` → db | `assets.journal@1` ← out.Journal；`assets.references@1` ← out.References |
| S [domains.assets.avatars](../../../backend/extensions/domains/library/assets/extension.json#L35) | [BindAvatar](../../../backend/extensions/domains/library/assets/extension.go#L20) · `images.planned@1` → in.Adapter、`assets.journal@1` → in.Journal | `assets.avatar@1` ← avatar |
| D [domains.assets.inventory](../../../backend/extensions/domains/library/assets/extension.json#L58) | [RegisterReport](../../../backend/extensions/domains/library/assets/store.go#L30) · `mongo.database@1` → in.Pool、`assets.uses-profiles@1` → in.Profiles、`assets.uses-feedgroups@1` → in.Groups、`assets.uses-videos@1` → in.Videos | 贡献 `maintenance.retention@1` in.Reports（assets） |
| S [domains.assets.covers](../../../backend/extensions/domains/library/assets/extension.json#L94) | [BindCovers](../../../backend/extensions/domains/library/assets/extension.go#L33) · `images.planned@1` → in.Adapter、`assets.journal@1` → in.Journal | `assets.group-cover@1` ← out.Group；`assets.video-cover@1` ← out.Video |
| S [domains.assets.streams](../../../backend/extensions/domains/library/assets/extension.json#L122) | [BindStreams](../../../backend/extensions/domains/library/assets/extension.go#L48) · `media.resumable-upload@1` → in.Adapter、`assets.journal@1` → in.Journal、`time.clock@1` → in.Clock（可选）、`random.bytes@1` → in.Random（可选） | `assets.video-stream@1` ← stream |

**直接导入驱动的路径（2）**。[internal/mongo/journal.go](../../../backend/extensions/domains/library/assets/internal/mongo/journal.go#L23)、[internal/mongo/report.go](../../../backend/extensions/domains/library/assets/internal/mongo/report.go#L15)。

**受构建表达式控制的路径**。[store.go](../../../backend/extensions/domains/library/assets/store.go#L1)。构建时移除这些路径可能掩盖默认构建图的依赖，应在普通配置另验。

### library/favorites

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.favorites.setup](../../../backend/extensions/domains/library/favorites/extension.json#L12) | [RegisterSetups](../../../backend/extensions/domains/library/favorites/mongo.go#L36) · `mongo.adapters@1` → in.Indexes | 贡献 `mongo.setup@1` in.Setups（favorites） |
| S [domains.favorites.http](../../../backend/extensions/domains/library/favorites/extension.json#L33) | [RegisterStoreHTTP](../../../backend/extensions/domains/library/favorites/extension.go#L24) · `favorites.repository@1` → in.Store、`accounts.subject@1` → in.Accounts、`sessionguard.cookies@1` → in.Cookies、`webpolicy.json@1` → in.JSON、`admission.policy@1` → in.Admission（可选）、`time.clock@1` → in.Clock（可选）、`webpolicy.complete-list@1` → in.Lists（可选） | 贡献 `transport.http.routes@1` in.Routes（POST /favorites/create、GET /favorites） |
| D [domains.favorites.index-inspections](../../../backend/extensions/domains/library/favorites/extension.json#L91) | [RegisterIndexInspections](../../../backend/extensions/domains/library/favorites/index_maintenance.go#L15) · `mongo.maintenance-reader@1` → in.Reader | 贡献 `maintenance.inspect@1` in.Out（favorites） |
| S [domains.favorites.repository](../../../backend/extensions/domains/library/favorites/extension.json#L112) | [BindRepository](../../../backend/extensions/domains/library/favorites/mongo.go#L51) · `mongo.database@1` → in.Database、`mongo.adapters@1` → in.Documents、`transaction.within@1` → in.Transactions | `favorites.repository@1` ← result |

**直接导入驱动的路径（6）**。[internal/mongo/maintenance/inspect.go](../../../backend/extensions/domains/library/favorites/internal/mongo/maintenance/inspect.go#L20)、[internal/store/folders.go](../../../backend/extensions/domains/library/favorites/internal/store/folders.go#L23)、[internal/store/indexes.go](../../../backend/extensions/domains/library/favorites/internal/store/indexes.go#L12)、[internal/store/projection.go](../../../backend/extensions/domains/library/favorites/internal/store/projection.go#L10)、[internal/store/sequence.go](../../../backend/extensions/domains/library/favorites/internal/store/sequence.go#L10)、[mongo.go](../../../backend/extensions/domains/library/favorites/mongo.go#L36)。

**受构建表达式控制的路径**。[index_maintenance.go](../../../backend/extensions/domains/library/favorites/index_maintenance.go#L1)、[mongo.go](../../../backend/extensions/domains/library/favorites/mongo.go#L1)。构建时移除这些路径可能掩盖默认构建图的依赖，应在普通配置另验。

**本叶清单未选作注册入口的根包装**。[RegisterHTTP](../../../backend/extensions/domains/library/favorites/mongo.go#L41)、[BindPolicyHTTP](../../../backend/extensions/domains/library/favorites/mongo.go#L45)。仅此一条不能证明无其他嵌入调用；用正常选集、仓内调用和兼容测试分别判断删除或迁移。

### library/history

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.history.setup](../../../backend/extensions/domains/library/history/extension.json#L12) | [RegisterSetups](../../../backend/extensions/domains/library/history/mongo.go#L70) · `mongo.adapters@1` → in.Indexes | 贡献 `mongo.setup@1` in.Setups（history） |
| S [domains.history.watch](../../../backend/extensions/domains/library/history/extension.json#L33) | [BindWatch](../../../backend/extensions/domains/library/history/mongo.go#L52) · `mongo.database@1` → in.Database、`mongo.adapters@1` → in.Documents、`telemetry.observe@1` → in.Observer（可选） | `history.watch@1` ← result.Watch；`history.merge@1` ← result.Merges |
| S [domains.history.http](../../../backend/extensions/domains/library/history/extension.json#L75) | [RegisterMerge](../../../backend/extensions/domains/library/history/extension.go#L28) · `history.merge@1` → in.Merges、`accounts.subject@1` → in.Accounts、`validation.dto@1` → in.Validation、`sessionguard.cookies@1` → in.Cookies、`webpolicy.json@1` → in.JSON、`admission.policy@1` → in.Admission（可选）、`time.clock@1` → in.Clock（可选） | 贡献 `transport.http.routes@1` in.Routes（POST /history/merge） |
| D [domains.history.index-inspections](../../../backend/extensions/domains/library/history/extension.json#L130) | [RegisterIndexInspections](../../../backend/extensions/domains/library/history/index_maintenance.go#L15) · `mongo.maintenance-reader@1` → in.Reader | 贡献 `maintenance.inspect@1` in.Out（history） |
| S [domains.history.filter](../../../backend/extensions/domains/library/history/extension.json#L151) | [BindFilter](../../../backend/extensions/domains/library/history/mongo.go#L80) · `mongo.database@1` → in.Database、`mongo.adapters@1` → in.Documents、`telemetry.observe@1` → in.Observer（可选） | `history.search@1` ← query |
| S [domains.history.filter-http](../../../backend/extensions/domains/library/history/extension.json#L181) | [RegisterFilter](../../../backend/extensions/domains/library/history/extension.go#L42) · `history.search@1` → in.Query、`accounts.subject@1` → in.Accounts、`sessionguard.cookies@1` → in.Cookies、`webpolicy.json@1` → in.JSON、`webpolicy.complete-list@1` → in.Lists（可选） | 贡献 `transport.http.routes@1` in.Routes（GET /history/filter） |

**直接导入驱动的路径（6）**。[internal/mongo/maintenance/inspect.go](../../../backend/extensions/domains/library/history/internal/mongo/maintenance/inspect.go#L20)、[internal/store/filter.go](../../../backend/extensions/domains/library/history/internal/store/filter.go#L25)、[internal/store/upsert.go](../../../backend/extensions/domains/library/history/internal/store/upsert.go#L26)、[internal/store/watch.go](../../../backend/extensions/domains/library/history/internal/store/watch.go#L18)、[internal/store/watch_indexes.go](../../../backend/extensions/domains/library/history/internal/store/watch_indexes.go#L12)、[mongo.go](../../../backend/extensions/domains/library/history/mongo.go#L35)。

**受构建表达式控制的路径**。[index_maintenance.go](../../../backend/extensions/domains/library/history/index_maintenance.go#L1)、[mongo.go](../../../backend/extensions/domains/library/history/mongo.go#L1)。构建时移除这些路径可能掩盖默认构建图的依赖，应在普通配置另验。

**本叶清单未选作注册入口的根包装**。[RegisterWatch](../../../backend/extensions/domains/library/history/mongo.go#L35)、[RegisterHTTP](../../../backend/extensions/domains/library/history/mongo.go#L85)、[BindHTTP](../../../backend/extensions/domains/library/history/mongo.go#L89)、[BindPolicyHTTP](../../../backend/extensions/domains/library/history/mongo.go#L93)。仅此一条不能证明无其他嵌入调用；用正常选集、仓内调用和兼容测试分别判断删除或迁移。
