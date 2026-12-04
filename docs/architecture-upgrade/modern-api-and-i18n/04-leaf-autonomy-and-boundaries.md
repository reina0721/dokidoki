# 04 · 多人协作单叶自治解剖结构与公共层瘦身边界

[← 返回总览索引](README.md) · [← 上一篇：03 全量 i18n 与表达架构](03-decentralized-i18n-expression.md) · [下一篇：05 测试体系重塑与分层验收 →](05-testing-and-arch-gates.md)

检验这套后端架构能否扛住未来多人长期并行演进的终极标尺只有一句话：**一位新同事只需打开 `backend/extensions/domains/<group>/<leaf>/` 这一个目录，就能完整理解该业务域的接口、语义、错误码、多语言文案、存储与测试，并能独立完成开发、定向验证与合并上线——全程零触碰全局公共文件，零与他人产生合并冲突；物理删除该目录即可 100% 干净退场。**

---

## 一、现状耦合与样板税实证诊断

通查 42 个扩展叶与 `contracts/`、`platform/`、`system/` 的真实交互密度后，识别出 **5 类破坏单叶自治或推高多人维护心智税的真实瓶颈**：

1. **显性全局堆积物**：
   - [extensions/internal/deployment/](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/internal/deployment/deployment.go#L5-L71)（43 项旧配置键 + 7 个旧扩展名）与 [serverfull/config.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/catalog/serverfull/config.go#L27-L50)（硬编码检查 `domains.stagingsecrets.http`）。
2. **反向扇入硬编码（直接破坏删叶自治）**：
   - [domains/library/assets/extension.json](../../../backend/extensions/domains/library/assets/extension.json#L81-L94) 的 `domains.assets.inventory` 显式写死了 3 个业务域依赖（`assets.uses-profiles`、`assets.uses-feedgroups`、`assets.uses-videos`）：新增资产消费叶或删除 `feedgroups` 都被迫改 `assets`；
   - [system/observability/internal/metrics/registry.go](../../../backend/extensions/system/observability/internal/metrics/registry.go#L80) 与 [labels.go](../../../backend/extensions/system/observability/internal/metrics/labels.go#L31-L32) 在系统层硬编码了 `"video.detail.evicted_bytes"` 与 `"video.detail"` 业务域字面量。
3. **跨叶隐性 MongoDB 集合直读耦合（9 个业务域存在）**：
   - **高危跨集合读取**：`profiles`（[join_sources.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/domains/identity/profiles/internal/store/join_sources.go#L12-L56)）与 `rbac`（[subjects.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/domains/identity/rbac/internal/store/subjects.go#L26)）直接查询 `accounts` 的核心安全凭据集合 `"user-auths"`；
   - **常规资料/标签/视频/屏蔽联查**：`blocking`、`feed`、`relationships`、`history`、`videos`、`comments`、`danmaku` 直接 `$lookup` 或查询他叶集合 `"user-infos"`、`"video-tags"`、`"videos"`、`"blocklists"`；且多叶在 `api/` 之外通过鸭子类型反射方法（`AccountAbsent() bool`、`AccountLockReason() string`、`PrivacySettingsAbsent() bool`）隐式耦合错误语义。
4. **内部单元过度拆分税**：
   - 全仓 21 个业务域共计 **124 个声明单元**（单 `videos` 就占 17 个单元含 7 个仅限本叶内部消费的能力，`verification` 13 个，`accounts`/`profiles` 各 11 个，`blocking` 8 个，`votes` 4 条小路由竟拆成 6 个单元）。这些内部拆分多数源自历史架构测试中从外部硬拆叶内存储的夹具需求，导致日常修改单个业务叶需同时维护多份绑定结构体与大量 `profile.json` 选中项。
5. **跨叶重复样板代码税**：
   - 全部 20 个 HTTP 业务叶各自重复抄写 `JSON`、`Cookies`、`Guard`、`Subject` 接口、`communityPageSize` 分页解析、`objectID` JSON 解码器、`0xff` 原始 JSON 哨兵、`struct{ Iface }{impl}` 缩窄包装器；`comments` 与 `danmaku` 逐字节复制 `visibility.go`/`project.go`/`mayPost`。

---

## 二、标准“单叶自成一体”内部解剖规范与开发心智模型

### 2.1 单叶目录解剖蓝图

```text
backend/extensions/domains/<group>/<leaf>/
├── extension.json              # 精简 manifest v2（仅按真实发行切面或跨叶能力拆分单元）
├── extension.go                # 极薄装配入口（仅做参数校验、构造委派与贡献提交）
├── openapi.yaml                # 本叶独有的 OpenAPI 3.1 路径/Schema/错误码片段（HTTP 叶必备）
├── api/                        # 【可选】跨叶窄公开语义契约（仅当有他叶真实消费时建立；100% 语言无关、传输无关、零 BSON/HTTP 类型）
└── internal/                   # 完全私有的深度自治实现（禁止他叶导入）
    ├── <domain>/               #   纯业务逻辑、状态机、强类型结果与本叶语义错误码（100% 语言无关、不碰 net/http 与数据库驱动）
    ├── locales/                #   本叶独有全部多语言词条（embed.go + en.json + zh-Hans.json + ...，仅含 <leaf>.* 键）
    ├── transport/              #   现代 HTTP 路由、强类型 Request/Response DTO、将本叶语义投影为 Envelope + 本地化 message
    ├── store/                  #   本叶私有 Mongo 持久化、setup 索引与 maintenance 动作（物理 _id 严禁漏出本包）
    └── <special>/              #   【按需】如 verification/internal/mailcopy/（富邮件布局）或 videos/internal/publicdetail/（热读缓存）
```

> **反过度拆分原则**：简单叶（如 `avatars`、`favorites`、`danmaku`）无需为每层硬建 10 个子文件，每个目录保持 1–3 个内聚文件即可；复杂叶（如 `videos`、`accounts`、`verification`）按内聚业务子能力组织 `internal/` 子包。

### 2.2 `extension.json` 单元拆分克制红线

**何时允许在一个业务叶内拆分多个单元？仅限以下 3 种客观原因**：
1. **跨发行选集隔离**：例如 `datamaintain` 只需选中 `index-inspections`/`repair`/`retention`，`videoindexworker` 只需选中 `index-worker`，不能把 HTTP 路由和路由依赖拉进后台任务进程；
2. **独立对外提供跨叶能力**：例如 `accounts.subject` 被 13 个叶依赖，`videos.posting-author` 被 `comments`/`danmaku` 依赖，拆分出只读/轻量能力单元可避免循环依赖并缩小最小可编译闭包；
3. **明确的可选开关能力**：如 `probes.require-writer` 可按部署场景独立选配。

**何时禁止拆分？** 仅在本叶内部由 `store` 传给同叶 `http`、没有任何其他发行或他叶独立消费的能力（如 `votes.read-store`/`votes.write-store`、`danmaku.read`/`danmaku.write-store`、`blocking.mutations`/`blocking.list`/`blocking.http`/`blocking.list-http`、`profiles.http`/`profiles.view-http`），一律在对应改造批次中**收口合并**，预计可把 21 域总单元数精简约 **30%–35%**，大幅减轻 `extension.json` 与 `profile.json` 维护负担。

---

## 三、公共层瘦身与解耦清单（克制增删红线）

### 3.1 公共层精准瘦身（彻底删除清单）

| 删除目标 | 类型 | 瘦身收益 |
|---|---|---|
| `backend/extensions/internal/deployment/` | 整包删除 | 清除 43 项 `PREVIOUS_*` 全局映射表、7 个旧扩展名与终端日志重写器 |
| `backend/contracts/infra/config/alias.go` | 整文件删除 | 清除双读别名工具 |
| `backend/contracts/infra/naturalkey/` | 整包删除 | 清除历史 12 字节确定性 ObjectID 生成器 |
| `backend/extensions/catalog/serverfull/config.go` | 整文件删除 | 清除发行层针对 `stagingsecrets` 的硬编码特例 |
| `backend/extensions/domains/site/greeting/` | 整叶删除 | 清除 `/02/koa/hello` 历史遗迹 |
| `backend/extensions/domains/site/stagingsecrets/` → 重塑为 `domains/site/secrets/`（决策 **D1**） | 重写替换 | 清除高危浏览器 Cookie 泄密接口与 `SERVER_ENV` 缺省启用逻辑，保留 `integrations/secretreader`（5 个中立集成目录全部有真实消费者）与 `contracts/infra/secrets`，提供独立 Bearer-Only 只读密钥能力；同步退役不再需要的 `admission.Secrets` |
| `github.com/ggicci/httpin`（`backend/go.mod`） | 依赖移除 | 仅 `rbac` 2 条 GET 路由使用，以标准查询解析替代 |
| 8 个系统/集成叶的 `selected.go` + `internal/deployment/inputs.go` | 16 文件删除 | 含 `integrations/secretreader` 在内全部系统/集成叶直读干净中立配置键，消除双层翻译壳 |
| `domains/video/videos/legacy_search.go` | 整文件删除 | 生产零调用死代码 |

### 3.2 公共层克制新增与演进边界（绝不放业务资产）

| 公共包 | 允许沉淀的极窄协议（全部纯标准库、零业务错误码、零译文） | 严禁放入的内容 | 裁决 |
|---|---|---|---|
| `contracts/transport` | ① `Envelope[T]`、`ErrorEnvelope`、`ErrorBody`、`FieldError`、`PageMeta`；<br>② `Responder` 极窄接口（`OK`/`Created`/`NoContent`/`Error`/`Decode`）与标准分页/游标解析器 `PageQuery`；<br>③ `WithAcceptedLocales` / `AcceptedLocales` 只读上下文槽；<br>④ `Route.Permission` 逻辑权限码字段；<br>⑤ `FallbackErrorHandler` 槽类型（供 `webpolicy` 向 `system/http` 贡献 404/405/501 JSON）。 | 任何具体业务错误码常量、业务 DTO、多语言译文、第三方依赖 | **增量补齐** |
| `contracts/infra/access` | `Principal{AccountID, UID, SessionID}`、`SessionResolver`、`PermissionCheck`、`Guard` 窄接口（消除 20 叶重复抄写 `Guard`/`Subject` 样板）。 | 任何 Cookie 细节、HTTP 响应文案、角色名硬编码 | **重新设计** |
| `contracts/expression` | 保留既有富模板 `Resource`/`Definition`/`View`/`Compile`；**新增**纯标准库轻量消息目录 `Catalog` + `LazyCatalog(namespace, fs.FS)` + 占位符/复数编译校验器。 | 任何业务文案文件、全局静态 `map` 注册表、`golang.org/x/text` 依赖 | **增量补齐** |
| `platform/webpolicy` | 新增无状态 BCP-47 `locale` 中间件（`Order: 35`，使用已有 `golang.org/x/text/language`）；升级 `Responder`（带 `(w, r)` 消灭 `Requests` 锁表）；补齐 CORS `PUT`/`PATCH`；贡献 404/405/501 本地化 JSON 处理器；自持 `webpolicy/internal/locales/*.json`（仅 `http.*`/`admission.*`）。 | 任何业务域错误文案、数据库访问 | **局部重构** |
| `platform/sessionguard` | 升级单 Cookie（`dokidoki_session`）+ 可选 Bearer 抽取；固定五段正序管线（认证→CSRF→权限码→校验→用例）；自持 `sessionguard/internal/locales/*.json`（仅 `auth.*`）。 | 5 枚旧 Cookie、`DecimalPrefix`、原始 URL 路径匹配、删 CORS 头 | **重新设计** |
| `platform/expression` | 保持极薄的富模板资源收集与 `Init` 编译职责，**绝不扩权收编 API 短句**。 | 任何 API 短句词条、集中翻译表 | **保持现状** |
| `platform/validation` | 保留通用结构体校验引擎，补充结构化字段校验错误转码辅助，自持 `validation/internal/locales/*.json`（仅 `validation.*`）。 | 业务专属验证文案 | **增量补齐** |

### 3.3 四项关键跨叶结构解耦方案

1. **`library/assets` 多提供者贡献槽改造（根治扇入耦合）**：
   - 将 `domains.assets.inventory` 从硬编码 `requires: [assets.uses-profiles, assets.uses-feedgroups, assets.uses-videos]` 改为 `accepts: [{ slot: "assets.uses", major: 1, afterContributors: true }]`；
   - `profiles`、`feedgroups`、`videos` 各自向 `assets.uses@1` 贡献本叶盘点读者。自此**新增第 4 个资产域或物理删除任意资产域，均零修改 `library/assets`**！
2. **`system/observability` 去除业务域硬编码**：
   - 删除 [registry.go](../../../backend/extensions/system/observability/internal/metrics/registry.go#L80) 与 [labels.go](../../../backend/extensions/system/observability/internal/metrics/labels.go#L31-L32) 中硬编码的 `"video.detail"` 指标白名单，改为由 `videos` 在装配期通过通用有界注册方法（如 `RegisterReadCache("video.detail")`）声明；删掉 `videos` 后系统层零残留。
3. **9 个业务域跨集合 MongoDB 直读的分级治理**：
   - **必须彻底消灭的跨集合直读（改为窄 `api/` 批量/查询端口）**：
     - `profiles` 与 `rbac` 严禁直读 `accounts` 的 `"user-auths"` → 统一走 `accounts.directory@1` 窄只读端口（仅暴露必要非敏感字段，绝不暴露密码哈希与会话令牌）；
     - `community/feed` 严禁直读 `"videos"` 与 `"user-infos"` → 消费 `videos.author-feed@1` 窄端口，使 `community/feed` 彻底进化为**零数据库直连的纯编排叶**；
     - `blocking`、`relationships`、`comments`、`history`、`videos` 在主集合**先完成 `$match → $sort → $skip/$limit`（裁剪至 ≤ 100 条 ID）**后，通过窄批量端口 `profiles.cards@1`（`BatchByAccountIDs`）、`tags.cards@1`、`videos.cards@1` 与 `blocking.visibility@1` 做单次 `$in` 批量补全（单页 ≤ 100 ID 耗时 < 2ms），彻底消灭跨集合 `$lookup` 与鸭子类型错误嗅探（`AccountAbsent()`/`AccountLockReason()`），同时自然修复 4 处“先 join 后分页”历史大 Bug！
   - **保留的只读逃生阀**：若未来确有超大规模不可拆分的跨集合统计投影，仍必须走 `internal/projection` 并通过 [projection_ownership_test.go](../../../backend/tests/arch/projection_ownership_test.go) 的只读静态证明。
4. **补齐缺失数据库索引（消灭全表扫描隐患）**：
   - 为 `video/danmaku`（`(videoUuid, timeSeconds)`）、`community/feedgroups`（`(creatorAccountId, createdAt)`、唯一 `groupId`）、`community/relationships`（唯一 `(actorAccountId, targetAccountId)` 与反向索引 `(targetAccountId, createdAt)`）、`library/assets`（`reservations` 与 `references` 索引）、`video/videos`（**部分唯一索引** `{videoId: {$gt: 0}}` 支撑未落号草稿 `videoUuid`）补齐标准 `database.setup` 与 `maintenance.inspect` 单元。
5. **全站内部关系外键不可变铁律（配合 D4 编号体系）**：
   - 跨叶持久化外键与引用关系**一律绑定不可变主键 `accountId (UUIDv7)` 与 `videoUuid (UUIDv7)`**，严禁把可变对外展示号（`uid`、`videoId`）当作跨叶存储外键；对外响应按需经 `profiles.cards@1` / `videos.cards@1` 水合展示。同时为未来 Phase 2 扩展预留严格防环原则：任何既向核心域注入策略又读取核心域目录的扩展叶（如 `domains/community/vanity`）必须按依赖方向拆分为纯策略单元与 HTTP 管理单元，详见[07 编号与玩法蓝图](07-playful-ids-and-community-mechanics.md#七架构师深度审视与关键修正约束)。

---

## 四、四环打通与反全局堆积红线检验矩阵

| 架构环 | 本轮演进落地机制 | 自动化校验落点 |
|---|---|---|
| **环 1：清单与 SPI 声明** | 所有叶统一 `manifest format 2`；新增 `transport.http.error-handler@1` 与 `assets.uses@1` 贡献槽；精简各叶非必要内部拆分单元；清退 43 项 `PREVIOUS_*` 配置声明。 | `extcatalog check` + `named_production_test.go` + `quadrant_graph_test.go`（补齐 `afterIfSelected` 校验） |
| **环 2：静态具名绑定生成** | 6 份 `profile.json` 同步精简并重生成 `catalog_gen.go`；新增 `extcatalog openapi` 按选集拼装各叶 `openapi.yaml`。 | `closure_test.go` + `capability_layout_test.go` + OpenAPI 1:1 路由一致检查 |
| **环 3：宿主生命周期与运行态** | `webpolicy` 挂载无状态 `locale` 中间件与 404/405 兜底；`sessionguard` 严格五段正序执行；叶内 `Catalog` 启动/运行期零外部 I/O；`platform/expression` 仅编译富模板。 | `thin_entry_test.go` + 独立进程启动与优雅排空验收 |
| **环 4：自动化守卫与契约验收** | 零全局堆积守卫 + 缺译/孤儿/占位符/前缀守卫 + presenter 禁硬编码 + 动态物理删叶零残留证明 + 全新现代 API & 多语言契约测试套件。 | 见[05 测试体系重塑与分层验收](05-testing-and-arch-gates.md) |

---

[← 返回总览索引](README.md) · [← 上一篇：03 全量 i18n 与表达架构](03-decentralized-i18n-expression.md) · [下一篇：05 测试体系重塑与分层验收 →](05-testing-and-arch-gates.md)
