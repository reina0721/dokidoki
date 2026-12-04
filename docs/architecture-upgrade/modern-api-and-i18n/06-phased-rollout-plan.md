# 06 · 分批可编译、可验证、可回滚演进实施计划

[← 返回总览索引](README.md) · [← 上一篇：05 测试体系重塑与分层验收](05-testing-and-arch-gates.md) · [下一篇：07 编号与社区玩法蓝图 →](07-playful-ids-and-community-mechanics.md)

为确保整个演进过程**每一批都独立可编译、独立通过定向验证、具备清晰单批 git revert 回滚边界，且仅在最终收官执行一次完整 L3 全量门禁**，全部实施切分为 **8 个正交批次（Batch 0 – Batch 7）**。

```mermaid
flowchart LR
    B0["Batch 0<br/>分层测试提速"] --> B1["Batch 1<br/>旧配置/指标/死代码清退"]
    B1 --> B2["Batch 2<br/>现代 API 信封、单 Cookie 与 BCP-47 底座"]
    B2 --> B3["Batch 3<br/>Identity 6 叶现代化"]
    B2 --> B4["Batch 4<br/>Library & 媒体 3 叶现代化"]
    B3 --> B5["Batch 5<br/>Community 4 叶现代化"]
    B4 --> B5
    B3 --> B6["Batch 6<br/>Video 5 叶现代化"]
    B4 --> B6
    B5 --> B7["Batch 7<br/>门禁收官、OpenAPI 拼装与 L3 放行"]
    B6 --> B7
```

> **并行研发红利**：Batch 2 底座落盘后，**Batch 3（Identity）与 Batch 4（Library）可由不同工程师完全并行推进；随后 Batch 5（Community）与 Batch 6（Video）也可完全并行推进**——各叶的路由、DTO、语义码、`internal/locales/*.json` 与 `openapi.yaml` 均严格封闭在各自叶目录内，多人协作零全局冲突！

---

## Batch 0：L1 / L2 / L3 分层测试工具链提速（零业务改动）

- **目标**：先打通秒级快反通道，避免后续 7 个批次被 30 分钟全量 `testgate` 拖垮。
- **精确改动范围**：
  - `backend/tools/go.ps1`（新增 `-Fast` 标志，允许单包迭代跳过 6 次 `extcatalog check`）；
  - `backend/tools/testgate/main.go`（新增 `-tier=l1|l2|l3` 与 `-pkgs`/`-run` 定向参数，L1 模式不强求 `DOKIDOKI_TEST_MONGODB_URI`）；
  - `backend/Taskfile.yml`（新增 `test-l1`、`arch-static` 任务，原 `verify`/`race` 语义不变）；
  - `backend/tests/arch/` 为 29 项冷构建测试增加 `if testing.Short() { t.Skip(...) }` 仅服务 `-short` 快反（L3 严禁传 `-short`）。
- **编译与回滚边界**：零生产代码变更；单批 revert 即完全恢复原脚本。
- **验收级别（L1 + L2）**：`go test ./tools/testgate ./tools/workspace` + 验证 `arch-static` 在无 Mongo 环境下 15 秒内全绿。

---

## Batch 1：清退旧部署配置桥、旧厂商监控壳与纯历史遗迹

- **目标**：率先卸载全仓所有不涉及 HTTP 契约破坏的全局兼容堆积物与纯垃圾叶，让后续批次在极度清爽的底座上施工。
- **精确改动范围**：
  - **彻底删除**：`backend/extensions/internal/deployment/`、`backend/contracts/infra/config/alias.go`、`backend/extensions/catalog/serverfull/config.go`、`backend/extensions/domains/site/greeting/`、`backend/extensions/domains/video/videos/legacy_search.go`（及 `store.go` 死注册函数）；
  - **按决策 D1 处理**：保留 `integrations/secretreader` 与 `contracts/infra/secrets`（维持 5 个中立集成目录全部有消费者），清除 `secretreader` 的 `selected.go`/`internal/deployment/`、`AWS_*`/`PREVIOUS_*` 别名及 `serverfull/config.go` 特例桥；移除 `admission.Secrets`（将在 Batch 2 完成 `domains/site/stagingsecrets` → 非 Cookie Bearer-Only `domains/site/secrets` 重写）；
  - **直读标准中立配置键**：删除 `system/{database,maintenance,observability}` 与全部 5 个 `integrations/{imageupload,videoupload,videosearch,maildelivery,secretreader}` 的 `selected.go`、`internal/deployment/inputs.go` 及 `extension.json` 全部 43 项 `PREVIOUS_*` 声明，内部 loader 直读标准键；精简 `contracts/infra/dependency/policy.go` 为单键 `LoadPolicy(s, key)`；移除 `system/config` 与各 `catalog/*/run.go` 对 `deployment` 的引用；
  - **清理 `system/observability`**：移除 `dependencyExportName`、`exportSignal`、`mongo_regex`、`smtp.send`/`mongo.transaction` 旧投影，移除硬编码 `"video.detail"` 改为注册期有界缓存指标槽；
  - **清理 `tests/arch` 历史白名单**：移除 `neutral_ports_test.go` 的 `historical*`/`previousSlot`、`ownership_test.go` 的 `TestLegacyConfigSelectorOwnership`、`imports_test.go` 对 `deployment` 的豁免；将 `domain_copy_removal_test.go` 幸存路由切换为 `domains.probes.http`（`/healthz`）；
  - 重生成受影响 `catalog/*/catalog_gen.go` 并更新 `.env.example`。
- **编译与回滚边界**：全仓 5 个进程与 6 份 profile 完整编译通过；独立批次可安全回滚。
- **验收级别（L1 + L2）**：6 份 `extcatalog check` + `system/*`、`integrations/*`、`catalog/*` 单测 + `tests/arch` 静态守卫 + 定向 `tests/compat`（`search_observation`/`query_work_metrics`/`dependency_policy`/`maintenance_command` 同步换标准键与中立指标断言）。

---

## Batch 2：现代 HTTP 协议底座、单 Cookie 认证、逻辑权限码与无状态 BCP-47 i18n 基础设施

- **目标**：一次落齐所有跨业务叶共享的极窄协议与无状态基础设施（仍保持零业务错误码、零全局译文堆积）。
- **精确改动范围**：
  - `backend/contracts/transport/`：新增 `Envelope[T]`、`ErrorEnvelope`、`PageMeta`、`Responder`、`PageQuery`、`WithAcceptedLocales`/`AcceptedLocales`、`Route.Permission`、`FallbackErrorHandler`、`openapi-base.yaml`；
  - `backend/contracts/infra/access/`：升级为 `Principal`、`SessionResolver`、`PermissionCheck`、`Guard`；
  - `backend/contracts/expression/`：保留富模板引擎，新增纯标准库 `Catalog` + `LazyCatalog(namespace, fs.FS)`（命名空间校验、键集与 `{param}` 一致性校验、无 HTML 污染的占位符与复数格式化）；
  - `backend/extensions/system/http/`：新增可选 `transport.http.error-handler@1` 接收槽，404/405/501 优先委派给注册的现代错误处理器；
  - `backend/extensions/platform/webpolicy/`：新增 `locale` 中间件（`golang.org/x/text/language` 解析 `?locale=` & `Accept-Language` 展开规范化回退链）；重构 `Responder`（带 `(w, r)` 消灭 `Requests` 锁表，自动输出 `Content-Language`、`Vary: Accept-Language`、`requestId`、400/413/500/503 JSON 错误）；CORS 补齐 `PUT`/`PATCH`；贡献 404/405/501 处理器；自持 `internal/locales/{en,zh-Hans}.json`（`http.*`/`admission.*`）；
  - `backend/extensions/platform/sessionguard/`：升级单 Cookie（`dokidoki_session`）+ `Authorization: Bearer` 抽取（含 **`RequireBearerOnly()`** 拒收 Cookie 模式）；固定五段正序管线（401 认证 → 403 CSRF → 403 权限码 → 422 解码 → 用例，绝不删 CORS 头）；自持 `internal/locales/{en,zh-Hans}.json`（`auth.*`）；
  - `backend/extensions/domains/site/secrets/`（原 `stagingsecrets` 按 D1 重写）：独立非 Cookie（`RequireBearerOnly()`）只读接口 `GET /api/v1/admin/secrets/{resource}` + RBAC `admin.secrets.read` + 强制 `audit.recorder` + `SECRET_RESOURCE_BINDINGS` 显式白名单 + `internal/locales/{en,zh-Hans}.json` + `openapi.yaml`；
  - `backend/extensions/platform/validation/`：补齐结构化字段错误转码辅助与 `internal/locales/{en,zh-Hans}.json`（`validation.*`）；
  - `backend/tests/arch/i18n_guard_test.go` 与 `anti_pileup_test.go` 首版上线（先护航平台层及后续迁入的每个业务叶）。
- **编译与回滚边界**：为保持平滑过渡，本批次可在 `webpolicy`/`sessionguard` 保留短期过渡旧方法并在 Batch 3–6 完成迁移后于 Batch 7 删除，确保 Batch 2 单独编译全绿且可独立回滚。
- **验收级别（L1 + L2）**：`contracts/...`、`platform/...`、`system/http/...` 全量单测 + `tests/arch` 静态守卫（含新 `i18n_guard` 与 `anti_pileup`）+ 平台级协议/语言协商/CORS/单 Cookie 集成测试。

---

## Batch 3：Identity 域 6 叶全面现代化（`accounts` / `verification` / `profiles` / `rbac` / `invitations` / `avatars`）

- **目标**：完成身份、认证、多设备会话、权限码 RBAC、个人资料/偏好设置、验证邮件与头像直传的全面现代化与多语言收口。
- **精确改动范围**：
  - **`accounts`**：多设备 `user_sessions` 表、单 Cookie `dokidoki_session` 登录/轮换/登出、Argon2id 密码升级（清退预哈希与 72 字节截断）、UUIDv7 `accountId` 与 `uid (int64)` 内外解耦并抽象 O(1) 跳跃 `UIDAllocator` / `IDJumpPolicy` 内存快照策略接口与定向改号入口（见[07 编号与玩法蓝图](07-playful-ids-and-community-mechanics.md#七架构师深度审视与关键修正约束)）、清理 `userDataBootstrapHint`/`"undefined"`/float64 `uid`；对外提供 `accounts.directory@1` 供 `profiles`/`rbac` 使用；自持 `internal/locales/*.json` 与 `openapi.yaml`；
  - **`verification`**：彻底清退 `VERIFICATION_MAIL_EXPIRY_COPY` 开关、`maillocale/choice.go`、`verificationCreatedDate` 唯一索引与客户端 `mailTemplate` 覆盖；接入标准 BCP-47 协商（缺省保底 `en`）+ `multipart/alternative`（HTML+纯文本）邮件 + `integrations/maildelivery` 多段升级；修复未开 2FA 覆盖 `purpose` bug；TOTP 恢复码纳入并发限流；自持 API `internal/locales/*.json` 与 `openapi.yaml`；
  - **`profiles`**：清退直读 `"user-auths"`/`"user-invitation-codes"` 与 `api.Row` 41 字段 BSON 壳；外键绑定 `accountId (UUIDv7)`；正名 `locale`（BCP-47 校验）、`timezone`（IANA 校验）、`unitSystem`（`metric|imperial`）、`privacy`（清 `privary`），增设无障碍/静默偏好 `reducedMotion: bool`；修复 `adminGetUserInfo` 先分页后 `$match`、`checkUsername` 矛盾布尔值、`adminEditUserInfo` 无法保留原名、`/me` 报错清 Cookie；提供 `profiles.cards@1` 与 `profiles.preferences@1`；合并 `http`+`view-http` 冗余单元；
  - **`rbac`**：从 URL 路径字符串权限升级为逻辑权限码模型；清退 `github.com/ggicci/httpin` 依赖、复制粘贴 bug、ReDoS `$regex`、0 结果报错、直读 `"user-auths"`；
  - **`invitations`**：清退 `KIRA-` 前缀、`isPending`、冷却期 `success:true` 怪癖（改为 `429` + `Retry-After`）、`_id` 裸吐，修正 `OperationOwner`；
  - **`avatars`**：升级为 `POST /api/v1/avatars/upload-sessions` 返回 `201 Created` 统一 `UploadGrant`。
- **编译与回滚边界**：6 个身份叶及 `serverfull`/`maildeliveryops`/`datamaintain` 完整编译；可与 Batch 4 并行。
- **验收级别（L1 + L2）**：先逐叶跑 L1 单叶单测 + `i18n_guard`；整批完成跑 `identity/*` 全部单测 + `extcatalog check` + 新身份/认证/RBAC/邮件多语言 `tests/compat` 定向套件。

---

## Batch 4：Library 与媒体资产 3 叶现代化（`assets` / `favorites` / `history`）

- **目标**：打通“多提供者 `assets.uses@1` 槽 + 统一 `UploadGrant`/TUS 1.0.0 + 强所有权校验”，彻底清退 `history` `$toInt` 崩溃陷阱与 ReDoS。
- **精确改动范围**：
  - **`library/assets`**：将 `assets.inventory` 改造为 `accepts: assets.uses@1` 多提供者槽（同步将 `profiles`/`feedgroups`/`videos` 改为 `contributes`）；统一以 `accountId` 记账；`Attach` 开启强所有权与用途校验（冒用返回 `403`）；补齐 `database.setup` 与 `maintenance.inspect` 索引；配合 `integrations/videoupload` 清退 `"Upload-Length": "NaN"`；
  - **`library/favorites`**：强枚举可见性、有序分页、统一创建/列表强类型 DTO、并发过载返回 `503` JSON、合并内部冗余单元、自持 `locales/*.json` + `openapi.yaml`；
  - **`library/history`**：清退 `$toInt` 崩溃陷阱、未转义 `$regex`、省略 `anchor` 抹空、`history.historical-day` 旧索引与 `naturalkey`；保留高性能分片合并观看缓冲（`HISTORY_WATCH_MODE`），统一 `PUT/GET /api/v1/me/history`，通过批量端口水合视频/作者信息（零跨集合 `$lookup`）；自持 `locales/*.json` + `openapi.yaml`。
- **编译与回滚边界**：独立编译，零改动 `community`/`video` 路由；可与 Batch 3 并行。
- **验收级别（L1 + L2）**：逐叶 L1 快反 → 批次 L2 跑 `library/*`、`integrations/{imageupload,videoupload}` 单测 + `asset_lifecycle`/`asset_transfer_capacity`/`watch_confirmation`/`list_budget` 定向验证。

---

## Batch 5：Community 域 4 叶现代化（`blocking` / `relationships` / `feedgroups` / `feed`）

- **目标**：根治社区域最臭名昭著的 4 个历史 Bug（`feedgroups` 删/审返 `success:false`、`feed` 先分页后排序、`blocking` off-by-one 与 `page<=0` 返全量、`relationships` 500 校验与重复边锁死），把 `community/feed` 净化为零数据库直连的纯编排叶。
- **精确改动范围**：
  - **`blocking`**：11 条碎片路由收敛为 3 条 RESTful 路由（`GET/POST /api/v1/me/blocks`、`DELETE /api/v1/me/blocks/{ruleId}`）；修复配额 off-by-one、未鉴权探测、`page<=0` 全量、`$toInt` 截断、多语言关键词支持（放行假名/韩文/Emoji/全角标点）；通过 `profiles.cards@1`/`tags.cards@1` 批量补全；合并内部冗余单元；
  - **`relationships`**：幂等 `PUT/DELETE` 关注/取关；补齐唯一复合索引与 `database.setup`；清除 `privary.*`、500 明文错误与粉丝文案 bug；先分页后经 `profiles.cards@1` 批量补全；
  - **`feedgroups`**：彻底修复管理员审/删返 `success:false`、0 命中静默成功、无序不分页、`naturalkey` upsert、封面 204 报错与鉴权分裂；补齐 `database.setup` 索引；统一封面 `UploadGrant`；
  - **`feed`**：改为消费 `videos.author-feed@1` + `profiles.cards@1`，彻底去除直连 MongoDB 与破损 `$facet`，清除多态 `isLonely` 字段；
  - 全 4 叶自持 `internal/locales/*.json` 与 `openapi.yaml`。
- **编译与回滚边界**：依赖 Batch 3 的 `profiles.cards@1`（与 Batch 6 的 `videos.author-feed@1` 窄接口可同时定义）；独立批次可回滚。
- **验收级别（L1 + L2）**：逐叶 L1 快反 → 批次 L2 跑 `community/*` 全部单测 + 定向社区契约与屏蔽策略测试。

---

## Batch 6：Video 域 5 叶现代化与 `naturalkey` 退场（`videos` / `tags` / `votes` / `comments` / `danmaku`）

- **目标**：完成核心视频域 5 叶的现代 REST/TUS 1.0.0 契约升级、多语言 UGC 标签重塑、弹幕补索引与全仓 `naturalkey` 退场。
- **精确改动范围**：
  - **`videos`**：修复 `/home` 先 `$limit` 后 `$sort`、`duration: -1` 绕过、`originalAuthor`/`originalLink` 漏吐、匿名详情缺赞踩统计、`DELETE` 无法删待审视频；分离观看记录副作用至 `POST /api/v1/videos/{videoRef}/views`；升级标准 TUS 1.0.0 `POST /api/v1/videos/upload-sessions` 与封面 `UploadGrant`；按 D4 落实 `videoUuid (UUIDv7)` 草稿/审核主键（管理审核/删除路径统一寻址 `{videoUuid}`，资产引用 `assets.references` 绑定 `videoUuid`）与过审/正式发布落号 `videoId (int64)` 解耦（补齐 Mongo **部分唯一索引** `{videoId: {$gt: 0}}`），清退硬编码 `9/42/.../114514` 跳号并抽象 O(1) 跳跃 `VideoIDAllocator` / `IDJumpPolicy` 与定向赋号接口（详见[07 编号与玩法蓝图](07-playful-ids-and-community-mechanics.md#七架构师深度审视与关键修正约束)）；ES 字段 `kvid` 正名为 `videoId` 并修复 `query_string` 安全分页；保留 `publicdetail` L1 缓存与 `videoindexworker`/`videoindexops` 修复账本；提供 `videos.resolver@1`、`videos.author-feed@1` 与 `videos.cards@1`；精简 17 个过度拆分单元；
  - **`tags`**：重塑多语言 UGC 模型（BCP-47 规范化 `locale`、`primaryName` + `aliases`、`Accept-Language` 投影 `displayName`）；修复 ReDoS（严守 `patterncheck` 安全检查或安全文本搜索）；清退历史 `objectID` 怪异解码；
  - **`votes`**：4 路由收敛为幂等 `PUT/DELETE /api/v1/videos/{videoRef}/vote`；合并双软删表为单表唯一 `(videoUuid, accountId)`；通过 `videos.resolver@1` 校验目标视频存在且已发布；清退浮点截断与过度拆分单元；
  - **`comments`**：修复事务回滚误报成功、正则查 `commentId`、读写键分裂、无上限分页、先 join 后分页、裸 ObjectID 入参与鉴权分裂；外键绑定 `videoUuid`/`accountId`，统一逻辑 `commentId`（UUIDv7），维护不可篡改单调递增值 `floor`（唯一复合索引 `(videoUuid, floor)`），删除评论同步清理关联投票；
  - **`danmaku`**：**补齐 `database.setup`（`(videoUuid, timeSeconds)` 索引）与 `maintenance.inspect`**；外键绑定 `videoUuid`/`accountId`；增加 `text` 长度上限；改为按播放 `timeSeconds` 分段有界返回；清除重复 `UUID`/`uuid` 与 `fontSize` 兼容投影；
  - **正式删除 `backend/contracts/infra/naturalkey/`**（最后一个消费者在 Batch 4/5 均已退清）；
  - 全 5 叶自持 `internal/locales/*.json` 与 `openapi.yaml`。
- **编译与回滚边界**：5 个视频叶与 `videoindexworker`/`videoindexops`/`datamaintain`/`serverfull` 全量编译；独立可回滚。
- **验收级别（L1 + L2）**：逐叶 L1 快反 → 批次 L2 跑 `video/*`、`integrations/videosearch` 单测 + `video_detail_revision`/`video_reconciliation`/`video_repair_release` 定向验证。

---

## Batch 7：全量门禁收紧、OpenAPI 拼装器、运维工具对齐与一次性 L3 终验放行

- **目标**：移除 Batch 2 过渡兼容代码，拉满所有自动化架构守卫与全新现代 API/i18n 契约测试，完成运维辅助工具与活文档对齐，执行**唯一一次完整 L3 放行门禁**。
- **精确改动范围**：
  - 彻底清除 `webpolicy`/`sessionguard` 过渡旧方法，收紧 `semantic_guard_test.go`（全面取消 presenter 硬编码豁免）、启用完整 `i18n_guard_test.go`、`modern_api_guard_test.go`、`anti_pileup_test.go`、`quadrant_graph_test.go`（`afterIfSelected`）与动态化 `domain_copy_removal_test.go`；
  - 为 `backend/tools/extcatalog` 补齐 `openapi` 拼装子命令并验证 `serverfull` 拼装 OpenAPI 3.1 与 100% 注册路由 1:1 匹配；
  - 完成 `backend/tests/compat/` 全新现代 API + 多语言协商 + 媒体上传契约测试闭环，彻底删除旧 `testdata/wire/*.json`；
  - 对齐 `backend/tools/retentionviews/views.json`、`backend/tools/recoverydrill/` 与活文档索引 `docs/architecture-upgrade/README.md`；
  - 执行 `go mod tidy` 验证 `ggicci/httpin` 彻底清退（`aws-sdk-go-v2/*` 因决策 D1 保留 `integrations/secretreader` 而继续隔离保留于该集成内）。
- **终验放行（一次性 L3 全量门禁）**：
  1. `.\backend\tools\go.ps1 --task verify`（3 模块 `vet` + 6 发行 `extcatalog check` + 全量无缓存 `testgate` 含 20+ 叶物理删除冷构建矩阵，零跳过）；
  2. `.\backend\tools\go.ps1 --task race`（`CGO_ENABLED=1` 全量竞态检测）；
  3. `.\backend\tools\go.ps1 --task release-audit`（双架构构建 + `govulncheck` + CycloneDX SBOM + 许可证核验）；
  4. `node --test backend/tools/doccheck/check.test.mjs && node backend/tools/doccheck/check.mjs`（0 断链、0 锚点错、0 越界行号）。

---

## Phase 2 延伸路线：热插拔高可玩性社区玩法扩展叶（Batch 7 之后按需启程）

在 Batch 7 完成现代 API、全量 i18n、单叶自治与 L3 放行门禁后，基于 Batch 3/Batch 6 预留的 `accountId`/`videoUuid` 解耦地基与策略化发号接口，可零侵入地逐叶接入三枚完全独立的高可玩性业务叶（详见[07 高可玩性编号体系与社区玩法蓝图](07-playful-ids-and-community-mechanics.md#五微内核四象限落盘路径零污染核心域--删叶-100-净退)）：

- **`domains/community/vanity`**：靓号金库、可视化号段/规律拦截规则、发号策略动态配置、认领券、定向换号/颁号与 `@handle`/虚荣短链；
- **`domains/community/playgrounds`**：跨能力三层玩法引擎（Trigger × Rule × Effect）、成就博物馆与全球顺位证书号、全站共创进度条、无代码 ARG 站内寻宝编排与实时观战漏斗、口令空投、踩楼抽奖与时空胶囊；
- **`domains/site/atmosphere`**：站长节庆/愚人节定时剧本、全站皮肤/点赞粒子/进度条小人/神秘数字路由配置、灰度预览白名单与一键熔断。

---

[← 返回总览索引](README.md) · [← 上一篇：05 测试体系重塑与分层验收](05-testing-and-arch-gates.md) · [下一篇：07 编号与社区玩法蓝图 →](07-playful-ids-and-community-mechanics.md)
