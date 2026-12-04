# 社区域的逐叶声明与物理文件

[专题索引](README.md) · [五域裁决与统计](03-domain-ledger.md) · [数据库设计](04-database-design.md) · [全局绑定账](09-binding-ledger.md)

同册分域：[社区](03a-community.md) · [身份](03b-identity.md) · [个人库与资产](03c-library.md) · [站点](03d-site.md) · [视频](03e-video.md)

基线 `b5b21ea`，此域有 5 份生产叶清单、19 个具名单元。本页的直接 Mongo 导入清点覆盖 72 个生产 Go 文件，命中 20 个，排除测试及 testdata。S、D、W、I、M、∅ 代表 serverfull、datamaintain、videoindexworker、videoindexops、maildeliveryops、minimal。具名输入、输出及贡献点取自现有清单，迁移后的边界与兼容条件见[五域裁决](03-domain-ledger.md)。

### community/blocking

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.blocking.setup](../../../backend/extensions/domains/community/blocking/extension.json#L12) | [RegisterSetup](../../../backend/extensions/domains/community/blocking/extension.go#L48) · `mongo.adapters@1` → in.Indexes | 贡献 `mongo.setup@1` in.Setups（block） |
| S [domains.blocking.http](../../../backend/extensions/domains/community/blocking/extension.json#L33) | [RegisterActions](../../../backend/extensions/domains/community/blocking/register.go#L22) · `patterncheck.classifier@1` → in.Patterns、`sessionguard.cookies@1` → in.Cookies、`webpolicy.json@1` → in.JSON、`blocking.mutations@1` → in.Mutations | 贡献 `transport.http.routes@1` in.Routes（10 项） |
| D [domains.blocking.index-inspections](../../../backend/extensions/domains/community/blocking/extension.json#L78) | [RegisterIndexInspections](../../../backend/extensions/domains/community/blocking/index_maintenance.go#L15) · `mongo.maintenance-reader@1` → in.Reader | 贡献 `maintenance.inspect@1` in.Out（blocking） |
| S [domains.blocking.mutations](../../../backend/extensions/domains/community/blocking/extension.json#L99) | [BindMutations](../../../backend/extensions/domains/community/blocking/native_register.go#L25) · `mongo.database@1` → in.Database、`transaction.within@1` → in.Transactions、`accounts.subject@1` → in.Accounts、`accounts.session-lock@1` → in.SessionLock、`mongo.adapters@1` → in.Documents、`admission.policy@1` → in.Admission（可选）、`time.clock@1` → in.Clock（可选） | `blocking.mutations@1` ← result |
| S [domains.blocking.list-http](../../../backend/extensions/domains/community/blocking/extension.json#L151) | [RegisterListHTTP](../../../backend/extensions/domains/community/blocking/register.go#L34) · `accounts.subject@1` → in.Accounts、`sessionguard.cookies@1` → in.Cookies、`webpolicy.json@1` → in.JSON、`blocking.list-page@1` → in.Lists | 贡献 `transport.http.routes@1` in.Routes（GET /block/list） |
| S [domains.blocking.mongo-list](../../../backend/extensions/domains/community/blocking/extension.json#L187) | [BindMongoList](../../../backend/extensions/domains/community/blocking/native_register.go#L35) · `mongo.database@1` → in.Database、`mongo.adapters@1` → in.Documents、`telemetry.observe@1` → in.Observer（可选） | `blocking.list-page@1` ← reader |
| S [domains.blocking.content-policy](../../../backend/extensions/domains/community/blocking/extension.json#L217) | [BindContentPolicy](../../../backend/extensions/domains/community/blocking/native_register.go#L40) · `mongo.database@1` → in.Database、`accounts.subject@1` → in.Accounts、`telemetry.observe@1` → in.Observer（可选） | `blocking.content-policy@1` ← policy |
| S [domains.blocking.relations](../../../backend/extensions/domains/community/blocking/extension.json#L247) | [BindRelations](../../../backend/extensions/domains/community/blocking/native_register.go#L46) · `mongo.database@1` → in.Database | `blocking.relations@1` ← result |

**直接导入驱动的路径（10）**。[extension.go](../../../backend/extensions/domains/community/blocking/extension.go#L48)、[internal/mongo/maintenance/inspect.go](../../../backend/extensions/domains/community/blocking/internal/mongo/maintenance/inspect.go#L20)、[internal/store/archive.go](../../../backend/extensions/domains/community/blocking/internal/store/archive.go#L14)、[internal/store/indexes.go](../../../backend/extensions/domains/community/blocking/internal/store/indexes.go#L13)、[internal/store/list.go](../../../backend/extensions/domains/community/blocking/internal/store/list.go#L16)、[internal/store/relations.go](../../../backend/extensions/domains/community/blocking/internal/store/relations.go#L14)、[internal/store/target.go](../../../backend/extensions/domains/community/blocking/internal/store/target.go#L44)、[internal/store/visibility/rules.go](../../../backend/extensions/domains/community/blocking/internal/store/visibility/rules.go#L23)、[internal/store/visibility/viewer.go](../../../backend/extensions/domains/community/blocking/internal/store/visibility/viewer.go#L35)、[internal/store/write.go](../../../backend/extensions/domains/community/blocking/internal/store/write.go#L15)。

**受构建表达式控制的路径**。[extension.go](../../../backend/extensions/domains/community/blocking/extension.go#L1)、[index_maintenance.go](../../../backend/extensions/domains/community/blocking/index_maintenance.go#L1)、[native_register.go](../../../backend/extensions/domains/community/blocking/native_register.go#L1)。构建时移除这些路径可能掩盖默认构建图的依赖，应在普通配置另验。

**本叶清单未选作注册入口的根包装**。[RegisterHTTP](../../../backend/extensions/domains/community/blocking/extension.go#L74)、[BindHTTP](../../../backend/extensions/domains/community/blocking/extension.go#L78)。仅此一条不能证明无其他嵌入调用；用正常选集、仓内调用和兼容测试分别判断删除或迁移。

### community/feed

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.feed.http](../../../backend/extensions/domains/community/feed/extension.json#L12) | [RegisterHTTP](../../../backend/extensions/domains/community/feed/extension.go#L19) · `feedgroups.authors@1` → in.Groups、`relationships.feed-authors@1` → in.Following、`accounts.subject@1` → in.Identity、`sessionguard.cookies@1` → in.Cookies、`webpolicy.json@1` → in.JSON、`feed.content-page@1` → in.Pages | 贡献 `transport.http.routes@1` in.Routes（GET /feed/getFeedContent） |

该叶生产 Go 文件无 Mongo 驱动直接导入。第一张表列出其仍需保护的外部契约。

### community/feedgroups

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.feedgroups.authors](../../../backend/extensions/domains/community/feedgroups/extension.json#L12) | [BindAuthors](../../../backend/extensions/domains/community/feedgroups/mongo.go#L59) · `mongo.database@1` → db | `feedgroups.authors@1` ← result |
| S [domains.feedgroups.http](../../../backend/extensions/domains/community/feedgroups/extension.json#L30) | [RegisterStoreHTTP](../../../backend/extensions/domains/community/feedgroups/extension.go#L34) · `feedgroups.repository@1` → in.Repository、`accounts.subject@1` → in.Accounts、`assets.group-cover@1` → in.Images、`sessionguard.decisions@1` → in.Guard、`sessionguard.cookies@1` → in.Cookies、`webpolicy.json@1` → in.JSON、`validation.dto@1` → in.Validation、`audit.recorder@1` → in.Audit（可选）、`admission.policy@1` → in.Admission（可选）、`random.bytes@1` → in.Random（可选） | 贡献 `transport.http.routes@1` in.Routes（9 项） |
| S [domains.feedgroups.repository](../../../backend/extensions/domains/community/feedgroups/extension.json#L110) | [BindRepository](../../../backend/extensions/domains/community/feedgroups/mongo.go#L71) · `mongo.database@1` → in.Database、`transaction.within@1` → in.Transactions、`accounts.subject@1` → in.Accounts、`time.clock@1` → in.Clock（可选）、`assets.references@1` → in.References | `feedgroups.repository@1` ← result |
| D [domains.feedgroups.asset-uses](../../../backend/extensions/domains/community/feedgroups/extension.json#L150) | [BindAssetInspection](../../../backend/extensions/domains/community/feedgroups/asset_uses.go#L10) · `mongo.database@1` → db | `assets.uses-feedgroups@1` ← reader |

**直接导入驱动的路径（5）**。[internal/store/asset_uses.go](../../../backend/extensions/domains/community/feedgroups/internal/store/asset_uses.go#L13)、[internal/store/groups.go](../../../backend/extensions/domains/community/feedgroups/internal/store/groups.go#L33)、[internal/store/members.go](../../../backend/extensions/domains/community/feedgroups/internal/store/members.go#L15)、[internal/store/projection.go](../../../backend/extensions/domains/community/feedgroups/internal/store/projection.go#L12)、[internal/store/review.go](../../../backend/extensions/domains/community/feedgroups/internal/store/review.go#L13)。

**受构建表达式控制的路径**。[asset_uses.go](../../../backend/extensions/domains/community/feedgroups/asset_uses.go#L1)、[mongo.go](../../../backend/extensions/domains/community/feedgroups/mongo.go#L1)。构建时移除这些路径可能掩盖默认构建图的依赖，应在普通配置另验。

**本叶清单未选作注册入口的根包装**。[RegisterAuthors](../../../backend/extensions/domains/community/feedgroups/mongo.go#L19)、[RegisterHTTP](../../../backend/extensions/domains/community/feedgroups/mongo.go#L43)、[BindHTTP](../../../backend/extensions/domains/community/feedgroups/mongo.go#L48)、[BindAdmission](../../../backend/extensions/domains/community/feedgroups/mongo.go#L52)。仅此一条不能证明无其他嵌入调用；用正常选集、仓内调用和兼容测试分别判断删除或迁移。

### community/feedmongo

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.feedmongo.read](../../../backend/extensions/domains/community/feedmongo/extension.json#L12) | [Bind](../../../backend/extensions/domains/community/feedmongo/extension.go#L10) · `mongo.database@1` → in.Database | `feed.content-page@1` ← result |

**直接导入驱动的路径（1）**。[internal/store/page.go](../../../backend/extensions/domains/community/feedmongo/internal/store/page.go#L20)。

### community/relationships

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.relationships.read](../../../backend/extensions/domains/community/relationships/extension.json#L12) | [BindRead](../../../backend/extensions/domains/community/relationships/mongo.go#L25) · `mongo.database@1` → db | `relationships.following@1` ← result.Following；`relationships.feed-authors@1` ← result.FeedAuthors |
| S [domains.relationships.changes](../../../backend/extensions/domains/community/relationships/extension.json#L35) | [BindChanges](../../../backend/extensions/domains/community/relationships/mongo.go#L67) · `mongo.database@1` → in.Database、`transaction.within@1` → in.Transactions、`accounts.subject@1` → in.Accounts、`accounts.session-lock@1` → in.SessionLock、`admission.policy@1` → in.Admission（可选）、`time.clock@1` → in.Clock（可选） | `relationships.changes@1` ← repo |
| S [domains.relationships.http](../../../backend/extensions/domains/community/relationships/extension.json#L82) | [RegisterMutations](../../../backend/extensions/domains/community/relationships/extension.go#L23) · `relationships.changes@1` → in.Changes、`sessionguard.decisions@1` → in.Guard、`sessionguard.cookies@1` → in.Cookies、`webpolicy.json@1` → in.JSON | 贡献 `transport.http.routes@1` in.Routes（POST /feed/following、POST /feed/unfollowing） |
| S [domains.relationships.pages](../../../backend/extensions/domains/community/relationships/extension.json#L119) | [BindPages](../../../backend/extensions/domains/community/relationships/mongo.go#L77) · `mongo.database@1` → in.Database、`accounts.subject@1` → in.Accounts、`profiles.relationship-privacy@1` → in.Privacy | `relationships.pages@1` ← repo |
| S [domains.relationships.list-http](../../../backend/extensions/domains/community/relationships/extension.json#L147) | [RegisterLists](../../../backend/extensions/domains/community/relationships/extension.go#L34) · `relationships.pages@1` → in.Pages、`sessionguard.cookies@1` → in.Cookies、`webpolicy.json@1` → in.JSON | 贡献 `transport.http.routes@1` in.Routes（GET /feed/stats、GET /feed/following/list、GET /feed/follower/list） |

**直接导入驱动的路径（4）**。[internal/store/authors.go](../../../backend/extensions/domains/community/relationships/internal/store/authors.go#L10)、[internal/store/lists.go](../../../backend/extensions/domains/community/relationships/internal/store/lists.go#L15)、[internal/store/mutation.go](../../../backend/extensions/domains/community/relationships/internal/store/mutation.go#L47)、[internal/store/privacy.go](../../../backend/extensions/domains/community/relationships/internal/store/privacy.go#L13)。

**受构建表达式控制的路径**。[mongo.go](../../../backend/extensions/domains/community/relationships/mongo.go#L1)。构建时移除这些路径可能掩盖默认构建图的依赖，应在普通配置另验。

**本叶清单未选作注册入口的根包装**。[RegisterRead](../../../backend/extensions/domains/community/relationships/mongo.go#L30)、[RegisterHTTP](../../../backend/extensions/domains/community/relationships/mongo.go#L47)、[BindHTTP](../../../backend/extensions/domains/community/relationships/mongo.go#L50)。仅此一条不能证明无其他嵌入调用；用正常选集、仓内调用和兼容测试分别判断删除或迁移。
