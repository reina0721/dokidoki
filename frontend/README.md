# DokiDoki 前端

DokiDoki 前端工作区基于 Nuxt 4、Vue 3、Vite 8（Rolldown）、Nitro 与 TypeScript Strict 构建，采用微内核、显式契约与纵向自治业务域分层，当前交付管理控制台宿主（`apps/console`）并共享底座面向未来社区前台（`apps/web`）。

## 快速开始

环境要求：Node.js 22.12+、pnpm 12+，并先在 `backend/` 启动 Go 后端服务（默认监听 `https://127.0.0.1:30000`）。

```sh
cd frontend
pnpm install
pnpm run sync:openapi
pnpm run dev:console
```

控制台默认监听 `http://127.0.0.1:3100`，通过 `apps/console/server/` Nitro BFF 反向代理 `/api/**`、`/healthz` 与 `/readyz`，并由 `server/plugins/theme-hydration.ts` 在 `render:html` 阶段动态注入首帧偏好引导脚本。如需跨平台一端一容器全栈联调（含 Go 后端热重启与前端 HMR），可直接进入 [`dev-scaffold/`](../dev-scaffold/README.md) 执行 `docker compose up --watch`。

### 本机 Windows 联调

已部署在本机的外置启动器同时管理 Nuxt 和 Go。启动器位于用户目录，依赖 Python 3、Node.js、pnpm、Go 和 Git for Windows。首次使用工作树前在 `frontend/` 安装锁定依赖。

在项目根目录的 Windows 命令提示符中运行以下命令。

```cmd
set "DEV=%LOCALAPPDATA%\DokiDokiDev\dev.py"
python "%DEV%" start
python "%DEV%" status
```

[工作台](http://localhost:3100) 通过 BFF 访问环回端口 30002。Vue 和样式修改使用 Nuxt 原有的热更新。清单和语言包装配变化触发宿主重新加载。Go 修改编译成功后替换服务，失败时沿用上一份成功的构建。`python "%DEV%" stop` 停止此实例并保留数据。`status` 返回进程、端口和日志路径。启动器、数据库和日志均位于项目之外。其他机器可使用上面的常规开发命令。

## 常用命令

| 命令 | 说明 |
|---|---|
| `pnpm run dev:console` | 启动管理控制台 Nuxt 4 开发服务器与 Nitro BFF 代理 |
| `pnpm run build:console` | 生成 `apps/console/.output/` 生产构建产物 |
| `pnpm run sync:openapi` | 同步后端 `serverfull` OpenAPI 3.1 契约至 `@dokidoki/api-sdk` |
| `pnpm run arch:check` | 执行依赖图、自动导入隔离、UI 封装、状态边界、五语种与偏好/首帧脚本主权静态守卫 |
| `pnpm run test:unit` | 运行微内核、传输层、UI 动效与各业务域单元测试 |
| `pnpm run test:arch:removal` | 验证移除单个业务域后控制台零报错构建且产物零残留 |
| `pnpm run verify` | 运行全套前端验收门禁 |

## 目录结构

```text
frontend/
├── apps/console/           # Nuxt 4 管理控制台薄宿主与 Nitro BFF 代理/高敏提权层
├── packages/               # 纯 TS 微内核、共享契约、分层配置、API SDK、MD3 UI 与装配模块
├── layers/platform/        # 跨业务域平台层（shell、auth、data、i18n）
├── layers/domains/         # 纵向自治业务域（overview、identity、site、moderation、video、community、commerce）
├── internal/               # 共享 tsconfig、Oxlint/ESLint/depcruise 配置与同步校验脚本
├── tests/                  # 自动化架构守卫（arch/）与端到端测试（e2e/）
└── docs/                   # 前端架构设计与专题文档
```

## 文档

| 文档 | 内容 |
|---|---|
| [前端文档中心](docs/README.md) | 架构设计、技术选型、扩展协议、大体量底座、MD3 设计系统与守卫路线总索引 |
| [架构总览](docs/architecture/overview.md) | 核心拓扑、与 Go 后端契约对齐校准及关键架构决策摘要 |
| [工作区与扩展协议](docs/architecture/workspace-and-extensions.md) | Monorepo 边界、自动导入隔离、单域分形结构与跨域版本化槽位协议 |
| [设计系统与涟漪交互](docs/architecture/design-system-and-motion.md) | `@material/web` 封装边界、无边框 MD3 凸浮卡片与 KIRAKIRA `v-ripple` 体系 |
