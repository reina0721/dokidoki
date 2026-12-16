# 技术选型校验与业界标杆

[← 架构总览](overview.md) · [下一篇：工作区结构与扩展协议 →](workspace-and-extensions.md)

针对管理控制台的前端技术栈逐项核对运行期稳定性、构建体积与长期维护成本，并结合业界成熟后台与社区前端工程实践确立单包精悍底座。

---

## 技术栈选型与落地配置

| 技术维度 | 选型方案 | 工程依据与落地方式 |
|---|---|---|
| **语言与类型系统** | TypeScript Strict | 开启 `strict: true`、`noUncheckedIndexedAccess: true` 与 `verbatimModuleSyntax: true`；依托 Nuxt 4 生成的 `.nuxt/tsconfig.*` 对 `app/`、`server/`、`ui/`、`sdk/`、`platform/`、`domains/` 执行全量 `nuxt typecheck`。 |
| **应用框架** | Nuxt 4 + Vue 3.5 | 采用单包 Nuxt 4 结构（`ssr: false` 专职管理台壳层 + 同进程 Nitro BFF 服务端路由），通过 `pages:extend` 静态挂载各已启用业务域 `domains/*/pages` 路由。 |
| **构建与服务端引擎** | Vite 8（Rolldown + Oxc）+ Nitro | 直接使用 Nuxt 4 内置 Vite 8 与 Rolldown 分包能力，按业务域路由与异步插槽自动切分代码块，避免将全站组件强捆入单一巨型包。 |
| **运行时与包管理** | Node.js 22 LTS + pnpm 12 | pnpm 严格符号链接隔离幽灵依赖；生产容器基于 `node:22-alpine` 以非特权 `USER node` 运行 `.output/server/index.mjs`，并提供不依赖后端存活的自身快检探针 `/_console/healthz`。 |
| **组件与动效底座** | 纯 Vue Light DOM + `reka-ui` + `vue-directive-ripple` | 全部表单、选择框、开关、标签页、模态框、抽屉、命令面板、日期与提示统一封装于 `console/ui/`，复用 KIRAKIRA 同源多波水波纹与昼夜圆形 View Transition，不引入 `@material/web` Shadow DOM 元素。 |
| **服务端状态与局部状态** | `@tanstack/vue-query` v5 + `Pinia`（严格分治） | 服务端权威数据（列表、详情、审核队列、探针、配置 Schema）统一由 `@tanstack/vue-query` 托管缓存、单飞与失效；`Pinia` 与组件 `ref`/`shallowRef` 仅保存纯客户端临时 UI 状态。 |
| **数据表格与虚拟滚动** | `@tanstack/vue-table` + `@tanstack/vue-virtual` | 无头表格引擎融入 `console/ui/` 紧凑桌面密度标尺，支持大结果集虚拟滚动、键盘上下行导航、列级首载骨架与筛选空态快捷重置。 |
| **OpenAPI 契约消费** | `openapi-typescript` + 薄 `ofetch` 客户端 | `console/internal/scripts/sync-openapi.mjs` 从 `backend/.cache/final-openapi.yaml` 生成纯静态 `console/sdk/generated/openapi.d.ts`（零运行时代码膨胀）；`console/sdk/client.ts` 统一处理信封解包、`429 Retry-After`、GET 单飞去重、High-Sec 通道路由与导出流 SHA-256 校验。 |
| **静态分析与边界守卫** | Oxlint + ESLint Flat Config + `dependency-cruiser` + Vitest | Oxlint 执行毫秒级语法检查；ESLint 校验 Vue SFC 与无障碍规则；`dependency-cruiser` 与 `console/tests/arch/*` 锁死单向分层图、UI 封装与 OpenAPI 类型派生。 |

---

## 单核 Vue + Reka UI 设计系统底座

`@material/web` 基于 Lit Shadow DOM 的自定义元素存在异步升级延迟、受控表单状态失步以及原生 `<dialog>` 顶层与浮层焦点割裂等摩擦。`console/ui/` 将全部原子控件与浮层统一建立在纯 Vue Light DOM 与 `reka-ui` 无头无障碍原语之上，结合 TanStack Table/Virtual 与 `vue-directive-ripple` 形成单一组件内核。[控件与交互](design-system-and-motion.md#控件与交互)

### 核心集成特征

- **零 Shadow DOM 水合空白**：全部表单、选择框、开关、标签页与对话框同步输出标准语义 HTML 与 ARIA 属性。
- **输入模态感知的焦点与提示协同**：`console/ui/overlays-adapter/focus-modality.ts` 区分键盘导航与指针操作，统一托管对话框、抽屉、菜单与选择框的焦点归还，消除鼠标关闭弹层后的残留焦点环或误触发提示框。
- **桌面紧凑几何与单轨触觉物理**：顶栏统一 `34px` 共线标尺，表单与筛选栏统一 `36px` 共线标尺；可交互表面共享 KIRAKIRA 同源 `vue-directive-ripple` 多波水波纹与非对称阻尼缓动。

### 选型对比

| 评估维度 | 混用 `@material/web` Shadow DOM + Reka UI | **采用：纯 Vue Light DOM + Reka UI + TanStack + `vue-directive-ripple`（收口 `console/ui/`）** | 无原语纯手写浮层与焦点栈 |
|---|---|---|---|
| **交互物理与视觉一致性** | 存在双套下拉框、双套输入框、双套波纹与焦点恢复冲突 | **完全同源**（全控件共享单一焦点栈、浮层避障、桌面几何标尺与 KIRAKIRA 水波纹） | 易遗漏复杂键盘与屏幕阅读器边界 |
| **中后台复杂组件完备度** | 需跨 Shadow DOM 桥接补丁 | **完备**（虚拟滚动表格、`⌘K` 命令面板、抽屉、分段单选、日期范围无缝协同） | 研发与维护成本高 |
| **可替换性与边界隔离** | 需维护 `shadowRoot` 样式注入胶水 | **清晰**（业务域只消费 `~/ui` 导出的 `Dk*` 语义组件，底层无第三方符号泄露） | 良好 |
| **首屏体积与按需分包** | 额外携带 Lit Web Components 运行时 | **轻量**（零 Lit 运行时开销，重型组件随路由按需拆包） | 良好 |

---

## 开源标杆架构取舍

| 标杆项目 | 借鉴采纳项 | 明确舍弃项与原因 |
|---|---|---|
| **Nuxt 4 目录规范** | `app/` 客户端入口与 `server/` Nitro BFF 物理分离；`pages:extend` 确定性路由装配。 | **舍弃默认全局组件/组合式函数自动扫描与多 Layer 套娃**：显式关闭 `components` 和 `imports.scan`，以显式 `import` 保障静态可分析性。 |
| **Directus / Halo Console** | OpenAPI 契约 SDK 与业务视图物理分层；业务域通过声明式元数据向导航栏、命令面板与跨页插槽注册贡献。 | **舍弃运行期全局插件挂载与多子包构建胶水**：在单包内用 TypeScript 静态注册表与动态 `import()` 懒加载达成同等解耦。 |
| **Grafana UI Extensions** | 带版本号的 `ExtensionPoint` 槽位协议（如 `identity.user-detail.tabs@1`），宿主向插槽传入只读 `context` 并包裹独立错误边界。 | **舍弃运行期远程 SystemJS / Module Federation**：同仓单包编译期类型校验 + Vite 动态分包零微前端运行时税。 |
| **KIRAKIRA-Cerasus** | 复用 `vue-directive-ripple` 多波水波纹（`accelerateOnRelease: false, materialDesignVersion: 2`）、缓动曲线、昼夜圆形 View Transition 与后端 `profiles` 外观偏好体系。 | **舍弃业务代码扁平堆入单一全局 `pages/` + `components/`**：按 7 大治理业务域纵向隔离目录，严禁跨域互引。 |

---

## 防过度设计底线

1. **不做微前端与假微内核启动瀑布**：首屏仅同步注册轻量静态导航与命令元数据，绝不在启动插件里串行 `await` 动态拉取全部业务域代码包；页面与跨域 Tab 均在实际访问或激活时才按需加载。
2. **不做多包空壳预留**：`console/` 只服务管理控制台；未来面向普通用户的 Web + 安卓 App + 桌面端统一在独立 `frontend/` 立项，不在 `console/` 内夹带多宿主抽象层。
3. **不做状态双源镜像**：服务端列表与详情只归 `@tanstack/vue-query`，搜索框与筛选器直接驱动后端查询参数而非在前端对 20 行分页切片做假本地过滤。
