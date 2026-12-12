# 架构守卫与分阶段实施路线

[← 上一篇：设计系统、空间布局与涟漪交互](design-system-and-motion.md) · [架构设计总索引](overview.md)

前端架构边界不依赖人工代码评审的自觉性，而是参照 `backend/tests/arch/` 与 `backend/tests/archcold/`，将关键不变量前移为构建期静态门禁、自动化架构测试与真实物理删域验证。所有新增守卫均遵循**先在违规样本上观察到预期报错（负向对照），再恢复变绿**的验证规范。

---

## 自动化架构守卫体系

守卫分层归口于 `frontend/internal/lint-config/`、`frontend/tests/arch/` 与 `frontend/package.json` 统一命令，与后端 `make arch-static` / `make verify` 保持同等工程强度：

| 守卫类别 | 执行载体与路径 | 强制拦截的违规行为 | 负向对照验证方式 |
|---|---|---|---|
| **模块与 Layer 单向图** | `dependency-cruiser`（`internal/lint-config/depcruise.cjs`）+ `tests/arch/boundaries.test.ts` | 任何 `layers/domains/<A>` 导入 `layers/domains/<B>`；`layers/platform/*` 反向导入 `domains/*`；`packages/*` 反向导入 `layers/*` 或 `apps/*`；`packages/kernel` 或 `packages/contracts` 导入 `vue`/`nuxt`/`ofetch`；任意循环依赖。 | 在临时测试样本中从 `identity` 导入 `overview` 或在 `kernel` 导入 `vue`，确认门禁立即红灯报错。 |
| **Nuxt 自动导入隔离** | `tests/arch/auto-import-isolation.test.ts` | 任何 `layers/domains/*` 的 `nuxt.config.ts` 未声明 `components: []` 与 `imports: { scan: false }`，或越权篡改全局 `runtimeConfig`/`routeRules`。 | 移除某域 `imports.scan: false`，确认测试精准报错指出违规 Layer。 |
| **UI 封装、单轨涟漪与桶导入禁令** | ESLint 自定义规则 + `tests/arch/ui-encapsulation.test.ts` | 应用和业务层直接声明基础表单控件。卡片或列表行绑定点击事件却缺少 `href` 或 `interactive`。表格绑定 `row-click` 却缺少 `row-action-label`。在 `packages/ui/` 之外出现 `<md-*>` 模板标签，或直接 `import` `@material/web`、`reka-ui`、`vue-directive-ripple`、`@tanstack/vue-table`、`@tanstack/vue-virtual`；在 `packages/ui/src/motion-ripple/` 之外导入 `vue-directive-ripple`，在 `packages/ui/` 内混用 `@material/web` 按钮/涟漪形成双轨反馈，或导入 `@material/web/all.js` 全量桶文件。 | 在某业务域 `.vue` 中直接导入 `vue-directive-ripple` 或插入 `<md-filled-button>`，或在 `material-adapter/` 写入 `import '@material/web/all.js'`，确认 Lint、`depcruise` 与测试同步拦截。 |
| **服务端状态边界** | ESLint 规则 + `tests/arch/state-boundary.test.ts` | 在 `stores/` 目录内直接导入 `@dokidoki/api-sdk` 或调用 `$fetch`/`fetch` 缓存服务端列表；在业务域绕过 `@dokidoki/api-sdk` 直接使用裸 `fetch`/`$fetch` 访问 `/api/v1/*`。 | 在测试 Store 文件内引入 `@dokidoki/api-sdk`，确认拦截生效。 |
| **五语种完备与命名空间** | `tests/arch/i18n-parity.test.ts` | 任一启用 Layer 缺失 `en`/`zh-Hans`/`zh-Hant`/`ja`/`ko` 任一文件；键集与 `{param}` 占位符与 `en.json` 不一致；键名越权使用他域前缀；在 `packages/contracts` 或 `layers/platform/i18n` 堆积全局业务词典。 | 删去 `ja.json` 中一个键或改坏 `{count}` 占位符，确认测试立即红灯指出文件路径与差异键。 |
| **清单声明与能力闭包** | `@dokidoki/nuxt-kit` 构建预检 + `tests/arch/manifest-closure.test.ts` | 缺少 `extension.manifest.ts`、重复扩展 ID、声明的 `hosts` 与当前宿主不匹配、`requiresCapabilities` 无提供者或存在环依赖、`NavContribution.labelKey` 未命中本域词条。 | 构造环依赖清单或指向缺失能力的清单，确认构建前预检失败并输出闭环路径。 |
| **按域分包与首屏预算** | `tests/arch/chunk-isolation.test.ts`（检验构建产物） | 业务域重型代码（如 `moderation`、`site`、`video`）被打入宿主首屏入口 Chunk；首屏初始 JS 超出设定体积预算。 | 故意在 `shell` 中静态同步导入某业务域组件，确认构建产物分析断言报错。 |
| **物理删域冷验收** | `tests/arch/domain-removal.test.ts` | 模拟从 `apps/console/nuxt.config.ts` 的 `extends` 中摘除任一业务域（如 `identity` 或 `video`）并隔离目录后，执行 `typecheck` + 生产 `build` + 壳层挂载测试，验证零报错、零失效导航、零残余槽位与零产物代码残留。 | 人为引入一条未声明的跨域引用后执行删域测试，确认立即暴露耦合点。 |
| **UI 适配层替换验证** | `tests/arch/ui-swap-surface.test.ts` | 核验所有业务域仅依赖 `@dokidoki/ui` 公开导出契约，且 `packages/ui/material-adapter/` 与 `overlays-adapter/` 无底层第三方符号泄露至 `packages/ui` 顶层导出。 | 故意从 `packages/ui` 顶层重导出 `@material/web` 或 `reka-ui` 类型，确认守卫报错。 |
| **偏好主权与首帧脚本动态注入** | `tests/arch/preference-sovereignty.test.ts` | 控制台偏好存储键在 `packages/ui/src/tokens/boot-script.ts` 之外散落定义；Vue 组件或页面绕过 `updateVisualSettings()` 直接调用 `setLocale`/`setConsoleLocale`；`apps/console/nuxt.config.ts` 静态烘焙 `getThemeHydrationInlineScript` 而绕过 `server/plugins/theme-hydration.ts` 的 Nitro `render:html` 动态注入。 | 在 `nuxt.config.ts` 静态导入 `palette.ts` 或在 `.vue` 中直接调用 `setLocale`，确认守卫红灯拦截。 |
| **OpenAPI 契约漂移与文档门禁** | CI 脚本 + `backend/tools/doccheck/` 扩展 | 后端 OpenAPI 契约更新后 `packages/api-sdk` 生成类型未同步；前端架构/README 文档出现断链、越位落盘或语态漂移。 | 篡改生成类型签名后运行漂移检查，确认 CI 拒绝合入。 |

---

## 分阶段实施路线

遵循「先契约底座 → 端到端垂直闭环校准 → 能力横向扩展 → 共享演进」节奏推进。每一阶段完成后均须通过全套静态守卫、类型检查、核心测试与构建验收，再进入下一阶段。

```mermaid
flowchart LR
    P0A["Phase 0A<br/>后端 3 项前置契约全量补齐"] --> P0B["Phase 0B<br/>前端工作区底座、微内核、UI 与守卫"]
    P0B --> P1["Phase 1<br/>Console 壳层 + overview & identity 垂直闭环"]
    P1 --> P2["Phase 2<br/>site 动态配置、存储拓扑、审计与自更新"]
    P2 --> P3["Phase 3<br/>moderation 审单台 + video / community / commerce"]
    P3 --> P4["Phase 4 (远期)<br/>media-realtime + apps/web 社区前台"]
```

### Phase 0A：后端前置契约全量补齐（优先一次到位，不留技术债）

在开始前端建仓前，先在 `backend/` 一次收口 3 项直接影响控制台认证与类型生成完整度的契约缺口，同步更新 OpenAPI、叶文档、`surface-lock.json` 并跑通后端验证：

1. **`domains/identity/rbac` 新增 `GET /api/v1/me/permissions`**：
   - 经 `RequireSession` 守卫（交互式会话可用，拒绝 `dk_pat_` PAT），调用已有 `h.Repo.GetUserRoles(ctx, principal.UID)` 展开全部角色并输出排序去重后的 `permissions: string[]`（`Cache-Control: no-store`）。
   - 同步更新 `rbac/extension.json`、`rbac/openapi.yaml`、`rbac/README.md`、单测与 `extcatalog generate`、`surfacecheck record`。
2. **`domains/identity/accounts` 新增 `POST /api/v1/auth/elevate`**：
   - 经 `RequireSession` 守卫（强制交互式会话 + `Origin` 校验，拒收 PAT 与冻结/封禁/纪念账号），复核当前密码及已启用的 TOTP/邮件二步验证（受 `admission.Credentials` 限流保护），在 `user_sessions` 签发独立 **15 分钟（`900s`）短期提权会话**。
   - **不写入 `Set-Cookie`**（不覆盖操作员 30 天主会话 Cookie），返回 `201 Created` + `Cache-Control: no-store` + `{ sessionId, bearerToken, expiresAt, ttlSeconds, factor }`，并记录 `accounts.session.elevate` 不可篡改审计事件；主账号登出全端、改密、封禁或 RBAC 降权时自动连带吊销。
   - 同步更新 `accounts/extension.json`、`accounts/openapi.yaml`、`accounts/README.md`、单测与兼容性测试（联动验证 `GET /api/v1/admin/secrets/*` 或 `audit-logs` 经提权令牌直通）。
3. **校准 `contracts/transport/openapi-base.yaml` 中 `PageMeta` 与文档示例**：
   - 将 `PageMeta` 对齐至运行期结构体 `contracts/transport/envelope.go`（`required: [hasMore]`，字段 `page`、`pageSize`、`total`、`hasMore`、`nextCursor`），同步校正 `backend/docs/specs/http-and-auth.md` 中旧字段示例，执行 `extcatalog openapi -profile serverfull`、`make surface-check` 与 `make doccheck` 确认零漂移。

### Phase 0B：前端工作区底座、核心包与第零章守卫立项

**目标**：解锁 [`console-features-unimplemented.md`](../../../backend/docs/plans/console-features-unimplemented.md) 第零章前置熔断锁，建立可运行、可校验的极简底座（**零业务空壳**）。

- 建立 `frontend/` pnpm + Turborepo 工作区与 `internal/{tsconfig,lint-config,scripts}`。
- 实现并单测以下核心包：
  - `packages/kernel`（注册表、拓扑排序、版本化槽位引擎、生命周期与只读诊断快照，纯 TS 零 Vue/Nuxt 依赖）；
  - `packages/contracts`（`ExtensionManifest`、贡献点、槽位、`EntityRef`、错误语义、媒体上传与实时通道接口契约）；
  - `packages/config`（分层配置 Zod 校验）；
  - `packages/api-sdk`（接入 `extcatalog openapi -profile serverfull` 生成管道、`ofetch` 传输中间件、信封解包、单飞去重、`429 Retry-After` 与导出 SHA-256 核验）；
  - `packages/nuxt-kit`（基于 `@nuxt/kit` 的清单静态校验、虚拟模块 `#dokidoki/extensions`、注入 `md-*` Custom Elements 编译配置、域级 i18n 加载器与 Vite 8 / Rolldown 分包注入）；
  - `packages/ui` 核心层（MD3 HCT 令牌引擎、无边框表面阶梯、紧凑密度标尺、无闪烁水合脚本、`motion-ripple` 对齐 KIRAKIRA `_eases.scss` 缓动与 `vue-directive-ripple` 单轨多波水波纹、`material-adapter/` 按需封装 `@material/web@2.5.0+` 表单/对话框原语、`overlays-adapter/` 补齐高级浮层与虚拟表格，交付首批组件：`DkElevatedCard`、`DkInsetCanvas`、`DkTonalRow`、`DkButton`、`DkField`、`DkSelect`、`DkDialog`、`DkConfirmDangerDialog`、`DkToast`、`DkDataTable` 虚拟滚动、`DkFilterBar`、`DkCommandPalette`、`DkBatchTaskBar`）。
- 落地 `frontend/tests/arch/` 全部静态守卫（每项均经红灯负向对照验收），新增 `frontend/AGENTS.md` 与 `frontend/README.md`，将本系列设计文档迁入 `frontend/docs/architecture/` 并同步更新 `backend/tools/doccheck/governance.mjs` 与根 `README.md` 索引，建立 `.github/workflows/frontend.yml`。

### Phase 1：Console 宿主与首个端到端垂直闭环（`overview` + `identity`）

**目标**：打通浏览器 → Nitro BFF → Go `server` 真电闭环，以两个真实业务域验证微内核、槽位、虚拟表格、URL 同步、五语种与物理删域验收。

- 搭建 `apps/console`（极薄入口 + Nitro BFF 开发代理与 High-Sec 代理中间件）与 `layers/platform/{shell,auth,data,i18n}`：
  - 紧凑控制台空间外壳（可折叠分组侧栏、Inset 圆角画布、顶栏工具条、`⌘K` 命令面板、`<DkExtensionSlot>` 故障隔离渲染器）；
  - 统一登录页（支持邮箱/UID/用户名 + TOTP/邮件 2FA + Passkey）、401 原位重登弹窗、跨标签页登出同步、动态 RBAC 路由与操作门控。
- 落地 `layers/domains/overview`：`/healthz` & `/readyz` 探针状态条、BI 概览卡片宿主（`overview.kpi.cards@1`）与快捷治理槽位（`overview.quick-actions@1`）。
- 落地 `layers/domains/identity`：十万级虚拟滚动用户目录（URL 同步筛选/排序/有界分页）、待审资料审批与违规清空、账号阶梯禁言/封禁与纪念态、RBAC 权限与角色可视化矩阵、邀请码查询吊销，并向外暴露 `identity.user-detail.tabs@1` 扩展槽。
- 执行端到端验收与**物理删域验收**（摘除 `identity` 后验证 `console` 零报错构建与运行）。

### Phase 2：站点基础设施控制面与高敏运维台（`site`）

**目标**：交付 DokiDoki 最具差异化的零配置多存储动态控制面与合规运维能力，全面验证 High-Sec 通道与长耗时异步任务进度追踪。

- 落地 `layers/domains/site`：
  - 基于 `GET /api/v1/admin/runtime-config/schemas` 自动驱动的 49 命名空间表单编辑器（支持 `lockedLocal` 锁定只读态、乐观锁版本冲突提示、修订历史回滚与热重载）；
  - 多存储拓扑可视化面板（展示 8 类逻辑槽位与代际状态、候选存储端点探测、加密增删实例、热重绑预热保护、跨引擎在线数据迁移状态机实时追踪）；
  - 特性开关灰度与一键熔断面板；
  - 高敏 `RequireBearerOnly` 工作区：不可篡改安全审计日志检索与 SHA-256 核验合规导出、宿主机多代际自更新与回退控制中心、白名单逻辑密钥只读检视；
  - 站点运营位（Banner/弹窗/公告/更新日志/征稿活动/客服工单/状态页）。

### Phase 3：高吞吐审单工作台与跨域业务生态（`moderation` + `video` + `community` + `commerce`）

**目标**：面向高吞吐审核与商业化运营扩展，真实运行跨域 `ExtensionPoint` 槽位挂载与多媒体内存回收。

- 落地 `layers/domains/moderation`：全键盘流多模态分栏审单台（防撞单租约锁、快捷键秒审、批量裁决）、敏感词热更新、举报聚合工单、申诉与风纪督导、异常风控处置。
- 落地 `layers/domains/video`：视频先审后发与分 P 媒体流安全预览（切换即释放 `<video>` 解码句柄）、评论/弹幕巡查与批量下架、多语言标签归并锁定、转码任务检视；同时通过 `contributions/slots.ts` 向 `identity.user-detail.tabs@1` 注入「Ta 的投稿视频」懒加载 Tab，验证跨域零耦合协作。
- 按需依次接入 `layers/domains/community` 与 `layers/domains/commerce`（其中财务入账与激励结算自动复用 Phase 2 的 High-Sec 提权通道）。

### Phase 4（远期演进）：共享媒体实时引擎与社区前台（`apps/web`）

- 当启动社区主站研发时，在既有 `packages/contracts` 契约基础上落盘 `packages/media-realtime`（TUS 1.0.0 分片续传 + `mediaedge` 分片 + `realtime/gateway` WS/SSE 多标签页单连接引擎）。
- 新建 `apps/web` 与 `layers/platform/web-shell`，直接复用 `packages/{kernel,contracts,config,api-sdk,ui,nuxt-kit}` 与 `layers/platform/{auth,data,i18n}`，启用 Nitro `routeRules` SWR/ISR 边缘缓存分层。

---

## 与管理台第零章立项清单的对照

下表将本架构方案与 [`console-features-unimplemented.md`](../../../backend/docs/plans/console-features-unimplemented.md) 第零章 5 项前置必建条目逐一对齐，待 Phase 0 与 Phase 1 验收通过后即可正式解锁业务工作台勾选交付：

| 第零章待建条目 | 本方案对应落盘位置与验收门禁 |
|---|---|
| 控制台前端架构与模块自治规范 | `frontend/` Monorepo + `packages/{kernel,contracts,nuxt-kit}` + `layers/{platform,domains}` 显式选集与自动导入隔离 |
| OpenAPI 3.1 自动类型生成与双轨安全请求层 | `packages/api-sdk`（`openapi-typescript` + `ofetch` 信封/429/单飞）+ `apps/console/server/` Nitro BFF High-Sec 隔离通道 |
| 动态 RBAC 菜单、路由与操作按钮级权限守卫 | `layers/platform/auth` + `ExtensionManifest.permissions` 声明式门控 + `DkConfirmDangerDialog` 原因必填校验 |
| 高密度中后台设计系统与审单效率基建 | `packages/ui`（`@material/web@2.5.0+` 表单/对话框封装 + 无边框 MD3 凸浮卡片 + `vue-directive-ripple` 单轨多波水波纹 + 虚拟滚动 `DkDataTable` + `DkFilterBar` + `DkSplitReviewPane` + `⌘K` 快捷键框架） |
| 控制台静态架构与测试门禁 | `frontend/tests/arch/*`（11 类负向对照守卫含物理删域冷验收与偏好/首帧脚本主权）+ `internal/lint-config` + `.github/workflows/frontend.yml` |

## 工作台验收

[管理工作台与巡检范围](console-workflows.md) 记录各域页面职责、明暗分屏布局、权限分流与数据状态。报表与队列的回归样本同时涵盖无记录、读取失败和受限账号。
