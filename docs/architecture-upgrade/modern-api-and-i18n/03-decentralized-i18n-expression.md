# 03 · 去中心化、单叶自治的全量 i18n 与表达架构

[← 返回总览索引](README.md) · [← 上一篇：02 统一现代 API 规范](02-modern-api-spec.md) · [下一篇：04 单叶自治与公共层边界 →](04-leaf-autonomy-and-boundaries.md)

本架构立足于四条基本工程公理：**① 代码注释、内部日志与内部 `error` 文本字符任意且绝不外泄；② 业务用例核心 100% 语言无关（实证全仓 21 个域已达成）；③ 一切面向人的输出出口均可插拔多语言投影；④ 绝不制造集中式巨型多语言大词典，绝不强迫简单业务叶背负重型模板框架税。**

---

## 一、现状实证：全仓表达机制审计与核心结论

通查仓库内所有面向人的文本与现有表达基础设施，得出四项关键实证：

| 层次 | 真实源码位置与现状 | 裁决 | 核心问题与改造方向 |
|---|---|---|---|
| **业务用例层（21 域 `internal/<usecase>`）** | 经 21 域穿透检查及 [semantic_guard_test.go](../../../backend/tests/arch/semantic_guard_test.go) 证明：用例层 **0 处硬编码用户文案**、**0 处 `err.Error()` 直泄**。 | **保持现状** | 继续严守用例只返回纯语义状态码/哨兵/安全参数。 |
| **HTTP 传输与平台守卫层** | 19 个 JSON 业务叶的 `internal/http*`、[sessionguard/permit.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/platform/sessionguard/internal/guard/permit.go#L62-L124)、[webpolicy/decode.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/platform/webpolicy/internal/codec/decode.go#L28-L31)、[webpolicy/recover](../../../backend/extensions/platform/webpolicy/internal/recover/handler.go#L17) 与 [system/http/negotiation](../../../backend/extensions/system/http/internal/negotiation/methods.go#L46-L48) 散落 **350+ 处硬编码简体中文与明文英文**，零多语言支持。 | **重新设计** | 全部迁移为“叶内 `internal/locales/*.json` + 请求语言投影”，并移除 `semantic_flow_test.go` 对 presenter 的豁免。 |
| **验证邮件模板与语言选择** | [verification/internal/mailcopy/embed.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/domains/identity/verification/internal/mailcopy/embed.go#L38-L106) 已通过 `platform/expression` 支持 9 语种 8 场景 HTML 邮件，但携带 `VERIFICATION_MAIL_EXPIRY_COPY=v1` 30 分钟谎报开关；[maillocale/choice.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/domains/identity/verification/internal/maillocale/choice.go#L12-L33) 大小写敏感且将彝语 `"ii"` 映射到 `"en"`。 | **局部重构** | 彻底清退 `maillocale` 畸形表与 30 分钟开关；接入全站统一 BCP-47 语言协商；增加 `text/plain` 备选段实现 `multipart/alternative` 邮件。 |
| **现有 `contracts/expression` + `platform/expression`** | [contracts/expression/compile.go](../../../backend/contracts/expression/compile.go#L35-L162) 与 [platform/expression/internal/catalog/resources.go](../../../backend/extensions/platform/expression/internal/catalog/resources.go#L21-L132) 面向 `html/template`/`text/template` 多布局富文档，要求每消费者拆出资源贡献单元 + 模板单元 + `Init` 取 `Scope`。 | **增量补齐（双轨分治）** | **不把 21 域短句塞进 `platform/expression`！** 在 `contracts/expression` 旁增设零全局注册表、零额外清单单元的纯标准库轻量消息目录 `Catalog`；`platform/expression` 仅专职服务富布局模板（邮件、未来通知、导出）。 |

---

## 二、极简无状态语言协商规范

### 2.1 标准 BCP-47 解析与零新增依赖边界

仓库 [backend/go.mod](../../../backend/go.mod#L40) 已直接引入 `golang.org/x/text v0.44.0`，而 [backend/contracts/go.mod](../../../backend/contracts/go.mod#L1-L5) 受架构守卫强制约束必须保持零第三方依赖。因此语言协商按模块边界极致切分：

1. **`platform/webpolicy`（唯一使用 `golang.org/x/text/language` 的位置）**：
   - 新增一个极薄的无状态 HTTP 中间件层 `locale`（如 `Order: 35`，位于 `cors` 之后、`request-timeout` 之前）；
   - 按严格优先级解析请求的语言偏好，产出**规范化、去重、带父链回退的不可变 BCP-47 标签切片**（如 `["zh-Hant-TW", "zh-Hant", "en"]`）；
   - 通过 `contracts/transport.WithAcceptedLocales(ctx, chain)` 注入请求上下文（复用 `contracts/transport` 既有上下文槽模式，符合 [thin_entry_test.go](../../../backend/tests/arch/thin_entry_test.go#L190-L191) 对业务叶禁止直调 `context.WithValue` 的红线）。
2. **`contracts/transport`（100% 纯标准库）**：
   - 仅暴露 `WithAcceptedLocales(ctx, []string)`、`AcceptedLocales(ctx) []string` 与不可变值语义，**零 `golang.org/x/text` 依赖、零 `kernel` 侵入、零业务用例感知**。

### 2.2 协商优先级与 `profiles` 持久偏好的清晰边界

| 优先级 | 来源 | 合法性与规范化规则 | 说明 |
|---|---|---|---|
| **1（最高）** | 显式请求覆盖参数 `?locale=<tag>`（或邮件/单次动作显式入参 `locale`） | 严格 `language.Parse` 合法 BCP-47（长度 ≤ 35 字符），非法则回落或对写参数返 `422` | 优先采用查询参数 `?locale=`（天然进入 HTTP/CDN 缓存键，不污染 `Vary` 列表）；仅在极少数无法带查询参数的非浏览器场景考虑允许显式入参。 |
| **2（标准）** | HTTP `Accept-Language` 请求头 | `language.ParseAcceptLanguage` 按 `q` 权重降序解析、大小写无关、BCP-47 规范化（`zh_TW` / `ZH-tw` → `zh-Hant-TW` → `zh-Hant`；`en-US` → `en-US` → `en`；**严禁 `"ii" → "en"`、`"tw"`/`"cht"` 等历史非标别名**） | 浏览器、新 `web`、新 `console` 及所有标准 HTTP 客户端的默认语言通道。 |
| **3（保底）** | 站点固定保底语言 **`en`**（已拍板决策 **D2**） | 常量 `en`，与全仓每个叶的基准词条文件 `locales/en.json` 一致 | 任何未声明语言偏好或偏好语种尚未翻译的请求，统一保底返回英文并写入 `Content-Language: en`。 |

**与 `profiles` 用户偏好（`locale` / `timezone` / `unitSystem`）的严格解耦边界**：
- **实时 HTTP 请求路径**：中间件 **绝不查库**读取 `profiles` 的 `user_settings`！原因有三：① 避免给全站每条请求强加一次数据库 RTT；② 严守四象限 DAG（`platform/webpolicy` 严禁依赖 `domains/identity/profiles`）；③ 保证反向代理与 CDN 缓存键可预测。正确协作流是：新 `web` / `console` 登录后从 `GET /api/v1/me`（或 `GET /api/v1/me/settings`）读取持久化的 `locale`、`timezone`、`unitSystem`，将其同步到客户端状态并在每次 API 请求中携带标准 `Accept-Language: <user.locale>`。
- **离线 / 异步服务端发起路径**（如定时摘要邮件、系统通知、异步报表导出）：因无实时 HTTP 请求，发送用例通过窄领域端口 `profiles.preferences@1` 显式读取目标用户的 `{Locale, Timezone, UnitSystem}`，传入叶内渲染器完成语言、时区与计量单位投影。
- **字段正名与强校验**：将 [profiles/internal/settings/patch.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/domains/identity/profiles/internal/settings/patch.go#L25-L26) 中的 `currentLocale` 正名为 `locale`（严格 BCP-47 校验）、`unitSystemType` 正名为 `unitSystem`（严格枚举 `metric` / `imperial`）、`timezone` 增加 IANA 时区合法性校验（`time.LoadLocation`）。

### 2.3 回退链算法与 HTTP 缓存 / `Vary` 纪律

- **规范化回退链展开**（例）：
  - 输入 `Accept-Language: zh-TW;q=0.9, ja-JP;q=0.8, en-GB;q=0.5`
  - 展开不可变候选链：`["zh-Hant-TW", "zh-Hant", "ja-JP", "ja", "en-GB", "en", "<default>"]`
  - 若 `Accept-Language: yue-Hant-HK` → `["yue-Hant-HK", "yue-HK", "yue", "zh-Hant", "<default>"]`（通过标准脚本/父级回退规则，不再硬编码大小写敏感 `switch`）。
  - **关键优势**：允许不同业务叶在增量翻译过程中各自持有不同数量的已翻译语种（例如基线强制 `en` + `zh-Hans`，某叶已补齐 `ja` 与 `zh-Hant`），匹配时各叶独立命中自身最贴近的语种，并把实际命中的标签准确写入响应头 `Content-Language`。
- **缓存与 `Vary` 铁律**：
  1. 凡响应体受协商语言影响的接口（含所有错误响应、`tags` 带 `displayName` 投影的接口、含 `meta.notice` 的响应），`Responder` 自动设置 `Content-Language: <matched-tag>` 并合并添加 `Vary: Accept-Language`（与 CORS `Vary: Origin` 共存不互相覆盖）；
  2. 私有/鉴权响应持续附带 `Cache-Control: no-store`；
  3. 业务域内部热读缓存（如 `videos` 的 `publicdetail` L1 缓存）**仅缓存 100% 语言无关的领域数据结构**，多语言提示只在 HTTP 边缘投影，杜绝按语种分裂缓存键导致内存膨胀。

---

## 三、核心架构取舍：公共层 vs 单叶自治（双轨分治设计）

```mermaid
flowchart TB
    subgraph Public["极窄公共层（零文案堆积、零全局字典）"]
        CT["contracts/transport<br/>AcceptedLocales(ctx) + ErrorEnvelope"]
        WP["platform/webpolicy<br/>BCP-47 中间件 + Responder(Content-Language/Vary)"]
        CEC["contracts/expression.Catalog<br/>纯标准库轻量词条编译与占位/复数格式化"]
        PE["platform/expression<br/>富布局多段模板编译与生命周期管理"]
    end

    subgraph Leaves["单叶自治资产（物理删叶 = 100% 净退）"]
        L1["普通 HTTP 业务叶（如 blocking / votes / avatars）<br/>自持 internal/locales/*.json (//go:embed)<br/>直调 Catalog —— 0 额外清单单元"]
        L2["平台横切叶（webpolicy / sessionguard / validation）<br/>各自自持 internal/locales/*.json<br/>仅渲染 http.* / auth.* / validation.*"]
        L3["富模板拥有叶（verification 邮件 / 未来通知与导出）<br/>贡献 expression.resources@1<br/>自持 HTML+Text 布局与多语言词条"]
    end

    WP --> CT
    L1 --> CEC
    L1 --> WP
    L2 --> CEC
    L3 --> PE
```

### 3.1 为什么拒绝“全仓统一走 `platform/expression`”？

| 评估维度 | 方案 A：全仓 21 域强塞进 `platform/expression`（**否决**） | 方案 B：**双轨分治**（轻量 `Catalog` + 富模板 `platform/expression`）（**采用**） |
|---|---|---|
| **清单单元膨胀税** | 每叶新增 `resources` + `templates` 2 个单元，21 叶共暴增 **+42 个单元**，`serverfull/profile.json` 膨胀 34% | **+0 个额外单元**！普通 HTTP 叶直接在既有 HTTP 单元内持有本叶 `Catalog` |
| **转义安全性** | `html/template` 会将 JSON 字符串中的 `'` / `&` / `<` 误转义为 `&#39;` / `&amp;` | 轨道 1（API JSON 短句）走纯 UTF-8 文本占位与复数格式化，无 HTML 实体污染；轨道 2（HTML 邮件/报表）走 `html/template` 上下文防 XSS 转义 |
| **注册期 I/O 红线** | 依赖 `Init` 阶段才可用，测试夹具搭建繁琐 | 轨道 1 `LazyCatalog(namespace, embedFS)` 在 `Register` 期零 `json.Unmarshal`（100% 过 [thin_entry_test.go](../../../backend/tests/arch/thin_entry_test.go#L178-L180)），同时由 `tests/arch` 与可选启动自检钩子全量提前编译校验 |
| **多人协作冲突** | 需要维护统一资源 ID 与额外 `profile.json` 选中项 | 增改词条/新语种只需编辑本叶 `internal/locales/*.json`，**零全局文件变更** |

### 3.2 轨道 1：叶内轻量消息目录（`contracts/expression.Catalog`）规范

每个 HTTP 业务叶（及 `webpolicy`/`sessionguard`/`validation` 三个平台叶）在其内部维护：

```text
domains/<group>/<leaf>/internal/locales/
├── embed.go          # //go:embed *.json + var Catalog = expression.LazyCatalog("<leaf>", files)
├── en.json           # 结构基准语种（权威 key 集合与占位符契约）
├── zh-Hans.json      # 简体中文（强制基线语种）
├── zh-Hant.json      # 繁体中文（按需或全仓基线）
└── ja.json           # 其他社区语种（可按叶渐进扩展，无需改动任何其他目录）
```

**词条文件极简格式（支持命名占位符与安全复数分支，零重型 ICU 第三方依赖）**：

```json
{
  "blocking.quota_exceeded": {
    "one": "Your block list has reached its limit of {limit} entry.",
    "other": "Your block list has reached its limit of {limit} entries."
  },
  "blocking.self_forbidden": "You cannot block yourself.",
  "blocking.invalid_regex": "The provided regular expression is unsafe or invalid."
}
```

- **纯标准库编译规则**：
  1. 字符串值表示单形态消息；对象值 `{"one": "...", "other": "..."}`（及未来按需扩展 `zero`/`few`/`many`）表示按显式整型参数（如 `count`/`limit`/`seconds`）选择复数形态（对于汉语/日语/韩语等无复数屈折语种，可直接写字符串或仅提供 `other`，校验器识别该语种无需强制分裂 `one`/`other`）；
  2. 占位符统一语法 `{paramName}`（仅允许 `[a-zA-Z][a-zA-Z0-9_]*`），编译期一次解析为不可变词法片段数组（字面片段 + 参数槽），运行时零正则开销、零分配拼装，且绝不执行任意模板函数调用（消除模板注入攻击面）；
  3. 编译期严格校验：所有键必须以本叶命名空间 `<leaf>.` 开头；所有语种键集与基准 `en.json` 完全一致；同一键在所有语种中引用的 `{paramName}` 集合必须 100% 相等；缺失或传入未声明参数在编译期/测试期立刻暴露。

### 3.3 轨道 2：富布局模板引擎（`platform/expression`）的克制演进

- **精准定位**：仅服务具备**多段排版、上下文 HTML 转义、长文档或跨通道呈现**的扩展（今日的 `identity/verification` 邮件，未来的站内通知摘要、数据导出报表）。
- **对 `identity/verification` 的具体瘦身与升级**：
  1. 彻底删除 `VERIFICATION_MAIL_EXPIRY_COPY`（`v1`/`v2` 切换）与静态 30 分钟谎报 `notice` 字段，只保留一套真实反映配置 TTL 的清晰有效期文案；
  2. 为 `verification.mail` 增加 `text` 纯文本布局程序，配合 `html` 布局同时产出 `Subject` + `TextBody` + `HTMLBody`，经 `integrations/maildelivery` 发送标准 `multipart/alternative` 邮件；
  3. 废弃 `verification/internal/maillocale/choice.go`，改用全站统一 BCP-47 规范化回退链从 9 份邮件语种包中择优匹配（并将 `zh-Hans-CN.json`/`zh-Hant-TW.json` 规范化为 `zh-Hans.json`/`zh-Hant.json`，同时向下自然匹配 `zh-CN`/`zh-SG`/`zh-TW`/`zh-HK`）。

### 3.4 `system/http` 路由级 404 / 405 / 501 的本地化闭环（零 DAG 倒挂）

当前 [system/http/internal/negotiation/methods.go](../../../backend/extensions/system/http/internal/negotiation/methods.go#L23-L50) 直接写明文 404/405/501。因四象限约束 `system` 不可 `requires` `platform`，采用与 `transport.http.layers@1` 完全一致的倒置贡献模式：
- `system/http` 声明可选单提供者接收槽 `transport.http.error-handler@1`（`cardinality: "0..1"`）；
- `platform/webpolicy` 向该槽贡献一个极薄回调，收到 `404`/`405`/`501` 时借助已运行的 `locale` 中间件上下文与 `webpolicy/internal/locales/*.json`（`http.not_found` / `http.method_not_allowed` / `http.not_implemented`）写出统一 JSON 错误信封；
- 若某独立极简发行不选 `platform/webpolicy`，`system/http` 无痛退回标准库纯文本响应，完美维持微内核与系统层独立可携带性。

---

## 四、全链路覆盖与多语言 UGC 内容边界

### 4.1 四类面向人出口覆盖矩阵

| 出口类型 | 归属机制 | 语言决定来源 | 时区 / 计量单位 | 当前状态 |
|---|---|---|---|---|
| **HTTP API 错误与操作提示** | 轨道 1（叶内 `Catalog` + `Responder`） | 实时请求 BCP-47 协商（`?locale=` → `Accept-Language` → 默认） | 响应时间戳统一 RFC 3339 UTC，由客户端按用户 `timezone` 呈现 | 覆盖全仓 20 HTTP 域 + 3 平台叶 |
| **交易型邮件（验证码等）** | 轨道 2（`platform/expression` + `maildelivery` multipart） | 请求协商语言（匿名/登录实时触发）或接收者 `profiles.preferences`（异步） | 相对时长按语言复数格式化 | `verification` 立即升级 |
| **未来站内通知 / 推送** | 轨道 1（短推）或轨道 2（邮件摘要） | 异步发送读取接收者 `profiles.preferences@1.Locale`；在线列表返回结构化 `eventType` + `params` + 按请求语言渲染 `summary` | 摘要时间按 `Timezone` 格式化 | **全景预留**（不建空包） |
| **未来数据导出报表（CSV/HTML/PDF）** | 轨道 2（`platform/expression` 独立导出叶） | 显式导出参数 `locale` → 发起者 `profiles.preferences@1` | 显式传入 `Timezone` 与 `UnitSystem` 格式化列头与数值 | **全景预留**（不建空包） |

### 4.2 系统 i18n 与多语言 UGC 内容（`video/tags`）的清晰划界

必须严格区分 **“系统界面/提示文案（i18n）”** 与 **“用户生成的多语言内容（Multilingual UGC）”**：

| 对比维度 | 系统 i18n（API 错误 / 邮件 / 系统提示） | 多语言 UGC（`video/tags`、未来多语言视频标题/字幕） |
|---|---|---|
| **存储与生命周期** | 静态开发者资产，随代码 `//go:embed` 在叶内 `internal/locales/*.json`，启动/编译期不可变 | 动态用户数据，持久化于数据库集合（如 `video_tags`），运行时由社区编辑演进 |
| **语种集合约束** | 严格遵循叶内目录与基线语种完备性门禁 | 接受**任意合法 BCP-47 语言标签**（经规范化，如 `ja`、`zh-Hans`、`en`、`ko`、`fr` 等），不限于系统界面已翻译语种 |
| **重构 `video/tags` 契约要点** | — | ① 废弃无校验 `lang` 字符串与 `isDefault`/`isOriginalTagName` 混乱布尔标志，改为 `{ tagId, defaultLocale, names: [{ locale, primaryName, aliases }] }`；<br>② 同一标签内 `locale` 规范化后不可重复；<br>③ 搜索废弃 ReDoS `$regex`，改安全规范化前缀/子串匹配；<br>④ 响应同时输出 `displayName` + `displayLocale`（按请求 `Accept-Language` 命中对应语种名，未命中则回落 `defaultLocale`）与完整 `names[]` 供编辑器使用。 |

---

## 五、`tests/arch` 全量 i18n 与反泄漏自动化守卫体系

为确保多人长期协作下零回归、零硬编码反弹、零缺译与零全局堆积，在 `backend/tests/arch/` 建立以下 5 道毫秒级静态自动化守卫（均纳入 L1 快反层）：

1. **缺译、多译与文件名规范守卫（`i18n_guard_test.go`）**：
   - 自动扫描全仓所有 `extensions/**/internal/locales/` 目录；
   - 校验所有文件名均为合法规范 BCP-47（如 `en.json`、`zh-Hans.json`），每个目录必须包含基线语种（`en.json`、`zh-Hans.json`）；
   - 校验同一叶内所有语种文件的键集与基准 `en.json` **100% 全等**（缺任意 1 条译文或留有无效旧键立即失败）。
2. **占位符与复数参数一致性守卫（`i18n_guard_test.go`）**：
   - 静态解析每个词条的 `{param}` 占位符集合，确保同一键在不同语种中引用的参数集合完全一致，杜绝译文漏写 `{limit}` 或拼错 `{limt}` 导致运行期缺参。
3. **命名空间防撞车与孤儿键 / 缺失键守卫（`i18n_guard_test.go`）**：
   - 校验叶内所有词条键均以本叶唯一命名空间 `<leaf>.` 开头（平台叶为各自保留前缀）；
   - 通过 Go AST 扫描该叶 `internal/` 代码中引用到的错误码/消息键常量，双向核对：① 代码引用的每个键都在本叶 `en.json` 中存在（零缺失键）；② `en.json` 中每个键都在本叶代码中被至少引用一次（零孤儿键）。
4. **传输层与业务层禁硬编码用户文案 + 内部报错零外泄守卫（升级 `semantic_guard_test.go` / `semantic_flow_test.go`）**：
   - 撤除 [semantic_flow_test.go](../../../backend/tests/arch/semantic_flow_test.go#L90-L92) 对 presenter 包的硬编码豁免；
   - 静态禁止 `domains/*` 与 `platform/{webpolicy,sessionguard,validation}` 向 HTTP 错误/提示结构体写入硬编码中文或自然语言字面量（必须经 `Catalog` / `expression.View` 渲染）；
   - 持续强化数据流分析，确保任意 `err.Error()` 绝无路径流入 `ErrorEnvelope.Message`、`Params` 或 `Details`。
5. **反全局多语言堆积与物理删叶净退守卫（`anti_pileup_test.go` + 升级 `domain_copy_removal_test.go`）**：
   - 静态禁止在 `contracts/`、`kernel/`、`extensions/internal/` 创建任何 `locales/` 目录或跨叶词条/错误码大表；
   - 物理删叶矩阵自动读取每个业务叶的 `internal/locales/en.json` 首个真实键（非 HTTP 叶读取单元 ID），删除该叶目录并冷构建幸存发行后，验证二进制中 **0 字节残留**。

---

[← 返回总览索引](README.md) · [← 上一篇：02 统一现代 API 规范](02-modern-api-spec.md) · [下一篇：04 单叶自治与公共层边界 →](04-leaf-autonomy-and-boundaries.md)
