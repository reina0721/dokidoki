# 个人数据异步加密导出（`domains.dataexport`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

聚合全站各业务域注册到 `dataexport.sources@1` 插槽的数据源，异步打包生成单次口令保护的 AES-256 加密 ZIP 归档，并提供状态查询、短效预签名下载链接签发及到期对象自动清理。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/me/data-exports` | `RequireSession`（Cookie / 会话 Bearer；Cookie 写校验同源 `Origin`） | 非幂等 · `admission.Guarded` 限流 + `24h` 冷却 + 写审计 `dataexport.request` | 创建异步个人数据导出任务（无请求体），当场返回唯一一次明文解压口令 `archivePassword` |
| `GET /api/v1/me/data-exports` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 按创建时间倒序分页查询当前账号的导出任务状态、口令掩码提示与过期时间（`pageSize` 上限 `50`） |
| `GET /api/v1/me/data-exports/{exportId}/download` | `RequireSession`（严格校验归属账号） | 只读签发预签名 URL · `Cache-Control: no-store` + 写审计 `dataexport.download` | 为处于 `ready` 且未过期的导出归档签发有效期 `5` 分钟的对象存储直连下载链接 |
| `GET /api/v1/admin/users/{uid}/data-exports` | `RequirePermission` + `admin.users.read` | 只读 · `Cache-Control: no-store` | 管理员按 UID 分页查询目标用户的个人数据导出记录与 24 小时冷却状态 |
| `POST /api/v1/admin/users/{uid}/data-exports/reset-cooldown` | `RequirePermission` + `admin.accounts.moderate` | 幂等 · 写审计 `dataexport.admin.reset_cooldown` | 管理员清除目标用户遗失口令后的 24 小时导出冷却限制 |

## 能力详解与调用示例

### 异步 AES-256 ZIP 打包与三步下载编排

- **单次明文口令与后台归档生命周期**：
  1. **发起导出并立即提示保存口令**：调用 `POST /api/v1/me/data-exports`，服务端生成 `UUIDv7` 格式 `exportId` 与 `20` 位高熵解压口令（去易混淆字符表 `ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789`）。**明文 `archivePassword` 仅在该 `201 Created` 响应中返回一次**，数据库仅持久化首尾各保留 2 位的掩码提示 `archivePasswordHint`（如 `Ab****************89`），临时任务载荷在异步打包完成后即刻清零；
  2. **轮询打包状态**：后台队列任务 `dataexport.package`（最多重试 `3` 次）遍历所有导出源收集 JSON 快照，连同含 SHA-256 校验清单的 `manifest.json` 一并写入 WinZip AE-2 `AES-256` 加密 ZIP，上传至私有对象键 `data-exports/<accountId>/<exportId>.zip`。客户端通过 `GET /api/v1/me/data-exports` 观察 `status` 从 `queued` → `processing` 演进为 `ready`（若发生不可恢复异常则置为 `failed` 并附内部诊断码 `errorCode`）；
  3. **换取短效下载链接**：当 `status` 为 `ready` 时，调用 `GET /api/v1/me/data-exports/{exportId}/download` 获取对象存储预签名 GET URL（`downloadUrl`，默认响应下载文件名 `dokidoki-export-<exportId>.zip`）。
- **冷却期、归档保留期与链接有效期三重时间窗**：
  - **申请冷却期（`24` 小时）**：当账号存在 `queued`/`processing` 进行中任务，或近 `24` 小时内已发起过非 `failed` 状态的导出请求时，再次申请返回 `429 dataexport.cooldown_active` 及精确剩余 `Retry-After` 秒数；**生成失败（`failed`）的任务不占用冷却配额**，允许用户立即重新发起；
  - **归档保留期（`7` 天）**：打包完成（`readyAt`）起保留 `7` 天（`expiresAt`），后台定时任务 `dataexport.expire-sweep` 每小时扫描过期记录，物理删除对象存储中的 ZIP 文件并将状态翻转为 `expired`；
  - **预签名下载链接有效期（`5` 分钟）**：每次调用 `/download` 动态签发 `5` 分钟（`DownloadURLTTL = 5m`）短效链接；链接过期而归档本身仍在 `7` 天保留期内时，再次调用 `/download` 即可重新换取新链接。

请求示例（发起个人数据导出）：

```http
POST /api/v1/me/data-exports HTTP/1.1
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "exportId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "status": "queued",
    "archivePassword": "Ab9Km4Pq7Xz2Wn8Rt589",
    "archivePasswordHint": "Ab****************89",
    "requestedAt": "2026-12-07T12:00:00Z"
  }
}
```

请求与响应示例（换取 `5` 分钟短效下载链接）：

```http
GET /api/v1/me/data-exports/0194a1b0-7c42-7000-8a10-3d2e1f004b12/download HTTP/1.1
Cookie: dokidoki_session=<opaque-session>
```

```json
{
  "data": {
    "downloadUrl": "https://storage.dokidoki.example/data-exports/0194.../0194a1b0-7c42-7000-8a10-3d2e1f004b12.zip?X-Amz-Expires=300&...",
    "expiresAt": "2026-12-07T12:08:00Z",
    "fileSizeBytes": 184320
  }
}
```

## 错误示范与排障

### 未在创建成功弹窗引导保存 `archivePassword`，事后试图从列表找回明文口令

- **错误写法**：前端在 `POST /api/v1/me/data-exports` 返回 `201` 后直接跳转或刷新列表页，丢弃了响应中的 `archivePassword`，期望在 `GET /api/v1/me/data-exports` 或 `/download` 中再次读取口令。
- **后果与正确写法**：服务端数据库从不落盘明文解压口令，列表接口仅能返回掩码 `archivePasswordHint`。前端必须在 `POST` 返回 `201` 时弹出模态框展示一键复制与确认勾选（“我已妥善保存解压密码”）；若用户遗失口令，只能等待 `24` 小时冷却期结束后重新发起一次导出。

### 归档尚未就绪或超过 `7` 天保留期时调用 `/download`

- **错误写法**：
  1. `POST` 创建导出后立即调用 `GET /api/v1/me/data-exports/{exportId}/download`；
  2. 归档超过 `expiresAt`（`7` 天）后仍点击旧记录的下载按钮。
- **错误响应（`409 Conflict` / `410 Gone`）**：
  ```json
  {
    "error": {
      "code": "dataexport.not_ready",
      "message": "The personal data export archive is still being prepared.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：仅对 `status === "ready"` 且当前时间早于 `expiresAt` 的条目开放“获取下载链接”按钮；收到 `410 dataexport.expired` 时将本地条目状态刷新为已过期并引导用户重新申请。

### 分页查询 `pageSize` 传入 `100` 触发校验失败

- **错误写法**：复用其他列表接口的习惯调用 `GET /api/v1/me/data-exports?page=1&pageSize=100`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "dataexport.invalid_pagination",
      "message": "The pagination parameters are invalid.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：本模块 `GET /api/v1/me/data-exports` 的单页上限为 `50`（默认 `20`），请求 `pageSize` 须控制在 `[1, 50]` 范围内。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `dataexport.invalid_id` | `422` | `{exportId}` 长度不在 `8–64` 之间或包含字母、数字、`_`、`-` 以外的字符 | 使用列表或创建响应返回的原始 `exportId` |
| `dataexport.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 50]` 或偏移窗口越界 | 使用默认分页 `page=1&pageSize=20` |
| `dataexport.cooldown_active` | `429` | 当前存在 `queued`/`processing` 任务，或近 `24` 小时内已发起过非失败导出（附 `Retry-After` 头） | 按 `Retry-After` 秒数展示下次可申请时间，引导下载既有归档 |
| `dataexport.rate_limited` | `429` | 导出请求触发账号级 `admission.Guarded` 频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数退避后重试 |
| `dataexport.not_found` | `404` | `{exportId}` 不存在或不属于当前登录账号 | 刷新导出记录列表 |
| `dataexport.not_ready` | `409` | 导出任务仍处于 `queued` 或 `processing` 打包阶段 | 延迟轮询 `GET /api/v1/me/data-exports` 等待状态变为 `ready` |
| `dataexport.failed` | `409` | 导出归档生成失败（`status === "failed"`） | 失败任务不锁冷却期，引导用户直接重新调用 `POST /api/v1/me/data-exports` |
| `dataexport.expired` | `410` | 归档已超过 `7` 天保留期或已被后台清理任务回收 | 禁用该条记录下载入口并引导重新发起导出 |
| `dataexport.service_unavailable` | `503` | 存储库、异步任务队列、对象存储签名或随机源暂不可用 | 提示服务暂不可用，稍后重试 |
