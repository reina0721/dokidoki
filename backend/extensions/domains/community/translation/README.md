# 社区内容按需机器翻译（`domains.translation`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

提供评论、动态、视频简介等社区用户生成内容（UGC）的按需机器翻译代理，结合归一化文本 SHA-256 摘要驱动的 L1/L2 双层缓存、登录账号与匿名访客双轨日配额控制，并通过 `translate.provider@1` 解耦外部机器翻译引擎。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/translate/languages` | 匿名公开访问 | 只读 · `Cache-Control: public, max-age=30` | 查询翻译开关状态、单次最大字符数上限及允许的 BCP-47 目标语言白名单 |
| `POST /api/v1/translate` | `Optional`（登录账号享受用户日配额；未登录按加盐客户端 IP 计访客日配额） | 非幂等（扣减当日配额）· `admission.Interaction` 限流 | 按需翻译指定文本，优先命中 `(textHash, sourceLang, targetLang)` 双层缓存 |
| `GET /api/v1/admin/translate/cache/stats` | `RequirePermission("admin.translation.manage")` | 只读 · `Cache-Control: no-store` | 查看翻译缓存总条目数、有效条目数、已过期条目数与累计命中次数 |
| `DELETE /api/v1/admin/translate/cache` | `RequirePermission("admin.translation.manage")` | 幂等清理 · 记录持久审计事件 | 按 `scope=expired`（默认）或 `scope=all` 清理翻译缓存并返回删除条数 |

## 能力详解与调用示例

### 能力探测与按需 UGC 文本翻译

- **前置探测与动态边界**：
  前端渲染“翻译”按钮前可调用 `GET /api/v1/translate/languages`（30 秒公开缓存）读取实时 `enabled`、`maxTextLength`（默认 `4000` 个 Unicode 字符，配置范围 `100–20000`）与 `supportedLanguages`（默认 `en`、`zh-Hans`、`zh-Hant`、`ja`、`ko`、`fr`、`de`、`es`、`id`、`vi`）。当 `enabled: false` 时应直接隐藏翻译入口。
- **文本归一化与内容摘要缓存**：
  1. `POST /api/v1/translate` 先将输入 `text` 中的 `\r\n` 与 `\r` 统一折叠为 `\n` 并去除首尾空白，按 UTF-8 Unicode 码点数校验长度上限。
  2. `sourceLang` 省略或传 `"auto"`（大小写不敏感）时交由翻译提供商自动识别语种；显式指定时须为合法 BCP-47 标签。`targetLang` 必须属于当前 `supportedLanguages` 白名单（服务端会自动做规范大小写归一化，例如 `zh-hans` 归一化为 `zh-Hans`）。可选上下文字段 `targetType`（`1–32` 位字母数字、下划线或连字符）与 `targetId`（`1–128` 位非控制字符）用于标记关联内容类型与主键。
  3. 缓存键由 `(SHA-256(normalizedText), sourceLang, targetLang)` 唯一组成，有效期由 `cacheTTLSeconds`（默认 `604800` 秒即 7 天）控制。命中缓存时响应 `"cached": true` 且不请求外部提供商；未命中时调用 `translate.provider@1` 并回填 L1 热缓存与持久化存储。
- **双轨日配额与 UTC 零点重置**：
  每次 `POST /api/v1/translate` 请求在查询缓存前先原子扣减 UTC 自然日（`YYYY-MM-DD`）配额：
  - 已登录用户按 `user:<accountId>` 计量，默认每日 `100` 次（`dailyUserQuota`）；
  - 未登录访客按 `SHA-256("translation-guest\0" + clientIP)` 匿名摘要计量（不落盘明文访客 IP），默认每日 `20` 次（`dailyGuestQuota`，设为 `0` 时完全关闭匿名翻译）。
  配额耗尽时返回 `429 translation.quota_exceeded`，`Retry-After` 响应头精确指示距离下一个 UTC `00:00:00` 剩余的秒数。

请求示例：

```http
POST /api/v1/translate HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "text": "今日の作画と音響演出が本当に素晴らしかった！",
  "sourceLang": "auto",
  "targetLang": "zh-Hans",
  "targetType": "comment",
  "targetId": "0194a1d2-5f10-7000-8b21-998877665544"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "translatedText": "今天的作画和音响演出真的太棒了！",
    "detectedSourceLang": "ja",
    "targetLang": "zh-Hans",
    "provider": "deepl",
    "cached": false
  },
  "meta": {
    "requestId": "6e12a9c40b8142f79d103c44e8a1b205"
  }
}
```

### 管理端缓存巡检与定向清理

- `GET /api/v1/admin/translate/cache/stats` 返回缓存池 `totalEntries`、`activeEntries`、`expiredEntries` 与 `totalHits` 累计命中量。
- `DELETE /api/v1/admin/translate/cache?scope=expired` 仅物理移除已过期的持久化缓存记录；当上游翻译引擎升级或词库修正需全量刷新时，传 `?scope=all` 清空全部条目并同步失效 L1 内存热缓存。区别于常规无响应体删除接口，该端点固定返回 `200 OK` 与 `{"data": {"scope": "all", "deletedCount": 1420}}`，并写入 `translation.cache.purge` 审计事件。

## 错误示范与排障

### 传入非 BCP-47 语言别名或不在白名单内的目标语种

- **错误写法**：将 `targetLang` 传为自然语言全称 `"Chinese"`、非标准代码 `"cn"`（触发 `invalid_language`），或传入合法但未列入站点白名单的语种如 `"tlh"`（触发 `unsupported_language`）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "translation.invalid_language",
      "message": "Language code must be a valid BCP-47 language tag.",
      "requestId": "2a71d0f93c144e80a5128b00e9c41f77"
    }
  }
  ```
- **原因与正确写法**：客户端语言选择器应以 `GET /api/v1/translate/languages` 返回的 `supportedLanguages` 数组作为唯一选项来源（如简体中文使用 `zh-Hans`、繁体中文使用 `zh-Hant`）。

### 日配额耗尽后忽略 `Retry-After` 立即轮询重试

- **错误写法**：匿名访客或登录用户收到 `429 translation.quota_exceeded` 后，前端按 1 秒间隔自动重试同一请求，进一步触发 `429 translation.rate_limited`。
- **错误响应（`429 Too Many Requests`）**：
  ```json
  {
    "error": {
      "code": "translation.quota_exceeded",
      "message": "Daily translation quota (20) has been reached. Please try again tomorrow.",
      "params": {
        "limit": 20
      },
      "requestId": "9b40c8e12d7341a98c027f11a6d3e509"
    }
  }
  ```
- **原因与正确写法**：`translation.quota_exceeded` 代表当日配额已满，直至下一个 UTC 零点才会恢复。若当前为未登录访客，客户端可提示登录账号以切换至更高的用户日配额；若已登录，则应根据 `Retry-After` 秒数在当日内暂停自动重试。

### 未裁剪超长文本或提交纯空白字符

- **错误写法**：提交仅含空格与换行符的 `"   \n  "`，或未按 `maxTextLength` 校验直接把两万字长文原样发往 `POST /api/v1/translate`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "translation.text_too_long",
      "message": "Text exceeds the maximum allowed length of 4000 characters.",
      "params": {
        "max": 4000
      },
      "requestId": "5d31e7a09f224b618a440c92d1e83a10"
    }
  }
  ```
- **原因与正确写法**：发送前先去除首尾空白并确认非空；对超出 `maxTextLength`（按 Unicode 码点计）的长内容应按段落分段按需翻译或提示超出单次字数上限。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `translation.invalid_text` | `422` | `text` 去首尾空白后为空字符串，或包含非法 UTF-8 字节序列 | 禁用空白文本的翻译按钮 |
| `translation.text_too_long` | `422` | 归一化后 `text` 的 Unicode 字符数超过 `maxTextLength`（`params.max` 返回当前上限） | 提示单次翻译字数上限或按段落拆分请求 |
| `translation.invalid_language` | `422` | `targetLang` 为空，或 `targetLang` / 非 `auto` 的 `sourceLang` 不是合法 BCP-47 语言标签 | 改用标准 BCP-47 语言标签（如 `zh-Hans`、`ja`、`en`） |
| `translation.unsupported_language` | `422` | `targetLang` 语法合法但不在当前站点配置的 `supportedLanguages` 白名单内 | 重新拉取 `/api/v1/translate/languages` 同步可用目标语种列表 |
| `translation.invalid_input` | `422` | `targetType` 含非 `[A-Za-z0-9_-]` 字符或超 32 字节、`targetId` 含控制字符或超 128 字节，或缓存清理 `scope` 不属于 `expired`/`all` | 修正上下文标识字段或 `scope` 查询参数 |
| `translation.quota_exceeded` | `429` | 当前登录用户或匿名访客 IP 当日累计翻译次数已达配额上限（附距离次日 UTC 零点的 `Retry-After` 秒数与 `params.limit`） | 匿名访客引导登录获取更高配额；已登录用户展示明日重置提示 |
| `translation.rate_limited` | `429` | 短时并发请求触发 `Interaction` 频控（附 `Retry-After` 响应头） | 读取 `Retry-After` 秒数延迟重试 |
| `translation.disabled` | `503` | 站点动态配置已将翻译命名空间的 `enabled` 开关设为 `false` | 隐藏界面翻译入口并提示翻译服务当前已关闭 |
| `translation.provider_unavailable` | `503` | 缓存未命中时宿主未装配 `translate.provider@1` 或上游机器翻译供应商调用失败/返回空译文 | 提示上游翻译通道暂时繁忙，稍后重试 |
| `translation.service_unavailable` | `503` | 翻译缓存或配额存储层暂时不可用 | 提示服务暂时不可用，保留原文视图 |
