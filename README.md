<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/assets/cover-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset=".github/assets/cover-light.svg" />
  <img alt="DokiDoki — 自适应流媒体、防挡弹幕、图文圈子与实时房间视频社区系统" src=".github/assets/cover-light.svg" width="100%" />
</picture>

# DokiDoki

**集自适应流媒体、SVG 防挡弹幕、图文圈子、分片实时房间与动态多存储底座于一体的开源视频社区系统**

[![Backend CI][ci-backend-shield]][ci-backend-url]
[![Frontend CI][ci-frontend-shield]][ci-frontend-url]
[![Console CI][ci-console-shield]][ci-console-url]
![OpenAPI 3.1][openapi-shield]
![5 Locales][i18n-zh-shield]

[![Go 1.27 Zero-CGO][go-shield]](backend/README.md)
[![React 19 TanStack Start][react-shield]](frontend/README.md)
[![Nuxt 4 Nitro BFF][nuxt-shield]](console/README.md)
[![Multi-Engine Datastore][datastore-shield]](backend/docs/specs/storage-and-datastore.md)

**简体中文** · [English](README_en.md) &nbsp;|&nbsp; [功能](#功能) · [架构](#架构) · [快速开始](#快速开始) · [仓库结构](#仓库结构) · [文档](#文档)

</div>

## 功能

<table width="100%">
<tr>
<td width="50%" valign="top">
<h3>🎬 流媒体与防挡弹幕</h3>
<p><sub>高帧率弹幕避让与多轨音视频创作播放管线</sub></p>
<ul>
<li><strong>自适应转码</strong>：FFmpeg 驱动 CMAF 多码率分片、进度条雪碧图与多档封面生成</li>
<li><strong>SVG 蒙版防挡弹幕</strong>：画面主体轮廓避让、分片弹幕广播与多样式轨控制</li>
<li><strong>互动剧与多轨字幕</strong>：分支剧情节点跳转、多语种字幕挂载与 ASR 语音自动转写</li>
<li><strong>合集与跨端续播</strong>：选集编排、指纹断点续传与多设备播放历史合并同步</li>
</ul>
</td>
<td width="50%" valign="top">
<h3>🌸 动态、专栏与兴趣圈子</h3>
<p><sub>多体裁内容共创与兴趣社区关系网络</sub></p>
<ul>
<li><strong>多体裁创作</strong>：图文动态、Markdown 专栏文章、视觉作品集、问答与社区维基</li>
<li><strong>圈子与联合投稿</strong>：同好兴趣圈子（Circles）、话题聚合与多人共创工坊</li>
<li><strong>推拉混合关注流</strong>：关系图谱推拉分发与时间衰减热度榜单协同推荐</li>
<li><strong>混合语义检索</strong>：跨视频、专栏、动态与用户的全文索引及向量语义召回</li>
</ul>
</td>
</tr>
<tr>
<td width="50%" valign="top">
<h3>⚡ 实时房间与多通道触达</h3>
<p><sub>独立于主站延迟预算的长连接网关与消息投递底座</sub></p>
<ul>
<li><strong>独立长连接网关</strong>：<code>realtime-gateway</code> 托管 WebSocket / SSE、HMAC 秒级验票与优雅排空</li>
<li><strong>分片房间与背板</strong>：客户端 16 频道分片连接池、在线状态广播与 Redis / NATS 跨节点同步</li>
<li><strong>分级通知收件箱</strong>：站内多分类通知、免打扰窗口与周期邮件摘要聚合投递</li>
<li><strong>原生多端推送</strong>：统一对接 WebPush、Apple APNs 与 FCM 移动通知通道</li>
</ul>
</td>
<td width="50%" valign="top">
<h3>🪪 身份认证、靓号与激励账本</h3>
<p><sub>多因子无密码安全凭证与可编排社区经济闭环</sub></p>
<ul>
<li><strong>多因子与 Passkey</strong>：邮箱 / UID / 用户名登录、魔法链接、TOTP 与 WebAuthn Passkey</li>
<li><strong>靓号金库与装扮</strong>：短位靓号原子换号与冷却保护、空间数字装扮及认证徽章</li>
<li><strong>触发器规则工坊</strong>：安全表达式引擎编排成长任务、周期活动与权益发放</li>
<li><strong>复式记账硬币账本</strong>：经验等级晋升与幂等防重放的硬币收支、打赏及兑换流水</li>
</ul>
</td>
</tr>
<tr>
<td width="50%" valign="top">
<h3>🛡️ 众包治理与多层风控</h3>
<p><sub>社区自治陪审裁决与自动化反滥用防线协同</sub></p>
<ul>
<li><strong>风纪陪审团</strong>：举报案件匿名抽样分发、众包投票裁决、公示与申诉复核闭环</li>
<li><strong>毫秒级分级过滤</strong>：Aho-Corasick 自动机多语种敏感词热更新与分级审核队列</li>
<li><strong>自适应限流与验证</strong>：双键滑动窗口限流、高风险操作自适应人机验证与会话画像</li>
<li><strong>反刷清洗与回滚</strong>：异步识别异常刷量，自动执行阶梯禁言封禁与互动计数回滚</li>
</ul>
</td>
<td width="50%" valign="top">
<h3>🌐 多语种界面与开放生态</h3>
<p><sub>职责分明的双 Web 工作区与开放协议联邦互联</sub></p>
<ul>
<li><strong>双端差异化设计</strong>：社区端 OKLab 动态色阶与无框亚克力交互；控制台 Nitro 二次提权治理工作台</li>
<li><strong>五语种原生排版</strong>：<code>zh-Hans</code> / <code>zh-Hant</code> / <code>en</code> / <code>ja</code> / <code>ko</code> 协商、按需翻译与 <code>:lang()</code> 字族路由</li>
<li><strong>开发者开放平台</strong>：细粒度个人访问令牌（PAT）、签名出站 Webhook 与自动化 Bot 接口</li>
<li><strong>开放协议桥接</strong>：内置 RSS 订阅源、oEmbed 嵌入卡片与 ActivityPub / AT 协议联邦桥接</li>
</ul>
</td>
</tr>
</table>

## 架构

```mermaid
flowchart TB
    subgraph Entry["接入端与单一机器契约（OpenAPI 3.1）"]
        direction LR
        FE["frontend · 社区客户端<br/>React 19 · TanStack Start · OKLab 光学 UI"]:::client
        CON["console · 管理控制台<br/>Nuxt 4 · Vue 3 · Nitro 二次提权 BFF"]:::console
        OPEN["开放生态接入<br/>PAT · Webhook · RSS · ActivityPub / AT"]:::open
    end

    subgraph Online["在线服务进程（CGO_ENABLED=0）"]
        direction LR
        SRV["server<br/>统一 /api/v1 · 五语种协商 · 会话与 RBAC"]:::online
        GW["realtime-gateway<br/>WebSocket / SSE · HMAC 秒验票 · 分片房间"]:::online
    end

    subgraph Async["异步计算与自愈运维进程"]
        direction LR
        MW["media-worker<br/>FFmpeg CMAF 转码 · 雪碧图 · ASR 字幕"]:::worker
        AW["async-worker<br/>榜单衰减 · 反刷清洗 · 留存聚合 · 搜索对账"]:::worker
        OPS["system-updater / dokidoki-ops<br/>Ed25519 签名回退守护 · 离线应急运维 CLI"]:::worker
    end

    subgraph Microkernel["Go 1.27 三模块微内核与四象限自治扩展底座"]
        direction TB
        KERN["kernel（纯标准库生命周期与拓扑图） ← contracts（共享窄契约与标准信封）"]:::kernel
        EXT["extcatalog 编译期具名静态装配 · 扩展叶互不直接 import<br/>system · platform · domains（7 大业务域） · integrations"]:::kernel
    end

    subgraph Storage["零配置嵌入式起步 ⇄ 控制台在线探测与热切迁移"]
        direction LR
        LOCAL["单机默认零外部依赖（./data/）<br/>4 份隔离 SQLite（control / data / jobs / audit）+ 本地对象与内存通道"]:::storage
        SCALE["生产高可用集群（CLUSTER_MODE=stateless_ha）<br/>PostgreSQL 17 · MongoDB 8 · Redis · NATS · S3 · 外部检索引擎"]:::storage
    end

    FE & CON & OPEN --> SRV
    FE & CON --> GW
    SRV & GW & MW & AW & OPS --> EXT
    EXT --> KERN
    EXT --> LOCAL
    LOCAL <-->|"动态探测 · 无锁 EpochPool 热切与在线迁移"| SCALE

    classDef client fill:#FFEAF0,stroke:#E05275,stroke-width:1.6px,color:#18181B
    classDef console fill:#E8FBF2,stroke:#16A36A,stroke-width:1.6px,color:#18181B
    classDef open fill:#EEF4FF,stroke:#3B6FD4,stroke-width:1.6px,color:#18181B
    classDef online fill:#FCE7F3,stroke:#DB2777,stroke-width:1.6px,color:#18181B
    classDef worker fill:#FEF3C7,stroke:#D97706,stroke-width:1.6px,color:#18181B
    classDef kernel fill:#F3E8FF,stroke:#7E42CE,stroke-width:1.6px,color:#18181B
    classDef storage fill:#E0F7FA,stroke:#0E8A9E,stroke-width:1.6px,color:#18181B
```

- **单叶物理自治与静态装配**：`backend/kernel`（纯标准库）← `backend/contracts` ← `backend/extensions` 保持单向无环依赖。各扩展叶独立持有路由、词条、引擎无关仓储与 `openapi.yaml` 片段，彼此零直接 `import`；由 `extcatalog` 按 7 份发行选集生成具名绑定，物理移除任意业务叶后其余系统仍可直接冷编译（`tests/archcold`）。
- **零配置单机起步与在线热迁**：空环境变量默认在 `./data/` 建立四份隔离的纯 Go SQLite（`control.db`、`data.db`、`jobs.db`、`audit.db`）与本地存储；生产环境可在控制台在线探测并经无锁 `EpochPool` 热切迁移至 PostgreSQL、MongoDB、Redis、NATS 与 S3（配合事务发件箱与幂等收件箱）。
- **单一 OpenAPI 契约驱动三端协同**：后端自动导出 `backend/.cache/final-openapi.yaml`，`frontend/` 与 `console/` 统一派生强类型传输层与漂移门禁（`sync:openapi:check`），消除手写影子 DTO 并保持三端独立演进。
- **在线重算力隔离与签名自愈发布**：转码、ASR、搜索对账与反刷清洗拆分为独立进程，隔离在线 API 延迟预算；6 个交付进程均以 `CGO_ENABLED=0` 静态编译，`system-updater` 支持 Ed25519 签名校验与 `/readyz` 失败自动回退。

## 快速开始

### 方式 A：跨平台一端一容器全栈联调（社区端 + 控制台 + 后端热重载）

需 Docker Engine 24+ 与 Compose v2.33+（支持 Linux、macOS 与 Windows，宿主机零语言与数据库依赖）：

```sh
cd dev-scaffold
cp .env.example .env
docker compose up --watch
```

就绪后在浏览器访问：社区客户端 `http://localhost:3000` · 管理控制台 `http://localhost:3100`（首次访问引导初始化管理员与存储拓扑） · 后端 API `http://localhost:30000`。

> [!TIP]
> **Windows + WSL2 无 Docker Desktop 环境**：若在 Windows 磁盘编辑源码、在 WSL2 内直接运行原生 Docker Engine（9P 挂载不透传 Linux `inotify` 事件），请使用 [`dev-scaffold/win/`](dev-scaffold/win/README.md) 增量同步方案以获得原生 ext4 编译性能与即时 Vite HMR / Air 热重启。

### 方式 B：零外部依赖原生单机启动（纯 Go + 内嵌四库 SQLite）

在 Linux（原生 Linux、WSL2 或 [`.devcontainer/`](.devcontainer/devcontainer.json)）与 **Go 1.27.4+** 环境下直接启动全功能后端：

```sh
cd backend
make prepare
make run
```

默认在 `./data/` 建立四库隔离 SQLite 并监听 `https://127.0.0.1:30000`（开发态自动签发临时 TLS 证书；反代后设 `SERVER_TLS_MODE=proxy` 切换纯 HTTP），`make verify` / `make race` 均无需 Docker。

<details>
<summary><strong>展开原生启动前端工作区、可选 Compose 扩展组件与全仓验收命令</strong></summary>

<br />

```sh
# 原生启动社区客户端（http://127.0.0.1:3000，需 Node.js 22.12+ 与 pnpm 12+）
cd frontend && pnpm install --ignore-scripts && pnpm run sync:openapi && pnpm run dev

# 原生启动管理控制台（http://127.0.0.1:3100）
cd console && pnpm install --ignore-scripts && pnpm run prepare && pnpm run sync:openapi && pnpm run dev

# dev-scaffold 按需加挂实时网关/工作器，或加挂 PostgreSQL 17 + MongoDB 8.0 副本集测试在线热迁
cd dev-scaffold && docker compose --profile realtime --profile workers --profile postgres --profile mongodb up --watch

# 三端全量门禁校验（在 Linux / WSL2 下执行）
cd backend && make arch-static && make surface-check && make doccheck && make verify && make race
cd frontend && pnpm run verify
cd console && pnpm run verify
```

</details>

## 仓库结构

| 工作区 / 路径 | 技术栈与核心产物 | 职责边界 |
|---|---|---|
| [`backend/`](backend/README.md) | `Go 1.27` · `Zero-CGO` · 3 本地模块 · 6 交付进程 | 纯标准库微内核 `kernel`、共享窄契约 `contracts`、四象限自治扩展树 `extensions/`、静态选集装配器与架构/文档守卫工具链 |
| [`frontend/`](frontend/README.md) | `React 19` · `TanStack Start` · `Vite 8` · `pnpm Monorepo` | 面向用户与创作者的社区客户端：OKLab 动态色阶与无框镜面亚克力设计系统、7 个跨端宿主窄插口、OpenAPI 派生 SDK 与 16 分片实时池 |
| [`console/`](console/README.md) | `Nuxt 4` · `Vue 3` · `Reka UI` · `Nitro BFF` | 专职治理与运维控制台：流式同源反代、高敏二次提权（TOTP / Passkey）、7 大治理业务域、动态配置控制面与多存储热切迁移界面 |
| [`dev-scaffold/`](dev-scaffold/README.md) | `Docker Compose Watch` · `Air` · [`win/`](dev-scaffold/win/README.md) | 与生产镜像物理隔离的一端一容器本地开发脚手架，集中注入端口/Origin 接线，托管 Go 增量重编优雅热重启与前端 HMR |
| [`.devcontainer/`](.devcontainer/devcontainer.json) | `Dev Containers` · `Linux Toolchain` | 容器化 Linux 一致性开发与验证工作区配置 |
| [`.github/workflows/`](.github/workflows/backend.yml) | `GitHub Actions` | [`backend.yml`](.github/workflows/backend.yml)、[`frontend.yml`](.github/workflows/frontend.yml)、[`console.yml`](.github/workflows/console.yml) 独立持续集成、竞态检测、契约漂移门禁与 `doccheck` 校验 |

## 文档

| 专题分类 | 核心文档入口 |
|---|---|
| **研发与运维** | [开发与分层测试](backend/docs/guides/development-and-testing.md) · [运行维护与自愈发布](backend/docs/guides/operations-and-release.md) · [进程与选集映射](backend/cmd/README.md) · [容器联调脚手架](dev-scaffold/README.md) |
| **协议、存储与配置** | [HTTP 与鉴权](backend/docs/specs/http-and-auth.md) · [多语种与表达式](backend/docs/specs/i18n-and-expression.md) · [存储拓扑与持久契约](backend/docs/specs/storage-and-datastore.md) · [业务域目录](backend/docs/specs/domain-catalog.md) · [配置字典](backend/docs/specs/configuration.md) |
| **后端微内核架构** | [模块与发行架构](backend/docs/architecture/overview.md) · [微内核与生命周期](backend/docs/architecture/kernel-and-lifecycle.md) · [单叶自治与绑定](backend/docs/architecture/extension-autonomy.md) · [数据存储与集成](backend/docs/architecture/data-and-integrations.md) |
| **前端与控制台架构** | [社区客户端文档中心](frontend/docs/README.md) · [光学亚克力与动效系统](frontend/docs/architecture/optical-and-motion-system.md) · [管理控制台文档中心](console/docs/README.md) · [治理设计与涟漪交互](console/docs/architecture/design-system-and-motion.md) |
| **进度台账与演进** | [文档总索引](backend/docs/README.md) · [后端已实现清单](backend/docs/plans/backend-features-implemented.md) · [后端待建清单](backend/docs/plans/backend-features-unimplemented.md) · [架构演进与 ADR](backend/docs/changelog/architecture-evolution.md) |

[ci-backend-shield]: https://img.shields.io/github/actions/workflow/status/reina0721/dokidoki/backend.yml?branch=main&style=flat-square&label=Backend%20CI&logo=go&logoColor=white
[ci-backend-url]: https://github.com/reina0721/dokidoki/actions/workflows/backend.yml
[ci-frontend-shield]: https://img.shields.io/github/actions/workflow/status/reina0721/dokidoki/frontend.yml?branch=main&style=flat-square&label=Frontend%20CI&logo=react&logoColor=white
[ci-frontend-url]: https://github.com/reina0721/dokidoki/actions/workflows/frontend.yml
[ci-console-shield]: https://img.shields.io/github/actions/workflow/status/reina0721/dokidoki/console.yml?branch=main&style=flat-square&label=Console%20CI&logo=nuxt&logoColor=white
[ci-console-url]: https://github.com/reina0721/dokidoki/actions/workflows/console.yml
[openapi-shield]: https://img.shields.io/badge/Contract-OpenAPI%203.1-3EB489?style=flat-square&logo=openapiinitiative&logoColor=white
[i18n-zh-shield]: https://img.shields.io/badge/i18n-简%20%7C%20繁%20%7C%20EN%20%7C%20日本語%20%7C%20한국어-F06E8E?style=flat-square
[go-shield]: https://img.shields.io/badge/Backend-Go%201.27%20%C2%B7%20Zero--CGO-199BB6?style=flat-square&logo=go&logoColor=white
[react-shield]: https://img.shields.io/badge/Client-React%2019%20%C2%B7%20TanStack%20Start-4581E1?style=flat-square&logo=react&logoColor=white
[nuxt-shield]: https://img.shields.io/badge/Console-Nuxt%204%20%C2%B7%20Nitro%20BFF-00DC82?style=flat-square&logo=vuedotjs&logoColor=white
[datastore-shield]: https://img.shields.io/badge/Datastore-SQLite%20%E2%87%84%20PostgreSQL%20%C2%B7%20MongoDB-9B5DE5?style=flat-square
