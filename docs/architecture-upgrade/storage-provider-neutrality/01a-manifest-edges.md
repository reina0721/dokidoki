# 清单能力边逐项对账

[总览](00-index.md) · [根因与裁决](01-storage-inventory.md) · [契约与拓扑](02-storage-contracts.md)

范围是 Git 记录的 backend/extensions 正式清单。每一行是一项声明，生成文件的镜像不重复计数。S 是 serverfull，D 是 datamaintain，M 是 maildeliveryops，O 是 videoindexops，W 是 videoindexworker。minimal 未选单元。链接文字为叶目录和原始行号，点击可定位到完整路径。
## 各类边计数

| 角色 | 名称 | 业务域 | 系统 |
|---|---|---:|---:|
| accepts | `mongo.setup` | 0 | 1 |
| contributes | `mongo.setup` | 12 | 0 |
| provides | `mongo.adapters` | 0 | 1 |
| provides | `mongo.database` | 0 | 1 |
| provides | `mongo.maintenance-reader` | 0 | 1 |
| provides | `mongo.repair-step` | 0 | 1 |
| requires | `mongo.adapters` | 26 | 0 |
| requires | `mongo.database` | 46 | 4 |
| requires | `mongo.maintenance-reader` | 16 | 0 |
| requires | `mongo.repair-step` | 3 | 0 |

## 逐边处理

同一职责的收益、代价与兼容约束如下。表中每行按末列落一项裁决。

| 代号 | 裁决 | 执行与取舍 |
|---|---|---|
| H | 保持现状 | 原生宿主保留有方言的池、索引助手和初始化槽；仅限宿主或同方言适配绑定。中立 usecase 不索取。对外无改动。 |
| L | 局部重构 | 带索引助手/初始化回调的声明移到叶的 Mongo 适配子清单；等价 SQL 约束另行准备。成本在迁移顺序、唯一键校验与回退。保留原准备成功后才就绪的时序。 |
| I | 局部重构 | 将物理索引、视图表达式交给对应方言适配，跨边只贡献 Inspection/Retention；去掉通用配置中的 Mongo 诊断依赖。不同引擎保留自己的可解释诊断，旧报告投影须锁定。 |
| R | 重新设计 | 原生 sequence plan 和租约/进度持久化下沉；中立调度器组合 Repair.Step 与带栅栏的 checkpoint，旧检查点需验证或安全重跑。 |
| P | 局部重构 | 原生池移入具体适配注册单元；业务根改注入逐域语义仓储，保留同一事务上下文和既有响应。必要的跨叶编排随端口上移。 |
| J | 重新设计 | 同步审计事实写入与本地账本分出独立受监督资源，旧文件目的地校验、事务内原子性和权限核查须迁移。 |

| 清单原行 | 原单元 | 角色与键 | 绑定坐标与贡献 ID | 选集 | 裁决 |
|---|---|---|---|---|---|
| [blocking:16](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/extension.json#L16) | `domains.blocking.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [blocking:23](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/extension.json#L23) | `domains.blocking.setup` | contributes · `mongo.setup` | `in.Setups (block)` | S | L |
| [blocking:92](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/extension.json#L92) | `domains.blocking.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [blocking:103](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/extension.json#L103) | `domains.blocking.mutations` | requires · `mongo.database` | `in.Database` | S | P |
| [blocking:123](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/extension.json#L123) | `domains.blocking.mutations` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [blocking:191](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/extension.json#L191) | `domains.blocking.mongo-list` | requires · `mongo.database` | `in.Database` | S | P |
| [blocking:196](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/extension.json#L196) | `domains.blocking.mongo-list` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [blocking:221](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/extension.json#L221) | `domains.blocking.content-policy` | requires · `mongo.database` | `in.Database` | S | P |
| [blocking:258](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/extension.json#L258) | `domains.blocking.relations` | requires · `mongo.database` | `in.Database` | S | P |
| [feedgroups:16](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedgroups/extension.json#L16) | `domains.feedgroups.authors` | requires · `mongo.database` | `db` | S | P |
| [feedgroups:114](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedgroups/extension.json#L114) | `domains.feedgroups.repository` | requires · `mongo.database` | `in.Database` | S | P |
| [feedgroups:154](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedgroups/extension.json#L154) | `domains.feedgroups.asset-uses` | requires · `mongo.database` | `db` | D | P |
| [feedmongo:23](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/extension.json#L23) | `domains.feedmongo.read` | requires · `mongo.database` | `in.Database` | S | P |
| [relationships:16](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/relationships/extension.json#L16) | `domains.relationships.read` | requires · `mongo.database` | `db` | S | P |
| [relationships:39](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/relationships/extension.json#L39) | `domains.relationships.changes` | requires · `mongo.database` | `in.Database` | S | P |
| [relationships:123](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/relationships/extension.json#L123) | `domains.relationships.pages` | requires · `mongo.database` | `in.Database` | S | P |
| [accounts:26](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/extension.json#L26) | `domains.accounts.retention` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [accounts:79](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/extension.json#L79) | `domains.accounts.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [accounts:86](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/extension.json#L86) | `domains.accounts.setup` | contributes · `mongo.setup` | `in.Setups (accounts)` | S | L |
| [accounts:100](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/extension.json#L100) | `domains.accounts.subject` | requires · `mongo.database` | `db` | S | P |
| [accounts:118](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/extension.json#L118) | `domains.accounts.store` | requires · `mongo.database` | `in.Database` | S | P |
| [accounts:336](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/extension.json#L336) | `domains.accounts.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [accounts:347](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/extension.json#L347) | `domains.accounts.repair` | requires · `mongo.repair-step` | `in.Native` | D | R |
| [invitations:17](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/invitations/extension.json#L17) | `domains.invitations.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [invitations:24](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/invitations/extension.json#L24) | `domains.invitations.setup` | contributes · `mongo.setup` | `in.Setups (invitations)` | S | L |
| [invitations:38](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/invitations/extension.json#L38) | `domains.invitations.claim` | requires · `mongo.database` | `db` | S | P |
| [invitations:56](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/invitations/extension.json#L56) | `domains.invitations.repository` | requires · `mongo.database` | `in.Database` | S | P |
| [invitations:158](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/invitations/extension.json#L158) | `domains.invitations.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [profiles:17](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L17) | `domains.profiles.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [profiles:24](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L24) | `domains.profiles.setup` | contributes · `mongo.setup` | `in.Setups (profiles)` | S | L |
| [profiles:45](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L45) | `domains.profiles.seed` | requires · `mongo.database` | `database` | S | P |
| [profiles:63](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L63) | `domains.profiles.names` | requires · `mongo.database` | `database` | S | P |
| [profiles:74](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L74) | `domains.profiles.relationship-privacy` | requires · `mongo.database` | `database` | S | P |
| [profiles:189](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L189) | `domains.profiles.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [profiles:207](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L207) | `domains.profiles.composite` | requires · `mongo.database` | `in.Database` | S | P |
| [profiles:212](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L212) | `domains.profiles.composite` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [profiles:230](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L230) | `domains.profiles.operations` | requires · `mongo.database` | `in.Database` | S | P |
| [profiles:235](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L235) | `domains.profiles.operations` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [profiles:288](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L288) | `domains.profiles.public` | requires · `mongo.database` | `in.Database` | S | P |
| [profiles:293](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L293) | `domains.profiles.public` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [profiles:357](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/extension.json#L357) | `domains.profiles.asset-uses` | requires · `mongo.database` | `db` | D | P |
| [rbac:17](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/rbac/extension.json#L17) | `domains.rbac.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [rbac:24](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/rbac/extension.json#L24) | `domains.rbac.setup` | contributes · `mongo.setup` | `in.Setups (rbac)` | S | L |
| [rbac:38](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/rbac/extension.json#L38) | `domains.rbac.effective-paths` | requires · `mongo.database` | `in.Database` | S | P |
| [rbac:74](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/rbac/extension.json#L74) | `domains.rbac.repository` | requires · `mongo.database` | `in.Database` | S | P |
| [rbac:188](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/rbac/extension.json#L188) | `domains.rbac.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [verification:33](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/extension.json#L33) | `domains.verification.retention` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [verification:271](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/extension.json#L271) | `domains.verification.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [verification:278](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/extension.json#L278) | `domains.verification.setup` | contributes · `mongo.setup` | `in.Setups (factors)` | S | L |
| [verification:301](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/extension.json#L301) | `domains.verification.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [verification:313](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/extension.json#L313) | `domains.verification.delivery-statements` | requires · `mongo.database` | `db` | M | P |
| [verification:359](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/extension.json#L359) | `domains.verification.factor-storage` | requires · `mongo.database` | `in.Database` | S | P |
| [verification:387](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/extension.json#L387) | `domains.verification.committed-delivery` | requires · `mongo.database` | `in.Database` | S | P |
| [assets:17](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/assets/extension.json#L17) | `domains.assets.store` | requires · `mongo.database` | `db` | S | P |
| [assets:63](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/assets/extension.json#L63) | `domains.assets.inventory` | requires · `mongo.database` | `in.Pool` | D | P |
| [favorites:16](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/extension.json#L16) | `domains.favorites.setup` | contributes · `mongo.setup` | `in.Setups (favorites)` | S | L |
| [favorites:26](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/extension.json#L26) | `domains.favorites.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [favorites:105](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/extension.json#L105) | `domains.favorites.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [favorites:116](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/extension.json#L116) | `domains.favorites.repository` | requires · `mongo.database` | `in.Database` | S | P |
| [favorites:121](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/extension.json#L121) | `domains.favorites.repository` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [history:16](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/extension.json#L16) | `domains.history.setup` | contributes · `mongo.setup` | `in.Setups (history)` | S | L |
| [history:26](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/extension.json#L26) | `domains.history.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [history:49](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/extension.json#L49) | `domains.history.watch` | requires · `mongo.database` | `in.Database` | S | P |
| [history:54](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/extension.json#L54) | `domains.history.watch` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [history:144](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/extension.json#L144) | `domains.history.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [history:155](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/extension.json#L155) | `domains.history.filter` | requires · `mongo.database` | `in.Database` | S | P |
| [history:160](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/extension.json#L160) | `domains.history.filter` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [comments:26](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/extension.json#L26) | `domains.comments.retention` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [comments:37](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/extension.json#L37) | `domains.comments.read` | requires · `mongo.database` | `in.Database` | S | P |
| [comments:42](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/extension.json#L42) | `domains.comments.read` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [comments:72](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/extension.json#L72) | `domains.comments.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [comments:79](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/extension.json#L79) | `domains.comments.setup` | contributes · `mongo.setup` | `in.Setups (video-comment)` | S | L |
| [comments:178](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/extension.json#L178) | `domains.comments.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [comments:189](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/extension.json#L189) | `domains.comments.repair` | requires · `mongo.repair-step` | `in.Native` | D | R |
| [comments:210](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/extension.json#L210) | `domains.comments.write-store` | requires · `mongo.database` | `in.Database` | S | P |
| [comments:215](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/extension.json#L215) | `domains.comments.write-store` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [danmaku:16](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/danmaku/extension.json#L16) | `domains.danmaku.read` | requires · `mongo.database` | `in.Database` | S | P |
| [danmaku:21](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/danmaku/extension.json#L21) | `domains.danmaku.read` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [danmaku:106](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/danmaku/extension.json#L106) | `domains.danmaku.write-store` | requires · `mongo.database` | `in.Database` | S | P |
| [tags:27](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags/extension.json#L27) | `domains.tags.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [tags:34](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags/extension.json#L34) | `domains.tags.setup` | contributes · `mongo.setup` | `in.Setups (video-tag)` | S | L |
| [tags:101](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags/extension.json#L101) | `domains.tags.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [tags:112](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags/extension.json#L112) | `domains.tags.repository` | requires · `mongo.database` | `in.Database` | S | P |
| [videos:26](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L26) | `domains.videos.retention` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [videos:37](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L37) | `domains.videos.setup` | contributes · `mongo.setup` | `in.Setups (video-management)` | S | L |
| [videos:47](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L47) | `domains.videos.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [videos:65](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L65) | `domains.videos.subject` | requires · `mongo.database` | `database` | S | P |
| [videos:83](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L83) | `domains.videos.read` | requires · `mongo.database` | `in.Database` | S | P |
| [videos:88](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L88) | `domains.videos.read` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [videos:350](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L350) | `domains.videos.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [videos:361](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L361) | `domains.videos.repair` | requires · `mongo.repair-step` | `in.Native` | D | R |
| [videos:390](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L390) | `domains.videos.index-intents` | requires · `mongo.database` | `in.Database` | SOW | P |
| [videos:520](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L520) | `domains.videos.publication` | requires · `mongo.database` | `in.Database` | S | P |
| [videos:525](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L525) | `domains.videos.publication` | requires · `mongo.adapters` | `in.Documents` | S | L |
| [videos:563](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L563) | `domains.videos.index-restorer` | requires · `mongo.database` | `in.Database` | W | P |
| [videos:568](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L568) | `domains.videos.index-restorer` | requires · `mongo.adapters` | `in.Documents` | W | L |
| [videos:596](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L596) | `domains.videos.index-inventory` | requires · `mongo.database` | `in.Database` | OW | P |
| [videos:619](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/extension.json#L619) | `domains.videos.asset-uses` | requires · `mongo.database` | `db` | D | P |
| [votes:34](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/votes/extension.json#L34) | `domains.votes.setup` | requires · `mongo.adapters` | `in.Indexes` | S | L |
| [votes:41](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/votes/extension.json#L41) | `domains.votes.setup` | contributes · `mongo.setup` | `in.Setups (video-vote)` | S | L |
| [votes:104](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/votes/extension.json#L104) | `domains.votes.index-inspections` | requires · `mongo.maintenance-reader` | `in.Reader` | D | I |
| [votes:115](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/votes/extension.json#L115) | `domains.votes.read-store` | requires · `mongo.database` | `in.Database` | S | P |
| [votes:138](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/votes/extension.json#L138) | `domains.votes.write-store` | requires · `mongo.database` | `in.Database` | S | P |
| [auditstore:21](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/auditstore/extension.json#L21) | `system.auditstore.sink` | requires · `mongo.database` | `in.Database` | S | J |
| [mongo:12](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongo/extension.json#L12) | `system.mongo.maintenance-reader` | requires · `mongo.database` | `db` | D | H |
| [mongo:19](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongo/extension.json#L19) | `system.mongo.maintenance-reader` | provides · `mongo.maintenance-reader` | `reader` | D | H |
| [mongo:40](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongo/extension.json#L40) | `system.mongo.pool` | provides · `mongo.database` | `result.Database` | SDMOW | H |
| [mongo:52](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongo/extension.json#L52) | `system.mongo.pool` | accepts · `mongo.setup` | `in.Setups` | SDMOW | H |
| [mongo:82](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongo/extension.json#L82) | `system.mongo.readiness` | requires · `mongo.database` | `database` | S | H |
| [mongo:100](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongo/extension.json#L100) | `system.mongo.adapters` | provides · `mongo.adapters` | `adapters` | SW | H |
| [mongomaintenance:16](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/extension.json#L16) | `system.mongomaintenance.repair-step` | requires · `mongo.database` | `in.Database` | D | R |
| [mongomaintenance:28](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/extension.json#L28) | `system.mongomaintenance.repair-step` | provides · `mongo.repair-step` | `result.Builder` | D | R |

## 测试清单

- [backend/tests/compat/testdata/composition/contextfixture/extension.json:5](../../../backend/tests/compat/testdata/composition/contextfixture/extension.json#L5) 的 `domains.contextfixture.http` 声明 requires `mongo.database`。局部重构，移入原生适配验证夹具，另保留无方言的上下文连续性夹具。
