# 技术选型校验与业界标杆

[← 架构设计总索引](frontend-architecture.md) · [下一篇：工作区结构、微内核与扩展协议 →](frontend-arch-workspace-and-extensions.md)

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
| **组件底座** | `@material/web`（Material Web + MD3） | **高风险预警：建议改用「Vue 3 原生 + Reka UI + 官方 MD3 令牌 + 自研 `v-ripple`」** | 详见下文专项评估。Google 已将 `@material/web` 置入维护态，不适合作为大中型管理后台与未来 SSR 社区前台的核心渲染底座。 |
| **服务端缓存与局部状态** | 待细化 | **推荐：`@tanstack/vue-query` + `Pinia`（严格分治）** | 服务端权威数据（列表、详情、审核队列、探针）统一由 `@tanstack/vue-query`（v5）管理，原生支持游标无限滚动、结构共享、`AbortSignal` 取消、过期失效与 Nuxt SSR 脱水/注水；`Pinia` 仅承载客户端临时交互态（侧栏折叠、批量勾选集合、抽屉草稿、未提交筛选态）。*备选*：Pinia Colada 更轻量且贴近 Vue 生态，但在十万级后台复杂分页/并发队列与生态成熟度上，TanStack Vue Query 仍具优势。 |
| **数据表格与虚拟滚动** | 待细化 | **推荐：`@tanstack/vue-table` + `@tanstack/vue-virtual`** | 无头设计（Headless），零样式绑架，与 `@dokidoki/ui` MD3 紧凑密度体系无缝融合；支持 10 万行级虚拟滚动、列宽拖拽、固定列、服务端排序筛选与键盘行焦点。 |
| **OpenAPI 契约消费** | 对接 Go `extcatalog openapi` | **推荐：`openapi-typescript` + 自研薄 `ofetch` 传输层** | 对比 `@hey-api/openapi-ts`：`openapi-typescript` 仅生成纯静态 `.d.ts` 类型（零运行期膨胀、生成产物单一干净），配合基于 `ofetch`（Nuxt/Nitro 原生同构引擎）封装的 `@dokidoki/api-sdk`，可精确统一处理 DokiDoki 的 `Envelope`/`ErrorEnvelope`、`429 Retry-After`、GET 单飞去重、`RequireBearerOnly` 通道路由与 `X-Export-SHA256` 二进制流，不被生成器私有运行时绑死。 |
| **代码检查与边界守卫** | ESLint / Oxlint / Stylelint | **采纳组合：Oxlint + ESLint Flat Config + `dependency-cruiser`** | Oxlint 负责毫秒级基础语法/错误检查；ESLint 负责 Vue SFC 规则、无障碍规则（`eslint-plugin-vuejs-accessibility`）与自定义 AST 守卫（禁裸写 `<md-*>`、禁在 `stores/` 发起 API 请求）；`dependency-cruiser` 负责全仓跨包/跨 Layer 有向无环图强校验。 |

---

## `@material/web` 专项风险评估与三方案对比

在确定 UI 底座前，核查了 `@material/web` 的维护状态、组件覆盖率以及在 Vue 3 / Nuxt 4 下的真实运行表现：

1. **维护态冻结风险**：Google 已将 `@material/web` 移入维护模式（原专职团队转向内部 Wiz 框架），不会从 npm 下架，但官方路线图已冻结，新设计演进（如 Material 3 Expressive）及路线图上长期缺失的复杂组件不会由官方补齐。
2. **中后台组件缺口达 70% 以上**：`@material/web` 仅覆盖基础按钮、文本框、复选框、开关、芯片、对话框等原子原语，完全缺失管理台核心组件——数据表格、下拉多选/组合框（Combobox）、日期时间范围选择器、命令面板（`⌘K`）、抽屉、气泡提示（Tooltip/Popover）、树形控件、分页器、Toast 通知与分栏调节器。
3. **Vue 3 + Nuxt 4 SSR 水合与定制成本**：`@material/web` 基于 Lit Web Components 与 Shadow DOM 构建：
   - 节点注册依赖浏览器全局 `customElements` 与 `window`，在 Nuxt SSR 中输出为空壳标签，极易产生 FOUC 闪烁或水合不匹配，迫使大量组件包裹 `<ClientOnly>`——虽对纯 CSR 管理台尚可忍受，但会直接破坏未来 C 端 `apps/web` 的首屏 SSR、SEO 与 LCP 指标；
   - Shadow DOM 强隔离使高密度后台的精细间距微调与 KIRAKIRA 风格涟漪缓动曲线定制变得繁琐，只能依赖有限的 CSS Custom Properties 与 `::part()` 穿透；
   - Vue 模板中传递复杂对象属性、双向绑定及焦点穿透需额外编写 `.prop` 与事件胶水。
4. **KIRAKIRA-Cerasus 的真实做法**：核查 `KIRAKIRA-DOUGA/KIRAKIRA-Cerasus` 源码可知，其并非直接套壳 `@material/web` Custom Elements，而是基于 **Nuxt + Vue 3 原生组件 + 自定义 SCSS 缓动曲线系统（`_eases.scss`）+ 自研 `v-ripple` 指令（`plugins/vue/ripple.ts`）** 实现高辨识度的个性化 Material Design 手感。

### 三种 UI 底座方案对比

| 评估维度 | 方案 A：全面使用 `@material/web` | 方案 B（推荐）：Vue 3 原生 + Reka UI + 官方 MD3 令牌 + 自研 `v-ripple` | 方案 C：混合适配器（`@material/web` 仅作部分客户端原子 + Reka UI 补齐复合物） |
|---|---|---|---|
| **SSR 与未来 C 端兼容性** | 差（大量 `<ClientOnly>`，FCP/CLS 风险） | **极佳**（100% 标准 HTML SSR，零水合漂移） | 割裂（Console 与 Web 表现不一致） |
| **WCAG 2.2 AA 无障碍与键盘流** | 仅覆盖基础按钮/输入框 | **极佳**（Reka UI 内置 Dialog/Combobox/Menu/Tabs/Tooltip 完整 ARIA 与焦点陷阱） | 良好，但跨 Shadow DOM 焦点管理易出边界问题 |
| **MD3 色彩规范保真度** | 高 | **同等高**（直接使用 Google 官方 `@material/material-color-utilities` HCT 算法生成全套 `--md-sys-color-*` 令牌） | 高 |
| **KIRAKIRA 涟漪与动效定制自由度** | 受限于 `md-ripple` Shadow DOM 内部实现 | **100% 可控**（四阶段按压/滞留/扩散/消散物理曲线与缓动完全自主） | 两套涟漪引擎并存，手感易割裂 |
| **长期维护风险** | 高（上游维护态冻结） | **极低**（Reka UI 与 TanStack 为 Vue 生态一线活跃基建，且全部隔离于 `@dokidoki/ui` 内） | 中（仍携带 Lit 运行时与双套样式心智） |

**推荐结论**：采用 **方案 B**。整个设计系统的对外表面完全收口在 `@dokidoki/ui`（所有业务域只使用 `<DkButton>`、`<DkDataTable>`、`<DkDialog>` 等语义组件与 `v-ripple`）。同时在 `packages/ui/` 内部将「底层无障碍原语适配」收敛于 `primitives-adapter/`（或可选 `material-adapter/`），使替换底层原语库的改动半径锁死在 `packages/ui/` 内部，业务域零修改。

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
