# 受控逻辑密钥只读查询（`domains.secrets`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

面向管理控制台提供白名单逻辑密钥资源的只读检视入口，消费 `secrets.read@1` 端口，强制执行 `Bearer-Only` 直查主库鉴权、RBAC `admin.secrets.read` 权限核验与持久化安全审计。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/admin/secrets` | `RequirePermission` + `admin.secrets.read` | 只读 · `Cache-Control: no-store` | 列出已注册的白名单逻辑密钥资源元数据清册（不含任何明文键值） |
| `GET /api/v1/admin/secrets/{resource}` | `RequireBearerOnly` + `admin.secrets.read`（拒收 Cookie 与 PAT，绕过 L1 缓存直查主库会话与角色权限） | 只读 · `Cache-Control: no-store` | 读取已显式纳入白名单的逻辑密钥资源键值 JSON 对象并写入持久安全审计日志 |

## 能力详解与调用示例

### 读取白名单逻辑密钥资源

- **前置条件与高敏通道隔离**：
  1. 调用方必须持有有效的管理会话令牌，并通过请求头 `Authorization: Bearer <session-token>` 显式传递；
  2. 当前会话所属账号必须具备 `admin.secrets.read` 权限码（每次请求绕过权限缓存直查主库，角色撤权即时生效）；
  3. 目标 `{resource}` 必须匹配标识符语法 `^[a-z0-9][a-z0-9._-]{0,127}$`，且已在服务端密钥提供者白名单中显式绑定。
- **副作用与缓存控制**：
  - 无论读取成功还是被拒绝，均记录不可篡改的安全审计事件；
  - 成功响应强制携带 `Cache-Control: no-store`，禁止浏览器与中间代理落盘缓存敏感键值。

请求示例：

```http
GET /api/v1/admin/secrets/smtp.primary HTTP/1.1
Authorization: Bearer <admin-session-token>
Accept-Language: zh-Hans
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "resource": "smtp.primary",
    "values": {
      "endpoint": "smtp.internal.example:587",
      "keyVersion": "2026-12"
    }
  },
  "meta": {
    "requestId": "4c91f80e3b124d9aa2710f39d0c11b20"
  }
}
```

## 错误示范与排障

### 浏览器管理台直接复用 `dokidoki_session` Cookie 发起请求

- **错误写法**：
  ```http
  GET /api/v1/admin/secrets/smtp.primary HTTP/1.1
  Cookie: dokidoki_session=<opaque-session>
  ```
- **错误响应（`401 Unauthorized`）**：
  ```json
  {
    "error": {
      "code": "auth.bearer_required",
      "message": "This endpoint requires Bearer token authentication; session cookies are not accepted.",
      "requestId": "4c91f80e3b124d9aa2710f39d0c11b20"
    }
  }
  ```
- **原因与正确写法**：为彻底阻断跨站自动附带凭据读取高敏密钥，`RequireBearerOnly` 检测到仅携带 Cookie 时主动拒绝并写入拒绝审计。管理控制台须走内存态高敏 `Authorization: Bearer <session-token>` 请求客户端，且不可使用 `dk_pat_` 个人访问令牌替代。

### 传入物理文件路径、大写字母或未绑定的密钥名

- **错误写法**：调用 `GET /api/v1/admin/secrets/SMTP_Primary` 或尝试注入路径分隔符。
- **错误响应（`400 Bad Request` / `404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "secrets.invalid_resource",
      "message": "The requested secret resource identifier is invalid.",
      "requestId": "4c91f80e3b124d9aa2710f39d0c11b20"
    }
  }
  ```
- **原因与正确写法**：`{resource}` 仅接受全小写字母、数字及 `.`、`_`、`-` 组成的逻辑资源名（首字符须为小写字母或数字，总长不超过 128 字符）；未在配置白名单中注册的资源统一返回 `404 secrets.resource_not_found`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `secrets.invalid_resource` | `400` | `{resource}` 为空、包含大写字母/非法符号或超过 128 字符 | 校验逻辑资源标识符格式（`^[a-z0-9][a-z0-9._-]{0,127}$`） |
| `secrets.resource_not_found` | `404` | 请求的 `{resource}` 未纳入白名单或底层密钥项不存在（`params.resource` 回传资源名） | 核对服务端已注册的逻辑密钥名称 |
| `secrets.invalid_payload` | `502` | 上游密钥源返回的原始内容不是合法的 JSON键值对象 | 检查密钥提供者中该条目的 JSON 编码格式 |
| `secrets.provider_unavailable` | `503` | 密钥提供者未配置、连接超时或读取异常 | 检查密钥集成配置与上游健康状态后重试 |
