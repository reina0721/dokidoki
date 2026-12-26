# 社区用户前端（`frontend`）· 已实现功能清单

[← 文档中心](../README.md) · [⇄ 前端待建勾选池](web-features-unimplemented.md) · [后端已实现清单](backend-features-implemented.md) · [前端架构文档](../../../frontend/docs/README.md)

当前仓库 [`frontend/`](../../../frontend/README.md) 已完成面向多端演进的 React 19 + pnpm Monorepo 社区客户端底座（[`frontend/package.json`](../../../frontend/package.json)、[`frontend/apps/web/vite.config.ts`](../../../frontend/apps/web/vite.config.ts)），交付 `@dokidoki/host-ports`、`@dokidoki/i18n`、`@dokidoki/contracts-sdk`、`@dokidoki/design-system`、`@dokidoki/app-shell` 五个共享包、`@dokidoki/domain-circles` 与 `@dokidoki/domain-articles` 社区文章与圈子讨论业务域、`apps/web` TanStack Start `视听 ⇄ 社区` 双舞台首页与阅读/写作/圈子全套路由、6 套静态架构守卫、Chromium 与 WebKit 双引擎浏览器 E2E 测试以及 `dev-scaffold` 容器联调接线。

---

## 已实现前端能力统计

| 序号 | 前端能力域 | 已实现 `[x]` | 核心模块路径 |
|---:|---|---:|---|
| 零 | 前端架构与工程底座立项 | 5 | `frontend/{packages/*,apps/web,tests/arch,tests/e2e,docs/architecture}` |
| 三 | 多体裁内容创作器与展示页 | 3 | `frontend/packages/{design-system/src/primitives/editorial,domains/circles,domains/articles}` |
| 四 | 现代视频播放器、图文灯箱与阅读音频体验 | 1 | `frontend/packages/domains/articles/src/components/ArticleReaderStage.tsx` |
| 五 | 评论、表态、弹幕渲染与分享组件 | 1 | `frontend/packages/{design-system/src/primitives/editorial,domains/articles}` |
| **合计** | **工程底座 + 社区专栏与圈子讨论模块** | **10** | **支持 16 大社区业务域按域并行演进与阶段二扩端复用** |

---

## 零、前端架构与工程底座立项

- [x] **`frontend/` 前端工程架构与单向模块边界规范**（[`frontend/AGENTS.md`](../../../frontend/AGENTS.md)、[`overview-and-cross-platform.md`](../../../frontend/docs/architecture/overview-and-cross-platform.md)、[`domain-isolation-and-contracts.md`](../../../frontend/docs/architecture/domain-isolation-and-contracts.md)、[`frontend/apps/web/vite.config.ts`](../../../frontend/apps/web/vite.config.ts)：React 19.3 + TanStack Start + TanStack Router + Vite 8 + Nitro 单向分层 `host-ports / i18n <- contracts-sdk / design-system <- app-shell <- domains/* <- apps/web`；阶段一零空壳做透 Web 并通过 `HostPorts` 隔离跨端能力，划清轻量自研与 `hls.js`/`libass`/`tus-js-client`/Tiptap/React Flow 等工业核包壳边界）
- [x] **OpenAPI 3.1 零手写类型与请求客户端生成管线**（[`sync-openapi.ts`](../../../frontend/internal/scripts/sync-openapi.ts)、[`client.ts`](../../../frontend/packages/contracts-sdk/src/transport/client.ts)、[`token-refresh-coordinator.ts`](../../../frontend/packages/contracts-sdk/src/transport/token-refresh-coordinator.ts)、[`connection-pool.ts`](../../../frontend/packages/contracts-sdk/src/realtime/connection-pool.ts)：自动同步后端 `final-openapi.yaml` 生成 `openapi.d.ts`；内置信封解包、422 字段错误映射、429 `Retry-After` 退避、带跨上下文互斥锁和双重校验的防 `familyId` 误杀单飞刷新，以及不依赖 `SharedWorker` 的单窗口直连 16 频道分片实时连接池）
- [x] **单 Cookie 会话、SSR 身份透传与无状态多语言底座**（[`__root.tsx`](../../../frontend/apps/web/src/routes/__root.tsx)、[`api/$.ts`](../../../frontend/apps/web/src/routes/api/$.ts)、[`packages/i18n`](../../../frontend/packages/i18n/src/index.ts)、[`intents-and-slots`](../../../frontend/packages/app-shell/src/intents-and-slots/index.tsx)：同源 `/api/**` 代理透传 `dokidoki_session`、`Accept-Language` 与 TUS 头部；独立 `/_web/healthz` 探针；5 语种 `zh-Hans`/`zh-Hant`/`en`/`ja`/`ko` 字典与本地时区、紧凑计数、公英制格式化工具；内置 `useAuthIntent().requireAuthThen` 原位无损登录意图续接）
- [x] **统一设计系统（Design System）与主题引擎**（[`theme.css`](../../../frontend/packages/design-system/src/styles/theme.css)、[`palette.ts`](../../../frontend/packages/design-system/src/tokens/palette.ts)、[`boot-script.ts`](../../../frontend/packages/design-system/src/tokens/boot-script.ts)、[`ripple.ts`](../../../frontend/packages/design-system/src/motion/ripple.ts)、[`view-transition.ts`](../../../frontend/packages/design-system/src/motion/view-transition.ts)、[`ColorPicker.tsx`](../../../frontend/packages/design-system/src/primitives/display/ColorPicker.tsx)、[`CommunityAppShell.tsx`](../../../frontend/packages/app-shell/src/chrome/CommunityAppShell.tsx)：纯净白 `#ffffff` 画布与默认樱花粉 `#f06e8e` 7 组高明度 OKLab 混色色板、内聚 2D 光谱拾色器、全块面零外描边高透亚克力、带触屏 `70ms` 防滚误触与子控件防冒泡的柔边水波纹、带全局过渡锁与 `fill: 'forwards'` 零闪烁的昼夜不对称圆切、3 层阻尼叠卡 Toast、方向性内容切换过渡与 `<head>` 零闪白首帧脚本）
- [x] **前端静态架构与质量守卫门禁**（[`depcruise.json`](../../../frontend/internal/lint-config/depcruise.json)、[`oxlintrc.json`](../../../frontend/internal/lint-config/oxlintrc.json)、[`eslint.config.ts`](../../../frontend/internal/lint-config/eslint.config.ts)、[`design-system-encapsulation.test.ts`](../../../frontend/tests/arch/design-system-encapsulation.test.ts)、[`optical-compositor-safety.test.ts`](../../../frontend/tests/arch/optical-compositor-safety.test.ts)、[`community-stage.spec.ts`](../../../frontend/tests/e2e/community-stage.spec.ts) 与 [`.github/workflows/frontend.yml`](../../../.github/workflows/frontend.yml)：覆盖模块单向边界、OpenAPI 派生、宿主端口隔离、100% 设计系统控件封装禁裸写原生交互标签、`backdrop-filter` 静态圆角与圆角防崩死守卫、5 语种键与占位符对齐，以及 Chromium/WebKit 双引擎真实浏览器多帧验收）

---

## 三、多体裁内容创作器与展示页

- [x] **结构化富文本（Block Editor）与 Markdown 双模深度长文编辑器**（[`RichDocumentEditor.tsx`](../../../frontend/packages/design-system/src/primitives/editorial/RichDocumentEditor.tsx)、[`markdown-codec.ts`](../../../frontend/packages/design-system/src/primitives/editorial/markdown-codec.ts)、[`ArticleStudioWorkbench.tsx`](../../../frontend/packages/domains/articles/src/components/ArticleStudioWorkbench.tsx)、[`studio.articles.index.tsx`](../../../frontend/apps/web/src/routes/studio.articles.index.tsx)：支持 16 类结构化块与 Extended GFM Markdown 双向无损切换、预解析 `$inline$` / `$$display$$` LaTeX 公式保护与原生 `<math>` MathML 排版、无脚本沙盒 `<svg>` Mermaid 架构图、带文件名与高亮行区间的代码块、五级提示块、剧透折叠块、13 类社区多态内嵌卡、Magic Bytes 与 SHA-256 核验的受控附件上传、独立工作草稿与正式版隔离、`409` 多端草稿冲突裁决，以及从 20 秒圈内快帖一键无损升舱）
- [x] **专栏连载文集主页、文章目录抽屉与文章历史修订差异（Diff）对比视图**（[`AnthologyReaderStage.tsx`](../../../frontend/packages/domains/articles/src/components/AnthologyReaderStage.tsx)、[`CommunityFeedHub.tsx`](../../../frontend/packages/domains/articles/src/components/CommunityFeedHub.tsx)、[`anthologies.$anthologyId.tsx`](../../../frontend/apps/web/src/routes/anthologies.$anthologyId.tsx)：支持连载章节编排与上下章串联、乐观订阅与 RSS/JSON Feed 订阅源复制、不可变版本 `v1 -> v2` 块级差异对比抽屉、读者结构化勘误收件箱一键采纳升版、联合主创握手邀请收件箱与私人划线笔记一键导出 Markdown）
- [x] **兴趣圈子 / 板块论坛界面**（[`CommunityAppShell.tsx`](../../../frontend/packages/app-shell/src/chrome/CommunityAppShell.tsx)、[`EditorialPostCard.tsx`](../../../frontend/packages/design-system/src/primitives/editorial/EditorialPostCard.tsx)、[`CirclesDirectoryStage.tsx`](../../../frontend/packages/domains/circles/src/components/CirclesDirectoryStage.tsx)、[`CircleHubStage.tsx`](../../../frontend/packages/domains/circles/src/components/CircleHubStage.tsx)、[`CircleQuickPostDrawer.tsx`](../../../frontend/packages/domains/circles/src/components/CircleQuickPostDrawer.tsx)：顶栏 `视听 ⇄ 社区` 双舞台分段器与 `cv<articleNo>` / `DA1...` / `c/<slug>` 搜索直达、无强制 `16:9` 封面且带圈子与创作者双子热区焦点礼让的 `EditorialPostCard`、四准入模式圈子主页、每日签到与头衔升级礼花、动态 Flair 结构模板快帖、最后回复/热度/最新/精华四排序、只看楼主与 Sage 免顶帖开关，以及非破坏性「移出本圈」与公开版务审计日志抽屉）

---

## 四、现代视频播放器、图文灯箱与阅读音频体验

- [x] **深度长文沉浸阅读器**（[`ArticleReaderStage.tsx`](../../../frontend/packages/domains/articles/src/components/ArticleReaderStage.tsx)、[`RichDocumentRenderer.tsx`](../../../frontend/packages/design-system/src/primitives/editorial/RichDocumentRenderer.tsx)、[`EditorialBlocks.tsx`](../../../frontend/packages/design-system/src/primitives/editorial/EditorialBlocks.tsx)、[`articles.$articleRef.tsx`](../../../frontend/apps/web/src/routes/articles.$articleRef.tsx)：支持 `cv<articleNo>` 与 `DA1...` 双轨公开寻址、顶部实时阅读进度条、字号/行距/版心宽度持久化排版偏好面板、章节 TOC 快速定位、服务端试读截断渐隐门禁 `PaywallGateCard` 原位口令解锁、受控附件保险箱与选中正文生成金句分享卡 `QuoteSharePosterModal`）

---

## 五、评论、表态、弹幕渲染与分享组件

- [x] **长文段落划线批注与段评侧边抽屉**（[`RichDocumentRenderer.tsx`](../../../frontend/packages/design-system/src/primitives/editorial/RichDocumentRenderer.tsx) 与 [`ArticleReaderStage.tsx`](../../../frontend/packages/domains/articles/src/components/ArticleReaderStage.tsx)：持久化 `blockId` 旁批计数胶囊、正文划词悬浮亚克力动作岛［段评 / 私人划线笔记 / 提勘误 / 金句卡］与右侧段评抽屉，发表段评仅累加段落批注计数且绝不顶起圈内主帖排序）
