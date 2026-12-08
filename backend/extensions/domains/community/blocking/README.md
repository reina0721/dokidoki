# 用户与内容屏蔽（`domains.blocking`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理当前登录账号的用户拉黑、动态隐藏、标签过滤、关键词屏蔽与安全正则表达式规则，并向全站内容流、评论、弹幕、互动与通知提供账号级 L1 缓存过滤策略（`blocking.content-policy@1` 与 `blocking.relations@1`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me/blocks` | `RequireSession`（Cookie / Bearer / PAT；禁言账号允许管理自身屏蔽列表） | 只读 · `Cache-Control: no-store` | 按类别筛选并分页查询当前账号的屏蔽规则，自动水合目标用户资料卡或标签显示名 |
| `POST /api/v1/me/blocks` | `RequireSession`（Cookie 写请求强制校验同源 `Origin`） | 非幂等 · `admission.Guarded` 账号级限流 | 新增一条用户拉黑、用户隐藏、标签、关键词或正则屏蔽规则 |
| `DELETE /api/v1/me/blocks/{ruleId}` | `RequireSession`（Cookie 写请求强制校验同源 `Origin`） | 非幂等（重复删除返回 `404`）· `admission.Guarded` 限流 | 按规则 `UUIDv7` 删除当前账号名下的指定屏蔽规则 |

## 能力详解与调用示例

### 新增多类型屏蔽规则

- **前置条件与多分支字段约束**：
  `POST /api/v1/me/blocks` 通过 `kind` 区分五种屏蔽语义，不同类别的必填字段、字符统计口径（统一按 UTF-8 Unicode 码点计）与单账号配额上限严格不同：

  | `kind` 值 | 必填字段 | 长度 / 取值约束 | 单账号配额上限 | 生效范围与跨叶联动副作用 |
  |---|---|---|---|---|
  | `user` | `targetUid` | 正整数公开 `uid`，且不可等于自身 `uid` | `500` 条 | 双向阻断互动与空间可见性，并在同一流程内自动解除双方双向关注关系，立即失效本账号策略缓存 |
  | `hide_user` | `targetUid` | 正整数公开 `uid`，且不可等于自身 `uid` | `500` 条 | 单向从推荐流与关注流隐藏该作者作品，不触发双向取关，对方无感知 |
  | `tag` | `tagId` | 正整数公开标签号 `tagId`（已合并同义词标签自动归一为规范标签 ID） | `100` 条 | 过滤携带该标签及其合并同义词标签的作品列表 |
  | `keyword` | `value` | 去首尾空白后 `1–30` 个 Unicode 字符 | `200` 条 | 大小写不敏感子串匹配过滤评论、弹幕与动态文本 |
  | `regex` | `value` | 去首尾空白后 `1–64` 个 Unicode 字符；须通过语法与 ReDoS 复杂度分类器校验 | `3` 条 | 按 `ECMAScript` 模式预编译并施加单次 `5ms` 匹配超时保护 |

请求示例（创建安全正则屏蔽规则）：

```http
POST /api/v1/me/blocks HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "kind": "regex",
  "value": "剧透.{0,8}(结局|凶手)"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "ruleId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "kind": "regex",
    "value": "剧透.{0,8}(结局|凶手)",
    "createdAt": "2026-12-07T12:00:00Z"
  },
  "meta": {
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
  }
}
```

### 分页查询与移除规则

- `GET /api/v1/me/blocks?kind=user&page=1&pageSize=20`：`kind` 省略时返回全部五类规则；`user` 与 `hide_user` 规则在响应中自动填充 `targetUsername`、`targetNickname`、`targetAvatar`，`tag` 规则自动填充协商语言后的 `tagName`；空列表始终返回 `"data": []`。
- `DELETE /api/v1/me/blocks/{ruleId}`：路径参数 `{ruleId}` 必须传创建或列表返回的 `ruleId`（`UUIDv7`），不可传被拉黑用户的 `targetUid`；删除成功后返回 `204 No Content` 空响应体并立即刷新本账号 L1 屏蔽缓存。

## 错误示范与排障

### 误将目标用户 `uid` 当作删除路径 `{ruleId}` 或尝试拉黑自身

- **错误写法**：
  1. 创建 `user` 或 `hide_user` 规则时传入当前登录者自己的 `targetUid`；
  2. 解除拉黑时直接调用 `DELETE /api/v1/me/blocks/10086`（传入对方 `uid` 而非规则 `ruleId`）。
- **错误响应（`422 Unprocessable Entity` / `404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "blocking.cannot_block_self",
      "message": "You cannot block or hide yourself.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：客户端界面应对自身主页隐藏拉黑按钮；解除拉黑前须缓存或先通过 `GET /api/v1/me/blocks?kind=user` 查出对应条目的 `ruleId`，再调用 `DELETE /api/v1/me/blocks/{ruleId}`。

### 提交含灾难性回溯风险的正则表达式

- **错误写法**：
  ```json
  {
    "kind": "regex",
    "value": "(a+)+$"
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "blocking.unsafe_regex",
      "message": "The regular expression is too complex to execute safely.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`platform/patterncheck` 会静态拦截嵌套量词、病态回溯等高危模式。引导用户改用有界量词（如 `.{0,12}`）或拆分为多条 `keyword` 规则。

### `kind` 与载荷字段错配或拼写未知字段

- **错误写法**：`kind` 传 `"user"` 但请求体写成了 `{"kind": "user", "uid": 10086}`（字段名误写为 `uid`）。
- **错误响应**：统一解码器开启了 `DisallowUnknownFields()`，拼写错误的字段名直接返回 `400 http.bad_request`；若漏传 `targetUid`（值为 `0`）则返回 `422 blocking.invalid_input`。
- **正确写法**：按 `kind` 严格传 `targetUid`、`tagId` 或 `value`，不附加多余属性。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `blocking.invalid_kind` | `422` | `kind` 不属于 `user`、`hide_user`、`tag`、`keyword`、`regex` 之一 | 限制选择器枚举值并修正参数 |
| `blocking.invalid_input` | `422` | 缺少对应类别必填字段、`targetUid`/`tagId <= 0`、`keyword` 超过 30 字符、`regex` 超过 64 字符或 `ruleId` 为空 | 按类别校验非空与字符长度上限 |
| `blocking.invalid_regex` | `422` | 正则表达式存在语法错误（如括号未闭合） | 展示语法错误提示并高亮输入框 |
| `blocking.unsafe_regex` | `422` | 正则包含嵌套重复量词等高回溯风险结构 | 提示简化表达式或改用普通关键词屏蔽 |
| `blocking.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或偏移窗口越界 | 重置为默认分页 `page=1&pageSize=20` |
| `blocking.cannot_block_self` | `422` | `targetUid` 与当前登录者 `uid` 相同 | 在前端禁用对自身账号的拉黑/隐藏入口 |
| `blocking.target_not_found` | `404` | 目标 `targetUid` 对应的用户不存在 | 提示目标账号不存在并刷新当前视图 |
| `blocking.not_found` | `404` | 待删除的 `ruleId` 不存在或不属于当前账号 | 视为已移除，刷新本地屏蔽列表状态 |
| `blocking.already_exists` | `409` | 同一类别与目标的屏蔽规则已存在 | 提示已在屏蔽列表中，无需重复提交 |
| `blocking.quota_exceeded` | `409` | 当前类别规则数已达单账号上限（用户/隐藏 500、关键词 200、标签 100、正则 3） | 引导用户先清理旧规则后再添加 |
| `blocking.rate_limited` | `429` | 写操作触发账号级 `Guarded` 频控（附 `Retry-After` 响应头） | 读取 `Retry-After` 秒数延迟重试 |
| `blocking.service_unavailable` | `503` | 存储层或依赖服务暂时不可用 | 展示稍后重试提示，保留用户表单输入 |
