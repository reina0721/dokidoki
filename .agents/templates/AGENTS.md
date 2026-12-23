# AGENTS.md — DokiDoki Engineering Constitution

本文件是检出目录本地生效的仓库级工程边界与验证入口路标（由 `.agents/templates/AGENTS.md` 派生，根目录 `/AGENTS.md` 被 `.gitignore` 忽略）。管理控制台内部细则见 `console/AGENTS.md`，社区客户端内部细则见 `frontend/AGENTS.md`。

**上下文分工原则（零重复）**：本文件仅陈述代码树无法直接推断的**当前仓库客观契约与验证命令**。通用元认知、跨栈第一性原理、技术栈与赛道专项准则、上线质量关卡及本仓工具流，统一由运行时按 `.agents/skills/*/SKILL.md` 顶部的 `description` 按需触发加载，不在此处重复抄写。

## 一、系统硬边界

1. **Linux 唯一运行环境**：
   - 凡具备 Linux 运行条件（原生 Linux、WSL、Linux 容器或 `dev-scaffold/`），构建、运行、测试与调试一律仅在 Linux 中执行，严禁在 Windows 或 macOS 宿主机直接启动项目构建或运行进程。
2. **后端三模块单向依赖与单叶自治**：
   - `backend/kernel`（纯标准库）← `backend/contracts`（仅标准库 + `kernel`）← `backend`（组合 `system`、`platform`、`domains`、`integrations`、`assemble` 与 `catalog/*`），零反向依赖。
   - 扩展叶之间不直接 `import` 彼此包（含测试）；跨叶协作由消费方就地声明最小窄接口，经 `extcatalog generate` 静态绑定；不使用 `init()` 自注册、可变全局单例或 `context.WithValue` 隐式传依赖；进程停机严格遵循**先停新请求准入 → 等待在途任务有界排空 → 逆序释放底层资源**。
3. **零配置启动、引擎无关持久层与单叶本地事务**：
   - 业务与平台层零数据库或中间件驱动依赖；空环境变量启动默认在 `DATA_DIR` 下以 4 份物理隔离的嵌入式 SQLite（`control.db`、`data.db`、`jobs.db`、`audit.db`）运行全站，支持控制台在线探测、热切换与跨引擎迁移（`CLUSTER_MODE=stateless_ha` 启动期拒绝本地嵌入式单点绑定）；跨扩展叶不共享底层数据库事务，统一采用单叶本地事务配合事务发件箱或幂等补偿。
4. **多工作区契约耦合与独立演进**：
   - `backend/.cache/final-openapi.yaml`（由 `extcatalog openapi -profile serverfull` 导出）是跨工作区唯一 HTTP 接口结构真源；客户端工作区统一基于该机器契约自动派生强类型传输层，不维护手写影子 DTO；`dev-scaffold/` 专职本地容器化热重启联调，与生产交付镜像物理隔离。
   - `backend/`、`console/`（专职管理控制台）与 `frontend/`（面向普通用户与创作者的社区客户端）为职责正交的独立工作区：各工作区仅通过对外机器契约耦合，各自独立持有内部技术栈、目录结构与视觉交互体系（`console/AGENTS.md` 与 `frontend/AGENTS.md` 的框架和外观约定互不串台）。
   - `backend/docs/plans/*-features-*.md` 按三端分卷维护，单次仅实施被勾选端；增量业务页均建立在对应工作区已验收底座与静态守卫之上。

## 二、全局争用点与 `.agents/skills/` 分层体系

- **并发争用热点**：`backend/{kernel,contracts,go.mod}`、`backend/extensions/{assemble,catalog}`、`backend/docs/specs/surface-lock.json`、`console/{ui,sdk,platform}`、`frontend/packages/{contracts-sdk,host-ports,i18n,design-system,app-shell}`。多会话并发修改时加载 `dokidoki-task-triage`；生成文件冲突一律丢弃冲突标记后重跑对应生成器。
- **`.agents/skills/` 正交分层结构**（前四类与蒸馏器均保持 100% 跨仓库可移植、零本仓路径硬编码）：
  - **跨物种通用公理与蒸馏器**：顶层推演与边界判断 `autonomous-thinking-and-breakthrough`、认知蒸馏与双盲验真 `meta-skill-distiller`、跨栈底座 `architect-design-mindset`、`frontend-design-mindset`（跨画风界面物理与人体工学底线）、`frontend-system-composition`（跨画风复合插槽、空间编排与页面装配架构）、`api-contract-and-usage-design`、`context-ripple-and-sync`、`direct-technical-writing`、`repo-facade-design`；
  - **技术栈与系统层专项**：严格按已选语言、框架或系统层触发——`master-go-pike-cox`、`master-systems-hashimoto-fitzpatrick`、`master-data-kleppmann-ousterhout`、`master-monolith-dhh-linsley`、`master-web-roe-harris`、`master-vue-evan-you`、`master-react-abramov-vercel`、`master-craft-rauno-emil`；
  - **通用生产交付关卡**：`lifecycle-wedge-and-scope`、`lifecycle-adversarial-qa`、`lifecycle-capacity-and-cost`、`lifecycle-security-and-antiabuse`、`lifecycle-ship-and-deploy`、`lifecycle-sre-and-antifragile`、`lifecycle-public-launch-readiness`；
  - **选配场域、垂直赛道与特定风格包**：仅在对应产品场域、垂直业务或显式选定风格时激活——效率工作台 `master-design-karri-jobs`、消费级视觉世界 `master-design-world-and-delight`、流媒体与实时房间 `master-media-realtime-streaming`、社区生态 `master-product-community-soul`、早期网络冷启动 `master-growth-pg-coldstart`（以及按需独立挂载的 `style-*` 特定视觉流派包）；
  - **本仓工作流适配层（`dokidoki-*`）**：承载当前仓库专属工具链（`extcatalog`、`taskcoord`、`surfacecheck`、`testgate`、`doccheck`）与三端清单流转规程。

## 三、分层验证命令（仅限 Linux 环境）

### 后端（在 `backend/` 下执行）

| 适用变更面 | Linux 命令 |
|---|---|
| 新检出或切换工作树预热 | `make prepare` |
| 单叶内部逻辑、DTO 或词条 | `./tools/go --fast test -count=1 ./extensions/domains/<group>/<leaf>/...` |
| 导入边界、薄入口、测试卫生与命令存活 | `make arch-static`（或 `make test-l1`） |
| 按 SPI 依赖图自动跑受影响闭包 | `make gate-auto`（仅看计划：`./tools/go --fast run ./tools/testgate -tier=auto -plan-only`） |
| 路由、OpenAPI、配置键、`store:` 字段或 `.md` 文档 | `make surface-check` 与 `make doccheck` |
| 核心全量终验与竞态检测（纯 Go SQLite，零 Docker） | `make verify`、`make race`、`make verify-cold` |
| 外置数据库驱动与迁移实测（按需启停 `make dev-postgres-up` / `make dev-mongo-up`） | `make verify-postgres` / `make verify-mongo` |

### 客户端工作区与开发脚手架

| 工作区 | 适用变更面 | Linux 命令 |
|---|---|---|
| **`frontend/`** | OpenAPI 派生类型同步与漂移检查 | `pnpm run sync:openapi` / `pnpm run sync:openapi:check` |
| **`frontend/`** | 架构守卫、类型、单测、全量门禁与双引擎端到端 | `pnpm run arch:check`、`pnpm run typecheck`、`pnpm run test:unit`、`pnpm run verify`、`pnpm run test:e2e` |
| **`console/`** | OpenAPI 派生类型同步与漂移检查 | `pnpm run sync:openapi` / `pnpm run sync:openapi:check` |
| **`console/`** | 架构守卫、类型、单测、全量门禁与浏览器端到端 | `pnpm run arch:check`、`pnpm run typecheck`、`pnpm run test:unit`、`pnpm run verify`、`pnpm run test:e2e` |
| **`dev-scaffold/`** | 容器拓扑校验与全栈热重启联调 | `docker compose --profile full config --quiet`、`docker compose up --watch` |
