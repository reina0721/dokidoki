# DokiDoki 社区客户端

DokiDoki 社区客户端（`frontend/`）基于 React 19、TanStack Start（Vite 8 + Nitro）、TypeScript Strict 与 pnpm Monorepo 构建，承载面向普通用户与创作者的 Web 社区客户端，并通过跨端宿主窄插口与共享包底座为桌面端及安卓端保持同一套界面、光学材质、动效与领域状态代码。

## 快速开始

环境要求：Linux（原生 Linux、WSL2 或容器环境）、Node.js 22.12+、pnpm 12+，并先在 `backend/` 启动 Go 后端服务（默认监听 `http://127.0.0.1:30000` 或 `https://127.0.0.1:30000`）。

```sh
cd frontend
pnpm install --ignore-scripts
pnpm run sync:openapi
pnpm run dev
```

开发服务器默认监听 `http://127.0.0.1:3000`，同源转发 `/api/**` 至后端服务并暴露自身健康探针 `GET /_web/healthz`。如需一键容器化全栈热重载联调（`backend` + `console` + `frontend`），可直接进入 [`dev-scaffold/`](../dev-scaffold/README.md) 执行 `docker compose up --watch`。

## 常用命令

| 命令 | 说明 |
|---|---|
| `pnpm run dev` | 启动 `apps/web` TanStack Start 开发服务器与同源代理 |
| `pnpm run build` | 构建 `apps/web` 生产服务端与客户端分包产物 |
| `pnpm run sync:openapi` | 从 `backend/.cache/final-openapi.yaml` 同步生成 OpenAPI 3.1 强类型契约 |
| `pnpm run sync:openapi:check` | 校验前端生成契约与后端 OpenAPI 规范零漂移 |
| `pnpm run arch:check` | 运行单向包依赖图、Oxlint、ESLint 与静态架构守卫 |
| `pnpm run typecheck` | 运行全工作区 TypeScript Strict 严格类型检查 |
| `pnpm run test:unit` | 运行宿主插口、多语言、契约传输/实时池与光学设计系统单元测试 |
| `pnpm run test:e2e` | 运行 Playwright Chromium 与 WebKit 双引擎交互、光学与无障碍测试 |
| `pnpm run verify` | 运行全量门禁（契约漂移校验 + 架构守卫 + 类型检查 + 单元测试 + 生产构建） |

## 目录结构

```text
frontend/
├── apps/
│   └── web/                    # TanStack Start Web 宿主（混合 SSR/CSR、首帧引导脚本、同源代理与光学交互实验室）
├── packages/
│   ├── contracts-sdk/          # OpenAPI 派生类型、跨上下文单飞防重放传输层与 16 频道分片实时连接池
│   ├── host-ports/             # 7 个跨端宿主窄插口与阶段一 Web 默认适配器（零桌面/安卓空壳）
│   ├── i18n/                   # 五语种（zh-Hans/zh-Hant/en/ja/ko）协商、RTL 与本地化格式底座
│   ├── design-system/          # OKLab/OKLCH 动态色阶、无框镜面亚克力、O(1) 染光水波纹、基础原语与空间编排组件库
│   └── app-shell/              # 桌面悬浮亚克力胶囊 Dock + 通透顶栏 / 窄屏胶囊底栏、跨宿主窗口安全区与原位登录意图槽
├── internal/                   # 纯 TS/JSON 静态检查配置与 OpenAPI 派生脚本
├── tests/                      # 架构静态守卫（arch/）与双引擎端到端测试（e2e/）
└── docs/                       # 前端架构、光学动效与契约边界文档
```

## 文档

| 文档 | 内容 |
|---|---|
| [前端文档索引](docs/README.md) | 架构拓扑、光学动效系统与契约边界规范总索引 |
| [跨端架构与选型边界](docs/architecture/overview-and-cross-platform.md) | 两阶段多端演进拓扑、自研与成熟工业内核分界及按路由混合渲染策略 |
| [光学亚克力与动效系统](docs/architecture/optical-and-motion-system.md) | OKLab 十阶色板、合成器亚克力约束、O(1) 染光水波纹与具名缓动令牌 |
| [页面装配、空间编排与多体裁组合](docs/architecture/composition-and-choreography.md) | 空间与状态编排原语、三级表面上限、`@container` 自治、多体裁复合插槽、五语种 CJK 字族路由与乐观回滚协议 |
| [交互细节与联动不变量](docs/architecture/interaction-details-and-invariants.md) | 现行光学边界、三阶风险阻断、各组件族与空间编排有效态及测试靶位联动台账 |
| [契约、实时池与模块隔离](docs/architecture/domain-isolation-and-contracts.md) | OpenAPI 派生、双模单飞防误杀刷新、16 频道分片实时池、大文件指纹续传与跨域意图插槽 |
