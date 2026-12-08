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
| **系统逻辑角色（`Bindings`）** | `config`、`default`、`jobs`、`audit`、`cache`、`blob`、`pubsub`、`search` | 将控制面配置、默认业务数据、异步队列、安全审计、缓存协调、对象文件、消息背板与检索引擎分离至独立物理实例。 |
| **按域与按叶覆盖** | `groups[<group>]`、`extensions[<manifestID>]`（及 `domainBlobs`、`domainSearch`） | 结构化数据槽按 `extensions[manifestID] -> groups[group] -> default` 三级优先级解析；对象与检索槽同样支持按业务域独立拆库。 |

### 2. 单机零配置启动与无状态集群模式

| 运行模式（`CLUSTER_MODE`） | 启动前置条件 | 物理隔离与安全约束 |
|---|---|---|
| `single_node`（默认） | **零环境变量、零外部服务** | 自动在 `DATA_DIR`（默认 `./data`）下创建四份物理隔离的 WAL 模式 SQLite 文件（`control.db`、`data.db`、`jobs.db`、`audit.db`）、`0600` 权限主密钥 `master.key` 与本地对象目录 `blobs/`，配合进程内存缓存/背板与内置检索运行全量业务与管理后台。 |
| `stateless_ha` | 指定共享 `ConfigStore` 引导连接与显式 `CONFIG_MASTER_KEY` | 启动预检与运行期 Console API（`PUT /stores/{storeId}`、`PUT /bindings`）对全体角色、域组与扩展槽位执行 fail-closed 校验，拒绝注册或绑定任何 `locality: embedded_local` 端点（返回 `422 runtimeconfig.cluster_local_store_forbidden`）。 |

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
| **单调序列** | `NextSequence(ctx, key)`、`EnsureSequenceAtLeast(ctx, key, floor)` | 序列命名空间按扩展 `owner` 隔离；当 `floor <= 0` 时，三路驱动均执行纯只读查询（未初始化返回 `0`），不触发写操作或隐式建表，供只读运维身份执行 `datamaintain plan/verify`。 |

---

## 三、扩展动态配置与存储绑定契约

### 1. Tier-0 最小引导锁与全量动态配置

[`contracts/infra/config/config.go`](../../contracts/infra/config/config.go) 中的 `DefaultLocalKeyPatterns()` 默认仅锁定三项 Tier-0 自举键：

- `bootstrap.config_store.*`
- `bootstrap.master_key`
- `bootstrap.cluster_mode`

除上述自举指针与进程监听套接字外，存储实例注册表（`store.*`）、角色与业务域槽位绑定（`storage.*`）、平台安全策略（`platform.webpolicy`）、19 路外部上游集成（`integrations.<leaf>`）及 30 余个业务域动态参数共 **49 个 `runtimecfg.schemas@1` 命名空间**均可在运行期通过管理后台动态读写、乐观锁校验（`expectedVersion`）与按版本审计回滚。

### 2. 凭据信封加密与多副本无缺口同步

- **敏感字段静态加密**：Schema 中标记 `Sensitive: true` 的字段及存储拓扑中的数据库密码、Bearer 令牌与私钥，在写入 [`system/controlconfig`](../../extensions/system/controlconfig/extension.json) 前使用 `CONFIG_MASTER_KEY` 执行 AES-256-GCM 信封加密（绑定 `namespace/field` 作为 AAD）；所有 `GET` 管理接口固定返回脱敏占位，更新请求未重传敏感字段时自动保留原密文。
- **跨节点变更收敛**：每次配置或拓扑变更在同一控制库事务内递增 `change_seq`；多副本节点通过引擎实时通知（PostgreSQL `LISTEN/NOTIFY`、MongoDB `ChangeStream` 或 `integrations/pubsub` 唤醒通道）结合水位追赶（`change_seq > appliedSeq`）与周期反熵轮询刷新本地 `runtimecfg.Snapshot[T]`（`atomic.Pointer` 无锁读取）及 `DynamicRouter`。

---

## 四、运行期无停机热切换与跨引擎在线迁移

管理端接口定义见 [`domains/site/runtimeconfig`](../../extensions/domains/site/runtimeconfig/README.md)（`/api/v1/admin/runtime-config/{topology,stores/probe,stores/{storeId},bindings,migrations*}`）：

1. **连通性预探测（`POST /stores/probe`）**：按目标 `driver` 调度已注册的 `storage.probers@1` 执行真实握手、版本识别与延迟测量，不污染当前活跃连接池。
2. **引用计数代际热切换（`EpochPool`）**：
   - 拓扑绑定变更下发后，协调器先在后台打开目标存储新连接池、完成 `Ping` 与所属扩展 `EnsureSchema` 预热；若预热失败则中止切换并保留原代际服务，上报 `LastSwapError`。
   - 预热成功后原子替换活跃代际指针；新请求立即路由至新代际，旧代际进入 `draining` 状态直至所有已固定（Pinned）的在途请求与本地事务归零后异步关闭。
3. **非空库防误切与五阶段在线跨引擎迁移（`POST /migrations`）**：
   - 直接调用 `PUT /bindings` 重绑已存有业务记录的作用域且未显式声明覆盖时，返回 `409 runtimeconfig.migration_required` 防止误切导致数据不可见。
   - 在线迁移器支持任意驱动组合（如单机 `sqlite` → 生产 `postgresql` 或 `mongodb`，以及反向回迁），按五阶段推进：
     1. `copying`：在目标库建表/建索引并按批流式全量复制文档与当前序列水位（源库保持正常读写）；
     2. `freezing`：仅对被迁移作用域施加短暂写冻结屏障（读请求与其他业务域不受影响），补齐增量写入并清理目标库陈旧主键；
     3. `verifying`：逐集合比对有效文档计数与规范化 JSON 流式 SHA-256 校验和，不一致立即中止并恢复源库读写；
     4. `completed`：校验一致后持久化新拓扑绑定、原子切流至目标池并解除写冻结。

---

## 五、单域本地事务边界与事务发件箱（`eventbus`）

1. **跨叶共享事务禁令**：
   - 每个扩展叶的 `Store.WithinTx` 绑定自身 `ManifestID` 所有权标签；任何尝试跨业务叶复用外层数据库事务的调用均由归属防火墙拒绝并返回 `transaction.ErrCrossOwnerTransaction`（允许将不同业务域拆至不同物理数据库或不同数据库引擎而不破环事务语义）。
   - 同步跨叶写调用（如媒体资产 `Attach`/`Detach` 或账号注册串联）必须在调用方本地 `WithinTx` 提交之外执行，并通过幂等补偿回滚处理失败分支，同时避免单文件 SQLite 下的单写者锁自死锁。
2. **事务发件箱与幂等消费（[`extensions/system/eventbus`](../../extensions/system/eventbus/extension.json)）**：
   - 生产者通过 `eventbus.publisher@1` 在自身 `WithinTx` 本地事务内将领域事件原子写入同库 `_outbox_events` 集合；
   - 后台中继器通过多副本安全的 `FindOneAndUpdate` 原子租约抢占待投递事件，分发至进程内订阅者并可选经 `eventbus.wakeup-broker@1` 唤醒其他副本；
   - 消费者侧依托 `_inbox_processed`（按 `(subscriber, eventId)` 唯一键去重）保证至少一次投递下的业务幂等，超限失败事件携带最后错误摘要转入 `dead_letter` 状态待查。

---

[← 上一篇：多语言与表达](i18n-and-expression.md) · [文档首页](../README.md) · [下一篇：业务域目录 →](domain-catalog.md)
