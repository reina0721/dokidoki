# 用户资料、空间主页与隐私偏好（`domains.profiles`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

个人访问令牌仅适用于 OpenAPI 标有 `x-pat-scope` 的操作，所需范围为 `profile:read`，按操作精确匹配。

管理用户公开主页与个人资料（用户名、昵称、签名、横幅焦点裁剪、置顶代表作、所有权验真外部链接、在线状态、定时过期心情签名、空间访客足迹）、冷启动兴趣引导、细粒度关系与爬虫隐私偏好，以及管理端资料审核与违规清空，向全站输出带 L1 缓存的 `profiles.cards@1`、`profiles.relationship-privacy@1` 与 `profiles.interaction-privacy@1` 端口。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me` | `RequireSession` | 只读 · `Cache-Control: no-store` | 获取当前登录账号的个人资料与界面/隐私偏好聚合视图 |
| `PATCH /api/v1/me/profile` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 局部三态幂等 · `admission.Guarded` 限流 | 局部更新用户名、昵称、头像/横幅资产键、横幅裁剪焦点、签名、性别与生日 |
| `GET /api/v1/me/settings` | `RequireSession` | 只读 · `Cache-Control: no-store` | 获取当前登录账号的语言、时区、外观偏好及细粒度隐私设置 |
| `PATCH /api/v1/me/settings` | `RequireSession`（禁言账号仍可调整自身偏好与隐私；校验 `Origin`） | 局部幂等 · `admission.Guarded` 限流 | 局部更新客户端偏好与 `privacy` 子策略，未传字段保持原值 |
| `GET /api/v1/users/{uid}` | `Optional`（结合访问者拉黑与关注关系裁剪可见字段） | 只读（附搜索引擎/AI 抓取控制响应头） | 按公开 `uid` 获取用户空间主页（水合置顶作品、勋章、装扮、IP 属地与生命周期） |
| `GET /api/v1/users/availability` | `Optional`（已登录时自动排除本人当前用户名） | 只读 · `admission.Lookup` 限流 | 校验经 NFC 归一化后的 `username` 格式合法性及是否可用 |
| `GET /api/v1/onboarding/recommendations` | `Optional` | 只读 · `Cache-Control: no-store` | 获取冷启动引导完成态、推荐兴趣标签与活跃创作者卡片 |
| `PUT /api/v1/me/onboarding` | `RequireActiveSession`（非禁言；校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 保存至多 `20` 个兴趣标签、标记完成引导并批量关注至多 `20` 位推荐创作者 |
| `POST /api/v1/avatars/upload-sessions` | `RequireActiveSession`（非禁言；同源 `Origin` 签名校验） | 非幂等 · `admission.Signing` 限流 · `Cache-Control: no-store` | 为当前登录账号的公开 `uid` 签发一次性个人头像存储直传授权（`uploadUrl` 与 `assetKey`） |
| `POST /api/v1/me/banner/upload-sessions` | `RequireActiveSession`（强制同源 `Origin` 签名校验） | 非幂等 · `admission.Signing` 限流 | 签发空间主页横幅图片（`image/*`，上限 `10 MiB`）的存储直传授权 |
| `PUT /api/v1/me/space/pinned-works` | `RequireActiveSession`（非禁言；校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 配置本人空间主页至多 `3` 部置顶代表作（支持 `video`、`moment`、`article`） |
| `GET /api/v1/me/external-links` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查看本人的外部链接列表及专属 DNS TXT / `rel="me"` 验真令牌 |
| `PUT /api/v1/me/external-links` | `RequireActiveSession`（非禁言；校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 整体替换本人至多 `10` 条 `https://` 外部链接并为新增或变更 URL 签发验真令牌 |
| `POST /api/v1/me/external-links/{linkId}/verify` | `RequireActiveSession`（非禁言；校验 `Origin`） | 非幂等（按用户与链接去重入队）· `admission.Guarded` 限流 | 触发指定外部链接的异步队列或内联 DNS TXT / `rel="me"` 域名所有权核验 |
| `PUT /api/v1/me/status` | `RequireActiveSession`（非禁言；校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 设置在线状态码（`online`、`away`、`busy`、`invisible`、`custom`）、文案与表情 |
| `DELETE /api/v1/me/status` | `RequireSession`（校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 清空当前账号的自定义在线状态 |
| `PUT /api/v1/me/mood` | `RequireActiveSession`（非禁言；校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 设置定时自动过期的心情签名（`ttlHours` 为 `1–168` 小时，默认 `24` 小时） |
| `DELETE /api/v1/me/mood` | `RequireSession`（校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 立即清空当前账号的心情签名 |
| `POST /api/v1/users/{uid}/visits` | `RequireSession`（校验 `Origin`） | 幂等去重 · `admission.Interaction` 限流 | 记录对目标 `uid` 空间的访问足迹（自访、拉黑或开启隐身访问时不留痕） |
| `GET /api/v1/me/space/visitors` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前账号空间的最近访客列表（本人开启 `invisibleVisit` 时返回空列表） |
| `DELETE /api/v1/me/space/visitors/{visitorUid}` | `RequireSession`（校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 按访客公开 `visitorUid` 移除本人空间中的单条访客记录 |
| `DELETE /api/v1/me/space/visitors` | `RequireSession`（校验 `Origin`） | 幂等 · `admission.Guarded` 限流 | 清空本人空间下的全部最近访客记录 |
| `GET /api/v1/admin/users` | `RequirePermission` + `admin.users.read` | 只读 · `Cache-Control: no-store` | 管理端分页检索用户资料（支持 `q` 用户名/昵称/邮箱/UID 关键字、`status` 状态筛选、`pendingOnly=true` 与 `uid` 精确匹配，每行聚合权威封控与生命周期快照） |
| `GET /api/v1/admin/users/blocked` | `RequirePermission` + `admin.users.read` | 只读 · `Cache-Control: no-store` | 管理端分页查询当前处于禁言或封禁限制态的用户资料列表（支持 `q` 关键字与 `uid` 筛选） |
| `PATCH /api/v1/admin/users/{uid}/profile` | `RequirePermission` + `admin.users.write`（校验 `Origin`） | 局部三态幂等 · `Cache-Control: no-store` | 管理端直接修订目标 `uid` 的用户资料（不置 `pendingReview` 标记，写审计日志） |
| `POST /api/v1/admin/users/{uid}/profile/approve` | `RequirePermission` + `admin.users.write`（校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 审核通过指定 `uid` 的待审资料变更并清除 `pendingReview` 标记 |
| `POST /api/v1/admin/users/{uid}/profile/reject` | `RequirePermission` + `admin.users.write`（校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 驳回指定 `uid` 的待审资料审核标记而不擦除现有在线资料（可选填写审计 `reason`） |
| `POST /api/v1/admin/users/{uid}/profile/clear` | `RequirePermission` + `admin.users.write`（校验 `Origin`） | 幂等 · `Cache-Control: no-store` | 一键清空指定 `uid` 的违规昵称、签名、头像与横幅并记录审核审计（可选填写 `reason`） |

## 能力详解与调用示例

### 个人资料三态局部更新与横幅直传裁剪编排

- **头像与横幅直传绑定两步时序**：
  1. 头像上传调用 `POST /api/v1/avatars/upload-sessions`（无请求体，携带同源 `Origin`），获取 `201 Created` 返回的 `uploadUrl` 与 `assetKey`；横幅上传调用 `POST /api/v1/me/banner/upload-sessions`（无请求体，携带受信任站点 `Origin` 头），获取 `201 Created` 返回的 `assetKey`、`uploadUrl`、可选签名 `method`/`headers` 及过期时间 `expiresAt`（单文件最大 `10 MiB`，MIME 限定 `image/*`）。
  2. 客户端将图片字节直传至存储边缘 `uploadUrl` 成功后，调用 `PATCH /api/v1/me/profile` 提交 `avatar: "<assetKey>"` 或 `bannerImage: "<assetKey>"` 与可选焦点裁剪参数 `bannerCrop`（`focusX`、`focusY` 取值 `[0, 1]`，`zoom` 取值 `[1, 4]`）。服务端在事务内绑定资产引用计数并主动失效 `profiles.cards@1` 资料卡 L1 缓存。
- **`PATCH /api/v1/me/profile` 三态语义与字段边界**：
  - 所有字段采用 `Optional[T]` 三态解码：**省略字段**表示保持数据库原值；**显式传 `null`**（或空字符串）表示清空该字段；**传入非空值**表示更新。唯一例外是 `username` 必填存在且不可置为 `null`（传 `null` 返回 `422 profiles.invalid_username`）。
  - `username` 经 Unicode NFC 归一化后按码点计 `1–20` 个字符，允许拉丁字母、数字、中日韩统一表意文字、假名、谚文及不连续/非首尾的 `-`、`_` 分隔符；`nickname` 上限 `40` 字符，`signature` 上限 `300` 字符，`gender` 上限 `32` 字符，`birthday` 格式固定为 `YYYY-MM-DD`。
  - 普通用户自行修改资料后自动将 `pendingReview` 置为 `true` 进入先发后审队列，同时非阻塞刷新账号最近活跃离线 IP 属地。

请求示例（绑定新横幅资产、设置裁剪焦点并清空生日）：

```http
PATCH /api/v1/me/profile HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "nickname": "Alice ✨",
  "bannerImage": "assets/profile-banner/0194a1b0-7c42-7000-8a10-3d2e1f004b12",
  "bannerCrop": {
    "focusX": 0.5,
    "focusY": 0.35,
    "zoom": 1.2
  },
  "birthday": null
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "accountId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "uid": 10042,
    "username": "alice_0721",
    "nickname": "Alice ✨",
    "bannerImage": "assets/profile-banner/0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "bannerCrop": {
      "focusX": 0.5,
      "focusY": 0.35,
      "zoom": 1.2
    },
    "pendingReview": true,
    "updatedAt": "2026-12-07T12:10:00Z"
  }
}
```

### 外部主页链接配置与 DNS TXT / `rel="me"` 所有权验真

- **配置与令牌签发时序**：
  1. 调用 `PUT /api/v1/me/external-links` 提交至多 `10` 条外部链接。每条 `url` 必须是不含内嵌账号密码（`user:pass@`）的合法 `https://` 地址（长度不超过 `512` 字节），`label` 为 `1–64` 个 Unicode 字符，`verifyMethod` 可选 `"dns_txt"` 或 `"rel_me"`。
  2. 保存后响应（及 `GET /api/v1/me/external-links`）返回本人视角专属验真指引字段（这些敏感令牌字段绝不在公开主页 `GET /api/v1/users/{uid}` 中暴露）：
     - **DNS TXT 模式（`dns_txt`）**：在目标域名下添加主机记录 `dnsRecordHost`（`_dokidoki-verify.<hostname>` 或根主机 `<hostname>`），TXT 记录值设为 `dnsRecordValue`（`dokidoki-verify=<verifyToken>`）；
     - **双向链接模式（`rel_me`，默认）**：在目标 HTTPS 网页（最大抓取前 `512 KiB` HTML，走防 SSRF 安全出站客户端）中放置指向 `<SERVER_ROOT_URL>/users/<uid>` 或 `<SERVER_ROOT_URL>/@<username>` 的 `<a rel="me" href="...">` 或 `<link rel="me" href="...">` 标签。
  3. 配置妥当后调用 `POST /api/v1/me/external-links/{linkId}/verify`（请求体可省略，或传 `{"verifyMethod": "dns_txt"}` 临时覆盖核验方式）。当持久任务队列启用时，状态转为 `pending` 并异步去重入队（`queued: true`）；核验通过后链接状态升为 `verified`，在公开空间主页展示已验证徽标。

请求示例（保存外部链接并触发 DNS TXT 所有权验证）：

```http
POST /api/v1/me/external-links/lnk_0194a1b07c42/verify HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "verifyMethod": "dns_txt"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "link": {
      "linkId": "lnk_0194a1b07c42",
      "label": "Personal Blog",
      "url": "https://blog.alice.example",
      "verifyMethod": "dns_txt",
      "verifyToken": "9f82c1a0b4d24e7f9102c88e",
      "dnsRecordHost": "_dokidoki-verify.blog.alice.example",
      "dnsRecordValue": "dokidoki-verify=9f82c1a0b4d24e7f9102c88e",
      "status": "pending",
      "lastCheckedAt": "2026-12-07T12:15:00Z"
    },
    "queued": true,
    "jobId": "0194a1b5-1200-7000-9c11-8a4b2c1d0e99"
  }
}
```

### 细粒度隐私矩阵、对等隐身访客与爬虫索引头

- **`PATCH /api/v1/me/settings` 隐私与偏好联动**：
  - 基础国际化参数严格校验规范格式：`locale` 必须为规范化 BCP-47 语言标签（如 `zh-Hans`、`en`、`ja`，非法返回 `422 profiles.invalid_locale`），`timezone` 必须为合法 IANA 时区名（如 `Asia/Shanghai`，非法返回 `422 profiles.invalid_timezone`），`unitSystem` 仅限 `metric` 或 `imperial`（非法返回 `422 profiles.invalid_unit_system`）。
  - 每次 `PATCH /api/v1/me/settings` 更新非隐私偏好字段时，服务端会将修改过的顶层键去重排序记录至只读字段 `explicitFields`（完成新手引导或修改 `privacy.*` 不会污染该集合），便于客户端区分账号显式配置与初始种子默认值。
  - `privacy` 子对象支持三档可见度（`public`、`followers`、`private`，控制收藏、关注、粉丝、点赞、投币、历史、关联账号、个人网站与最近访客）、动态时间窗 `timelineRange`（`all`、`6m`、`3d`）、私信与 `@` 提及门槛（`everyone`、`followers`、`mutual`、`none`）及原图下载策略（`allow`、`followers`、`deny`）。
- **对等隐身访客机制（`invisibleVisit`）**：当用户将 `privacy.invisibleVisit` 设为 `true` 时，调用 `POST /api/v1/users/{uid}/visits` 访问他人空间不再留下访客记录；作为对等交换，该用户调用 `GET /api/v1/me/space/visitors` 查看自己空间的访客时，服务端同样返回空数组 `"items": []` 且标记 `"invisibleVisit": true`。
- **搜索引擎与 AI 抓取防护**：`GET /api/v1/users/{uid}` 会根据主页主人的 `disallowSearchIndexing` 与 `disallowAICrawling` 配置，在 HTTP 响应头自动注入对应的 `X-Robots-Tag` 指令，同时若访问者与主页主人之间存在拉黑关系则直接返回 `403 profiles.blocked`。

## 错误示范与排障

### 置顶非本人创作的作品或超出 `3` 部上限

- **错误写法**：调用 `PUT /api/v1/me/space/pinned-works` 时传入他人名下的视频 ID，或传入超过 3 个作品引用：
  ```http
  PUT /api/v1/me/space/pinned-works HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example
  Cookie: dokidoki_session=<opaque-session>

  {
    "works": [
      { "kind": "video", "targetId": "DK1foreignWork99" }
    ]
  }
  ```
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "profiles.work_not_owned",
      "message": "You can only pin works that you own.",
      "requestId": "3e82b1d09c444a21b7092f1c8d304e11"
    }
  }
  ```
- **原因与正确写法**：空间置顶代表作最多允许配置 `3` 条不重复条目（`kind` 仅限 `video`、`moment`、`article`），且服务端会通过 `space.work-lookup@1` 校验每部作品归属当前登录者（作品不存在或不可访问返回 `404 profiles.work_not_found`，非本人作品返回 `403 profiles.work_not_owned`）。

### 提交非 `https://` 外部链接或把 `username` 显式置为 `null`

- **错误写法**：
  1. 在 `PUT /api/v1/me/external-links` 中提交 `http://blog.example.com` 明文协议链接；
  2. 在 `PATCH /api/v1/me/profile` 中传入 `{"username": null}` 试图清空用户名。
- **错误响应（场景 1 返回 `422 profiles.invalid_input`，场景 2 返回 `422 profiles.invalid_username`）**：
  ```json
  {
    "error": {
      "code": "profiles.invalid_username",
      "message": "The username format or length is invalid.",
      "requestId": "7a41f9c28b104e3da2195c08f4b21a90"
    }
  }
  ```
- **原因与正确写法**：外部链接强制要求 `https://` 且不得含 `user:pass@` 凭据；`PATCH /api/v1/me/profile` 若不打算修改用户名，应在 JSON 请求体中**直接省略 `username` 键**，切勿传 `null` 或空串。

### 传入非规范 BCP-47 语言标签或缩写时区名

- **错误写法**：调用 `PATCH /api/v1/me/settings` 提交 `{"locale": "zh_CN", "timezone": "CST"}`（使用下划线语言码或非 IANA 缩写时区）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "profiles.invalid_locale",
      "message": "The locale must be a valid canonical BCP-47 tag.",
      "requestId": "6c09d2a15e384b4498a10f72e1c43b22"
    }
  }
  ```
- **原因与正确写法**：语言标签须传连字符规范 BCP-47 格式（如 `zh-Hans`、`zh-Hant`、`en`、`ja`、`ko`），时区须传完整 IANA 时区数据库标识（如 `Asia/Shanghai`、`Asia/Tokyo`、`UTC`）。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `profiles.invalid_input` | `400` / `422` | 昵称/签名/标签超长、横幅裁剪焦点越界、非 `https://` 外链、状态码或隐私枚举非法、心情 `ttlHours` 超出 `[1, 168]`、置顶超过 3 部或外链超过 10 条 | 按对应字段长度与枚举范围修正表单输入 |
| `profiles.invalid_uid` | `422` | 路径 `{uid}`、`{visitorUid}`、查询 `uid` 或冷启动 `followUids` 非正整数 | 确保用户标识传入正整数公开 `uid` |
| `profiles.invalid_pagination` | `422` | 访客列表或管理端用户列表的 `page`、`pageSize`（上限 `100`）、`sortBy` 或 `sortOrder` 非法 | 重置分页参数（默认 `page=1&pageSize=20`） |
| `profiles.invalid_username` | `422` | `username` 为空、置为 `null`、超过 20 个 Unicode 字符、含非法符号或首尾/连续分隔符 | 实时联动 `GET /api/v1/users/availability` 提示合法用户名规则 |
| `profiles.username_taken` | `409` | 修改资料提交的 `username` 已被其他账号占用 | 提示用户名已被占用，引导更换名称 |
| `profiles.invalid_locale` | `422` | `settings.locale` 为 `null` 或不符合规范化 BCP-47 语言标签语法 | 从客户端标准语言下拉枚举中选择合法 BCP-47 标签 |
| `profiles.invalid_timezone` | `422` | `settings.timezone` 为空或无法在 IANA 时区库中解析 | 使用 `Intl.DateTimeFormat().resolvedOptions().timeZone` 标准 IANA 标识 |
| `profiles.invalid_unit_system` | `422` | `settings.unitSystem` 不属于 `metric` 或 `imperial` | 限制单位制选项为公制（`metric`）或英制（`imperial`） |
| `profiles.not_found` | `404` | 目标 `uid` 对应的用户资料不存在 | 展示用户不存在缺省页 |
| `profiles.blocked` | `403` | 访问者与目标空间主人之间存在拉黑屏蔽关系，拒绝读取主页或记录访问 | 展示由于屏蔽设置无法访问该空间的提示 |
| `profiles.origin_denied` | `403` | `POST /api/v1/me/banner/upload-sessions` 未通过同源 `Origin` 上传签名准入校验 | 确保浏览器端携带受信任站点 `Origin` 请求头 |
| `profiles.banner_upload_unavailable` | `503` | 对象存储直传签名组件未就绪或签发失败 | 提示图片上传服务暂不可用，稍后重试 |
| `profiles.work_not_found` | `404` | 申请置顶的作品 `targetId` 不存在或不可访问 | 刷新用户作品列表后重新选择置顶项 |
| `profiles.work_not_owned` | `403` | 申请置顶的作品不属于当前登录用户 | 仅允许从当前账号本人发布的作品中勾选置顶 |
| `profiles.external_link_not_found` | `404` | 触发所有权验证的 `{linkId}` 在当前账号外链列表中不存在 | 先调用 `PUT /api/v1/me/external-links` 保存获取最新 `linkId` 后再发起验证 |
| `profiles.rate_limited` | `429` | 资料编辑、查重、空间踩踏或上传签名触发账号级频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `profiles.self_action_forbidden` | `409` | `accounts.preventSelfLockout` 开启时管理员对当前登录本人执行违规资料清空 | 禁用当前登录本人的资料清空按钮 |
| `profiles.privilege_hierarchy_denied` | `403` | `accounts.enforcePrivilegeHierarchy` 开启时，非 `super_admin` 越级修改或清空高阶管理员资料 | 提示当前账号层级不足 |
| `profiles.admin_role_unassign_required` | `409` | `accounts.adminTargetActionPolicy` 为 `require_role_unassign` 时直接清空持有管理角色目标的资料 | 引导先在 RBAC 卸除目标管理角色 |
| `profiles.service_unavailable` | `503` | 资料存储或依赖服务暂时不可用 | 保留本地未保存草稿并提示稍后重试 |
| `avatars.signing_denied` | `429` | `POST /api/v1/avatars/upload-sessions` 请求 `Origin` 未通过上传签名准入策略或触发 `admission.Signing` 速率上限（附 `Retry-After` 头） | 核对同源 `Origin` 请求头，读取 `Retry-After` 秒数退避后再试 |
| `avatars.signing_failed` | `503` | 下游 `assets.avatar@1` 图像存储提供方不可用或签发头像直传会话失败 | 保留用户本地裁剪好的图像缓冲区，提示上传服务暂不可用并允许稍后重试 |
