# 批次 14 · 视频审核、删除与索引恢复

审核和删除仍同步返回结果。只有原索引协议已经确认、业务事务成功提交，正常 HTTP 请求才收到原成功正文。新增的意图行保存“需要按主库复核该 KVID”这一事实。测试实际结束一个已将 PUT 送达本地搜索对端的服务器进程，确认旧版服务器可以接手同库，新版 worker 能撤销中断操作留下的搜索可见性。[HTTP 契约](../../../distill-spec.md) · [全发行视频管理验收](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/httpapi/moderation_test.go)

## 在线调用与兼容路径

1. 原路由仍是 `POST /video/pending/approved` 和 `DELETE /video/delete`。原 Guard 依次检查路径、输入、UID 会话及写请求来源，域内事务以 UID/token 复核操作人。删除仍只接受已公开视频，检查上传者，归档被锁定的完整 BSON 文档。未通过这些步骤的请求不会产生索引意图或远端写入。固定网页在成功响应后更新视图，控制台没有核实到同一路由调用。[HTTP 所有者](../../../../backend/extensions/domains/video/videos/internal/httpapi/moderation.go) · [归档检查](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/archive.go) · [固定网页调用](../../../../.references/web/composables/api/Video/VideoController.ts) · [固定实现与提交](../../../../.references/AGENTS.md)
2. 事务按原规则锁定并准备视频变更。实际向 ES 发起调用前，full 中的 `domains.videos.management-http` 通过选中的 `videos.index-intents@1` 在本事务写入该 KVID 的 fence，再向另一集合独立多数派登记新代。两种写入分别落到 `video-index-fences` 和 `video-index-repairs`。后者拥有独立 Mongo 会话，主事务日后回滚时仍可见。若未获登记确认，回滚主事务，沿原 HTTP 失败正文返回。驱动真正重试回调时再次领取新代。[管理接线](../../../../backend/extensions/domains/video/videos/extension.go) · [同步用例](../../../../backend/extensions/domains/video/videos/internal/publication/review.go) · [账本与 fence](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/indexrepair/ledger.go)
3. 普通审批仍发 `PUT /{index}/_doc/{KVID}?refresh=true`，核对 `created/updated/noop`。删除仍通过 `POST /{index}/_delete_by_query?refresh=true` 按 `kvid` 清理，包括历史上使用其他文档 ID 的记录，并检查 deleted、timed_out 和 failures。成功后才退出原事务。额外的按代确认属于记账工作；若业务已经提交而记账确认未到达，调用者仍得到原成功结果，持久工单留给恢复路径处理。[原索引文档](../../../../backend/extensions/domains/video/videos/internal/publication/index_document.go) · [PUT 确认](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/index/put.go) · [删除确认](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/index/delete.go)
4. 已尝试远端调用但业务失败或提交确认丢失时，保留原三秒即时核对。该核对脱离原请求的取消，保留请求关联，读取已提交事实，再执行同一套索引投影。其结果并不确认原先不确定的代。迟到或失去所属代的操作请求再次核对；新代确认与工作者令牌均受账本约束。已没有视频时同样在真实事务中写 KVID fence，再执行按 kvid 删除。[统一核对](../../../../backend/extensions/domains/video/videos/internal/publication/reconcile.go) · [事务锁与已提交上下文](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/moderation.go) · [HTTP 取消关联回归](../../../../backend/tests/compat/video_reconciliation_test.go)
5. 原有 `RegisterManagementHTTP`、`BindManagementHTTP`、`BindManagementSources` 签名继续可用，旧嵌入者可沿原同步路径运行。full 使用 `BindReliableManagement`。已加入外层 Mongo 事务的嵌入调用即使自己的回调成功，也须将工单留给独立复核，因为外层调用者稍后仍可回滚。当前原始 Mongo 提供者能明确区分该情形；对不提供事务所有权证明的替代者也不提前确认。[发行选集](../../../../backend/extensions/catalog/serverfull/profile.json) · [真实外层回滚](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/publication/durable_review_test.go)

单凭 Mongo 代际无法限制已在 ES 对端受理的旧 HTTP 请求。当前协议的删除按查询覆盖历史任意文档 ID。测试特意让旧 PUT 在较新的审批及删除均已成功后才由对端实际执行，使搜索短时错误地再现视频。此时主文档已经不存在，保留的 clean 账本行仍能被库存巡检重新纳入。新工作者在所属代校验后读取主库，删除迟到的索引文档，最终归档和搜索可见性一致。恢复能力依赖 worker 继续运行、库存覆盖该键、数据库与 ES 可用。缺失主文档也缺失任何归档或账本的外来 ES 孤立键，不在本次以 Mongo 为事实源的可枚举范围内。[迟到请求回归](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/publication/durable_review_test.go) · [库存来源](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexworker/inventory.go)

## 实际回归覆盖

| 检查 | 已观察结果 |
|---|---|
| `TestIndexWriteRequiresActorVideoAndDurableAcknowledgement` | 错 token、缺视频、待审视频不允许删除。这三条及标记存储故障均没有 ES 调用；失败变更没有提交 fence、没有暴露错误正文。 |
| `TestDurableIntentSurvivesBothProcessExitWindows` | 分别在标记已落库且远端未执行、远端已执行且事务未提交的回调边缘中断。实际 Mongo 事务均回滚，waiting 工单独立存活。另一个服务实例可从主库重新投影。 |
| `TestTransactionRetryUsesFreshIntentAndConfirmsCommittedGeneration` | 使用真实 Mongo 事务重试，第一次远端尝试的代为 1，第二次为 2。在两次 ES 调用处，独立主读都仍见待审视频，且已能读取本次 waiting 工单。只在事务成功后确认第 2 代。 |
| `TestEmbeddingOuterTransactionCannotConfirmBeforeCallerCommits`、`TestLostCommitAcknowledgementKeepsReceiptAfterImmediateTruthRead` | 前者真实回滚外层事务后保留 waiting。后者分别在审核、删除已提交后模拟丢失应答，HTTP 层继续返回原失败，审计为 unconfirmed，即时核对按真实已提交方向发请求，工单保留。 |
| `TestLateRemoteWriteIsCorrectedAfterNewerDeletionAndTombstoneRecheck` | 真实本机 HTTP 对端控制晚到顺序。过期工作者对缺失主视频的键无法调用 ES 或确认新代。库存重新登记后，远端最终不可见，归档旧字段保留。 |
| `TestVideoManagementMongo`、`TestSearchIndexProtocol`、`TestMutationRequiresCompleteAcknowledgement`、`TestCanceledVideoApprovalRetainsRequestCorrelation` | 在实际 full、原 Mongo 和本地 ES 协议对端复测原 URL、正文、权限、Cookie、字段、并发审核/删除、响应确认、补偿与请求关联。客户端断开后的即时修复与原入站日志仍只有一个关联 ID。 |

领域原有与新增测试连续三轮通过。独立端到端入口及其原始断言通过。原始记录位于 `backend/.cache/architecture-evidence/foundation-review/14/sync-domain.txt`、`sync-wire.txt`。设置专用可写副本集后可从仓库根执行。[领域专项](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/publication/durable_review_test.go) · [原六种故障时序](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/publication/review_test.go) · [适配器断言](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/index/protocol_test.go)

```powershell
.\backend\tools\go.ps1 test -count=3 -v ./extensions/domains/video/videos/internal/publication
.\backend\tools\go.ps1 test -count=1 -v -run 'TestVideoManagementMongo|TestSearchIndexProtocol|TestMutationRequiresCompleteAcknowledgement|TestCanceledVideoApprovalRetainsRequestCorrelation' ./extensions/domains/video/videos/internal/httpapi ./extensions/integrations/elasticvideo/internal/index ./tests/compat
```

## Windows 实物中断、回切与恢复

在测试独占的认证副本集和本机模拟 ES 上，分别给 HTTP、worker 与只读 status 工具分配身份。私有副本集的 Mongo 事务寿命设为三秒，便于演练进程退出后的失联事务回收。该设置只存在于此临时进程。

| 实物 | SHA-256 |
|---|---|
| 批次 13 HTTP | `ffa776a8d15f0e53d4be61c41dfb1fce3781ccbeecc67f0be8a83cbdf54cb565` |
| 批次 14 HTTP | `ec7adcc47bcc4e80e22a966331592097d460a9af7db230a78b74f3c1de519459` |
| 批次 14 worker | `af7233aa247e4048b1d9ae5b17058a5d7d245be9ab0b873f011b2de33cdad443` |
| 批次 14 ops | `1946bab8392aea4f52bac13b94012db7b747ec41b9ffdfa4fd039be1df6ebf27` |

- 14 HTTP 已完成就绪并验证原账户。它审核第一个视频时，本地 ES 先应用 PUT，再阻塞其应答。独立 Mongo 读同时看到原待审状态与一个 waiting 意图。此时结束测试拥有的 HTTP 子进程，退出码为 1，调用端没有收到成功结果。
- 13 HTTP 接同一个库，仍通过 `/readyz`，同一账户的 `/user/self` 正文逐字节相同。13 正常批准第二个视频并收到 ES 成功，没有登记 14 的意图。演练随后从本地模拟 ES 移除此条已发布文档，验证库存能找回旧版未记账的键。
- 13 仍提供服务时启动 14 worker。它通过已有持久意图让第一个视频从 ES 消失，通过库存让第二个已发布视频重新可见。在本次样本中，从启动 worker 到两个结果均达成、两个工单皆 clean 耗时 3,589 毫秒。原业务审批没有被重演，第一个视频在 Mongo 中仍待审。worker 与 13 HTTP 均经正常中断信号退出，退出码为 0。
- 只读 ops 的真实 status 进程返回 0，显示 waiting、running、manual 均为 0，clean 为 2。重新启动同一 14 HTTP 实物后，账户正文仍逐字节相同，旧待审视频可正常审批，主库与 ES 均为已发布。14 HTTP 正常排空，退出码为 0。

实物、原始输出、能复跑的 Windows 演练均位于本地 `backend/.cache/architecture-evidence/foundation-review/14/`。使用 `DOKI_ROLLBACK_EVIDENCE` 指定该目录的绝对路径，`DOKIDOKI_TEST_MONGOD_EXE` 指定能创建全新认证副本集的私有本地程序。分别以 `DOKI_SERVER_SHA`、`DOKI_WORKER_SHA`、`DOKI_OPS_SHA` 传入以上三个 14 版本摘要进行校验。只收录去敏的状态、数量、耗时与退出码，见 `crash-rollback.txt`。部署中的恢复时限取决于失联事务回收时间、轮询与库存间隔、积压、网络和上游可用性。

```powershell
.\backend\tools\go.ps1 test -count=1 -v -run '^TestKilledHTTPWithWaitingIntentRollsThroughOldServer$' ./.cache/architecture-evidence/foundation-review/14/crash_rollback_test.go ./.cache/architecture-evidence/foundation-review/14/windows_harness_test.go
```

