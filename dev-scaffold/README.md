# DokiDoki 开发脚手架

DokiDoki 开发脚手架基于 Docker Compose 与 Compose Watch 编排一端一容器的本地联调环境，统一向各独立容器注入跨端连接配置，并为 Go 后端提供基于 Air 的源码变动增量重编与优雅热重启（Live Reload）。开发脚手架与各业务端生产代码及生产镜像物理隔离，在 Windows、Linux、Arch Linux 与 macOS 上共用同一套命令。

## 快速开始

环境要求：Docker Engine 24+ 与 Docker Compose v2.33+（或 Compose v5；`initial_sync`、`sync+restart` 与 `sync+exec` 依赖该版本；Windows / macOS 可使用 Docker Desktop 或 OrbStack，Linux / Arch Linux 安装 `docker` 与 `docker-compose` 插件；宿主机无需预先安装 Go、Node.js 或 pnpm）。

```sh
cd dev-scaffold
cp .env.example .env
docker compose up --watch
```

启动完成后，浏览器打开管理控制台 `http://localhost:3100`（首次启动可在界面完成管理员账号与存储拓扑初始化）。各服务均开启 `initial_sync: true`，停机期间切换分支、合并或修改文件后直接启动即自动对齐最新工作区。热重载覆盖范围如下：

| 服务 | 监听范围 | 重载机制 |
|---|---|---|
| `backend` / `realtime-gateway` / `async-worker` | `backend/` 下 Go 源码、配置及全部 `//go:embed` 静态资源（`.go` / `.json` / `.yaml` / `.yml` / `.toml` / `.html` / `.txt` / `.tmpl`） | Air 使用 `-ldflags="-w"` 增量重编、保留旧进程在线至编译成功并发送 `SIGINT` 优雅排空切换；修改 `air.toml` 自动重启容器；修改 `go.mod` / `go.sum` 自动重建镜像。Go 模块与编译缓存分别持久化在并发安全的 `backend_go_modcache` 与 `backend_go_buildcache` 卷中，各容器的 `devgo` 与 `go.work` 相互隔离 |
| `console` | `frontend/` 全部应用、基础包、分层扩展清单与 Nitro 服务端代码 | Vite HMR 即时更新页面、组件与多语言；`<head>` 首帧偏好脚本由 Nitro `render:html` 插件动态注入，修改 `boot-script.ts` 触发 Nitro 热重编；`@dokidoki/nuxt-kit` 动态刷新新增/移除的语种文件；修改 `apps/console/nuxt.config.ts` 或 `packages/nuxt-kit/` 通过 `sync+restart` 干净重启进程，修改 Workspace 清单或锁文件自动重建镜像 |
| `ref-console` | `console/` 主应用与 `console/examples/` 子应用 | 主应用通过 Vite HMR 即时更新；`console/examples/` 通过 `sync+exec` 在容器内增量执行 `pnpm run build:examples`，不中断主 Vite 进程 |

## 常用命令

| 命令 | 说明 |
|---|---|
| `docker compose up --watch` | 启动默认核心双容器（`backend` + `console`）并开启源码热同步与后端热重启 |
| `docker compose --profile ref-console up --watch` | 同时启动独立 React 参考控制台容器（默认 `http://localhost:3101`） |
| `docker compose --profile realtime --profile workers up --watch` | 同时启动实时长连接网关与异步任务工作器容器（共享后端热重启能力） |
| `docker compose --profile postgres --profile mongodb up --watch` | 同时启动 PostgreSQL 17 与 MongoDB 8.0 副本集容器，供控制台测试动态探测与在线跨引擎迁移 |
| `docker compose --profile full up --watch` | 启动全部在线端、异步端、参考台与外置数据库容器 |
| `docker compose down` | 停止并移除容器（命名卷中的 SQLite 数据与 Go 编译缓存继续保留） |
| `docker compose down -v` | 停止容器并清空当前实例全部本地开发数据库与缓存命名卷 |

## 拓扑配置

所有端口、协议与跨端连接关系集中定义于 [`.env.example`](.env.example)（个人覆盖项写入本地 `.env`，不纳入 Git 跟踪）：

| 配置项 | 默认值 | 注入目标与作用 |
|---|---|---|
| `DOKIDOKI_DEV_PROJECT` | `dokidoki-dev` | Compose 实例标识；多工作树并行联调时修改此值与宿主机端口即可隔离容器、网桥与命名卷 |
| `DOKIDOKI_BIND_ADDR` | `127.0.0.1` | 宿主机端口绑定网卡；局域网跨设备访问时可改为 `0.0.0.0` 并把局域网 Origin 加入白名单 |
| `BACKEND_PORT` / `CONSOLE_PORT` / `REF_CONSOLE_PORT` / `REALTIME_PORT` | `30000` / `3100` / `3101` / `30001` | 暴露到宿主机的各端访问端口，同步联动前端 HMR 客户端端口 |
| `BACKEND_TLS_MODE` / `BACKEND_INTERNAL_SCHEME` | `proxy` / `http` | 容器网桥内通信模式；切为 `direct` + `https` 可验证容器间自签 TLS 连接 |
| `ALLOWED_BROWSER_ORIGINS` | 本地 `3100` 与 `3101` 来源列表 | 成对注入后端的 `CORS_ALLOWED_ORIGINS` 与 `ADMISSION_ALLOWED_ORIGINS`，无需在后端或前端硬编码地址 |
| `DATABASE_URI` / `DATABASE_NAME` | 空（默认 `/data` 四库隔离 SQLite） | 可按需指向 `postgres://dokidoki:dokidoki@postgres:5432/dokidoki_dev?sslmode=disable` 或 `mongodb://mongodb:27017/?replicaSet=dokidoki-dev` |

## 目录结构

```text
dev-scaffold/
├── compose.yaml              # 一端一容器拓扑编排、环境变量接线、健康门禁与 Compose Watch 同步定义
├── .env.example              # 集中式端口、内网协议与浏览器 Origin 接线模板
├── backend.Dockerfile        # Go 1.27.4 + Air 开发期热重启镜像（不改动生产 backend/Dockerfile）
├── air.toml                  # 跨 kernel/contracts/backend 三模块及 //go:embed 模板的增量重编（-ldflags="-w"）、失败保活与 SIGINT 排空配置
├── frontend.Dockerfile       # Nuxt 4 管理控制台开发期 HMR 镜像（不改动生产 frontend/Dockerfile）
└── ref-console.Dockerfile    # React 参考控制台开发期 HMR 镜像
```

## 文档

| 文档 | 内容 |
|---|---|
| [仓库总览](../README.md) | 系统功能、整体架构与全部顶层子工程索引 |
| [后端工程说明](../backend/README.md) | Go 微内核、运行配置字典与后端分层测试命令 |
| [前端工程说明](../frontend/README.md) | Nuxt 4 管理控制台工作区、分层边界与前端门禁 |
| [参考控制台说明](../console/README.md) | Shadcn Admin 参考控制台本地配置与交互页面 |
