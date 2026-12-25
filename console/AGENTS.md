# console/AGENTS.md — DokiDoki Admin Console Workspace Guide

本文件说明 `console/` 管理控制台工作区自身的架构分层、设计系统真源与验证入口。顶层思考、逆向细节巡检与团队创作心性遵循 [`autonomous-thinking-and-breakthrough`](../.agents/skills/autonomous-thinking-and-breakthrough/SKILL.md)、[`systemic-deduction-and-walkthrough`](../.agents/skills/systemic-deduction-and-walkthrough/SKILL.md) 与 [`creator-craft-ethos`](../.agents/skills/creator-craft-ethos/SKILL.md)；组件性能、同构渲染、高密度效率工作台构图、系统组合与微交互物理协同 [`master-vue-evan-you`](../.agents/skills/master-vue-evan-you/SKILL.md)、[`master-web-roe-harris`](../.agents/skills/master-web-roe-harris/SKILL.md)、[`master-monolith-dhh-linsley`](../.agents/skills/master-monolith-dhh-linsley/SKILL.md)、[`master-design-karri-jobs`](../.agents/skills/master-design-karri-jobs/SKILL.md)、[`master-craft-rauno-emil`](../.agents/skills/master-craft-rauno-emil/SKILL.md)、[`frontend-system-composition`](../.agents/skills/frontend-system-composition/SKILL.md) 及 [`frontend-design-mindset`](../.agents/skills/frontend-design-mindset/SKILL.md)。

> **专职定位与工作台视觉气质**：`console/` 是面向治理与运维效率的单包 Nuxt 4 + Vue 3 管理控制台工程，采用零色度五层实心表面明度阶梯、4D 工作台外观偏好矩阵（`light/dark × seed × sharp/soft × flat/elevated`）、双平面单轨水波纹（`vRipple` / `.dk-press-*`）、昼夜非对称圆形 View Transition、弹性滑块与中心展开焦点线交互。日常演进保持单向分层边界与 OpenAPI 强类型派生契约，持续打磨干净利落的工作台手感。

## 一、工作区核心边界与因果约定

1. **单包分层单向依赖**：
   - `ui/`（纯设计系统与动效原语，零网络与业务耦合）← `sdk/`（纯 TS OpenAPI 契约、传输客户端与配置校验，零 Vue/Nuxt/UI 依赖）← `platform/{auth,data,i18n,shell}` ← `domains/{overview,identity,site,moderation,video,community,commerce}` ← `app/` 与 `server/`。
   - 业务域 `domains/<A>` 与 `domains/<B>` 彼此不直接导入（含测试）；根级 `nuxt.config.ts` 关闭全局组件与自动导入扫描（`components: []`、`imports.scan: false`）以保持依赖图显式可追踪，跨域协作统一经 `~/sdk` 语义契约或 `~/platform/shell` 版本化扩展槽衔接。
2. **设计系统真源与 4D 外观自洽**：
   - 受管 UI 原语、OKLab/零色度实心语义表面令牌与动效封装以 [`ui/index.ts`](ui/index.ts) 实际导出及 `tests/arch/design-system-layers.test.ts` 为准（保持导出面精炼无空壳，使用轻量 Light DOM 原语而非 `@material/web` Shadow DOM 包装以保障 SSR 水合与令牌穿透）。
   - `app/`、`platform/` 与 `domains/` 统一消费 `~/ui` 语义原语与 `--dk-*` 令牌，使界面在亮/暗色板、种子色、直角（`sharp`）/圆角与扁平（`flat`）/海拔任意组合下自然协调，不散落未封装的裸原生交互标签或硬编码色值；异步数据区保持单一反馈焦点，默认以无边框表面明度差塑造清晰层次。
3. **OpenAPI 强类型派生、服务端缓存与本地临时态分治**：
   - 各业务域接口类型统一从 `~/sdk`（`sdk/generated/openapi.d.ts` `components['schemas']`）编译期派生，不重复维护易与后端脱节的手抄影子 DTO（由 `tests/arch/openapi-contract-derivation.test.ts` 自动核验）。
   - 服务端权威数据经 `~/sdk` + `@tanstack/vue-query` 统一缓存同步；`stores/` 仅承载纯客户端临时交互状态；高敏 `RequireBearerOnly` 路由经 Nitro BFF High-Sec 加密通道与自动提权弹窗闭环。
4. **五语种词包对齐与首帧零闪引导**：
   - `platform/*` 与 `domains/*` 下的 `locales/` 对齐 `en.json`、`zh-Hans.json`、`zh-Hant.json`、`ja.json`、`ko.json` 键集与 `{param}` 占位符；首帧主题与动效偏好引导脚本统一收口于 `~/ui/boot-script`，由 `server/plugins/theme-hydration.ts` 在 Nitro `render:html` 注入 `<head>` 消除首屏闪白。

## 二、验证命令（Linux 环境的 `console/` 下执行）

| 命令 | 用途 |
|---|---|
| `pnpm run sync:openapi` / `pnpm run sync:openapi:check` | 从 `backend/.cache/final-openapi.yaml` 重新生成或校验 `sdk/generated/openapi.d.ts` |
| `pnpm run arch:check` | 运行 `dependency-cruiser`、Oxlint、ESLint 规则与 `tests/arch/*` |
| `pnpm run typecheck` | 运行 `nuxt typecheck` 全量严格类型检查 |
| `pnpm run test:unit` | 运行 `ui/`、`sdk/`、`platform/`、`domains/` 与 `server/` 单元测试 |
| `pnpm run build` | 构建单包控制台生产产物 `.output/`（Nuxt 4 + Vite 8 Rolldown + Nitro） |
| `pnpm run test:e2e` | 运行 Playwright 交互、布局与无障碍端到端测试 |
| `pnpm run verify` | 全量门禁（OpenAPI 漂移 + 架构守卫 + 类型检查 + 单元测试 + 生产构建） |
