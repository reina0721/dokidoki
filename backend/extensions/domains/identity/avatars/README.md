# 用户头像直传签名会话（`domains.avatars`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

为已登录且未处于禁言限制态的用户签发头像图片存储直传会话授权，消费 `assets.avatar@1` 图像签名端口并执行 `admission.Signing` 同源与频控准入保护。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/avatars/upload-sessions` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin` + 签名准入同源校验） | 非幂等 · `admission.Signing` 账号级限流 · `Cache-Control: no-store` | 为当前登录账号的公开 `uid` 申请一次性的头像直传 `uploadUrl` 与 `assetKey` |

## 能力详解与调用示例

### 头像直传授权与资料绑定三步编排

- **前置条件**：
  1. 调用方必须处于有效登录态且未被禁言（`RequireActiveSession`；被禁言账号在会话守卫层直接拦截返回 `403 auth.account_muted`）；
  2. 请求必须满足上传签名准入策略（浏览器端须携带受信任站点 `Origin` 请求头，且未超出账号级 `admission.Signing` 签名速率配额）。
- **跨端点完整调用时序**：
  1. **申请直传会话**：调用 `POST /api/v1/avatars/upload-sessions`（无 JSON 请求体），获取 `201 Created` 返回的边缘直传地址 `data.uploadUrl` 与逻辑资产键 `data.assetKey`。
  2. **向图像存储边缘上传字节**：客户端直接将头像图像二进制流上传至 `uploadUrl`（图像字节流不经过业务 API 网关转发）。
  3. **提交资产键落库生效**：边缘上传返回成功后，调用 `domains.profiles` 的 `PATCH /api/v1/me/profile` 提交 `{"avatar": "<assetKey>"}` 正式绑定新头像、建立资产引用计数并主动失效全站用户资料卡 L1 缓存。仅完成前两步而未调用资料更新接口不会替换用户当前展示头像。

请求示例：

```http
POST /api/v1/avatars/upload-sessions HTTP/1.1
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "uploadUrl": "https://upload.dokidoki.example/direct/avatars/0194a1b0-7c42-7000-8a10-3d2e1f004b12?sig=8e21a...",
    "assetKey": "avatars/10042/0194a1b0-7c42-7000-8a10-3d2e1f004b12"
  }
}
```

## 错误示范与排障

### 误向签名接口直传 `multipart/form-data` 图片文件或跳过资料绑定

- **错误写法**：
  1. 将二进制头像图片包装为 `multipart/form-data` 直接 `POST` 到 `/api/v1/avatars/upload-sessions` 期望一步完成头像更换；
  2. 向 `uploadUrl` 上传成功后未再调用 `PATCH /api/v1/me/profile` 写回 `assetKey`，刷新主页发现头像未变化。
- **结果与排障原因**：`/api/v1/avatars/upload-sessions` 仅负责签发预签名直传凭据，不读取任何请求体图片字节，也不会修改用户资料文档。客户端必须按“签发授权 → 直传 `uploadUrl` → `PATCH /api/v1/me/profile` 绑定 `assetKey`”三步顺序串联。

### 跨非授信来源调用或连续高频刷新签名触发 `429`

- **错误写法**：在用户拖拽裁剪预览框的每次 `mousemove` 事件中重复调用 `POST /api/v1/avatars/upload-sessions`，或从不在白名单内的 `Origin` 发起请求。
- **错误响应（`429 Too Many Requests`，附 `Retry-After` 响应头）**：
  ```json
  {
    "error": {
      "code": "avatars.signing_denied",
      "message": "Avatar upload signing was rejected due to rate or origin limits.",
      "requestId": "5d12a9c40e714b8892c03f18a4d29e07"
    }
  }
  ```
- **原因与正确写法**：客户端应在用户本地完成图片选定与裁剪确认、点击“保存并上传”时才调用一次签名接口；收到 `429 avatars.signing_denied` 时核对请求 `Origin` 并严格按响应头 `Retry-After` 秒数退避等待。

### 禁言期间尝试更换头像

- **错误写法**：处于限时或永久禁言（`muted`）状态的账号调用 `POST /api/v1/avatars/upload-sessions`。
- **错误响应（`403 Forbidden`）**：由 `RequireActiveSession` 统一拦截并返回 `auth.account_muted`。前端在检测到当前账号处于禁言期时应提前置灰头像上传按钮。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `avatars.signing_denied` | `429` | 请求 `Origin` 未通过上传签名准入策略，或当前账号触发 `admission.Signing` 签名速率上限（附 `Retry-After` 头） | 核对同源 `Origin` 请求头，读取 `Retry-After` 秒数退避后再试 |
| `avatars.signing_failed` | `503` | 下游 `assets.avatar@1` 图像存储提供方不可用或签发直传会话失败 | 保留用户本地裁剪好的图像缓冲区，提示上传服务暂不可用并允许稍后重试 |
