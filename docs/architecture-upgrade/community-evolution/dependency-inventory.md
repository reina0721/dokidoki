# 发行依赖底账

批次 0 基线从全部 41 个 `extension.json`、六份 `profile.json` 与叶内生产 Go 文件复核。四象限在目录上已经隔离，问题出在能力边和传递的数据。判定及改造见[边界审计](boundaries.md)，迁移与替换实验证据见[存储迁移](storage-migration.md)。[批次 10 六发行完整对账](evidence/10-retirements.md) · [回专题总览](README.md)

## 导入图

下表按源文件中的 import 条目计数，同一包在两个文件中引用计两次。只取四象限叶内 509 个生产 `.go`，排除测试、testdata、选集及装配器；包含本机未选的叶。对照 AST 所有者规则，跨叶 import（包括对方 api）为 0。生成选集是把多个叶放入同一调用点的合法位置。根命令选择独立选集，assemble 引 kernel/contracts，contracts 只引标准库、自身与 kernel；同叶允许 api 和 internal 间符合 Go 可见性规则的导入。编译闭包与文本引用是不同门禁。[导入检查](../../../backend/tests/arch/imports_test.go) · [编译闭包](../../../backend/tests/arch/closure_test.go) · [六个选集](../../../backend/extensions/catalog)

| 源 | 标准库 | 本叶 | 其他叶 | contracts | kernel | 第三方 |
|---|---:|---:|---:|---:|---:|---:|
| system | 274 | 33 | 0 | 71 | 18 | 83 |
| integrations | 79 | 17 | 0 | 30 | 1 | 10 |
| platform | 105 | 25 | 0 | 43 | 2 | 8 |
| domains | 593 | 302 | 0 | 350 | 7 | 324 |

领域侧 16 个叶直接使用 Mongo driver。系统侧三个使用者为 mongo、mongomaintenance、auditstore。第三方云客户端则集中在 awssecrets、cfimages、cfstream、elasticvideo、smtp。后者的名字仍可通过能力、配置、遥测标签和返回错误传播。将每个业务叶及公开签名与此表交叉判读。[20 域与公共协议](boundaries.md)

## 选集如何形成实际图

以每个 profile 的 selected 为节点，从 provides 按 name/major、minor 范围及可选的显式提供者选择求解 requires。六份当前 profile 无提供者选择歧义。下表“引入/绑定”为所选 requires 数与在此 profile 中实际命中数。“贡献”为 contributor → receiver 的槽声明数，与贡献多少个路由等条目独立计；接收者标记 afterContributors 才产生拓扑边，另计 after/afterIfSelected，按单元端点去重。源快照装配前加载，不在这些边内。[拓扑求解](../../../backend/extensions/assemble/plan.go) · [配载与绑定](../../../backend/extensions/assemble/start.go)

| 选集 | 叶 / 单元 | provides / 接收槽 | 引入 / 绑定 | 贡献 | 去重拓扑边 |
|---|---:|---:|---:|---:|---:|
| [serverfull](../../../backend/extensions/catalog/serverfull/profile.json) | 40 / 94 | 74 / 6 | 334 / 334 | 38 | 341 |
| [minimal](../../../backend/extensions/catalog/minimal/profile.json) | 0 / 0 | 0 / 0 | 0 / 0 | 0 | 0 |
| [datamaintain](../../../backend/extensions/catalog/datamaintain/profile.json) | 15 / 22 | 2 / 4 | 3 / 2 | 19 | 20 |
| [maildeliveryops](../../../backend/extensions/catalog/maildeliveryops/profile.json) | 4 / 5 | 5 / 1 | 4 / 3 | 0 | 3 |
| [videoindexops](../../../backend/extensions/catalog/videoindexops/profile.json) | 3 / 4 | 3 / 1 | 4 / 3 | 0 | 3 |
| [videoindexworker](../../../backend/extensions/catalog/videoindexworker/profile.json) | 7 / 9 | 12 / 1 | 12 / 9 | 0 | 8 |

后三类涉及 Mongo 的精简运维选集及维护发行均未选择 observer。worker 的 mongo.pool、outboundhttp.client、dependency.channels 三处取可选回退，其他三个非空精简发行各一处。serverfull 唯一显式 after 是索引准备先于视频管理入口，当前全部清单的 afterIfSelected 为空。serverfull 按主动索取（行）到实际提供者（列）计数如下。platform → domains 两条和 system → platform 一条均来自成功绑定；普通 HTTP 路由由业务提交给 HTTP 宿主，属于贡献槽，不计入此矩阵。

| 索取方 \ 提供方 | system | integrations | platform | domains |
|---|---:|---:|---:|---:|
| system | 16 | 0 | 1 | 0 |
| integrations | 12 | 0 | 0 | 0 |
| platform | 10 | 0 | 4 | 2 |
| domains | 116 | 9 | 83 | 81 |

## 全部单元的邻接表

纵向由“提供”列找出能力来源，横向以“主动索取”重建每条边。? 表示 optional 与显式 fallback，选集列负责裁剪；“收”与“→”配对确定贡献流向。所有当前能力和槽均为 major 1。站、维、邮、索管、索工分别表示 serverfull、datamaintain、maildeliveryops、videoindexops、videoindexworker；minimal 为空。表内链接给出具体版本、fallback、每项 ID 与配置。system.config.source 还负责 configSource 快照，声明符号不占普通 provides。[机制与方向裁决](boundaries.md)

### system

| 单元与声明 | 选集 | 提供 | 主动索取 | 贡献 / 接收 / 前序 |
|---|---|---|---|---|
| [system.auditstore.sink](../../../backend/extensions/system/auditstore/extension.json) | 站 | `audit.sink` | `mongo.database`、`telemetry.logger`、`telemetry.observe`?、`time.clock`? | — |
| [system.config.source](../../../backend/extensions/system/config/extension.json) | 维、邮、站、索管、索工 | — | — | — |
| [system.dependency.channels](../../../backend/extensions/system/dependency/extension.json) | 站、索工 | `dependency.channels` | `telemetry.observe`? | — |
| [system.http.accept](../../../backend/extensions/system/http/extension.json) | 站 | — | `telemetry.logger`、`telemetry.observe`? | 收 `transport.http.routes`（等贡献者）、收 `transport.http.layers`（等贡献者） |
| [system.http.log-control](../../../backend/extensions/system/http/extension.json) | 站 | — | `telemetry.logger`、`telemetry.level-control` | — |
| [system.http.metrics](../../../backend/extensions/system/http/extension.json) | 站 | — | `telemetry.logger`、`telemetry.metrics` | — |
| [system.mongo.adapters](../../../backend/extensions/system/mongo/extension.json) | 站、索工 | `mongo.adapters`、`mongo.sequence`、`mongo.stable-key` | — | — |
| [system.mongo.pool](../../../backend/extensions/system/mongo/extension.json) | 维、邮、站、索管、索工 | `mongo.database`、`transaction.within` | `telemetry.observe`? | 收 `mongo.setup` |
| [system.mongo.readiness](../../../backend/extensions/system/mongo/extension.json) | 站 | `mongo.primary-probe` | `mongo.database` | — |
| [system.mongomaintenance.run](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/extension.json) | 维 | — | `mongo.database`、`transaction.within` | 收 `mongo.inspections`（等贡献者）、收 `mongo.repairs`（等贡献者）、收 `mongo.retention-reports`（等贡献者） |
| [system.observability.runtime](../../../backend/extensions/system/observability/extension.json) | 站 | `telemetry.observe`、`telemetry.metrics` | — | — |
| [system.outboundhttp.client](../../../backend/extensions/system/outboundhttp/extension.json) | 站、索工 | `outboundhttp.client` | `telemetry.observe`? | — |
| [system.primitives.clock](../../../backend/extensions/system/primitives/extension.json) | 邮、站、索工 | `time.clock`、`time.wait` | — | — |
| [system.primitives.random](../../../backend/extensions/system/primitives/extension.json) | 站 | `random.strings`、`random.bytes` | — | — |
| [system.telemetry.control](../../../backend/extensions/system/telemetry/extension.json) | 站 | `telemetry.level-control` | `telemetry.level-binding`?、`telemetry.logger`、`audit.recorder`? | — |
| [system.telemetry.logger](../../../backend/extensions/system/telemetry/extension.json) | 站 | `telemetry.logger`、`telemetry.level-binding` | — | — |

### integrations

| 单元与声明 | 选集 | 提供 | 主动索取 | 贡献 / 接收 / 前序 |
|---|---|---|---|---|
| [integrations.awssecrets.read](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/awssecrets/extension.json) | 站 | `awssecrets.read` | `outboundhttp.client`、`dependency.channels`? | — |
| [integrations.cfimages.sign](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/extension.json) | 站 | `images.avatar`、`images.video-cover`、`images.group-cover` | `outboundhttp.client`、`dependency.channels`?、`time.clock`?、`random.bytes`? | — |
| [integrations.cfstream.create](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfstream/extension.json) | 站 | `cfstream.create` | `outboundhttp.client`、`dependency.channels`? | — |
| [integrations.elasticvideo.index](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/extension.json) | 站、索工 | `elasticvideo.search`、`elasticvideo.write` | `outboundhttp.client`、`dependency.channels`? | — |
| [integrations.smtp.delivery](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/extension.json) | 站 | `mail.delivery` | `telemetry.observe`?、`dependency.channels`? | — |

### platform

| 单元与声明 | 选集 | 提供 | 主动索取 | 贡献 / 接收 / 前序 |
|---|---|---|---|---|
| [platform.audit.recorder](../../../backend/extensions/platform/audit/extension.json) | 站 | `audit.recorder` | `audit.sink`、`telemetry.logger`、`time.clock`? | — |
| [platform.expression.renderer](../../../backend/extensions/platform/expression/extension.json) | 站 | `expression.renderer` | — | 收 `expression.resources`（等贡献者） |
| [platform.patterncheck.classify](../../../backend/extensions/platform/patterncheck/extension.json) | 站 | `patterncheck.classifier` | `telemetry.observe`? | — |
| [platform.sessionguard](../../../backend/extensions/platform/sessionguard/extension.json) | 站 | `sessionguard.decisions` | `accounts.subject`、`rbac.path`、`audit.recorder`?、`admission.policy`? | — |
| [platform.sessionguard.cookies](../../../backend/extensions/platform/sessionguard/extension.json) | 站 | `sessionguard.cookies` | `time.clock`? | — |
| [platform.validation.dto](../../../backend/extensions/platform/validation/extension.json) | 站 | `validation.dto` | `telemetry.observe`? | 收 `validation.rules`（等贡献者） |
| [platform.webpolicy](../../../backend/extensions/platform/webpolicy/extension.json) | 站 | — | `telemetry.logger`、`telemetry.observe`?、`webpolicy.response-observation`?、`webpolicy.request-source`? | → `transport.http.layers` ×5 |
| [platform.webpolicy.admission](../../../backend/extensions/platform/webpolicy/extension.json) | 站 | `admission.policy`、`webpolicy.request-source` | `telemetry.observe`?、`time.clock`? | — |
| [platform.webpolicy.json](../../../backend/extensions/platform/webpolicy/extension.json) | 站 | `webpolicy.json`、`webpolicy.response-observation` | — | — |

### domains

| 单元与声明 | 选集 | 提供 | 主动索取 | 贡献 / 接收 / 前序 |
|---|---|---|---|---|
| [domains.accounts.http](../../../backend/extensions/domains/identity/accounts/extension.json) | 站 | — | `accounts.registration`、`accounts.credentials`、`accounts.subject`、`verification.proof`、`sessionguard.cookies`、`webpolicy.json`、`audit.recorder`?、`accounts.passwords`?、`admission.policy`?、`time.clock`?、`random.strings`? | → `transport.http.routes` ×8 |
| [domains.accounts.identifier](../../../backend/extensions/domains/identity/accounts/extension.json) | 站 | — | — | → `validation.rules` ×1 |
| [domains.accounts.index-inspections](../../../backend/extensions/domains/identity/accounts/extension.json) | 维 | — | — | → `mongo.inspections` ×5 |
| [domains.accounts.passwords](../../../backend/extensions/domains/identity/accounts/extension.json) | 站 | `accounts.passwords` | `telemetry.observe`? | — |
| [domains.accounts.registration](../../../backend/extensions/domains/identity/accounts/extension.json) | 站 | `accounts.registration` | `accounts.credentials`、`transaction.within`、`verification.proof`、`invitations.claim`、`profiles.seed`、`audit.recorder`?、`accounts.passwords`?、`admission.policy`?、`time.clock`?、`random.strings`? | — |
| [domains.accounts.repair](../../../backend/extensions/domains/identity/accounts/extension.json) | 维 | — | — | → `mongo.repairs` ×1 |
| [domains.accounts.retention](../../../backend/extensions/domains/identity/accounts/extension.json) | 维 | — | — | → `mongo.retention-reports` ×1 |
| [domains.accounts.setup](../../../backend/extensions/domains/identity/accounts/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.accounts.store](../../../backend/extensions/domains/identity/accounts/extension.json) | 站 | `accounts.credentials`、`account.factor`、`accounts.bootstrap`、`accounts.roles`、`accounts.session-lock`、`accounts.issuer` | `mongo.database`、`transaction.within`、`mongo.sequence`? | — |
| [domains.accounts.subject](../../../backend/extensions/domains/identity/accounts/extension.json) | 站 | `accounts.subject`、`accounts.role-source`、`accounts.profile-projection` | `mongo.database`、`mongo.adapters` | — |
| [domains.avatars.http](../../../backend/extensions/domains/identity/avatars/extension.json) | 站 | — | `accounts.subject`、`images.avatar`、`sessionguard.cookies`、`webpolicy.json`、`admission.policy`? | → `transport.http.routes` ×1 |
| [domains.blocking.http](../../../backend/extensions/domains/community/blocking/extension.json) | 站 | — | `mongo.database`、`transaction.within`、`accounts.subject`、`accounts.session-lock`、`profiles.read`、`tags.block-list`、`mongo.adapters`、`patterncheck.classifier`、`sessionguard.cookies`、`webpolicy.json`、`telemetry.observe`?、`admission.policy`?、`time.clock`? | → `transport.http.routes` ×11 |
| [domains.blocking.index-inspections](../../../backend/extensions/domains/community/blocking/extension.json) | 维 | — | — | → `mongo.inspections` ×3 |
| [domains.blocking.setup](../../../backend/extensions/domains/community/blocking/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.blocking.visibility](../../../backend/extensions/domains/community/blocking/extension.json) | 站 | `blocking.visibility` | `mongo.database`、`accounts.subject`、`telemetry.observe`? | — |
| [domains.comments.http](../../../backend/extensions/domains/video/comments/extension.json) | 站 | — | `mongo.database`、`mongo.adapters`、`transaction.within`、`profiles.read`、`comments.list`、`accounts.subject`、`videos.posting-author`、`blocking.visibility`、`validation.dto`、`sessionguard.decisions`、`sessionguard.cookies`、`webpolicy.json`、`admission.policy`?、`mongo.sequence`?、`time.clock`? | → `transport.http.routes` ×8 |
| [domains.comments.index-inspections](../../../backend/extensions/domains/video/comments/extension.json) | 维 | — | — | → `mongo.inspections` ×5 |
| [domains.comments.read](../../../backend/extensions/domains/video/comments/extension.json) | 站 | `comments.list` | `mongo.database`、`mongo.adapters`、`blocking.visibility`、`profiles.read`、`telemetry.observe`? | — |
| [domains.comments.repair](../../../backend/extensions/domains/video/comments/extension.json) | 维 | — | — | → `mongo.repairs` ×1 |
| [domains.comments.retention](../../../backend/extensions/domains/video/comments/extension.json) | 维 | — | — | → `mongo.retention-reports` ×1 |
| [domains.comments.setup](../../../backend/extensions/domains/video/comments/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.danmaku.http](../../../backend/extensions/domains/video/danmaku/extension.json) | 站 | — | `mongo.database`、`danmaku.list`、`accounts.subject`、`videos.posting-author`、`blocking.visibility`、`validation.dto`、`sessionguard.decisions`、`sessionguard.cookies`、`webpolicy.json`、`time.clock`? | → `transport.http.routes` ×2 |
| [domains.danmaku.read](../../../backend/extensions/domains/video/danmaku/extension.json) | 站 | `danmaku.list` | `mongo.database`、`mongo.adapters`、`blocking.visibility` | — |
| [domains.favorites.http](../../../backend/extensions/domains/library/favorites/extension.json) | 站 | — | `mongo.database`、`mongo.adapters`、`transaction.within`、`accounts.subject`、`sessionguard.cookies`、`webpolicy.json`、`admission.policy`?、`mongo.sequence`?、`time.clock`? | → `transport.http.routes` ×2 |
| [domains.favorites.index-inspections](../../../backend/extensions/domains/library/favorites/extension.json) | 维 | — | — | → `mongo.inspections` ×2 |
| [domains.favorites.setup](../../../backend/extensions/domains/library/favorites/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.feed.http](../../../backend/extensions/domains/community/feed/extension.json) | 站 | — | `mongo.database`、`videos.feed-projection`、`profiles.read`、`relationships.feed-authors`、`feedgroups.authors`、`accounts.subject`、`sessionguard.cookies`、`webpolicy.json` | → `transport.http.routes` ×1 |
| [domains.feedgroups.authors](../../../backend/extensions/domains/community/feedgroups/extension.json) | 站 | `feedgroups.authors` | `mongo.database` | — |
| [domains.feedgroups.http](../../../backend/extensions/domains/community/feedgroups/extension.json) | 站 | — | `mongo.database`、`transaction.within`、`accounts.subject`、`images.group-cover`、`sessionguard.decisions`、`sessionguard.cookies`、`webpolicy.json`、`validation.dto`、`audit.recorder`?、`admission.policy`?、`mongo.stable-key`?、`time.clock`?、`random.bytes`? | → `transport.http.routes` ×9 |
| [domains.greeting.http](../../../backend/extensions/domains/site/greeting/extension.json) | 站 | — | — | → `transport.http.routes` ×4 |
| [domains.history.http](../../../backend/extensions/domains/library/history/extension.json) | 站 | — | `mongo.database`、`mongo.adapters`、`accounts.subject`、`profiles.read`、`videos.history-lookup`、`validation.dto`、`sessionguard.cookies`、`webpolicy.json`、`telemetry.observe`?、`admission.policy`?、`mongo.stable-key`?、`time.clock`? | → `transport.http.routes` ×2 |
| [domains.history.index-inspections](../../../backend/extensions/domains/library/history/extension.json) | 维 | — | — | → `mongo.inspections` ×6 |
| [domains.history.setup](../../../backend/extensions/domains/library/history/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.history.watch](../../../backend/extensions/domains/library/history/extension.json) | 站 | `history.watch` | `mongo.database`、`mongo.adapters`、`mongo.stable-key`? | — |
| [domains.invitations.claim](../../../backend/extensions/domains/identity/invitations/extension.json) | 站 | `invitations.claim`、`invitations.read` | `mongo.database` | — |
| [domains.invitations.http](../../../backend/extensions/domains/identity/invitations/extension.json) | 站 | — | `mongo.database`、`transaction.within`、`accounts.subject`、`accounts.issuer`、`sessionguard.decisions`、`sessionguard.cookies`、`webpolicy.json`、`admission.policy`?、`time.clock`?、`random.strings`? | → `transport.http.routes` ×4 |
| [domains.invitations.index-inspections](../../../backend/extensions/domains/identity/invitations/extension.json) | 维 | — | — | → `mongo.inspections` ×1 |
| [domains.invitations.setup](../../../backend/extensions/domains/identity/invitations/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.probes.http](../../../backend/extensions/domains/site/probes/extension.json) | 站 | — | `telemetry.observe`? | → `transport.http.routes` ×2、收 `transport.http.probes`（等贡献者） |
| [domains.probes.require-primary](../../../backend/extensions/domains/site/probes/extension.json) | 站 | — | `mongo.primary-probe` | → `transport.http.probes` ×1 |
| [domains.profiles.http](../../../backend/extensions/domains/identity/profiles/extension.json) | 站 | — | `mongo.database`、`mongo.adapters`、`accounts.subject`、`accounts.bootstrap`、`blocking.visibility`、`relationships.following`、`accounts.profile-projection`、`invitations.read`、`sessionguard.decisions`、`sessionguard.cookies`、`webpolicy.json`、`profiles.names`、`audit.recorder`?、`admission.policy`?、`time.clock`?、`random.strings`? | → `transport.http.routes` ×14 |
| [domains.profiles.index-inspections](../../../backend/extensions/domains/identity/profiles/extension.json) | 维 | — | — | → `mongo.inspections` ×5 |
| [domains.profiles.names](../../../backend/extensions/domains/identity/profiles/extension.json) | 站 | `profiles.names` | `mongo.database` | — |
| [domains.profiles.read](../../../backend/extensions/domains/identity/profiles/extension.json) | 站 | `profiles.read` | `mongo.database`、`mongo.adapters` | — |
| [domains.profiles.relationship-privacy](../../../backend/extensions/domains/identity/profiles/extension.json) | 站 | `profiles.relationship-privacy` | `mongo.database` | — |
| [domains.profiles.seed](../../../backend/extensions/domains/identity/profiles/extension.json) | 站 | `profiles.seed` | `mongo.database` | — |
| [domains.profiles.setup](../../../backend/extensions/domains/identity/profiles/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.rbac.http](../../../backend/extensions/domains/identity/rbac/extension.json) | 站 | — | `mongo.database`、`transaction.within`、`accounts.role-source`、`accounts.roles`、`profiles.read`、`sessionguard.decisions`、`sessionguard.cookies`、`webpolicy.json`、`validation.dto`、`audit.recorder`?、`telemetry.observe`?、`time.clock`?、`random.bytes`? | → `transport.http.routes` ×9 |
| [domains.rbac.index-inspections](../../../backend/extensions/domains/identity/rbac/extension.json) | 维 | — | — | → `mongo.inspections` ×4 |
| [domains.rbac.path](../../../backend/extensions/domains/identity/rbac/extension.json) | 站 | `rbac.path` | `accounts.role-source`、`mongo.database` | — |
| [domains.rbac.setup](../../../backend/extensions/domains/identity/rbac/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.relationships.http](../../../backend/extensions/domains/community/relationships/extension.json) | 站 | — | `mongo.database`、`transaction.within`、`accounts.subject`、`accounts.session-lock`、`profiles.read`、`profiles.relationship-privacy`、`sessionguard.decisions`、`sessionguard.cookies`、`webpolicy.json`、`admission.policy`?、`time.clock`? | → `transport.http.routes` ×5 |
| [domains.relationships.read](../../../backend/extensions/domains/community/relationships/extension.json) | 站 | `relationships.following`、`relationships.feed-authors` | `mongo.database` | — |
| [domains.stagingsecrets.http](../../../backend/extensions/domains/site/stagingsecrets/extension.json) | 站 | — | `awssecrets.read`、`sessionguard.decisions`、`webpolicy.json`、`audit.recorder`?、`admission.policy`? | → `transport.http.routes` ×1 |
| [domains.tags.http](../../../backend/extensions/domains/video/tags/extension.json) | 站 | — | `mongo.database`、`transaction.within`、`sessionguard.decisions`、`validation.dto`、`patterncheck.classifier`、`webpolicy.json`、`telemetry.observe`?、`mongo.sequence`?、`time.clock`? | → `transport.http.routes` ×3 |
| [domains.tags.index-inspections](../../../backend/extensions/domains/video/tags/extension.json) | 维 | — | — | → `mongo.inspections` ×2 |
| [domains.tags.projections](../../../backend/extensions/domains/video/tags/extension.json) | 站 | `tags.block-list`、`tags.snapshot` | — | — |
| [domains.tags.setup](../../../backend/extensions/domains/video/tags/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.verification.delivery-ops](../../../backend/extensions/domains/identity/verification/extension.json) | 邮 | — | `verification.delivery-statements`、`time.clock`? | — |
| [domains.verification.delivery-statements](../../../backend/extensions/domains/identity/verification/extension.json) | 邮、站 | `verification.delivery-statements` | `mongo.database` | — |
| [domains.verification.http](../../../backend/extensions/domains/identity/verification/extension.json) | 站 | — | `verification.proof`、`verification.runtime`、`verification.mail`、`webpolicy.json`、`sessionguard.cookies`、`accounts.passwords`?、`admission.policy`?、`random.strings`?、`random.bytes`? | → `transport.http.routes` ×9 |
| [domains.verification.index-inspections](../../../backend/extensions/domains/identity/verification/extension.json) | 维 | — | — | → `mongo.inspections` ×7 |
| [domains.verification.mail](../../../backend/extensions/domains/identity/verification/extension.json) | 站 | `verification.mail` | `verification.runtime`、`verification.templates`、`mail.delivery`、`telemetry.logger`?、`time.wait`?、`verification.delivery-statements` | — |
| [domains.verification.proof](../../../backend/extensions/domains/identity/verification/extension.json) | 站 | `verification.proof` | `verification.runtime` | — |
| [domains.verification.resources](../../../backend/extensions/domains/identity/verification/extension.json) | 站 | — | — | → `expression.resources` ×1 |
| [domains.verification.retention](../../../backend/extensions/domains/identity/verification/extension.json) | 维 | — | — | → `mongo.retention-reports` ×1 |
| [domains.verification.runtime](../../../backend/extensions/domains/identity/verification/extension.json) | 站 | `verification.runtime` | `mongo.database`、`transaction.within`、`account.factor`、`audit.recorder`?、`time.clock`? | — |
| [domains.verification.setup](../../../backend/extensions/domains/identity/verification/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.verification.templates](../../../backend/extensions/domains/identity/verification/extension.json) | 站 | `verification.templates` | `expression.renderer`? | — |
| [domains.videos.index-inspections](../../../backend/extensions/domains/video/videos/extension.json) | 维 | — | — | → `mongo.inspections` ×3 |
| [domains.videos.index-intents](../../../backend/extensions/domains/video/videos/extension.json) | 站、索管、索工 | `videos.index-intents` | `mongo.database` | — |
| [domains.videos.index-ops](../../../backend/extensions/domains/video/videos/extension.json) | 索管 | — | `videos.index-intents`、`mongo.database` | — |
| [domains.videos.index-preparation](../../../backend/extensions/domains/video/videos/extension.json) | 站 | — | `videos.index-intents`、`elasticvideo.write` | — |
| [domains.videos.index-worker](../../../backend/extensions/domains/video/videos/extension.json) | 索工 | — | `videos.index-intents`、`mongo.database`、`mongo.adapters`、`transaction.within`、`elasticvideo.write`、`time.wait`? | — |
| [domains.videos.management-http](../../../backend/extensions/domains/video/videos/extension.json) | 站 | — | `mongo.database`、`mongo.adapters`、`transaction.within`、`accounts.subject`、`profiles.read`、`videos.read`、`tags.snapshot`、`elasticvideo.write`、`validation.dto`、`telemetry.logger`、`sessionguard.decisions`、`sessionguard.cookies`、`webpolicy.json`、`audit.recorder`?、`mongo.sequence`?、`time.clock`?、`videos.index-intents` | → `transport.http.routes` ×4、后于 `domains.videos.index-preparation` |
| [domains.videos.projections](../../../backend/extensions/domains/video/videos/extension.json) | 站 | `videos.feed-projection`、`videos.history-lookup` | — | — |
| [domains.videos.read](../../../backend/extensions/domains/video/videos/extension.json) | 站 | `videos.read` | `mongo.database`、`mongo.adapters`、`profiles.read`、`blocking.visibility` | — |
| [domains.videos.read-http](../../../backend/extensions/domains/video/videos/extension.json) | 站 | — | `videos.read`、`accounts.subject`、`relationships.following`、`blocking.visibility`、`history.watch`、`votes.summary`、`elasticvideo.search`、`sessionguard.cookies`、`webpolicy.json`、`admission.policy`?、`time.clock`? | → `transport.http.routes` ×6 |
| [domains.videos.repair](../../../backend/extensions/domains/video/videos/extension.json) | 维 | — | — | → `mongo.repairs` ×1 |
| [domains.videos.retention](../../../backend/extensions/domains/video/videos/extension.json) | 维 | — | — | → `mongo.retention-reports` ×1 |
| [domains.videos.setup](../../../backend/extensions/domains/video/videos/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.videos.subject](../../../backend/extensions/domains/video/videos/extension.json) | 站 | `videos.posting-author` | `mongo.database` | — |
| [domains.videos.transfers](../../../backend/extensions/domains/video/videos/extension.json) | 站 | — | `sessionguard.decisions`、`accounts.subject`、`sessionguard.cookies`、`webpolicy.json`、`images.video-cover`、`cfstream.create`、`admission.policy`? | → `transport.http.routes` ×2 |
| [domains.votes.http](../../../backend/extensions/domains/video/votes/extension.json) | 站 | — | `mongo.database`、`transaction.within`、`accounts.session-lock`、`sessionguard.decisions`、`sessionguard.cookies`、`webpolicy.json`、`time.clock`? | → `transport.http.routes` ×4 |
| [domains.votes.index-inspections](../../../backend/extensions/domains/video/votes/extension.json) | 维 | — | — | → `mongo.inspections` ×6 |
| [domains.votes.setup](../../../backend/extensions/domains/video/votes/extension.json) | 站 | — | `mongo.adapters` | → `mongo.setup` ×1 |
| [domains.votes.summary](../../../backend/extensions/domains/video/votes/extension.json) | 站 | `votes.summary` | `mongo.database`、`accounts.subject` | — |
