# 存储拓扑、持久契约与动态控制面规范

[← 上一篇：多语言与表达](i18n-and-expression.md) · [文档首页](../README.md) · [下一篇：业务域目录 →](domain-catalog.md)

后端持久化与基础设施连接遵循两层映射模型：物理连接集中注册于命名存储实例表（Store Registry），业务与系统扩展仅绑定逻辑存储角色（Storage Roles）与引擎无关契约（[`contracts/infra/datastore`](../../contracts/infra/datastore/datastore.go)、[`contracts/infra/eventbus`](../../contracts/infra/eventbus/eventbus.go)、[`contracts/infra/runtimecfg`](../../contracts/infra/runtimecfg/backend.go)），不直接依赖具体数据库或中间件 SDK。

---

## 一、两层存储拓扑与零配置隔离基线

### 1. 命名存储实例与逻辑角色映射

拓扑结构定义于 [`contracts/infra/storage/topology.go`](../../contracts/infra/storage/topology.go)，由零驱动的 [`extensions/system/storage`](../../extensions/system/storage/extension.json) 解析、热广播并持久化：

| 层次 | 模型字段 | 职责与解析顺序 |
|---|---|---|
| **命名存储实例（`Stores`）** | `ID`、`Driver`、`Kind`、`Locality`、`URI`/`Path`、`Database`、认证与 TLS 参数 | 描述一个物理存储端点。支持 `sqlite`、`postgresql`、`mongodb`（结构化数据）、`local`、`s3`（对象存储）、`memory`、`redis`（缓存/限流/发布订阅）、`nats`（发布订阅）、`embedded`、`elasticsearch`、`meilisearch`（检索）。 |
| **自治存储池（`Pools`）** | `ID`、`Kind`、`Primary`、`ReadReplicas`、`Standbys`、`ColdStoreID`、`FallbackReadStoreID` | 将多个物理节点组合为一主多从读写分离数据库池（含写后 2 秒主库粘滞、EWMA 延迟/错误评分与异常副本自动隔离回退主库）或冷热分层/迁移双读懒回填对象存储池。 |
| **系统逻辑角色（`Bindings`）** | `config`、`default`、`jobs`、`audit`、`cache`、`ratelimit`、`blob`、`pubsub`、`search` | 将控制面配置、默认业务数据、异步队列、安全审计、缓存协调、滑动窗口限流（未指定时回退 `cache`）、对象文件、消息背板与检索引擎绑定至物理实例或自治存储池。 |
| **按域与按叶覆盖** | `groups[<group>]`、`extensions[<manifestID>]`（及 `domainBlobs`、`domainSearch`） | 结构化数据槽按 `extensions[manifestID] -> groups[group] -> default` 三级优先级解析；对象与检索槽同样支持按业务域独立拆库。 |

### 2. 单机零配置启动与无状态集群模式

| 运行模式（`CLUSTER_MODE`） | 启动前置条件 | 物理隔离与安全约束 |
|---|---|---|
| `single_node`（默认） | **零环境变量、零外部服务** | 自动在 `DATA_DIR`（默认 `./data`）下创建四份物理隔离的 WAL 模式 SQLite 文件（`control.db`、`data.db`、`jobs.db`、`audit.db`）、`0600` 权限密钥环 `keyring.json`（兼容单密钥 `master.key`）、持久检索目录 `search/` 与本地对象目录 `blobs/`（含持久签名密钥 `.signing.key`）；首次初始化向导或高安控制台切换远端 `config` 控制库时原子写入 `0600` `<DATA_DIR>/bootstrap.json` 信标供全部后端进程汇聚。 |
| `stateless_ha` | 指定共享 `ConfigStore` 引导连接（或共享 `bootstrap.json`）与显式 `CONFIG_MASTER_KEY` | 启动预检与运行期 Console API（`PUT /stores/{storeId}`、`PUT /pools/{poolId}`、`PUT /bindings`）对全体角色、存储池、域组与扩展槽位执行 fail-closed 校验，拒绝注册或绑定任何 `locality: embedded_local` 端点（返回 `422 runtimeconfig.cluster_local_store_forbidden`）。 |

---

## 二、引擎无关结构化持久契约（`datastore`）

### 1. 核心接口与三路对等驱动

所有持久化业务叶、`system/jobs`、`system/auditstore` 与 `system/eventbus` 仅消费 `datastore.store@1` 并向 `datastore.schemas@1` 贡献声明式表/集合定义：

- **协调宿主**：[`extensions/system/datastore`](../../extensions/system/datastore/extension.json) 按编译期注入的 `spi.ConsumerScope{UnitID, ManifestID, Group}` 为每个扩展叶分配作用域隔离的 `datastore.Store` 代理。
- **可插拔驱动**：[`integrations/datastore_sqlite`](../../extensions/integrations/datastore_sqlite/extension.json)（纯 Go `modernc.org/sqlite`）、[`integrations/datastore_postgres`](../../extensions/integrations/datastore_postgres/extension.json)（纯 Go `pgx/v5` JSONB + B-Tree 表达式/部分唯一/GIN 多键索引）与 [`integrations/datastore_mongo`](../../extensions/integrations/datastore_mongo/extension.json)（原生文档驱动）经被动槽 `datastore.drivers@1` 与 `storage.probers@1` 注册。选集 [`serverlite`](../../extensions/catalog/serverlite/profile.json) 不选入 `datastore_mongo`，编译产物零 `mongo-driver` 依赖即可运行全部 64 个业务域。

### 2. 规范结构体标签与查询/变更语义

| 契约维度 | 规范定义 | 跨引擎一致性约束 |
|---|---|---|
| **持久化标签** | `store:"fieldName,omitempty"`、`store:"-"`、`store:",inline"` | 由 [`codec.go`](../../contracts/infra/datastore/codec.go) 统一编解码与由 [`tools/surfacecheck`](../../tools/surfacecheck/README.md) 锁定持久化字段表面；业务域与公共包不出现 `bson:` 或 `db:` 厂商标签。 |
| **主键与时间精度** | 字符串主键 `_id`（默认小写 UUIDv7），`time.Time` 统一归口 UTC 毫秒精度 | 保证 SQLite JSON 文本、PostgreSQL JSONB 与 MongoDB 文档三端排序、游标比较和迁移 SHA-256 摘要逐字节一致。 |
| **声明式索引（`IndexSpec`）** | `Keys`（`Asc`/`Desc`）、`Unique`、`PartialGTZeroFields`、`MultikeyField`、`ExpireAfter`、`RetentionAt` | 唯一冲突在三路驱动中统一映射为 `datastore.ErrDuplicateKey`；`PartialGTZeroFields` 支撑草稿态 `videoId == 0` 免占号与正式号唯一约束；`Inspect` 在三端返回一致的逻辑索引视图。 |
| **过滤、变更与聚合** | `Filter`（比较、逻辑、数组包含、前缀/子串匹配）、`Mutation`（`Set`/`Inc`/`Max`/`AddToSet`/`Pull` 等）、`FindOneAndUpdate` CAS、`BulkWrite`、`AggregateGroup` | 字段路径在编译期与执行前经 `ValidateFieldPath` 白名单校验，阻断操作符注入与原始 SQL 拼接。 |
| **单调序列** | `NextSequence(ctx, key, step)`、`EnsureSequenceAtLeast(ctx, key, floor)` | 序列命名空间按扩展 `owner` 隔离；当 `floor <= 0` 时，三路驱动均执行纯只读查询（未初始化返回 `0`），不触发写操作或隐式建表，供只读运维身份执行 `datamaintain plan/verify`。 |

---

## 三、扩展动态配置与存储绑定契约

### 1. Tier-0 最小引导锁与全量动态配置

[`contracts/infra/config/config.go`](../../contracts/infra/config/config.go) 中的 `DefaultLocalKeyPatterns()` 默认仅锁定三项 Tier-0 自举键：

- `bootstrap.config_store.*`
- `bootstrap.master_key`
- `bootstrap.cluster_mode`

控制面以 `system.topology` 保存实例与绑定。`serverfull` 装配 49 个动态配置命名空间，包括平台、外部集成及业务域配置。管理端通过 `expectedVersion` 检查并发修改，并保留版本历史。

### 2. 凭据信封加密与多副本无缺口同步

- **敏感字段静态加密**：Schema 中标记 `Sensitive: true` 的字段及存储拓扑中的数据库密码、Bearer 令牌与私钥，在写入 [`system/controlconfig`](../../extensions/system/controlconfig/extension.json) 前使用 `CONFIG_MASTER_KEY` 执行 AES-256-GCM 信封加密（绑定 `namespace/field` 作为 AAD）；所有 `GET` 管理接口固定返回脱敏占位，更新请求未重传敏感字段时自动保留原密文。
- **跨节点同步**。控制库在同一事务中写入配置、版本和变更事件。PostgreSQL 使用事务咨询锁串行分配变更序号并将唯一冲突映射为版本冲突，MongoDB 使用无超时的专用变更流客户端监听变更，控制库需要副本集或分片集群。启动时先取水位再加载快照。本地提交、通知与定时轮询均触发按序追赶，扫描游标与收敛水位分离并按命名空间维护待重试集合，单个命名空间应用失败不阻塞功能开关与其他命名空间更新；单次离线命令（`host.Options{OneShot: true}`）仅在 `Init` 阶段加载快照，不启动后台监听与轮询协程。

---

## 四、运行期无停机热切换与跨引擎在线迁移

管理端接口定义见 [`domains/site/runtimeconfig`](../../extensions/domains/site/runtimeconfig/README.md)（`/api/v1/admin/runtime-config/{topology,stores/probe,stores/{storeId},bindings,migrations*}`）：

1. **连通性预探测（`POST /stores/probe`）**：按目标 `driver` 调度已注册的 `storage.probers@1` 执行真实握手、版本识别与延迟测量，不污染当前活跃连接池。
2. **引用计数代际热切换（`contracts/infra/pool.EpochPool`）**：
   - 管理端持久化新绑定前，结构化存储与六路动态基础设施宿主（对象存储、缓存、限流、发布订阅、全文检索、视频检索）统一基于 `contracts/infra/pool` 并通过 `SubscribePrepare` 预打开和探测目标池。任一候选端点预热或探测失败时否决切换并保留旧池；其他节点应用已提交版本失败时保留旧代际并重试。
   - 预热成功后原子替换活跃代际指针；新请求立即路由至新代际，旧代际进入 `draining` 状态直至所有已固定（Pinned）的在途请求与本地事务归零后异步关闭。
3. **跨引擎迁移、全景快照、脱敏克隆与只读数据诊断**
   - 活跃作用域已有文档或序列水位且未启用 `forceNonEmpty` 时，直接改绑受 `409 runtimeconfig.migration_required` 保护。`stateless_ha` 集群模式下通过 `system.migrations` CAS 分布式互斥租约保证同一时刻仅单节点执行迁移，支持后台带宽限速（`throttleBytesPerSec`）、暂停/续传/取消、切流前影子抽检（`shadowVerify`）与切流后 10 分钟一键回退（`rollback`）。
   - 全景备份（`POST /backups`）对控制面配置、各持久化库（SQLite `VACUUM INTO` 在线快照或 `.jsonl.zst` 流）与内容寻址增量对象文件生成带 SHA-256 清单的一致性快照，支持自动演练恢复校验与系统升级前保护钩子；三档环境克隆（`POST /clones`：`skeleton`/`sliced`/`full`）拦截对线上活跃节点的覆盖写入，流式匿名化隐私字段并隔离外部通知与支付通道；只读数据诊断器（`/explorer/*`）强制 `RequireBearerOnly` 并在服务端递归遮蔽敏感字段为 `[REDACTED]`。
   - 同一协调器一次处理一个迁移。`copyOnly=true` 将源记录按主键覆盖到目标并补齐序列下限，保留目标独有记录，不冻结、清理或切流。并发写入期间的单遍复制不提供一致性快照。
   - 常规迁移先准备目标集合及索引，分批复制源数据。共享事件表只迁移所选生产者和消费方的记录。
   - 冻结期等待在途写入结束。迁移共享事件表时，屏障覆盖源端点上的全部写入槽位。迁移器比对每个集合的源端和目标端摘要。仅对摘要不一致的集合再次复制、分批清理所选分区的陈旧记录并复验。冻结时长随扫描量和差异量增加。
   - 校验冻结 `verifyCutoff` 并剔除两端已过期行，覆盖集合名、主键、规范化正文与毫秒对齐的过期时间及 TTL 字段。MongoDB 写入按集合声明的 `RetentionAt` / `ExpireAfter` 规则将对应 TTL 字段转为 BSON DateTime，不额外注入 `expiresAt` 字段。逐条 SHA-512 摘要累加后连同总数计算 SHA-256。所属域声明的序列按源端和目标端的较高值恢复，初始化回调再根据业务记录补足下限。
   - 确认预热、拓扑写入和目标代际激活均成功后，迁移状态才转为 `completed`。所有退出路径均解除本次写冻结。

---

## 五、单域本地事务边界与事务发件箱（`eventbus`）

1. **跨叶共享事务禁令**：
   - 每个扩展叶的 `Store.WithinTx` 绑定自身 `ManifestID` 所有权标签；任何尝试跨业务叶复用外层数据库事务的调用均由归属防火墙拒绝并返回 `transaction.ErrCrossOwnerTransaction`（允许将不同业务域拆至不同物理数据库或不同数据库引擎而不破坏事务语义）。
   - 同步跨叶写调用（如媒体资产 `Attach`/`Detach` 或账号注册串联）必须在调用方本地 `WithinTx` 提交之外执行，并通过幂等补偿回滚处理失败分支，同时避免单文件 SQLite 下的单写者锁自死锁。
2. **事务发件箱与幂等消费（[`extensions/system/eventbus`](../../extensions/system/eventbus/extension.json)）**：
   - 生产者通过 `eventbus.publisher@1` 在自身 `WithinTx` 本地事务内将领域事件原子写入同库 `_outbox_events` 集合；
   - 后台中继器依赖 `system.eventbus.schema` 完成初始化后启动，启动期回填历史 `_inbox_processed` 记录的归属标记；通过多副本安全的 `FindOneAndUpdate` 原子租约抢占待投递事件，分发至进程内订阅者并按生产者当前权威存储结清发件箱状态，可选经 `eventbus.wakeup-broker@1` 唤醒其他副本；
   - 三路驱动按声明建立发件箱和收件箱及其索引。无订阅者匹配的事件进入 `unrouted`，独立统计且不记录投递时间。启用去重时，`_inbox_processed` 的 `(consumer, eventId)` 唯一凭据与处理器对本域的写入在同一事务提交。外部副作用仍需独立幂等。超限失败事件进入 `dead_letter`。

## 六、驱动查询与序列

### SQLite 文档与混合投影列查询

[查询实现](../../extensions/integrations/datastore_sqlite/internal/driver/page.go) · [投影列生成](../../extensions/integrations/datastore_sqlite/internal/driver/projected.go) · [回归测试与基准](../../extensions/integrations/datastore_sqlite/internal/driver/pushdown_test.go)

#### 物理投影列、分页与计数

驱动根据声明式 `IndexSpec` 将单段标量索引字段自动投影为 `_p_<col>` 原生列并建立 B-Tree 索引，建表与升级期自动执行 `ALTER TABLE ADD COLUMN` 与存量回填。`Find` 将标量筛选（优先命中 `_p_*` 物理列）、排序、跳过条数和页长交给 SQLite，并拒绝负数 `Skip`/`Limit`。排序键相同时沿用 `rowid` 插入顺序；UTC RFC3339 排序键去除末尾 `Z` 及多余小数零以与文档契约一致，`UNION ALL` 外层按行序号保持结果顺序。标量二级索引附带零行部分数组/浮点守卫索引以触发 `MULTI-INDEX OR`，复合 `And`/`Or` 条件内的 `_id` 查询沿用主键索引快路径。`FindOne` 和单行更新最多选中一条记录，非插入更新省略逐次过期清理并在唯一冲突时按需重试。`Count` 对可精确判断的条件执行 `COUNT(*)`。

数组路径、异构排序键、非规范时间或无法等价编译的条件可能需要逐条复核。分页查询在同一 SQL 快照中检测歧义，有歧义时重新读取候选并按文档契约先过滤和排序，再截取页面。计数回退时逐行累加。

#### 任务领取

`FindOneAndUpdate` 在写事务内选择并修改同一行。整数尝试次数采用字段间比较。UTC 时间的截止条件使用去除末尾 `Z` 的 RFC3339Nano 键，保留整秒与小数秒的先后关系和纳秒精度。带时区偏移的字符串与毫秒数仍由文档比较器复核。

#### 序列归属

`_dokidoki_sequences` 以 `(owner, seq_key)` 为主键。[迁移扫描](../../extensions/integrations/datastore_sqlite/internal/driver/sequence_scan.go) 按归属和序列键每页读取至多 128 条，关闭游标后执行迁移回调。业务记录删除后，已分配的序列高水位仍随归属迁移。

### PostgreSQL 文档与混合投影列存储

[过滤条件](../../extensions/integrations/datastore_postgres/internal/driver/predicates.go) · [投影列生成](../../extensions/integrations/datastore_postgres/internal/driver/projected.go) · [分页](../../extensions/integrations/datastore_postgres/internal/driver/window.go) · [离线编译测试](../../extensions/integrations/datastore_postgres/internal/driver/window_test.go) · [实库测试与基准](../../extensions/integrations/datastore_postgres/internal/driver/window_postgres_test.go)

#### 物理投影列、分页与计数

与 SQLite 对称，PostgreSQL 驱动将声明式单段标量索引字段自动投影为 `_p_<col>` 物理列并建立原生 B-Tree 索引，与 `_doc` JSONB 列协同存储。顶层标量条件不包裹外层 `COALESCE`，每个标量二级索引伴生零行部分数组守卫索引（`_ga_idx_*`），供规划器以 `BitmapOr` / `Index Scan` 保留 B-Tree 索引命中并维持直接数组成员匹配语义。时间比较保留纳秒精度并限定 `0..9999` 年、严格两位小时与 `1..9` 位小数及合法时区偏移；正则表达式、含数字段的路径（如 `items.0`）及跨数组嵌套路径回退至 Go 复核。

条件可精确判断时，`Find` 通过物化同质性探针与有界分页 CTE 在数据库中排序并截取页面，避免全表 `WindowAgg`；未排序或仅按 `_id` 排序时直出单句查询。`FindOne` 使用 `LIMIT 1`，`Count` 使用 `COUNT(*)`。非插入更新跳过无条件全表过期清理，仅在唯一键撞上过期行时经保存点清理并重试。排序字段含复合值、偏移时间或混合类型时，驱动回到文档比较器排序。复核计数按行累加。

#### 任务领取

任务队列和事务发件箱通过 `SkipLocked` 请求单条领取。数据库按业务优先级排序，以 `_id` 打破平局，并通过 `LIMIT 1 FOR UPDATE SKIP LOCKED` 跳过在途领取。没有可用行时返回 `ErrNotFound`。该选项与插入式更新互斥，仅支持可精确编译的筛选条件。

#### 索引与序列

`_dokidoki_collections.index_directory` 保存逻辑索引名及字段。检查结果以 PostgreSQL 实际存在的索引为准，混合索引的 GIN 部分使用 `_gin` 后缀。序列按 `(owner, seq_key)` 隔离，[扫描器](../../extensions/integrations/datastore_postgres/internal/driver/sequence_scan.go) 在同一归属内按键逐页读取，每页至多 128 条，关闭结果集后再调用迁移回调。

### MongoDB 文档存储

[序列实现](../../extensions/integrations/datastore_mongo/internal/driver/sequences.go) · [副本集测试](../../extensions/integrations/datastore_mongo/internal/driver/sequence_scan_test.go)

#### 迁移建表

[批量准备](../../extensions/integrations/datastore_mongo/internal/driver/migration_schema.go)仅处理迁移计划中按名称去重的集合。MongoDB 最多同时准备四个集合，每个集合合并创建缺失索引。任一操作出错后取消其余操作并等待退出。未提供批量准备能力的引擎按计划顺序逐个建表。

#### 序列归属

`_dokidoki_sequences` 的新记录使用按 `owner`、`key` 排列的嵌入文档作为主键。不同归属可以独立使用同名序列。首次写入继承旧字符串主键的高水位，并在原子更新中取号或抬高下限；多文档事务内并发首次初始化触发重复键冲突时返回可重试的 `datastore.ErrSequenceRace`。只读查询不会创建记录。事务内取号随本地事务提交或回滚。

[迁移扫描](../../extensions/integrations/datastore_mongo/internal/driver/sequences.go) 合并当前归属与旧字符串主键两个有序游标，每批 128 条。同名键只返回较高值。迁移计划按集合声明的序列名称和前缀筛选旧键。

#### 版本切换

切换前停止旧版写入并排空在途事务。旧版仅操作裸键，新版按归属更新，两者并发发号可能重复。回切前同样需要停写，按各归属最高已发值抬高对应的旧键后再恢复旧版进程。

---

[← 上一篇：多语言与表达](i18n-and-expression.md) · [文档首页](../README.md) · [下一篇：业务域目录 →](domain-catalog.md)
