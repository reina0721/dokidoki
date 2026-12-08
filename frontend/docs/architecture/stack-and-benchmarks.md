# 技术选型校验与业界标杆

[← 架构设计总索引](overview.md) · [下一篇：工作区结构、微内核与扩展协议 →](workspace-and-extensions.md)

针对拟议的前端技术栈逐项核对当前生态成熟度、SSR 兼容性与维护风险，并横向拆解七个开源标杆前端项目的目录编排与扩展机制，明确每一项「采纳」与「舍弃」的工程依据。

---

## 技术栈逐项校验

| 技术维度 | 拟议方向 | 校验结论 | 工程判断与落地建议 |
|---|---|---|---|
| **语言与类型系统** | TypeScript Strict | **采纳** | 开启 `strict: true`、`noUncheckedIndexedAccess: true`、`noImplicitOverride: true` 与 `verbatimModuleSyntax: true`；通过 `internal/tsconfig/` 拆分为 `base`、`package`、`nuxt-app`、`nuxt-server`、`shared` 五份配置，与 Nuxt 4 多 tsconfig 项目引用机制一致。 |
| **框架与目录机制** | Nuxt 4 + Vue 3 | **采纳** | Nuxt 4 已为稳定主流标准（Nuxt 3 已于 2026 年中结束生命周期），`app/`、`shared/`、`server/` 物理隔离与原生 Layers 机制天然契合「薄宿主 + 自治业务层」思路。 |
| **装配与扩展工具** | Nuxt Bridge + Nuxt Kit | **修正：移除 Nuxt Bridge，仅用 `@nuxt/kit` + Layers/Modules** | **Nuxt Bridge 仅用于 Nuxt 2 / Vue 2 老项目向 Nuxt 3 渐进迁移**，在 Nuxt 4 新项目中完全不适用且会产生版本冲突。自研装配层 `@dokidoki/nuxt-kit` 直接基于 `@nuxt/kit`（`defineNuxtModule`、`getLayerDirectories`、`addTemplate`、`addVitePlugin`）与 Nuxt 4 显式 `extends` 实现。 |
| **构建与服务端引擎** | Nuxt + Vite + Rolldown + Nitro | **采纳（原生接入 Vite 8）** | Vite 8 与 Rolldown 1.0 已稳定发布，Nuxt 4.5+ 原生内置 Vite 8（以 Rolldown + Oxc 统一开发态转译与生产态打包，消除过去 esbuild/Rollup 差异并显著提速）。无需再手动通过包覆写引入实验性 `rolldown-vite`。注意满足 Node 20.19+ / 22.12+ 要求，且不在自定义插件中依赖已弃用的 Rollup 私有钩子。 |
| **运行时与工作区编排** | Bun / Node.js LTS | **明确分工：Node 22 LTS + pnpm + Turborepo 为基线，Bun 作为可选加速层** | **包管理与依赖边界**：优先采用 **pnpm Workspace + Turborepo**。pnpm 的严格非扁平 `node_modules` 符号链接可在解析期拦截未声明的跨包幽灵依赖（`phantom dependencies`），与 Go 模块隔离精神一致。<br>**服务端运行时**：Nitro 生产进程默认跑在 **Node.js 22 LTS**（生态、长稳运行、内存剖析与 TLS 兼容性最稳妥）；代码不绑定 Bun 私有 API，CI 与本地脚本可兼容 Bun，部署亦可通过 `NITRO_PRESET=bun` 切换。 |
| **组件底座** | `@material/web`（Material Web + MD3） | **采纳为核心原子底座 + 后台复合缺口桥接（全收口于 `@dokidoki/ui`）** | 核查 `material-components/material-web` 最新提交与 npm 产物，`@material/web` 仍在持续同步更新并已发布 `v2.5.0`（含 Lit 3 SSR 修复、`field-sizing`、`labs/card` 与 M3 Expressive 样式）。所有基础 MD3 原子原语统一在 `packages/ui/material-adapter/` 按需懒注册封装；`@material/web` 未覆盖的复杂后台控件（虚拟滚动表格、命令面板、抽屉、气泡提示）在 `packages/ui/` 内以 TanStack Vue Table/Virtual + Reka UI 补齐，共享同一套 MD3 令牌、`<md-elevation>` 凸浮层次与 KIRAKIRA 涟漪手感。 |
| **服务端缓存与局部状态** | 待细化 | **推荐：`@tanstack/vue-query` + `Pinia`（严格分治）** | 服务端权威数据（列表、详情、审核队列、探针）统一由 `@tanstack/vue-query`（v5）管理，原生支持游标无限滚动、结构共享、`AbortSignal` 取消、过期失效与 Nuxt SSR 脱水/注水；`Pinia` 仅承载客户端临时交互态（侧栏折叠、批量勾选集合、抽屉草稿、未提交筛选态）。*备选*：Pinia Colada 更轻量且贴近 Vue 生态，但在十万级后台复杂分页/并发队列与生态成熟度上，TanStack Vue Query 仍具优势。 |
| **数据表格与虚拟滚动** | 待细化 | **推荐：`@tanstack/vue-table` + `@tanstack/vue-virtual`** | 无头设计（Headless），零样式绑架，与 `@dokidoki/ui` MD3 紧凑密度体系无缝融合；支持 10 万行级虚拟滚动、列宽拖拽、固定列、服务端排序筛选与键盘行焦点。 |
| **OpenAPI 契约消费** | 对接 Go `extcatalog openapi` | **推荐：`openapi-typescript` + 自研薄 `ofetch` 传输层** | 对比 `@hey-api/openapi-ts`：`openapi-typescript` 仅生成纯静态 `.d.ts` 类型（零运行期膨胀、生成产物单一干净），配合基于 `ofetch`（Nuxt/Nitro 原生同构引擎）封装的 `@dokidoki/api-sdk`，可精确统一处理 DokiDoki 的 `Envelope`/`ErrorEnvelope`、`429 Retry-After`、GET 单飞去重、`RequireBearerOnly` 通道路由与 `X-Export-SHA256` 二进制流，不被生成器私有运行时绑死。 |
| **代码检查与边界守卫** | ESLint / Oxlint / Stylelint | **采纳组合：Oxlint + ESLint Flat Config + `dependency-cruiser`** | Oxlint 负责毫秒级基础语法/错误检查；ESLint 负责 Vue SFC 规则、无障碍规则（`eslint-plugin-vuejs-accessibility`）与自定义 AST 守卫（禁裸写 `<md-*>`、禁在 `stores/` 发起 API 请求）；`dependency-cruiser` 负责全仓跨包/跨 Layer 有向无环图强校验。 |

---

## `@material/web` 现状核实与 Vue 3 / Nuxt 4 接入策略

核查 `github.com/material-components/material-web` 实时提交历史与 npm `v2.5.0` 发布内容，明确其真实边界与在 Nuxt 4 中的工程落地做法：

1. **生态与发布现状**：`@material/web` 仍通过 Google 内部 Copybara 持续同步修复与演进，已发布 `v2.5.0`，包含 Lit 3 SSR 构建修复、无障碍 `aria-description` 转发、文本框 `field-sizing` 支持，以及 `labs/` 下的 `card`、`badge`、`divider` 与 M3 Expressive 变体。
2. **原生覆盖范围与后台缺口界定**：
   - **原生覆盖（由 `packages/ui/material-adapter/` 封装）**：按钮（`md-filled-button`、`md-filled-tonal-button`、`md-elevated-button`、`md-text-button`、`md-icon-button`、`md-fab`）、输入框（`md-filled-text-field`、`md-outlined-text-field`）、选择控件（`md-checkbox`、`md-radio`、`md-switch`、`md-slider`、`md-select`）、标签与导航（`md-chips`、`md-tabs`、`md-list`、`md-menu`）、反馈与层次（`md-dialog`、`md-linear-progress`、`md-circular-progress`、`md-elevation`、`md-focus-ring`、`md-ripple`）以及按需评估启用的 `labs/card`、`labs/badge`。
   - **客观缺口（由 `packages/ui/overlays-adapter/` 与 `components/` 补齐）**：`@material/web` 定位为通用原子组件库，不提供十万级虚拟滚动 DataTable、组合框/命令面板（`⌘K`）、侧滑抽屉、气泡 Tooltip/Popover、批量任务悬浮条与多媒体分栏审单器。这类中后台复合控件在 `packages/ui/` 内部基于 **TanStack Vue Table + TanStack Vue Virtual** 与 **Reka UI** 无障碍原语构建，并复用同一套 `--md-sys-color-*` 令牌、`<md-elevation>` 凸浮层次与涟漪动效，使两类控件在视觉与交互手感上零割裂。
3. **Vue 3 + Nuxt 4 集成、按需加载与水合开销控制**：
   - **编译期识别 Custom Elements**：`@dokidoki/nuxt-kit` 自动向 Vue 编译器注入 `compilerOptions.isCustomElement = (tag) => tag.startsWith('md-')`，消除未知标签警告。
   - **单组件颗粒度按需注册（严禁全量导入）**：禁止引入 `@material/web/all.js`。每个 `Dk*` 封装组件只按需导入自身对应的单个入口文件（如 `@material/web/button/filled-tonal-button.js`），并经 Vite 8 / Rolldown 自动树摇与按域拆包，避免首屏加载未使用的表单或滑块组件。
   - **属性/事件薄桥接与无闪烁升级**：在 `packages/ui/material-adapter/` 中统一处理 Vue `v-model`、对象 `.prop` 绑定与自定义事件转发；通过全局 `:not(:defined)` 尺寸占位与首屏 MD3 色彩令牌消除未注册瞬间的布局抖动。
   - **双宿主 SSR 策略分治**：管理台 `apps/console` 默认 `ssr: false`（零 Custom Elements 服务端水合冲突）；未来高并发社区前台 `apps/web` 在首屏关键区域结合 Lit 3 Declarative Shadow DOM / `@lit-labs/ssr` 或轻 DOM 静态壳 + 渐进升级，兼顾 SEO、LCP 与一致的 `@dokidoki/ui` 编程表面。

### 选型对比与最终落地方案

| 评估维度 | 裸用 `<md-*>` 散落业务页 | **最终采用：`@material/web@2.5.0+` 原子封装 + TanStack/Reka 复合补齐（全收口 `@dokidoki/ui`）** | 完全弃用 `@material/web` 纯自研 |
|---|---|---|---|
| **MD3 规范保真度与涟漪/海拔原语** | 高，但难以统一业务定制与密度 | **极高**（原生消费官方 `md-*` 原语与 `<md-elevation>`/`<md-ripple>`，同时以令牌与 `v-ripple` 精调 KIRAKIRA 手感） | 需人工复刻所有表单与状态层细节 |
| **中后台复杂组件完备度** | 缺失 70% 核心中后台控件 | **100% 完备**（虚拟滚动表格、`⌘K` 命令面板、抽屉、审单分栏无缝补齐） | 完备，但初期原子研发工作量大 |
| **可替换性与边界隔离** | 业务与 Web Components 强耦合 | **极佳**（业务域只见 `Dk*` 语义组件，底层适配可按需局部替换且业务零改动） | 良好 |
| **首屏体积与 SSR 兼容性** | 全量导入体积大、SSR 易抖动 | **可控**（单组件按需注册 + 禁止桶导入 + Console CSR / Web 渐进水合分治） | 极佳 |

---

## 七大开源标杆架构调研与取舍

| 标杆项目 | 核心目录与解耦特征 | 采纳项 | 舍弃项与原因 |
|---|---|---|---|
| **Nuxt 4 官方大型项目与 Layers** | `app/` + `shared/` + `server/` 分离；本地 `layers/` 自动发现或 `extends` 组合；`#layers/*` 别名；Nitro `routeRules` 混合渲染。 | 1. 宿主严格遵循 Nuxt 4 `app/` + `server/` + `shared/` 隔离；<br>2. 用 `@nuxt/kit` 做构建期模块装配；<br>3. 共享底座对齐 Nitro `routeRules`（SWR/ISR/CSR 分层）。 | **舍弃 `<app>/layers/` 自动字母序加载与默认全局自动导入**：将 `layers/` 放在工作区根部并由宿主 `extends` 显式选配，同时关闭业务域的全局组件/组合式函数自动扫描，堵死隐式跨域耦合漏洞。 |
| **Vue Vben Admin v5** | `apps/` + `packages/@core/` + `packages/effects/` + `internal/{tsconfig,lint-config,vite-config}`；pnpm + Turborepo 任务缓存。 | 1. `apps/` + `packages/` + `internal/` 顶层工程骨架；<br>2. `internal/` 统一管理 tsconfig、lint 与构建脚本；<br>3. pnpm + Turborepo 增量缓存管线。 | **舍弃多 UI 框架适配层与 `@core`/`effects` 双层嵌套**：DokiDoki 聚焦一套自有 MD3 设计系统，不需要同时适配 AntDV / Element Plus / Naive UI，保持 `packages/` 扁平克制以降低心智负担。 |
| **Directus Monorepo** | 独立 `@directus/sdk` 同构客户端、`@directus/extensions-sdk` 声明式扩展契约（`module`、`panel`、`interface`），Data Studio 消费清晰扩展接口。 | 1. 独立的 `@dokidoki/api-sdk` 与 `@dokidoki/contracts`；<br>2. 扩展通过声明式 `extension.manifest.ts` 描述元数据与能力需求。 | **舍弃单体 `app/src/modules/` 平铺结构**：无独立 Layer/Package 边界的目录难以做物理删域验收与独立代码分割。 |
| **Grafana UI Extensions** | 基于 `@grafana/runtime` 的具名扩展点（`extensionPointId`），支持向核心或他域注入组件/链接/操作，宿主向插件传递**只读不可变上下文对象**。 | 1. **带版本号的 `ExtensionPoint` 槽位协议**（如 `identity.user-detail.tabs@1`）；<br>2. 宿主向贡献组件传递只读 `context`，禁止反向修改宿主内部状态；<br>3. 每个挂载槽包裹独立错误边界实现故障隔离。 | **舍弃运行期动态远程包加载（SystemJS/Module Federation）**：DokiDoki 采用编译期静态选集 + Vite/Rolldown 路由与槽位级异步动态导入，兼顾静态类型校验、Tree-Shaking 与零微前端运行时税。 |
| **Halo Console** | Vue 3 管理端分拆 `api-client`、`console-shared` 与 `console-src`；通过 `definePlugin` 与细粒度扩展点（如 `comment:list-item:operation:create`）实现控制反转。 | 1. 细粒度声明式贡献点（导航、命令面板、仪表盘卡片、行操作、详情 Tab）；<br>2. OpenAPI 生成客户端与控制台 UI 物理分包。 | **舍弃 UMD 全局 `window.Vue` 插件注入方式**：改用标准 ESM 静态组合与按需异步分包，避免版本错配与全量打包退化。 |
| **NocoBase** | 严格微内核（`Application` + `PluginManager`），一切业务皆插件，核心仅管依赖顺序、生命周期与注册表。 | 1. 极简纯 TS 微内核（`@dokidoki/kernel`）与注册/启动/停机生命周期治理；<br>2. 平台壳层对具体业务域零硬编码引用。 | **舍弃全运行时 Schema 解释型低代码内核**：管理台与未来社区前台需要强类型、极致首屏性能与定制化交互手感，不引入低代码运行时解释层。 |
| **KIRAKIRA-Cerasus** | Nuxt + Vue 3 社区视频站，个性化 MD3 风格，`_eases.scss` 自动同步缓动变量，独立 `v-ripple` 指令实现细腻按压与消散手感，深度支持外观偏好定制。 | 1. 独立缓动曲线表与 `v-ripple` 四阶段物理节奏设计；<br>2. 完整承接 DokiDoki 后端 `profiles` 已有外观偏好（色板、彩色侧栏、直角/扁平模式、减弱动效）。 | **舍弃单应用传统平铺目录（全局 `pages/`、`components/`、`stores/`）**：面对 64 个后端业务叶与双宿主长期演进，必须以纵向自治业务域 Layer 替代横向技术分层堆积。 |

---

## 选型防过度设计底线

1. **不做微前端（qiankun / Module Federation）**：同一仓库内通过 Monorepo + Nuxt 4 Layers + Rolldown 动态分包即可实现独立开发、独立按域加载与物理可删，避免多份 Vue 运行时、样式冲突与跨域通信复杂度。
2. **不做多套状态管理混战**：明确两分法——服务端状态全归 `@tanstack/vue-query`，局部跨组件 UI 状态归 `Pinia`，简单页面局部态只用 Vue 原生 `ref`/`shallowRef`。
3. **不做无消费方的抽象空壳**：远期能力（`apps/web`、`packages/media-realtime`、尚无管理端接口的 `layers/domains/library`）只在 `packages/contracts` 保留稳定类型锚点，一期绝不提前创建空包或空目录。
