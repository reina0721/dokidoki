# 批次 13 · 只读索引和存量数据检查

独立命令 `data-maintenance` 的 `inspect` 模式读取数据库主节点，输出一份 JSON 报告。12 个域在 `mongo.inspections@1` 声明 49 项，覆盖现行 setup 的唯一约束与读取索引，以及旧观看日期复合唯一键。服务进程与维护进程各用自己的选集。维护发行没有选入 12 个启动 setup，检查期间不会补建索引、修序列、建立账本或修改业务文档。[维护选集](../../../../backend/extensions/catalog/datamaintain/profile.json) · [发行断言](../../../../backend/extensions/catalog/datamaintain/catalog_test.go) · [只读执行入口](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/system/mongomaintenance/internal/diagnostics/inspect.go)

## 每项检查归谁

| 所有者 | 项数 | 集合与约束 |
|---|---:|---|
| [rbac](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/rbac/index_maintenance.go) | 4 | API 路径与路径 UUID、角色名与角色 UUID，各为单字段唯一。 |
| [accounts](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/index_maintenance.go) | 5 | 账号 UUID、uid、email、emailLowerCase、token 的唯一约束。 |
| [profiles](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/index_maintenance.go) | 5 | 资料 UUID、uid、username，设置 UUID、uid。 |
| [invitations](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/invitations/index_maintenance.go) | 1 | 邀请码唯一。 |
| [verification](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/index_maintenance.go) | 7 | 两种邮件码的身份与生成时间唯一约束，以及 TOTP 的 otpAuth 和 (UUID, secret) 唯一约束。 |
| [blocking](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/index_maintenance.go) | 3 | 创建时间、规则与反向匹配、按操作者和类型的时间倒序。 |
| [videos](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/index_maintenance.go) | 3 | 在用和归档视频号、待审状态；同时统计原编辑时间的 BSON 类型。 |
| [tags](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags/index_maintenance.go) | 2 | 标签号、嵌套标签名的多键唯一约束。 |
| [votes](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/votes/index_maintenance.go) | 6 | 正反两表的 (videoId, UUID) 唯一约束及 UUID、videoId 两种读取索引。 |
| [history](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/index_maintenance.go) | 6 | 观看表的四个单字段索引，历史 (UUID, videoId, watchDate) 唯一约束，浏览列表 (uid, category)。同时统计浏览表 id 与 lastUpdateDateTime 的类型。 |
| [comments](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/index_maintenance.go) | 5 | 在用与归档的 commentRoute 唯一键、评论列表、两张投票表按评论和用户匹配有效标记；另统计在用评论的 voteRevision。 |
| [favorites](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/index_maintenance.go) | 2 | 收藏夹编号唯一、按创建人读完整列表。 |

每个声明包含稳定 ID、固定集合名和有序键。等值谓词使用 `Sort=0`，排序键使用 `1/-1`。域还可声明只统计 BSON 类型的字段。新的诊断只需域贡献与相应维护 profile，既有 HTTP 选集与 setup 接口按原方式工作。协议只接收静态标识，不接收用户提交的过滤表达式或任意 Mongo 命令。[维护协议](../../../../backend/contracts/infra/maintenance/index.go) · [命令装配](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/maintenance/run.go)

## 如何解读报告

每行含 `id,class,count`，类型分布另有 `field,type`。行按稳定 ID、分类、字段和类型排序。索引名称可由部署者任意指定，报告只计数自定义命名的匹配项。原名、partial 条件值、重复键值、文档 ID、凭据和数据库错误正文均不进入输出。

| 结果 | 解释与处理 |
|---|---|
| `collection.missing`、`index.missing-definition` | 首项说明该集合未读取到索引清单；后者表示未找到满足声明的普通键集合与唯一属性。可能存在较长前缀索引可供读取，或同字段的非唯一索引。结合本 ID 的后续分类判断。 |
| `index.same-fields / wider / short-prefix / reordered / custom-name / descending / mixed-directions` | 分别统计同组字段、较宽索引、仅覆盖部分前缀、字段顺序变化、自定义名称以及方向。单纯改变名称或升降序不破坏同一组字段的唯一性；字段顺序不同也会单列，原有 setup 仍按其已有规则核对有序字段。 |
| `constraint.full-unique / no-full-unique` | 完整、非稀疏、简单排序规则的唯一索引能证明所有文档受同一约束。缺少该完整约束时，数据库可能仍对部分行或按不同排序规则执行唯一校验。隐藏完整唯一索引继续约束写入。 |
| `index.sparse / partial / hidden / non-simple-collation / non-unique / special-key` | 分项给出受限条件；同一索引可以贡献多项。哈希等特殊键不能直接按普通有序索引证明所声明的查询形状。 |
| `query.candidate / no-full-candidate / reverse-scan / sort-mismatch` | 检查可见性、完整覆盖、等值前缀和排序后缀。等值字段可交换位置，排序字段必须成组同向或整体反向；混合符号不一致会报告 sort-mismatch。有可用候选仍需结合真实谓词、统计分布、聚合阶段和 `executionStats` 确认实际计划。 |
| `legacy.present / absent` | `history.historical-day` 检查旧 Schema 的 `watchDate`。当前观看写入使用 `watchDateTime`，既有复合唯一键可在跨日时继续约束写入。旧定义缺失适用 legacy.absent，报告不会要求创建它。 |
| `data.documents / bson-type` | 每个集合一次聚合统计所声明路径的类型。类型由 Mongo 的 `$type` 返回，区分 missing、null、int、long、double、string、array 等。字段缺省与 BSON null 分开计数。 |
| `data.unique-enforced / scalar-duplicate-groups / scalar-excess-documents` | 有完整唯一约束时直接报告数据库的保证。否则按简单排序规则在服务端对完整标量键分组；缺省和 null 在普通唯一键比较中合并。两项计数为重复组数，以及各组超过第一行的文档数。数值类型沿 Mongo 的比较语义。 |
| `data.non-scalar-documents / array-duplicate-groups / array-excess-documents / multikey-unchecked` | 遇单字段多键时逐层展开路径，对同一文档的相同键先去重，再统计含数组来源的跨文档重复。支持 string、int、long、decimal、double、bool、date、objectId。含数组的组也可能含已按标量统计的重复文档，两种统计不能直接相加。复合键含数组、空数组/残余嵌套、BSON undefined 等未能证明的形状给出涉及的文档数。 |

索引元数据按集合读取一次，分布聚合一次。只有缺少完整唯一约束才执行重复检查。检测到单字段数组时另做实际多键比较。所有分组都在服务端完成，游标只取固定汇总；禁用磁盘溢写并继承调用方取消。高基数旧库可能触及数据库内存上限，届时命令返回固定错误并放弃整份报告。单次检查跨集合依次读取，并发业务写入可能改变两个读命令之间的分布；修复决策应以稳定窗口内的复核结果为依据。[元数据判定](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/system/mongomaintenance/internal/diagnostics/metadata.go) · [重复与类型分布](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/system/mongomaintenance/internal/diagnostics/data.go) · [真实查询容量对照](12-read-capacity.md)

## 实测与复现

- 专用 MongoDB 8.0.38 副本集的 10 个集合状态覆盖完整唯一、混合方向自定义名、hidden、sparse、partial、特殊 collation、较短前缀、反向排序、排序符号不匹配、重排及哈希键。含同名私密哨兵的元数据与业务值均未出现在报告。驱动监视器记录每个集合一次 `listIndexes`，扫描只允许 `aggregate/getMore/killCursors`。连续两次检查报告相同。[实库分类测试](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/system/mongomaintenance/internal/diagnostics/inspect_test.go)
- 放入两个文档共享同一标签名，一个文档内另有重复名，一个旧文档的嵌套数组为空。只读扫描报告跨文档重复一组、多余文档一份、未能证明的文档一份。再由有写权限的对照端建唯一索引，Mongo 确认重复键冲突。[合法多键与历史空数组](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/system/mongomaintenance/internal/diagnostics/multikey_test.go)
- 另建带认证的临时单节点副本集，以仅有该库 `read` 的用户运行真实 history 域贡献。旧自定义复合唯一键原样保留，报告区分 `watchDate` 缺失、`watchDateTime` 为 long，以及浏览 id 混有 int/string。同一身份执行 insert、createIndex 均由 Mongo 以 13 拒绝。访问无权读取的另一库得到固定拒绝错误，没有半份报告。[读角色与历史库](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/system/mongomaintenance/internal/diagnostics/access_test.go)

从仓库根使用专用可写副本集作为 `DOKIDOKI_TEST_MONGODB_URI`，如本机 `mongod` 不在 PATH，则把 `DOKIDOKI_TEST_MONGOD_EXE` 指向可执行文件。认证测试自行创建与回收临时实例。此套专项各运行两轮。

```powershell
.\backend\tools\go.ps1 -C contracts test -count=1 -run '^TestIndexDeclaration' ./infra/maintenance
.\backend\tools\go.ps1 -C extensions test -p 1 -count=2 -v ./system/mongomaintenance/internal/diagnostics
```

运行实际检查时，以部署方提供的业务库只读凭据配置维护进程的 Mongo 私有配置，选择 `MONGO_MAINTENANCE_MODE=inspect`，从仓库根使用 `.\backend\tools\go.ps1 run ./cmd/data-maintenance`。所选集合需要读取数据和索引清单的权限，生成的报告可按声明 ID 定位到本页所属叶。本机脱敏测试记录存于 `backend/.cache/architecture-evidence/foundation-review/13/index-tests.txt` 与 `index-contract.txt`。[命令入口](../../../../backend/cmd/data-maintenance/main.go) · [维护进程](../../../../backend/extensions/catalog/datamaintain/run.go)
