# 全站运营 BI 指标与留存聚合（`domains.analytics`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

提供全站日活/月活黏性（DAU/MAU）、D1/D7/D30 队列留存矩阵、内容生产与消费流量、审核队列 SLA 达成率及营收/虚拟币流通速度（Velocity）聚合查询，汇聚 `analytics.collectors@1` 被动计数器槽与 `jobs.heavy-handlers@1` 定时重任务，并向 `runtimecfg.schemas@1` 注册 `analytics` 配置命名空间。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/admin/bi/overview` | `RequirePermission` + `admin.bi.read`（Cookie / Bearer / PAT） | 只读 · `admission.Guarded` 账号级限流 · `Cache-Control: no-store` | 查询指定 UTC 日期区间的 DAU、MAU、黏性系数（`dau/mau`）、新增用户、活跃创作者曲线及环比涨跌幅（`deltas`） |
| `GET /api/v1/admin/bi/retention` | `RequirePermission` + `admin.bi.read` | 只读 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 查询各注册自然日队列的 `D1`、`D7`、`D30` 留存人数、留存率及按队列规模加权的平均留存率 |
| `GET /api/v1/admin/bi/content-flow` | `RequirePermission` + `admin.bi.read` | 只读 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 查询按体裁（`createdByGenre`）拆分的内容新增量、观看/播放/阅读消费量与日均活跃创作者数 |
| `GET /api/v1/admin/bi/moderation-sla` | `RequirePermission` + `admin.bi.read` | 只读 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 查询审核待办积压量（`backlog`）、已结单量、平均处理耗时（秒）、SLA 超时单数与超时率（含当前 `slaTargetSeconds` 阈值） |
| `GET /api/v1/admin/bi/revenue` | `RequirePermission` + `admin.bi.read` | 只读 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 查询总营收（分，`grossCents`）、虚拟币发放/消耗、净增减量与流通速度（`coinSpent / coinIssued`） |
| `POST /api/v1/admin/bi/events` | `RequirePermission` + `admin.bi.manage`（Cookie 写请求校验 `Origin`） | 非幂等追加 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 批量写入 `1–500` 条运营遥测事件，服务端自动将明文 `actorId` 单向哈希脱敏后按 UTC 自然日归档 |
| `POST /api/v1/admin/bi/rollup` | `RequirePermission` + `admin.bi.manage`（Cookie 写请求校验 `Origin`） | 幂等重算快照 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 手动触发单日或日期区间的日快照与留存队列同步重算，并写入 `analytics.bi.rollup` 安全审计 |

## 能力详解与调用示例

### 按 UTC 日历区间读取五大 BI 报表与环比指标

- **日期格式与默认回溯窗口**：
  - 五个 `GET /api/v1/admin/bi/*` 读接口统一使用严格的 UTC `YYYY-MM-DD` 日历键（`from` 与 `to` 均为闭区间端点）；
  - 省略 `from` 与 `to` 时默认返回截至当前 UTC 自然日的最近 `30` 天窗口；仅传 `from` 时 `to` 默认取今日，仅传 `to` 时向前取 `30` 天；
  - 包含起止日在内的总天数 `days` 不得超过动态配置 `analytics.maxQueryRangeDays`（默认 `180` 天，最大可配 `730` 天）。
- **核心派生指标口径**：
  - `overview.deltas`：自动取紧邻当前查询窗口之前的等长历史周期（例如查 `30` 天则对比前一个 `30` 天），其中 `dau` 与 `mau` 对比两周期末日快照值，`newUsers` 与 `interactions` 对比两周期累计总和；比值统一四舍五入保留 `4` 位小数且无 `NaN`/`Inf`；
  - `moderation-sla`：响应回显当前动态配置 `analytics.moderationSlaTargetSeconds`（默认 `1800` 秒），`summary.avgSlaSeconds` 按每日已处理单量（`resolved`）加权平均计算。

请求示例：

```http
GET /api/v1/admin/bi/overview?from=2026-12-01&to=2026-12-07 HTTP/1.1
Authorization: Bearer <admin-token>
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "range": {
      "from": "2026-12-01",
      "to": "2026-12-07",
      "days": 7
    },
    "latest": {
      "dayKey": "2026-12-07",
      "dau": 18420,
      "mau": 92100,
      "stickiness": 0.2,
      "newUsers": 640,
      "activeCreators": 1280
    },
    "totals": {
      "newUsers": 4120,
      "interactions": 158300,
      "contentCreated": 3940,
      "contentConsumed": 812000
    },
    "deltas": {
      "dau": {"current": 18420, "previous": 17500, "change": 920, "changeRate": 0.0526},
      "mau": {"current": 92100, "previous": 89000, "change": 3100, "changeRate": 0.0348},
      "newUsers": {"current": 4120, "previous": 3800, "change": 320, "changeRate": 0.0842},
      "interactions": {"current": 158300, "previous": 149000, "change": 9300, "changeRate": 0.0624}
    },
    "series": [
      {
        "dayKey": "2026-12-07",
        "dau": 18420,
        "mau": 92100,
        "stickiness": 0.2,
        "newUsers": 640,
        "activeCreators": 1280
      }
    ]
  }
}
```

### 批量补录运营事件与手动触发快照重算

- **事件分类与隐私哈希**：
  - `POST /api/v1/admin/bi/events` 单批接收 `1–500` 条事件；`category` 必须属于 `activity`、`content_created`、`content_consumed`、`interaction`、`moderation`、`revenue` 六类之一，`metric` 非空，`value` 与 `durationSeconds` 为非负整数；
  - 若提供 `actorHash` 则优先采用，否则对 `actorId` 执行单向哈希（底层不落盘明文用户 ID）；`occurredAt` 省略时取服务端当前 UTC 时间。
- **快照可见性与重算编排**：
  - 常规线上流量由后台重任务 `analytics.daily-rollup` 按 `analytics.rollupIntervalMinutes`（默认 `30` 分钟）周期重算日快照及回溯更新 `D1`/`D7`/`D30` 留存；
  - 通过 `POST /api/v1/admin/bi/events` 补录历史事件后，需紧接着调用 `POST /api/v1/admin/bi/rollup`（单日传 `{"dayKey": "2026-12-07"}`，区间传 `{"from": "2026-12-01", "to": "2026-12-07"}`，全空 `{}` 默认重算今日），各 `GET` 报表才能立即读到刷新后的聚合快照。

请求示例（补录后同步触发单日重算）：

```http
POST /api/v1/admin/bi/rollup HTTP/1.1
Authorization: Bearer <admin-token>
Content-Type: application/json

{
  "dayKey": "2026-12-07"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "from": "2026-12-07",
    "to": "2026-12-07",
    "daysComputed": 1,
    "cohortsUpdated": 3,
    "daily": [
      {
        "dayKey": "2026-12-07",
        "dau": 18420,
        "mau": 92100,
        "stickiness": 0.2,
        "newUsers": 640,
        "activeCreators": 1280,
        "contentCreated": {"video": 420, "moment": 860},
        "contentCreatedTotal": 1280,
        "contentConsumedViews": 62000,
        "contentConsumedPlays": 54000,
        "contentConsumedReads": 19000,
        "contentConsumedTotal": 135000,
        "interactions": 24100,
        "moderationBacklog": 14,
        "moderationResolved": 310,
        "moderationAvgSlaSeconds": 412.5,
        "moderationBreachedSla": 3,
        "revenueGrossCents": 285000,
        "coinIssued": 50000,
        "coinSpent": 41000,
        "computedAt": "2026-12-07T16:10:00Z"
      }
    ],
    "cohorts": []
  }
}
```

## 错误示范与排障

### 调用 `/api/v1/admin/bi/rollup` 时同时传递 `dayKey` 与 `from`/`to`

- **错误写法**：
  ```json
  {
    "dayKey": "2026-12-07",
    "from": "2026-12-01",
    "to": "2026-12-07"
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "analytics.invalid_rollup_request",
      "message": "Invalid BI rollup request parameters.",
      "requestId": "2c910a84b7e241d093f811c0a4e72b90"
    }
  }
  ```
- **原因与正确写法**：单日重算参数 `dayKey` 与区间重算参数 `from`/`to` 互斥。重算单日仅传 `{"dayKey": "YYYY-MM-DD"}`，重算多日仅传 `{"from": "YYYY-MM-DD", "to": "YYYY-MM-DD"}`。

### 给 `GET /api/v1/admin/bi/*` 传入完整 RFC3339 时间戳或非零补位日期

- **错误写法**：调用 `GET /api/v1/admin/bi/overview?from=2026-12-01T00:00:00Z` 或 `from=2026-12-1`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "analytics.invalid_date_range",
      "message": "Invalid date range. Use YYYY-MM-DD dates with from <= to.",
      "requestId": "2c910a84b7e241d093f811c0a4e72b90"
    }
  }
  ```
- **原因与正确写法**：BI 快照按精确 `10` 字符的 UTC 日历键（`2006-01-02`）分桶对齐，`from` 与 `to` 仅接受带前导零的 `YYYY-MM-DD` 字符串（注意：`POST /api/v1/admin/bi/events` 中单条事件的 `occurredAt` 才传完整 RFC3339 时间戳）。

### 运行时配置关闭 `analytics` 聚合开关后触发重算返回 `409`

- **错误写法**：管理员在动态配置 `analytics` 命名空间将 `enabled` 设为 `false` 后，手动点击控制台“立即重算报表”按钮调用 `POST /api/v1/admin/bi/rollup`。
- **错误响应（`409 Conflict`）**：返回 `analytics.disabled`。
- **原因与正确写法**：`enabled=false` 用于在大促流量洪峰期临时挂起后台重聚合计算；恢复重算前需先通过 `PUT /api/v1/admin/runtime-config/analytics` 将 `enabled` 切回 `true`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `analytics.disabled` | `409` | 动态配置 `analytics` 命名空间的 `enabled` 当前处于 `false` 关闭状态 | 提示管理员先在运行时配置 `analytics` 命名空间开启聚合开关 |
| `analytics.invalid_date_range` | `422` | `from`、`to` 或 `dayKey` 不符合 `YYYY-MM-DD` 规范格式、日期不存在（如 `02-30`），或 `from > to` | 使用标准 UTC `YYYY-MM-DD` 日期选择器并限制起始日不晚于结束日 |
| `analytics.range_too_large` | `422` | 查询或重算跨越天数超过动态配置 `analytics.maxQueryRangeDays`（`params.maxDays` 回传上限） | 缩短查询日期跨度或分段拉取 |
| `analytics.invalid_events` | `422` | `events` 为空、单批超过 `500` 条（`params.maxBatch`）、`category` 非法、`metric` 为空、数值为负或 `occurredAt` 非 RFC3339 | 按单批 `<= 500` 条切分，并在客户端预校验事件类别与非负数值 |
| `analytics.invalid_rollup_request` | `422` | `POST /api/v1/admin/bi/rollup` 同时携带了 `dayKey` 与 `from`/`to` | 二选一传递单日 `dayKey` 或区间 `from` + `to` |
| `analytics.rate_limited` | `429` | 触发管理员账号级 `admission.Guarded` 速率限制（附 `Retry-After` 头） | 按 `Retry-After` 秒数延迟刷新面板 |
| `analytics.service_unavailable` | `503` | BI 快照存储或重算组件暂时不可用 | 展示稍后重试提示，保留当前筛选日期区间 |
