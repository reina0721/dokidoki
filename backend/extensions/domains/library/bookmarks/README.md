# 私有时间戳书签与划线笔记（`domains.bookmarks`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理当前登录账号跨音视频与图文体裁的私有时间戳书签、段落划线摘录、个人标签聚合与结构化 Markdown 导出，同时承载 `library` 命名空间运行时热重载配置 Schema 注册（`runtimecfg.schemas@1`）、个人数据归档导出（`dataexport.sources@1`）与销户清理钩子（`accounts.cleanup@1`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me/bookmarks` | `RequireSession`（Cookie / Bearer / PAT；禁言账号可查阅自身笔记） | 只读 · 有界列表 · `Cache-Control: no-store` | 按作品类型、目标 `targetId`、标签 `tag` 与全文词 `q` 分页查询个人书签与笔记 |
| `POST /api/v1/me/bookmarks` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `Guarded` 限流 · `Cache-Control: no-store` | 创建一条音视频时间戳书签或图文段落划线笔记，分配 `UUIDv7` `bookmarkId` |
| `PATCH /api/v1/me/bookmarks/{bookmarkId}` | `RequireActiveSession`（校验归属；Cookie 写校验 `Origin`） | 幂等补丁 · `Guarded` 限流 · `Cache-Control: no-store` | 三态局部更新书签的时间点、摘录偏移、批注、标签数组或高亮颜色 |
| `DELETE /api/v1/me/bookmarks/{bookmarkId}` | `RequireSession`（校验归属；Cookie 写校验 `Origin`） | 非幂等（重复删除返回 `404`）· `Guarded` 限流 | 按 `bookmarkId` 删除当前账号名下的指定书签 |
| `GET /api/v1/me/bookmarks/tags` | `RequireSession`（Cookie / Bearer / PAT） | 只读 · `Cache-Control: no-store` | 聚合统计当前账号全部书签标签的使用频次（按 `count` 降序、标签名升序） |
| `GET /api/v1/me/bookmarks/export` | `RequireSession`（Cookie / Bearer / PAT） | 只读 · 有界列表 · `Cache-Control: no-store` | 按可选标签或作品类型过滤，导出按作品分组的 UTF-8 Markdown 附件 |

## 能力详解与调用示例

### 双模态书签创建、类型自动推导与三态更新

- **体裁范围与非空锚点前置条件**：
  `targetType` 支持 `video`、`podcast`、`article`、`qa`、`post`、`moment`、`illustration`、`answer` 八类；`targetId` 长度为 `1–128` 字符且不含 `/ \ ? #` 及控制字符。创建书签时，`timeSeconds`、`paragraphHash`、`quoteText`、`note` 四个锚点/内容字段**至少须提供其中一项**，全部为空会返回 `422 bookmarks.invalid_input`。
- **`kind` 自动推导与字段约束**：
  服务端无需客户端传入 `kind`，而是根据载荷自动推导并在 `PATCH` 后实时重算：凡携带非空 `paragraphHash`（`<= 128` 字符）或 `quoteText`（`<= 2000` 字符）的记录归类为 `highlight`（图文划线）；其余记录归类为 `timestamp`（时间点/纯批注书签）。
  - **时间与分 P 定位**：`timeSeconds` 为非负有限浮点数，`partId` 匹配 `^[a-zA-Z0-9_-]{1,64}$`。
  - **选区偏移与颜色**：`startOffset` 与 `endOffset` 为非负整数，同时存在时须满足 `endOffset >= startOffset`；`color` 支持六个预设色名（`yellow`、`green`、`blue`、`pink`、`purple`、`orange`）或七位十六进制色值 `#RRGGBB`。
  - **标签归一化**：单条书签最多附加 `10` 个不重复标签（超出返回 `422 bookmarks.too_many_tags`），单个标签去空白后为 `1–32` 字符；服务端按大小写不敏感去重并保留首次出现的大小写形式，响应中的 `tags` 恒为非 `null` 数组。
  - **`PATCH` 三态语义**：`PATCH /api/v1/me/bookmarks/{bookmarkId}` 中未传字段保持原值；显式传 `null` 可清空对应可选字段（例如 `"timeSeconds": null` 移除时间戳、`"startOffset": null` 清除偏移、`"tags": null` 清空全部标签为 `[]`、`"color": null` 移除高亮色）。

请求示例（创建专栏段落划线摘录与批注）：

```http
POST /api/v1/me/bookmarks HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "targetType": "article",
  "targetId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
  "workTitle": "律表与摄影表时间轴设计",
  "paragraphHash": "p-04-cam-pan",
  "quoteText": "一拍三在背景匀速横移时会与前景跟拍产生帧率割裂感。",
  "startOffset": 12,
  "endOffset": 38,
  "note": "对比剧场版第 14 分钟长镜头采用的一拍二折中方案",
  "tags": ["作画", "摄影", "作画"],
  "color": "yellow"
}
```

响应示例（`201 Created`，注意重复标签 `"作画"` 已自动去重且 `kind` 推导为 `"highlight"`）：

```json
{
  "data": {
    "bookmarkId": "0194a200-3b10-7000-9123-4a5b6c7d8e9f",
    "kind": "highlight",
    "targetType": "article",
    "targetId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "workTitle": "律表与摄影表时间轴设计",
    "paragraphHash": "p-04-cam-pan",
    "quoteText": "一拍三在背景匀速横移时会与前景跟拍产生帧率割裂感。",
    "startOffset": 12,
    "endOffset": 38,
    "note": "对比剧场版第 14 分钟长镜头采用的一拍二折中方案",
    "tags": ["作画", "摄影"],
    "color": "yellow",
    "createdAt": "2026-12-07T12:15:00Z",
    "updatedAt": "2026-12-07T12:15:00Z"
  }
}
```

### 单作品内锚点回显与结构化 Markdown 导出

- **播放器进度条打点 / 阅读器划线回显**：在打开单个视频或文章详情页时，调用 `GET /api/v1/me/bookmarks?targetType=video&targetId=<id>&page=1&pageSize=100` 即可拉取当前账号在该作品下打过的所有私有时间点与高亮选区；配合 `GET /api/v1/me/bookmarks/tags` 可构建个人笔记侧边栏标签云。
- **结构化 Markdown 附件导出（`GET /api/v1/me/bookmarks/export`）**：
  - 成功响应直接返回 `Content-Type: text/markdown; charset=utf-8` 与 `Content-Disposition: attachment; filename="bookmarks-export.md"` 原始文本流（**不包装** JSON `{"data": ...}` 信封；但 `401`、`422`、`503` 错误分支仍返回标准 JSON `ErrorEnvelope`）。
  - 导出内容按作品 `(targetType, targetId)` 自动聚合为二级标题，内部按创建时间正序排列，将 `timeSeconds` 格式化为 `[MM:SS]` 或 `[HH:MM:SS] (Part <partId>)`，将 `quoteText` 渲染为 `>` 引用块并附带 `#标签` 行。
  - 单次导出条数上限由 `library.bookmarksMaxExport` 热配置控制（默认 `2000` 条，硬上限 `10000` 条）。

导出响应体示例（`200 OK`，`text/markdown; charset=utf-8`）：

```markdown
# Bookmarks & Notes Export

_Filters: Type: `article` | Tag: `#作画`_

## 律表与摄影表时间轴设计
- Type: `article` | ID: `0194a1b0-7c42-7000-8a10-3d2e1f004b12`

### Paragraph `p-04-cam-pan` · Color: `yellow` · 2026-12-07T12:15:00Z

> 一拍三在背景匀速横移时会与前景跟拍产生帧率割裂感。

对比剧场版第 14 分钟长镜头采用的一拍二折中方案

Tags: #作画 #摄影
```

## 错误示范与排障

### 创建空壳书签、选区偏移倒置或传入不支持的 CSS 颜色表达式

- **错误写法**：
  1. 仅传 `{"targetType": "video", "targetId": "20480", "workTitle": "EP01"}`，未提供 `timeSeconds`、`paragraphHash`、`quoteText`、`note` 中的任何一项；
  2. 传入 `startOffset: 50, endOffset: 20`（结束偏移小于起始偏移），或 `color: "rgb(255,0,0)"` / `"#ff0"`（非预设名且非 6 位十六进制 `#RRGGBB`）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "bookmarks.invalid_input",
      "message": "Invalid bookmark or note parameters.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：视频打点时即使不写文字笔记也须显式传入 `"timeSeconds": 0`（指针非空）；划线偏移须保证 `0 <= startOffset <= endOffset`，自定义颜色须格式化为完整 `#RRGGBB`（如 `"#FFAA00"`）。

### 使用 `res.json()` 解析 Markdown 导出端点或标签数量超出 `10` 个

- **错误写法**：
  1. 前端请求 `GET /api/v1/me/bookmarks/export` 时直接套用全局 `response.json()` 拦截器，导致 `200 OK` 时解析 `# Bookmarks...` 抛出语法异常；
  2. 单条书签提交超过 `10` 个不同标签。
- **错误响应（超标签上限时返回 `422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "bookmarks.too_many_tags",
      "message": "A bookmark may have at most 10 tags.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：调用导出端点时应先检查 `response.ok`：成功时按 `response.blob()` 或 `response.text()` 读取 `text/markdown`，仅在 `!response.ok`（`Content-Type: application/json`）时解析 `ErrorEnvelope`；前端标签输入框应在去重后满 `10` 个标签时禁用继续添加。

### 误将作品 `targetId` 当作删除或编辑路径中的 `{bookmarkId}`

- **错误写法**：同一视频下可存在多条不同秒数的书签，客户端误调 `DELETE /api/v1/me/bookmarks/20480`（传入作品号而非单条书签 `UUIDv7` `bookmarkId`）。
- **错误响应（`404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "bookmarks.not_found",
      "message": "Bookmark not found.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：书签与作品是 `N:1` 关系，`PATCH` 与 `DELETE` 路径中的 `{bookmarkId}` 必须传创建或列表返回的 `bookmarkId`（若尝试修改或删除属于其他账号的 `bookmarkId` 则返回 `403 bookmarks.forbidden`）。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `bookmarks.invalid_id` | `422` | 路径参数 `{bookmarkId}` 为空、超 `128` 字符或包含 `/ \ ? #` 及控制字符 | 传入创建或查询响应中的合法 `bookmarkId` |
| `bookmarks.invalid_target` | `422` | `targetType` 不属于八种受支持体裁，或 `targetId` 为空、超 `128` 字符、包含非法字符 | 核对目标作品类型枚举与 `targetId` |
| `bookmarks.invalid_input` | `422` | 四个锚点/内容字段同时为空、`timeSeconds < 0`、`partId` 格式非法、`endOffset < startOffset`、颜色格式非法、单标签为空或超 `32` 字符，或标题/摘录/笔记/搜索词长度超限 | 按字段长度、偏移顺序与颜色格式做前端表单预校验 |
| `bookmarks.too_many_tags` | `422` | 单条书签大小写不敏感去重后的标签数超过 `10` 个 | 限制单条书签最多选择或输入 `10` 个标签 |
| `bookmarks.invalid_pagination` | `422` | `page` 或 `pageSize` 非法或超出最大偏移窗口（附 `details` 明细） | 重置分页参数为 `page=1&pageSize=20` |
| `bookmarks.forbidden` | `403` | 目标 `bookmarkId` 存在但不属于当前登录账号 | 提示无权操作并刷新当前账号书签列表 |
| `bookmarks.not_found` | `404` | 指定 `bookmarkId` 的书签不存在或已被删除 | 从本地视图移除该条目 |
| `bookmarks.rate_limited` | `429` | 书签创建、更新或删除触发账号级 `Guarded` 限流（附 `Retry-After` 响应头） | 读取 `Retry-After` 秒数延迟重试 |
| `bookmarks.service_unavailable` | `503` | 书签存储层暂时不可用 | 保留用户刚输入的批注内容并提示稍后重试 |
