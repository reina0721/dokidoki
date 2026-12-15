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
| **组件底座** | 单核 Vue Light DOM + `reka-ui` | **采纳（清退 `@material/web` 双轨 Web Components）** | 表单、选择框、开关、单选/分段切换、标签页、模态框、抽屉、命令面板、日期与提示统一收口至 `@dokidoki/ui` 内部的 Vue + Reka UI 无头原语，配合 TanStack 虚拟表格与 `vue-directive-ripple` 单轨涟漪。 |
| **服务端缓存与局部状态** | 待细化 | **推荐：`@tanstack/vue-query` + `Pinia`（严格分治）** | 服务端权威数据（列表、详情、审核队列、探针）统一由 `@tanstack/vue-query`（v5）管理，原生支持游标无限滚动、结构共享、`AbortSignal` 取消、过期失效与 Nuxt SSR 脱水/注水；`Pinia` 仅承载客户端临时交互态（侧栏折叠、批量勾选集合、抽屉草稿、未提交筛选态）。*备选*：Pinia Colada 更轻量且贴近 Vue 生态，但在十万级后台复杂分页/并发队列与生态成熟度上，TanStack Vue Query 仍具优势。 |
| **数据表格与虚拟滚动** | 待细化 | **推荐：`@tanstack/vue-table` + `@tanstack/vue-virtual`** | 无头设计（Headless），零样式绑架，与 `@dokidoki/ui` MD3 紧凑密度体系无缝融合；支持 10 万行级虚拟滚动、列宽拖拽、固定列、服务端排序筛选与键盘行焦点。 |
| **OpenAPI 契约消费** | 对接 Go `extcatalog openapi` | **推荐：`openapi-typescript` + 自研薄 `ofetch` 传输层** | 对比 `@hey-api/openapi-ts`：`openapi-typescript` 仅生成纯静态 `.d.ts` 类型（零运行期膨胀、生成产物单一干净），配合基于 `ofetch`（Nuxt/Nitro 原生同构引擎）封装的 `@dokidoki/api-sdk`，可精确统一处理 DokiDoki 的 `Envelope`/`ErrorEnvelope`、`429 Retry-After`、GET 单飞去重、`RequireBearerOnly` 通道路由与 `X-Export-SHA256` 二进制流，不被生成器私有运行时绑死。 |
| **代码检查与边界守卫** | ESLint / Oxlint / Stylelint | **采纳组合：Oxlint + ESLint Flat Config + `dependency-cruiser`** | Oxlint 负责毫秒级基础语法/错误检查；ESLint 负责 Vue SFC 规则、无障碍规则（`eslint-plugin-vuejs-accessibility`）与自定义 AST 守卫（禁裸写 `<md-*>`、禁在 `stores/` 发起 API 请求）；`dependency-cruiser` 负责全仓跨包/跨 Layer 有向无环图强校验。 |

---

## 单核 Vue + Reka UI 设计系统底座

`@material/web` 上游处于维护模式，且基于 Lit Shadow DOM 的自定义元素存在异步升级延迟、受控表单状态失步以及原生 `<dialog>` 顶层与轻量 DOM 浮层割裂等结构性摩擦。`@dokidoki/ui` 将全部原子控件与浮层统一建立在纯 Vue Light DOM 与 `reka-ui` 无头无障碍原语之上，结合 TanStack Table/Virtual 与 `vue-directive-ripple` 形成单一组件内核。[控件与交互](design-system-and-motion.md#控件与交互)

### 核心集成特征

- **零 Shadow DOM 异步水合空白**：全部表单、选择框、开关、标签页与对话框在首帧同步输出标准 HTML 与 ARIA 角色，同时兼容 `apps/console`（CSR）与未来 `apps/web`（SSR）双宿主渲染。
- **输入模态感知的焦点与提示协同**：`packages/ui/src/overlays-adapter/focus-modality.ts` 在文档捕获阶段区分键盘导航与指针操作，统一托管对话框、抽屉、菜单与选择框的焦点归还，杜绝鼠标关闭弹层后残留键盘焦点环或误触发悬停提示框。
- **桌面紧凑几何与单轨触觉物理**：顶栏统一 `34px` 共线标尺，表单与筛选栏统一 `36px` 共线标尺；所有可交互表面共享 KIRAKIRA 同源 `vue-directive-ripple` 多波水波纹与非对称阻尼缓动。

### 选型对比

| 评估维度 | 混用 `@material/web` Shadow DOM + Reka UI | **采用：纯 Vue Light DOM + Reka UI 无头原语 + TanStack + `vue-directive-ripple`（全收口 `@dokidoki/ui`）** | 无原语纯手写浮层与焦点栈 |
|---|---|---|---|
| **交互物理与视觉一致性** | 存在双套下拉框、双套输入框、双套波纹与焦点恢复冲突 | **完全同源**（全控件共享单一焦点栈、浮层避障、桌面几何标尺与 KIRAKIRA 水波纹） | 易遗漏复杂键盘与屏幕阅读器边界 |
| **中后台复杂组件完备度** | 需跨 Shadow DOM 桥接补丁 | **100% 完备**（虚拟滚动表格、`⌘K` 命令面板、抽屉、分段单选、日期范围无缝协同） | 研发与维护成本高 |
| **可替换性与边界隔离** | 需维护 `shadowRoot` 样式注入胶水 | **极佳**（业务域只消费 `Dk*` 语义组件，底层无第三方符号泄露） | 良好 |
| **首屏体积与 SSR 兼容性** | 额外携带 Lit Web Components 运行时且 SSR 受限 | **极佳**（零 Lit 运行时开销，SSR 首帧直出零闪烁） | 良好 |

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
| **KIRAKIRA-Cerasus** | Nuxt + Vue 3 社区视频站，个性化 MD3 风格，`_eases.scss` 缓动变量体系，官方抽离 `vue-directive-ripple` 实现舒展多波水波纹与前景置顶手感，深度支持外观偏好定制。 | 1. 对齐 `_eases.scss` 缓动曲线并直接复用 `vue-directive-ripple` 单轨多波水波纹（`accelerateOnRelease: false, materialDesignVersion: 2`）；<br>2. 完整承接 DokiDoki 后端 `profiles` 已有外观偏好（色板、彩色侧栏、直角/扁平模式、减弱动效）。 | **舍弃单应用传统平铺目录（全局 `pages/`、`components/`、`stores/`）**：面对 64 个后端业务叶与双宿主长期演进，必须以纵向自治业务域 Layer 替代横向技术分层堆积。 |

---

## 选型防过度设计底线

1. **不做微前端（qiankun / Module Federation）**：同一仓库内通过 Monorepo + Nuxt 4 Layers + Rolldown 动态分包即可实现独立开发、独立按域加载与物理可删，避免多份 Vue 运行时、样式冲突与跨域通信复杂度。
2. **不做多套状态管理混战**：明确两分法——服务端状态全归 `@tanstack/vue-query`，局部跨组件 UI 状态归 `Pinia`，简单页面局部态只用 Vue 原生 `ref`/`shallowRef`。
3. **不做无消费方的抽象空壳**：远期能力（`apps/web`、`packages/media-realtime`、尚无管理端接口的 `layers/domains/library`）只在 `packages/contracts` 保留稳定类型锚点，一期绝不提前创建空包或空目录。
