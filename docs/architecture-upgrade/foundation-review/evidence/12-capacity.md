# 批次 12 · 读路径容量与回切

本批以 11 的 Windows/amd64 实物为对照，SHA-256 为 `8cba820078a947511f9489029d0502a7f3f8022b021b0aa962c9af3d651e9e4b`。主库是专用可写副本集，ES 元数据实验使用本机 HTTP 对端。比较使用相同数据、页面和调用次数，区分 Mongo 执行成本、HTTP 客户端收到的字节、Go 分配量与操作系统看到的进程内存。[冻结版本](11-primitives.md) · [负载数据与独立断言](../../../../backend/tests/support/readcapacity/fixture.go) · [可重跑的全发行基准](../../../../backend/tests/compat/read_capacity_test.go)

## 冻结负载和本机开发门禁

每个场景先通过一次完整响应检查，再串行收取 32 次 HTTP 响应。收藏夹、浏览历史、评论各 1,024 条，128 个视频以及一个带 128 条可见评论的会话过滤结果。历史按原更新时间倒序，评论深页取第 12 页、每页 10 条。历史空集合、评论空集合及计数字段的缺省单独测。跨版本时对完整 UTF-8 正文计算 SHA-256，包含字段、顺序、缺省与换行。每次进程都验证就绪及认证写入。为排除目录变动影响，旧版使用同一已冻结二进制。

| 场景 | 响应字节 | 旧二进制三轮后冻结的本机 p95 / p99 上限（毫秒） |
|---|---:|---:|
| 完整收藏夹，128 行 | 12,012 | 9.686 / 13.948 |
| 完整历史，128 行 | 22,807 | 49.894 / 50.442 |
| 屏蔽后的评论深页，10 行 | 2,325 | 106.628 / 107.484 |
| 历史空结果 | 69 | 28.904 / 29.232 |
| 评论空结果 | 97 | 17.370 / 17.824 |

在每个场景上，以旧二进制三次运行中较慢的对应分位数乘 2，再加 2 毫秒，作为这台共享测试机的回归报警线。每轮只有 32 个样本，最近秩 p99 等于当轮最大值。另用 Windows 的进程峰值工作集作进程级门禁，各场景预算为对应旧峰值加 32 MiB。每次重启有自己的峰值，单个进程内的峰值会随此前测试累计。Mongo 扫描、外表全扫、上游命令和返回量使用更直接的逐场景工作量断言。线上 SLO 由实际部署提供。

HTTP 正文对照以 Go 的冻结响应为准。固定网页的历史控制器仍传 `videoTitle` 与 Cookie，评论控制器仍传 `videoId/page/pageSize` 和会话凭据。三个只读参考树的实际 HEAD 与参考登记一致。[参考提交](../../../../.references/AGENTS.md) · [历史调用](../../../../.references/web/composables/api/BrowsingHistory/BrowsingHistoryController.ts) · [评论调用](../../../../.references/web/composables/api/Comment/VideoCommentController.ts)

## 完整列表与原子响应

Go 基准从真实 TLS 入口接收完整正文，计数包括客户端、服务、BSON 转换、编码和 fixture，Mongo 服务进程在统计范围之外。收藏夹基准在同一共 1,024 行的集合中改变单用户拥有的行数。128、512、1,024 行的正文分别为 12,012、48,492、97,182 字节。本机首轮 16 次采样的总分配分别为 895,173、3,342,403、6,489,914 B/op，包含整个客户端和服务端进程。正文增长会增加分配。在本负载下保留原完整应答。若部署的实际最大返回量超出可用内存预算，须在可保留原错误时序的条件下重新量测有界暂存，或协商另一个有分页契约的入口。

原子失败测试先留下 128 行有效数据，再在收藏夹最后一条投影中写入 BSON 可表示、JSON 无法表示的值。响应保持原 HTTP 200、JSON 头与零字节正文。浏览历史额外放入不能转整数的旧视频 ID，同一接口只返回原完整业务失败 JSON。两个用例均未提前写出部分列表。[真实协议回归](../../../../backend/tests/compat/read_capacity_test.go) · [现有 JSON 编码边界](../../../../backend/extensions/platform/webpolicy/internal/codec/write.go) · [接口契约](../../../distill-spec.md)

在仓库根设置 `DOKIDOKI_TEST_MONGODB_URI` 为专用可写副本集，可复跑完整列表测试及基准。

```powershell
.\backend\tools\go.ps1 test -v -count=1 -run '^TestCompleteListFailureIsAtomic$' ./tests/compat
.\backend\tools\go.ps1 test -run '^$' -bench '^BenchmarkCompleteReadCapacity$' -benchtime=32x -count=1 ./tests/compat
.\backend\tools\go.ps1 test -run '^$' -bench '^BenchmarkCompleteFolderGrowth$' -benchtime=16x -count=1 ./tests/compat
```

本机归档为 `backend/.cache/architecture-evidence/foundation-review/12/`。三个独立旧进程的样本位于 `binary-11-run1.json` 至 `binary-11-run3.json`，数值上限在候选测量前固定于 `binary-budget.json`。首个回切脚本误用未支持的音频历史类别，修为原支持的 photo 类别后才收录成功结果。回切脚本位于同目录的 `rollback_test.go` 和 `windows_harness_test.go`，设置 `DOKI_ROLLBACK_EVIDENCE` 为该目录的绝对路径。先用 `DOKI_BASELINE_ONLY=1` 运行 `TestReadCapacityBinaries` 收集旧版，再用 `DOKI_BASELINE_ONLY=0` 验证 11 → 12 → 11 → 12。每个进程读取相同的库并写同一个 photo 类别的历史锚点。隔离演练保留三个旧版基线样本、预先固定的预算和四个候选/回切进程的结果。

## 候选与回切结果

最终 Windows/amd64 候选为 40,234,496 字节，SHA-256 为 `08789d503ae1f77a429e312eaeb3b3cee3189d8ec379acddd214588310ae77fd`。11 → 12 → 11 → 12 四次启动均就绪、认证写入同一个历史主键、正常退出。640 个测量响应与被冻结的字节摘要一致，完整发行的 111 条路由和 5 层管线保持原集合。同机并行压测时，旧回切进程的历史 p99 和新进程的收藏夹 p99 曾超出冻结预算；原始数据保留在 `concurrent-*`。待其他负载退出，用同一实物、同一预算和同一数据配方复测，全数通过。共享机器的尾延迟波动已记录，生产部署需依自身流量定标。

- 同一实例的 24 个并发搜索从 24 笔发现请求降为 1 笔，24 笔业务搜索维持；Linux amd64 真正执行了该扩展的整叶 race 测试。[索引发现、取消及退出](12-elastic.md)
- 评论深页检查文档数 4,768 → 1,184，投票关联外表全扫 16 → 0。只读账号、旧索引冲突和中途取消分别有实际证据。[五类 Mongo 读取](12-read-capacity.md)
- 601 个账户、四并发、20 次全员轮换，提交 20 次，事务写错误由 74 次降为 0。排队后失去角色或会话按已批准的严格策略拒绝；等待结束复核不重复扣来源预算。[权限、事务与峰值内存](12-hint-capacity.md)

[全景预览](../panorama.md) · [实施批次](../implementation.md) · [共同门禁](../gates.md)
