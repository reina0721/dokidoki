# 批次 12 · Mongo 读路径的扫描量、权限和兼容性

七组读负载复用五个业务所有者的实际存储查询。专用 MongoDB 8.0.38 单节点副本集上，每轮先用既有索引运行，再在同一临时库运行当前 setup。前后使用相同文档、同一个仓储和参数，按顺序深度比较返回的每一行、值、缺省或 null 字段以及总数。两轮独立建库得到相同的文档和索引键检查数。进程级 HTTP 用时、完整响应字节数、内存分配、编码失败和旧二进制回切另有同库记录。[读命令采样](../../../../backend/tests/support/readplan/readplan.go) · [发行容量与回切](12-capacity.md)

## 实测工作量与回归预算

`reads` 统计一次仓储调用实际发出的 `find/aggregate`，其中包含驱动为计数发出的聚合。客户端命令监视器复制本次查询参数，以调用者的原始管线、排序与 collation 单独运行 `explain("executionStats")`。表中文档数和键数汇总执行计划的根统计或输入游标，加上服务端独立列出的关联阶段工作量。一次请求在服务端执行的多个关联不增加客户端命令数。全部表内样本的 `getMore` 为 0。监视器只输出合成负载的计数、耗时和所用索引名。

| 用例与规模 | 返回行 / 符合总数 | reads | 文档检查数 旧 → 新 | 索引键检查数 旧 → 新 | 当前回归上限 文档 / 键 |
|---|---:|---:|---:|---:|---:|
| history/filter，1,024 条历史、32 个用户，标题为大小写不敏感的正则 | 32 | 1 | 1,088 → 96 | 64 → 96 | 96 / 100 |
| favorites，1,024 个收藏夹、32 个创建人 | 32 | 1 | 1,024 → 32 | 0 → 32 | 32 / 32 |
| videos/pending，1,024 个视频，每 32 条有 1 个待审 | 32 | 1 | 1,034 → 42 | 10 → 42 | 64 / 64 |
| block/list，2,048 条规则、8 个操作者，第 1 页每页 8 条 | 8 / 256 | 2 | 64 → 8 | 320 → 264 | 24 / 280 |
| 同一屏蔽主体，第 20 页每页 8 条 | 8 / 256 | 2 | 257 → 9 | 513 → 417 | 24 / 450 |
| 匿名评论，1,024 条评论、4 个视频，第 1 页每页 8 条 | 8 / 256 | 2 | 2,304 → 512 | 256 → 768 | 600 / 800 |
| 已验证评论用户，关键词排除 32 条，反向屏蔽标记，第 20 页每页 8 条 | 8 / 224 | 3 | 4,768 → 1,184 | 673 → 1,185 | 1,300 / 1,300 |

各组锁定表内命令数、返回值等价、当前文档与键上限，要求文档检查数下降且 `$lookup` 阶段报告的外表全扫数为零。评论使用真实规则加载与资料投影，注入的身份替身只给有效会话裁决，因此表内 3 次为规则读取、评论计数、评论列表。规则读取之前的 HTTP 会话校验和 RBAC 由整发行测试覆盖。旧正反投票库各有 128 条非命中记录，每页 8 行导致共 16 次外表全扫，增加查询索引后降为 0。[历史](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/internal/store/read_capacity_test.go) · [收藏夹](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/internal/store/read_capacity_test.go) · [待审视频](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/read_capacity_test.go) · [屏蔽列表](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/internal/store/read_capacity_test.go) · [评论列表](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/read_capacity_test.go)

工作量按本机样本验收。同机还有其他验证进程，两轮中收藏夹的旧耗时为 1.32–2.08 ms，新耗时为 2.61–8.09 ms；有身份评论的旧耗时为 53.10–58.22 ms，新耗时为 51.49–53.65 ms。单次耗时和扫描量分别记录。深页仍需跳过前面的索引键，评论仍要算准过滤后的总数、关联资料并按楼层排列；未分页请求与完整结果物化的资源需求随命中规模增长。部署可观察既有 `input.work` 的 page、stored_regex 和 mongo_regex 分类，以及 `mongo.command` 的读命令耗时。本批没有设置线上查询硬阈值。[输入工作量约束](10-input-work.md) · [Mongo 命令分类](../../../../backend/extensions/system/mongo/internal/pool/monitor.go)

## 所有者、兼容与部署核查

- **history** 的 setup 在原观看索引以后补 `browsing-histories(uid, category)`；视频、作者的关联顺序、大小写不敏感标题条件、按更新时间倒序和 BSON 转换失败均沿原查询。[准备函数](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/internal/store/watch_indexes.go) · [查询](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/internal/store/filter.go)
- **favorites** 保留唯一 `favoritesId`，另补 `favorites(creator)`。按同一创建人取完整列表，保留原投影、null 与字段缺省。专项在第一批游标结果送达后取消第一次 `getMore`，真实仓储向上传递 `context.Canceled`。五条读路径也分别验证了调用前取消。[准备函数](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/internal/store/indexes.go) · [完整读取](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/internal/store/folders.go)
- **videos** 保留既有唯一键与序列修复，给在用的 `videos` 添加单字段 `pendingReview`。待审仍按 `editDateTime` 降序；未找到作者时 `uploaderInfo` 保留 null。首页仍先取 100 条，再展开作者并按上传日期排列。专项在新增索引前后逐行核对含缺失作者的首页。[准备函数](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/indexes.go) · [首页与待审兼容](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/read_test.go)
- **blocking** 保留原规则查询和反向关联索引，补 `blocklists(operatorUUID, type, createDateTime)`。用户与类型等值匹配后按时间逆序使用索引。计数先于列表，分页先于资料关联，找不到资料的规则仍返回。[准备函数](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/internal/store/indexes.go) · [列表](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/internal/store/list.go)
- **comments** 保留在用与归档评论的唯一路由。新增 `video-comments(videoId, commentIndex)` 和正反两张评论投票表各自的 `(commentId, UUID, invalidFlag)`。投票表使用普通索引，继续读取既有投票记录。保留过滤后计数、空列表时计数字段省略、其余页的总数、楼层升序与历史投票字段的匹配规则。本批没有为同排序键增加外部契约未定义的次序。[准备函数](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/indexes.go) · [列表与历史数据](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/list_test.go)

五个 setup 保留原单元、准备顺序和必需索引接口。新机械方法 `Adapters.EnsureReadIndex` 只用于非唯一的读加速索引；提供旧接口的嵌入程序继续运行原准备逻辑。既有索引名称、类型和业务文档保持原状。若新建命令收到 Mongo 明确返回的 13（禁止创建）、85/86（现存定义冲突）或 171（存量并行数组），旧查询继续工作。旧必需约束的创建失败、索引清单读取失败、连接错误与取消照常返回。实库用已有同名异定义和平行数组复现 86、171，严格入口返回原码，可选入口保持索引定义不变；认证库验证创建权限与清单权限独立。[索引策略](../../../../backend/extensions/system/mongo/internal/indexes/ensure.go) · [旧库复现](../../../../backend/extensions/system/mongo/internal/indexes/read_test.go)

**部署预算的前提是适用索引存在且实际被选中。** 用有权读取该集合索引清单的身份执行 `db.getCollection("blocklists").getIndexes()` 等只读检查，按本节列出的集合和有序键比对 `key`、`sparse`、`partialFilterExpression`、`hidden`、`collation`。旧普通索引准备机制按字段顺序复用定义，遇同字段的稀疏、部分、隐藏或特殊排序索引时可能跳过创建。进一步用真实查询形状及安全的代表性参数执行 `explain("executionStats")`，核对所用索引与 `totalDocsExamined`、`totalKeysExamined`、关联阶段的 `collectionScans`。启用 Mongo 命令观测时，拒绝创建会留下失败计数；字段级确认使用清单与计划。应由部署方按现存索引、库容量及写入预算评估建立成本；本批没有自动替换、删除或重建线上旧索引。[驱动监视器](../../../../backend/extensions/system/mongo/internal/pool/monitor.go) · [机械适配器](../../../../backend/extensions/system/mongo/api/adapters.go)

**权限实测**使用单独的新建、有认证的单节点副本集。完整发行以该临时业务库的 `readWrite` 凭据完成既有写入型 setup，随后管理端将同一用户降为 `read`。通过同一已启动的 HTTPS 服务比较历史、收藏、待审、屏蔽、评论及超出最后一页的评论，六组响应逐字段相同。用同一只读身份插入和建索引均收到 Mongo 错误码 13。该身份可以列出已授权库的索引，读加速器创建被拒绝后清单中没有该索引；无权列清单的另一库仍返回 13。线上整发行启动所需的原写权限及审计写入的独立权限按各实际部署配置。[完整发行读角色测试](../../../../backend/tests/compat/read_capacity_access_test.go)

## 复现

从仓库根运行，在当前进程中把 `DOKIDOKI_TEST_MONGODB_URI` 指向专用可写副本集。认证实验通过本机的 `mongod` 或显式 `DOKIDOKI_TEST_MONGOD_EXE` 另起临时实例。每项 setup 和角色操作仅作用于测试自有数据库。

```powershell
.\backend\tools\go.ps1 -C extensions test -p 1 -v -count=2 -run 'Test(HistoryRead|FavoritesRead|BlockPageRead|CommentPageRead|PendingRead)Capacity' ./domains/library/history/internal/store ./domains/library/favorites/internal/store ./domains/community/blocking/internal/store ./domains/video/comments/internal/persistence ./domains/video/videos/internal/persistence
.\backend\tools\go.ps1 -C extensions test -count=1 ./system/mongo/internal/indexes
.\backend\tools\go.ps1 test -count=1 -run '^TestCapacityReadsNeedNoWritePrivilegeAfterSetup$' ./tests/compat
```

本机记录在 `backend/.cache/architecture-evidence/foundation-review/12/` 的 `read-plans.txt`、`read-access.txt`、`read-index-conflicts.txt` 和 `read-owner-tests.txt`。前两轮的查询与数据只驻留在测试进程，归档保留计数、索引名称和耗时。
