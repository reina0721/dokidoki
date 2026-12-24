# DokiDoki 开发脚手架（Windows + WSL 专版）

Windows 宿主机磁盘（如 `D:\...`）通过 9P（`drvfs`，即 `/mnt/c`、`/mnt/d`）挂载进入 WSL2 时，Windows 侧编辑器保存文件不会向 WSL2 Linux 内核派发 `inotify` 事件，导致基于宿主 `inotify` 的 `docker compose up --watch` 与直接挂载目录的文件监听静默失效。

`dev-scaffold/win/` 在不改动 [`dev-scaffold/`](../README.md) 任何文件的前提下，将宿主工作区以只读方式挂载至容器 `/mnt/host-src:ro`，由容器内置的零依赖并发同步守护进程 `winsync` 按 SHA-256 增量镜像至容器原生 Linux 文件系统 `/workspace/*`：既完整保留容器内原生 Alpine/Debian 依赖与编译速度，又以原子重命名实时触发容器内核 `inotify`，让前端 Vite HMR、控制台 Nuxt/Nitro HMR 与后端 Air 热重启即时生效。

## 快速开始

在 WSL2 终端进入 `dev-scaffold/win` 直接启动（无需加 `--watch`，也无需预先拷贝 `.env`；如需自定义端口可按需执行 `cp ../.env.example .env`）：

```sh
cd dev-scaffold/win
docker compose up --build
```

首次构建完成后，后续日常启动直接执行 `docker compose up` 或后台模式 `docker compose up -d` 即可（停机期间在 Windows 侧切分支或改过的代码会在服务拉起前自动完成首轮对齐）。浏览器访问管理控制台 `http://localhost:3100` 与社区客户端 `http://localhost:3000`。

## 热更新与容错机制

| 服务 | Windows 侧编辑内容 | 生效方式与非致死容错行为 |
|---|---|---|
| `frontend` | `frontend/packages/**` 与 `frontend/apps/web/**` 组件、路由、样式与词条 | 约 `250ms` 内同步至容器原生 ext4 并触发 Vite 8 + React Fast Refresh 即时局部热渲染，不丢失页面状态；语法或类型错误仅显示覆盖层而不停止进程，修复保存即刻恢复 |
| `console` | `console/` 页面、UI 原语、平台层、领域模块与 Nitro BFF 路由 | 约 `250ms` 内触发 Vite HMR 或 Nitro 热重编；非致死报错不中断开发服务器，修复保存即刻生效 |
| `backend` / `realtime-gateway` / `async-worker` / `media-worker` | `backend/` 下 Go 源码、配置与 `//go:embed` 静态模板 | 同步至原生 ext4 后触发 Air 增量重编（`-ldflags="-w"`）与 `SIGINT` 优雅热切换；编译报错时旧进程持续在线服务（`stop_on_error = false`），修复保存后自动重编切换 |
| 配置与依赖清单 | `nuxt.config.ts`、`apps/web/vite.config.ts`、`air.toml`、`package.json`、`go.mod` | 自动在容器内拉取增量依赖或优雅重启对应开发子进程；即便配置文件语法错误导致子进程退出，`winsync` 也会保活容器并在下次保存修复后自动拉起服务 |

## 常用命令

| 命令 | 说明 |
|---|---|
| `docker compose up` | 前台启动核心三容器（`backend` + `console` + `frontend`）并开启跨 9P 实时热更新 |
| `docker compose up -d` | 后台静默运行核心三容器（容器内 `winsync` 独立运行，后台模式同样具备完整热更新） |
| `docker compose up --build` | 当基础镜像或 `dev-scaffold/win/` 自身构建定义更新时重新构建并启动 |
| `docker compose --profile full up -d` | 启动包含 `realtime-gateway`、`async-worker`、`media-worker`、PostgreSQL 17 与 MongoDB 8.0 在内的全量拓扑 |
| `docker compose logs -f frontend console backend` | 查看热同步日志、Vite HMR 输出与 Air 增量编译状态 |
| `docker compose down` | 停止并移除容器（保留与 `dev-scaffold` 共用的 `dokidoki-dev` 数据库及 Go 缓存命名卷） |

## 专版附加配置

除完全兼容 [`../.env.example`](../.env.example) 中的全部端口与连接变量外，支持以下轮询调优参数：

| 配置项 | 默认值 | 作用 |
|---|---|---|
| `DOKIDOKI_WIN_POLL_INTERVAL` | `250ms` | 容器跨 WSL2 9P 并发扫描宿主文件元数据的间隔（可设为 `150ms`–`500ms`，仅在文件 `size`/`mtime` 与 SHA-256 实际变化时落盘触发 `inotify`） |

## 目录结构

```text
dev-scaffold/win/
├── compose.yaml          # Windows + WSL 只读宿主挂载与全栈容器编排（无需 --watch，支持 -d 后台热更新）
├── winsync.go            # 零外部依赖 Go 并发 9P->ext4 增量原子同步与子进程容错守护器
├── backend.Dockerfile    # 集成 winsync + Go 1.27.4 + Air 的后端热重启开发镜像
├── console.Dockerfile    # 集成 winsync + Nuxt 4 + Vite 8 的管理控制台 HMR 开发镜像
└── frontend.Dockerfile   # 集成 winsync + React 19 + TanStack Start 的社区客户端 HMR 开发镜像
```
