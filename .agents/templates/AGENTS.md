# AGENTS.md — DokiDoki Engineering Constitution

本文件是检出目录本地生效的极简路标（由 `.agents/templates/AGENTS.md` 派生，根目录 `/AGENTS.md` 被 `.gitignore` 忽略）。管理控制台自有局部细则见 `console/AGENTS.md`。

**上下文分工原则（零重复）**：本文件仅保留代码树无法直接推断的**系统硬边界与验证入口**。顶层元认知、跨栈第一性原理、领域大师直觉、上线通关关卡与本地工具工作流，统一由运行时按 `.agents/skills/*/SKILL.md` 顶部的 `description` 精准触发加载，不在此处重复抄写流程或穷举大表。

## 零、顶层元认知、迷雾守恒与取神弃壳破壁权

一切非琐碎探索、规划、设计与编码以 `.agents/skills/autonomous-thinking-and-breakthrough/SKILL.md` 为最高总脑：
- **意图重绘与阶段迷雾守恒**：面对跳跃或许愿式表达，主动剥离硬事实、审美锚点、随口比方与探索迷雾，以带主见的方案重绘替代连环选择题审问；正式立项定案前主动护住未开战业务端（如 `frontend/`）的战争迷雾，严禁把既有管理台的局部技术栈或外观家规早产锁死到新战场上；方案拍板实施后则由工程侧全权兜底一竿子打穿。
- **取底线之神、剥旧工程之壳**：第一节为跨场景**系统真底线之神**（安全闭合、账本与数据不坏、单向无环、停机排空）；其余目录层数、局部主题矩阵、组件包装、分支流与静态守卫均为**带前提的工程手段**。日常增量走【跑通现地基档】；一旦进入架构评审、新端立项或重构瘦身（【破壁重塑档】），禁止拿「在臃肿旧框框里糊胶水跑绿门禁」冒充完成——凡旧规则、旧躯壳或粗糙守卫阻碍更干净轻巧的解法且不伤产品承诺，直接突破并同步清理该过时守卫。

## 一、系统硬边界（不可退让底线）

1. **Linux 唯一运行环境**：
   - 凡具备 Linux 运行条件（原生 Linux、WSL、Linux 容器或 `dev-scaffold/`），构建、运行、测试与调试一律仅在 Linux 中执行，严禁在 Windows 或 macOS 宿主机直接跑项目进程。
2. **后端三模块单向依赖与单叶自治**：
   - `backend/kernel`（纯标准库）← `backend/contracts`（仅标准库 + `kernel`）← `backend`（组合 `system`、`platform`、`domains`、`integrations`、`assemble` 与 `catalog/*`），零反向依赖。
   - 扩展叶之间不直接 `import` 彼此包（含测试）；跨叶协作由消费方就地声明最小窄接口，经 `extcatalog generate` 静态绑定；不使用 `init()` 自注册、可变全局单例或 `context.WithValue` 偷传依赖；停机严格遵循**先停新准入 → 等在途排空 → 逆序释放资源**。
3. **零配置启动、引擎无关持久层与禁跨叶共享事务**：
   - 业务与平台层零数据库/中间件驱动依赖；空环境变量默认在 `DATA_DIR` 下以 4 份隔离 SQLite（`control.db`、`data.db`、`jobs.db`、`audit.db`）跑通全站，支持控制台在线热切换与跨引擎迁移（`CLUSTER_MODE=stateless_ha` 拒绝本地嵌入式绑定）；跨叶协同走单叶本地事务 + 发件箱或幂等补偿。
4. **多工作区契约边界与三端独立演进**：
   - `backend/.cache/final-openapi.yaml`（由 `extcatalog openapi -profile serverfull` 导出）是前后端唯一接口结构真源；`console/`（专职管理控制台）与未来客户端均基于该机器契约自动派生强类型传输层，严禁手抄后端 DTO；`dev-scaffold/` 专职本地热重启容器联调，与生产镜像隔离。
   - **三端独立推进**：`backend/docs/plans/*-features-*.md` 按后端、管理控制台（`console`）与用户客户端（`frontend`，当前仅存个人备忘、尚未立项选栈或建骨架）分卷，单次仅实施被勾选端；用户端未完成正式底座立项前既不野拼散乱页面，也不提前锁死框架与视觉形态。

## 二、全局争用点与五层正交认知体系

- **并发争用热点**：`backend/{kernel,contracts,go.mod}`、`backend/extensions/{assemble,catalog}`、`backend/docs/specs/surface-lock.json`、`console/{ui,sdk,platform}`。多会话并发写冲突时加载 `dokidoki-task-triage`；生成文件冲突一律丢弃冲突块重跑生成器。
- **五层正交按需加载的 `.agents/skills/` 体系**（L0–L3 与女娲母机均保持 100% 跨仓库零路径死绑）：
  - **`L0` 顶层元认知总脑（`autonomous-thinking-and-breakthrough`）**：意图四象限重绘、迷雾变速箱、场域×频次×规模定标、跨源骨架/光学/触觉三层拆解重熔、尖刀与首日活接缝、排障三击熔断与取神弃壳；
  - **`L1` 跨栈第一性原理底座**：`architect-design-mindset`、`frontend-design-mindset`、`api-contract-and-usage-design`、`context-ripple-and-sync`、`direct-technical-writing`、`repo-facade-design`；
  - **`L2` 纯血领域大师团（`master-*`）**：按场域与已选定技术栈精准唤醒——视觉双主驾（效率工具减法 `design-karri-jobs` × 社区视觉世界/光学材质/微庆典 `design-world-and-delight`）、可打断物理 `craft-rauno-emil`、跨框架同构与跨端宿主接缝 `web-roe-harris`、框架专属 `vue-evan-you` / `react-abramov-vercel`、单体契约 `monolith-dhh-linsley`、Go/系统/数据账本/流媒体/社区灵魂/冷启动；
  - **`L3` 全周期上线通关团（`lifecycle-*`）与女娲蒸馏母机（`meta-skill-distiller`）**：覆盖立项削枝、真机破坏性 QA、黑产与钱包安检、容量成本精算、公网部署防串号、SRE 五分钟止血、公测门面合规及双盲 A/B 扩招验真；
  - **`L4` 本仓专属工作流适配器（`dokidoki-*`）**：承载当前仓库专属工具链（`extcatalog`、`taskcoord`、`surfacecheck`、`doccheck`）与三端勾选流转规范。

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

### 管理控制台与开发脚手架

| 工作区 | 适用变更面 | Linux 命令 |
|---|---|---|
| **`console/`** | OpenAPI 派生类型同步与漂移检查 | `pnpm run sync:openapi` / `pnpm run sync:openapi:check` |
| **`console/`** | 架构守卫、类型、单测、全量门禁与浏览器端到端 | `pnpm run arch:check`、`pnpm run typecheck`、`pnpm run test:unit`、`pnpm run verify`、`pnpm run test:e2e` |
| **`dev-scaffold/`** | 容器拓扑校验与全栈热重启联调 | `docker compose --profile full config --quiet`、`docker compose up --watch` |
