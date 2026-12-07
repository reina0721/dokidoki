# 持久安全审计检索与合规导出（`domains.auditquery`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

面向管理控制台与安全合规人员提供不可变安全审计日志的多维检索与带完整性摘要的流式文件导出（NDJSON / RFC 4180 CSV），消费 `audit.reader@1` 与 `audit.recorder@1`，注册 `auditquery` 动态配置命名空间，并在全端点强制执行 `Bearer-Only` 直查主库鉴权。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/admin/audit-logs` | `RequireBearerOnly` + `admin.audit.read`（拒收 Cookie 与 PAT，绕过 L1 缓存直查主库） | 只读 · `admission.Guarded` 账号级限流 · `Cache-Control: no-store` | 按动作、单向哈希主体/客体引用、结果枚举及时间窗口分页检索持久审计事实 |
| `POST /api/v1/admin/audit-logs/export` | `RequireBearerOnly` + `admin.audit.read`（Bearer-Only 直查主库） | 只读导出并触发自审计 · `admission.Guarded` 限流 · `Cache-Control: no-store` | 导出匹配筛选条件的审计记录为 `ndjson` 或防公式注入 `csv` 附件，返回 `X-Export-SHA256` 校验摘要并自动记入 `auditquery.logs.export` 合规自审计 |

## 能力详解与调用示例

### 多维哈希引用检索与时间窗口约束

- **高敏通道前置条件**：
  - 两个端点均通过 `RequireBearerOnly` 守护，调用方必须使用 `Authorization: Bearer <session-token>` 传递会话令牌，且账号具备 `admin.audit.read` 权限。
- **主体/客体（`actor` / `object`）三态寻址转换**：
  持久审计底表中的用户身份默认存储为单向 SHA-256 引用（`<kind>:<64位小写十六进制>`，不落盘明文 PII）。查询时 `actor` 与 `object` 支持三种传参形态（上限 `160` 字符）：
  1. **`uid:<非负整数>` 便捷前缀**：如 `actor=uid:10086`，服务端自动按 `audit.UID(10086)` 计算标准哈希引用后检索；
  2. **`uuid:<账号或实体UUID>` 便捷前缀**：如 `actor=uuid:01940010-1a2b-7000-8000-000000000001`，服务端自动按 `audit.UUID(...)` 计算单向哈希引用后检索；
  3. **已哈希或精确字面引用**：直接传入审计记录中回显的 `<kind>:<64-hex>`（如 `uuid:9f86d081...`）或其他非哈希业务客体引用（如 `feature_flag:web.player_av1`）。
- **时间窗口与动态分页配额（`auditquery` 命名空间）**：
  - `from` 与 `to` 均支持 RFC3339（含纳秒）字符串或非负 Unix 毫秒时间戳（`export` JSON 请求体中的 `from`/`to` 同时兼容字符串与 JSON 整型毫秒数）；
  - 省略 `from` 与 `to` 时默认查询最近 `defaultWindowDays`（默认 `30` 天）；单次查询跨度不得超过 `maxWindowDays`（默认 `365` 天，最大可配 `3650` 天）；
  - `pageSize` 默认 `50`，超出动态配置 `auditquery.maxPageSize`（默认 `100`，上限 `500`）时自动向下钳制为 `maxPageSize`。

请求示例：

```http
GET /api/v1/admin/audit-logs?actor=uid:10086&outcome=denied&from=2026-11-15T00:00:00Z&page=1&pageSize=20 HTTP/1.1
Authorization: Bearer <admin-session-token>
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "items": [
      {
        "id": "0194a1d2-9012-7000-8c11-2a3b4c5d6e7f",
        "correlationId": "4c91f80e3b124d9aa2710f39d0c11b20",
        "action": "secrets.resource.read",
        "actor": "uid:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
        "object": "secret_resource:smtp.primary",
        "outcome": "denied",
        "occurredAt": "2026-12-07T11:42:18.104921Z"
      }
    ]
  },
  "meta": {
    "page": {
      "page": 1,
      "pageSize": 20,
      "total": 1,
      "hasMore": false
    }
  }
}
```

### 合规导出、CSV 公式注入中和与 `X-Export-SHA256` 校验

- **格式、条数上限与响应头**：
  - `format` 支持 `"ndjson"`（默认，`Content-Type: application/x-ndjson; charset=utf-8`）与 `"csv"`（`Content-Type: text/csv; charset=utf-8`，严格使用 RFC 4180 `CRLF` 换行）；
  - 单次导出条数取请求 `maxRecords` 与动态配置 `auditquery.maxExportRecords`（默认 `10000`，最大可配 `100000`）的较小值；`reason` 备注上限为 `500` 个 Unicode 字符；
  - 响应头固定附带 `Content-Disposition: attachment; filename="audit-export-<YYYYMMDDTHHMMSSZ>.<ndjson|csv>"`、`X-Export-Count`（实际导出条数）、`X-Export-SHA256`（响应字节流完整小写十六进制 SHA-256 摘要）以及 `X-Content-Type-Options: nosniff`。
- **电子表格公式注入防护与自审计留痕**：
  - `format="csv"` 时，凡单元格首字符（或去除前导空白后的首个可见字符）为 `=`、`+`、`-`、`@`、`\t` 或 `\r`，服务端自动前置单引号 `'` 转义，阻断 Excel / LibreOffice 打开导出文件时触发 DDE 或宏命令执行；
  - 每次成功生成导出流后，服务端同步写入一条 `action="auditquery.logs.export"`、`object="export:<sha256前16位>"` 的不可变自审计记录，实现“谁在何时导出了哪份摘要的审计表”可追溯。

请求示例（导出 CSV 并校验摘要）：

```http
POST /api/v1/admin/audit-logs/export HTTP/1.1
Authorization: Bearer <admin-session-token>
Content-Type: application/json

{
  "format": "csv",
  "action": "systemupdate.apply",
  "from": "2026-11-01T00:00:00Z",
  "to": "2026-12-07T23:59:59Z",
  "maxRecords": 5000,
  "reason": "Q4 生产变更合规归档"
}
```

响应头与载荷示例（`200 OK`）：

```http
HTTP/1.1 200 OK
Content-Type: text/csv; charset=utf-8
Content-Disposition: attachment; filename="audit-export-20261207T160000Z.csv"
X-Export-Count: 1
X-Export-SHA256: 6f8d2c19b4a07e13d59c08a24b11e7d9f03a8c4120e5b791c6d3e8f1a2b4c6d8
X-Content-Type-Options: nosniff
Cache-Control: no-store

id,correlationId,action,actor,object,outcome,occurredAt
0194a1c8-3e10-7000-9b12-4a5f8c210e33,7a31d0c94e1248fba9013d2e8b40f112,systemupdate.apply,uuid:51a9c0f4d8e12b3490a17c6e5f4d3b2a1908f7e6d5c4b3a291807f6e5d4c3b2a,system_release:upgrade:1.4.0,succeeded,2026-12-07T15:30:00.012400Z
```

## 错误示范与排障

### 仅携带会话 Cookie 或使用 `dk_pat_` 个人访问令牌访问审计接口

- **错误写法**：
  ```http
  GET /api/v1/admin/audit-logs?page=1 HTTP/1.1
  Cookie: dokidoki_session=<opaque-session>
  ```
- **错误响应（`401 Unauthorized`）**：
  ```json
  {
    "error": {
      "code": "auth.bearer_required",
      "message": "This endpoint requires Bearer token authentication; session cookies are not accepted.",
      "requestId": "5d20e91a3c444b128f09c122a87e4019"
    }
  }
  ```
- **原因与正确写法**：安全审计记录属于全局敏感追踪资产，`RequireBearerOnly` 阻断一切浏览器自动携带 Cookie 的请求与静态 PAT 令牌。客户端必须使用管理登录获取的会话 Bearer 令牌置于 `Authorization: Bearer <session-token>` 头。

### 查询用户操作日志时裸传数字 `actor=10086`（漏写 `uid:` 前缀）或传入空前缀 `actor=uid:`

- **错误写法**：
  1. 调用 `GET /api/v1/admin/audit-logs?actor=10086`，返回 `200` 但 `items` 恒为空数组 `[]`；
  2. 调用 `GET /api/v1/admin/audit-logs?actor=uid:` 或 `actor=uid:abc`，触发 `422` 错误。
- **错误响应（第二种写法，`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "auditquery.invalid_actor",
      "message": "Invalid actor filter. Provide a stored hashed reference or raw uid:<id> / uuid:<id>.",
      "requestId": "5d20e91a3c444b128f09c122a87e4019"
    }
  }
  ```
- **原因与正确写法**：审计库不存明文 `"10086"`，裸传无前缀字符串会被当作字面精确匹配值导致查无结果；按用户公开 UID 或内部账号 UUID 检索时，务必显式携带 `uid:10086` 或 `uuid:<account-uuid>` 前缀以触发服务端自动哈希转换。

### 查询时间跨度超过 `maxWindowDays` 上限或 `from > to`

- **错误写法**：在默认 `maxWindowDays = 365` 配置下请求跨越两年的区间 `from=2024-01-01T00:00:00Z&to=2026-12-07T00:00:00Z`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "auditquery.window_too_large",
      "message": "Requested audit log time window exceeds the maximum allowed 365 days.",
      "params": {
        "maxDays": 365
      },
      "requestId": "5d20e91a3c444b128f09c122a87e4019"
    }
  }
  ```
- **原因与正确写法**：按 `error.params.maxDays` 将长跨度归档拆分为多个不超过上限的分段区间逐批导出，或在管理台动态配置 `auditquery` 命名空间调大 `maxWindowDays`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `auditquery.invalid_actor` | `422` | `actor` 超过 160 字符，`uid:` 后非非负整数，或 `uuid:` 后为空 | 改传 `uid:<正整数>`、`uuid:<UUID>` 或已存储的 `<kind>:<64-hex>` 引用 |
| `auditquery.invalid_filter` | `422` | `action` 超 160 字符、`object` 引用语法错误、`maxRecords < 0` 或导出 `reason` 超过 500 字符 | 缩短筛选词/原因文本并修正 `object` 前缀格式 |
| `auditquery.invalid_outcome` | `422` | `outcome` 不属于 `allowed`、`succeeded`、`denied`、`failed`、`unchanged`、`unconfirmed` 之一 | 使用受支持的六个标准审计结果枚举值或留空 |
| `auditquery.invalid_time_range` | `422` | `from`/`to` 不是合法 RFC3339 时间或非负毫秒数，或 `from > to` | 使用 UTC RFC3339 时间戳并确保起始时间不晚于结束时间 |
| `auditquery.window_too_large` | `422` | `to - from` 超过动态配置 `auditquery.maxWindowDays`（`params.maxDays` 回传允许天数） | 缩小起止时间跨度或分段执行导出 |
| `auditquery.invalid_pagination` | `422` | `page` 或 `pageSize` 非正整数（`<= 0` 或含非数字字符） | 传入大于等于 `1` 的页码与页大小 |
| `auditquery.unsupported_format` | `422` | 导出请求 `format` 不是 `ndjson` 或 `csv` | 仅选择 `ndjson` 或 `csv` 导出格式 |
| `auditquery.rate_limited` | `429` | 触发管理员账号级 `admission.Guarded` 速率限制（附 `Retry-After` 头） | 读取 `Retry-After` 秒数延迟重试，批量归档优先走单次 `export` 而非高频并发翻页 |
| `auditquery.store_unavailable` | `503` | 当前选集未装配 `audit.reader@1` 或持久审计存储被禁用 | 检查服务端发行选集与审计存储配置状态 |
| `auditquery.query_failed` | `503` | 底层审计数据库查询超时或读取异常 | 缩小时间范围后稍后重试 |
