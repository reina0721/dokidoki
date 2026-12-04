# 05 · 测试体系重塑与 L1 / L2 / L3 分层验收门禁规程

[← 返回总览索引](README.md) · [← 上一篇：04 单叶自治与公共层边界](04-leaf-autonomy-and-boundaries.md) · [下一篇：06 分批实施路线图 →](06-phased-rollout-plan.md)

清退原 TS 逐字节兼容枷锁后，原有的 `tests/compat`（锁死旧 bug、HTTP 200 报错与硬编码中文）和 `tests/arch`（含多项历史豁免白名单）必须同步演进为守护 **全新现代 API、去中心化全量 i18n 与单叶自治** 的高信噪比自动化门禁；同时建立严格的 **L1 / L2 / L3 分层测试纪律**，根治“改一个小功能就空转跑 30 分钟全量 `testgate`”的研发效率瓶颈。

---

## 一、`tests/compat` 重塑蓝图：全新 DokiDoki 现代 API 与多语言验收套件

### 1.1 清退清单（彻底移除历史锁死资产）

- **彻底清退**：
  - `backend/tests/compat/testdata/wire/{anonymous,content-member,content-outcomes}.json`（锁死 111 旧路由、105+ 硬编码中文、HTTP 200 报错、HTTP 500/403 明文 RBAC 与多处历史 bug）；
  - [route_inventory_test.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/tests/compat/route_inventory_test.go#L65-L175) 的 111 旧路由硬编码表（替换为基于现代 `/api/v1` + OpenAPI 1:1 校验）；
  - [testsupport/httpcase.go](../../../backend/tests/compat/testsupport/httpcase.go#L45-L60) 与 [fixtures/browser.go](../../../backend/tests/compat/fixtures/browser.go#L53-L61) 中强制断言 `status == 200 && out["success"] == ...` 的旧断言夹具；
  - `legacy_content_registration_test.go`、`testdata/contentlegacy`（针对已退役的 `legacy_search.go`）；
  - 全部测试用例中的旧配置键（`MONGODB_*`、`MONGO_MAINTENANCE_*`、`CF_*`、`AWS_*`、`ELASTICSEARCH_*`、`DEPENDENCY_*_POLICY`、`TELEMETRY_ZIPKIN_URL`）与旧厂商指标断言（`mongo_regex`、`elasticvideo`、`mongo.command`）。

### 1.2 保留并升级的高价值工程测试

以下现有 `tests/compat` 资产凝结了高价值的并发、容量、安全与一致性证明，**保留其核心工程断言并适配到新 `/api/v1` API 与新标准配置键**：
- 并发与一致性：`verification_cas_test.go`（TOTP 恢复码并发单次消费）、`watch_confirmation_test.go`（128 并发观看合并）、`video_detail_revision_test.go`（`publicdetail` 多副本 L1 缓存与修订失效）、`video_reconciliation_test.go`（取消审批后的脱钩索引补偿）；
- 安全与准入：`admission_signing_test.go`、`cookie_write_origin_test.go`、`audit_wire_test.go`、`audit_control_wire_test.go`（mTLS 日志调级租约）；
- 媒体零控制面流量与容量：`asset_lifecycle_test.go`、`asset_transfer_capacity_test.go`（大文件直传零控制面流量）、`list_budget_routes_test.go`（过载现改为断言 `503` JSON 信封）；
- 独立进程与运维命令：`maintenance_command_test.go`、`mail_delivery_ops_test.go`、`video_repair_release_test.go`、`search_observation_test.go`、`dependency_policy_test.go`、`setup_order_test.go`。

### 1.3 新增全新现代 API 与多语言契约验收套件

| 新套件模块 | 核心验收覆盖内容 |
|---|---|
| **协议与状态码契约套件**（`api_envelope_test.go`） | 验证全站 `/api/v1` 成功信封（`data`/`meta`/`requestId`）、错误双轨信封（`error.{code,message,params,details,requestId}`）、0 处 HTTP 200 业务失败、400/401/403/404/405/409/413/422/429/500/503 全状态码 JSON 一致性、CORS 放行 `PUT`/`PATCH` 且 403/500 绝不删 CORS 头。 |
| **认证、单 Cookie 与权限码 RBAC 套件**（`auth_rbac_contract_test.go`） | 验证单枚 `dokidoki_session` Cookie 属性、登录后轮换、改密/找回吊销全设备会话、五段正序执行（先 401 认证 → 再 403 CSRF → 再 403 权限码 → 再 422 校验，彻底消除未认证探测与 500 鉴权错）、可选 Bearer 认证免 Cookie CSRF。 |
| **全量 i18n 与 BCP-47 协商矩阵**（`i18n_negotiation_test.go`） | 覆盖 `en`、`zh-Hans`、`zh-Hant`、`ja`、大小写混合（`en-US`/`ZH-tw`）、带权重 `Accept-Language`、`?locale=` 显式覆盖、未知语种与 `ii` 安全回落、`Content-Language` + `Vary: Accept-Language, Origin` 头、验证邮件 `multipart/alternative`（HTML+纯文本）与真实 TTL 渲染、`video/tags` 多语言 UGC `displayName` 投影。 |
| **统一媒体直传与 TUS 1.0.0 套件**（`media_upload_contract_test.go`） | 覆盖头像/视频封面/动态分组封面统一 `201 Created` `UploadGrant`、TUS 1.0.0 严格 `fileSizeBytes > 0`（零 `"NaN"`、零 `"true"`）、`assets` 跨用户冒用拦截（`403`）、`assets.uses@1` 多提供者盘点报告。 |
| **分页、排序与逻辑 ID 洁净套件**（`pagination_and_ids_test.go`） | 覆盖全仓分页列表空数组 `[]`、先排序后分页一致性（修复 `feed`/`videos`/`profiles`/`relationships`/`comments`）、非法 `page`/`pageSize` 返回 `422`、断言全站任意 HTTP 响应 JSON 中 **0 处 `_id`、`__v`、`kvid`、`privary`**。 |

---

## 二、`tests/arch` 架构守卫升级清单

### 2.1 清退全部历史白名单

- 删除 [neutral_ports_test.go](https://github.com/reina0721/dokidoki/blob/45c76241f0177eda8b4f11188ed013069b571d7b/backend/tests/arch/neutral_ports_test.go#L430-L522) 中的 `historicalExport`、`historicalWireValue`（`"AWS Secret Manage"`）、`historicalConfiguration` 与 43 项 `previousSlot` 豁免；
- 删除 [ownership_test.go](../../../backend/tests/arch/ownership_test.go#L25-L55) 的 `TestLegacyConfigSelectorOwnership` 与 `deploymentOwner` 表，并将资源/配置所有权校验扩展到全部 6 份 `profile.json`；
- 移除 [imports_test.go](../../../backend/tests/arch/imports_test.go#L211-L241) 中对 `extensions/internal/deployment` 的白名单豁免；
- 更新 6 份存储替换测试（`feed_reader_replacement_test.go`、`block_page_replacement_test.go` 等）中的旧中文/HTTP 200/裸 `_id` 断言为现代协议断言。

### 2.2 新增与强化 6 道核心架构守卫

| 守卫测试 | 所属层级 | 强制拦截的反模式 |
|---|---|---|
| **`i18n_guard_test.go`**（新增） | **L1（毫秒级 AST/FS）** | ① 缺译或多译（同一叶各语种与 `en.json` 键集不等）；② 占位符 `{param}` 不匹配；③ 非法 BCP-47 文件名或缺失基线语种（`en`/`zh-Hans`）；④ 错误码越权使用非本叶 `<leaf>.` 命名空间；⑤ 代码引用缺失键或词条存在孤儿键。 |
| **`semantic_guard_test.go` / `semantic_flow_test.go`**（强化） | **L1（毫秒级 AST）** | 移除对 presenter 包的豁免：禁止任何业务叶与平台叶在 HTTP 响应中硬编码面向用户的自然语言字面量；继续封杀任意 `err.Error()` 流入 `ErrorEnvelope`。 |
| **`anti_pileup_test.go`**（新增） | **L1（毫秒级 AST）** | ① 禁止在 `contracts/`、`kernel/`、`extensions/internal/` 出现 `locales/`、业务错误码表、业务 DTO 或跨叶注册表；② 将 `imports_test.go` 对包级 `var map` 的禁令扩展至包级可变 `slice`/指针/`sync.Mutex`/结构体注册表；③ 禁止 `system/` 与 `platform/` 源码中硬编码具体业务域指标名或单元 ID。 |
| **`modern_api_guard_test.go`**（新增） | **L1（毫秒级 AST）** | ① 禁止 HTTP DTO 结构体带 `json:"_id"`、`json:"__v"`、`json:"kvid"` 或 `json.RawMessage` 兼容映射字段；② 禁止 `DELETE` 路由处理器调用请求体解码方法；③ 校验所有 HTTP 叶 `openapi.yaml` 拼装结果与 `serverfull` 注册路由 1:1 匹配。 |
| **`quadrant_graph_test.go`**（强化） | **L1（毫秒级）** | 补齐对 `afterIfSelected` 目标 ID 有效性的校验，杜绝删叶后在清单中残留死单元 ID。 |
| **`domain_copy_removal_test.go`**（升级） | **L2/L3（冷构建矩阵）** | 废弃手工 21 条中文标记表与 `greeting` 幸存路由：改为自动发现 `extensions/domains/*/*` 所有叶、读取各叶 `internal/locales/en.json` 首个真实键（非 HTTP 叶读单元 ID），以 `domains.probes.http`（`/healthz`）为幸存者逐叶物理删除并冷构建，证明二进制中 **0 依赖、0 路由、0 错误码、0 词条字节残留**。 |

---

## 三、L1 / L2 / L3 分层测试纪律与工具链提速方案

### 3.1 当前效率痛点（基于源码实证）

- [tools/go.ps1](../../../backend/tools/go.ps1#L51-L67) 在每次 `test` 前都会调用 `workspace check`（串行执行 6 次 `extcatalog check`），拖慢单包 TDD 快反；
- [tools/testgate/main.go](../../../backend/tools/testgate/main.go#L75-L125) 强制要求 `DOKIDOKI_TEST_MONGODB_URI`，并把毫秒级 AST 守卫与 29 项多分钟冷构建删叶测试捆绑成单一 30 分钟全量运行，缺少分层模式。

### 3.2 工具链增量改造（Batch 0 先行落地）

1. **`tools/go.ps1` 增加 `-Fast` 开关**（或 `Taskfile.yml` 新增 `test-fast` / `arch-static` 任务）：在单叶内迭代未改动 `extension.json`/`profile.json` 时跳过 6 次全量 `extcatalog check`，仅做轻量 `go.work` 存在性确认，将单叶定向测试启动耗时压至 **< 2 秒**。
2. **`tools/testgate` 新增 `-tier` 模式**（保持默认全量兼容 CI `verify`）：
   - `-tier=l1`（**无需 MongoDB**）：仅运行指定包（`-pkgs`）单元测试 + `tests/arch` 全部纯静态 AST/图/i18n 守卫（不含冷构建），零跳过校验，耗时 **5–15 秒**；
   - `-tier=l2`（**定向影响面**）：按 `-profiles` 校验受影响发行 + 受影响包单测 + 定向 `tests/compat -run` 与定向 `tests/arch -run`，耗时 **1–3 分钟**；
   - `-tier=l3`（默认全量，对应 CI `verify`）：3 个 Go 模块全量 `vet` + 全部 6 发行 `extcatalog check` + 无缓存全量 `testgate`（含全部 48+ 项 `tests/arch` 冷构建矩阵与全部 `tests/compat`），零跳过。
3. **`tests/arch` 显式分层命名约定**：静态毫秒级测试统一使用清晰命名（或在冷构建测试入口支持 `testing.Short()` 分流给 L1，而 L3 `testgate` 严禁 `-short` 且强制零 skip），使静态守卫可随时秒级执行。

### 3.3 L1 / L2 / L3 强制执行纪律矩阵

| 层级 | 触发时机 | 目标耗时 | 是否需 Mongo | 必须执行的精确验证动作 | 严禁行为 |
|---|---|---|---|---|---|
| **L1 · 单叶/单功能快反** | 每次修改单个叶的 DTO、用例、词条或局部工具时 | **5–15 秒** | **否**（Mongo-free 优先） | ① 定向单包测试：`.\backend\tools\go.ps1 -Fast test -count=1 ./extensions/domains/<group>/<leaf>/...`<br>② 毫秒级静态守卫：`.\backend\tools\go.ps1 -Fast test -count=1 ./tests/arch -short`（覆盖 imports/semantic/i18n/anti-pileup/neutral/quadrant/modern-api） | **严禁**改一个叶的文案或接口就跑全量 `testgate` 或全仓冷构建矩阵！ |
| **L2 · 单批次影响面验证** | 完成一个独立实施批次（Batch 0–6）准备提交/验收前 | **1–3 分钟** | 仅当批次涉及存储或 HTTP 契约时按需使用 | ① 仅对受影响 profile 执行 `extcatalog generate` + `extcatalog check`<br>② `go vet` 受影响模块<br>③ 跑本批次修改叶及直接消费叶的全部单元测试<br>④ 定向跑本批次对应 `tests/compat -run <Suite>` 与本批次受影响叶的 `tests/arch` 删叶/替换用例<br>⑤ 若改文档则跑 `doccheck` | 严禁跳过受影响发行的 `extcatalog check` 或遗漏消费叶验证；严禁在中间批次无故空转全量 29 项冷构建。 |
| **L3 · 收官一次性全量门禁** | 全部批次收官（Batch 7）或最终合入主干前 **仅执行一次** | **10–25 分钟** | **是**（专用可写副本集 + `mongod`） | ① `.\backend\tools\go.ps1 --task verify`（3 模块 vet + 6 发行 check + 全量 `testgate` 含全部物理删叶冷构建，零 skip）<br>② `.\backend\tools\go.ps1 --task race`（`CGO_ENABLED=1` 全量竞态检测）<br>③ `.\backend\tools\go.ps1 --task release-audit`（双架构构建 + `govulncheck` + SBOM + 许可证）<br>④ `node --test backend/tools/doccheck/check.test.mjs && node backend/tools/doccheck/check.mjs` | 严禁带任何 skip、历史白名单豁免或未通过项放行。 |

---

[← 返回总览索引](README.md) · [← 上一篇：04 单叶自治与公共层边界](04-leaf-autonomy-and-boundaries.md) · [下一篇：06 分批实施路线图 →](06-phased-rollout-plan.md)
