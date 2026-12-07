# 宿主热更新与世代回滚（`domains.systemupdate`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

面向管理控制台提供签名更新源配置、Update Feed v1 契约预检、通道版本兼容性评估、本地世代预解包（Stage）以及带就绪自愈的原子世代切换与回滚控制，协作消费 `releasefeed.client@1`、`releasehost.agent@1`、`secrets.read@1` 与 `audit.recorder@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/admin/system-update/status` | `RequirePermission` + `admin.system_update.read`（Cookie / Bearer / PAT） | 只读 · `Cache-Control: no-store` | 读取宿主运行模式（`disabled`/`advisory`/`managed`）、当前激活版本、本地缓存世代并自动对账已完成切换记录 |
| `GET /api/v1/admin/system-update/source` | `RequirePermission` + `admin.system_update.read` | 只读 · `Cache-Control: no-store` | 读取脱敏后的更新源模式、通道、认证方式、受信公钥指纹列表及防重放序列号水位 |
| `PUT /api/v1/admin/system-update/source` | `RequireBearerOnly` + `admin.system_update.manage`（拒收 Cookie 与 PAT，直查主库） | 幂等覆盖 · `Cache-Control: no-store` | 保存更新源模式（`default`/`custom`/`disabled`）、自定义镜像源地址及私有鉴权凭据，写入安全审计 |
| `POST /api/v1/admin/system-update/source/verify` | `RequireBearerOnly` + `admin.system_update.manage`（Bearer-Only 直查主库） | 只读演练（不落库）· `Cache-Control: no-store` | 在线拉取候选源通道索引与当前平台最新清单，校验公钥签名、SSR 防护与契约格式 |
| `POST /api/v1/admin/system-update/check` | `RequirePermission` + `admin.system_update.read`（Cookie 写请求校验 `Origin`） | 更新防重放水位 · `Cache-Control: no-store` | 拉取当前生效源的签名通道索引，按请求 `Accept-Language` 协商发行说明并逐版本评估升降级准入状态 |
| `POST /api/v1/admin/system-update/stage` | `RequireBearerOnly` + `admin.system_update.manage`（Bearer-Only 直查主库） | 幂等预置 · `Cache-Control: no-store` | 在 `managed` 模式下下载目标版本归档、校验签名摘要并解包至本地世代缓存，不触发进程重启 |
| `POST /api/v1/admin/system-update/apply` | `RequireBearerOnly` + `admin.system_update.manage`（Bearer-Only 直查主库） | 非幂等状态转移 · `Cache-Control: no-store` | 向宿主监管进程提交 `upgrade` 或 `rollback` 世代切换指令并创建 `UUIDv7` 操作单 |
| `GET /api/v1/admin/system-update/operations` | `RequirePermission` + `admin.system_update.read` | 只读 · `Cache-Control: no-store` | 分页查询历史升级与回滚操作流水（默认 `page=1&pageSize=20`，最大 `100`） |

## 能力详解与调用示例

### 自定义私有更新源验证与保存

- **前置条件与高敏通道隔离**：
  1. 凡涉及修改更新源或操控宿主二进制世代的四个管理端点（`PUT .../source`、`POST .../source/verify`、`POST .../stage`、`POST .../apply`）均强制经过 `RequireBearerOnly` + `admin.system_update.manage`，仅接受请求头 `Authorization: Bearer <session-token>`，严拒浏览器 `dokidoki_session` Cookie 与 `dk_pat_` 令牌；
  2. 推荐先调用 `POST /api/v1/admin/system-update/source/verify` 完成签名、平台包存在性与内网地址拦截演练，确认 `200` 后再调用 `PUT /api/v1/admin/system-update/source` 持久化。
- **字段与凭据保留约束**：
  - `mode="custom"` 时，`customFeedUrl` 必须为无用户信息、无查询串与锚点的 `http`/`https` URL（长度 `<= 512`），且解析出的 IP 不得落入回环或私网受限网段；
  - `authMode="secret_ref"` 时，`secretResource` 须匹配 `^[a-z0-9][a-z0-9._-]{0,127}$`，指向的密钥 JSON 内容必须包含非空 `"token"` 字符串字段；
  - `authMode="bearer"` 时，响应体永不回显明文令牌（仅返回 `"hasCredentials": true`）；若对同一源 Origin 再次调用 `verify` 或 `PUT` 且 `bearerToken` 留空，服务端自动复用已存令牌；
  - 仅当 `mode`、`customFeedUrl` 与 `channel` 三者均未改变时保留 `lastSequence` 防重放水位，切换源或通道时水位归零。

请求示例（预检自定义镜像源）：

```http
POST /api/v1/admin/system-update/source/verify HTTP/1.1
Authorization: Bearer <admin-session-token>
Content-Type: application/json

{
  "mode": "custom",
  "customFeedUrl": "https://releases.mirror.example/dokidoki",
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
    "latestVersion": "1.4.0",
    "matchedKeyId": "dk-rel-2026-ed25519",
    "targetPlatform": "linux-amd64",
    "targetPresent": true,
    "releaseCount": 6
  }
}
```

### 检查版本兼容性、预置解包与原子世代切换

- **多步升级/回滚调用时序**：
  1. `GET /api/v1/admin/system-update/status`：确认宿主 `mode` 为 `"managed"`（容器或只读部署为 `"advisory"` 或 `"disabled"`，仅允许检视版本，禁止 `stage` 与 `apply`）；
  2. `POST /api/v1/admin/system-update/check`：获取候选版本列表，前端依据每项的 `action`（`upgrade` / `rollback` / `none`）、`allowed` 布尔值与 `blockReason` 渲染可执行按钮；
  3. `POST /api/v1/admin/system-update/stage`（可选但推荐）：提前将目标版本下载并验签解包至本地磁盘，避免切换窗口期受远端带宽拖累；
  4. `POST /api/v1/admin/system-update/apply`：传入与版本方向严格匹配的 `action`（`"upgrade"` 或 `"rollback"`）与语义化版本号 `version`。若目标世代已在本地缓存（`cachedVersions`），`apply` 支持离线直接回滚，无需访问远端更新源；
  5. 切换指令返回 `201 Created`（初始 `status: "switching"`）后，轮询 `GET /api/v1/admin/system-update/status` 或 `GET /api/v1/admin/system-update/operations` 观察最终收敛状态。

请求示例（触发原子升级切换）：

```http
POST /api/v1/admin/system-update/apply HTTP/1.1
Authorization: Bearer <admin-session-token>
Content-Type: application/json

{
  "action": "upgrade",
  "version": "1.4.0"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "operationId": "0194a1c8-3e10-7000-9b12-4a5f8c210e33",
    "action": "upgrade",
    "fromVersion": "1.3.2",
    "targetVersion": "1.4.0",
    "status": "switching",
    "actorAccountId": "01940010-1a2b-7000-8000-000000000001",
    "createdAt": "2026-12-07T15:30:00Z"
  }
}
```

## 错误示范与排障

### 使用浏览器会话 Cookie 调用更新源修改或世代切换接口

- **错误写法**：
  ```http
  POST /api/v1/admin/system-update/apply HTTP/1.1
  Cookie: dokidoki_session=<opaque-session>
  Origin: https://console.dokidoki.example
  Content-Type: application/json

  {"action": "upgrade", "version": "1.4.0"}
  ```
- **错误响应（`401 Unauthorized`）**：
  ```json
  {
    "error": {
      "code": "auth.bearer_required",
      "message": "This endpoint requires Bearer token authentication; session cookies are not accepted.",
      "requestId": "7a31d0c94e1248fba9013d2e8b40f112"
    }
  }
  ```
- **原因与正确写法**：替换服务端可执行二进制与篡改更新源属于最高等级宿主控制动作，四个管理写/验签端点统一挂载 `RequireBearerOnly`。管理控制台必须显式携带 `Authorization: Bearer <session-token>`。

### 在容器/只读模式（非 `managed`）下调用 `stage` 或 `apply`

- **错误写法**：容器化部署实例（`status.mode == "advisory"`）调用 `POST /api/v1/admin/system-update/stage`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "systemupdate.host_not_managed",
      "message": "Self-update switching is disabled in read-only or container runtime mode.",
      "requestId": "7a31d0c94e1248fba9013d2e8b40f112"
    }
  }
  ```
- **原因与正确写法**：容器与不可变镜像环境由外部编排器接管镜像滚动，宿主不持有自更新监管器。客户端加载页面时先读取 `GET .../status` 中的 `mode`，非 `"managed"` 时隐藏预置与切换操作入口，仅展示 `check` 版本提示。

### 跨不可逆 Schema 下界强行回滚或 `action` 方向反传

- **错误写法**：当前激活版本 `1.4.0` 声明了 `activeMinRollback: "1.4.0"`（含不可逆数据迁移），客户端仍发起 `{"action": "rollback", "version": "1.3.2"}`；或对高于当前版本的目标传 `"action": "rollback"`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "systemupdate.rollback_blocked_by_schema",
      "message": "Rolling back below 1.4.0 is blocked due to irreversible schema changes.",
      "params": {
        "minRollbackVersion": "1.4.0"
      },
      "requestId": "7a31d0c94e1248fba9013d2e8b40f112"
    }
  }
  ```
- **原因与正确写法**：执行 `apply` 前以 `check` 返回的 `allowed`、`action` 及 `blockReason` 为准；当 `activeMinRollback` 高于目标版本时，需通过数据库备份恢复或向前发布修复补丁版本，不可直接降级二进制。

### 自定义更新源指向内网地址触发 SSRF 拦截

- **错误写法**：`customFeedUrl` 传入 `http://127.0.0.1:9000/feed` 或云厂商元数据地址 `http://169.254.169.254/...`。
- **错误响应（`422 Unprocessable Entity`）**：返回 `systemupdate.blocked_address`。
- **原因与正确写法**：`releasefeed.client` 在建连阶段对 DNS 解析结果执行私网与链路本地网段阻断，自定义镜像源须部署在受控公网或经白名单代理暴露的合法域名上。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `systemupdate.invalid_source` | `422` | `mode`/`authMode`/`channel` 非法、`customFeedUrl` 含查询串或语法错误、缺少 `bearerToken` 或 `secretResource` 未就绪 | 按表单校验规则修正更新源配置与逻辑密钥引用 |
| `systemupdate.invalid_version` | `422` | `version` 不是合法的语义化版本号（SemVer） | 仅提交通道列表返回的规范版本号 |
| `systemupdate.invalid_pagination` | `422` | `operations` 查询中 `page < 1` 或 `pageSize` 超出 `[1, 100]` | 重置为默认分页 `page=1&pageSize=20` |
| `systemupdate.blocked_address` | `422` | 更新源 URL 解析到回环、私网或受限本地网段 | 更换为外部可达的合法镜像源域名 |
| `systemupdate.target_missing` | `422` | 目标版本在通道中未提供当前宿主 OS/Arch 平台归档（`params.target` 回传平台名） | 检查构建产物是否覆盖当前服务端架构 |
| `systemupdate.version_not_found` | `404` | 请求的目标版本不存在于当前更新通道索引中（`params.version` 回传版本号） | 重新执行 `check` 刷新可用版本列表 |
| `systemupdate.source_not_configured` | `409` | 更新源处于 `disabled` 模式，或 `default` 模式下未编译内置默认源地址 | 先配置有效的自定义更新源后再执行检查或预置 |
| `systemupdate.host_not_managed` | `409` | 当前宿主处于 `disabled` 或 `advisory` 模式，不支持原地自更新切换 | 通过容器镜像或外部宿主机包管理器完成升级 |
| `systemupdate.operation_busy` | `409` | 宿主已有另一项预置或世代切换任务正在执行中 | 轮询 `GET .../status` 等待当前切换收敛后再操作 |
| `systemupdate.already_on_version` | `409` | 目标版本与当前运行中的 `activeVersion` 相同 | 刷新状态页，无需重复提交 |
| `systemupdate.action_direction_mismatch` | `409` | `action` 非 `upgrade`/`rollback`，或请求动作与实际版本号大小方向相反 | 按 `check` 响应中的 `action` 字段传递匹配动作 |
| `systemupdate.upgrade_base_too_old` | `409` | 当前版本低于目标版本要求的最低跃迁基线（`params.minVersion` 回传过桥版本） | 先升级并运行不低于 `minVersion` 的中间跳板版本 |
| `systemupdate.rollback_blocked_by_schema` | `409` | 目标回滚版本低于当前版本的 `activeMinRollback` 下界（`params.minRollbackVersion` 回传下界） | 禁止直接回退二进制，改走向前热修版本 |
| `systemupdate.untrusted_signature` | `502` | 通道索引或发行清单签名无法通过 `trustedKeyIds` 任一公钥验签 | 核查镜像源签名文件是否被篡改或密钥是否轮换 |
| `systemupdate.feed_expired` | `502` | 远端更新通道索引已超过有效期时间戳 | 检查镜像同步任务是否停滞，以及本机时钟是否准确 |
| `systemupdate.invalid_contract` | `502` | 远端响应不符合 Update Feed v1 规范、触发序列号重放回退或归档产物缺失 | 检查自定义镜像源目录结构与单调递增 `sequence` |
| `systemupdate.feed_unavailable` | `503` | 远端更新源连接超时、DNS 解析失败或上游返回临时错误 | 稍后重试或切换至备用镜像源 |
| `systemupdate.service_unavailable` | `503` | 本地宿主代理、持久化存储或随机数/密钥组件暂不可用 | 检查宿主守护进程与数据库连接状态后重试 |
