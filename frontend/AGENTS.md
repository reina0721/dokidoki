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
3. **UI 深模块封装、七层设计系统架构与无边框表面美学**：
   - `@dokidoki/ui` 按七层架构组织：**L1 基础与语义令牌层**（`tokens/scales.css`、`tokens/surfaces.css` 与 `tokens/palette.ts` 1:1 对齐 OKLab 种子色及零色度中性表面，`packages/ui/src/` 全量组件消费 `--dk-text-*` 字阶令牌）、**L2 排版与数据展示层**（`typography/` 下的 `DkText`、`DkCellMeta`、`DkKeyValue`、`DkCodeBlock`、`DkKbd`）、**L3 空间布局与区块韵律层**（`layout/` 下的 `DkStack`、`DkGrid`、`DkSection`、`DkDivider`）、**L4 双向过渡与时间物理层**（`motion-ripple/` 单轨多波水波纹与 `motion/` 下的高度锚定双向 `DkStageTransition`、互斥状态 `DkStateTransition`、动态集合 `DkAnimatedList`、`DkCollapse`、`DkRouteProgress` 及 `useAsyncVisualState` 冷热分离治理器）、**L5 异步状态边界与反馈层**（`feedback/` 下的四态边界 `DkAsyncBoundary`、自完成满格淡出 `DkLinearProgress`、`DkSkeleton`、`DkBanner`、`DkSpinner`）、**L6 原子交互控件与身份原语**（含 `DkAvatar` 与等尺寸无抖加载 `DkButton`）、**L7 复合工作台构图模式**。底层无头组件、浮层、虚拟表格与动效原语（`reka-ui`、`@tanstack/*`、`vue-directive-ripple`）统一封闭在 `packages/ui/src/` 各子目录内，不引入 `@material/web` 或 `<md-*>` Shadow DOM 异构自定义元素，且底层实现不泄露至顶层导出。
   - `apps/` 与 `layers/` 不裸写 `<md-*>` 标签或野生原生表单/交互控件（`<button>`、`<select>`、`<textarea>`、`<dialog>`、`<progress>`、除 `file`/`hidden`/`color` 外的 `<input>` 及 `role="button"`），统一消费 `@dokidoki/ui` 语义原语；异步数据区严格区分「首次冷加载」（无已结算数据时展示 `DkSkeleton`）与「已结算热刷新」（含已确认为 `0` 条记录的空列表，保持在屏视图稳定并由常驻 `:active` 的 `DkLinearProgress` 完成最短驻留与满格淡出收尾），互斥视图切换经双向 `out-in` 过渡衔接，杜绝新旧 DOM 同屏重叠、外部 `v-if` 半途拔除进度条或以空状态组件冒充加载态。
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
