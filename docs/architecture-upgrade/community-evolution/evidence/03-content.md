# 批次 3 · 社区、视频与个人资料库的业务结果

[批次顺序](../rollout.md) · [兼容底账](../wire-inventory.md) · [批次 0 内容金样](00-content.md)

## 业务结果和实际消费者

| 叶 | 用例保留的事实 | HTTP 兼容行为 |
|---|---|---|
| feed | 区分关注来源与分组来源、作者查询异常、无作者、视频读取异常和总匹配数 | 两种无作者原因和两种查询失败仍分别生成对象型 `isLonely`。有匹配视频但缺上传者资料时，计数可以大于返回行数。[查询](../../../../backend/extensions/domains/community/feed/internal/content/query.go) |
| blocking | 输入、模式安全、写入、本人、缺用户、凭据、配额、重复及依赖失败均有明确分支。存储使用本叶的名单查询条件 | 正则新增区分 `unsafeRegex:false/true`，删除不带该字段。未知错误交给既有分类器，避免把供应商错误显示给用户。[写入](../../../../backend/extensions/domains/community/blocking/internal/mutation/change.go) |
| relationships | 区分本人、重复、缺关注、失效会话、来源拒绝、目标不存在、不可见与存储失败 | 缺粉丝列表目标时仍使用历史上的“关注列表”措辞；统计成功时两个 0 均保留。[列表](../../../../backend/extensions/domains/community/relationships/internal/relations/lists.go) |
| feedgroups | 成员限额、随机标识失败、找不到目标、编辑和管理员操作分开返回。执行者持有审核确认与变更事实和审计发射点 | 管理员审核与删除可返回 `success:false` 和历史成功文案，审计分别保留成功、不变、未确认或失败。签名失败和空 URL 保留 204。[审核](../../../../backend/extensions/domains/community/feedgroups/internal/review/commands.go) |
| tags | 本叶登记、按编号查询和名称搜索保留参数、模式、持久化和快照的结果 | 成功回显原始标签名称 JSON。守卫拒绝与参数拒绝原先不同的字段顺序保留。存储记录只持有 BSON 字段。[登记](../../../../backend/extensions/domains/video/tags/internal/catalog/store.go) |
| comments | 发布限制区分发送者、视频、作者、屏蔽读取异常和双方屏蔽方向。投票、归档与列表各自返回结果 | 列表成功零条时省略 count，失败时给 0。管理员归档保留独立文案，手动来源拒绝仍报告业务失败。[列表](../../../../backend/extensions/domains/video/comments/internal/discussion/list.go) |
| danmaku | 发送者、上传者、屏蔽关系、写入与读取各自返回事实。列表读取返回行集与错误，成功发送携带原始输入 | 正常空列表、发送回显和失败字段由本叶适配器渲染。[渲染](../../../../backend/extensions/domains/video/danmaku/internal/httpapi/reply.go) |
| votes | 投票动作、方向、计数与原始错误独立返回。事务仍使用旧写入顺序 | 取消至 0 明确带对应方向计数，重复或未投过的失败省略两个计数。[用例](../../../../backend/extensions/domains/video/votes/internal/ballot/change.go) |
| favorites | 标题、字段、凭据、来源及写入失败各有判定；创建与列表有独立数据结构 | 不合法的可选字段沿用存储错误文案，空列表返回数组。[收藏夹](../../../../backend/extensions/domains/library/favorites/internal/folders/create.go) |
| history | 合并区分目标不符、缺令牌、账号查询、缺 UID、来源和存储失败；过滤保留实际列表 | 请求 `uuid`、合并回显、字符串视频 ID、可缺省 anchor 与列表原样投影。[合并](../../../../backend/extensions/domains/library/history/internal/history/merge.go) |
| videos | 详情返回可见性和独立的观看、历史、关注、票数异常；审核与队列审计在实际用例完成处产生；检索区分索引不可用、零命中、未公开与查询失败 | 详情 GET 的观看／历史时机和成功降级保持原样。审核空队列是已确认的空读取，原 HTTP 仍表示失败。操作员命令独立编码 inventory 和 manual 报告。[详情](../../../../backend/extensions/domains/video/videos/internal/read/detail.go) · [审核](../../../../backend/extensions/domains/video/videos/internal/publication/review.go) · [索引操作](../../../../backend/extensions/domains/video/videos/internal/indexworker/ops.go) |

## 原始响应与反例

独立副本使用 `f3f0be9` 的原始 serverfull，在测试专用副本集的随机数据库中生成并复核 25 个业务分支。基线与新实现分别用时 1.480s、2.528s。通过请求的真实状态码、全部稳定响应头、原始实体与末尾换行逐项匹配；易变 Date 单独验格式。拒绝及只读分支完成后查七张集合，确认均无新记录。预期保存在独立文件，常规测试只读。另将空评论列表金样从 `[]` 改成 `null`，测试报告实体不符，恢复原始文件后 2.865s 通过。[25 分支金样](../../../../backend/tests/compat/testdata/wire/content-outcomes.json) · [真实请求和终态](../../../../backend/tests/compat/content_outcome_test.go)

批次 0 的 111 路匿名金样、59 路带会话与来源的金样、标签键序、匹配视频缺资料、详情登录及历史副作用、TUS 上游决定继续运行。第一个生产叶 feed 在这些既有测试通过后签收，随后以 `c59082b` 接入新增的 25 分支。每个后续生产叶都同时运行两组，另外在 videos 上重放取消审核后的关联号。隔离阶段环境的 Python 别名曾返回 9009；当时运行到的是基线代码，只有在候选差异、源文件和六发行检查均重新核对后才计入下表。

## 生产工作树逐叶签收

每叶先生成并检查 datamaintain、maildeliveryops、minimal、serverfull、videoindexops、videoindexworker，再验证本叶与全部 catalog 包及真实 HTTPS 入口。表内耗时从准备该叶到完成这些检查为止。每行的六发行检查均为 12/12。

| 叶 | 生产提交 | 全部门禁耗时 | HTTP 套件包耗时 |
|---|---|---:|---:|
| community/feed | `7752770` | 44.846s | 8.960s |
| community/blocking | `5f7e3ed` | 26.013s | 8.338s |
| community/relationships | `5825bf1` | 31.776s | 8.358s |
| community/feedgroups | `c383b61` | 29.673s | 9.177s |
| video/tags | `3ef2a51` | 32.204s | 9.039s |
| video/comments | `072f632` | 33.368s | 9.838s |
| video/danmaku | `87dd19c` | 48.428s | 10.893s |
| video/votes | `5d54aaf` | 32.57s | 7.905s |
| library/favorites | `9715641` | 59.622s | 16.542s |
| library/history | `fd5c05a` | 37.326s | 9.331s |
| video/videos | `4362950` | 69.015s | 39.182s |

原始输出位于本地 `backend/.cache/architecture-evidence/community-evolution/03/content-trial/production-*.log`。独立源码、副本反例、回切基线和数据库日志保存在同一受忽略的缓存目录。测试使用仓库专用可写 MongoDB 副本集。

```powershell
.\backend\tools\go.ps1 test -count=1 ./extensions/domains/community/... ./extensions/domains/video/... ./extensions/domains/library/...
.\backend\tools\go.ps1 test -count=1 -v -run '^(TestFullHTTPAnonymousWire|TestContentHTTPMemberWire|TestContentUseCaseOutcomeWire|TestContentTagReplyWireOrder|TestContentFeedMissingProfileWire|TestContentVideoVisitWireAndPersistence|TestContentTUSWireAndUpstream|TestCanceledVideoApprovalRetainsRequestCorrelation)$' ./tests/compat
```
