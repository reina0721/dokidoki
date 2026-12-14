# AGENTS.md — DokiDoki Engineering Constitution

本文件是检出目录本地生效的极简路标（由 `.agents/templates/AGENTS.md` 派生，根目录 `/AGENTS.md` 被 `.gitignore` 忽略）。前端工作区细则见 [frontend/AGENTS.md](../../frontend/AGENTS.md)。

**上下文分工原则（零重复）**：本文件仅保留代码树无法直接推断的**系统硬边界与验证入口**。专业领域判断、产品审美、从立项到上线的通关关卡与本地工具操作细则，统一由运行时按 `.agents/skills/*/SKILL.md` 顶部的 `description` 自动发现并按需加载，不在此处重复抄写流程或穷举大表。

## 零、独立思考、规则分级与破壁权

非琐碎任务以 [autonomous-thinking-and-breakthrough](../skills/autonomous-thinking-and-breakthrough/SKILL.md) 为顶层思考准则：
- **守住目的，不死守过时形式**：第一节为**系统真底线**（安全、数据不坏、单向无环、停机排空）；其余目录分层、组件包装、分支工作流与静态守卫均为**带前提的工程手段**。
- **反过度设计与破壁权**：当下日常任务在未获重构授权前尊重既有边界把地基跑通；一旦进入架构评审、新端立项或重构瘦身，禁止把「在臃肿旧框框里糊胶水跑绿门禁」冒充完成目标——凡旧规则、旧包装或粗糙守卫阻碍更干净轻巧的解法且不伤产品承诺，直接突破并同步清理该过时守卫。

## 一、系统硬边界（不可退让底线）

1. **Linux 唯一运行环境**：
   - 凡具备 Linux 运行条件（原生 Linux、WSL、Linux 容器或 `dev-scaffold/`），构建、运行、测试与调试一律仅在 Linux 中执行，严禁在 Windows 或 macOS 宿主机直接跑项目进程。
2. **后端三模块单向依赖与单叶自治**：
   - `backend/kernel`（纯标准库）← `backend/contracts`（仅标准库 + `kernel`）← `backend`（组合 `system`、`platform`、`domains`、`integrations`、`assemble` 与 `catalog/*`），零反向依赖。
   - 扩展叶之间不直接 `import` 彼此包（含测试）；跨叶协作由消费方就地声明最小窄接口，经 `extcatalog generate` 静态绑定；不使用 `init()` 自注册、可变全局单例或 `context.WithValue` 偷传依赖；停机严格遵循**先停新准入 → 等在途排空 → 逆序释放资源**。
3. **零配置启动、引擎无关持久层与禁跨叶共享事务**：
   - 业务与平台层零数据库/中间件驱动依赖；空环境变量默认在 `DATA_DIR` 下以 4 份隔离 SQLite（`control.db`、`data.db`、`jobs.db`、`audit.db`）跑通全站，支持控制台在线热切换与跨引擎迁移（`CLUSTER_MODE=stateless_ha` 拒绝本地嵌入式绑定）；跨叶协同走单叶本地事务 + 发件箱或幂等补偿。
4. **多工作区契约边界**：
   - `backend/.cache/final-openapi.yaml`（由 `extcatalog openapi -profile serverfull` 导出）是前后端唯一接口结构真源；`frontend/`（Nuxt 4 + Vue 3）、`console/`（React + Vite 参考台）与未来 `web` 客户端均基于该契约生成强类型客户端，严禁手抄后端 DTO；`dev-scaffold/` 专职本地热重启容器联调，与生产镜像隔离。
   - **三端独立推进**：`backend/docs/plans/*-features-*.md` 按 `backend`/`web`/`console` 分卷，单次仅实施被勾选端；用户前台未完成底座与守卫立项前不拼凑散乱页面。

## 二、全局争用点与分层 Skill 体系

- **并发争用热点**：`backend/{kernel,contracts,go.mod}`、`backend/extensions/{assemble,catalog}`、`backend/docs/specs/surface-lock.json`、`frontend/packages/{kernel,contracts,ui,api-sdk}`。多会话并发写冲突时加载 `dokidoki-task-triage`；生成文件冲突一律丢弃冲突块重跑生成器。
- **四层按需加载的 `.agents/skills/` 家族**（运行时自动发现）：
  - **`master-*`（纯血通用技术/产品/设计大师大脑）**：零项目旧目录死绑定，提供单体与契约直连、Go/系统网络、数据账本、Vue/全栈 Web、流媒体弹幕、社区产品灵魂、界面审美与微交互、冷启动增长的顶级拍板直觉；
  - **`lifecycle-*`（从立项到公网上线全周期通关团）**：覆盖立项削枝、真机对抗 QA、黑产与钱包风控、容量与成本精算、公网部署/CDN 防串号、SRE 值班止血与公测合规首航；
  - **`meta-skill-distiller`（女娲深度蒸馏与双盲对比母机）**：随时按三重验证与挂/不挂对比标准扩招新领域大师；
  - **`dokidoki-*` 与通用写作/契约底盘**：承载当前仓库专属工具命令（`extcatalog`、`taskcoord`、`surfacecheck`、`doccheck`）与契约/文档基准规范。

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

### 前端、参考台与开发脚手架

| 工作区 | 适用变更面 | Linux 命令 |
|---|---|---|
| **`frontend/`** | OpenAPI 派生类型同步与漂移检查 | `pnpm run sync:openapi` / `pnpm run sync:openapi:check` |
| **`frontend/`** | 架构守卫、类型、单测、全量门禁与浏览器端到端 | `pnpm run arch:check`、`pnpm run typecheck`、`pnpm run test:unit`、`pnpm run verify`、`pnpm run test:e2e` |
| **`console/`** | 参考台契约校验、代码检查、单测、构建与浏览器测试 | `pnpm check:openapi`、`pnpm lint`、`pnpm test`、`pnpm build`、`pnpm test:browser` |
| **`dev-scaffold/`** | 容器拓扑校验与全栈热重启联调 | `docker compose --profile full config --quiet`、`docker compose up --watch` |
