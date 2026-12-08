# 去中心化全量 i18n 与表达规范

[← 上一篇：现代 HTTP 协议与认证权限规范](http-and-auth.md) · [文档中心](../README.md) · [下一篇：存储拓扑与持久契约 →](storage-and-datastore.md)

后端多语言与文本表达遵循四条基本公理：**① 源码注释、内部日志与内部 `error` 绝不直泄给用户；② 业务用例核心 100% 语言无关；③ 一切面向人的出口均经过规范化多语言投影；④ 严禁建立集中式全局大词典，所有词条与模板均随所属扩展叶自治内聚。**

---

## 一、无状态 BCP-47 语言协商与偏好边界

### 1. 模块职责切分（零 `contracts` 第三方依赖污染）
- [`platform/webpolicy`](../../extensions/platform/webpolicy/extension.go) 在全局中间件链（`Order: 35`，位于 `cors` 之后、`request-timeout` 之前）中使用 `golang.org/x/text/language` 解析请求语言，展开去重且规范化的 **BCP-47 父链回退切片**（如 `["zh-Hant-TW", "zh-Hant", "en"]`）。
- [`contracts/transport/locale.go`](../../contracts/transport/locale.go) 仅通过纯标准库上下文槽 `WithAcceptedLocales(ctx, chain)` 与 `AcceptedLocales(ctx)` 传递不可变字符串切片，`contracts` 模块保持零外部依赖。

### 2. 三级语言决定优先级

| 优先级 | 输入来源 | 解析与回退规则 |
|---|---|---|
| **1（显式覆盖）** | 查询参数 `?locale=<tag>`（或单次邮件动作显式语言参数） | 严格校验合法 BCP-47 标签（长度 `<= 35`），天然纳入 HTTP/CDN URL 缓存键。 |
| **2（标准协商）** | HTTP `Accept-Language` 请求头 | 按 `q` 权重降序解析，大小写不敏感并执行标准脚本/区域规范化（如 `zh_TW` / `ZH-tw` → `zh-Hant-TW` → `zh-Hant`；拒绝非标自定义私有别名）。 |
| **3（全站保底）** | 固定默认语种 **`en`** | 未携带语言偏好或请求语种尚未翻译时，统一回落至 `en`（`en.json` 同时作为全仓每个扩展叶的键集与占位符结构真相源）。 |

### 3. 与 `profiles` 用户持久偏好的解耦纪律
- **在线 HTTP 请求路径 100% 无状态（绝不查库）**：HTTP 中间件严禁在每条请求中查询 `profiles` 数据库读取用户设置（避免每请求额外数据库 RTT、避免 `platform` 反向依赖 `domains`、保障边缘缓存确定性）。前端登录后从 `GET /api/v1/me` 或 `GET /api/v1/me/settings` 获取用户的 `locale`、`timezone`、`unitSystem`、`reducedMotion`，并在后续 API 请求头中携带 `Accept-Language: <locale>`。
- **异步服务端触发路径**：无实时 HTTP 请求的后台通知或离线报表，由业务用例通过窄端口 `profiles.preferences@1` 读取接收者偏好后传入渲染器。
- **HTTP 缓存与内部热读缓存铁律**：
  - 凡包含本地化文本的响应（所有 `ErrorEnvelope`、带 `meta.notice` 的响应、带本地化 `displayName` 的标签响应），`Responder` 自动写入实际命中的 `Content-Language` 并合并追加 `Vary: Accept-Language`（与 `Vary: Origin` 共存）；
  - 内部内存缓存（如视频 `publicdetail` L1 缓存）仅存储语言无关的领域数据，绝不按语种分裂缓存键。

---

## 二、双轨表达分治架构：叶内轻量 `Catalog` vs 富模板 `platform/expression`

为避免让仅需返回十几条 JSON 错误短句的普通业务叶背负重型模板单元与 HTML 实体误转义风险，系统采用**双轨分治**：

```mermaid
flowchart TB
    subgraph Track1["轨道 1：HTTP JSON 错误与操作短提示"]
        C1["contracts/expression.Catalog (纯标准库编译)"]
        L1["各 HTTP 业务叶与平台叶自持 internal/locales/*.json (//go:embed)"]
        L1 --> C1
    end

    subgraph Track2["轨道 2：多段富排版文档（验证邮件 / 未来通知与报表）"]
        P2["platform/expression (按实例收集 expression.resources@1 预编译)"]
        L2["富模板拥有叶（如 identity/verification/internal/mailcopy）"]
        L2 --> P2
    end
```

### 1. 轨道 1：叶内轻量消息目录（[`contracts/expression/catalog.go`](../../contracts/expression/catalog.go)）
- **零额外清单单元**：每个 HTTP 业务叶（以及 `webpolicy`、`sessionguard`、`validation` 三个平台叶）直接在本叶 `internal/locales/` 下嵌入 JSON 词条并通过 `expression.LazyCatalog("<namespace>", files)` 声明（注册期零 I/O，满足薄入口守卫）。
- **强制 5 语种基线与渐进扩展**：每个 `internal/locales/` 强制包含 `en.json`、`zh-Hans.json`、`zh-Hant.json`、`ja.json` 与 `ko.json` 五套语言包（由 [`tests/arch/i18n_guard_test.go`](../../tests/arch/i18n_guard_test.go) 与 [`tests/arch/modern_api_guard_test.go`](../../tests/arch/modern_api_guard_test.go) 强制执行 100% 键与占位符对齐门禁），并可按叶继续增量扩展更多语种。
- **社区 UGC 按需机器翻译代理**：面向用户生成的动态、评论等正文内容，由 [`community/translation`](../../extensions/domains/community/translation/extension.json) + [`integrations/translate`](../../extensions/integrations/translate/extension.json) 提供 `POST /api/v1/translate` 按需代理与 SHA-256 内容键缓存，与静态系统词条严格分离。
- **词条格式（命名占位符与轻量复数）**：
  ```json
  {
    "blocking.quota_exceeded": {
      "one": "Your block list has reached its limit of {limit} entry.",
      "other": "Your block list has reached its limit of {limit} entries."
    },
    "blocking.self_forbidden": "You cannot block yourself."
  }
  ```
- **纯 UTF-8 编译与静态校验**：占位符仅允许 `{paramName}` 标识符，编译为不可变字面与参数槽切片，**零 HTML 转义污染、零模板注入面**；同一叶内所有语种键集与 `{paramName}` 集合必须与 `en.json` 100% 全等，且全部键强制以本叶命名空间 `<leaf>.` 开头（由 [`tests/arch/i18n_guard_test.go`](../../tests/arch/i18n_guard_test.go) 毫秒级静态校验）。

### 2. 轨道 2：富布局模板引擎（[`contracts/expression/compile.go`](../../contracts/expression/compile.go) + [`platform/expression`](../../extensions/platform/expression/extension.json)）
- 专用于具备多段排版、上下文防 XSS HTML 转义的富文本资产。
- 当前消费者 [`identity/verification`](../../extensions/domains/identity/verification/extension.json) 向 `expression.resources@1` 贡献 9 语种邮件资源（`en`、`zh-Hans`、`zh-Hant`、`ja`、`ko`、`de`、`fr`、`es`、`vi`），在宿主 `Init` 阶段同时编译 `Subject`、纯文本 `TextBody` 与安全转义 `HTMLBody`，经 `integrations/maildelivery` 发送标准 `multipart/alternative` 验证邮件，并按实际配置有效期渲染真实分钟数。

### 3. 路由级 404 / 405 / 501 本地化闭环
为遵循 `system` 不依赖 `platform` 的四象限单向规则，[`system/http`](../../extensions/system/http/extension.json) 暴露可选单提供者接收槽 `transport.http.error-handler@1`；完整发行中由 `platform/webpolicy` 注入回调，利用本叶 `http.not_found` / `http.method_not_allowed` / `http.not_implemented` 词条输出本地化 JSON 错误信封；极简无平台发行自动回退标准库纯文本响应。

---

## 三、系统 i18n 与多语言 UGC 内容的严格划界

| 维度 | 系统界面与错误提示（System i18n） | 用户生成的多语言内容（Multilingual UGC，如 `video/tags`） |
|---|---|---|
| **资产归属与存储** | 静态研发资产，随代码 `//go:embed` 存于叶内 `internal/locales/*.json` | 动态社区数据，持久化于业务集合，运行期由用户创建与修订 |
| **合法语种范围** | 严格匹配叶内已翻译语种文件，受完备性门禁约束 | 接受**任意经规范化的合法 BCP-47 语言标签**，不受系统界面翻译语种限制 |
| **投影与返回契约** | 按协商链输出单一命中语种的 `message` 与 `Content-Language` | 标签模型维护 `{ tagId, defaultLocale, names: [{ locale, primaryName, aliases }] }`；查询时按请求语言协商计算 `displayName` + `displayLocale`（未命中回落 `defaultLocale`），同时保留 `names[]` 供多语言编辑器使用 |

---

[← 上一篇：现代 HTTP 协议与认证权限规范](http-and-auth.md) · [文档中心](../README.md) · [下一篇：存储拓扑与持久契约 →](storage-and-datastore.md)
