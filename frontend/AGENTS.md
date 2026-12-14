# frontend/AGENTS.md — DokiDoki Frontend Engineering Constitution

本文件定义 `frontend/` 工作区的核心架构不变量与验证基线，与仓库根目录 `AGENTS.md` 同源。执行任务前以 [`autonomous-thinking-and-breakthrough`](../.agents/skills/autonomous-thinking-and-breakthrough/SKILL.md) 为顶层思考与约束反审透镜；涉及界面构图、表面色阶、物理动效、外部参考吸收或视觉走查时，同步加载 [`frontend-design-mindset`](../.agents/skills/frontend-design-mindset/SKILL.md)。当局部守卫或既有封装阻碍本质更优解时，须直接突破并同步校准对应守卫，不在过时框框内堆砌适配胶水。

## 一、核心架构不变量

1. **包与层单向依赖**：
   - `packages/kernel`：纯 TypeScript，零 Vue、Nuxt、ofetch、UI 原语依赖。
   - `packages/contracts`：仅依赖 `packages/kernel` 公开类型。
   - `packages/{config,api-sdk,ui,nuxt-kit}`：不反向依赖 `layers/*` 或 `apps/*`；`packages/ui` 不依赖 `packages/api-sdk`。
   - `layers/platform/*`：不反向依赖 `layers/domains/*` 或 `apps/*`。
   - `layers/domains/<A>`：不直接导入任意 `layers/domains/<B>`（含相对路径、工作区包名或隐式 Nuxt 自动导入）；跨域协作通过 `packages/contracts` 的 `EntityRef` 语义路由或带版本号的 `ExtensionPoint` 槽位解耦。
2. **业务域全局自动导入隔离**：
   - 每个 `layers/domains/*/nuxt.config.ts` 显式关闭全局组件与自动导入扫描（`components: []`、`imports.scan: false`），防止跨层隐式符号泄露。
3. **UI 深模块封装、十层完备设计系统架构与无边框表面美学**：
   - `@dokidoki/ui` 按行业标准十层架构组织：**L1 令牌与多维偏好水合层**（`tokens/scales.css`、`tokens/surfaces.css` 与 `tokens/palette.ts` 1:1 对齐 OKLab 种子色及零色度中性表面，全工作区样式统一消费 `--dk-text-*` 字阶令牌与 `--dk-surface-*` 深浅对称语义表面令牌，同步托管 `density`、`loadingStyle`、`skeletonAnimation` 与 `reducedMotion` 首帧零闪水合）、**L2 排版与微复制层**（`typography/` 下的 `DkText`、`DkCellMeta`、`DkKeyValue`、`DkCodeBlock`、`DkKbd`、`DkCopyable`）、**L3 空间布局、受管导航与唯一双栏主从容器层**（`layout/` 下的 `DkStack`、`DkGrid`、`DkSection`、`DkNavItem`、`DkQueueItem`、`DkMasterDetailLayout`、`DkSettingGroup`、`DkSettingRow`、`DkStickyActionBar` 及 `DkWorkPage`）、**L4 双向过渡、双层涟漪与触觉物理层**（`motion-ripple/` 下底层与遮罩双平面水波纹、紧凑控件微缩与通栏表面零位移按压分流，以及 `motion/` 下的 `useSlidingIndicator`、`DkStageTransition`、`DkStateTransition`、`DkRefreshVeil`、`DkAnimatedList`、`DkCollapse`、`DkRouteProgress` 及多策略 `useAsyncVisualState`）、**L5 可组合 DIY 骨架屏与结构蓝图库**（`skeleton/` 下的原子骨块 `DkSkeletonGroup`、`DkSkeletonBone`、`DkSkeletonAvatar`、`DkSkeletonText`、`DkSkeletonControl`、`DkSkeletonCell` 与 6 套复合结构蓝图 `DkSkeletonStatGrid`、`DkSkeletonChart`、`DkSkeletonTable`、`DkSkeletonForm`、`DkSkeletonKeyValue`、`DkSkeletonSplitView`）、**L6 单一焦点异步状态边界与反馈层**（`feedback/` 下的 `DkAsyncBoundary`、`DkLinearProgress`、`DkBanner`、`DkSpinner` 及 `DkToastHost`）、**L7 原子表单、滑块分段与选卡控件层**（含共享胶囊滑块 `DkSegmentedControl`、支持图文上层涟漪投影的纯按钮 `DkOptionCard`、等尺寸无抖加载 `DkButton`）、**L8 纵向弹性竖杠导航、横向标签、向导与分页寻路层**（共享弹性竖杠滑块 `DkVerticalTabs`、`DkTabs`、`DkStepper`、`DkBreadcrumbs`、等高内联 `DkPagination`、`DkCommandPalette`）、**L9 虚拟表、矩阵表与可视化原语层**（零按压列偏移与列级骨架感知 `DkDataTable`、收编语义表格的 `DkSimpleTable`、零顶线污染 `DkStatCard`、`DkMeter`、`DkAvatar`）、**L10 受管浮层与公式化静态守卫层**（`overlays-adapter/` 与 `tests/arch/design-system-layers.test.ts`）。底层无头组件、浮层、虚拟表格与动效原语（`reka-ui`、`@tanstack/*`、`vue-directive-ripple`）统一封闭在 `packages/ui/src/` 各子目录内，禁止保留零消费空壳导出，亦不引入 `@material/web` 或 `<md-*>` Shadow DOM 异构自定义元素。
   - `apps/` 与 `layers/` 不裸写 `<md-*>` 标签、野生原生表单/交互控件（`<button>`、`<select>`、`<textarea>`、`<dialog>`、`<progress>`、除 `file`/`hidden`/`color` 外的 `<input>` 及 `role="button"`）、野生结构语义标签（`<table>`、`<fieldset>`、`<hr>`、`<kbd>`）、裸 `v-ripple` 指令或底层按压物理类（`dk-action-surface`、`dk-press-*`、`dk-nav-surface`），亦不在 `DkStatCard` 或业务视图卡片顶部散落并发 `DkLinearProgress` 条形码；异步数据区统一遵循**单一反馈焦点**并支持用户个性化加载策略（默认 `veil` 柔光幕布过渡、可选 `skeleton` 1:1 结构骨架重绘、可选 `minimal` 极简静默及 `reducedMotion` 一键静默），互斥视图经双向 `out-in`（`type="transition"`）无重叠衔接。
   - 同一宿主内的全部可交互表面（按钮、图标按钮、筛选芯片、菜单、表格行、日期触发器、导航与可交互卡片）共享单一连贯的按压与涟漪物理机制以及输入模态感知的焦点/提示契约（监听 `@row-click` 的 `DkDataTable` 提供 `row-action-label`；监听 `@click` 的卡片/行声明 `href` 或 `interactive`；纯图标动作具备本地化可读标签；弹层关闭归还焦点时不残留指针焦点环或粘留提示框）。
   - 默认外观依靠无边框表面明度阶梯与受控海拔塑造空间层次，不堆积装饰性硬描边与分割线（高对比度无障碍模式 `@media (forced-colors: active)` 按需提供清晰轮廓）。
4. **服务端权威态与客户端局部 UI 态分治**：
   - 服务端权威数据经 `@dokidoki/api-sdk` + `@tanstack/vue-query` 统一管理；`stores/` 仅承载客户端临时交互状态，不在 Store 中直接发起接口请求缓存实体列表。
5. **五语种完备与域自治**：
   - 每个启用 Layer 在 `locales/` 下维护 `en.json`、`zh-Hans.json`、`zh-Hant.json`、`ja.json`、`ko.json`，键集与 `{param}` 占位符与 `en.json` 对齐且键名以 `<namespace>.` 开头。
6. **偏好单一真源与动态首帧引导**：
   - 控制台偏好存储键与零依赖首帧引导脚本集中收口于 `@dokidoki/ui/boot-script` 单一真源，经服务端 Nitro `render:html` 渲染阶段动态注入 `<head>`（不在 `nuxt.config.ts` 中构建期静态烘死）；Vue 组件与页面统一经 `updateVisualSettings()` 驱动语言与外观变更。

## 二、常用验证命令（在 `frontend/` 下执行）

| 命令 | 用途 |
|---|---|
| `pnpm run sync:openapi` / `pnpm run sync:openapi:check` | 从 `backend/.cache/final-openapi.yaml` 重新生成或校验 `packages/api-sdk` 类型（后端契约变更后需先在 `backend/` 重导出） |
| `pnpm run arch:check` | 运行 `dependency-cruiser`、Oxlint、ESLint 封装与交互规则及 `tests/arch/*` |
| `pnpm run typecheck` | 运行控制台 `nuxt typecheck` 与 `packages/*` 严格类型检查 |
| `pnpm run test:unit` | 运行全部包与业务域单元测试 |
| `pnpm run build:console` | 构建 `apps/console`（Nuxt 4 + Vite 8 Rolldown + Nitro） |
| `pnpm run test:arch:removal` | 执行物理删域冷验收（摘除单个业务域验证零报错与零产物残留） |
| `pnpm run test:e2e` | 运行 Playwright 控制台交互、布局与无障碍端到端套件 |
| `pnpm run verify` | 全量门禁（OpenAPI 漂移 + 架构守卫 + 单测 + 构建 + 删域验收） |
