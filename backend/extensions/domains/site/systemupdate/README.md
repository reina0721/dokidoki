# 多目标自更新编排与生命周期回执（`domains.systemupdate`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

提供基于 Universal Update Source Schema v2 的多目标自更新控制面：支持任意根域名、深层路径或网关查询参数更新源接入，支持角色中立的可插拔目标驱动（`disabled`、`observe_only`、`managed_daemon`、`hosted_directory`、`custom_script`、`remote_webhook`）、宿主机白名单生命周期脚本钩子、两阶段屏障预置、分批顺序切换与全阶段 `PhaseReceipt` 实时 SSE 事件流，协作消费 `releasefeed.client@1`、`releasehost.agent@1`、`outboundhttp.safe-client@1`、`runtimecfg.reader@1`、`secrets.read@1` 与 `audit.recorder@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/system-update/lifecycle` | 公开匿名 | 只读 · `Cache-Control: no-store` | 返回脱敏系统更新状态（`idle`/`updating`/`restarting`/`rolled_back`）、各非禁用目标生效版本与客户端刷新提示 `reloadHint` |
| `POST /api/v1/system-update/hooks/{operationId}/feedback` | `X-DokiDoki-Timestamp` + `X-DokiDoki-Signature`（HMAC-SHA256） | 按单调 `seq` 幂等去重 · `Cache-Control: no-store` | 接收 `remote_webhook` 远端执行器上报的生命周期阶段回执并续期阶段租约 |
| `GET /hosted-ui/{targetId}` | 公开匿名（仅对 `driver="hosted_directory"` 且 `serveStatic=true` 目标生效） | 只读静态分发 | 读取后端托管静态资源目录当前激活世代文件（可选查询参数 `?path=`，支持 `spaFallback` 并注入 `X-DokiDoki-Bundle-Version` 响应头） |
| `GET /api/v1/admin/system-update/status` | `RequirePermission` + `admin.system_update.read`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 读取宿主运行模式（`disabled`/`advisory`/`managed`）、当前激活版本、受管守护进程列表、静态托管目录与白名单脚本就绪计数 |
| `GET /api/v1/admin/system-update/source` | `RequirePermission` + `admin.system_update.read` | 只读 · `Cache-Control: no-store` | 读取脱敏后的更新源模式、入口 URL、通道、灰度节点 `nodeId`、受信公钥指纹列表与防重放序列号水位 |
| `PUT /api/v1/admin/system-update/source` | `RequireBearerOnly` + `admin.system_update.manage`（拒收 Cookie 与 PAT） | 幂等覆盖 · `Cache-Control: no-store` | 保存更新源模式（`default`/`custom`/`disabled`）、任意入口 URL、通道及私有鉴权凭据，写入安全审计 |
| `POST /api/v1/admin/system-update/source/verify` | `RequireBearerOnly` + `admin.system_update.manage`（Bearer-Only） | 只读演练（不落库）· `Cache-Control: no-store` | 在线拉取候选更新源 Schema v2 索引并校验内联/外置签名、SSRF 防护及各活跃目标的资源字段匹配度 |
| `GET /api/v1/admin/system-update/targets` | `RequirePermission` + `admin.system_update.read` | 只读 · `Cache-Control: no-store` | 列出按 `batchOrder` 排序的服务更新目标、绑定驱动、脚本钩子、远端 Webhook 脱敏配置与本地缓存版本 |
| `PUT /api/v1/admin/system-update/targets/{targetId}` | `RequireBearerOnly` + `admin.system_update.manage`（Bearer-Only） | 幂等创建或覆盖 · `Cache-Control: no-store` | 动态新增或修改服务更新目标、切换 6 类驱动、绑定宿主机白名单脚本钩子或配置远端 Webhook，写入安全审计 |
| `DELETE /api/v1/admin/system-update/targets/{targetId}` | `RequireBearerOnly` + `admin.system_update.manage`（Bearer-Only） | 幂等删除 · `Cache-Control: no-store` | 删除已持久化的自定义更新目标（在途更新期间返回 `409`） |
| `GET /api/v1/admin/system-update/scripts` | `RequirePermission` + `admin.system_update.read` | 只读 · `Cache-Control: no-store` | 列出宿主机 `UPDATE_SCRIPTS_DIR` 白名单目录中已部署的可执行生命周期脚本清单 |
| `POST /api/v1/admin/system-update/check` | `RequirePermission` + `admin.system_update.read`（Cookie 写请求校验 `Origin`） | 更新防重放水位 · `Cache-Control: no-store` | 拉取签名更新索引，按 `Accept-Language` 协商说明，并联合评估版本跃迁、撤回熔断、灰度桶位与 `compatiblePeers` 协同兼容约束 |
| `POST /api/v1/admin/system-update/stage` | `RequireBearerOnly` + `admin.system_update.manage`（Bearer-Only） | 幂等预置 · `Cache-Control: no-store` | 并发下载、校验并解包目标版本匹配的所有本地目标资源至世代缓存目录，不触发服务切换 |
| `POST /api/v1/admin/system-update/apply` | `RequireBearerOnly` + `admin.system_update.manage`（Bearer-Only） | 非幂等状态转移 · `Cache-Control: no-store` | 执行两阶段屏障预置并按批次顺序触发各目标 `upgrade` 或 `rollback`，创建 `UUIDv7` 操作单 |
| `GET /api/v1/admin/system-update/operations` | `RequirePermission` + `admin.system_update.read` | 只读 · `Cache-Control: no-store` | 分页查询历史升级与回滚操作流水（默认 `page=1&pageSize=20`，最大 `100`） |
| `GET /api/v1/admin/system-update/operations/{operationId}` | `RequirePermission` + `admin.system_update.read` | 只读 · `Cache-Control: no-store` | 查询单笔更新操作单的各目标实时进度快照与 `PhaseReceipt` 阶段回执时间线 |
| `GET /api/v1/admin/system-update/operations/{operationId}/events` | `RequirePermission` + `admin.system_update.read` | 流式 SSE（`Streaming: true`） | 实时推送 `snapshot`、`phase_receipt`、`handover_restarting` 与 `completed` 事件帧，支持 `Last-Event-ID` 断点续订 |
| `POST /api/v1/admin/system-update/operations/{operationId}/cancel` | `RequireBearerOnly` + `admin.system_update.manage`（Bearer-Only） | 协作式取消 · `Cache-Control: no-store` | 在进入不可逆守护进程移交前请求中止后续批次或远端等待 |

## 能力详解与调用示例

### 万能更新源 Schema v2 验证与配置

- **零路径拼接与双步 URI 解析**：
  - `customFeedUrl` 支持根域名（`https://ota.example.com`）、多层路由（`https://cdn.example.com/org/dokidoki/feed`）、带查询参数网关（`https://api.ota.example.com/v2/index?tenant=prod`）或静态 JSON 地址，客户端直接 `GET` 该入口 URL，不拼接固定后缀；
  - 下载资源通过字段选择器（`component`、`kind`、`match.{profile,os,arch,labels}`）精确匹配，相对地址按 RFC 3986 `Resolve(Resolve(docURL, baseUrl), url)` 解析，跨域外链自动剥离私有源 `Authorization` 头以防凭据外泄。
- **高敏 Bearer-Only 边界**：
  - `PUT .../source`、`POST .../source/verify`、`PUT .../targets/{targetId}`、`DELETE .../targets/{targetId}`、`POST .../stage`、`POST .../apply` 与 `POST .../operations/{operationId}/cancel` 全部强制 `RequireBearerOnly` + `admin.system_update.manage`。

请求示例（预检自定义网关更新源）：

```http
POST /api/v1/admin/system-update/source/verify HTTP/1.1
Authorization: Bearer <admin-session-token>
Content-Type: application/json

{
  "mode": "custom",
  "customFeedUrl": "https://ota.example.com/releases/index?env=prod",
  "channel": "stable",
  "authMode": "secret_ref",
  "secretResource": "release.mirror"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "channel": "stable",
    "sequence": 42,
    "latestVersion": "1.5.0",
    "matchedKeyId": "0123456789abcdef",
    "effectiveBaseUrl": "https://cdn.example.com/dokidoki/",
    "targetPlatform": "linux-amd64",
    "targetPresent": true,
    "matchedTargetCount": 2,
    "activeTargetCount": 2,
    "releaseCount": 4
  }
}
```

### 动态目标驱动、白名单自定义脚本与实时生命周期流

- **六类角色中立目标驱动**：
  - `disabled` / `observe_only`：不执行该目标变更，但其 `currentVersion` 仍参与 `compatiblePeers` SemVer 协同范围门禁校验；
  - `managed_daemon`：由宿主机 `system-updater` 监管多守护进程（`managedDaemons`）世代切换、`/readyz` 连续探活与失败自愈回滚；
  - `hosted_directory`：在宿主机或容器持久化数据卷内维护多世代不可变静态目录并执行原子热切换，配合 `GET /hosted-ui/{targetId}` 对外提供零停机静态托管；
  - `custom_script`：调用宿主机 `UPDATE_SCRIPTS_DIR` 白名单目录内预置的可执行脚本（通过 `GET /api/v1/admin/system-update/scripts` 发现），注入 `DD_UPDATE_*` 环境变量与 `DD_REPORT_FILE` NDJSON 回执管道；
  - `remote_webhook`：发送 HMAC-SHA256 签名 Webhook 指令，结合 `POST /api/v1/system-update/hooks/{operationId}/feedback` 主动推流回执、`statusProbeUrl`/`versionProbeUrl` 主动探活收敛与 `leaseSeconds` 阶段租约超时熔断。
- **SSE 跨重启无缝续订时序**：
  1. 调用 `POST /api/v1/admin/system-update/apply` 获取 `operationId`；
  2. 订阅 `GET /api/v1/admin/system-update/operations/{operationId}/events`，消费 `snapshot` 与各阶段 `phase_receipt`（包含 `seq`、`phase`、`status`、`percent`、`downloadedBytes`、`totalBytes`、`speedBytesPerSec`、`observedVersion`、`summary`）；
  3. 当 `managed_daemon` 进入切换移交时，服务端立即下发 `event: handover_restarting`（附带 `retry: 1500`）并主动优雅闭合 SSE 连接；新世代进程就绪后，客户端携带 `Last-Event-ID: <seq>` 自动重连，服务端补齐 `system-updater` 写入的重启期 NDJSON 回执并继续推送后续批次直至 `event: completed`。

请求示例（配置后端托管前端静态包并挂载校验脚本钩子）：

```http
PUT /api/v1/admin/system-update/targets/web-frontend HTTP/1.1
Authorization: Bearer <admin-session-token>
Content-Type: application/json

{
  "displayName": "Web SPA Bundle",
  "component": "dokidoki-web",
  "driver": "hosted_directory",
  "batchOrder": 10,
  "serveStatic": true,
  "spaFallback": true,
  "reloadHint": "soft_navigation",
  "retainGenerations": 3,
  "hooks": {
    "validateService": {
      "scriptId": "smoke-check-web.sh",
      "timeoutSeconds": 30,
      "onFailure": "abort_and_rollback",
      "env": {
        "SMOKE_PATH": "/hosted-ui/web-frontend"
      }
    }
  }
}
```

## 错误示范与排障

### 使用浏览器会话 Cookie 调用高敏更新控制接口

- **错误写法**：
  ```http
  POST /api/v1/admin/system-update/apply HTTP/1.1
  Cookie: dokidoki_session=<opaque-session>
  Origin: https://console.dokidoki.example
  Content-Type: application/json

  {"action": "upgrade", "version": "1.5.0"}
  ```
- **错误响应（`401 Unauthorized`）**：返回 `auth.bearer_required`。
- **原因与正确写法**：修改更新源、变更目标驱动/脚本绑定、预置产物、触发切换与取消操作均挂载 `RequireBearerOnly`，调用方必须显式携带 `Authorization: Bearer <session-token>`。

### 禁用前端更新时后端新版本触发 `compatiblePeers` 协同版本阻断

- **错误写法**：目标 `web-frontend`（组件 `dokidoki-web`）被设为 `driver: "disabled"` 且停留在 `1.2.0`，而候选版本 `1.5.0` 的服务端资源声明了 `compatiblePeers: {"dokidoki-web": ">=1.4.0 <2.0.0"}`，管理员仍直接提交 `POST /api/v1/admin/system-update/apply`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "systemupdate.incompatible_peer",
      "message": "Peer component dokidoki-web does not satisfy compatibility constraint >=1.4.0 <2.0.0.",
      "params": {
        "peer": "dokidoki-web",
        "constraint": ">=1.4.0 <2.0.0"
      },
      "requestId": "7a31d0c94e1248fba9013d2e8b40f112"
    }
  }
  ```
- **原因与正确写法**：控制面会将 `disabled` 与 `observe_only` 目标的当前运行版本一并纳入 `compatiblePeers` SemVer 范围校验，防止单边升级导致前后端契约失配。先启用或外部升级 `dokidoki-web` 至满足约束的版本后再执行切换。

### 绑定未在宿主机白名单目录预置的脚本文件名或越界环境变量

- **错误写法**：在 `PUT /api/v1/admin/system-update/targets/{targetId}` 中传入 `"scriptId": "../deploy.sh"` 或未放入 `UPDATE_SCRIPTS_DIR` 的脚本名，或在 `env` 中覆盖 `PATH` / `LD_PRELOAD` / `DD_UPDATE_*`。
- **错误响应（`422 Unprocessable Entity`）**：脚本路径非法或不在白名单目录时返回 `systemupdate.script_not_allowed`；保留环境变量或驱动参数非法时返回 `systemupdate.invalid_target`。
- **原因与正确写法**：为杜绝控制台凭据泄露演变为任意远程命令执行，服务端永不执行内联 Shell 字符串，仅允许引用 `GET /api/v1/admin/system-update/scripts` 返回的单段白名单脚本 ID。

### 远端 Webhook 回执缺少合法 HMAC 签名或超出时间窗

- **错误写法**：外部部署代理调用 `POST /api/v1/system-update/hooks/{operationId}/feedback` 时未携带 `X-DokiDoki-Timestamp` / `X-DokiDoki-Signature`，或时间戳偏离超过 5 分钟。
- **错误响应（`401 Unauthorized`）**：返回 `systemupdate.unauthorized_callback`。
- **原因与正确写法**：回执发送方须以目标配置的共享密钥对 `<unixTimestamp>.<rawJsonBody>` 计算 HMAC-SHA256，并在请求头填入 `X-DokiDoki-Signature: sha256=<hex>`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `systemupdate.unauthorized_callback` | `401` | 远端阶段回执 HMAC-SHA256 签名不匹配或时间戳超出 5 分钟防重放窗口 | 核对目标 Webhook 共享密钥与节点时钟同步状态 |
| `systemupdate.version_not_found` | `404` | 请求的目标版本不存在于当前更新通道索引中（`params.version` 回传版本号） | 重新执行 `check` 刷新可用版本列表 |
| `systemupdate.target_not_found` | `404` | 指定的 `targetId` 不存在或不属于有效的 `remote_webhook` 目标 | 调用 `GET .../targets` 核对已注册目标标识 |
| `systemupdate.operation_not_found` | `404` | 指定的 `operationId` 操作单不存在 | 返回操作流水列表重新选择有效操作单 |
| `systemupdate.bundle_not_hosted` | `404` | 请求的 `targetId` 未开启 `hosted_directory` + `serveStatic`，或静态资产路径不存在 | 确认该目标已完成静态包激活且路径无越界 |
| `systemupdate.source_not_configured` | `409` | 更新源处于 `disabled` 模式，或 `default` 模式下未配置默认源地址 | 先配置有效的更新源后再执行检查或预置 |
| `systemupdate.host_not_managed` | `409` | 活跃目标包含 `managed_daemon`，但当前宿主处于 `disabled` 或 `advisory` 模式 | 在容器环境中将目标驱动切换为 `hosted_directory`/`remote_webhook`/`observe_only`，或由外部编排器滚动镜像 |
| `systemupdate.operation_busy` | `409` | 已有另一项更新操作正在执行中 | 订阅当前在途操作的 SSE 事件流等待收敛后再提交 |
| `systemupdate.operation_not_cancellable` | `409` | 操作单已进入 `handover_restarting` 守护进程移交或已处于终态 | 等待宿主监管器完成探活收敛或自动回滚 |
| `systemupdate.already_on_version` | `409` | 目标版本与当前运行版本相同 | 刷新状态页，无需重复提交 |
| `systemupdate.action_direction_mismatch` | `409` | `action` 非 `upgrade`/`rollback`，或请求动作与实际版本号比较方向相反 | 按 `check` 响应中的 `action` 字段传递匹配动作 |
| `systemupdate.upgrade_base_too_old` | `409` | 当前版本低于目标版本要求的最低跃迁基线（`params.minVersion` 回传过桥版本） | 先升级并运行不低于 `minVersion` 的中间跳板版本 |
| `systemupdate.upgrade_blocked_source` | `409` | 当前运行版本命中目标版本 `blockedFromVersions` 直接跃迁黑名单 | 按发行说明先升级至安全过渡补丁版本 |
| `systemupdate.release_retracted` | `409` | 目标版本已被更新源 `policy.retracted` 标记为撤回熔断 | 改选 `redirectVersion` 或通道内其他未撤回版本 |
| `systemupdate.rollout_hold` | `409` | 当前节点 `nodeId` 未命中灰度放量比例桶位且未显式开启 `bypassRollout` | 等待放量比例扩大，或在策略允许人工旁路时显式勾选旁路灰度 |
| `systemupdate.incompatible_peer` | `409` | 协同组件版本不满足 `compatiblePeers` SemVer 范围约束（回传 `params.peer` 与 `params.constraint`） | 同步启用该协同目标一起升级，或先行升级对应外部服务 |
| `systemupdate.rollback_blocked_by_schema` | `409` | 目标回滚版本低于当前版本的 `activeMinRollback` 下界（`params.minRollbackVersion` 回传下界） | 禁止直接降级二进制，改走向前热修版本 |
| `systemupdate.pre_update_backup_failed` | `409` | 升级前自动全量备份（`preUpdateHook`）执行失败且未显式传入 `skipPreUpdateBackup` | 排查备份目标存储池空间与连通性，或紧急排障时显式开启跳过升级前备份 |
| `systemupdate.invalid_source` | `422` | `mode`/`authMode`/`channel` 非法、`customFeedUrl` 含用户信息或锚点、缺少凭据或跨源复用旧令牌 | 按表单校验规则修正更新源配置与逻辑密钥引用 |
| `systemupdate.invalid_version` | `422` | 版本号不是合法的语义化版本（SemVer） | 提交通道列表返回的规范语义化版本号 |
| `systemupdate.invalid_target` | `422` | 目标标识、驱动枚举、批次序号、远端 URL 或钩子环境变量参数不合法 | 核对目标表单字段约束并移除保留环境变量名 |
| `systemupdate.script_not_allowed` | `422` | 钩子引用的 `scriptId` 含路径分隔符或不在宿主机 `UPDATE_SCRIPTS_DIR` 白名单内 | 仅从 `GET .../scripts` 返回的已部署脚本列表中选择 |
| `systemupdate.invalid_feedback` | `422` | 远端阶段回执 JSON 体积超限、存在未知字段、`seq` 为零或阶段/状态枚举非法 | 按 `SystemUpdateRemoteFeedbackInput` Schema 构造回执负载 |
| `systemupdate.invalid_pagination` | `422` | `operations` 查询中 `page < 1` 或 `pageSize` 超出 `[1, 100]` | 重置为默认分页 `page=1&pageSize=20` |
| `systemupdate.blocked_address` | `422` | 更新源或资源 URL 解析到回环、私网或受限本地网段（且未列入 `allowed_private_cidrs`） | 更换为外部可达域名或在受控环境放行对应私网 CIDR |
| `systemupdate.ambiguous_resource` | `422` | 同一版本中存在多个对当前目标具有完全相同匹配特异度得分的候选资源 | 修正更新源 `resources[].match` 选择器使其唯一区分或为目标补充 `matchProfile`/`matchLabels` |
| `systemupdate.target_missing` | `422` | 候选版本未包含匹配全部活跃执行目标的资源包（`params.target` 回传平台名） | 检查更新源 `resources[]` 是否覆盖当前活跃目标集合 |
| `systemupdate.untrusted_signature` | `502` | 更新索引或通道清单签名无法通过 `trustedKeyIds` 任一公钥验签 | 核查镜像源签名是否完整以及受信公钥配置是否匹配 |
| `systemupdate.feed_expired` | `502` | 远端更新索引已超过 `expiresAt` 有效期，或开启 `requireFeedExpiry` 时缺失 `expiresAt` | 检查发布源索引刷新任务与本机时钟 |
| `systemupdate.invalid_contract` | `502` | 远端响应不符合 Update Source Schema v2 规范、触发 `sequence` 重放回退或资源缺失 | 检查更新源 JSON Schema 版本、字段完整性与单调递增 `sequence` |
| `systemupdate.script_execution_failed` | `502` | 自定义生命周期脚本退出码非零且失败策略为 `abort_and_rollback` | 查看操作单 `receipts[]` 中的 `exitCode` 与 `summary` 定位脚本故障 |
| `systemupdate.feed_unavailable` | `503` | 远端更新源连接超时、DNS 解析失败或所有候选镜像 URL 均返回上游错误 | 稍后重试或检查多镜像地址连通性 |
| `systemupdate.service_unavailable` | `503` | 本地宿主代理、持久化存储或随机数/密钥组件暂不可用 | 检查宿主守护进程与数据库连接状态后重试 |
