# frontend/AGENTS.md — DokiDoki Community Client Workspace Guide

本文件定义 `frontend/` 社区客户端工作区（Web 网页端 + 未来电脑桌面端与安卓 App 共享底座）的架构边界、视觉流派挂载、页面编排契约、自研与成熟内核红线及验证命令。顶层思考与边界判断遵循 [`autonomous-thinking-and-breakthrough`](../.agents/skills/autonomous-thinking-and-breakthrough/SKILL.md)。

> **强制挂载的视觉、组合与交互 Skills 组合**：进入 `frontend/` 开发或评审任何页面与组件时，必须同时遵循 [`style-luminous-acrylic-expressive`](../.agents/skills/style-luminous-acrylic-expressive/SKILL.md)（本工作区专属净白清透画布、高明度鲜活主色 OKLab 混色、三级无框表面天花板、局部钳制封面氛围、无框光学亚克力、触屏防误触柔边水波纹与空间连续编排流派）、[`frontend-system-composition`](../.agents/skills/frontend-system-composition/SKILL.md)、[`master-design-world-and-delight`](../.agents/skills/master-design-world-and-delight/SKILL.md)、[`master-craft-rauno-emil`](../.agents/skills/master-craft-rauno-emil/SKILL.md)、[`frontend-design-mindset`](../.agents/skills/frontend-design-mindset/SKILL.md)、[`master-react-abramov-vercel`](../.agents/skills/master-react-abramov-vercel/SKILL.md)、[`master-web-roe-harris`](../.agents/skills/master-web-roe-harris/SKILL.md)、[`master-monolith-dhh-linsley`](../.agents/skills/master-monolith-dhh-linsley/SKILL.md) 与 [`master-product-community-soul`](../.agents/skills/master-product-community-soul/SKILL.md)（按业务场景按需挂载 `master-media-realtime-streaming`、`master-growth-pg-coldstart`、`lifecycle-public-launch-readiness`）。
> **严禁串台**：本工作区不加载管理后台专用的 `master-design-karri-jobs`，严禁套用 `console/` 的密集后台表格外观、多框线布局或 Nuxt/Vue 架构习惯。

## 一、核心工程边界与单向依赖

1. **包级单向依赖、设计系统内聚与页面编排契约（零逆向、零跨业务域私调、零原生交互标签逃逸、零交互嵌套违规）**：
   - `packages/host-ports`（纯 TS 7 个跨端窄插口 + `adapters-web`）与 `packages/contracts-sdk`（纯 TS OpenAPI 派生契约、双模单飞防误杀传输与 16 频道分片实时池）保持零 React / 零浏览器专有 DOM 强绑定；
   - `packages/i18n`（五语种协商与本地化格式器）← `packages/design-system`（净白/曜黑色彩令牌、五语种 CJK 地区字族路由、无框通透亚克力、柔边水波纹、空间与状态编排原语、多体裁复合插槽与 `@base-ui/react` 原语）← `packages/app-shell`（桌面无框悬浮亚克力胶囊 Dock + 通透搜索顶栏 / 窄屏胶囊底栏 + 外观个性化工作台 + 原位登录续接）← `packages/domains/*` ← `apps/web`；
   - 各业务域 `packages/domains/<A>` 严禁直接导入 `packages/domains/<B>`，各自就近持有 `locales/{zh-Hans,zh-Hant,en,ja,ko}.json` 五语种词包；`packages/*` 严禁反向导入 `apps/*`；`packages/design-system` 之外严禁裸写原生 `<button>`、`<input>`、`<select>`、`<textarea>` 标签，严禁在 `role="button"` 容器内嵌子交互按钮；阶段一零桌面/安卓空壳目录；
   - 拼装任何列表流、多体裁卡片、条件折叠区、异步骨架与乐观互动前，必须遵循 [`docs/architecture/composition-and-choreography.md`](docs/architecture/composition-and-choreography.md) 声明的复合插槽、三级表面上限、`@container` 容器查询与空间编排规范，禁止在业务页面散落 `0ms` 生硬条件卸载或多层“卡套卡”嵌套。
2. **契约派生与跨端宿主隔离**：
   - 全部后端接口类型由 `backend/.cache/final-openapi.yaml` 经 `pnpm run sync:openapi` 派生至 `packages/contracts-sdk/src/generated/openapi.d.ts`，严禁维护手写影子 DTO；
   - 业务域与上层模块严禁绕过 `@dokidoki/host-ports` 裸调 `localStorage`、`document.cookie`、`navigator.mediaSession`、`SharedWorker` 或写死单平台顶栏像素；`ResilientStoragePort` 硬限制单键 `<= 64 KiB` 纯 JSON，严禁将大视频 `File/Blob` 写入 IndexedDB/OPFS。
3. **光学合成器防掉帧、双轨减动效、存量细节台账联动与自研边界**：
   - 浅色画布保持纯净 `#ffffff`、块级组件统一 `border: 0`；带 `-webkit-backdrop-filter` / `backdrop-filter` 的亚克力浮层锁死静态圆角，严禁过渡宽高或圆角；常规按钮保持稳定温润圆角，严禁对 `>= 100px` 哨兵圆角做过渡或对圆角套过冲曲线；开启 `reduced-motion` 时剥离空间位移与摇晃弹跳，但必须保活加载旋转与进度指示，严禁全局 `0.01ms !important` 冻死功能性状态；
   - 修改任何交互手感、空间编排、浮层阻断策略或视觉令牌前，必查现行有效态台账 [`docs/architecture/interaction-details-and-invariants.md`](docs/architecture/interaction-details-and-invariants.md)，在同一变更内同步收敛受牵连组件、架构文档、`/dev` 与 `/dev/components` 靶场及测试断言，并在真实浏览器中截取入场稳态与退场中间帧自审；
   - HLS/DASH 流媒体（`hls.js`）、`.ass` 特效字幕（按需懒加载 `libass` WASM Worker）、TUS 底层协议（`tus-js-client`）、富文本双模编辑器（`Tiptap`/`Lexical`）与互动视频节点画布（`@xyflow/react`）一律封装成熟工业内核并按路由动态分包，严禁从零编写底层协议解析器。

## 二、验证命令（仅限 Linux 环境的 `frontend/` 下执行）

| 命令 | 用途 |
|---|---|
| `pnpm run sync:openapi` / `pnpm run sync:openapi:check` | 从 `backend/.cache/final-openapi.yaml` 重新生成或校验 `packages/contracts-sdk/src/generated/openapi.d.ts` |
| `pnpm run arch:check` | 运行 `dependency-cruiser`、Oxlint、ESLint 与 `tests/arch/*` 全部静态架构守卫 |
| `pnpm run typecheck` | 运行工作区全量 TypeScript Strict 类型检查 |
| `pnpm run test:unit` | 运行 `host-ports`、`i18n`、`contracts-sdk`、`design-system` 与 `app-shell` 单元测试 |
| `pnpm run build` | 构建 `apps/web` TanStack Start 生产服务端与客户端产物 |
| `pnpm run test:e2e` | 运行 Playwright Chromium 与 WebKit 双引擎光学、动效与无障碍端到端测试 |
| `pnpm run verify` | 全量门禁（OpenAPI 零漂移 + 架构守卫 + 类型检查 + 单元测试 + 生产构建） |
