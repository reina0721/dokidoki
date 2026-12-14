# 运行维护与发布

[← 上一篇：开发与测试](development-and-testing.md) · [文档首页](../README.md)

十一个可交付进程的完整环境变量说明见[运行配置字典](../specs/configuration.md)。

---

## 一、可交付进程的职责与运维操作

所有进程入口位于 [`backend/cmd/`](../../cmd/README.md)，收到 `SIGTERM` 或 `SIGINT` 时均会先停止接收新工作、排空在途请求或已领取租约，随后逆序释放底层连接并按实际结果返回退出码。

| 可执行命令（构建产物前缀） | 发行选集 | 最小数据库/上游身份建议 | 典型运行方式与动作控制 |
|---|---|---|---|
| `server`（`dokidoki-*`） | `serverfull` | 默认单机隔离 SQLite；外置模式使用站点业务读写身份（PostgreSQL / MongoDB）+ 各已启用集成的最小作用域凭据 | 常驻在线服务；负载均衡器探测 `GET /healthz`（存活）与 `GET /readyz`（就绪，主库不可写返回 `503`）；单机阶段可通过 `REALTIME_LISTEN_PORT` 可选同机开启流式端口。 |
| `server-lite` | `serverlite` | 默认单机隔离 SQLite 或外置 PostgreSQL 读写身份（二进制零 `mongo-driver` 依赖） | 与 `server` 提供同等 64 业务域与 Console 能力，面向无需 MongoDB 适配器的纯 SQL 部署。 |
| `realtime-gateway` | `realtimegateway` | 轻量会话核验只读身份 + 可选 `PUBSUB_*` 背板凭据 | 常驻实时长连接网关；监听 WebSocket/SSE（0 读写超时），停机先发 `Close 1001` 与随机重连抖动再等待连接归零；支持按在线连接数独立水平扩缩容。 |
| `async-worker` | `asyncworker` | 业务聚合读写身份 + 可选 `OBJECT_STORAGE_*` / `MAIL_DELIVERY_*` / `PUSH_*` 凭据 | 常驻后台重任务守护进程（零 HTTP 监听）；消费 `QueueHeavy` 执行两轮零误判孤儿媒体销毁、榜单衰减、邮件摘要、热搜防刷、报表导出、年度报告、反刷清洗与 BI 留存聚合。 |
| `media-worker` | `mediaworker` | 媒体作业读写身份 + `OBJECT_STORAGE_*` + 本地 `ffmpeg`/`ffprobe` | 常驻重型媒体处理守护进程（零 HTTP 监听）；独占消费 `media` 队列执行多码率 CMAF 转码、雪碧图、衍生图与 ASR 字幕转写。 |
| `data-maintenance` | `datamaintain` | 诊断/报表用只读身份；执行 `apply` 修复时临时切换受控写身份 | 单次批处理退出；通过 `MAINTENANCE_MODE` 选择 `inspect`（索引诊断）、`plan` / `apply` / `verify`（序列与预聚合计数对账）或 `retention`（数据保留与资产盘点报告）。 |
| `video-index-worker` | `videoindexworker` | 视频恢复账本读写身份 + 搜索索引写身份（`VIDEO_SEARCH_WRITE_*`） | 常驻后台守护进程；按租约消费持久意图账本将权威视频投影同步至搜索集群（确保 `VIDEO_INDEX_REPAIR_ATTEMPT_TIMEOUT < VIDEO_INDEX_REPAIR_LEASE`）。 |
| `video-index-ops` | `videoindexops` | `status` / `manual` 用只读身份；`inventory` / `replay` 用受控写身份 | 单次运维命令退出；设 `VIDEO_INDEX_REPAIR_ACTION=status` 查积压、`manual` 查人工介入分页、`replay` 配合 `VIDEO_INDEX_REPAIR_ID` 重放指定条目。 |
| `mail-delivery-ops` | `maildeliveryops` | 仅限访问邮件投递记录集合的受限身份（不挂载 SMTP 发信器） | 单次运维命令退出；分页核查状态为 `unknown` 或滞留的投递收据，人工核实后按指定收据 ID、版本与截止时间确认归档。 |
| `account-ops` | `accountops` | 账号库与持久审计库受控读写身份（零 HTTP 暴露） | 单次运维命令退出；设 `ACCOUNTS_OPS_ACTION=inspect` 核查活跃 `super_admin` 水位或指定账号状态，设 `recover` 配合 `ACCOUNTS_OPS_UID` / `ACCOUNTS_OPS_EMAIL` 离线解除误纪念化/封禁/2FA 锁死并落盘 `accounts.ops.break_glass` 审计记录。 |
| `system-updater` | `systemupdater` | 零数据库身份（仅持有宿主机 `UPDATE_ROOT_DIR` 目录写权限、可选 `UPDATE_SCRIPTS_DIR` 白名单脚本目录与受信任公钥） | 宿主机多守护进程多代际监督进程；按 `intents/pending.json` 二次校验 Ed25519 签名证明与二进制哈希，执行可选白名单切换钩子，向受管守护进程组发优雅停机信号等待排空后拉起新代际，轮询环回 `/readyz` 未通过时自动切回上一代际并将各阶段 `PhaseReceipt` 追加写入 `operations/<opId>.ndjson`。 |

### 媒体资产离线盘点报表
复用 `data-maintenance` 进程，设置 `MAINTENANCE_MODE=retention` 与 `MAINTENANCE_REPORT=assets`，使用只读账号扫描预留账本、引用账本及各业务域贡献的 `assets.uses@1` 引用槽（每页最多 128 槽分页拉取），输出仅含分类计数、最老未决签发秒数与已扫描槽数的脱敏 JSON 报表（验收参考 [`tools/retentionviews/asset_report_test.go`](../../tools/retentionviews/asset_report_test.go)）。

---

## 二、安全审计、动态调级与上游凭据轮换

1. **独立持久审计与补投交接**：
   - 单机默认将审计账本物理隔离于 `<DATA_DIR>/audit.db`；生产多副本环境通过存储拓扑 `bindings.audit`（或兼容 `AUDIT_DATABASE`）绑定独立于业务库的专用审计数据库，并配置保留天数 `AUDIT_RETENTION_DAYS` 与实例独占持久卷 `AUDIT_JOURNAL_PATH`。
   - 实例下线或回滚前，确认 `audit.delivery` 无新增 `queued` 且本地补投卷已排空（或由同实例继任进程独占接管同一持久卷）。
2. **运行时 mTLS 动态日志调级**：
   - 线上排障需临时开启 `debug` 日志时，无需修改配置重启实例：通过仅绑定环回地址的 `LOG_CONTROL_LISTEN` 端口，持专用运维客户端证书发起带有效期的调级请求；租约到期自动恢复原 `LOG_LEVEL`，且调级操作本身记入持久安全审计。
3. **运行期存储热切换、在线跨引擎迁移与凭据轮换**：
   - **Console 在线热切换与迁移**：通过管理后台 `/api/v1/admin/runtime-config/stores/probe` 探测新数据库/Redis/NATS/S3/检索实例连通性后，`PUT /stores/{storeId}` 加密入库；空作用域可直接 `PUT /bindings` 触发 `EpochPool` 无停机代际热切，非空业务域通过 `POST /migrations` 执行五阶段在线跨引擎迁移（`copying` → `freezing` → `verifying` SHA-256 → `completed` 切流）。
   - **三阶段上游凭据轮换**：① 在上游签发第二套最小权限凭据并在 Console 探测确认；② 通过动态配置或存储实例更新下发新凭据，等待全集群 `change_seq` 同步与旧代际在途请求排空；③ 在上游吊销旧凭据并确认拒绝访问；日志与指标全程不输出任何凭据原文。

---

## 三、在线读缓存、限流灰度与观看合并模式切换

1. **实例内有界 L1 缓存开关（`HOTCACHE_ENABLED`）**：
   - 默认 `true` 启用 `system/hotcache` 单键并发回源合并与有界 LRU（覆盖视频详情、会话、权限、资料卡、屏蔽策略与赞踩汇总），通过 `read.cache` 指标观测命中率、合并率与逐出率；
   - 数据库切主、数据回灌或紧急排障需要旁路缓存时，可将 `HOTCACHE_ENABLED=false` 滚动重启一键切回全量直读主源（`RequireBearerOnly` 管理接口始终绕缓存直查主库）。
2. **准入限流灰度切换（`ADMISSION_DEFAULT_MODE` 与 `ADMISSION_*_POLICY`）**：
   - 全部 8 类入口默认采用 `ADMISSION_DEFAULT_MODE=observe`，先通过 `admission.rate` 的 `would_rate` / `would_inflight` 指标校准可信代理 CIDR、IP 配额（`peerRatePerSecond`/`peerBurst`）与账号配额（`accountRatePerSecond`/`accountBurst`），确认无 NAT/校园网误伤后再逐类或全局切为 `enforce`。
3. **观看历史写入模式（`HISTORY_WATCH_MODE`）**：
   - 默认 `coalesce` 合并同主体同日重叠观看上报；若需切回逐次同步直写，先优雅排空当前实例缓冲，再以 `HISTORY_WATCH_MODE=sync` 启动。
4. **预聚合计数与评论楼层离线对账**：
   - 存量升级或核查计数漂移时，使用 `data-maintenance` 按顺序运行 `MAINTENANCE_MODE=plan` → `apply` → `verify`，完成 `relationships.counters`、`votes.counters`、`comments.uuidfloor` 与 `comments.votecounters` 的幂等回填与核验。

---

## 四、值班可观测性指标与排障速查

配置 `TELEMETRY_METRICS_LISTEN` 后，私有环回监听端 `GET /metrics` 导出四个核心指标族：`dokidoki_observations_total{signal,operation,outcome}`、`dokidoki_operation_duration_seconds_bucket`、`dokidoki_operations_in_flight{signal}` 与 `dokidoki_trace_export_spans_total{outcome}`（受控信号白名单定义见 [`observability/internal/metrics/labels.go`](../../extensions/system/observability/internal/metrics/labels.go)，指标标签绝不含 URL、用户 ID、邮箱或原始搜索词）：

| 中立信号（`signal`） | 关键操作与结果（`operation` / `outcome`） | 异常信号排查方向 |
|---|---|---|
| `http.server` / `http.drain` | HTTP 方法及 `probe`；关注 `server_error`、`timeout`、`panic` 及 `http.drain/shutdown/timeout` | 结合结构化安全日志与 `readiness.compare`（`host_only` / `neither_ready`）排查慢下游或排空阻塞。 |
| `database.pool` / `database.command` | `checkout`（`timeout` / `error`）、`read` / `write` / `transaction.*` / `commit` / `abort` | `checkout` 等待升高时优先检查目标主库可写状态、慢查询索引（可用 `data-maintenance` 运行只读 `inspect`）与 `DATABASE_MAX_POOL_SIZE`。 |
| `dependency.gate` / `http.client` | 五路集成通道的 `limited`（并发满）、`open`（熔断打开）、`timeout`、`failed` | 核查对应上游端点连通性、TLS 证书、凭据有效期及对应 `*_DEPENDENCY_POLICY` 阈值，避免盲目放大全局超时。 |
| `admission.rate` / `admission.origin` | `login` / `register` / `mail` / `signing` / `credentials` / `guarded` / `interaction` / `lookup`；区分 `would_*` 与实际拦截 | 开启 `enforce` 前先核对 `would_rate` / `would_cross` 是否符合预期代理 CIDR、IP/账号配额与前端 Origin 配置。 |
| `password.work` / `input.work` | Argon2id `hash` / `compare`（`busy` / `timeout`）；输入 `regexp` / `dto` / `page` / `query_pattern`（`over`） | `password.work` 出现 `busy` 说明突发认证触达 `ACCOUNTS_PASSWORD_MAX_IN_FLIGHT` 保护上限；`input.work` `over` 指示慢分页或复杂查询。 |
| `read.cache` / `storage.confirm` | L1 缓存 `hit` / `join` / `load` / `superseded` / `oversize`；观看合并 `admit` / `settle` | 监控热读回源合并收益、单条超限旁路与合并写落盘延迟。 |
| `mail.delivery` / `audit.delivery` / `audit.replay` | 邮件 `send`；审计 `confirmed` / `queued` / `capacity` / `unconfirmed` | 邮件异常配合 `mail-delivery-ops` 核对未决收据；审计出现 `queued` / `capacity` 立即检查审计主库连通性与持久卷空间。 |

### 隔离灾备与恢复演练
针对 MongoDB 适配器部署对索引、序列或恢复流程做生产变更前，可在隔离副本集环境参考 [`tools/recoverydrill/isolated.example.json`](../../tools/recoverydrill/isolated.example.json)，通过 `./tools/go drill -policy-file ... -mongod ... -database-tools-dir ... -maintenance-exe ...` 驱动 [`tools/recoverydrill/`](../../tools/recoverydrill) 演练套件完成诊断、修复与回切复核。

---

## 五、双架构构建、容器镜像与供应链审计

1. **构建跨平台静态二进制与静态更新源**：
   - 在 `backend/` 下运行 `make release`（或 `./tools/go release`），在 `backend/dist/` 生成本机、`linux/amd64` 与 `linux/arm64`（均以 `CGO_ENABLED=0` 静态编译，内嵌邮件与多语言资源）及 `release-<os>-<arch>.json` 清单；传入 `-version <semver> -channel <name>` 可注入运行期版本与组件戳，配合 `-publish-feed` 与 `DOKIDOKI_RELEASE_SIGNING_KEY` 一键产出对齐 Universal Update Source Schema v2 契约的 `dist/feed/index.json`（默认 `tar.zst` 压缩归档与内联规范化 Ed25519 多签，支持 `-base-url` 与 `-extra-resource` 编排前端或外部资源）。
   - 目标机部署前使用 `sha256sum` 对照清单中的 `Binaries[].SHA256` 校验产物完整性；宿主机托管模式下由 `system-updater` 保留历史 `releases/<ver>/` 代际目录实现秒级排空回退与 `/readyz` 门禁自愈。
2. **执行供应链漏洞、SBOM 与许可证核查**：
   - 运行 `make release-audit`（或 `./tools/go --task release-audit`），校验三模块 `go mod verify`、基于本地官方漏洞库快照扫描符号级调用图（`govulncheck`）、生成 CycloneDX 组件清单并输出 `dist/audit/summary.json`（工具实现说明见 [`tools/localrelease/README.md`](../../tools/localrelease/README.md)）。
3. **构建最小化非 root 容器镜像**：
   - 构建上下文固定为 `backend/`（受 [`.dockerignore`](../../.dockerignore) 白名单严格保护）：
     ```sh
     cd backend
     mkdir -p dist
     docker buildx build --platform linux/amd64,linux/arm64 --output type=oci,dest=dist/dokidoki.oci.tar .
     ```
   - 最终运行阶段基于 `distroless/static-debian13:nonroot`，内置系统根 CA 并以非特权用户运行。

---

[← 上一篇：开发与测试](development-and-testing.md) · [文档首页](../README.md)
