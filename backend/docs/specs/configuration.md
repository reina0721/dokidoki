# 标准运行配置字典

[← 上一篇：业务域目录](domain-catalog.md) · [存储拓扑与持久契约](storage-and-datastore.md) · [文档中心](../README.md)

所有运行配置均由消费该配置的扩展叶在自身 `extension.json` 中显式声明，由 [`system/config`](../../extensions/system/config/extension.go) 在图预检通过后按选集切片提供只读视图。进程环境变量优先于工作目录中的 `.env`，本地开发模板见 [`backend/.env.example`](../../.env.example)。

---

## 一、静态查询指定发行的配置清单

不同可执行进程只读取自身选集实际包含单元的配置键。在仓库根或 `backend/` 下可随时静态导出任一发行的精确配置声明（输出纯 JSON，可纳入发布变更对比）：

```sh
# 在 backend/ 下查看在线服务 serverfull 的全部配置键、所属单元与读取函数
./tools/go run ./tools/extcatalog config -profile serverfull

# 查看统一离线运维、媒体转码工作器或异步守护进程的配置键
./tools/go run ./tools/extcatalog config -profile ops
./tools/go run ./tools/extcatalog config -profile mediaworker
./tools/go run ./tools/extcatalog config -profile asyncworker
```

---

## 二、分组配置字典

### 1. 服务监听、TLS 与跨域策略（`system/http` · `platform/webpolicy` · `domains/site/probes`）

| 配置键 | 默认值 | 用途与边界说明 |
|---|---|---|
| `SERVER_ENV` | `dev` | 运行环境标识（`dev` / `prod`）。`dev` 下允许未配证书自动签发进程内临时 localhost TLS 证书并放宽本机回环 CORS。 |
| `SERVER_HOST`、`SERVER_PORT` | `127.0.0.1`、`30000` | HTTP/HTTPS 监听地址与端口。 |
| `SERVER_TLS_MODE` | `direct` | `direct` 直接终止 HTTPS；置于受信 HTTPS 反向代理后时设为 `proxy` 监听纯 HTTP。 |
| `SSL_CERT`、`SSL_KEY` | 空 | `SERVER_TLS_MODE=direct` 时指定的 PEM 证书与私钥文件路径。 |
| `CORS_ALLOWED_ORIGINS`、`SERVER_ROOT_URL` | 空 | 逗号分隔的完整允许 Origin（如 `https://app.example.org,https://console.example.org`）及站点根域名。 |
| `PROBES_REQUIRE_HOST_READY` | `true` | 默认在宿主启动未完或收到信号进入 `Quiescing` 排空阶段时 `/readyz` 立即返回 `503` 摘牌；设为 `false` 时仅按依赖主库就绪作答并上报 `readiness.compare` 指标。 |
| `LOG_LEVEL` | `info` | 默认结构化日志级别（`debug` / `info` / `warn` / `error`）。 |

### 2. 多库存储拓扑与控制面引导（`system/storage` · `system/controlconfig`）

| 配置键 | 默认值 | 用途与边界说明 |
|---|---|---|
| `DATA_DIR` | `./data` | 单机零配置默认数据根目录：自动创建物理隔离的 `control.db`（控制面）、`data.db`（业务数据）、`jobs.db`（异步队列）、`audit.db`（安全审计）、`keyring.json` / `master.key`（`0600` 静态加密主密钥环）、`search/`（持久倒排检索快照与日志）、`blobs/`（本地对象存储与 `.signing.key`）及可选远端控制库信标 `bootstrap.json`。 |
| `CONFIG_FILE` | 空 | 可选结构化 Tier 0 引导文件路径（支持 `.toml` / `.yaml` / `.json`），声明 `[cluster]`、`[config]`、`[store.<id>]` 与 `[storage]` 角色/域组/扩展级绑定；环境变量始终覆盖引导文件。 |
| `STORAGE_TOPOLOGY_JSON` | 空 | 内联 JSON 形式的存储拓扑覆盖，用于容器化单环境变量注入多库配置。 |
| `CLUSTER_MODE` | `single_node` | 运行拓扑模式（`single_node` / `stateless_ha`）；设为 `stateless_ha` 时启动期与运行期强制拒绝任意角色、域组或扩展槽位绑定 `embedded_local` 本地存储，且必须显式提供 `CONFIG_MASTER_KEY`。 |
| `CONTROL_STORE_DRIVER`、`CONTROL_STORE_PATH` | `sqlite`、`<DATA_DIR>/control.db` | 独立控制面配置库驱动（`sqlite` / `postgresql` / `mongodb`）及 SQLite 文件路径。 |
| `CONTROL_STORE_URI`、`CONTROL_STORE_DATABASE`、`CONTROL_STORE_USERNAME`、`CONTROL_STORE_PASSWORD`、`CONTROL_STORE_TIMEOUT` | 空 | 集群模式下控制面使用 PostgreSQL 或独立 MongoDB（需选入 `integrations/datastore_mongo`）时的连接参数。 |
| `CONFIG_MASTER_KEY`、`CONFIG_MASTER_KEY_ID`、`CONFIG_SYNC_INTERVAL` | 单机自动生成、`v1`、`30s` | 敏感动态配置与存储拓扑凭据的 AES-256-GCM 静态加密主密钥（32 字节 Base64/Hex，`single_node` 留空时自动在 `<DATA_DIR>/master.key` 生成 `0600` 密钥文件）、密钥标识及无状态集群反熵周期。 |
| `CONFIG_LOCAL_KEYS` | `bootstrap.config_store.*,bootstrap.master_key,bootstrap.cluster_mode` | 逗号分隔的 `local-keys` 模式列表（默认仅锁定 Tier-0 自举键，保持 `store.*`、`storage.*` 与外部集成可动态配置），命中字段禁止通过 Console API 修改（返回 `409 runtimeconfig.field_locked_local`）。 |
| `DATABASE_NAME`、`DATABASE_URI` | 空（单机默认隔离 SQLite） | 可选单库覆盖：未指定 `STORAGE_TOPOLOGY_JSON` / `CONFIG_FILE` 且提供 `DATABASE_URI` 时，须携带显式 URI 协议头（`postgres://`、`postgresql://`、`sqlite://`、`mongodb://` 或 `mongodb+srv://`）自动识别驱动；未识别协议头启动期拒绝，留空时默认使用 `<DATA_DIR>/data.db`。 |
| `DATABASE_USERNAME`、`DATABASE_PASSWORD` | 空 | 外置业务数据库认证用户名与密码（未内嵌于 URI 时使用）。 |
| `DATABASE_TLS_CA_BASE64`、`DATABASE_TLS_CERT_BASE64`、`DATABASE_TLS_KEY_BASE64` | 空 | 双向 TLS 的 Base64 编码 CA、客户端证书与私钥（启用时须三项同时配置）。 |
| `DATABASE_MAX_POOL_SIZE`、`DATABASE_TIMEOUT` | `100`、`8s` | 默认业务数据库连接池最大连接数，以及连接、握手与单次操作超时。 |

### 3. 入口准入、防刷与密码计算预算（`platform/webpolicy` · `platform/validation` · `identity/accounts`）

| 配置键 | 默认值 | 用途与边界说明 |
|---|---|---|
| `ADMISSION_DEFAULT_MODE` | `observe` | 未在单个策略 JSON 中显式指定 `mode` 时的默认准入模式（`observe` 仅观察上报 `would_*` 指标，`enforce` 触发 `429` + 真实 `Retry-After`）。 |
| `ADMISSION_LOGIN_POLICY`、`ADMISSION_REGISTER_POLICY`、`ADMISSION_MAIL_POLICY`、`ADMISSION_SIGNING_POLICY`、`ADMISSION_CREDENTIALS_POLICY`、`ADMISSION_GUARDED_POLICY`、`ADMISSION_INTERACTION_POLICY`、`ADMISSION_LOOKUP_POLICY`、`ADMISSION_OPENAPI_POLICY` | 空（沿用默认策略） | 9 类独立准入 JSON 策略（含开放 API 个人访问令牌独立限流类 `OpenAPI`）：`{ "mode": "observe\|enforce", "ratePerSecond", "burst", "peerRatePerSecond", "peerBurst", "accountRatePerSecond", "accountBurst", "maxInFlight", "maxKeys", "idleTTL" }`。配置 `integrations/ratestore` 后自动切为跨副本分布式滑动窗口。 |
| `SECURITY_HSTS_HEADER`、`SECURITY_FRAME_OPTIONS`、`SECURITY_REFERRER_POLICY`、`SECURITY_PERMISSIONS_POLICY` | `DENY` 等安全基线 | 全站 HTTP 安全响应头启动基线（支持在控制台通过 `site/runtimeconfig` 命名空间 `security.headers` 动态热覆盖）。 |
| `ADMISSION_TRUSTED_PROXIES`、`ADMISSION_ALLOWED_ORIGINS`、`ADMISSION_ENFORCE_ORIGIN` | 空 | 可信反向代理 Socket CIDR 列表、允许的浏览器 Origin 列表，以及按类别启用强制来源检查的逗号列表（`login,register,mail,signing,credentials,guarded,interaction,lookup`）。 |
| `ACCOUNTS_PASSWORD_MEMORY_KIB`、`ACCOUNTS_PASSWORD_TIME`、`ACCOUNTS_PASSWORD_THREADS` | `65536`、`3`、`2` | Argon2id 密码哈希内存成本（KiB）、迭代轮数与并行线程度。 |
| `ACCOUNTS_PASSWORD_MAX_IN_FLIGHT` | `max(4, GOMAXPROCS*2)` | 单实例并发 Argon2id 计算上限，防止突发登录耗尽容器内存或 CPU。 |
| `VALIDATION_DTO_OBSERVE_BUDGET`、`TAG_SEARCH_QUERY_TIMEOUT` | 空 | DTO 校验耗时观测阈值与标签检索查询超时（Go `time.Duration` 格式，如 `500ms`）。 |
| `TOTP_MAX_ADDITIONAL_WINDOWS` | 空 | 部署级 TOTP 时间漂移窗口上限保护。 |
| `WEBAUTHN_RP_ID`、`WEBAUTHN_RP_ORIGINS`、`WEBAUTHN_RP_NAME` | 由 `SERVER_ROOT_URL` 推导 | Passkey / WebAuthn 依赖方域名（RP ID）、允许的前端 Origin 白名单及默认显示名（在 `SERVER_ENV=dev` 下支持本地回环回退）。 |

### 4. 持久安全审计、动态调级与遥测观测（`system/auditstore` · `system/http` · `system/observability`）

| 配置键 | 默认值 | 用途与边界说明 |
|---|---|---|
| `AUDIT_DATABASE`、`AUDIT_RETENTION_DAYS` | 空（默认 `<DATA_DIR>/audit.db`） | `system/storage` 兼容审计库名桥接（优先推荐通过存储拓扑 `bindings.audit` 绑定独立物理实例）及 `system/auditstore` 已确认审计记录保留天数。 |
| `AUDIT_JOURNAL_PATH`、`AUDIT_JOURNAL_CAPACITY` | 空 | 本实例独占持久卷上的未确认审计补投文件路径与字节上限。 |
| `LOG_CONTROL_LISTEN`、`LOG_CONTROL_SERVER_CERT`、`LOG_CONTROL_SERVER_KEY`、`LOG_CONTROL_CLIENT_CA` | 空 | 可选环回地址 mTLS 动态日志调级监听端及服务端证书、私钥与运维客户端 CA（PEM）。 |
| `TELEMETRY_METRICS_LISTEN` | 空 | 私有环回地址 Prometheus 指标抓取监听（如 `127.0.0.1:9090`，仅暴露 `GET /metrics`）。 |
| `TELEMETRY_TRACE_ENDPOINT`、`TELEMETRY_TRACE_SAMPLE_RATIO` | 空、`0.1` | Zipkin v2 追踪接收端点 URL 与本地根采样比例。 |
| `TELEMETRY_TRUSTED_PEERS`、`TELEMETRY_TRACE_ORIGINS` | 空 | 允许承接上游 `traceparent` 的可信对端 CIDR 与允许透传追踪头的出站目标 Origin 白名单。 |

### 5. 十七路外部集成与通道熔断策略（`integrations/*` · `system/dependency`）

| 配置键 | 所属集成 | 用途与边界说明 |
|---|---|---|
| `IMAGE_UPLOAD_ENDPOINT`、`IMAGE_UPLOAD_BEARER_TOKEN` | `objectstorage`（`image-upload`） | 图片直传创建端点与 Bearer 凭据（签发 URL 默认有效期 660 秒）。 |
| `VIDEO_UPLOAD_ENDPOINT`、`VIDEO_UPLOAD_BEARER_TOKEN` | `objectstorage`（`video-upload`） | 视频 TUS 可续传会话创建端点与 Bearer 凭据。 |
| `OBJECT_STORAGE_DRIVER`、`OBJECT_STORAGE_ENDPOINT`、`OBJECT_STORAGE_REGION`、`OBJECT_STORAGE_BUCKET`、`OBJECT_STORAGE_ACCESS_KEY_ID`、`OBJECT_STORAGE_SECRET_ACCESS_KEY`、`OBJECT_STORAGE_PATH_STYLE`、`OBJECT_STORAGE_PUBLIC_BASE_URL`、`OBJECT_STORAGE_LOCAL_ROOT`、`OBJECT_STORAGE_SIGNING_SECRET` | `objectstorage`（`store`） | 统一对象存储驱动（`local` / `s3` / `disabled`）；`s3` 兼容 AWS S3、Cloudflare R2 与 MinIO，`local` 使用本机私有目录与 HMAC 签名令牌经 `library/mediaedge` 流式读写。 |
| `MEDIAPROC_FFMPEG_BIN`、`MEDIAPROC_FFPROBE_BIN`、`MEDIAPROC_MAX_PIXELS`、`MEDIAPROC_THREADS` | `mediaproc` | 仅 `media-worker` 读取：本地 `ffmpeg`/`ffprobe` 可执行路径、防解压炸弹像素上限与转码线程数。 |
| `ASR_DRIVER`、`ASR_CLI_BIN`、`ASR_CLI_MODEL_PATH`、`ASR_HTTP_ENDPOINT`、`ASR_HTTP_API_KEY`、`ASR_MODEL` | `speechasr` | 仅 `media-worker` 读取：语音识别驱动（`disabled` / `cli` / `http`）与本地模型或 HTTP 转写端点配置。 |
| `GEOIP_MMDB_PATH` | `geoip` | 离线 MMDB IP 属地数据库路径；留空时优雅降级为空查询。 |
| `REALNAME_PROVIDER_MODE`、`REALNAME_PROVIDER_ENDPOINT`、`REALNAME_PROVIDER_API_KEY` | `realname` | 实名核验模式（`disabled` / `sandbox` / `http`）及上游接口端点与凭据。 |
| `VIDEO_SEARCH_ENDPOINTS`、`VIDEO_SEARCH_TARGET` | `videosearch` | 逗号分隔的 HTTPS 搜索节点列表及目标索引/别名（省略 `TARGET` 时自动按模式发现唯一视频索引）。 |
| `VIDEO_SEARCH_READ_USER`、`VIDEO_SEARCH_READ_PASSWORD`、`VIDEO_SEARCH_WRITE_USER`、`VIDEO_SEARCH_WRITE_PASSWORD` | `videosearch` | 生产推荐的读写分权凭据对（单身份部署可使用 `VIDEO_SEARCH_SHARED_USER` / `VIDEO_SEARCH_SHARED_PASSWORD`）。 |
| `MAIL_DELIVERY_HOST`、`MAIL_DELIVERY_PORT`、`MAIL_DELIVERY_USER`、`MAIL_DELIVERY_PASSWORD`、`MAIL_FROM_ADDRESS` | `maildelivery` | STARTTLS 邮件服务器连接参数与信封发件地址（`MAIL_FROM_ADDRESS` 可独立于登录账号）。 |
| `SECRET_LOCATION`、`SECRET_ACCESS_ID`、`SECRET_ACCESS_KEY`、`SECRET_RESOURCE_BINDINGS` | `secretreader` | 外部密钥管理服务区域/端点、访问凭据，以及逻辑资源到物理密钥的显式 JSON 白名单（如 `{"console.staging-backend":"physical-id"}`，未绑定资源一律拒绝）。 |
| `UPDATE_DEFAULT_FEED_URL`、`UPDATE_TRUSTED_PUBLIC_KEYS`、`UPDATE_ALLOWED_PRIVATE_CIDRS`、`UPDATE_ALLOW_INSECURE_HTTP`、`UPDATE_MAX_BUNDLE_BYTES` | `releasefeed` | 可选默认更新源入口 URL（支持根域名、深层路径或查询网关，并支持 `integrations.releasefeed` 动态覆盖与 `per_url_retry_attempts` 多镜像重试配置）、受信任 Ed25519 发布公钥（`<keyId>:<base64>`）、可选内网镜像放行 CIDR、开发纯 HTTP 开关与单归档包字节上限（默认 512 MiB）。 |
| `PUBSUB_DRIVER`、`PUBSUB_ADDR`、`PUBSUB_PASSWORD`、`PUBSUB_DB`、`PUBSUB_CHANNEL_PREFIX` | `pubsub` | 跨实例实时消息背板驱动（默认 `memory` 单机直通；支持 `redis` 与 `nats` 零代码多副本互通）。 |
| `CACHESTORE_ADDR`、`CACHESTORE_PASSWORD`、`CACHESTORE_DB`、`CACHESTORE_KEY_PREFIX` | `cachestore` | 可选跨副本远端 L2 缓存（Redis）；留空时仅使用进程内 L1 `hotcache`。 |
| `RATESTORE_ADDR`、`RATESTORE_PASSWORD`、`RATESTORE_DB`、`RATESTORE_KEY_PREFIX` | `ratestore` | 可选跨副本分布式滑动窗口限流（Redis Lua）；留空时使用单机令牌桶。 |
| `PUSH_VAPID_*`、`PUSH_APNS_*`、`PUSH_FCM_*` | `webpush` | 浏览器 Web Push（VAPID）与移动端 APNs / FCM 推送凭据；各通道独立按需启用。 |
| `TRANSLATE_DRIVER`、`TRANSLATE_ENDPOINT`、`TRANSLATE_API_KEY`、`TRANSLATE_MODEL`、`TRANSLATE_TIMEOUT_SECONDS` | `translate` | 社区 UGC 按需机器翻译上游网关配置（默认 `disabled` 优雅降级）。 |
| `CAPTCHA_DRIVER`、`CAPTCHA_SECRET`、`CAPTCHA_VERIFY_URL` | `captcha` | 自适应人机验证驱动（`disabled` / `builtin` / `turnstile` / `hcaptcha`）。 |
| `EMBEDDING_ENDPOINT`、`EMBEDDING_API_KEY`、`EMBEDDING_MODEL`、`EMBEDDING_DIMENSIONS` | `embedding` | 语义检索文本向量嵌入端点与维度配置（留空自动回退本地确定性向量）。 |
| `SEARCH_INDEX_ENDPOINTS`、`SEARCH_INDEX_NAME`、`SEARCH_INDEX_USERNAME`、`SEARCH_INDEX_PASSWORD`、`SEARCH_INDEX_ANALYZER` | `searchindex` | 跨体裁联邦检索集群连接参数与分词分析器配置。 |
| `*_DEPENDENCY_POLICY` | `system/dependency` | 各出站通道独立的预算与熔断 JSON：`{ "timeout", "maxInFlight", "failures", "openFor" }`（启用半开熔断须同时指定 `failures` 与 `openFor`）。 |

### 6. 流式网关、三队列异步任务、控制台动态配置与运维参数

| 配置键 | 默认值 / 消费进程 | 用途与边界说明 |
|---|---|---|
| `REALTIME_LISTEN_HOST`、`REALTIME_LISTEN_PORT`、`REALTIME_TLS_MODE`、`REALTIME_SSL_CERT`、`REALTIME_SSL_KEY`、`REALTIME_DRAIN_GRACE_SECONDS` | `127.0.0.1`、`30001`、`proxy`、`15`（`realtime-gateway` / `server`） | 流式长连接监听地址、TLS 模式与反向 `Quiesce` 宽限排空秒数（`server` 下留空端口则保持静默）。 |
| `HOTCACHE_ENABLED` | `true`（`server`） | `system/hotcache` 实例内有界 L1 缓存与单飞合并总开关；设为 `false` 可一键降级直读主源以便排障或回切。 |
| `JOBS_GENERAL_WORKER_ENABLED`、`JOBS_GENERAL_CONCURRENCY`、`JOBS_GENERAL_POLL_INTERVAL` | `true`、`4`、`2s`（`server`） | 在线服务内置轻量异步队列工作器开关、并发数与轮询间隔。 |
| `JOBS_MEDIA_ENABLED`、`JOBS_MEDIA_CONCURRENCY`、`JOBS_MEDIA_POLL_INTERVAL` | `true`、`2`、`2s`（`media-worker` / `server`） | 媒体转码工作器开关、并发槽位与队列轮询间隔（当独立部署 `media-worker` 或使用不含 `ffmpeg` 的 `distroless` 在线镜像时设为 `false`）。 |
| `JOBS_HEAVY_ENABLED`、`JOBS_HEAVY_CONCURRENCY`、`JOBS_HEAVY_POLL_INTERVAL` | `true`、`2`、`5s`（`async-worker` / `server`） | 重型定时聚合队列（孤儿回收、榜单、热搜、邮件摘要、报表、年度报告、反刷、BI）并发槽位与轮询间隔。 |
| **动态控制台配置与基础设施编排面（`system/controlconfig` + `system/storage` + `site/runtimeconfig`）** | 默认 SQLite WAL / 集群 PG 或 MongoDB 副本集 / 分片集群 + 无锁热快照 | 通过 `/api/v1/admin/runtime-config*`（含 `/topology`、`/stores/*`、`/pools/*`、`/bindings`、`/control-store/migrate`、`/keyring*`、`/migrations*`、`/backups*`、`/clones`、`/explorer/*`、`/reload` 与乐观锁 `expectedVersion`）及 `/api/v1/admin/feature-flags*` 热调优全站 **57 个动态 Schema 命名空间**：基础设施与平台层（`system.topology`、`system.cache.policy`、`platform.upload.policy`、`system.async.policy`、`system.backup.policy`、`system.migrations`、`platform.webpolicy`、`security.headers`）、13 路外部集成（`integrations.{captcha,embedding,geoip,imageupload,maildelivery,mediaproc,realname,releasefeed,secretreader,speechasr,translate,videoupload,webpush}`）与 36 个业务域命名空间（`accounts`、`articles`、`assets.gc`、`passkeys`、`pats`、`visualworks`、`qa`、`wiki`、`cocreate`、`tags`、`danmaku`、`monetization`、`storefront`、`promotions`、`circles`、`oembed`、`library`、`relationships`、`notifications`、`feed`、`discovery`、`search`、`topics`、`studio`、`growth`、`vanity`、`playgrounds`、`moderation`、`riskcontrol`、`translation`、`operations`、`openplatform`、`federation`、`auditquery`、`analytics`、`systemupdate`）。通知和本地提交均触发按序追赶，定时轮询补齐漏收事件，单个命名空间监听失败不阻塞无关命名空间与开关更新，收敛水位保留上一安全值。 |
| `COMPLIANCE_HASH_PEPPER` | 空（`server`） | 实名证件号加盐摘要密钥（HMAC-SHA256），未配置时仅允许非生产默认测试盐值。 |
| `VIDEOS_VIEW_DEDUP_WINDOW` | `6h`（`server`） | `domains.videos.views` 登录与匿名视频播放量内存去重窗口（Go `time.Duration` 格式）；设 `0` 仅依赖默认有界窗口策略。 |
| `RELATIONSHIPS_MAX_FOLLOWING` | `2000`（`server`） | 单账号最大关注数上限，保护关注动态流纯读扩散查询预算。 |
| `FEEDGROUPS_MAX_MEMBERS` | `500`（`server`） | 单个动态关注分组允许包含的最大作者数上限。 |
| `HISTORY_WATCH_MODE` | `coalesce`（`server`） | 观看历史写入模式：`coalesce` 合并同主体同日高频进度并在确认后返回，`sync` 逐次同步直写。 |
| `OPS_TARGET` | 空（`dokidoki-ops` 首参数自动注入） | 统一离线运维入口目标子命令（`account` / `maintenance` / `search-index` / `mail-delivery`）；`account` 与 `maintenance` 按引导绑定水合控制面配置库，`search-index` 与 `mail-delivery` 保持只读水合不写入未初始化的 `control.db`。 |
| `MAINTENANCE_MODE`、`MAINTENANCE_REPAIR`、`MAINTENANCE_REPORT` | `dokidoki-ops`（`maintenance`） | 离线维护动作选择（`inspect` / `plan` / `apply` / `verify` / `retention`）、指定修复项及保留报表（如 `assets` 盘点）。 |
| `VIDEO_INDEX_REPAIR_HOLD`、`LEASE`、`BACKOFF`、`MAX_BACKOFF`、`MAX_ATTEMPTS`、`POLL`、`ATTEMPT_TIMEOUT`、`INVENTORY_INTERVAL` | `server` / `async-worker` | 持久视频索引恢复账本的持有窗口、租约时长（须满足 `ATTEMPT_TIMEOUT < LEASE`）、指数退避与库存核对周期。 |
| `VIDEO_INDEX_REPAIR_ACTION`、`VIDEO_INDEX_REPAIR_ID` | `dokidoki-ops`（`search-index`） | 索引运维单次命令动作（`status` / `manual` / `inventory` / `replay`）及人工重放目标记录 ID。 |
| `ACCOUNTS_OPS_ACTION`、`ACCOUNTS_OPS_UID`、`ACCOUNTS_OPS_EMAIL`、`ACCOUNTS_OPS_GRANT_SUPER_ADMIN`、`ACCOUNTS_OPS_NEW_PASSWORD`、`ACCOUNTS_OPS_RESET_2FA`、`ACCOUNTS_OPS_NOTE` | `dokidoki-ops`（`account`） | 离线应急账号命令动作（`inspect` 默认 / `recover`）、目标 `uid` 或绑定邮箱、是否补授 `super_admin` 角色、重置密码（推荐 CLI `--password-stdin`）、是否解绑二步验证（联动吊销会话与 PAT）及审计备注。 |
| `UPDATE_RUNTIME_MODE`、`UPDATE_ROOT_DIR`、`UPDATE_BUNDLE_ROOT_DIR`、`UPDATE_SCRIPTS_DIR`、`UPDATE_RETAIN_GENERATIONS` | `server` / `system-updater` | 更新运行模式（`auto` 默认无宿主机目录时进入 `advisory` 模式，`managed` 启用守护进程代际切换，`disabled` 关闭）、宿主机代际目录根路径、托管静态资源多代际目录（未显式配置时回退 `<DATA_DIR>/hosted-bundles`）、宿主机白名单生命周期脚本目录及保留历史代际上限（默认 `3`）。 |
| `UPDATE_READY_URL`、`UPDATE_HEALTH_TIMEOUT`、`UPDATE_DRAIN_TIMEOUT`、`UPDATE_POLL_INTERVAL`、`UPDATE_MANAGED_DAEMONS`、`UPDATE_ENABLE_INDEX_WORKER`、`UPDATE_TLS_INSECURE_LOOPBACK` | `system-updater` | 环回就绪探测地址（默认 `http://127.0.0.1:30000/readyz`）、新代际健康门禁窗口（默认 `30s`）、优雅排空等待预算（默认 `25s`）、切换意图轮询周期、同代际托管守护进程可执行名列表（默认 `dokidoki`）、兼容附加 `async-worker` 开关及本机自签证书环回探测开关。 |

---

[← 上一篇：业务域目录](domain-catalog.md) · [存储拓扑与持久契约](storage-and-datastore.md) · [文档中心](../README.md)
