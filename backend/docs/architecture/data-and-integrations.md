# 数据存储、安全审计与外部集成

[← 上一篇：单叶自治与具名扩展协议](extension-autonomy.md) · [文档中心](../README.md)

系统对持久化数据库、安全审计账本与十九类外部上游服务实行严格的**所有权封装与故障隔离**：公共契约层不泄露底层驱动类型或云厂商私有词汇，业务域不直接读取他叶集合，出站外部调用全部受独立预算、并发与熔断器管控。

---

## 一、多库存储拓扑、异构存储宿主与单叶私有仓储边界

### 1. 零配置多库存储拓扑、引擎无关持久层与可插拔驱动（`system/storage` + `system/datastore` + `integrations/datastore_*`）
- **零驱动存储编排层（`system/storage`）**：[`extensions/system/storage`](../../extensions/system/storage/extension.json) 不链接任何数据库或中间件驱动 SDK。单机零配置启动时自动在 `DATA_DIR`（默认 `./data`）下合成四份物理隔离的嵌入式 SQLite 文件（`control.db`、`data.db`、`jobs.db`、`audit.db`）、本地对象目录（`blobs/`）、内存缓存/消息背板与内置检索引擎；同时支持 `CONFIG_FILE`、`STORAGE_TOPOLOGY_JSON`、兼容 `DATABASE_*` 以及 Console 运行期动态增删实例与槽位重绑。在 `CLUSTER_MODE=stateless_ha` 下启动期与运行期均强制拒绝任意 `embedded_local` 存储绑定；`system.storage.readiness` 聚合全部活跃存储宿主贡献的 `storage.probes@1`、`storage.probers@1` 与 `storage.slot-reporters@1`，统一暴露 `storage.write-readiness@1` 供 `/readyz` 与 `system.storage.manager` 使用。
- **引擎无关结构化存储协调器（`system/datastore`）**：[`extensions/system/datastore`](../../extensions/system/datastore/extension.json) 不链接任何数据库驱动 SDK，按 `extcatalog` 编译期注入的 `spi.ConsumerScope{UnitID, ManifestID, Group}` 执行 `extensions[manifestID] -> groups[group] -> default` 路由，通过纯标准库抽象 [`contracts/infra/datastore`](../../contracts/infra/datastore/datastore.go) 分发 `datastore.store@1`，并在 `Init` 阶段按 `Order`/`Suborder` 执行各叶贡献的 `datastore.schemas@1`（验收见 [`tests/compat/setup_order_test.go`](../../tests/compat/setup_order_test.go)）。底层统一复用 [`contracts/infra/pool`](../../contracts/infra/pool/epoch.go) 代际引用计数池并支持一主多从 `StoragePool`（写后 2 秒主库因果粘滞、EWMA 延迟评分与异常副本自动隔离回退主库）；[`migrator.go`](../../extensions/system/datastore/internal/coord/migrator.go) 与 [`governance.go`](../../extensions/system/datastore/internal/coord/governance.go) 提供带带宽限速、暂停/续传/回退与影子抽检的跨引擎在线迁移、全景备份快照、三档脱敏环境克隆与服务端强制脱敏的只读数据诊断能力。
- **三路对等可插拔存储驱动（`integrations/datastore_{sqlite,postgres,mongo}`）**：SQLite（纯 Go `modernc.org/sqlite`、WAL 模式、`CGO_ENABLED=0`，[`datastore_sqlite`](../../extensions/integrations/datastore_sqlite/extension.json)）、PostgreSQL（纯 Go `github.com/jackc/pgx/v5`，JSONB + 表达式/部分唯一/GIN 索引，[`datastore_postgres`](../../extensions/integrations/datastore_postgres/extension.json)）与 MongoDB（原生驱动，[`datastore_mongo`](../../extensions/integrations/datastore_mongo/extension.json)）作为完全对等的集成驱动叶经 `datastore.drivers@1` 与 `storage.probers@1` 注入；64 个业务域、9 个平台叶与 `system/{datastore,jobs,auditstore,eventbus}` 零数据库驱动依赖，发行选集 [`serverlite`](../../extensions/catalog/serverlite/profile.json) 在完全移除 `datastore_mongo` 后可运行全部业务能力且二进制依赖闭包内零字节 `mongo-driver`。
- **单叶本地事务防火墙与事务发件箱（`system/eventbus`）**：[`contracts/infra/transaction.Transactor`](../../contracts/infra/transaction/transaction.go) 与 [`contracts/infra/datastore.Store.WithinTx`](../../contracts/infra/datastore/datastore.go) 强制校验事务所有者标签，跨叶嵌套事务立即返回 `transaction.ErrCrossOwnerTransaction`。跨业务域协同统一采用单叶本地原子写 + 事务发件箱（[`extensions/system/eventbus`](../../extensions/system/eventbus/extension.json)，本地 `_outbox_events` 与消费者幂等表 `_inbox_processed`）及补偿 Saga，严禁跨叶共享底层数据库事务。
- **象限 0 独立动态配置控制面（`system/controlconfig`）**：[`extensions/system/controlconfig`](../../extensions/system/controlconfig/extension.json) 独立于业务数据库运行，默认单文件 SQLite（`<DATA_DIR>/control.db`）并自动生成 `0600` 权限静态加密主密钥（`<DATA_DIR>/master.key`），集群模式支持 PostgreSQL（事务内 `pg_notify` + 独立 `LISTEN`）或经 `controlconfig.backends@1` 注入的专用 MongoDB（`ChangeStream`），结合单调 `change_seq` 变更日志、可选 `integrations.pubsub.controlconfig-wakeup` 推送唤醒、断线水位追赶、AES-256-GCM 凭据加密与无锁 `runtimecfg.Snapshot[T]` 为全站与 Console 动态基础设施编排提供热配置底座。

### 2. 跨叶零直读他叶集合原则
- **核心红线**：每个 `datastore` 业务集合有且仅有一个所有者扩展叶（由 [`tests/arch/ownership_test.go`](../../tests/arch/ownership_test.go) 静态核验），**严禁业务叶跨过边界直接查询或关联其他叶的集合**（尤其是严禁任何外部叶直读 `accounts` 的安全凭据集合）。
- **标准协作模式（先本叶裁剪，再窄端口批量水合）**：
  1. 列表查询先在本叶自有集合内完成过滤、确定性排序与分页裁剪（单页上限 `<= 100` 条逻辑主键 `accountId` / `videoUuid`）；
  2. 再通过目标域公开的窄只读批量端口（如 `accounts.directory@1`、`profiles.cards@1`、`videos.author-feed@1`、`blocking.content-policy@1`）做单次有界批量补全；
  3. 仅对确需单次数据库服务端只读聚合的特殊场景，必须在 `internal/projection` 下实现并通过 [`tests/arch/projection_ownership_test.go`](../../tests/arch/projection_ownership_test.go) 的只读静态证明。

---

## 二、持久安全审计与动态日志控制面

1. **高风险裁决点审计（`platform/audit` + `system/auditstore`）**：
   - 登录/凭证变更、RBAC 角色与权限指派、管理审核/清空、受控密钥读取（`site/secrets`）及动态日志调级等高敏操作，在最终业务裁决点显式调用可选 `audit.recorder@1`（声明守卫见 [`tests/arch/audit_declarations_test.go`](../../tests/arch/audit_declarations_test.go)）。
   - [`system/auditstore`](../../extensions/system/auditstore/extension.go) 通过存储拓扑 `audit` 角色槽绑定**独立于业务库的专用审计数据库**（单机默认 `<DATA_DIR>/audit.db`，生产可绑定独立 PostgreSQL 或 MongoDB），按部署配置的保留天数（`AUDIT_RETENTION_DAYS`）建立自动过期策略，并通过只读端口 `audit.reader@1` 隔离审计检索，常规业务管理权限无法越权读取或篡改审计账本。
   - **本机持久卷故障补投**：当审计主库瞬时不可达或写确认未知时，未确认事实立即落盘至本实例独占私有权限的持久卷日志文件（[`journal.go`](../../extensions/system/auditstore/internal/store/journal.go)，Windows/Unix 均强制校验目录与文件私有 ACL），后台重放协程在主库恢复后按唯一事实 ID 幂等补投。
2. **环回 mTLS 动态日志调级**：
   - 仅当显式配置 `LOG_CONTROL_LISTEN` 及服务端证书与专用运维客户端 CA 时，[`system/http`](../../extensions/system/http/extension.go) 在环回地址开启独立双向 TLS 控制端口，支持带租约有效期的运行时日志级别临时上调，到期自动恢复默认级别并全程写入安全审计。

---

## 三、十九大中立外部集成与出站故障隔离

十九个外部集成叶位于 [`extensions/integrations/`](../../extensions/integrations)，按需借用 [`system/outboundhttp`](../../extensions/system/outboundhttp/extension.go) 的受控连接池，并经 [`system/dependency`](../../extensions/system/dependency/extension.go) 施加通道级超时预算、最大并发数（`maxInFlight`）与连续失败半开熔断器（`failures` + `openFor`）：

| 集成扩展叶 | 提供的中立能力端口 | 职责与安全边界 |
|---|---|---|
| [`integrations/imageupload`](../../extensions/integrations/imageupload/extension.json) | `media.image-upload@1` | 按资产域预分配的对象名与有效期向上游申请一次性图片直传 URL；Bearer 凭据严格锁死配置源站，上传数据流由客户端直达存储边缘，**零文件字节流经后端 API**。 |
| [`integrations/videoupload`](../../extensions/integrations/videoupload/extension.json) | `media.resumable-upload@1` | 校验合法正整数文件字节长度，向上游创建 TUS 1.0.0 可续传会话并返回上传地址。 |
| [`integrations/objectstorage`](../../extensions/integrations/objectstorage/extension.json) | `storage.objects@1`、`storage.local-tokens@1` | 标准 S3/R2/MinIO 分片预签名与本机私有磁盘存储双驱动适配；本机驱动签发 HMAC-SHA256 短效令牌交由 `library/mediaedge` 流式收发（跳过通用超时与 1 MiB 请求体上限）。 |
| [`integrations/mediaproc`](../../extensions/integrations/mediaproc/extension.json) | `media.processor@1` | 封装 FFmpeg/FFprobe 多分辨率 CMAF HLS/DASH 转码、HDR 色彩透传、EBU R128 响度均衡、独立纯音频流与多音轨、候选封面抽帧、雪碧图 + WebVTT，以及防解压炸弹图片处理（EXIF 归一、BlurHash、AVIF/WebP、版权水印）。 |
| [`integrations/speechasr`](../../extensions/integrations/speechasr/extension.json) | `asr.transcriber@1` | 可插拔语音识别（本地 CLI / HTTP API）字幕自动转写适配；未配置时优雅降级返回明确不可用状态。 |
| [`integrations/geoip`](../../extensions/integrations/geoip/extension.json) | `geoip.lookup@1` | 基于离线 MMDB 数据库解析省/国家地区级 IP 属地并支持多语种本地化回退，未配置时零副作用空实现。 |
| [`integrations/realname`](../../extensions/integrations/realname/extension.json) | `identity.realname-provider@1` | 实名核验上游提供商适配（支持本地确定性沙盒驱动与 HTTPS 远端核验），仅向上层暴露年龄段与脱敏核验结果，不外泄证件原值。 |
| [`integrations/videosearch`](../../extensions/integrations/videosearch/extension.json) | `video-search.candidates@1`、`video-search.projection@1` | 物理分离检索读端口与索引写端口（支持双账号最小权限部署）；仅返回候选视频标识，最终公开可见性始终由视频主库权威判定。 |
| [`integrations/maildelivery`](../../extensions/integrations/maildelivery/extension.json) | `mail.delivery@1` | 强制 STARTTLS 投递多段（`multipart/alternative` 纯文本 + HTML）邮件，精确区分投递前拒绝、已确认接收与结果未知三态供上层账本补偿。 |
| [`integrations/secretreader`](../../extensions/integrations/secretreader/extension.json) | `secrets.read@1` | 将逻辑资源名按 `SECRET_RESOURCE_BINDINGS` 显式白名单映射至物理密钥并只读拉取，绝不向上层泄露云厂商原始 SDK 错误或范围外资源。 |
| [`integrations/releasefeed`](../../extensions/integrations/releasefeed/extension.json) | `releasefeed.client@1` | 按任意根域名、深层路径或查询参数入口拉取 Universal Update Source Schema v2 索引与分通道清单，支持内联/外置离线 Ed25519 多签、双层防 DNS Rebinding SSRF、多镜像流式回退与 `tar.zst` 归档进度回调，跨域外链自动剥离私有源 Bearer 凭据。 |
| [`integrations/pubsub`](../../extensions/integrations/pubsub/extension.json) | `realtime.broker@1` | 跨实例实时消息背板适配，默认单机纯内存直通，配置后支持 Redis Pub/Sub 与 NATS Core 零代码跨副本转发。 |
| [`integrations/cachestore`](../../extensions/integrations/cachestore/extension.json) | `cache.remote@1` | 可选远端二级缓存（Redis）适配，交由 `platform/cachecoord` 与本地 `hotcache` 协同构建 L1+L2 缓存与跨节点失效。 |
| [`integrations/ratestore`](../../extensions/integrations/ratestore/extension.json) | `admission.store@1` | 可选跨副本原子滑动窗口限流（Redis Lua）适配，由 `platform/webpolicy` 在多副本场景下统一扣减 9 类准入配额。 |
| [`integrations/webpush`](../../extensions/integrations/webpush/extension.json) | `push.sender@1` | 浏览器 Web Push（VAPID）与移动端 APNs / FCM 加密推送适配，全链路受 `dependency.gates@1` 熔断保护。 |
| [`integrations/translate`](../../extensions/integrations/translate/extension.json) | `translate.provider@1` | 按需机器翻译上游适配（防 SSRF `outboundhttp.safe-client@1` + 通道熔断），未配置时优雅降级。 |
| [`integrations/captcha`](../../extensions/integrations/captcha/extension.json) | `captcha.provider@1` | 自适应人机验证（Cloudflare Turnstile / hCaptcha / 内置挑战）适配，受 `dependency.gates@1` 管控。 |
| [`integrations/embedding`](../../extensions/integrations/embedding/extension.json) | `search.embedder@1` | 文本语义向量嵌入适配（支持远端 OpenAI 兼容端点与本地确定性向量回退）。 |
| [`integrations/searchindex`](../../extensions/integrations/searchindex/extension.json) | `search.index@1` | 跨体裁联邦检索索引 Schema 同步、同义词管理、CJK/拼音补全与向量混合检索适配。 |

---

## 四、核心高并发与最终一致性机制

1. **媒体资产预留/引用双账本与多提供者盘点（`domains/library/assets` + `domains/library/mediaedge`）**：
   - 签发头像、头图、视频封面、动态多图/实况照片、长文插图、合集封面、评论配图、字幕或分片上传前，资产域先持久化 `reserved` 记录与稳定对象名，再调用 `storage.objects@1` 或传统直传端口签发并推进至 `issued`。
   - 业务提交引用时，`Attach` 严格核验预留记录归属当前 `accountId` 且用途匹配，阻断跨用户冒用；本地存储直传与字节 Range 下载由 `library/mediaedge` 标记 `Route.Streaming: true` 绕过通用 1 MiB 限制与请求超时层。
   - 离线盘点采用反转贡献槽 `assets.uses@1`：`profiles`、`feedgroups`、`videos`、`collections`、`moments`、`articles`、`comments`、`subtitles` 各自贡献引用扫描器，由 `datamaintain` 汇总盘点。
2. **持久异步任务队列与轻重分流（`system/jobs` + `cmd/media-worker`）**：
   - [`system/jobs`](../../extensions/system/jobs/extension.json) 支持 SQLite / PostgreSQL（`FOR UPDATE SKIP LOCKED`）与 MongoDB（服务端时钟 `$$NOW`）多引擎原子抢占租约、后台心跳续期、指数退避重试与 `manual` 死信归档，支持一次性投递（`jobs.enqueuer@1`）与多实例防重周期调度（`jobs.schedules@1`），关停 `Quiesce` 阶段先停止新领单再排空在途任务。
   - 轻量任务（账号冷静期匿名化、数据导出打包、定时上架、快拍到期归档、外链核验与心情过期清理）由在线服务内置的 `system.jobs.general-worker` 消费；重型 FFmpeg 转码、衍生图与 ASR 任务隔离至独立无 HTTP 进程 [`cmd/media-worker`](../../cmd/media-worker/main.go)（`system.jobs.media-worker`）。
3. **实例内有界 L1 热读缓存与单飞合并（`system/hotcache`）**：
   - [`system/hotcache`](../../extensions/system/hotcache/extension.json) 提供 `hotcache.factory@1`（通过 `HOTCACHE_ENABLED` 启停），在 `internal/store` 内封装自适应 **W-TinyLFU**（`otter/v2`）与 `golang.org/x/sync/singleflight`，对外保持纯标准库窄契约 [`contracts/infra/hotcache`](../../contracts/infra/hotcache/cache.go)。命名空间默认按条数上限（`Spec.MaxEntries > 0`、`GetOrLoad` / `GetOrLoadWithTTL` 免调用方手算字节）抗扫描限容，仅在显式配置 `Spec.MaxBytes > 0` 时启用字节加权限容并统计 `read_cache_evicted_bytes`；同时桥接宿主可控时钟、支持 `Delete`/`Purge` 世代防脏回填（`superseded`），并在停机 `Quiesce`/`Defer` 阶段取消在途回源、等待任务排空后清空缓存。
   - 当前承载 6 个热读模型命名空间（`accounts-session`、`rbac-permissions`、`profiles-card`、`blocking-policy`、`videos-detail` 30s TTL、`votes-summary` 5s TTL）及播放量去重命名空间 `videos-view-dedup`。
   - 缓存绝不保存跨用户混合的个人态；命中后按每次请求实时叠加调用者双向屏蔽、关注状态与个人赞踩视图。写入路径（如视频审核/编辑/驳回/删除、角色变更、禁言/封禁、改密/登出、资料更新、屏蔽规则增删）均立即触发对应键失效；极高敏 `RequireBearerOnly` 接口显式走绕缓存的直读主库端口。
3. **异步攒批播放量计数（`domains/video/videos`）**：
   - 独立单元 `domains.videos.views`（[`videos/views.go`](../../extensions/domains/video/videos/views.go)、[`videos/internal/viewcount/buffer.go`](../../extensions/domains/video/videos/internal/viewcount/buffer.go) 与 [`videos/internal/store/views.go`](../../extensions/domains/video/videos/internal/store/views.go)）仅响应 `POST /api/v1/videos/{videoRef}/views`：优先消费可选 `hotcache.factory@1` 创建独立的 `videos-view-dedup` 有界 TTL 命名空间（`VIDEOS_VIEW_DEDUP_WINDOW`，默认 `6h`；未装配 `hotcache` 时回退至内部轻量有界集）在锁外完成观看判重，随后将差量入队并由后台定时攒批执行 `datastore` `BulkWrite` 递增播放量，停机 `Quiesce` 阶段完整排空。
4. **预聚合非负计数与无锁评论抢楼（`relationships` · `votes` · `comments`）**：
   - 关注/粉丝数（`relationship-counters`）、视频赞踩数（`video-vote-counters`）与评论赞踩数（`video-comments.{upvotes,downvotes}`）全部采用写时原子差量维护（并发唯一冲突重试与非负下界保护），读路径零全表计数，并由 `datamaintain` 的 `relationships.counters`、`votes.counters`、`comments.votecounters` 提供全量核对回填。
   - 视频评论楼层号通过 `datastore.Store.NextSequence` 原子递增在事务外预分配后再写评论，避免热门视频并发抢楼下的多文档事务写锁冲突（允许极小概率写失败产生空楼层号，由 `comments.uuidfloor` 对账修复）。
5. **跨重启持久搜索索引恢复（`videos.index-intents@1`）**：
   - 视频过审发布、编辑或下架删除在同一 `datastore` 本地事务内写入带代际（Generation）的持久索引意图账本（[`indexrepair/ledger.go`](../../extensions/domains/video/videos/internal/store/indexrepair/ledger.go)）；在线同步写检索引擎若遇超时或进程重启，由独立守护进程 `video-index-worker`（装载 `domains.tags.repository` 水合标签多语词条）按租约领取未决意图对账重放，旧代际迟到写入会被代际锁安全拒收，超限异常转入 `manual` 由 `video-index-ops` 人工核验重放。
6. **观看历史分片合并缓冲（`domains/library/history`）**：
   - 默认 `HISTORY_WATCH_MODE=coalesce` 将同一主体、同一目标在自然日内的并发高频观看进度上报合并并在持久化确认（`storage.confirm`）后返回，大幅削减热点视频下的重复写放大；关停时完整排空缓冲，亦可一键切回 `sync` 逐次直写。
7. **编译期无环屏蔽过滤（`domains/community/blocking` + `domains.relationships.unfollow`）**：
   - `domains.blocking.cache` 缓存每个账号的屏蔽集合及预编译 `regexp2`（ECMAScript 语法，单次 5ms 超时）匹配器，供视频、评论、弹幕与动态流复用，后置文本过滤单页最多回补 1 页；拉黑用户时通过 `community/relationships` 拆出的薄写单元 `domains.relationships.unfollow`（`relationships.unfollow@1`）完成双向取关，保持依赖图严格无环。

---

[← 上一篇：单叶自治与具名扩展协议](extension-autonomy.md) · [文档中心](../README.md)
