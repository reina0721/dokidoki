# 批 0 · Mongo 发行运行基线

[专题索引](../00-index.md) · [分批门禁](../10-batches-and-gates.md) · [逐路由设计基线](../07a-authenticated-coverage.md)

采自提交 `b5b21ea320bffaa4575b11cf595c19c86957f74f` 的生产源码。测试使用 Go 1.27.4、linux/amd64、`CGO_ENABLED=0` 和 MongoDB 8.0.38 专用副本集。最小权限与恢复用例另起本地授权副本集。每个用例自行播种并独立读回，进程间使用同一测试数据库。

## 运行制品

各目标以 `go build -mod=readonly -buildvcs=false -trimpath` 构建。下列 SHA-256 均已与兼容测试实际启动文件的摘要逐个比对。六份 profile 在当前主机调用 `go run ./tools/extcatalog check -profile NAME` 全部通过，空图另验独立编译闭包。工作区副本在 `backend/.cache/neutrality/batch0/bin/`。

| 真实进程 | SHA-256 |
|---|---|
| `data-maintenance` | `d3a2fe102034d20593459c5f7cb595e5a54818013abbdbc003ee89b0d16ef070` |
| `mail-delivery-ops` | `85454677bc04765fe33670e79f0eb74956b8f5a6261e2bbf4f7d34ff068968b1` |
| `server` | `6ba8ff72733b0f1dcdc7dcec57f8bc9077ca94803ce94208c320f05d576406c6` |
| `video-index-ops` | `58a2f09f811cf20f8cf16a05f9b017c9e6497cb3631e6f1a77bb69481c9203f0` |
| `video-index-worker` | `7a980e801506215b70eb6b3596eed48589062a3660c2ef1f51c121e0fca16be0` |

## L2 实测

| 定向测试 | 顶层通过 | 子测试通过 |
|---|---:|---:|
| 新增债务守卫、空选集闭包 | 2 | 0 |
| TLS 根与隔离子进程环境 | 2 | 0 |
| 发送邮件与二次验证的成功、冷却 | 1 | 0 |
| 远端写、重试代际、提交应答丢失及进程退出窗口 | 3 | 2 |
| HTTP、CLI、权限、并发与恢复 | 30 | 285 |

以上各组失败和跳过均为零。HTTP 匿名样本逐一比较 111 个方法/路径的原始实体与响应头，并用真实 server 进程验证启动和退出。会员不完整输入和具名结果分别复用原 59 与 25 项夹具，旧 JSON 文件逐字节保留。成功分支按独立业务状态构造动态时间、ID、票据的预期值。邮件样本使用生产域 HTTPS 与真实 Mongo，投递端可控；站点机密样本在独立进程对 SDK 生成的请求验签名字段并处理成功和失败响应。

四个 CLI 的 37 项样本锁定输出字节、stdout/stderr 分流与实际退出码。唯一动态日志时间先校验可解析，再替换该字段。测试包含维护只读与修复、未知投递核查、索引人工恢复、硬停 worker 后带新租约接管。库存、业务终态和命令输出分别断言。

[匿名、会员、具名结果金样](../../../../backend/tests/compat/testdata/wire) · [CLI 档案](../../../../backend/tests/compat/testdata/cli) · [身份](../../../../backend/tests/compat/neutrality_identity_community_accounts_test.go) · [社区](../../../../backend/tests/compat/neutrality_identity_community_test.go) · [视频及个人库](../../../../backend/tests/compat/neutrality_content_wire_test.go) · [媒体、搜索与站点](../../../../backend/tests/compat/neutrality_content_providers_test.go) · [邮件](../../../../backend/extensions/domains/identity/verification/adapters/mongo/reliable_mail_test.go)

## 迁移登记与复现

逐项登记 70 个带存储约束的源文件、112 项原生清单边、335 个原生宿主之外的生产直接包导入、73 个未被选集直接指定的根注册函数。每行有责任路径、符号和迁移批。相同总数下换路径、换 owner 或新加直接依赖同样触发守卫。全部 223 个根函数的分类见设计底账。[基线 TSV](../../../../backend/tests/arch/testdata/storage-migration.tsv) · [守卫](../../../../backend/tests/arch/storage_migration_test.go) · [ABI 全表](../01c-root-abi.md)

在 backend 已准备本地 workspace、`DOKIDOKI_TEST_MONGODB_URI` 与 `DOKIDOKI_TEST_MONGOD_EXE` 后，运行下列 L2 选择器。复现中保留 `-count=1` 排除测试结果缓存。

```sh
go test -count=1 ./tests/arch -run '^Test(StorageMigrationInventory|MinimalCompiledSelection)$'
go test -count=1 ./tests/compat/fixtures ./tests/support/testcheckout
go test -count=1 ./extensions/domains/identity/verification -run '^TestNeutralityIdentityMailWire$'
go test -count=1 ./extensions/domains/video/videos/internal/publication -run '^Test(DurableIntentSurvivesBothProcessExitWindows|TransactionRetryUsesFreshIntentAndConfirmsCommittedGeneration|LostCommitAcknowledgementKeepsReceiptAfterImmediateTruthRead)$'
go test -count=1 ./tests/compat -run '^Test(Neutrality.*Wire|FullHTTPAnonymousWire|ContentHTTPMemberWire|ContentUseCaseOutcomeWire|ProductInventoryBeforeStartup|RegistrationWireCredentialsMatchStoredAccount|RBACWireGrantsAndRevocation|ProfileWireReviewAndPersistence|IdentityWireEntitiesAndCookies|FullSiteTOTPRemovalIsSingleUse|ContentFeedMissingProfileWire|ContentTagReplyWireOrder|ServerfullHTTPSAuditFacts|AvatarIssuanceProfileReferenceAndSelectedInventory|ContentTUSWireAndUpstream|CanceledVideoApprovalRetainsRequestCorrelation|DataMaintenanceCommandUsesOnlySelectedDatabaseWork|MailDeliveryReviewCommandHasOnlyReceiptAccess|VideoIndexOperatorAndWorkerRecoverLegacyInventory)$'
```

回滚可直接部署上述源码重建的 Mongo 发行。业务数据、持久化布局、HTTP/CLI 期望以及配置解析均沿用原版。
