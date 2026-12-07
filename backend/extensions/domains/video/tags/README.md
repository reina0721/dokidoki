# 多语言视频标签（`domains.tags`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理全站共用的多语言 UGC 视频标签词库（自增正整数 `tagId`），按请求 `Accept-Language` 动态协商 `displayName`，并通过 `tags.cards@1` 与 `tags.repository@1` 向投稿检索、动态流与内容屏蔽提供标签展示卡及跨语种同义词展开。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/tags` | 公开只读（无需会话；识别 `Accept-Language`） | 只读 · 查询超时默认 `5s`（`TAG_SEARCH_QUERY_TIMEOUT`） | 按关键词模糊搜索主名与别名，或按逗号分隔 `ids` 批量拉取标签 |
| `POST /api/v1/tags` | `RequireActiveSession`（非禁言；Cookie 写请求强制校验同源 `Origin`） | 非幂等 · `admission.Guarded` 账号级限流 · `Cache-Control: no-store` | 创建含多语种主名与别名的视频标签并分配自增 `tagId` |
| `GET /api/v1/tags/{tagId}` | 公开只读（无需会话；识别 `Accept-Language`） | 只读 | 按正整数 `tagId` 获取单个标签的完整多语种词条与协商显示名 |
| `PATCH /api/v1/tags/{tagId}` | `RequireActiveSession`（非禁言；Cookie 写请求强制校验同源 `Origin`） | 幂等覆盖 · `admission.Guarded` 账号级限流 · `Cache-Control: no-store` | 更新指定标签的 `defaultLocale` 或整组替换多语种 `names` 列表 |
| `DELETE /api/v1/admin/tags/{tagId}` | `RequirePermission("admin.tags.moderate")`（Cookie / Bearer / PAT；Cookie 写校验 `Origin`） | 非幂等（重复删除返回 `404`）· `Cache-Control: no-store` | 管理端删除指定 `tagId` 并写入 `tags.admin.delete` 审计记录 |

## 能力详解与调用示例

### 多语种 UGC 标签创建与语言协商（`displayName`）

- **词条结构与长度边界**：每个标签由 `1–32` 条互不重复（大小写不敏感）的规范 BCP-47 语种词条 `names` 组成。单条词条包含必填 `locale`（如 `zh-Hans`、`ja`、`en`）、全局唯一主名 `primaryName`（去首尾空白后 `1–40` 个 Unicode 字符）以及可选同义搜索词 `aliases`（空白项自动剔除，单条不超过 `40` 个 Unicode 字符）。`defaultLocale` 省略或留空时自动取 `names[0].locale`。
- **`displayName` 协商优先级**：读取接口（`GET /api/v1/tags` 与 `GET /api/v1/tags/{tagId}`）根据请求头 `Accept-Language` 依次匹配：① 精确规范化语种（如 `zh-Hans`）→ ② 主语言子标签回退（如 `zh-HK` 回退匹配 `zh`）→ ③ 标签自身的 `defaultLocale` → ④ `en` → ⑤ `names[0]`，并将命中的文本与语种投影到 `displayName` 与 `displayLocale`。写接口（`POST` / `PATCH`）响应不依赖请求 `Accept-Language`，直接按 `defaultLocale` 回退链计算初始 `displayName`。
- **跨叶检索展开**：视频投稿与搜索模块通过 `BatchTermsByIDs` 收集标签下全部语种的 `primaryName` 与 `aliases` 去重词集，因此用户搜索任一语种主名或别名均可命中挂载该 `tagId` 的稿件。

请求示例（创建多语种标签）：

```http
POST /api/v1/tags HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "defaultLocale": "ja",
  "names": [
    {
      "locale": "ja",
      "primaryName": "手描きアニメ",
      "aliases": ["手描きMAD", "手描き"]
    },
    {
      "locale": "zh-Hans",
      "primaryName": "手书动画",
      "aliases": ["手书"]
    },
    {
      "locale": "en",
      "primaryName": "Hand-drawn Animation"
    }
  ]
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "tagId": 1042,
    "defaultLocale": "ja",
    "displayName": "手描きアニメ",
    "displayLocale": "ja",
    "names": [
      {
        "locale": "ja",
        "primaryName": "手描きアニメ",
        "aliases": ["手描きMAD", "手描き"]
      },
      {
        "locale": "zh-Hans",
        "primaryName": "手书动画",
        "aliases": ["手书"]
      },
      {
        "locale": "en",
        "primaryName": "Hand-drawn Animation"
      }
    ],
    "createdAt": "2026-12-07T12:00:00Z",
    "updatedAt": "2026-12-07T12:00:00Z"
  }
}
```

### 关键词模糊搜索、按 ID 批量拉取与词条更新

- **搜索与批量查询组合**：`GET /api/v1/tags` 同时支持 `query`（不超过 `64` 个 Unicode 字符，服务端自动经字面量转义后对 `names.primaryName` 与 `names.aliases` 做大小写不敏感子串匹配）与 `ids`（逗号分隔正整数 `tagId`，单次最多 `100` 个，如 `ids=101,1042,2048`）。结果固定按 `tagId` 升序排列，支持 `page`（默认 `1`）与 `pageSize`（`1–100`，默认 `20`，`page * pageSize <= 10000`）。
- **`PATCH` 整组替换语义**：`PATCH /api/v1/tags/{tagId}` 至少传入 `defaultLocale` 或非空 `names` 之一。仅修改 `defaultLocale` 时可省略 `names`；一旦传入非空 `names`，存储层将以本次提交的数组**整组覆盖**原 `names` 字段，因此前端编辑单个语种译名时应先读取完整 `names` 数组合并后再提交。
- **管理端清理**：具备 `admin.tags.moderate` 权限的角色可调用 `DELETE /api/v1/admin/tags/{tagId}` 移除违规或废弃标签，不论成功（`204`）或目标不存在（`404`）均落库 `tags.admin.delete` 审计事件。

## 错误示范与排障

### `PATCH` 新增单语种译名时只传增量元素导致既有语种被覆盖

- **错误写法**：原标签已有 `ja` 与 `en` 两条译名，客户端为补充 `zh-Hans` 译名仅发送单元素数组：
  ```http
  PATCH /api/v1/tags/1042 HTTP/1.1
  Content-Type: application/json
  Origin: https://dokidoki.example

  {
    "names": [
      {
        "locale": "zh-Hans",
        "primaryName": "手书动画"
      }
    ]
  }
  ```
- **后果与排障**：请求虽返回 `200 OK`，但原有的 `ja` 与 `en` 词条会被整组替换丢失，且若原 `defaultLocale` 为 `"ja"`，后续回退将落至 `names[0]`（`zh-Hans`）。
- **正确写法**：先通过 `GET /api/v1/tags/1042` 获取现有 `names` 全量数组，在客户端合并新增或修改的语种条目后，将完整 `names` 列表一并提交。

### 传入非规范语言代码（如 `zh_CN`）或同一标签内重复声明同一语种

- **错误写法**：
  ```json
  {
    "defaultLocale": "zh_CN",
    "names": [
      { "locale": "zh_CN", "primaryName": "动画" }
    ]
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "tags.invalid_locale",
      "message": "Tag locale must be a valid BCP-47 language tag.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`expression.IsCanonicalBCP47` 拒收下划线格式（`zh_CN`）或畸形标签。请统一使用连字符规范 BCP-47 标签（如 `zh-Hans`、`zh-Hant`、`ja`、`ko`、`en`），且同一请求 `names` 中每个语种仅出现一次（否则返回 `422 tags.invalid_input`）。

### 创建主名与既有标签冲突或 `ids` 批量参数混入超限/非正整数

- **错误写法**：
  1. 新建标签的任一语种 `primaryName` 与库中已有标签的 `names.primaryName` 重名；
  2. 调用 `GET /api/v1/tags?ids=0,-5` 或一次性拼接超过 `100` 个 `tagId`。
- **错误响应（`409 Conflict` / `422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "tags.duplicate_name",
      "message": "A tag with this primary name already exists.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`video-tags` 集合对 `names.primaryName` 建有全局唯一索引；收到 `409 tags.duplicate_name` 时应调用 `GET /api/v1/tags?query=<name>` 复用已有 `tagId`（或在其上 `PATCH` 补充其他语种译名）。批量查询 `ids` 时须过滤非正整数并按每批不超过 `100` 个分批请求。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `tags.invalid_input` | `422` | `names` 为空或超过 `32` 条、语种重复、`primaryName` 为空或超过 `40` 字符、`aliases` 单条超过 `40` 字符、`query` 超过 `64` 字符、`ids` 超过 `100` 个，或 `PATCH` 未提供任何变更字段 | 按字符与数量上限校验表单，剔除重复语种后重试 |
| `tags.invalid_locale` | `422` | `defaultLocale` 或 `names[].locale` 不是规范 BCP-47 语言标签 | 转换为标准 BCP-47 标签（如将 `zh_CN` 改为 `zh-Hans`） |
| `tags.invalid_id` | `422` | 路径 `{tagId}` 或查询参数 `ids` 中包含非整数或 `<= 0` 的数值 | 校验 `tagId` 为正整数后再发起请求 |
| `tags.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或 `page * pageSize > 10000`（附 `details[]` 字段明细） | 重置分页参数为 `page=1&pageSize=20` |
| `tags.duplicate_name` | `409` | 提交的 `names[].primaryName` 已被其他标签占用 | 搜索并直接绑定既有标签，或引导用户更换主名 |
| `tags.not_found` | `404` | 指定 `tagId` 不存在或已被删除 | 从本地标签选择缓存中移除该 `tagId` 并刷新列表 |
| `tags.rate_limited` | `429` | 创建或编辑标签触发账号级 `admission.Guarded` 频控（附 `Retry-After` 响应头） | 按 `Retry-After` 秒数冷却按钮后再允许提交 |
| `tags.service_unavailable` | `503` | 标签存储层连接异常或搜索超过 `TAG_SEARCH_QUERY_TIMEOUT` | 保留用户输入并提示稍后重试 |
