# console/AGENTS.md — DokiDoki Admin Console Workspace Guide

本文件仅定义 `console/` 管理控制台工作区自身的架构边界、设计系统真源与验证入口。顶层思考与边界判断遵循 [`autonomous-thinking-and-breakthrough`](../.agents/skills/autonomous-thinking-and-breakthrough/SKILL.md)；组件性能、同构渲染、效率工具构图、系统组合与微交互工程按需加载 `master-vue-evan-you`、`master-web-roe-harris`、`master-monolith-dhh-linsley`、`master-design-karri-jobs`、`master-craft-rauno-emil`、[`frontend-system-composition`](../.agents/skills/frontend-system-composition/SKILL.md) 及 [`frontend-design-mindset`](../.agents/skills/frontend-design-mindset/SKILL.md)。

> **专职定位与本工作区视觉交互契约**：`console/` 为专职单包 Nuxt 4 + Vue 3 管理控制台工程，完整保持本工作区既有视觉体系、零色度五层实心表面明度阶梯、4D 工作台外观偏好矩阵（`light/dark × seed × sharp/soft × flat/elevated`）、双平面单轨水波纹（`vRipple` / `.dk-press-*`）、昼夜非对称圆形 View Transition、弹性滑块与中心展开焦点线交互。所有日常增量变更遵守单向分层边界与 OpenAPI 强类型派生契约，不退化既有 UI/UX 质感。

## 一、当前工作区核心边界

1. **单包分层单向依赖**：
   - `ui/`（纯设计系统与动效原语，零网络/业务依赖）← `sdk/`（纯 TS OpenAPI 契约、传输客户端与配置校验，零 Vue/Nuxt/UI 依赖）← `platform/{auth,data,i18n,shell}` ← `domains/{overview,identity,site,moderation,video,community,commerce}` ← `app/` 与 `server/`。
   - 业务域 `domains/<A>` 不直接导入 `domains/<B>`（含测试）；根级 `nuxt.config.ts` 显式关闭全局组件与自动导入扫描（`components: []`、`imports.scan: false`），跨域协作仅经 `~/sdk` 语义契约或 `~/platform/shell` 版本化扩展槽解耦。
2. **本工作区设计系统真源与 4D 外观一致性**：
   - 全部受管 UI 原语、OKLab/零色度实心语义表面令牌与动效封装以 [`ui/index.ts`](ui/index.ts) 实际导出及 `tests/arch/design-system-layers.test.ts` 为唯一真源（禁止保留零消费空壳导出，不引入 `@material/web` Shadow DOM 元素）。
   - `app/`、`platform/` 与 `domains/` 统一消费 `~/ui` 语义原语与 `--dk-*` 令牌，在亮/暗色板、种子色、直角（`sharp`）/圆角与扁平（`flat`）/海拔组合下保持自洽，不裸写野生原生交互/结构标签、硬编码色值或底层按压/涟漪私有类名；异步数据区保持单一反馈焦点，默认以无边框表面明度差塑造层次。
3. **OpenAPI 强类型派生、服务端数据缓存与本地临时态分治**：
   - 各业务域接口类型统一从 `~/sdk`（`sdk/generated/openapi.d.ts` `components['schemas']`）编译期派生，禁止维护脱节的手抄影子 DTO（由 `tests/arch/openapi-contract-derivation.test.ts` 强制守护）。
   - 服务端权威数据统一经 `~/sdk` + `@tanstack/vue-query` 管理；`stores/` 仅存放纯客户端临时交互状态；高敏 `RequireBearerOnly` 写读路由统一走 Nitro BFF High-Sec 加密通道与自动提权弹窗。
4. **五语种对齐与首帧零闪引导**：
   - `platform/*` 与 `domains/*` 下的 `locales/` 对齐 `en.json`、`zh-Hans.json`、`zh-Hant.json`、`ja.json`、`ko.json` 键集与 `{param}` 占位符；首帧主题与动效偏好引导脚本统一收口于 `~/ui/boot-script`，由 `server/plugins/theme-hydration.ts` 在 Nitro `render:html` 动态注入 `<head>`。

## 二、验证命令（仅限 Linux 环境的 `console/` 下执行）

| 命令 | 用途 |
|---|---|
| `pnpm run sync:openapi` / `pnpm run sync:openapi:check` | 从 `backend/.cache/final-openapi.yaml` 重新生成或校验 `sdk/generated/openapi.d.ts` |
| `pnpm run arch:check` | 运行 `dependency-cruiser`、Oxlint、ESLint 规则与 `tests/arch/*` |
| `pnpm run typecheck` | 运行 `nuxt typecheck` 全量严格类型检查 |
| `pnpm run test:unit` | 运行 `ui/`、`sdk/`、`platform/`、`domains/` 与 `server/` 单元测试 |
| `pnpm run build` | 构建单包控制台生产产物 `.output/`（Nuxt 4 + Vite 8 Rolldown + Nitro） |
| `pnpm run test:e2e` | 运行 Playwright 交互、布局与无障碍端到端测试 |
| `pnpm run verify` | 全量门禁（OpenAPI 漂移 + 架构守卫 + 类型检查 + 单元测试 + 生产构建） |
