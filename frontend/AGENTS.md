# frontend/AGENTS.md — DokiDoki Frontend Workspace Guide

本文件仅定义 `frontend/` 当前工作区的边界约定与验证入口。思考与破壁准则遵循 [`autonomous-thinking-and-breakthrough`](../.agents/skills/autonomous-thinking-and-breakthrough/SKILL.md)；组件性能、同构渲染、界面构图与微交互手感按需加载 `master-vue-evan-you`、`master-fullstack-web-antfu-roe`、`master-monolith-dhh-linsley`、`master-design-karri-jobs`、`master-craft-rauno-emil` 及 [`frontend-design-mindset`](../.agents/skills/frontend-design-mindset/SKILL.md)。

> **演进弹性原则**：以下分层描述反映 `frontend/` 当前落地的工程地基。日常增量任务在未启动专项重构前须遵守既有边界跑通门禁；当获授权执行前端瘦身重构或从零规划新应用（如 `apps/web`）时，以与后端 OpenAPI 契约干净对齐和真实运行效率为最高准绳，允许删减过重的中间封装并同步更新 `tests/arch/*`。

## 一、当前工作区核心边界

1. **包与层单向依赖**：
   - `packages/kernel`（纯 TS，零框架/网络/UI 依赖）← `packages/contracts` ← `packages/{config,api-sdk,ui,nuxt-kit}`（`packages/ui` 不依赖 `api-sdk`）← `layers/platform/*` ← `layers/domains/*` ← `apps/*`。
   - 业务域 `layers/domains/<A>` 不直接导入 `layers/domains/<B>`，且各业务域 `nuxt.config.ts` 显式关闭全局组件与自动导入扫描（`components: []`、`imports.scan: false`），跨域仅经 `packages/contracts` 语义引用或版本化扩展槽解耦。
2. **设计系统真源与交互一致性（不在此硬编码具体组件清单）**：
   - 全部受管 UI 原语、OKLab/零色度语义表面令牌与动效封装以 [`packages/ui/src/index.ts`](packages/ui/src/index.ts) 实际导出及 `tests/arch/design-system-layers.test.ts` 为唯一真源（禁止保留零消费空壳导出，不引入 `@material/web` Shadow DOM 元素）。
   - `apps/` 与 `layers/` 统一消费 `@dokidoki/ui` 语义原语与 `--dk-*` 令牌，不裸写野生原生交互/结构标签、硬编码色值或底层按压/涟漪私有类名；异步数据区保持单一反馈焦点，全部可交互表面共享统一的触觉反馈、可见键盘焦点与本地化无障碍标签，默认以无边框表面明度差塑造层次。
3. **服务端数据缓存与本地临时态分治**：
   - 服务端权威数据统一经 `@dokidoki/api-sdk` + `@tanstack/vue-query` 按契约键管理；`stores/` 仅存放纯客户端临时交互状态，不在 Store 中发请求囤积实体列表。
4. **五语种对齐与首帧零闪引导**：
   - 每个启用 Layer 在 `locales/` 下对齐 `en.json`、`zh-Hans.json`、`zh-Hant.json`、`ja.json`、`ko.json` 键集与 `{param}` 占位符；首帧主题与动效偏好引导脚本统一收口于 `@dokidoki/ui/boot-script` 动态注入 `<head>`。

## 二、验证命令（仅限 Linux 环境的 `frontend/` 下执行）

| 命令 | 用途 |
|---|---|
| `pnpm run sync:openapi` / `pnpm run sync:openapi:check` | 从 `backend/.cache/final-openapi.yaml` 重新生成或校验 `packages/api-sdk` 类型 |
| `pnpm run arch:check` | 运行 `dependency-cruiser`、Oxlint、ESLint 规则与 `tests/arch/*` |
| `pnpm run typecheck` | 运行 `nuxt typecheck` 与 `packages/*` 严格类型检查 |
| `pnpm run test:unit` | 运行包与业务域单元测试 |
| `pnpm run build:console` | 构建 `apps/console`（Nuxt 4 + Vite 8 Rolldown + Nitro） |
| `pnpm run test:arch:removal` | 执行单业务域摘除冷构建验收 |
| `pnpm run test:e2e` | 运行 Playwright 交互、布局与无障碍端到端测试 |
| `pnpm run verify` | 全量门禁（OpenAPI 漂移 + 架构守卫 + 单测 + 构建 + 删域验收） |
