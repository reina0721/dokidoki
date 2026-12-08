# frontend/AGENTS.md — DokiDoki Frontend Engineering Constitution

本文件约束 `frontend/` 工作区全部代码、扩展与守卫行为，与仓库根目录 `AGENTS.md` 同源。

## 一、核心单向依赖与零耦合铁律

1. **包与层单向依赖**：
   - `packages/kernel`：纯 TypeScript，零 Vue、Nuxt、ofetch、UI 原语依赖。
   - `packages/contracts`：仅依赖 `packages/kernel` 公开类型。
   - `packages/{config,api-sdk,ui,nuxt-kit}`：不得反向依赖 `layers/*` 或 `apps/*`；`packages/ui` 不得依赖 `packages/api-sdk`。
   - `layers/platform/*`：不得反向依赖 `layers/domains/*` 或 `apps/*`。
   - `layers/domains/<A>`：**严禁直接导入任意 `layers/domains/<B>`**（包括相对路径、工作区包名或隐式 Nuxt 自动导入）；跨域协作一律走 `packages/contracts` 的 `EntityRef` 语义路由或带版本号的 `ExtensionPoint` 槽位。
2. **关闭业务域全局自动导入**：
   - 每个 `layers/domains/*/nuxt.config.ts` 必须声明 `components: []` 与 `imports: { scan: false }`，防止跨层隐式符号泄露。
3. **UI 封装边界与无边框 MD3 美学**：
   - 仅 `packages/ui/material-adapter/` 可按需导入 `@material/web/*/*.js`（严禁导入 `@material/web/all.js`）；仅 `packages/ui/overlays-adapter/` 可导入 `reka-ui`、`@tanstack/vue-table`、`@tanstack/vue-virtual`。
   - 业务域与平台层严禁裸写 `<md-*>` 标签，统一消费 `@dokidoki/ui` 导出的 `Dk*` 语义组件与 `v-ripple`。
   - 默认外观遵循无边框 MD3 表面色阶 + `<md-elevation>` 凸浮卡片（`DkElevatedCard`），不堆积硬描边与横向分割线。
4. **服务端状态与局部 UI 态分治**：
   - 服务端权威数据统一经 `@dokidoki/api-sdk` + `@tanstack/vue-query` 缓存管理；`stores/` 仅存放客户端临时 UI 状态，严禁在 Store 中调用 API 缓存实体列表。
5. **五语种完备与域自治**：
   - 每个启用 Layer 在 `locales/` 下维护 `en.json`、`zh-Hans.json`、`zh-Hant.json`、`ja.json`、`ko.json`，键集与 `{param}` 占位符必须与 `en.json` 100% 对齐，且键名以 `<namespace>.` 开头。

## 二、常用验证命令（在 `frontend/` 下执行）

| 命令 | 用途 |
|---|---|
| `pnpm run sync:openapi` | 从 `backend/.cache/final-openapi.yaml` 重新生成 `packages/api-sdk` 类型 |
| `pnpm run arch:check` | 运行 `dependency-cruiser`、Oxlint、ESLint 封装规则与 `tests/arch/*` |
| `pnpm run test:unit` | 运行全部包与业务域单元测试 |
| `pnpm run build:console` | 构建 `apps/console`（Nuxt 4 + Vite 8 Rolldown + Nitro） |
| `pnpm run test:arch:removal` | 执行物理删域冷验收（摘除单个业务域验证零报错与零产物残留） |
| `pnpm run verify` | 全量端到端门禁（OpenAPI 漂移 + 架构守卫 + 单测 + 构建 + 删域验收） |
