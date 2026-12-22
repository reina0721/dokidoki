# 社区用户前端（`frontend`）· 已实现功能清单

[← 文档中心](../README.md) · [⇄ 前端待建勾选池](web-features-unimplemented.md) · [后端已实现清单](backend-features-implemented.md) · [前端架构文档](../../../frontend/docs/README.md)

当前仓库 [`frontend/`](../../../frontend/README.md) 已完成面向多端演进的 React 19 + pnpm Monorepo 社区客户端底座（[`frontend/package.json`](../../../frontend/package.json)、[`frontend/apps/web/vite.config.ts`](../../../frontend/apps/web/vite.config.ts)），交付 `@dokidoki/host-ports`、`@dokidoki/i18n`、`@dokidoki/contracts-sdk`、`@dokidoki/design-system`、`@dokidoki/app-shell` 五个共享包、`apps/web` TanStack Start 社区首页舞台与外观设置面板、6 套静态架构守卫、Chromium 与 WebKit 双引擎浏览器 E2E 测试以及 `dev-scaffold` 容器联调接线。

---

## 已实现前端能力统计

| 序号 | 前端能力域 | 已实现 `[x]` | 核心模块路径 |
|---:|---|---:|---|
| 零 | 前端架构与工程底座立项 | 5 | `frontend/{packages/*,apps/web,tests/arch,tests/e2e,docs/architecture}` |
| **合计** | **工程底座（第零章已验收）** | **5** | **支持后续 16 大社区业务域按域并行落地与阶段二扩端复用** |

---

## 零、前端架构与工程底座立项

- [x] **`frontend/` 前端工程架构与单向模块边界规范**（[`frontend/AGENTS.md`](../../../frontend/AGENTS.md)、[`overview-and-cross-platform.md`](../../../frontend/docs/architecture/overview-and-cross-platform.md)、[`domain-isolation-and-contracts.md`](../../../frontend/docs/architecture/domain-isolation-and-contracts.md)、[`frontend/apps/web/vite.config.ts`](../../../frontend/apps/web/vite.config.ts)：React 19.3 + TanStack Start + TanStack Router + Vite 8 + Nitro 单向分层 `host-ports / i18n <- contracts-sdk / design-system <- app-shell <- domains/* <- apps/web`；阶段一零空壳做透 Web 并通过 `HostPorts` 隔离跨端能力，划清轻量自研与 `hls.js`/`libass`/`tus-js-client`/Tiptap/React Flow 等工业核包壳边界）
- [x] **OpenAPI 3.1 零手写类型与请求客户端生成管线**（[`sync-openapi.ts`](../../../frontend/internal/scripts/sync-openapi.ts)、[`client.ts`](../../../frontend/packages/contracts-sdk/src/transport/client.ts)、[`token-refresh-coordinator.ts`](../../../frontend/packages/contracts-sdk/src/transport/token-refresh-coordinator.ts)、[`connection-pool.ts`](../../../frontend/packages/contracts-sdk/src/realtime/connection-pool.ts)：自动同步后端 `final-openapi.yaml` 生成 `openapi.d.ts`；内置信封解包、422 字段错误映射、429 `Retry-After` 退避、带跨上下文互斥锁和双重校验的防 `familyId` 误杀单飞刷新，以及不依赖 `SharedWorker` 的单窗口直连 16 频道分片实时连接池）
- [x] **单 Cookie 会话、SSR 身份透传与无状态多语言底座**（[`__root.tsx`](../../../frontend/apps/web/src/routes/__root.tsx)、[`api/$.ts`](../../../frontend/apps/web/src/routes/api/$.ts)、[`packages/i18n`](../../../frontend/packages/i18n/src/index.ts)、[`intents-and-slots`](../../../frontend/packages/app-shell/src/intents-and-slots/index.tsx)：同源 `/api/**` 代理透传 `dokidoki_session`、`Accept-Language` 与 TUS 头部；独立 `/_web/healthz` 探针；5 语种 `zh-Hans`/`zh-Hant`/`en`/`ja`/`ko` 字典与本地时区、紧凑计数、公英制格式化工具；内置 `useAuthIntent().requireAuthThen` 原位无损登录意图续接）
- [x] **统一设计系统（Design System）与主题引擎**（[`theme.css`](../../../frontend/packages/design-system/src/styles/theme.css)、[`palette.ts`](../../../frontend/packages/design-system/src/tokens/palette.ts)、[`boot-script.ts`](../../../frontend/packages/design-system/src/tokens/boot-script.ts)、[`ripple.ts`](../../../frontend/packages/design-system/src/motion/ripple.ts)、[`view-transition.ts`](../../../frontend/packages/design-system/src/motion/view-transition.ts)、[`ColorPicker.tsx`](../../../frontend/packages/design-system/src/primitives/display/ColorPicker.tsx)、[`CommunityAppShell.tsx`](../../../frontend/packages/app-shell/src/chrome/CommunityAppShell.tsx)：纯净白 `#ffffff` 画布与默认樱花粉 `#f06e8e` 7 组高明度 OKLab 混色色板、内聚 2D 光谱拾色器、全块面零外描边高透亚克力、带触屏 `70ms` 防滚误触与子控件防冒泡的柔边水波纹、带全局过渡锁与 `fill: 'forwards'` 零闪烁的昼夜不对称圆切、3 层阻尼叠卡 Toast、方向性内容切换过渡与 `<head>` 零闪白首帧脚本）
- [x] **前端静态架构与质量守卫门禁**（[`depcruise.json`](../../../frontend/internal/lint-config/depcruise.json)、[`oxlintrc.json`](../../../frontend/internal/lint-config/oxlintrc.json)、[`eslint.config.ts`](../../../frontend/internal/lint-config/eslint.config.ts)、[`design-system-encapsulation.test.ts`](../../../frontend/tests/arch/design-system-encapsulation.test.ts)、[`optical-compositor-safety.test.ts`](../../../frontend/tests/arch/optical-compositor-safety.test.ts)、[`community-stage.spec.ts`](../../../frontend/tests/e2e/community-stage.spec.ts) 与 [`.github/workflows/frontend.yml`](../../../.github/workflows/frontend.yml)：覆盖模块单向边界、OpenAPI 派生、宿主端口隔离、100% 设计系统控件封装禁裸写原生交互标签、`backdrop-filter` 静态圆角与圆角防崩死守卫、5 语种键与占位符对齐，以及 Chromium/WebKit 双引擎真实浏览器多帧验收）
