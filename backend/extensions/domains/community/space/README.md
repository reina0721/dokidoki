# 个人空间跨体裁作品聚合（`domains.space`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

按目标用户公开 `uid` 统一检索并游标归并其已发布的视频、图文动态与专栏文章（通过 `space.works@1` 插槽收集各体裁提供方），同步汇总各页签作品计数，并向其他领域提供统一作品查询与内嵌卡片解析端口（`space.work-lookup@1` 与 `content.embed-lookup@1`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/users/{uid}/works` | `Optional` + 合规守卫 `EvaluateCompliance` + 拉黑与空间时间范围校验 | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 按页签、关键词与排序方式游标分页查询指定用户的跨体裁作品列表及各体裁总计 |

## 能力详解与调用示例

### 跨体裁分栏聚合、空间可见范围与合规过滤

- **前置条件与三重可见性裁剪**：
  1. **双向拉黑阻断**：已登录访问者非空间主人时，若双方存在任一方向的用户拉黑（`blocking.relations@1`），直接返回 `403 space.user_blocked`；
  2. **青少年模式合规过滤**：通过 `sessionguard.decisions@1` 的 `EvaluateCompliance` 判定访问准入；若策略禁止访问则返回 `403 space.youth_restricted`，若处于青少年仅白名单模式（`YouthOnly`），则仅统计并返回 `youthApproved: true` 的作品；
  3. **主页时间窗口与爬虫索引头**：读取空间主人的互动隐私配置（`profiles.interaction-privacy@1`）。当空间主人设置“仅展示最近 3 天（`3d`）”或“最近半年（`6m`）”动态时，非本人访问会自动下推 `minCreatedAt` 截断早期作品（本人访问自身空间不受 `timelineRange` 截断）；若主人开启禁止搜索引擎收录或禁止 AI 抓取，响应头自动附带对应的 `X-Robots-Tag` 指令。
- **查询参数与多路归并排序**：
  - `tab`：`all`（默认，跨全部已注册体裁归并）、`video`、`moment` 或 `article`。无论当前选中哪个 `tab`，响应中的 `tabCounts` 始终完整返回当前搜索词 `q`、时间窗口与合规策略下 `all`、`video`、`moment`、`article` 四个页签的精确计数，前端切换页签无需额外请求统计接口。
  - `q`：可选标题/摘要搜索词，首尾去空白后最多 `100` 个 Unicode 字符。
  - `sort`：`latest`（默认，按 `createdAt DESC, id DESC` 归并）或 `popular`（按 `popularity DESC, id DESC` 归并）。翻页时将 `meta.page.nextCursor` 原样传回 `cursor` 参数，且保持 `tab`、`q`、`sort` 不变。

请求示例（按热度检索用户空间内的全部体裁作品）：

```http
GET /api/v1/users/10086/works?tab=all&q=%E6%AD%8C%E5%9B%9E&sort=popular&limit=20 HTTP/1.1
Cookie: dokidoki_session=<opaque-session>
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "tabCounts": {
      "all": 15,
      "video": 9,
      "moment": 4,
      "article": 2
    },
    "items": [
      {
        "kind": "video",
        "id": "104208",
        "shortCode": "DK1a2B3c4D5e",
        "title": "周年纪念歌回全程录像",
        "summary": "共演唱 18 首曲目，含安可环节。",
        "coverUrl": "https://cdn.dokidoki.example/covers/104208.webp",
        "authorAccountId": "01949000-1111-7000-8000-000000010086",
        "authorUid": 10086,
        "visibility": "public",
        "ageRating": "all",
        "youthApproved": true,
        "popularity": 58210,
        "createdAt": "2026-11-20T13:00:00Z",
        "updatedAt": "2026-11-20T14:10:00Z"
      }
    ]
  },
  "meta": {
    "page": {
      "pageSize": 20,
      "hasMore": false
    }
  }
}
```

## 错误示范与排障

### 切换 `sort` 排序方式后继续携带旧排序的 `cursor`

- **错误写法**：在 `sort=latest` 下翻到第二页拿到基于毫秒时间戳编码的 `nextCursor`，随后用户点击“最多播放/最热（`sort=popular`）”时未清空 `cursor` 直接请求 `GET /api/v1/users/10086/works?sort=popular&cursor=...`（或拼接了被截断的非合法游标串）。
- **错误响应（`422 Unprocessable Entity` 或游标错位漏数）**：
  ```json
  {
    "error": {
      "code": "space.invalid_cursor",
      "message": "Pagination cursor is invalid.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`latest` 游标的排序键 `t` 为发布毫秒时间戳，而 `popular` 游标的排序键 `t` 为热度分值 `popularity`。每当 `tab`、`sort` 或 `q` 任一筛选条件变更时，客户端必须重置 `cursor` 为空从第一页拉取。

### 传入复数页签名（如 `videos`）或超过 100 字符的搜索词 `q`

- **错误写法**：调用 `GET /api/v1/users/10086/works?tab=videos`（误带复数 `s`）或传入超过 `100` 个 Unicode 字符的长段落到 `q`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "space.invalid_tab",
      "message": "Tab filter must be all, video, moment, or article.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：个人空间 `tab` 严格限定为单数枚举 `all`、`video`、`moment`、`article`；前端搜索框应对输入做 `100` 字符上限裁剪后再发起查询。

### 存在拉黑关系或青少年受限策略下访问他人空间作品

- **错误写法**：被空间主人拉黑（或已拉黑对方）时持续重试拉取作品接口。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "space.user_blocked",
      "message": "This user's works are unavailable due to block settings.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`403 space.user_blocked` 与 `403 space.youth_restricted` 均属于确定性策略拒绝，客户端应直接展示对应的不可访问提示态，不应触发网络错误自动重试。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `space.invalid_uid` | `422` | 路径参数 `{uid}` 不是正整数 | 校验路由参数为正整数公开 `uid` |
| `space.invalid_tab` | `422` | `tab` 不属于 `all`、`video`、`moment`、`article` | 使用标准单数页签枚举值 |
| `space.invalid_sort` | `422` | `sort` 不属于 `latest`、`popular` | 回退为默认排序 `latest` |
| `space.invalid_query` | `422` | 搜索词 `q` 去首尾空白后超过 `100` 个 Unicode 字符 | 限制空间内搜索框最大输入长度为 `100` 字符 |
| `space.invalid_pagination` | `422` | `limit` 超出 `[1, 100]` 或非整数 | 将 `limit` 重置为默认值 `20` |
| `space.invalid_cursor` | `422` | `cursor` 解码失败、排序键 `< 0` 或锚点 `id` 为空 | 清空 `cursor` 重新请求首屏 |
| `space.user_blocked` | `403` | 当前访问者与空间主人之间存在任一方向的拉黑关系 | 展示因拉黑设置无法查看作品的提示页 |
| `space.youth_restricted` | `403` | 当前会话或设备受青少年合规策略限制无法访问 | 展示青少年模式受限提示 |
| `space.user_not_found` | `404` | 路径 `{uid}` 对应的账号不存在 | 提示用户不存在并返回 |
| `space.rate_limited` | `429` | 触发 `admission.Lookup` 查询频控（附 `Retry-After` 头） | 对搜索框输入增加防抖，并按 `Retry-After` 退避 |
| `space.service_unavailable` | `503` | 账号目录、隐私策略或任一体裁作品提供方查询失败 | 提示服务暂时不可用并保留手动刷新入口 |
