# 根包注册 ABI 与在仓引用

[总览](00-index.md) · [根因与裁决](01-storage-inventory.md) · [契约与拓扑](02-storage-contracts.md)

下表覆盖正式四象限所有叶根的 Register*/Bind* 顶层函数。清单项按六个 profile 的 selected 与各清单的 register/load/factory/configSource 连接。其余函数按源码命名调用、夹具的编译期类型赋值和测试引用核对。不同叶的同名函数按导入路径区分。仓外嵌入用户数不能由仓库推断。

| 类别 | 裁决 | 收益、代价与兼容 |
|---|---|---|
| A 生产清单入口 | 保持现状（选用身份） | 保留职责和 v2 具名绑定，涉及原生依赖的签名按边表迁移；改 profile、再生成及行为基线同时完成。 |
| B 生产调用链或在仓非测试调用 | 局部重构 | 不能当死代码删除；先把公共执行体改私有，再定向移除兼容壳与断言。 |
| C 兼容夹具钉死签名 | 局部重构 | 确有被测试的历史 Go ABI。发布冻结版或独立兼容导入路径，明确源兼容边界，迁移外部嵌入者后退役；HTTP/CLI 仍完整覆盖。 |
| D 其他测试调用 | 局部重构 | 测试改走真实选集或显式适配构造，留住行为断言；先确认外部使用，再退役根导出。 |
| E 未列入清单，未见上述入口 | 局部重构 | 核验仓外客户、测试生成模板和间接调用，再删或私有化。仅从“未选”不能证明无消费者。 |

S/D/M/O/W 与能力边表一致。括号给出第一处匹配证据，类型赋值优先。根包函数总数和分布在末尾。

### domains/community/blocking

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindContentPolicy](../../../backend/extensions/domains/community/blocking/native_register.go#L40) | A S / [api:26](../../../backend/extensions/domains/community/blocking/api/visibility_test.go#L26) |
| [BindHTTP](../../../backend/extensions/domains/community/blocking/extension.go#L78) | C  / [contentlegacy:42](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L42) |
| [BindMongoList](../../../backend/extensions/domains/community/blocking/native_register.go#L35) | A S |
| [BindMutations](../../../backend/extensions/domains/community/blocking/native_register.go#L25) | A S |
| [BindRelations](../../../backend/extensions/domains/community/blocking/native_register.go#L46) | A S |
| [RegisterActions](../../../backend/extensions/domains/community/blocking/register.go#L22) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/community/blocking/extension.go#L74) | C  / [contentlegacy:36](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L36) |
| [RegisterIndexInspections](../../../backend/extensions/domains/community/blocking/index_maintenance.go#L15) | A D |
| [RegisterListHTTP](../../../backend/extensions/domains/community/blocking/register.go#L34) | A S |
| [RegisterSetup](../../../backend/extensions/domains/community/blocking/extension.go#L48) | A S / [blocking:24](../../../backend/extensions/domains/community/blocking/extension_test.go#L24) |

### domains/community/feed

| 根函数及定义 | 分类及引用 |
|---|---|
| [RegisterHTTP](../../../backend/extensions/domains/community/feed/extension.go#L19) | A S / [feed:18](../../../backend/extensions/domains/community/feed/extension_test.go#L18) |

### domains/community/feedgroups

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindAdmission](../../../backend/extensions/domains/community/feedgroups/mongo.go#L52) | C  / [contentlegacy:72](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L72) |
| [BindAssetInspection](../../../backend/extensions/domains/community/feedgroups/asset_uses.go#L10) | A D |
| [BindAuthors](../../../backend/extensions/domains/community/feedgroups/mongo.go#L59) | A S |
| [BindHTTP](../../../backend/extensions/domains/community/feedgroups/mongo.go#L48) | C  / [contentlegacy:67](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L67) |
| [BindRepository](../../../backend/extensions/domains/community/feedgroups/mongo.go#L71) | A S |
| [RegisterAuthors](../../../backend/extensions/domains/community/feedgroups/mongo.go#L19) | C  / [contentlegacy:61](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L61) |
| [RegisterHTTP](../../../backend/extensions/domains/community/feedgroups/mongo.go#L43) | C  / [contentlegacy:62](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L62) |
| [RegisterStoreHTTP](../../../backend/extensions/domains/community/feedgroups/extension.go#L34) | A S |

### domains/community/feedmongo

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/domains/community/feedmongo/extension.go#L10) | A S / [api:23](../../../backend/extensions/domains/community/feedmongo/api/page_test.go#L23) |

### domains/community/relationships

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindChanges](../../../backend/extensions/domains/community/relationships/mongo.go#L67) | A S |
| [BindHTTP](../../../backend/extensions/domains/community/relationships/mongo.go#L50) | C  / [contentlegacy:93](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L93) |
| [BindPages](../../../backend/extensions/domains/community/relationships/mongo.go#L77) | A S |
| [BindRead](../../../backend/extensions/domains/community/relationships/mongo.go#L25) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/community/relationships/mongo.go#L47) | C  / [contentlegacy:88](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L88) |
| [RegisterLists](../../../backend/extensions/domains/community/relationships/extension.go#L34) | A S / [relationships:34](../../../backend/extensions/domains/community/relationships/extension_test.go#L34) |
| [RegisterMutations](../../../backend/extensions/domains/community/relationships/extension.go#L23) | A S / [relationships:31](../../../backend/extensions/domains/community/relationships/extension_test.go#L31) |
| [RegisterRead](../../../backend/extensions/domains/community/relationships/mongo.go#L30) | C  / [nativeidentity:10](../../../backend/tests/compat/testdata/nativeidentity/relationships_test.go#L10) |

### domains/identity/accounts

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindHTTPSources](../../../backend/extensions/domains/identity/accounts/actions.go#L89) | A S |
| [BindPasswords](../../../backend/extensions/domains/identity/accounts/passwords.go#L53) | A S |
| [BindRegistrationSources](../../../backend/extensions/domains/identity/accounts/actions.go#L55) | A S |
| [BindStore](../../../backend/extensions/domains/identity/accounts/persistence.go#L58) | A S |
| [BindSubject](../../../backend/extensions/domains/identity/accounts/persistence.go#L33) | A S / [principals:26](../../../backend/tests/compat/testdata/principals/account.go#L26) |
| [RegisterHTTP](../../../backend/extensions/domains/identity/accounts/actions.go#L70) | D  / [loginfixture:22](../../../backend/tests/compat/testdata/loginfixture/fixture.go#L22) |
| [RegisterIdentifier](../../../backend/extensions/domains/identity/accounts/extension.go#L14) | A S / [accounts:5](../../../backend/tests/compat/testdata/validationfixture/extensions/domains/identity/accounts/extension.go#L5) |
| [RegisterIndexInspections](../../../backend/extensions/domains/identity/accounts/index_maintenance.go#L15) | A D |
| [RegisterPasswords](../../../backend/extensions/domains/identity/accounts/passwords.go#L61) | D  / [accounts:33](../../../backend/extensions/domains/identity/accounts/passwords_test.go#L33) |
| [RegisterRegistration](../../../backend/extensions/domains/identity/accounts/actions.go#L35) | E  |
| [RegisterRepair](../../../backend/extensions/domains/identity/accounts/repair_maintenance.go#L16) | A D |
| [RegisterRetention](../../../backend/extensions/domains/identity/accounts/retention.go#L15) | A D |
| [RegisterSetups](../../../backend/extensions/domains/identity/accounts/persistence.go#L29) | A S |
| [RegisterStore](../../../backend/extensions/domains/identity/accounts/persistence.go#L39) | C  / [identitystorageembed:28](../../../backend/tests/compat/testdata/identitystorageembed/registration_test.go#L28) |

### domains/identity/avatars

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindHTTP](../../../backend/extensions/domains/identity/avatars/extension.go#L29) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/identity/avatars/extension.go#L16) | D  / [avatars:18](../../../backend/extensions/domains/identity/avatars/extension_test.go#L18) |

### domains/identity/invitations

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindClaim](../../../backend/extensions/domains/identity/invitations/extension.go#L49) | A S / [api:10](../../../backend/extensions/domains/identity/invitations/api/claim_test.go#L10) |
| [BindRepository](../../../backend/extensions/domains/identity/invitations/extension.go#L45) | A S |
| [BindSources](../../../backend/extensions/domains/identity/invitations/routes.go#L36) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/identity/invitations/native_embedding.go#L21) | C  / [identitystorageembed:29](../../../backend/tests/compat/testdata/identitystorageembed/registration_test.go#L29) |
| [RegisterIndexInspections](../../../backend/extensions/domains/identity/invitations/index_maintenance.go#L15) | A D |
| [RegisterSetups](../../../backend/extensions/domains/identity/invitations/extension.go#L33) | A S / [invitations:27](../../../backend/extensions/domains/identity/invitations/extension_test.go#L27) |

### domains/identity/profiles

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindAssetInspection](../../../backend/extensions/domains/identity/profiles/asset_uses.go#L10) | A D |
| [BindComposite](../../../backend/extensions/domains/identity/profiles/native_register.go#L17) | A S |
| [BindOperations](../../../backend/extensions/domains/identity/profiles/native_register.go#L32) | A S |
| [BindPublic](../../../backend/extensions/domains/identity/profiles/native_register.go#L43) | A S / [api:16](../../../backend/extensions/domains/identity/profiles/api/public_test.go#L16) |
| [BindRoutes](../../../backend/extensions/domains/identity/profiles/register.go#L61) | A S |
| [BindViewRoutes](../../../backend/extensions/domains/identity/profiles/register.go#L73) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/identity/profiles/extension.go#L64) | C  / [nativeidentity:11](../../../backend/tests/compat/testdata/nativeidentity/profiles_test.go#L11) |
| [RegisterIndexInspections](../../../backend/extensions/domains/identity/profiles/index_maintenance.go#L15) | A D |
| [RegisterNames](../../../backend/extensions/domains/identity/profiles/extension.go#L40) | A S |
| [RegisterRelationshipPrivacy](../../../backend/extensions/domains/identity/profiles/extension.go#L49) | A S |
| [RegisterSeed](../../../backend/extensions/domains/identity/profiles/extension.go#L36) | A S |
| [RegisterSetups](../../../backend/extensions/domains/identity/profiles/extension.go#L32) | A S |

### domains/identity/rbac

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindRepository](../../../backend/extensions/domains/identity/rbac/mongo.go#L64) | A S |
| [RegisterDecision](../../../backend/extensions/domains/identity/rbac/permission.go#L11) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/identity/rbac/mongo.go#L52) | C  / [nativeidentity:15](../../../backend/tests/compat/testdata/nativeidentity/rbac_test.go#L15) |
| [RegisterIndexInspections](../../../backend/extensions/domains/identity/rbac/index_maintenance.go#L15) | A D |
| [RegisterPath](../../../backend/extensions/domains/identity/rbac/path.go#L11) | C  / [nativeidentity:14](../../../backend/tests/compat/testdata/nativeidentity/rbac_test.go#L14) |
| [RegisterRoutes](../../../backend/extensions/domains/identity/rbac/extension.go#L30) | A S |
| [RegisterSetup](../../../backend/extensions/domains/identity/rbac/mongo.go#L29) | A S / [rbac:40](../../../backend/extensions/domains/identity/rbac/extension_test.go#L40) |

### domains/identity/verification

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindDeliveryOps](../../../backend/extensions/domains/identity/verification/delivery_ops.go#L27) | A M |
| [BindDeliveryStore](../../../backend/extensions/domains/identity/verification/mongo.go#L38) | A S |
| [BindFactorStorage](../../../backend/extensions/domains/identity/verification/mongo.go#L25) | A S |
| [BindHTTPSources](../../../backend/extensions/domains/identity/verification/extension.go#L152) | A S / [verification:115](../../../backend/extensions/domains/identity/verification/reliable_mail_test.go#L115) |
| [BindMail](../../../backend/extensions/domains/identity/verification/mail_binding.go#L56) | D  / [verification:52](../../../backend/extensions/domains/identity/verification/mail_binding_test.go#L52) |
| [BindMailSender](../../../backend/extensions/domains/identity/verification/mail_binding.go#L49) | A S |
| [BindMailWait](../../../backend/extensions/domains/identity/verification/embedded_mail.go#L14) | C  / [identitystorageembed:32](../../../backend/tests/compat/testdata/identitystorageembed/registration_test.go#L32) |
| [BindReceiptReview](../../../backend/extensions/domains/identity/verification/delivery_statements.go#L16) | A M |
| [BindReliableMail](../../../backend/extensions/domains/identity/verification/embedded_mail.go#L25) | C  / [identitystorageembed:33](../../../backend/tests/compat/testdata/identitystorageembed/registration_test.go#L33) |
| [BindRuntimeClock](../../../backend/extensions/domains/identity/verification/extension.go#L49) | A S |
| [BindTemplates](../../../backend/extensions/domains/identity/verification/extension.go#L104) | A S / [verification:63](../../../backend/extensions/domains/identity/verification/extension_test.go#L63) |
| [RegisterDeliveryStatements](../../../backend/extensions/domains/identity/verification/delivery_statements.go#L12) | C  / [identitystorageembed:31](../../../backend/tests/compat/testdata/identitystorageembed/registration_test.go#L31) |
| [RegisterHTTP](../../../backend/extensions/domains/identity/verification/extension.go#L133) | E  |
| [RegisterIndexInspections](../../../backend/extensions/domains/identity/verification/index_maintenance.go#L15) | A D |
| [RegisterMail](../../../backend/extensions/domains/identity/verification/extension.go#L129) | B  / [verification:65](../../../backend/extensions/domains/identity/verification/mail_binding.go#L65) |
| [RegisterProof](../../../backend/extensions/domains/identity/verification/extension.go#L61) | A S / [api:13](../../../backend/extensions/domains/identity/verification/api/proofs_test.go#L13) |
| [RegisterResources](../../../backend/extensions/domains/identity/verification/extension.go#L69) | A S / [verification:55](../../../backend/extensions/domains/identity/verification/extension_test.go#L55) |
| [RegisterRetention](../../../backend/extensions/domains/identity/verification/retention.go#L33) | A D |
| [RegisterRuntime](../../../backend/extensions/domains/identity/verification/mongo.go#L28) | C  / [identitystorageembed:30](../../../backend/tests/compat/testdata/identitystorageembed/registration_test.go#L30) |
| [RegisterSetup](../../../backend/extensions/domains/identity/verification/mongo.go#L56) | A S |
| [RegisterTemplates](../../../backend/extensions/domains/identity/verification/extension.go#L95) | D  / [identitystorageembed:78](../../../backend/tests/compat/testdata/identitystorageembed/registration_test.go#L78) |

### domains/library/assets

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindAvatar](../../../backend/extensions/domains/library/assets/extension.go#L20) | A S / [assets:37](../../../backend/extensions/domains/library/assets/extension_test.go#L37) |
| [BindCovers](../../../backend/extensions/domains/library/assets/extension.go#L33) | A S / [assets:41](../../../backend/extensions/domains/library/assets/extension_test.go#L41) |
| [BindStore](../../../backend/extensions/domains/library/assets/store.go#L19) | A S |
| [BindStreams](../../../backend/extensions/domains/library/assets/extension.go#L48) | A S |
| [RegisterReport](../../../backend/extensions/domains/library/assets/store.go#L30) | A D |

### domains/library/favorites

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindPolicyHTTP](../../../backend/extensions/domains/library/favorites/mongo.go#L45) | C  / [contentlegacy:60](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L60) |
| [BindRepository](../../../backend/extensions/domains/library/favorites/mongo.go#L51) | A S / [api:17](../../../backend/extensions/domains/library/favorites/api/repository_test.go#L17) |
| [RegisterHTTP](../../../backend/extensions/domains/library/favorites/mongo.go#L41) | C  / [contentlegacy:56](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L56) |
| [RegisterIndexInspections](../../../backend/extensions/domains/library/favorites/index_maintenance.go#L15) | A D |
| [RegisterSetups](../../../backend/extensions/domains/library/favorites/mongo.go#L36) | A S / [favorites:17](../../../backend/extensions/domains/library/favorites/extension_test.go#L17) |
| [RegisterStoreHTTP](../../../backend/extensions/domains/library/favorites/extension.go#L24) | A S |

### domains/library/history

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindFilter](../../../backend/extensions/domains/library/history/mongo.go#L80) | A S |
| [BindHTTP](../../../backend/extensions/domains/library/history/mongo.go#L89) | C  / [contentlegacy:82](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L82) |
| [BindPolicyHTTP](../../../backend/extensions/domains/library/history/mongo.go#L93) | C  / [contentlegacy:87](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L87) |
| [BindWatch](../../../backend/extensions/domains/library/history/mongo.go#L52) | A S |
| [RegisterFilter](../../../backend/extensions/domains/library/history/extension.go#L42) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/library/history/mongo.go#L85) | C  / [contentlegacy:77](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L77) |
| [RegisterIndexInspections](../../../backend/extensions/domains/library/history/index_maintenance.go#L15) | A D / [historyinspections:21](../../../backend/tests/compat/testdata/historyinspections/fixture.go#L21) |
| [RegisterMerge](../../../backend/extensions/domains/library/history/extension.go#L28) | A S |
| [RegisterSetups](../../../backend/extensions/domains/library/history/mongo.go#L70) | A S / [history:19](../../../backend/extensions/domains/library/history/extension_test.go#L19) |
| [RegisterWatch](../../../backend/extensions/domains/library/history/mongo.go#L35) | C  / [nativeidentity:10](../../../backend/tests/compat/testdata/nativeidentity/history_test.go#L10) |

### domains/site/greeting

| 根函数及定义 | 分类及引用 |
|---|---|
| [RegisterHTTP](../../../backend/extensions/domains/site/greeting/extension.go#L10) | A S / [greeting:16](../../../backend/extensions/domains/site/greeting/extension_test.go#L16) |

### domains/site/probes

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/domains/site/probes/extension.go#L96) | D  / [observationwire:39](../../../backend/tests/compat/testdata/httpobservation/tests/observationwire/probe_panic_test.go#L39) |
| [BindHTTP](../../../backend/extensions/domains/site/probes/extension.go#L88) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/site/probes/extension.go#L107) | D  / [probes:34](../../../backend/extensions/domains/site/probes/extension_test.go#L34) |

### domains/site/stagingsecrets

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindAdmission](../../../backend/extensions/domains/site/stagingsecrets/extension.go#L39) | A S |

### domains/video/comments

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindHTTP](../../../backend/extensions/domains/video/comments/http.go#L42) | C  / [contentlegacy:50](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L50) |
| [BindPage](../../../backend/extensions/domains/video/comments/mongo.go#L32) | A S / [persistence:56](../../../backend/extensions/domains/video/comments/internal/persistence/read_capacity_test.go#L56) |
| [BindStore](../../../backend/extensions/domains/video/comments/mongo.go#L44) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/video/comments/http.go#L37) | C  / [contentlegacy:44](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L44) |
| [RegisterIndexInspections](../../../backend/extensions/domains/video/comments/index_maintenance.go#L15) | A D |
| [RegisterRead](../../../backend/extensions/domains/video/comments/mongo.go#L21) | C  / [contentlegacy:43](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L43) |
| [RegisterRepair](../../../backend/extensions/domains/video/comments/repair_maintenance.go#L16) | A D |
| [RegisterRetention](../../../backend/extensions/domains/video/comments/retention.go#L15) | A D |
| [RegisterSetup](../../../backend/extensions/domains/video/comments/setup.go#L25) | A S / [comments:20](../../../backend/extensions/domains/video/comments/setup_test.go#L20) |
| [RegisterStoreHTTP](../../../backend/extensions/domains/video/comments/extension.go#L27) | A S / [comments:113](../../../backend/extensions/domains/video/comments/visibility_session_test.go#L113) |

### domains/video/danmaku

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindPage](../../../backend/extensions/domains/video/danmaku/mongo.go#L28) | A S / [filterconsumers:47](../../../backend/tests/compat/testdata/filterconsumers/policy_test.go#L47) |
| [BindStore](../../../backend/extensions/domains/video/danmaku/mongo.go#L37) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/video/danmaku/http.go#L33) | C  / [contentlegacy:52](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L52) |
| [RegisterRead](../../../backend/extensions/domains/video/danmaku/mongo.go#L18) | C  / [contentlegacy:51](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L51) |
| [RegisterStoreHTTP](../../../backend/extensions/domains/video/danmaku/extension.go#L26) | A S |

### domains/video/tags

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindHTTP](../../../backend/extensions/domains/video/tags/mongo.go#L77) | C  / [contentlegacy:99](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L99) |
| [BindRepository](../../../backend/extensions/domains/video/tags/mongo.go#L91) | A S |
| [BindSnapshots](../../../backend/extensions/domains/video/tags/mongo.go#L94) | A S / [api:12](../../../backend/extensions/domains/video/tags/api/snapshot_test.go#L12) |
| [RegisterHTTP](../../../backend/extensions/domains/video/tags/mongo.go#L73) | C  / [contentlegacy:94](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L94) |
| [RegisterIndexInspections](../../../backend/extensions/domains/video/tags/index_maintenance.go#L15) | A D |
| [RegisterSetup](../../../backend/extensions/domains/video/tags/mongo.go#L59) | A S |
| [RegisterStoreHTTP](../../../backend/extensions/domains/video/tags/extension.go#L19) | A S |

### domains/video/videos

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindAssetInspection](../../../backend/extensions/domains/video/videos/asset_uses.go#L10) | A D |
| [BindIndexOps](../../../backend/extensions/domains/video/videos/repair_worker.go#L56) | A O |
| [BindIndexWorker](../../../backend/extensions/domains/video/videos/repair_worker.go#L34) | A W |
| [BindInventory](../../../backend/extensions/domains/video/videos/native_index_worker.go#L18) | A OW |
| [BindManagementHTTP](../../../backend/extensions/domains/video/videos/extension.go#L189) | C  / [contentlegacy:112](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L112) |
| [BindManagementRoutes](../../../backend/extensions/domains/video/videos/management_routes.go#L29) | A S |
| [BindManagementSources](../../../backend/extensions/domains/video/videos/extension.go#L195) | C  / [contentlegacy:119](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L119) |
| [BindReadHTTP](../../../backend/extensions/domains/video/videos/extension.go#L153) | C  / [contentlegacy:105](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L105) |
| [BindReadRoutes](../../../backend/extensions/domains/video/videos/read_routes.go#L58) | A S |
| [BindRestorer](../../../backend/extensions/domains/video/videos/native_index_worker.go#L29) | A W |
| [BindTimedRead](../../../backend/extensions/domains/video/videos/extension.go#L115) | E  |
| [BindTransfers](../../../backend/extensions/domains/video/videos/transfer.go#L30) | A S |
| [BindWriter](../../../backend/extensions/domains/video/videos/extension.go#L218) | A S |
| [RegisterIndexInspections](../../../backend/extensions/domains/video/videos/index_maintenance.go#L15) | A D |
| [RegisterIndexIntents](../../../backend/extensions/domains/video/videos/repair_intents.go#L64) | A SOW / [videos:32](../../../backend/extensions/domains/video/videos/repair_intents_test.go#L32) |
| [RegisterIndexPreparation](../../../backend/extensions/domains/video/videos/index_preparation.go#L17) | A S / [videos:37](../../../backend/extensions/domains/video/videos/repair_intents_test.go#L37) |
| [RegisterManagementHTTP](../../../backend/extensions/domains/video/videos/extension.go#L185) | C  / [contentlegacy:106](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L106) |
| [RegisterRead](../../../backend/extensions/domains/video/videos/extension.go#L71) | A S / [api:19](../../../backend/extensions/domains/video/videos/api/views_test.go#L19) |
| [RegisterReadHTTP](../../../backend/extensions/domains/video/videos/extension.go#L138) | C  / [contentlegacy:100](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L100) |
| [RegisterRepair](../../../backend/extensions/domains/video/videos/repair_maintenance.go#L16) | A D |
| [RegisterRetention](../../../backend/extensions/domains/video/videos/retention.go#L15) | A D |
| [RegisterSetup](../../../backend/extensions/domains/video/videos/extension.go#L41) | A S / [videos:15](../../../backend/extensions/domains/video/videos/extension_test.go#L15) |
| [RegisterSubject](../../../backend/extensions/domains/video/videos/extension.go#L52) | A S |

### domains/video/votes

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindVoteReader](../../../backend/extensions/domains/video/votes/mongo.go#L31) | A S |
| [BindVoteWriter](../../../backend/extensions/domains/video/votes/mongo.go#L34) | A S |
| [RegisterHTTP](../../../backend/extensions/domains/video/votes/http.go#L23) | C  / [contentlegacy:121](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L121) |
| [RegisterIndexInspections](../../../backend/extensions/domains/video/votes/index_maintenance.go#L15) | A D |
| [RegisterSetup](../../../backend/extensions/domains/video/votes/setup.go#L25) | A S / [votes:20](../../../backend/extensions/domains/video/votes/setup_test.go#L20) |
| [RegisterStoreHTTP](../../../backend/extensions/domains/video/votes/extension.go#L31) | A S |
| [RegisterSummary](../../../backend/extensions/domains/video/votes/mongo.go#L20) | C  / [contentlegacy:120](../../../backend/tests/compat/testdata/contentlegacy/registration_test.go#L120) |

### integrations/awssecrets

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/integrations/awssecrets/extension.go#L87) | A S / [awssecrets:79](../../../backend/extensions/integrations/awssecrets/channel_test.go#L79) |
| [Register](../../../backend/extensions/integrations/awssecrets/extension.go#L77) | D  / [awssecrets:24](../../../backend/extensions/integrations/awssecrets/extension_test.go#L24) |

### integrations/cfimages

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/integrations/cfimages/extension.go#L45) | D  / [cfimages:37](../../../backend/extensions/integrations/cfimages/reservation_test.go#L37) |
| [BindPlanned](../../../backend/extensions/integrations/cfimages/extension.go#L64) | A S / [api:75](../../../backend/extensions/integrations/cfimages/api/sign_test.go#L75) |
| [BindSources](../../../backend/extensions/integrations/cfimages/extension.go#L54) | B  / [cfimages:65](../../../backend/extensions/integrations/cfimages/extension.go#L65) |
| [Register](../../../backend/extensions/integrations/cfimages/extension.go#L41) | D  / [api:32](../../../backend/extensions/integrations/cfimages/api/sign_test.go#L32) |

### integrations/cfstream

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/integrations/cfstream/extension.go#L29) | B  / [cfstream:39](../../../backend/extensions/integrations/cfstream/extension.go#L39) |
| [BindReservations](../../../backend/extensions/integrations/cfstream/extension.go#L38) | A S |

### integrations/elasticvideo

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/integrations/elasticvideo/extension.go#L25) | D  / [elasticvideo:81](../../../backend/extensions/integrations/elasticvideo/channel_test.go#L81) |
| [BindAccess](../../../backend/extensions/integrations/elasticvideo/access.go#L59) | D  / [elasticvideo:41](../../../backend/extensions/integrations/elasticvideo/rotation_test.go#L41) |
| [BindManaged](../../../backend/extensions/integrations/elasticvideo/access.go#L75) | B  / [elasticvideo:111](../../../backend/extensions/integrations/elasticvideo/access.go#L111) |
| [BindSearch](../../../backend/extensions/integrations/elasticvideo/access.go#L110) | A SW / [elasticvideo:52](../../../backend/extensions/integrations/elasticvideo/neutral_test.go#L52) |
| [Register](../../../backend/extensions/integrations/elasticvideo/extension.go#L21) | D  / [api:33](../../../backend/extensions/integrations/elasticvideo/api/search_test.go#L33) |

### integrations/smtp

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindChannels](../../../backend/extensions/integrations/smtp/extension.go#L34) | A S / [acceptance:46](../../../backend/extensions/integrations/smtp/internal/acceptance/channel_test.go#L46) |
| [Register](../../../backend/extensions/integrations/smtp/extension.go#L26) | D  / [smtp:10](../../../backend/extensions/integrations/smtp/extension_test.go#L10) |

### platform/audit

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindClock](../../../backend/extensions/platform/audit/extension.go#L32) | A S / [audit:27](../../../backend/extensions/platform/audit/extension_test.go#L27) |
| [Register](../../../backend/extensions/platform/audit/extension.go#L22) | D  / [audit:57](../../../backend/extensions/platform/audit/extension_test.go#L57) |

### platform/expression

| 根函数及定义 | 分类及引用 |
|---|---|
| [Register](../../../backend/extensions/platform/expression/extension.go#L23) | A S / [expression:43](../../../backend/extensions/platform/expression/extension_test.go#L43) |

### platform/patterncheck

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/platform/patterncheck/extension.go#L14) | A S |
| [Register](../../../backend/extensions/platform/patterncheck/extension.go#L12) | D  / [patterncheck:8](../../../backend/tests/compat/testdata/validationfixture/extensions/platform/patterncheck/extension.go#L8) |

### platform/sessionguard

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindAdmission](../../../backend/extensions/platform/sessionguard/extension.go#L49) | B  / [sessionguard:39](../../../backend/extensions/platform/sessionguard/extension.go#L39) |
| [BindCookies](../../../backend/extensions/platform/sessionguard/extension.go#L29) | A S |
| [BindProofs](../../../backend/extensions/platform/sessionguard/proofs.go#L42) | A S |
| [Register](../../../backend/extensions/platform/sessionguard/extension.go#L38) | D  / [sessionguard:28](../../../backend/extensions/platform/sessionguard/extension_test.go#L28) |
| [RegisterCookies](../../../backend/extensions/platform/sessionguard/extension.go#L20) | D  / [guardtest:22](../../../backend/tests/compat/testdata/guardtest/fixture.go#L22) |

### platform/validation

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/platform/validation/extension.go#L41) | A S / [validation:45](../../../backend/extensions/platform/validation/work_test.go#L45) |
| [Register](../../../backend/extensions/platform/validation/extension.go#L74) | D  / [validation:9](../../../backend/tests/compat/testdata/validationfixture/extensions/platform/validation/extension.go#L9) |

### platform/webpolicy

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindAdmission](../../../backend/extensions/platform/webpolicy/extension.go#L35) | A S |
| [BindAdmissionClock](../../../backend/extensions/platform/webpolicy/admission.go#L31) | A S |
| [BindBoundedJSON](../../../backend/extensions/platform/webpolicy/json.go#L32) | A S |
| [BindJSON](../../../backend/extensions/platform/webpolicy/json.go#L29) | E  |
| [Register](../../../backend/extensions/platform/webpolicy/extension.go#L22) | D  / [webpolicy:21](../../../backend/extensions/platform/webpolicy/extension_test.go#L21) |
| [RegisterJSON](../../../backend/extensions/platform/webpolicy/json.go#L21) | D  / [wiretest:12](../../../backend/tests/compat/testdata/wiretest/fixture.go#L12) |

### system/auditstore

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindClock](../../../backend/extensions/system/auditstore/extension.go#L30) | A S / [auditstore:28](../../../backend/extensions/system/auditstore/config_test.go#L28) |

### system/config

| 根函数及定义 | 分类及引用 |
|---|---|
| [Register](../../../backend/extensions/system/config/extension.go#L19) | A SDMOW / [config:42](../../../backend/extensions/system/config/extension_test.go#L42) |

### system/dependency

| 根函数及定义 | 分类及引用 |
|---|---|
| [Register](../../../backend/extensions/system/dependency/extension.go#L20) | A SW / [dependency:34](../../../backend/extensions/system/dependency/extension_test.go#L34) |

### system/http

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/system/http/extension.go#L39) | A S / [http:36](../../../backend/extensions/system/http/extension_test.go#L36) |
| [BindLogListener](../../../backend/extensions/system/http/log_control.go#L133) | A S / [http:83](../../../backend/extensions/system/http/log_control_test.go#L83) |
| [RegisterLogControl](../../../backend/extensions/system/http/log_control.go#L67) | B  / [http:138](../../../backend/extensions/system/http/log_control.go#L138) |
| [RegisterMetrics](../../../backend/extensions/system/http/metrics.go#L42) | A S / [http:34](../../../backend/extensions/system/http/metrics_test.go#L34) |

### system/mongo

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/system/mongo/extension.go#L35) | E  |
| [BindMaintenanceReader](../../../backend/extensions/system/mongo/maintenance.go#L10) | A D |
| [Register](../../../backend/extensions/system/mongo/extension.go#L31) | D  / [mongo:137](../../../backend/extensions/system/mongo/extension_test.go#L137) |
| [RegisterAdapters](../../../backend/extensions/system/mongo/adapters.go#L5) | A SW |
| [RegisterPool](../../../backend/extensions/system/mongo/extension.go#L58) | A SDMOW / [mongo:96](../../../backend/extensions/system/mongo/extension_test.go#L96) |
| [RegisterWriteReadiness](../../../backend/extensions/system/mongo/extension.go#L82) | A S / [mongo:102](../../../backend/extensions/system/mongo/extension_test.go#L102) |

### system/mongomaintenance

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindMaintenance](../../../backend/extensions/system/mongomaintenance/extension.go#L48) | A D / [mongomaintenance:39](../../../backend/extensions/system/mongomaintenance/extension_test.go#L39) |
| [BindRepairStep](../../../backend/extensions/system/mongomaintenance/repair.go#L21) | A D |
| [RegisterMaintenance](../../../backend/extensions/system/mongomaintenance/extension.go#L32) | D  / [mongomaintenance:55](../../../backend/extensions/system/mongomaintenance/extension_test.go#L55) |

### system/observability

| 根函数及定义 | 分类及引用 |
|---|---|
| [Register](../../../backend/extensions/system/observability/extension.go#L33) | A S / [tracing:32](../../../backend/extensions/system/observability/internal/tracing/lifecycle_test.go#L32) |

### system/outboundhttp

| 根函数及定义 | 分类及引用 |
|---|---|
| [Bind](../../../backend/extensions/system/outboundhttp/extension.go#L25) | A SW / [outboundhttp:13](../../../backend/extensions/system/outboundhttp/extension_test.go#L13) |

### system/primitives

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindClock](../../../backend/extensions/system/primitives/extension.go#L25) | A SMW / [primitives:50](../../../backend/extensions/system/primitives/extension_test.go#L50) |
| [BindRandom](../../../backend/extensions/system/primitives/extension.go#L35) | A S / [primitives:21](../../../backend/extensions/system/primitives/extension_test.go#L21) |

### system/telemetry

| 根函数及定义 | 分类及引用 |
|---|---|
| [BindManaged](../../../backend/extensions/system/telemetry/control.go#L31) | A S / [telemetry:11](../../../backend/extensions/system/telemetry/control_test.go#L11) |
| [Register](../../../backend/extensions/system/telemetry/extension.go#L15) | D  / [observationwire:218](../../../backend/tests/compat/testdata/httpobservation/tests/observationwire/http_observation_test.go#L218) |

统计为 A 类 150，B 类 6，C 类 38，D 类 24，E 类 5，共 223 个。
