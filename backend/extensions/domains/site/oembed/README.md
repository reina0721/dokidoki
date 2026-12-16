# 社交卡片与 oEmbed 摘要发现（`domains.oembed`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

面向 SSR 页面渲染器与第三方富媒体解析器提供 OpenGraph、Twitter Card 与标准 oEmbed 1.0 JSON 发现接口，聚合 `embed.metadata@1` 被动贡献槽，并对视频（`videos.cards@1`）及公开空间作品（`space.work-lookup@1`）提供自动降级解析，同时向 `runtimecfg.schemas@1` 注册 `oembed` 热更新配置命名空间。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /.well-known/assetlinks.json` | 匿名公开 | 只读 · `admission.Lookup` 限流 · `Cache-Control: public, max-age=300` | Android Digital Asset Links 关联文件（支撑分享深链 App Links 与安卓原生 Credential Manager 通行密钥域名绑定，顶层直出 JSON 数组） |
| `GET /.well-known/apple-app-site-association` | 匿名公开 | 只读 · `admission.Lookup` 限流 · `Cache-Control: public, max-age=300` | Apple Universal Links 与 `webcredentials` 通行密钥域名关联文件（顶层直出 AASA JSON 对象） |
| `GET /api/v1/embed/metadata` | 匿名公开 | 只读 · `admission.Lookup` 限流 · `Cache-Control: public, max-age=300` | 按 `url` 查询参数或 `kind` + `ref` 组合解析 OpenGraph、Twitter Card 与规范化发现链接（返回标准 `{"data": ...}` 信封） |
| `GET /api/v1/embed/{kind}/{ref}` | 匿名公开 | 只读 · `admission.Lookup` 限流 · `Cache-Control: public, max-age=300` | 按路径类别 `{kind}` 与资源引用 `{ref}` 直接解析社交分享卡片元数据（返回标准 `{"data": ...}` 信封） |
| `GET /api/v1/oembed` | 匿名公开 | 只读 · `admission.Lookup` 限流 · `Cache-Control: public, max-age=300` | 标准 oEmbed 1.0 发现端点，按 `maxwidth`/`maxheight` 等比缩放并生成转义后的 `<iframe>` 嵌入代码（顶层直出 oEmbed 1.0 JSON） |

## 能力详解与调用示例

### 解析 OpenGraph 与 Twitter Card 分享卡片

- **寻址归一化与多级解析链**：
  1. `GET /api/v1/embed/metadata` 优先读取非空 `url` 参数（支持完整 `http(s)://<host>/<kind>/<ref>`、`<host>/embed/<kind>/<ref>` 或站内相对路径 `/<kind>/<ref>`）；未传 `url` 时回退读取 `kind` 与 `ref` 查询参数；
  2. 类别别名自动归一：`v` / `video` / `videos` → `video`，`moments` → `moment`，`articles` → `article`，`collections` → `collection`，`users` → `user`；归一化后的 `kind` 须匹配 `^[a-z][a-z0-9_-]{0,31}$`，`ref` 支持公开短号（如视频号、短码）或 `UUIDv7`（匹配 `^[a-zA-Z0-9._:@-]{1,128}$`）；
  3. 服务端依次查询已注册的 `embed.metadata@1` 提供者、`videos.cards@1` 视频卡片回退以及 `space.work-lookup@1` 空间作品回退（非公开可见性的作品统一视为未找到，不泄露私有草稿）。
- **动态配置热更新联动（`oembed` 命名空间）**：
  - 站点名（`providerName`，默认 `DokiDoki`）、站点根地址（`providerUrl`，默认 `https://dokidoki.example`）、默认嵌入尺寸（`defaultWidth: 640`、`defaultHeight: 360`）与允许解析的域名白名单（`allowedOrigins`）均支持通过动态配置实时热更新；
  - 当 `allowedOrigins` 非空时，`url` 参数携带的 Origin 必须命中 `allowedOrigins` 或等于 `providerUrl` 所在 Origin，否则拒绝解析。

请求示例：

```http
GET /api/v1/embed/videos/10492 HTTP/1.1
Host: dokidoki.example
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "kind": "video",
    "id": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "canonicalUrl": "https://dokidoki.example/videos/10492",
    "oembedUrl": "https://dokidoki.example/api/v1/oembed?url=https%3A%2F%2Fdokidoki.example%2Fvideos%2F10492&format=json",
    "openGraph": {
      "og:site_name": "DokiDoki",
      "og:title": "冬日声学现场混音实录",
      "og:type": "video.other",
      "og:url": "https://dokidoki.example/videos/10492",
      "og:image": "https://dokidoki.example/media/covers/10492.webp",
      "og:video:url": "https://dokidoki.example/embed/video/0194a1b0-7c42-7000-8a10-3d2e1f004b12",
      "og:video:width": "640",
      "og:video:height": "360"
    },
    "twitterCard": {
      "twitter:card": "player",
      "twitter:title": "冬日声学现场混音实录",
      "twitter:image": "https://dokidoki.example/media/covers/10492.webp",
      "twitter:player": "https://dokidoki.example/embed/video/0194a1b0-7c42-7000-8a10-3d2e1f004b12",
      "twitter:player:width": "640",
      "twitter:player:height": "360"
    }
  }
}
```

### 标准 oEmbed 1.0 发现与等比尺寸钳制

- **协议顶层结构差异**：
  - 为兼容各类外部 CMS、聊天软件与编辑器内置的 oEmbed 1.0 标准爬虫，`GET /api/v1/oembed` 在 `200 OK` 时直接返回顶层下划线命名的 oEmbed JSON 文档（`version`、`provider_name`、`author_name`、`cache_age`、`html` 等），**不包裹** `{"data": ...}` 信封；
  - 发生校验失败、未找到或限流错误时，仍统一返回 DokiDoki 标准 `{"error": ...}` 多语言错误信封并附带 `Cache-Control: no-store`。
- **尺寸钳制规则**：`maxwidth` 与 `maxheight` 取值范围为 `[1, 16384]` 的正整数；服务端按原始宽高比先对 `maxwidth` 等比缩放，再对 `maxheight` 等比缩放（最小不低于 `1x1`）。

请求示例：

```http
GET /api/v1/oembed?url=https%3A%2F%2Fdokidoki.example%2Fvideos%2F10492&maxwidth=480&format=json HTTP/1.1
Host: dokidoki.example
```

响应示例（`200 OK`）：

```json
{
  "version": "1.0",
  "type": "video",
  "title": "冬日声学现场混音实录",
  "author_name": "UID 10086",
  "author_url": "https://dokidoki.example/users/10086",
  "provider_name": "DokiDoki",
  "provider_url": "https://dokidoki.example",
  "cache_age": 300,
  "thumbnail_url": "https://dokidoki.example/media/covers/10492.webp",
  "width": 480,
  "height": 270,
  "html": "<iframe src=\"https://dokidoki.example/embed/video/0194a1b0-7c42-7000-8a10-3d2e1f004b12\" width=\"480\" height=\"270\" frameborder=\"0\" allowfullscreen referrerpolicy=\"strict-origin-when-cross-origin\" title=\"冬日声学现场混音实录\"></iframe>"
}
```

## 错误示范与排障

### 请求 `format=xml` 或按 `{"data": ...}` 解析 `/api/v1/oembed`

- **错误写法**：
  ```http
  GET /api/v1/oembed?url=https%3A%2F%2Fdokidoki.example%2Fvideos%2F10492&format=xml HTTP/1.1
  ```
- **错误响应（`501 Not Implemented`）**：
  ```json
  {
    "error": {
      "code": "oembed.unsupported_format",
      "message": "Only JSON oEmbed format is supported.",
      "requestId": "3e19b820c41d4a729f02a7118c3b9015"
    }
  }
  ```
- **原因与正确写法**：服务端仅实现 JSON 序列化格式，`format` 参数省略或显式传 `format=json`；同时客户端读取 `/api/v1/oembed` 成功响应时直接访问顶层 `html`、`width`、`height` 字段，而读取 `/api/v1/embed/*` 时访问 `data.openGraph` 与 `data.twitterCard`。

### 传入非白名单外部域名 URL 触发 `403`

- **错误写法**：站点已配置 `oembed.allowedOrigins = ["https://dokidoki.example"]`，调用方传入 `GET /api/v1/oembed?url=https%3A%2F%2Fevil.example%2Fvideos%2F10492`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "oembed.origin_not_allowed",
      "message": "Target URL origin is not allowed for embed discovery.",
      "requestId": "3e19b820c41d4a729f02a7118c3b9015"
    }
  }
  ```
- **原因与正确写法**：为防止服务端被滥用为任意外部域名的开放卡片伪造代理，非本站且未列入 `oembed.allowedOrigins` 的 Origin 会被直接拒绝。多域名部署（如短链域名或移动端二级域名）需在管理台动态配置 `oembed` 命名空间的 `allowedOrigins` 中登记对应 `scheme://host`。

### `maxwidth` / `maxheight` 传入 `0`、负数、带单位字符串或越界值

- **错误写法**：调用 `GET /api/v1/oembed?url=https%3A%2F%2Fdokidoki.example%2Fvideos%2F10492&maxwidth=640px` 或 `maxwidth=0`。
- **错误响应（`422 Unprocessable Entity`）**：返回 `oembed.invalid_dimensions`。
- **原因与正确写法**：尺寸参数仅接受 `1` 至 `16384` 的纯十进制整数，不带 `px` 后缀；不限制尺寸时直接省略该查询参数。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `oembed.origin_not_allowed` | `403` | `url` 参数的 `scheme://host` 不在动态配置 `oembed.allowedOrigins` 与 `providerUrl` 允许范围内 | 改传本站规范域名 URL 或在运行时配置中补充白名单域名 |
| `oembed.not_found` | `404` | 目标内容不存在、未注册对应 `kind` 解析器，或作品处于非公开可见状态 | 降级渲染普通纯文本超链接，不展示富媒体嵌入框 |
| `oembed.invalid_input` | `422` | `GET /api/v1/embed/metadata`（未传 `url` 时）或 `/api/v1/embed/{kind}/{ref}` 的 `kind`/`ref` 为空或包含非法字符 | 校验 `kind` 与 `ref` 语法后再发起请求 |
| `oembed.invalid_url` | `422` | `/api/v1/oembed` 漏传 `url`、协议非 `http(s)`，或路径不足 `/<kind>/<ref>` 两段合法标识 | 提取规范详情页链接（如 `/videos/{id}`）后再编码传递 |
| `oembed.invalid_dimensions` | `422` | `maxwidth` 或 `maxheight` 非整数、小于 `1` 或超过 `16384` | 仅传递 `[1, 16384]` 范围内的正整数或省略该参数 |
| `oembed.rate_limited` | `429` | 触发 `admission.Lookup` 并发或速率准入上限（响应头携带 `Retry-After`） | 缓存已解析的 `200` 结果（`300s`），并按 `Retry-After` 退避重试 |
| `oembed.unsupported_format` | `501` | `format` 查询参数传入非 `json` 值（如 `xml`） | 固定使用 `format=json` 或省略 `format` 参数 |
| `oembed.service_unavailable` | `503` | 下游内容查询端口超时或存储服务暂时不可用 | 降级显示原始链接标题或稍后重试 |
