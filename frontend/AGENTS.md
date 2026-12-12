# frontend/AGENTS.md — DokiDoki Frontend Engineering Constitution

本文件约束 `frontend/` 工作区全部代码、扩展与守卫行为，与仓库根目录 `AGENTS.md` 同源；涉及界面构图、表面色阶、物理动效、全状态叙事、外部参考转译或视觉走查时，同步加载 [`frontend-design-mindset`](../.agents/skills/frontend-design-mindset/SKILL.md)。

## 一、核心单向依赖与零耦合铁律

1. **包与层单向依赖**：
   - `packages/kernel`：纯 TypeScript，零 Vue、Nuxt、ofetch、UI 原语依赖。
   - `packages/contracts`：仅依赖 `packages/kernel` 公开类型。
   - `packages/{config,api-sdk,ui,nuxt-kit}`：不得反向依赖 `layers/*` 或 `apps/*`；`packages/ui` 不得依赖 `packages/api-sdk`。
   - `layers/platform/*`：不得反向依赖 `layers/domains/*` 或 `apps/*`。
   - `layers/domains/<A>`：**严禁直接导入任意 `layers/domains/<B>`**（包括相对路径、工作区包名或隐式 Nuxt 自动导入）；跨域协作一律走 `packages/contracts` 的 `EntityRef` 语义路由或带版本号的 `ExtensionPoint` 槽位。
2. **关闭业务域全局自动导入**：
   - 每个 `layers/domains/*/nuxt.config.ts` 必须声明 `components: []` 与 `imports: { scan: false }`，防止跨层隐式符号泄露。
3. **UI 封装边界、单轨涟漪触觉与无边框 MD3 美学**：
   - 仅 `packages/ui/src/material-adapter/` 可按需导入 `@material/web/*/*.js`（严禁导入 `@material/web/all.js`）；仅 `packages/ui/src/overlays-adapter/` 可导入 `reka-ui`、`@tanstack/vue-table`、`@tanstack/vue-virtual`；仅 `packages/ui/src/motion-ripple/` 可导入 `vue-directive-ripple`（复用 KIRAKIRA 官方水波纹实现，严禁手搓涟漪引擎或形成按钮与导航双轨分裂涟漪）。
   - `apps/` 与 `layers/` 严禁裸写 `<md-*>` 标签、原生表单/交互控件（`<button>`、`<select>`、`<textarea>`、`<dialog>`、`<progress>`、除 `file`/`hidden`/`color` 外的 `<input>` 及 `role="button"`），统一消费 `@dokidoki/ui` 导出的 `Dk*` 语义组件与 `v-ripple`。
   - 交互可访问性由 ESLint 架构规则强拦截：监听 `@row-click` 的 `DkDataTable` 须提供 `row-action-label`；监听 `@click` 的 `DkStatCard`/`DkTonalRow`/`DkElevatedCard` 须声明 `href` 或 `interactive`；纯图标动作使用带本地化 `label` 的 `DkIconButton`（或为 `DkButton` 提供可读标签）。
   - 默认外观遵循无边框 MD3 表面色阶 + `<md-elevation>` 凸浮卡片（`DkElevatedCard`），不堆积硬描边与横向分割线。
4. **服务端状态与局部 UI 态分治**：
   - 服务端权威数据统一经 `@dokidoki/api-sdk` + `@tanstack/vue-query` 缓存管理；`stores/` 仅存放客户端临时 UI 状态，严禁在 Store 中调用 API 缓存实体列表。
5. **五语种完备与域自治**：
   - 每个启用 Layer 在 `locales/` 下维护 `en.json`、`zh-Hans.json`、`zh-Hant.json`、`ja.json`、`ko.json`，键集与 `{param}` 占位符必须与 `en.json` 100% 对齐，且键名以 `<namespace>.` 开头。
6. **偏好存储主权与首帧脚本动态注入**：
   - 控制台偏好存储键与首帧引导脚本唯一定义于 `packages/ui/src/tokens/boot-script.ts`（子路径 `@dokidoki/ui/boot-script`）；严禁在 `apps/console/nuxt.config.ts` 静态烘焙引导脚本，统一由 `apps/console/server/plugins/theme-hydration.ts` 通过 Nitro `render:html` 动态注入。
   - Vue 页面与组件严禁绕过 `updateVisualSettings()` 直接调用 `setLocale` 或 `setConsoleLocale`。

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
