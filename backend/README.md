# DokiDoki Backend

DokiDoki 后端由三个本地 Go 模块（`kernel`、`contracts`、`backend`）、四象限 111 个独立扩展模块、12 份静态发行选集（含零 MongoDB 依赖的 `serverlite`）与 11 个可交付进程组成。各扩展通过编译期生成的静态具名绑定组装，提供统一的 `/api/v1` JSON 协议、5 语种无状态协商、引擎无关结构化存储（SQLite / PostgreSQL / MongoDB）与控制台动态基础设施编排。

---

## 快速开始

环境要求：**Go 1.27.4+**、**Node.js 20+**（用于 `doccheck` 文档检查）。单机运行无需预先部署外部数据库、缓存或对象存储。

```sh
cd backend
make prepare
make run
```

空环境变量启动默认在 `./data/` 自动初始化四份物理隔离的嵌入式 SQLite 数据库（`control.db`、`data.db`、`jobs.db`、`audit.db`）、`0600` 主密钥与本地对象目录，并监听 `https://127.0.0.1:30000`（`SERVER_ENV=dev` 未指定证书时自动生成本机临时证书；置于反向代理后可设 `SERVER_TLS_MODE=proxy` 切换纯 HTTP）。环境变量高于 `.env` 文件，完整配置项见[运行配置字典](docs/specs/configuration.md)。

---

## 常用命令

所有命令在 `backend/` 目录下执行（定义见 [Makefile](Makefile) 与 [`tools/devgo`](tools/devgo/README.md)）：

| 场景 | 命令 | 说明 |
|---|---|---|
| **准备环境** | `make prepare` | 生成工作区私有的 `.cache/go.work` |
| **外置适配器容器** | `make dev-postgres-up` / `make dev-mongo-up` | 按需通过 Docker Compose profile 启停本地 PostgreSQL 17 或 MongoDB 8.0 实例（停止对应 `-down`；核心测试无需外部数据库） |
| **单包快测** | `./tools/go --fast test -count=1 ./extensions/domains/<group>/<leaf>/...` | 跳过全选集重检，基于内嵌 SQLite 秒级运行单个模块全套单测与仓储测试 |
| **L1 静态检查** | `make test-l1` | 运行 `kernel`、`contracts` 单测及 `tests/arch` 静态边界与测试卫生守卫 |
| **增量门禁** | `make gate-auto` | 按依赖图计算变更波及闭包并运行对应校验与单测 |
| **L2 静态校验** | `make vet` | 校验全部 12 份发行选集绑定并执行三模块 `go vet` |
| **契约与文档** | `make surface-check` / `make doccheck` | 校验对外路由/动态配置/持久化模型表面锁与全仓文档链接及格式 |
| **核心验收与竞态** | `make verify` / `make race` / `make verify-cold` | 零 Docker 运行三模块全量单测、竞态检测与 `tests/archcold` O(1) 物理删叶构建验证 |
| **适配器实测** | `make verify-postgres` / `make verify-mongo` | 运行带构建标签（`postgres` / `mongodb`）的外置存储驱动与跨引擎迁移套件 |
| **构建与审计** | `make release` / `make release-audit` | 编译本机及 `linux/amd64`、`linux/arm64` 十一进程静态产物（含 `server-lite`）并执行漏洞与许可证审计 |

---

## 目录结构

```text
backend/
├── cmd/              # 11 个独立进程入口（server / server-lite / realtime-gateway / async-worker / media-worker / account-ops 等，见 cmd/README.md）
├── kernel/           # 独立 Go 模块：仅依赖标准库的拓扑图、绑定槽、生命周期宿主、操作标识与有界总线
├── contracts/        # 独立 Go 模块：共享扩展协议、HTTP 信封、轻量词条目录与基础设施窄接口
├── extensions/       # 扩展实现树：catalog/ 静态选集 + assemble/ 装配器 + {system,platform,domains,integrations} 四象限
├── tests/            # 测试套件：tests/arch（纯静态守卫）+ tests/archcold（O(1) 删叶冷构建）+ tests/compat（全站协议与迁移测试）
├── tools/            # 工程工具：devgo（统一入口）、extcatalog（选集生成）、testgate、surfacecheck、taskcoord、localrelease、doccheck
├── docs/             # 工程文档（architecture / specs / guides / plans / changelog）
├── compose.dev.yaml  # 可选本地外置适配器编排（profiles: postgres / mongodb）
└── Dockerfile        # 多阶段非 root 静态容器镜像构建定义
```

子目录说明：[`cmd/README.md`](cmd/README.md) · [`extensions/README.md`](extensions/README.md) · [`tools/devgo/README.md`](tools/devgo/README.md) · [`tools/localrelease/README.md`](tools/localrelease/README.md)

---

## 文档

| 主题 | 文档 |
|---|---|
| **开发与运维** | [开发与测试](docs/guides/development-and-testing.md) · [运行维护与发布](docs/guides/operations-and-release.md) |
| **对外协议与配置** | [HTTP 协议与认证权限](docs/specs/http-and-auth.md) · [多语言与表达](docs/specs/i18n-and-expression.md) · [存储拓扑与持久契约](docs/specs/storage-and-datastore.md) · [业务域目录](docs/specs/domain-catalog.md) · [运行配置字典](docs/specs/configuration.md) |
| **系统架构** | [模块与发行架构](docs/architecture/overview.md) · [微内核与生命周期](docs/architecture/kernel-and-lifecycle.md) · [单叶自治与绑定协议](docs/architecture/extension-autonomy.md) · [数据存储与外部集成](docs/architecture/data-and-integrations.md) |
| **进度与历史记录** | [后端已实现清单](docs/plans/backend-features-implemented.md) · [后端待建清单](docs/plans/backend-features-unimplemented.md) · [接口收官与联调看板](docs/plans/active-modernization.md) · [架构演进与决策记录](docs/changelog/architecture-evolution.md) · [历史清退对照台账](docs/changelog/legacy-retirement-ledger.md) |
