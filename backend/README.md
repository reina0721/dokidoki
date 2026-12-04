# DokiDoki Backend

DokiDoki 后端由三个本地 Go 模块（`kernel`、`contracts`、`backend`）、四象限 **41 个自治扩展叶** 与 **5 个独立可交付进程** 组成。系统采用静态具名绑定生成（零运行期反射服务定位）、统一现代 `/api/v1` JSON 信封、无状态 BCP-47 全量多语言投影，并由架构守卫强制保证 **“多人并行改两叶零全局冲突，物理删任意业务叶 100% 净退”**。

---

## 一、后端工程师阅读导航（按认知顺序）

初次接手后端或查找特定问题时，建议按以下顺序进入 [`docs/`](docs/README.md)：

| 阅读阶段 | 核心问题 | 入口文档 |
|---|---|---|
| **1. 跑起来与日常研发** | 怎么配环境、改业务叶、跑秒级快反测试、运维五个进程？ | [研发与分层测试指南](docs/guides/development-and-testing.md) · [五进程运维与发布手册](docs/guides/operations-and-release.md) |
| **2. 查对外契约与配置** | 接口路由、状态码、错误码、认证、多语言和环境变量怎么约定？ | [HTTP 与认证权限规范](docs/specs/http-and-auth.md) · [全量 i18n 与表达规范](docs/specs/i18n-and-expression.md) · [20 业务域目录](docs/specs/domain-catalog.md) · [运行配置字典](docs/specs/configuration.md) |
| **3. 懂底层架构与红线** | 微内核怎么调度资源？四象限怎么隔离？为什么删掉目录还能编译？ | [架构全景总览](docs/architecture/overview.md) · [微内核与生命周期](docs/architecture/kernel-and-lifecycle.md) · [单叶自治与具名协议](docs/architecture/extension-autonomy.md) · [数据与外部集成边界](docs/architecture/data-and-integrations.md) |
| **4. 看当前进度与规划** | 当前还有哪些批次待收官？后续靓号与社区玩法怎么插拔？ | [现代 API 收官实施看板](docs/plans/active-modernization.md) · [高可玩性编号与社区玩法蓝图](docs/plans/playful-ids-and-community.md) |
| **5. 溯源历史决策与清退** | 架构经历了哪几轮演进？以前的旧路由、旧配置去哪了？ | [六阶段架构演进史与 ADR](docs/changelog/architecture-evolution.md) · [历史包袱清退对照台账](docs/changelog/legacy-retirement-ledger.md) |

---

## 二、5 分钟本地快速启动

### 环境要求
- **Go 1.27.4+**（本地开发通过 `.cache/go.work` 自动装载三个本地模块）
- **MongoDB 8.0+ 副本集**（账号注册、凭据轮换与 RBAC 变更依赖多文档事务）
- **Node.js 20+**（仅用于运行 `doccheck` 文档链接与落位门禁）

### 启动站点服务
进程环境变量优先于工作目录中的 `.env`。本地开发可从 [`.env.example`](.env.example) 复制最小配置：

```sh
cd backend
cp .env.example .env
make run
```

Windows PowerShell 在 `backend/` 下运行：

```powershell
.\tools\go.ps1 run ./cmd/server
```

默认监听 `https://127.0.0.1:30000`（`SERVER_ENV=dev` 未指定 PEM 证书时自动生成进程内临时 localhost 证书；置于反向代理后可设 `SERVER_TLS_MODE=proxy` 切换纯 HTTP）。完整环境变量说明见[运行配置字典](docs/specs/configuration.md)。

### 常用研发、测试与发布命令速查

所有 `make` 与 `Taskfile` 命令均在 `backend/` 目录下执行（详见 [Makefile](Makefile) 与 [Taskfile.yml](Taskfile.yml)）：

| 场景层级 | 用途 | GNU Make（Linux/macOS） | Windows PowerShell（`backend/` 下） |
|---|---|---|---|
| **工作区** | 生成 `.cache/go.work` 本地三模块工作区 | `make prepare` | `.\tools\go.ps1 --task prepare` |
| **L1 快反** | 单叶秒级单测（跳过全量选集重检，无需 Mongo） | — | `.\tools\go.ps1 -Fast test -count=1 ./extensions/domains/<group>/<leaf>/...` |
| **L1 守卫** | 三模块单测 + 毫秒级静态 AST/i18n/反堆积守卫 | `make test-l1` | `.\tools\go.ps1 --task test-l1` |
| **L2 校验** | 六份发行绑定校验 + 三模块静态检查 `vet` | `make vet` | `.\tools\go.ps1 --task vet` |
| **文档门禁** | 全仓 Markdown 链接、锚点、行号与落位规范检查 | `make doccheck` | `.\tools\go.ps1 --task doccheck` |
| **L3 终验** | 全量验收（含物理删叶冷构建矩阵与零跳过检查，需副本集） | `make verify` | `.\tools\go.ps1 --task verify` |
| **L3 竞态** | 全量 `CGO_ENABLED=1` 竞态检测（需专用副本集） | `make race` | `.\tools\go.ps1 --task race` |
| **构建发布** | 构建本机及 `linux/amd64`、`linux/arm64` 五进程产物 | `make release` | `.\tools\go.ps1 release` |
| **供应链审计** | 双架构构建 + `govulncheck` + CycloneDX SBOM + 许可证探测 | `make release-audit` | `.\tools\go.ps1 --task release-audit` |

---

## 三、后端源码顶层目录速览

```text
backend/
├── cmd/            # 5 个独立进程入口（server / data-maintenance / video-index-worker / video-index-ops / mail-delivery-ops）
├── kernel/         # 独立 Go 模块：零外部依赖的微内核（DAG 拓扑、受限绑定槽、生命周期宿主、操作标识、有界总线）
├── contracts/      # 独立 Go 模块：仅依赖标准库与 kernel 的共享协议（SPI、HTTP 信封、轻量词条目录、基础设施窄端口）
├── extensions/     # 产品扩展树：catalog/ 六发行选集 + assemble/ 装配器 + {system,platform,domains,integrations} 四象限
├── tests/          # 自动化防线：tests/arch（静态边界与物理删叶冷构建守卫）+ tests/compat（全站契约、并发与恢复验收）
├── tools/          # 工程工具链：extcatalog（选集/配置生成）、testgate（分层门禁）、localrelease（发布审计）、doccheck（文档门禁）
├── docs/           # 后端正交工程文档中心（architecture / specs / guides / plans / changelog）
└── Dockerfile      # 多阶段非 root 最小化容器构建定义
```

各子目录就近入口说明：[`cmd/README.md`](cmd/README.md) · [`extensions/README.md`](extensions/README.md) · [`tools/localrelease/README.md`](tools/localrelease/README.md) · [`tests/arch/`](tests/arch) · [`tests/compat/`](tests/compat)
