# DokiDoki Backend

DokiDoki 后端由三个本地 Go 模块（`kernel`、`contracts`、`backend`）、四象限 97 个独立扩展模块、10 份静态发行选集与 9 个可交付进程组成。各扩展通过编译期生成的静态具名绑定组装，提供统一的 `/api/v1` JSON 协议、5 语种无状态协商与控制台动态配置。

---

## 快速开始

环境要求：**Go 1.27.4+**、**MongoDB 8.0+ 副本集**、**Node.js 20+**（用于 `doccheck` 文档检查）。

```sh
cd backend
cp .env.example .env
make dev-db-up
make run
```

默认监听 `https://127.0.0.1:30000`（`SERVER_ENV=dev` 未指定证书时自动生成本机临时证书；置于反向代理后可设 `SERVER_TLS_MODE=proxy` 切换纯 HTTP）。环境变量高于 `.env` 文件，完整配置项见[运行配置字典](docs/specs/configuration.md)。

---

## 常用命令

所有命令在 `backend/` 目录下执行（定义见 [Makefile](Makefile) 与 [`tools/devgo`](tools/devgo/README.md)）：

| 场景 | 命令 | 说明 |
|---|---|---|
| **准备环境** | `make prepare` | 生成工作区私有的 `.cache/go.work` |
| **本地数据库** | `make dev-db-up` / `make dev-db-down` | 通过 Docker 或 Podman 启停本地 MongoDB 8.0 测试副本集 |
| **单包快测** | `./tools/go --fast test -count=1 ./extensions/domains/<group>/<leaf>/...` | 跳过全选集重检，秒级运行单个模块测试（无需数据库） |
| **L1 静态检查** | `make test-l1` | 运行 `kernel`、`contracts` 单测及 `tests/arch` 静态边界检查 |
| **增量门禁** | `make gate-auto` | 按依赖图计算变更波及闭包并运行对应校验与单测 |
| **L2 静态校验** | `make vet` | 校验全部 10 份发行选集绑定并执行三模块 `go vet` |
| **契约与文档** | `make surface-check` / `make doccheck` | 校验对外路由/配置/BSON 表面锁与全仓文档链接及格式 |
| **L3 完整验收** | `make verify` / `make race` | 运行含物理删叶冷构建在内的全量测试与竞态检测（需副本集） |
| **构建与审计** | `make release` / `make release-audit` | 编译本机及 `linux/amd64`、`linux/arm64` 九进程静态产物并执行漏洞与许可证审计 |

---

## 目录结构

```text
backend/
├── cmd/              # 9 个独立进程入口（server / realtime-gateway / async-worker / media-worker 等，见 cmd/README.md）
├── kernel/           # 独立 Go 模块：仅依赖标准库的拓扑图、绑定槽、生命周期宿主、操作标识与有界总线
├── contracts/        # 独立 Go 模块：共享扩展协议、HTTP 信封、轻量词条目录与基础设施窄接口
├── extensions/       # 扩展实现树：catalog/ 静态选集 + assemble/ 装配器 + {system,platform,domains,integrations} 四象限
├── tests/            # 测试套件：tests/arch（静态边界与删叶构建检查）+ tests/compat（全站协议与恢复测试）
├── tools/            # 工程工具：devgo（统一入口）、extcatalog（选集生成）、testgate、surfacecheck、taskcoord、localrelease、doccheck
├── docs/             # 工程文档（architecture / specs / guides / plans / changelog）
├── compose.dev.yaml  # 本地开发 MongoDB 8.0 单节点副本集编排
└── Dockerfile        # 多阶段非 root 静态容器镜像构建定义
```

子目录说明：[`cmd/README.md`](cmd/README.md) · [`extensions/README.md`](extensions/README.md) · [`tools/devgo/README.md`](tools/devgo/README.md) · [`tools/localrelease/README.md`](tools/localrelease/README.md)

---

## 文档

| 主题 | 文档 |
|---|---|
| **开发与运维** | [开发与测试](docs/guides/development-and-testing.md) · [运行维护与发布](docs/guides/operations-and-release.md) |
| **对外协议与配置** | [HTTP 协议与认证权限](docs/specs/http-and-auth.md) · [多语言与表达](docs/specs/i18n-and-expression.md) · [业务域目录](docs/specs/domain-catalog.md) · [运行配置字典](docs/specs/configuration.md) |
| **系统架构** | [模块与发行架构](docs/architecture/overview.md) · [微内核与生命周期](docs/architecture/kernel-and-lifecycle.md) · [单叶自治与绑定协议](docs/architecture/extension-autonomy.md) · [数据存储与外部集成](docs/architecture/data-and-integrations.md) |
| **进度与历史记录** | [后端已实现清单](docs/plans/backend-features-implemented.md) · [后端待建清单](docs/plans/backend-features-unimplemented.md) · [接口收官与联调看板](docs/plans/active-modernization.md) · [架构演进与决策记录](docs/changelog/architecture-evolution.md) · [历史清退对照台账](docs/changelog/legacy-retirement-ledger.md) |
