# 全新现代 API、去中心化全量 i18n 与单叶自治演进方案

**规划审阅版（未改动任何源码）。** 本专题以当前仓库工作树真实源码为唯一事实源，面向“彻底告别原 TypeScript（KIRAKIRA）老网页、老控制台及旧部署兼容包袱、配套 `web` 与 `console` 完全重做、面向多人长期并行演进”的新阶段，给出全仓历史包袱清退底账、无全局堆积物的现代 HTTP/API 协议规范、去中心化单叶自治的全量 i18n 与表达架构、多人协作单叶自治结构及公共层瘦身边界、测试门禁重塑，以及可逐批验证与回滚的实施路线图。

> **既有文档边界**：本专题全部新文档独立沉淀于 `docs/architecture-upgrade/modern-api-and-i18n/`，不改动既有不可变历史归档（`01-current-state/`、`foundation-review/`、`community-evolution/`、`capability-semantics/` 与 `docs/distill-spec.md`）。

## 一、最高前提与三条工程铁律

1. **彻底卸掉历史逐字节兼容枷锁**：新 `web` 与新 `console` 将完全基于现代契约重做，原 TS 后端与旧前端残留的协议怪癖、旧配置双读桥、旧厂商监控投影、Mongoose 物理字段外泄和旧契约锁死断言全部按事实清退，仅保留仍有真实产品与工程价值的业务语义及高可靠底座。
2. **规则统一、资产分散、多人并行零冲突、删叶即净退**：
   - **灵魂拷问一（多人零冲突）**：两位工程师分别修改两个不同业务扩展的路由、语义错误码或新增/编辑多语言文案时，**绝对不需要同时修改任何全局公共文件**。
   - **灵魂拷问二（物理删叶净退）**：物理删除任意一个 `backend/extensions/domains/<group>/<leaf>/` 目录后，该叶的路由、DTO、语义错误码、全部多语言词条/模板与契约片段 **100% 自动净退，无任何残留字节或悬挂引用**。
   - 保持现有微内核三 Go 模块（`kernel` / `contracts` / `backend`）与四象限（`system` / `integrations` / `platform` / `domains`）顶层骨架不变；绝不引入第二数据库引擎、无消费者空包或过度框架税；全链路满足“四环打通”（清单/SPI 声明 → 静态具名绑定生成 → 宿主生命周期启动验证 → `tests/arch` 与 `tests/compat` 自动化守卫）。
3. **严格分层测试纪律**：区分 **L1（单叶/单功能快反，无 Mongo 优先、秒级）**、**L2（单批次影响面验证，分钟级）** 与 **L3（最终收官一次性全量 `verify` + `race` + `release-audit` + `doccheck` 门禁）**，杜绝小改动触发全量空转。

## 二、专题文档导航（正交拆分 · 双向互链）

| 序号 | 专题文档 | 核心职责与可作出的架构决策 |
|---|---|---|
| 01 | [全仓原 TS / KIRAKIRA 历史包袱清退底账](01-legacy-debt-ledger.md) | 按配置兼容桥、监控旧壳、平台/HTTP 守卫、21 个业务域、测试与工具基线五个维度逐项列证，给出六态裁决，清晰区分“纯历史垃圾”与“保留业务语义重写干净契约”。 |
| 02 | [统一现代 HTTP / API 协议规范（无全局堆积物）](02-modern-api-spec.md) | 确定 `/api/v1` 资源路由、标准 HTTP 状态码、极简成功/错误双轨信封（`code`+`params`+`message`）、叶级命名空间防撞车、统一分页/排序/空值/时间/逻辑 ID、单 Cookie 会话与认证优先顺序、统一媒体直传/TUS 1.0.0 契约，以及面向新 `web`/`console` 的去中心化 OpenAPI 3.1 拼装方案。 |
| 03 | [去中心化全量 i18n 与表达架构](03-decentralized-i18n-expression.md) | 确立无状态 BCP-47 语言协商（与 `profiles` 偏好边界及 `Content-Language`/`Vary` 缓存纪律）、论证并落地“轻量叶内消息目录 + 富模板 `platform/expression` 双轨分治”、全链路出口覆盖（API/邮件/未来通知与导出）、多语言 UGC（`video/tags`）边界与 `tests/arch` 自动化多语言守卫。 |
| 04 | [多人协作单叶自治解剖与公共层瘦身边界](04-leaf-autonomy-and-boundaries.md) | 确立单叶内部标准解剖与单元拆分克制原则，清点并清理跨集合隐性 Mongo 耦合、`assets.inventory` 硬编码扇入、`observability` 领域硬编码及接口样板税，明确公共层增删红线与四环打通检验矩阵。 |
| 05 | [测试体系重塑与 L1 / L2 / L3 分层验收规程](05-testing-and-arch-gates.md) | 给出 `tests/compat` 升级为全新现代 API 与多语言验收套件的蓝图、`tests/arch` 升级守卫清单，以及 `tools/testgate`、`Taskfile.yml` 与 `go.ps1` 的 L1/L2/L3 分层运行规程。 |
| 06 | [分批可编译可回滚实施计划](06-phased-rollout-plan.md) | 将全套升级拆解为 Batch 0 至 Batch 7 共 8 个独立可编译、可定向验证、可安全回滚的实施批次，逐批锁定文件范围、回滚边界与 L1/L2/L3 验收门槛。 |
| 07 | [高可玩性编号体系与社区玩法蓝图](07-playful-ids-and-community-mechanics.md) | 确立纯数字/双轨可逆短码/混合语义顺位/UUIDv7 编号矩阵与内外主键解耦基石，给出跨能力可组合玩法引擎（Trigger × Rule × Effect）、站长造物主控制台配置玩法、用户沉浸式探索体验与 Phase 2 热插拔扩展叶落盘路径。 |

## 三、全仓真实基线与七项关键实证发现（含对初步假设的修正）

直接通查仓库源码（42 个生产扩展叶、154 个声明单元、6 份发行 `profile.json`、21 个业务域叶、111 条冻结 HTTP 路由、45 份 `tests/compat`、48 份 `tests/arch`）后，得出以下七项决定设计走向的一手证据：

1. **业务用例层已完成语言无关化且全仓零 `err.Error()` 外泄（实证利好）**：
   - 通查全部 21 个业务域所有非测试 `.go` 文件证实：内部技术报错 `err.Error()` 已被完全拦在边界之内（0 处直泄到 HTTP 响应），且几乎所有业务用例包（`internal/<usecase>`）已经输出强类型状态枚举与哨兵错误，硬编码中文文案已自然收口于各叶传输层（`internal/http` / `internal/httpapi`）及平台层（[sessionguard/permit.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/platform/sessionguard/internal/guard/permit.go#L62-L124)）。
   - 这意味着升级全量 i18n **不需要推翻重做业务用例核心**，只需收紧现有 [semantic_flow_test.go](../../../backend/tests/arch/semantic_flow_test.go) 取消对 presenter 的豁免，并将传输层硬编码字符串替换为叶内 `internal/locales/*.json` 投影即可。
2. **绝不能将 21 个业务域的 API 短句全部塞进 `platform/expression`（反对重框架税的独立证伪）**：
   - 核查 [contracts/expression/compile.go](../../../backend/contracts/expression/compile.go#L35-L162) 与 [verification/extension.json](../../../backend/extensions/domains/identity/verification/extension.json) 后可见：现有 `platform/expression` 采用“资源贡献单元 + 消费模板单元（带 `unitSink`）+ `Init` 阶段取 `Scope` + `html/template`/`text/template` 布局程序”模型，专为多段 HTML/邮件富模板设计。
   - 若强迫 21 个业务域都为 5–20 条 API 错误短句接入 `platform/expression`，会凭空增加 **42 个清单单元**，且 `html/template` 会把 JSON 文本中的撇号/符号错误转义为 HTML 实体。
   - **架构裁决**：采用**双轨分治**——API 错误与短提示走纯标准库叶内轻量消息目录（零额外清单单元、零全局注册表、纯 UTF-8 参数/复数格式化）；`platform/expression` 仅保留并精炼用于富布局模板（邮件、未来通知、导出报表）。详见[03 去中心化全量 i18n 与表达架构](03-decentralized-i18n-expression.md)。
3. **`golang.org/x/text` 已在 `backend/go.mod` 中，而 `contracts` 严格零第三方依赖**：
   - 核查 [backend/go.mod](../../../backend/go.mod#L40) 与 [backend/contracts/go.mod](../../../backend/contracts/go.mod#L1-L5) 及 [imports_test.go](../../../backend/tests/arch/imports_test.go#L118-L121)：`golang.org/x/text v0.44.0` 已是主模块直接依赖，而 `contracts` 受架构守卫强制限制仅依赖标准库与 `kernel`。
   - **架构裁决**：标准 BCP-47 `Accept-Language` 解析与规范化父链展开放在 `platform/webpolicy`（零新增依赖），解析后的不可变语言优先级标签切片（`[]string`）通过 `contracts/transport` 纯标准库只读上下文承载，各叶纯标准库 `Catalog` 按该有序链做确定性匹配。
4. **`profiles` 真实用户偏好字段名并非 `locale`/`unitSystem`，且存在历史拼写错误与零校验**：
   - 核查 [profiles/internal/settings/patch.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/domains/identity/profiles/internal/settings/patch.go#L25-L63)：当前持久化字段实际名为 `currentLocale`、`timezone`、`unitSystemType`（均为任意字符串且不做 BCP-47 / IANA 时区 / 枚举校验），同时隐私设置存在历史拼写错误 `userPrivaryVisibilitiesSetting` / `privaryId` / `privary.*`（[profiles/internal/fields/patch.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/domains/identity/profiles/internal/fields/patch.go#L16)）。
   - **架构裁决**：新契约统一正名为 `locale`（严格 BCP-47 校验）、`timezone`（严格 IANA 时区校验）、`unitSystem`（枚举 `metric` / `imperial`）、`privacy`；且 HTTP 中间件**绝不**每请求查库读 `profiles`，保持语言协商 100% 无状态。
5. **`stagingsecrets` 是 `integrations/secretreader` 与 `contracts/infra/secrets` 的唯一消费者（已按 D1 拍板重塑为非 Cookie 独立只读能力）**：
   - 核查全仓引用与 [serverfull/config.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/catalog/serverfull/config.go#L27-L50)：旧 `domains/site/stagingsecrets`（`GET /secret/getStgEnvBackEndSecret`）通过浏览器 Cookie 从生产站点下发预生产全量 `.env` 机密（`SERVER_ENV` 缺省即启用，带 `"AWS Secret Manage"` 拼写错，并在 `serverfull/config.go` 埋下特例桥接）。
   - **已拍板方案（D1）**：保留 5 个中立集成目录中的 `integrations/secretreader` 与 `contracts/infra/secrets`（清退全部 `AWS_*`/`PREVIOUS_*` 旧双读壳与 `serverfull/config.go` 特例），将业务叶重构为**严格非 Cookie（Bearer-Only）的只读密钥接口 `GET /api/v1/admin/secrets/{resource}`**（显式拒收 Cookie、强制 `Authorization: Bearer` + RBAC `admin.secrets.read` + `audit.recorder` 强审计 + `SECRET_RESOURCE_BINDINGS` 显式白名单，默认关闭），既彻底消除浏览器 Cookie 攻击面，又严守“零无消费者空包”。
6. **隐性跨叶耦合集中在四处非预期位置，必须同步根治以保“删叶即净退”**：
   - `extensions/internal/deployment/` 囤积了 43 项 `PREVIOUS_*` 映射与 7 个旧扩展名（[deployment.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/extensions/internal/deployment/deployment.go#L5-L71)）；
   - `domains/library/assets/extension.json` 硬编码依赖 `assets.uses-profiles`、`assets.uses-feedgroups`、`assets.uses-videos` 三个具体域能力，删掉 `feedgroups` 会破坏 `assets` 装配；
   - `system/observability/internal/metrics/registry.go`（[L80](../../../backend/extensions/system/observability/internal/metrics/registry.go#L80)）与 `labels.go`（[L31-L32](../../../backend/extensions/system/observability/internal/metrics/labels.go#L31-L32)）硬编码了业务域指标 `"video.detail.evicted_bytes"` 与 `"video.detail"`；
   - 9 个业务域直接跨集合读取/联合查询他叶 Mongo 集合（特别是 `profiles` 与 `rbac` 直读 `accounts` 的 `"user-auths"` 安全凭据集合），且 `video/danmaku`、`community/feedgroups`、`community/relationships`、`library/assets` 均缺失集合索引准备。
7. **当前 `tools/testgate` 与 `go.ps1` 缺少分层快反通道**：
   - [go.ps1](../../../backend/tools/go.ps1#L51-L67) 每次执行 `test` 都先触发 6 次 `extcatalog check`；[testgate/main.go](../../../backend/tools/testgate/main.go#L75-L125) 硬性要求 `DOKIDOKI_TEST_MONGODB_URI` 并将毫秒级 AST 架构守卫与 29 项冷构建物理删叶测试混在一个 30 分钟单次执行中。Batch 0 先行打通 L1/L2/L3 分层测试入口，可让后续 7 个批次开发反馈速度提升一个数量级。

## 四、双灵魂拷问与四环打通验证摘要

| 核心设计领域 | 灵魂拷问 1：两人并行改两叶是否碰全局文件？ | 灵魂拷问 2：物理删任意业务叶是否 100% 净退？ | 四环打通落点 |
|---|---|---|---|
| 统一现代 API 信封与状态码 | **否**：`contracts/transport` 只放通用信封值类型；各叶在自身 `internal/transport/` 定义 DTO 与路由 | **是**：删叶后无全局路由表或 DTO 注册残留 | `transport.http.routes@1` → `catalog_gen.go` → `system/http` 路由构建 → `tests/compat` & `tests/arch` |
| 语义错误码命名空间（`<leaf>.*`） | **否**：零全局错误码文件；每叶在本叶内定义并仅允许使用本叶前缀 `<leaf>.*` | **是**：删叶后该前缀全部码值物理消失 | `extension.json` 稳定叶 ID → 静态 AST 前缀守卫 → `ErrorEnvelope.Code` → `i18n_guard_test.go` |
| 轻量 API 多语言词条 | **否**：每叶自持 `internal/locales/<bcp47>.json`（`//go:embed`），零全局大词典 | **是**：删叶后词条字节 100% 退出二进制 | `contracts/expression.Catalog` → `webpolicy` 语言链注入 → 响应 `Content-Language`/`Vary` → `domain_copy_removal_test.go` |
| 富模板（邮件/未来通知/导出） | **否**：仅拥有富布局的叶各自贡献 `expression.resources@1`（唯一 ID） | **是**：删 `verification` 后其模板不进入任何发行 | `expression.resources@1` → `platform/expression` `Init` 编译 → 视图渲染 → `expression_removal_test.go` |
| 资产盘点与可观测指标 | **否**：`assets.uses` 改为多提供者槽；`observability` 移除硬编码 `video.detail` | **是**：删 `feedgroups`/`videos` 均不留引用 | `assets.uses@1` 贡献槽 → `assets.inventory` 接收 → 维护运行 → `quadrant_graph_test.go` |
| OpenAPI 3.1 机器契约 | **否**：各 HTTP 叶自持本叶 `openapi.yaml` 片段，离线工具按 `profile.json` 拼装 | **是**：删叶后生成的 OpenAPI 自动不含其路径 | 叶内 `openapi.yaml` → `extcatalog openapi` 拼装 → 与 `serverfull` 路由 1:1 校验 |

## 五、五项关键架构决策（已拍板定稿）

| # | 决策主题 | 已拍板终态方案 | 详述位置 |
|---|---|---|---|
| **D1** | **密钥只读能力与 `integrations/secretreader`** | **保留独立非 Cookie 的密钥只读能力**：保留 `integrations/secretreader`（保持 5 个中立集成目录）与 `contracts/infra/secrets`，彻底清退旧 Cookie 接口 `/secret/getStgEnvBackEndSecret`、`serverfull/config.go` 特例桥与 `AWS_*`/`PREVIOUS_*` 旧键；重塑为严格拒收 Cookie 的 `domains/site/secrets`（`GET /api/v1/admin/secrets/{resource}`，强制 `Authorization: Bearer` + 逻辑权限码 `admin.secrets.read` + 强制 `audit.recorder` + `SECRET_RESOURCE_BINDINGS` 显式白名单，支持独立部署选配）。 | [01 历史包袱底账](01-legacy-debt-ledger.md#35-站点类site3-叶--7-条路由) · [02 现代 API 规范](02-modern-api-spec.md#七现代会话认证与权限守卫顺序) · [04 公共层瘦身](04-leaf-autonomy-and-boundaries.md#三公共层瘦身与解耦清单克制增删红线) |
| **D2** | **无 `Accept-Language` 或缺译时的全站保底语言** | **固定保底英文（`en`）**：任何未声明语言偏好或偏好语种尚未翻译的请求，统一回落至 `en`（`locales/en.json` 同时作为全仓每个叶的结构基准与键集真相源），并准确返回 `Content-Language: en`。 | [03 全量 i18n 架构](03-decentralized-i18n-expression.md#二极简无状态语言协商规范) |
| **D3** | **登录认证凭据模型与密码哈希** | **单 Cookie + 可选 Bearer + Argon2id**：退掉 5 枚旧 Cookie，改用 **1 枚不透明 HttpOnly 会话 Cookie（`dokidoki_session`）+ 服务端多设备 `user_sessions` 表**，同时在 `sessionguard` 提供 `Authorization: Bearer` 抽取器（支持 `RequireBearerOnly` 供非 Cookie 敏感接口使用）；密码传输改为 HTTPS 明文入参 + 服务端 **Argon2id**（清退客户端 SHA-256 预哈希与 72 字节静默截断）。 | [02 现代 API 规范](02-modern-api-spec.md#七现代会话认证与权限守卫顺序) |
| **D4** | **逻辑业务 ID 形态与高可玩性编号演进** | **内外主键解耦 + 策略化发号 + Phase 2 热插拔（经架构师修正）**：公开短号保留正整数 `int64`（`uid`、`videoId`、`tagId`、`favoriteId`，清退硬编码梗号）；内部稳定主键与跨叶外键全站统一小写 **UUIDv7**（`accountId`、`videoUuid` 等）；`videos` 落实 `videoUuid` 草稿/审核态与过审分配 `videoId`（Mongo 部分唯一索引 `{videoId: {$gt: 0}}`）；发号器采用 **O(1) 跳跃 + 内存快照 `IDJumpPolicy`**（严禁事务内循环查库）；Phase 2 三叶严格按双单元防环拆分（`vanity.allocator-policy` / `vanity.http`）+ 复用 `kernel/bus` 与 Pull/Verify-on-Claim 保障多副本一致性。 | [02 现代 API 规范](02-modern-api-spec.md#六统一逻辑业务-id-与强类型-dto-规范) · [07 编号与玩法蓝图](07-playful-ids-and-community-mechanics.md#七架构师深度审视与关键修正约束) |
| **D5** | **成功响应 `message` 策略** | **默认省略，按需 `meta.notice`**：成功响应统一为极简 `{"data": ..., "meta"?: ...}`，不写无意义的 `"获取成功"` 文案；仅在存在动态用户提示时使用可选 `meta.notice`（含 `code`/`params`/`message`）。错误响应 **100% 强制完整双轨 `error.{code, message, params?, details?, requestId}`**。 | [02 现代 API 规范](02-modern-api-spec.md#三极简统一响应信封与错误双轨协议) |
