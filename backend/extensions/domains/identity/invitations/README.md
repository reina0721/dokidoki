# 注册邀请码（`domains.invitations`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理用户自助签发 `XXXX-XXXX-XXXX` 格式注册邀请码、邀请可用性预检及管理后台核销溯源与封停，同时向注册 Saga 流程提供单叶 CAS 原子核销与补偿释放端口（`invitations.claim@1`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/me/invitations` | `RequireActiveSession`（非禁言/非封禁；Cookie 写校验同源 `Origin` 与 `admission.AllowOrigin`） | 非幂等 · `admission.Guarded` 限流 + `7` 天账号冷却 | 为当前账号签发一枚新的 12 位分组大写字母数字邀请码（无请求体） |
| `GET /api/v1/me/invitations` | `RequireSession`（Cookie / 会话 Bearer；禁言账号可查阅历史记录） | 只读 · `Cache-Control: no-store` | 分页列出当前账号已生成的邀请码、停用标记及被邀请人核销信息 |
| `GET /api/v1/invitations/{code}/availability` | 公开匿名可调 | 只读 | 注册前预检指定邀请码当前是否可被核销 |
| `GET /api/v1/admin/invitations` | `RequirePermission` + `admin.invitations.read` | 只读 · `Cache-Control: no-store` | 按状态（`available`/`used`/`disabled`）、签发人 UID、核销人 UID 与码值关键字分页检索全站邀请码台账 |
| `POST /api/v1/admin/invitations/batch` | `RequirePermission` + `admin.invitations.write`（Cookie 写校验同源 `Origin`） | 非幂等 · 写审计 `invitations.admin.batch_create` | 管理员批量签发 `1–100` 枚注册邀请码（不受个人 7 天冷却限制） |
| `GET /api/v1/admin/invitations/{code}` | `RequirePermission` + `admin.invitations.read` | 只读 · `Cache-Control: no-store` | 查询已核销邀请码对应的被邀请人 `assigneeUid`、`assigneeAccountId` 与核销时间 |
| `DELETE /api/v1/admin/invitations/{code}` | `RequirePermission` + `admin.invitations.write`（Cookie 写校验同源 `Origin`） | 幂等停用 · 写审计 `invitations.admin.disable` | 停用指定邀请码使其无法再被注册核销 |

## 能力详解与调用示例

### 邀请码签发、双重冷却期与 `Retry-After`

- **前置条件与单叶串行冷却保护**：
  1. 调用方必须处于正常活跃会话态（`RequireActiveSession`，禁言或封禁账号禁止签发），且请求来源须通过 `admission.Guarded` 策略校验；
  2. 服务端先在事务外通过 `accounts.issuer` 核验签发人状态与注册时间，随后在 `domains.invitations` 所属库的自有事务内对私有 `invitation-issuer-locks` 集合加锁串行校验两重 `7` 天（`604800` 秒）时间窗（零跨叶共享数据库事务）：
     - **新号静默期**：账号注册时长不足 `7` 天时拒绝签发，返回 `429 invitations.new_account_cooldown`；
     - **签发间隔冷却**：过去 `7` 天内已成功生成过邀请码时拒绝签发，返回 `429 invitations.cooldown_active`；
  3. 触发上述任一 `429`（含 `admission.Guarded` 瞬时并发频控 `invitations.rate_limited`）时，响应头均携带精确的 `Retry-After` 秒数。
- **编码规格**：邀请码固定由大写英文字母 `A-Z` 与数字 `0-9` 组成，格式为 `^[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}$`（例如 `9K4M-2P7X-8Q1W`）；请求不接受任何自定义码值或 JSON 消息体。

请求示例（签发邀请码）：

```http
POST /api/v1/me/invitations HTTP/1.1
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "invitationId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "code": "9K4M-2P7X-8Q1W",
    "createdAt": "2026-12-07T12:00:00Z"
  }
}
```

### 注册前可用性预检与管理溯源

- **公开预检不泄露枚举细节**：
  `GET /api/v1/invitations/{code}/availability` 仅在 `{code}` 语法不匹配 `^[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}$` 时返回 `422 invitations.invalid_code`；对于语法合法但不存在、已被管理员停用（`disabled: true`）或已被他人注册占用的邀请码，统一返回 `200 OK` 且 `"available": false`，避免匿名探测区分码池状态。
- **管理端核销溯源与停用**：
  - `GET /api/v1/admin/invitations/{code}` 专用于追溯**已使用**邀请码的流向：若邀请码有效但尚未被注册使用，返回 `409 invitations.unassigned`；若邀请码不存在或已被停用且从未使用，返回 `404 invitations.not_found`；
  - `DELETE /api/v1/admin/invitations/{code}` 将目标码标记为停用并写入 `invitations.admin.disable` 审计事件，成功返回 `204 No Content`。

## 错误示范与排障

### 忽略 `429` 冷却响应头或将小写/无连字符邀请码直接拼入路径

- **错误写法**：
  1. 用户输入小写或去连字符的 `9k4m2p7x8q1w` 后，前端未规范化即请求 `GET /api/v1/invitations/9k4m2p7x8q1w/availability`；
  2. 收到 `429` 后未读取 `Retry-After` 响应头，直接允许用户连续点击重试。
- **错误响应（`422 Unprocessable Entity` / `429 Too Many Requests`）**：
  ```json
  {
    "error": {
      "code": "invitations.cooldown_active",
      "message": "You have recently generated an invitation code. Please wait before creating another.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：客户端输入框应自动将用户输入转为大写并按 `4-4-4` 插入 `-` 连字符后再调用接口；遇到 `429` 时读取 `Retry-After` 秒数禁用“生成邀请码”按钮并展示剩余冷却提示。

### 管理后台调用 `GET /api/v1/admin/invitations/{code}` 检查未使用邀请码

- **错误写法**：管理员拿到一枚刚签发、尚未被任何人注册的邀请码，调用 `GET /api/v1/admin/invitations/9K4M-2P7X-8Q1W` 期望查看邀请码详情。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "invitations.unassigned",
      "message": "This invitation code has not been used yet.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：该管理接口语义是“查询邀请码被哪个账号核销”，未核销状态明确以 `409 invitations.unassigned` 区分。管理台捕获该错误码时应直接渲染“有效 · 尚未被注册使用”，而非当作系统报错。

### 跨源或缺失允许来源头触发准入拒绝

- **错误写法**：非受信外部站点或缺失受控来源上下文调用 `POST /api/v1/me/invitations`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "invitations.origin_denied",
      "message": "This request origin is not permitted.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：签发流程在事务内执行 `admission.AllowOrigin` 准入校验，浏览器端必须从配置的受信站点同源发起请求。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `invitations.invalid_code` | `422` | `{code}` 不符合 `^[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}$` 格式 | 自动转为大写并格式化为 `XXXX-XXXX-XXXX` 后再提交 |
| `invitations.invalid_input` | `422` | 管理端邀请码查询/批量签发的过滤状态、`creatorUid`/`assigneeUid`、签发数量或原因参数非法 | 按界面约束校验过滤与批量签发参数后重试 |
| `invitations.origin_denied` | `403` | 请求来源未通过 `admission.Guarded` 来源准入策略 | 确保从 DokiDoki 官方受信前端源发起请求 |
| `invitations.rate_limited` | `429` | 签发请求触发账号级瞬时并发/频控上限（含 `Retry-After` 头） | 按 `Retry-After` 秒数退避重试 |
| `invitations.new_account_cooldown` | `429` | 当前账号注册未满 `7` 天（`Retry-After: 604800`） | 提示新账号满 7 天后方可生成邀请码 |
| `invitations.cooldown_active` | `429` | 当前账号近 `7` 天内已签发过邀请码（`Retry-After: 604800`） | 禁用签发按钮并引导用户查看下方已生成列表 |
| `invitations.not_found` | `404` | 签发人账号不存在、目标邀请码不存在，或管理端查询已停用且未核销的邀请码 | 核对邀请码拼写是否准确 |
| `invitations.unassigned` | `409` | 管理端查询尚未被任何新用户核销的有效邀请码 | 在管理台界面展示“未使用”状态徽标 |
| `invitations.invalid_pagination` | `422` | `GET /api/v1/me/invitations` 的 `page < 1`、`pageSize` 超出 `[1, 100]` 或偏移越界 | 重置为默认分页 `page=1&pageSize=20` |
| `invitations.service_unavailable` | `503` | 随机源异常、连续碰撞耗尽或底层数据库不可用 | 提示服务暂不可用，稍后重试 |
