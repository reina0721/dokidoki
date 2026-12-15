# DokiDoki 管理控制台

DokiDoki 管理控制台（`console/`）基于单包 Nuxt 4、Vue 3、Vite 8（Rolldown）、Nitro 与 TypeScript Strict 构建，专职提供全站治理、审核、风控、动态配置、多存储热切迁移与自更新运维界面。

## 快速开始

环境要求：Linux（原生 Linux、WSL2 或容器环境）、Node.js 22.12+、pnpm 12+，并先在 `backend/` 启动 Go 后端服务（默认监听 `https://127.0.0.1:30000`）。

```sh
cd console
pnpm install --ignore-scripts
pnpm run prepare
pnpm run sync:openapi
pnpm run dev
```

控制台默认监听 `http://127.0.0.1:3100`，通过 Nitro BFF 同源反向代理 `/api/**`（含零缓冲 SSE 流式事件透传与大文件导出下载）、`/healthz` 与 `/readyz`，托管高敏二次提权（密码/TOTP/邮件验证码或 WebAuthn Passkey）加密令牌，并在 `render:html` 阶段动态注入首帧零闪烁偏好引导脚本。如需跨平台一端一容器全栈联调（含 Go 后端热重启与控制台 HMR），可直接进入 [`dev-scaffold/`](../dev-scaffold/README.md) 执行 `docker compose up --watch`。

## 常用命令

| 命令 | 说明 |
|---|---|
| `pnpm run dev` | 启动管理控制台 Nuxt 4 开发服务器与 Nitro BFF 代理 |
| `pnpm run build` | 生成 `.output/` 生产构建产物 |
| `pnpm run sync:openapi` | 同步后端 `serverfull` OpenAPI 3.1 契约至 `sdk/generated/openapi.d.ts` |
| `pnpm run typecheck` | 运行 `nuxt typecheck` 全量严格类型检查 |
| `pnpm run arch:check` | 执行单向依赖图、自动导入隔离、UI 封装、OpenAPI 派生契约、状态边界、五语种与首帧脚本主权静态守卫 |
| `pnpm run test:unit` | 运行 UI 动效、SDK 契约、Nitro BFF 流式代理与各业务域单元测试 |
| `pnpm run verify` | 运行全套控制台验收门禁 |

## 目录结构

```text
console/
├── app/                    # Nuxt 4 客户端入口、全局样式与静态业务域注册引导插件
├── server/                 # Nitro BFF 流式反向代理、High-Sec 提权桥接与首帧主题水合插件
├── ui/                     # 10 层桌面设计系统、OKLab 令牌与 KIRAKIRA 水波纹/昼夜圆形过渡原语
├── sdk/                    # OpenAPI 3.1 派生契约、强类型传输客户端与控制台配置校验
├── platform/               # 跨业务域平台层（auth、data、i18n、shell 与静态业务域注册表）
├── domains/                # 纵向自治业务域（overview、identity、site、moderation、video、community、commerce）
├── internal/               # Oxlint/ESLint/depcruise 配置与 OpenAPI 同步脚本
├── tests/                  # 自动化架构守卫（arch/）与端到端测试（e2e/）
└── docs/                   # 控制台架构设计与专题文档
```

## 文档

| 文档 | 内容 |
|---|---|
| [控制台文档中心](docs/README.md) | 架构设计、技术选型、大体量底座、设计系统与守卫总索引 |
| [架构总览](docs/architecture/overview.md) | 单包分层拓扑、与 Go 后端契约对齐校准及关键架构决策摘要 |
| [工作区与扩展协议](docs/architecture/workspace-and-extensions.md) | 单向模块边界、自动导入隔离、静态域注册表与跨域版本化槽位协议 |
| [设计系统与涟漪交互](docs/architecture/design-system-and-motion.md) | `ui/` 封装边界、无边框 MD3 凸浮卡片与 KIRAKIRA `v-ripple` 体系 |
