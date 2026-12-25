# 实名认证与青少年模式（`domains.compliance`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理当前登录账号的单次实名核验（不落盘证件明文）与监护人 PIN 保护的青少年模式宵禁、每日时长配额与临时续航，并向 `sessionguard` 注入内容分级与青少年专属池访问裁决器（`sessionguard.compliance-evaluator`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me/realname-verification` | `RequireSession`（Cookie / 会话 Bearer；禁言账号可查询自身合规状态） | 只读 · `Cache-Control: no-store` | 查询当前账号脱敏实名认证状态、成年标记与认证时间 |
| `POST /api/v1/me/realname-verification` | `RequireSession`（Cookie 写校验同源 `Origin`） | 非幂等（单账号单次生效）· `admission.Credentials` 限流 + 写审计 `compliance.realname.verify` | 提交姓名与证件信息完成实名认证，仅持久化脱敏信息与证件摘要 |
| `GET /api/v1/me/youth-mode` | `RequireSession`（Cookie / 会话 Bearer） | 只读 · `Cache-Control: no-store` | 查询青少年模式开关、宵禁时段、今日已用/剩余秒数及当前锁定原因 |
| `PUT /api/v1/me/youth-mode` | `RequireSession`（Cookie 写校验同源 `Origin`） | 幂等状态更新 · `admission.Credentials` 限流 + 写审计 `compliance.youth_mode.update` | 校验或设置 4–6 位监护人 PIN，开启、修改或关闭青少年模式 |
| `POST /api/v1/me/youth-mode/heartbeat` | `RequireSession`（Cookie 写校验同源 `Origin`） | 非幂等累加 | 上报 `1–300` 秒前台活跃时长并返回最新剩余配额与锁定状态 |
| `POST /api/v1/me/youth-mode/extend` | `RequireSession`（Cookie 写校验同源 `Origin`） | 非幂等覆写到期时间 · `admission.Credentials` 限流 + 写审计 `compliance.youth_mode.extend` | 验证监护人 PIN 后临时豁免宵禁与配额锁定 `1–120` 分钟 |
| `GET /api/v1/admin/users/{uid}/compliance` | `RequirePermission` + `admin.users.read` | 只读 · `Cache-Control: no-store` | 管理员按 UID 聚合查看目标用户的脱敏实名状态与青少年模式开关/时长状态 |
| `DELETE /api/v1/admin/users/{uid}/compliance/realname` | `RequireBearerOnly` + `admin.accounts.moderate`（`Bearer-Only` 提权会话） | 非幂等 · 写审计 `compliance.admin.realname.unbind` | 管理员高危人工解绑目标用户的实名认证记录（支持申诉复核场景） |
| `POST /api/v1/admin/users/{uid}/compliance/youth-mode/reset-pin` | `RequirePermission` + `admin.accounts.moderate` | 非幂等 · 写审计 `compliance.admin.youth_mode.reset_pin` | 管理员在监护人遗忘 PIN 时重置关闭目标用户的青少年模式锁定 |

## 能力详解与调用示例

### 单次实名认证与证件零明文存储

- **字段约束与唯一性校验**：
  - `fullName` 去首尾空白后须为 `2–64` 个 Unicode 字符且不含控制字符；`documentType` 转为小写后长 `1–32` 字符（如 `national_id`、`passport`）；`documentNumber` 去首尾空白并转大写后长 `1–64` 字符，中间不可含空白或控制字符；
  - 服务端按 `lowercase(documentType) + ":" + UPPERCASE(documentNumber)` 计算 `COMPLIANCE_HASH_PEPPER` 键控 HMAC-SHA256 摘要（未配置 pepper 时退化为 SHA-256）：同一账号重复提交返回 `409 compliance.already_verified`，同一证件已被其他账号绑定返回 `409 compliance.document_already_used`；
  - 数据库仅保存脱敏姓名（`maskedName`）、脱敏证件号（`maskedDocument`）、出生年月（`birthYearMonth`）与成年布尔标记（`adult`），不保留原始姓名与证件号，并在账号注销（`accounts.cleanup`）时物理删除。

请求示例：

```http
POST /api/v1/me/realname-verification HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "fullName": "山田花子",
  "documentType": "passport",
  "documentNumber": "TR9823411"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "verified": true,
    "adult": true,
    "birthYearMonth": "2001-07",
    "maskedName": "山**子",
    "maskedDocument": "TR*****11",
    "verifiedAt": "2026-12-07T12:00:00Z"
  }
}
```

### 青少年模式 PIN 状态机、宵禁、配额心跳与临时续航

- **监护人 PIN（`^[0-9]{4,6}$`）状态转移矩阵**：
  PIN 采用 Argon2id（`32 MiB` 内存、`t=3`、`p=2`）哈希存储并按恒定时间比对，`PUT /api/v1/me/youth-mode` 根据账号当前是否已开启青少年模式决定 `pin` 与 `newPin` 语义：

  | 当前状态 → 目标 `enabled` | `pin` 字段要求 | `newPin` 字段语义 | 状态与副作用 |
  |---|---|---|---|
  | 未开启 → `true`（首次开启） | 必填，作为初始 `4–6` 位数字 PIN | 忽略 | 写入 Argon2id 哈希，清除旧 `extendedUntil`，立即失效 `compliance-policy` 缓存 |
  | 已开启 → `true`（修改配置/改密） | 必填，核验现有监护人 PIN | 可选，传入合法 `4–6` 位数字时轮换 PIN | 未传的可选参数（宵禁、限额、时区）保持原值 |
  | 已开启 → `false`（关闭模式） | 必填，核验现有监护人 PIN | 忽略 | 关闭模式并清空已存 PIN 哈希与 `extendedUntil` |
  | 未开启 → `false`（预置参数） | 无需校验 PIN | 忽略 | 仅保存时区、宵禁或限额偏好，模式保持关闭 |

- **默认参数、跨午夜宵禁与心跳配额**：
  - 未显式指定时，默认宵禁为 `curfewStartHour: 22` 至 `curfewEndHour: 6`（支持跨午夜区间 `[22, 24) ∪ [0, 6)`；当起止小时设为相同值时关闭宵禁），默认每日配额 `dailyLimitMinutes: 40`（范围 `1–1440`），默认时区 `Asia/Shanghai`（`timezone` 须为合法 IANA 时区名，拒绝 `"Local"`）；
  - 客户端在前台活跃期间按固定周期（建议每 `30–60` 秒）调用 `POST /api/v1/me/youth-mode/heartbeat` 上报 `deltaSeconds`（单次 `1–300` 秒）；服务端按账号 `timezone` 切分自然日 `YYYY-MM-DD` 原子累加 `usedSecondsToday`（跨自然日自动归零）；
  - 当处于宵禁时段或今日用时达到 `dailyLimitMinutes * 60` 且无有效临时续航时，响应返回 `"locked": true` 与 `"lockReason": "youth_curfew"` 或 `"youth_quota_exceeded"`；同时全站 `compliance-evaluator`（L1 缓存 `compliance-policy` 最大 `16384` 条，TTL `15s`，更新即时失效）自动拦截非青少年池内容与超时访问；
  - 监护人调用 `POST /api/v1/me/youth-mode/extend` 验证 `pin` 并传入 `extendMinutes`（`1–120` 分钟）后，在 `now + extendMinutes`（响应字段 `extendedUntil`）之前临时豁免宵禁与每日配额锁定。

请求示例（开启青少年模式并自定义时区与每日配额）：

```http
PUT /api/v1/me/youth-mode HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "enabled": true,
  "pin": "258036",
  "curfewStartHour": 22,
  "curfewEndHour": 6,
  "dailyLimitMinutes": 45,
  "timezone": "Asia/Tokyo"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "enabled": true,
    "curfewStartHour": 22,
    "curfewEndHour": 6,
    "dailyLimitMinutes": 45,
    "usedSecondsToday": 300,
    "remainingSeconds": 2400,
    "timezone": "Asia/Tokyo",
    "locked": false
  }
}
```

## 错误示范与排障

### 已开启青少年模式时修改配额或轮换密码漏传当前 `pin`

- **错误写法**：账号已开启青少年模式，客户端仅发送 `{"enabled": true, "newPin": "654321", "dailyLimitMinutes": 60}` 而未传当前 `pin`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "compliance.invalid_pin",
      "message": "The guardian PIN is incorrect.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：只要当前账号处于 `enabled: true` 状态，任何修改参数、修改 PIN 或关闭青少年模式的 `PUT /api/v1/me/youth-mode` 请求都必须在 `pin` 字段携带原监护人密码通过 Argon2id 核验；同时高频试错会触发 `admission.Credentials` 频控返回 `429 compliance.rate_limited`。

### 未开启青少年模式时调用临时续航或单次心跳步长越界

- **错误写法**：
  1. 青少年模式关闭状态下调用 `POST /api/v1/me/youth-mode/extend`；
  2. 客户端后台挂起恢复后一次性把累计 10 分钟折算为 `{"deltaSeconds": 600}` 发送给 `POST /api/v1/me/youth-mode/heartbeat`。
- **错误响应（`409 Conflict` / `422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "compliance.youth_mode_not_enabled",
      "message": "Youth Mode is not currently enabled on this account.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`/extend` 仅对已开启青少年模式的账号生效；心跳 `deltaSeconds` 严格限制在 `[1, 300]` 秒区间，客户端休眠唤醒后不应把非活跃挂起时长一次性合并上报，单次切片最大不超过 `300` 秒。

### 传入含空格的证件号或非标准时区标识符 `"Local"`

- **错误写法**：证件号未剔除空格 `"TR 9823 411"`，或 `timezone` 传 `"Local"` / `"UTC+8"`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "compliance.invalid_input",
      "message": "The submitted compliance parameters are invalid.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：提交实名前前端应剔除证件号内部空格与分隔符；`timezone` 必须传标准 IANA 时区名称（如 `Asia/Shanghai`、`Asia/Tokyo`、`America/Los_Angeles`）。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `compliance.invalid_input` | `422` | 实名字段长度/字符越界、PIN 非 `4–6` 位纯数字、宵禁小时超出 `0–23`、每日限额超出 `1–1440`、时区非合法 IANA 名称、心跳超出 `1–300` 秒或续航超出 `1–120` 分钟 | 按字段边界在前端先行校验并提示具体不合法项 |
| `compliance.invalid_document` | `422` | 证件号码校验位或格式被实名核验源判定为非法 | 提示用户检查证件类型与证件号拼写 |
| `compliance.already_verified` | `409` | 当前账号已完成过实名认证 | 刷新实名状态页展示脱敏实名结果，禁用重复提交 |
| `compliance.document_already_used` | `409` | 提交的证件摘要已关联站内其他账号 | 提示该证件已被占用，引导核实本人其他账号 |
| `compliance.verification_rejected` | `403` | 实名核验源判定姓名与证件信息不匹配 | 提示核对真实姓名与证件号码后重试（注意频控限制） |
| `compliance.provider_unavailable` | `503` | 实名认证上游服务未就绪或暂时不可用 | 提示实名通道维护中，稍后再试 |
| `compliance.invalid_pin` | `403` | 修改/关闭已开启的青少年模式或申请临时续航时监护人 PIN 错误 | 清空 PIN 输入框提示密码错误，避免自动重试触发频控 |
| `compliance.youth_mode_not_enabled` | `409` | 账号未开启青少年模式时调用 `POST /api/v1/me/youth-mode/extend` | 刷新本地青少年模式开关状态并关闭锁定遮罩 |
| `compliance.rate_limited` | `429` | 实名提交或监护人 PIN 核验触发 `admission.Credentials` 频控（含 `Retry-After` 头） | 读取 `Retry-After` 秒数展示倒计时后再开放输入 |
| `compliance.service_unavailable` | `503` | 合规存储层或密码学随机数源暂时不可用 | 提示稍后重试 |
