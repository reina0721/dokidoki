<div align="center">

# DokiDoki

支持自适应流媒体、弹幕互动、图文圈子与实时房间的视频社区系统。

`Go 1.27` · `Linux` · `Zero-CGO` · `OpenAPI 3.1` · `zh-Hans / zh-Hant / en / ja / ko`

[功能](#功能) · [架构](#架构) · [快速开始](#快速开始) · [仓库结构](#仓库结构) · [文档](#文档)

</div>

---

## 功能

| 领域 | 能力范围 |
|---|---|
| **视频与弹幕** | CMAF 多码率自适应转码、雪碧图与多档封面、SVG 蒙版防挡弹幕、分支剧情互动视频、多轨与语音转写字幕、视频合集与播放历史合并同步 |
| **动态、专栏与圈子** | 图文动态、Markdown 专栏文章、兴趣圈子（Circles）、话题聚合、推拉混合关注流、热度榜单与跨体裁全文/向量检索 |
| **实时房间与通知** | 独立 WebSocket / SSE 实时房间网关、分片在线状态与弹幕广播、站内分类通知箱、邮件摘要与 WebPush / APNs / FCM 推送 |
| **账号、靓号与激励** | 邮箱/UID/用户名登录、魔法链接与 TOTP 双因素认证、靓号金库原子换号、数字装扮与认证徽章、社区触发器规则工坊、经验等级与复式硬币账本 |
| **内容治理与风控** | 风纪陪审团众包裁决、分级敏感词热更新、自适应人机验证、双键与滑动窗口限流、阶梯禁言封禁、异常行为识别与计数回滚 |
| **多语言与开放接口** | 简/繁/英/日/韩五语种词条与按需翻译、控制台动态配置与特性开关、个人访问令牌（PAT）、出站 Webhook、Bot、RSS 与 ActivityPub / AT 协议桥接 |

---

## 架构

```mermaid
flowchart TB
    subgraph Clients["接入端"]
        Frontend["frontend · 社区客户端"]
        Console["console · 管理控制台"]
        Open["开放接口 · PAT / Webhook / RSS / 联邦"]
    end

    subgraph Online["在线服务进程"]
        Server["server<br/>统一 /api/v1 接口与鉴权管线"]
        Gateway["realtime-gateway<br/>WebSocket / SSE 长连接房间网关"]
    end

    subgraph Workers["异步与运维进程"]
        Media["media-worker<br/>音视频转码 · 雪碧图 · 语音字幕"]
        Async["async-worker<br/>榜单计算 · 反刷清洗 · 留存与资产回收"]
        Ops["system-updater / dokidoki-ops<br/>代际回退守护 · 索引/投递与账号应急运维"]
    end

    subgraph Core["微内核与自治扩展底座"]
        Kernel["kernel（纯标准库拓扑与生命周期） + contracts（共享窄契约）"]
        Leaves["四象限 108 个独立扩展模块（system · platform · domains · integrations）"]
    end

    Clients --> Server
    Clients --> Gateway
    Server --> Core
    Gateway --> Core
    Media --> Core
    Async --> Core
    Ops --> Core
    Leaves --> Kernel
```

- **模块物理隔离**：各业务扩展独立持有路由、词条、引擎无关数据仓储与 `openapi.yaml` 片段，互不直接导入；移除任意业务目录并重新生成选集后，其余系统可直接编译运行。
- **在线与重算力分离**：媒体转码、搜索索引对账与离线聚合计算均拆分为独立进程，不占用在线 API 请求延迟与内存预算。
- **零配置单机起步与动态多引擎扩展**：空环境变量启动默认在 `./data/` 下自动建立四份物理隔离的嵌入式 SQLite 数据库（配置、业务、队列、审计）、本地文件存储与内存通道，跑通全部 63 个业务扩展叶与控制台；生产与多副本环境可在控制台动态探测、热切换并在线迁移至 PostgreSQL、MongoDB、Redis、NATS、S3 与外部检索引擎。
- **纯静态构建与自愈发布**：全量 6 个服务与运维进程均以 `CGO_ENABLED=0` 静态编译，支持 Ed25519 签名更新源与就绪探针失败自动回退。

---

## 快速开始

环境要求：Linux（原生 Linux、WSL2 或 Linux 容器）、Go 1.27.4+（单机直接运行无需预先安装 Docker 或外部数据库）。

```sh
cd backend
make prepare
make run
```

服务启动后默认在 `./data/` 初始化隔离 SQLite 存储并监听 `https://127.0.0.1:30000`（开发环境自动签发本机临时 TLS 证书）。全量核心测试与竞态检测均不依赖 Docker 或外部数据库；如需在 Windows、Linux、Arch Linux 或 macOS 上一键拉起单端单容器全栈联调与后端代码热重启，可进入 [`dev-scaffold/`](dev-scaffold/README.md) 执行 `docker compose up --watch`（编辑器单容器工作区亦可使用 [`.devcontainer/`](.devcontainer/devcontainer.json)）。

---

## 仓库结构

| 路径 | 说明 |
|---|---|
| [`backend/`](backend/README.md) | Go 微内核、共享契约、四象限扩展模块、可交付服务与运维进程及统一构建工具 |
| [`console/`](console/README.md) | Nuxt 4 + Vue 3 专职管理控制台（Nitro 同源流式与高敏提权 BFF、Reka UI + Material Design 涟漪设计系统、OpenAPI 强类型客户端与 7 大治理业务域） |
| [`frontend/`](frontend/README.md) | React 19 + TanStack Start 多端共享底座社区客户端（OKLCH 微温色阶与高饱和亚克力光学设计系统、跨端宿主窄插口、OpenAPI 派生 SDK 与 16 频道分片实时池） |
| [`dev-scaffold/`](dev-scaffold/README.md) | 跨平台一端一容器本地开发脚手架（集中注入各端连接配置，托管 Go 后端源码变动增量重编热重启与控制台 HMR） |
| [`.devcontainer/`](.devcontainer/devcontainer.json) | 容器化 Linux 开发环境配置 |
| [`.github/workflows/`](.github/workflows/backend.yml) | 前后端独立路径持续集成验证、竞态检测、架构守卫与文档检查 |

---

## 文档

- **日常开发与运维**：[开发与测试](backend/docs/guides/development-and-testing.md) · [运行维护与发布](backend/docs/guides/operations-and-release.md)
- **接口、存储与配置**：[HTTP 协议与认证权限](backend/docs/specs/http-and-auth.md) · [多语言与表达](backend/docs/specs/i18n-and-expression.md) · [存储拓扑与持久契约](backend/docs/specs/storage-and-datastore.md) · [业务域目录](backend/docs/specs/domain-catalog.md) · [运行配置字典](backend/docs/specs/configuration.md)
- **底层架构**：[模块与发行架构](backend/docs/architecture/overview.md) · [微内核与生命周期](backend/docs/architecture/kernel-and-lifecycle.md) · [单叶自治与绑定协议](backend/docs/architecture/extension-autonomy.md) · [数据存储与外部集成](backend/docs/architecture/data-and-integrations.md) · [社区客户端架构文档](frontend/docs/README.md) · [控制台架构文档](console/docs/README.md)
- **功能进度与演进记录**：[后端已实现清单](backend/docs/plans/backend-features-implemented.md) · [后端待建清单](backend/docs/plans/backend-features-unimplemented.md) · [架构演进与决策记录](backend/docs/changelog/architecture-evolution.md) · [文档总索引](backend/docs/README.md)
