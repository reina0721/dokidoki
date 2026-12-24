# frontend/AGENTS.md — DokiDoki Community Client Workspace Guide

本文件说明 `frontend/` 社区客户端工作区（Web 网页端 + 未来电脑桌面端与安卓 App 共享底座）的架构分层、视觉与器物交互挂载、空间编排契约、工业内核分工及验证入口。顶层推演与创作者团队心性遵循 [`autonomous-thinking-and-breakthrough`](../.agents/skills/autonomous-thinking-and-breakthrough/SKILL.md) 与 [`creator-craft-ethos`](../.agents/skills/creator-craft-ethos/SKILL.md)。

> **本工作区挂载的视觉、组合与交互认知组合**：在 `frontend/` 设计、开发或审视页面与组件时，协同运用 [`style-luminous-acrylic-expressive`](../.agents/skills/style-luminous-acrylic-expressive/SKILL.md)（净白清透画布、高明度鲜活角色主色 OKLab 混色、无框双层亚克力托盘、多剧种灵动动效分工、触底收影与跟手拖拽器物感、卡片焦点礼让、微排版张力与二次元社区温度）、[`vector-icon-choreography`](../.agents/skills/vector-icon-choreography/SKILL.md)（矢量图标三层正交交互架构、多构件 `data-part` 物理编舞与亚像素防抖动几何）、[`frontend-system-composition`](../.agents/skills/frontend-system-composition/SKILL.md)、[`master-design-world-and-delight`](../.agents/skills/master-design-world-and-delight/SKILL.md)、[`master-craft-rauno-emil`](../.agents/skills/master-craft-rauno-emil/SKILL.md)、[`frontend-design-mindset`](../.agents/skills/frontend-design-mindset/SKILL.md)、[`master-react-abramov-vercel`](../.agents/skills/master-react-abramov-vercel/SKILL.md)、[`master-web-roe-harris`](../.agents/skills/master-web-roe-harris/SKILL.md)、[`master-monolith-dhh-linsley`](../.agents/skills/master-monolith-dhh-linsley/SKILL.md) 与 [`master-product-community-soul`](../.agents/skills/master-product-community-soul/SKILL.md)（按业务场景协同 `master-media-realtime-streaming`、`master-growth-pg-coldstart`、`lifecycle-public-launch-readiness`）。
> **场域气质独立**：本工作区面向创作者与社区观众的内容舞台，不套用管理后台专用的 `master-design-karri-jobs`，也不混入 `console/` 的密集后台框线表格或 Nuxt/Vue 目录习惯。

## 一、架构分层、视觉器物细节与内核分工

1. **包级单向依赖、设计系统封装与空间编排连续性**：
   - `packages/host-ports`（纯 TS 7 个跨端窄插口 + `adapters-web`）与 `packages/contracts-sdk`（纯 TS OpenAPI 派生契约、双模单飞防误杀传输与 16 频道分片实时池）保持零 React 与零浏览器专有 DOM 强绑定，确保可在 SSR、Web Worker 及未来 Tauri 容器中纯净运行；
   - `packages/i18n`（五语种协商与本地化格式器）← `packages/design-system`（首帧防穿帮关键 CSS 与预编译双态色板、净白/曜黑色彩令牌、度量校准五语种 CJK 字族路由、无框双层光学亚克力、柔边水波纹、三级切换族 `TabBar` / `PillSwitcher` / `Segmented`、三层正交矢量动效 `AnimatedIcon`、多剧种空间编排与 `AsyncStage` 异步交接原语、同相多体裁 `1:1` 骨架家族、`StageBootVeil`、`MediaImage` 渐进解码、`InfiniteFeedFooter`、`SectionErrorBoundary` 与 `@base-ui/react` 无障碍原语）← `packages/app-shell`（桌面无框悬浮亚克力胶囊 Dock + 通透搜索顶栏 / 窄屏胶囊底栏 + 常驻路由流光条、非阻断离线/版本漂移提示带、跨路由后台任务胶囊 + 意图预热设置工作台 + 原位登录续接）← `packages/domains/*` ← `apps/web`；
   - 业务域 `packages/domains/<A>` 与 `packages/domains/<B>` 独立解耦、各自就近持有 `locales/{zh-Hans,zh-Hant,en,ja,ko}.json` 五语种词包，`packages/*` 不反向导入 `apps/*`，阶段一不预置空的桌面或安卓目录；交互控件统一经 `packages/design-system` 封装以获得一致的触底收影、水波纹与无障碍保护，复合可点击卡片采用 `<article>` 主标题伪元素热区铺满 + 平级子控件与焦点礼让结构，避免交互标签嵌套冲突；
   - 装配列表流、多体裁卡片、折叠区、骨架屏与乐观互动时，参照 [`docs/architecture/composition-and-choreography.md`](docs/architecture/composition-and-choreography.md) 的复合插槽、三级表面纵深、`@container` 容器查询与多剧种空间编排机制，保持视图流转自然连贯、不层层套嵌卡片框。
2. **单一契约派生与跨端宿主窄插口隔离**：
   - 后端接口类型统一由 `backend/.cache/final-openapi.yaml` 经 `pnpm run sync:openapi` 生成至 `packages/contracts-sdk/src/generated/openapi.d.ts`，省去易失步的手写影子 DTO；
   - 业务域与外壳层通过 `@dokidoki/host-ports` 访问本地存储（含同步只读窥探 `peekJSON`）、Cookie/令牌锁、在线状态与发版后分包漂移防环重载、媒体会话、推送分享与窗口几何，不直接耦合 `localStorage`、`document.cookie`、`navigator.mediaSession` 或 Android WebView 缺失的 `SharedWorker`；`ResilientStoragePort` 保持单键 `<= 64 KiB` 纯 JSON 存根契约，避免大视频 `File/Blob` 写入 IndexedDB/OPFS 占满磁盘。
3. **首帧零穿帮防线、光学合成器帧率、多剧种器物细节与活体备忘录联动**：
   - `apps/web/src/routes/__root.tsx` 在 `<head>` 最前端注入 `getCriticalBootCss()` 与 `getThemeBootInlineScript()` 预编译双态色板 `<style data-dkf-palette="true">`（根元素零内联样式残留），常规 SSR 社区浏览页零遮挡秒出、重型纯客户端冷启动舞台按需启用 `StageBootVeil`；浅色主画布保持纯净 `#ffffff`、块级表面统一 `border: 0`；带 `-webkit-backdrop-filter` / `backdrop-filter` 的亚克力层锁死静态圆角；`reduced-motion` 执行双轨降级——收起空间位移与摇晃弹跳，同时完整保活加载旋转器、温和原地呼吸的不定态进度条与骨架屏（`dkf-reduced-pulse`）；
   - 演进交互手感、动效分工、浮层策略或视觉令牌前，先翻阅团队交互资产活体备忘录 [`docs/architecture/interaction-details-and-invariants.md`](docs/architecture/interaction-details-and-invariants.md)，看清既有巧思与上下游联动脉络，在同一变更内主动照顾并同步升级关联组件、架构文档、`/dev` 与 `/dev/components` 靶场及测试断言，并在真实浏览器中核对入场稳态与退场中间帧；
   - HLS/DASH 流媒体（`hls.js`）、`.ass` 特效字幕（按需懒加载 `libass` WASM Worker）、TUS 分片协议（`tus-js-client`）、富文本双模编辑器（`Tiptap`/`Lexical`）与互动视频节点画布（`@xyflow/react`）统一封装成熟工业内核并按路由动态分包，把自研精力集中投向自家光学质感、交互灵气与社区业务体验。

## 二、验证命令（Linux 环境的 `frontend/` 下执行）

| 命令 | 用途 |
|---|---|
| `pnpm run sync:openapi` / `pnpm run sync:openapi:check` | 从 `backend/.cache/final-openapi.yaml` 重新生成或校验 `packages/contracts-sdk/src/generated/openapi.d.ts` |
| `pnpm run arch:check` | 运行 `dependency-cruiser`、Oxlint、ESLint 与 `tests/arch/*` 静态架构守卫 |
| `pnpm run typecheck` | 运行工作区全量 TypeScript Strict 类型检查 |
| `pnpm run test:unit` | 运行 `host-ports`、`i18n`、`contracts-sdk`、`design-system` 与 `app-shell` 单元测试 |
| `pnpm run build` | 构建 `apps/web` TanStack Start 生产服务端与客户端产物 |
| `pnpm run test:e2e` | 运行 Playwright Chromium 与 WebKit 双引擎光学、动效与无障碍端到端测试 |
| `pnpm run verify` | 全量门禁（OpenAPI 零漂移 + 架构守卫 + 类型检查 + 单元测试 + 生产构建） |
