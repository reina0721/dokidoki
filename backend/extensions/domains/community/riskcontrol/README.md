# 自适应风控与反作弊（`domains.riskcontrol`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

提供基于滑动窗口速率与隔离态的自适应人机验证挑战及单次通行票据核验（向会话守卫贡献 `sessionguard.captcha-guard@1`）、行为风险遥测采集、定时反刷量集群巡检（`jobs.heavy-handlers`）以及通过 `risk.rollback-hooks@1` 执行的幂等计数回滚与嫌疑主体隔离管理。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/risk/captcha/challenge` | `Optional`（同时支持匿名访客与已登录会话） | 只读评估（签发挑战 `nonce` 不累加行为速率）· `admission.Interaction` 限流 | 评估指定 `action` 的当前风险分，返回是否需人机验证及挑战 `nonce` |
| `POST /api/v1/risk/captcha/verify` | `Optional`（若已登录则将票据绑定至当前 `accountId`） | 非幂等（消费单次 `nonce` 并签发单次 `passTicket`）· `admission.Interaction` 限流 | 校验外部验证码提供商令牌并签发短效单次通行票据 `rkpt_*` |
| `POST /api/v1/risk/events` | `Optional`（自动关联登录态、客户端 IP、子网前缀与 UA 指纹） | 非幂等 · `admission.Interaction` 限流 | 上报单条或最多 `50` 条播放、点赞、关注、登录、注册或评论风控遥测信号 |
| `GET /api/v1/admin/risk/incidents` | `RequirePermission("admin.risk.read")` | 只读 · `Cache-Control: no-store` | 按状态与作弊类别筛选并分页查询反刷量异常事件 |
| `GET /api/v1/admin/risk/summary` | `RequirePermission("admin.risk.read")` | 只读 · `Cache-Control: no-store` | 汇总全站反作弊异常事件状态计数、总异常增量、已回滚增量与生效隔离主体数 |
| `POST /api/v1/admin/risk/incidents/{incidentId}/rollback` | `RequirePermission("admin.risk.manage")` | 幂等（重复调用返回 `alreadyRolledBack: true`） | 执行目标域注册的计数扣减回滚钩子并将事件置为 `rolled_back` |
| `POST /api/v1/admin/risk/incidents/{incidentId}/dismiss` | `RequirePermission("admin.risk.manage")` | 非幂等 · `Cache-Control: no-store` | 将待处理的反作弊异常事件标记为误报忽略（`dismissed`） |
| `GET /api/v1/admin/risk/quarantined` | `RequirePermission("admin.risk.manage")` | 只读 · `Cache-Control: no-store` | 按主体类别（`account` / `peer` / `prefix`）分页查询当前受隔离主体 |
| `POST /api/v1/admin/risk/quarantined` | `RequirePermission("admin.risk.manage")` | 幂等按 `actorKey` 覆盖 · `Cache-Control: no-store` | 主动隔离高危账号、IP 或网段前缀（支持定时或永久隔离）并记录审计 |
| `DELETE /api/v1/admin/risk/quarantined/{actorKey}` | `RequirePermission("admin.risk.manage")` | 非幂等（不存在返回 `404`） | 按规范化 `actorKey` 提前解除指定账号、IP 或网段前缀的风控隔离 |

## 能力详解与调用示例

### 自适应人机验证挑战、单次票据核验与 `X-Captcha-Token` 放行时序

- **触发机制与评分维度**：
  引擎在滑动窗口 `velocityWindowSeconds`（默认 `300` 秒）内分别统计客户端 IP（`peer`）与账号（`accountId`）的动作频率（默认阈值：注册 `5` 次、登录失败 `5` 次、评论/弹幕突发 `20` 次），并叠加 `alwaysRequireActions` 强制动作列表及嫌疑隔离库状态（命中隔离自动抬升 `riskScore >= 0.95`）。当综合 `riskScore >= riskScoreThreshold`（默认 `0.70`）时，受 `RequireCaptcha` 保护的下游业务接口在缺少有效 `X-Captcha-Token` 请求头时会返回 `403 auth.captcha_required`（`params.action` 指明动作名）。
- **三步交互时序**：
  1. **预评估与领挑战**：客户端调用 `POST /api/v1/risk/captcha/challenge` 传入 `{"action": "comment"}`（`1–64` 字符，不会虚增速率计数）。若响应 `required: false`，可直接发起业务请求；若 `required: true`，记录响应中的 `nonce`（默认有效期 `300` 秒）。
  2. **核验换取通行票据**：前端完成人机验证控件交互后，调用 `POST /api/v1/risk/captcha/verify` 提交 `action`、提供商返回的 `token` 与第 1 步取得的 `nonce`。验证通过后返回 `rkpt_` 前缀的 `passTicket`（默认有效期 `600` 秒）。
  3. **携带 `X-Captcha-Token` 重放原请求**：在有效期内向原业务接口附带请求头 `X-Captcha-Token: rkpt_<hex>`。票据在服务端按 SHA-256 摘要存储并严格绑定 `(action, remotePeer, accountId)`，**首次通过校验后立即原子销毁，不可跨动作、跨 IP 或二次复用**。

请求与响应示例（核验令牌换取单次 `passTicket`）：

```http
POST /api/v1/risk/captcha/verify HTTP/1.1
Content-Type: application/json

{
  "action": "comment",
  "token": "0.turnstile-provider-response-token",
  "nonce": "8e3b2f41a9044d1cb712e9001ac45812"
}
```

```json
{
  "data": {
    "verified": true,
    "action": "comment",
    "provider": "turnstile",
    "score": 0.98,
    "passTicket": "rkpt_4f81a2c9d03e7b1184c6e209a1f5b832d904c71e6a2b3f10",
    "expiresAt": "2026-12-07T12:10:00Z",
    "ttlSeconds": 600
  }
}
```

### 风控遥测信号上报

- **单条与批量兼容载荷**：
  `POST /api/v1/risk/events` 既接受顶层单事件简写（直接传 `kind`、`targetKind`、`targetId`），也接受 `events` 数组批量上报（单次 `1–50` 条）。`kind` 限定为 `view`、`like`、`follow`、`login`、`login_fail`、`register`、`comment`；`occurredAt` 可省略（默认取服务端当前时刻）或传 RFC 3339 字符串 / 毫秒时间戳字符串。
- **服务端指纹提取与滑动窗口联动**：
  服务端自动对客户端 IP 归一化提取 IPv4 `/24` 或 IPv6 `/48` 网段前缀（`peerPrefix`）及 32 位十六进制 `User-Agent` 指纹（空 UA 映射至固定哨兵指纹以便聚类无头脚本），按 `telemetryRetentionDays`（默认 `14` 天）设置过期清理时间，并同步写入速率追踪器。

### 反刷量异常事件幂等回滚与隔离主体释放

- **巡检发现与幂等计数回滚**：
  后台重任务 `riskcontrol.antifraud-sweep` 扫描最近 `antifraudWindowMinutes`（默认 `60` 分钟）内的异常播放突刺（超出历史基线 `viewSpikeMultiplier` 倍且达到 `minSpikeEvents`）以及同网段同 UA 指纹协同群控簇（`minBotClusterSize`，默认 `5`），产出 `fake_views`、`fake_likes` 或 `fake_follows` 三类 `detected` 事件。
  当未开启自动回滚或置信度低于 `autoRollbackConfidence` 时，管理员通过 `GET /api/v1/admin/risk/incidents` 审阅后：
  - 调用 `POST /api/v1/admin/risk/incidents/{incidentId}/rollback`（可选传 `{"reason": "..."}`，`<= 512` 字节）：通过 `risk.rollback-hooks@1` 回调目标业务叶扣减虚增计数并落审计日志；对已是 `rolled_back` 状态的事件再次调用不会重复扣减，而是幂等返回 `200 OK` 且 `applied: false, alreadyRolledBack: true`。
  - 确认属于正常热门流量时，调用 `POST /api/v1/admin/risk/incidents/{incidentId}/dismiss` 标记为 `dismissed`。
- **隔离主体寻址格式**：
  `GET /api/v1/admin/risk/quarantined` 返回的 `actorKey` 采用带类别前缀的规范键：账号为 `account:<accountId>`、单 IP 为 `peer:<ip>`、网段前缀为 `prefix:<cidr>`（例如 `prefix:203.0.113.0/24`）。调用 `DELETE /api/v1/admin/risk/quarantined/{actorKey}` 时须传入完整 `actorKey`（含 `/` 的网段前缀在 URL 路径中需做百分号编码，如 `prefix%3A203.0.113.0%2F24`）。

## 错误示范与排障

### 跨动作或二次复用单次 `passTicket` / 重复消费挑战 `nonce`

- **错误写法**：
  1. 客户端用 `action: "login"` 申请并核验得到 `passTicket`，随后将其填在发表评论请求的 `X-Captcha-Token` 头中，或将同一张 `passTicket` 连续用于两次请求；
  2. 验证失败重试时未重新调用 `challenge`，继续把已核销的旧 `nonce` 传给 `POST /api/v1/risk/captcha/verify`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "riskcontrol.captcha_verification_failed",
      "message": "Human verification challenge failed or expired.",
      "requestId": "4c92a1e08f1143d9b801c22e91f0a312"
    }
  }
  ```
- **原因与正确写法**：`nonce` 与 `passTicket` 均为绑定 `action` 与客户端来源 IP 的一次性凭证，核验或消费后立即从缓存移除。每次触发 `403 auth.captcha_required` 或验证码校验失败时，须使用与目标业务完全一致的 `action` 重新申请 `challenge` 并换取新 `passTicket`。

### 对已忽略（`dismissed`）事件执行回滚，或对已回滚事件执行忽略

- **错误写法**：管理员先调用 `dismiss` 将事件关闭，随后又对该 `incidentId` 调用 `POST /api/v1/admin/risk/incidents/{incidentId}/rollback`（或对 `rolled_back` 事件调用 `dismiss`）。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "riskcontrol.invalid_state",
      "message": "This incident cannot perform the requested state transition.",
      "requestId": "8a11c3d90e2447f89123b55e0d12a901"
    }
  }
  ```
- **原因与正确写法**：`rolled_back` 与 `dismissed` 属于互斥终态（仅 `rollback` 对自身 `rolled_back` 状态保持幂等重放安全）。管理界面在事件离开 `detected` 状态后应隐藏另一方向的处置按钮。

### 遥测批量上报超出 `50` 条上限或漏传事件类型

- **错误写法**：向 `POST /api/v1/risk/events` 一次性提交 `100` 条 `events`，或发送空对象 `{}`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "riskcontrol.invalid_input",
      "message": "One or more risk-control request parameters are invalid.",
      "requestId": "1f09b7e24c384a129d550e81c7a23b44"
    }
  }
  ```
- **原因与正确写法**：客户端埋点队列应按每批最多 `50` 条切分刷新，并确保每条事件声明受支持的 7 种 `kind` 枚举之一。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `riskcontrol.invalid_input` | `400` / `422` | 可选请求体 JSON 语法/未知字段错误（`400`）；`action` 为空或超 64 字节、`token` 为空、事件批次为空或超 50 条、枚举值或时间戳格式非法、`reason` 超 512 字节（`422`） | 按契约限制裁剪批次大小与字符串长度，修正枚举参数 |
| `riskcontrol.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或偏移窗口越界 | 重置分页参数为 `page=1&pageSize=20` |
| `riskcontrol.rollback_hook_missing` | `422` | 待回滚事件的 `(kind, targetKind)` 在当前发行选集中未注册对应的 `risk.rollback-hooks@1` 处理器 | 检查选集装配是否包含目标内容域的计数回滚贡献单元，或人工核查处理 |
| `riskcontrol.captcha_verification_failed` | `403` | 提交的 `nonce` 已过期/已使用/动作不匹配，或外部验证码提供商判定 `token` 未通过 | 重新调用 `POST /api/v1/risk/captcha/challenge` 刷新验证挑战并引导用户重验 |
| `riskcontrol.not_found` | `404` | 指定的 `incidentId` 或待释放的隔离键 `actorKey` 不存在 | 刷新异常事件或隔离名单列表 |
| `riskcontrol.invalid_state` | `409` | 尝试回滚已 `dismissed` 的事件，或尝试忽略已 `rolled_back` / `dismissed` 的事件 | 刷新事件详情，以最新终态为准 |
| `riskcontrol.conflict` | `409` | 同一异常事件正在被另一并发请求执行回滚占锁或发生并发状态竞争 | 稍候片刻刷新事件状态；若已完成回滚无需重复操作 |
| `riskcontrol.rate_limited` | `429` | 挑战申请、令牌核验或遥测上报触发 `Interaction` 频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数退避后再试 |
| `riskcontrol.captcha_unavailable` | `503` | 宿主未装配 `captcha.provider@1` 实现或上游验证码核验服务网络不可达 | 提示人机验证服务暂时不可用，引导用户稍后重试 |
| `riskcontrol.service_unavailable` | `503` | 风控存储层或反作弊服务组件暂时不可用 | 保留现场并延迟重试 |
