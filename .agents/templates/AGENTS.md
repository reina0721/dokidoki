# AGENTS.md — DokiDoki Engineering Constitution

本文件是检出目录本地生效的常驻工程宪章（由 `.agents/templates/AGENTS.md` 派生，根目录 `/AGENTS.md` 被 `.gitignore` 忽略）。前端工作区细则见 `frontend/AGENTS.md`；详细认知与操作流按需加载 `.agents/skills/<skill-name>/SKILL.md`。

## 零、主体思维、约束三阶分级与破壁总纲

成文规范旨在凝聚架构共识，而非把推理主体驯化为机械打钩器。非琐碎任务优先以 `.agents/skills/autonomous-thinking-and-breakthrough/SKILL.md` 为顶层心智透镜：
- **遵守目的而非盲从字面**：第一节为 **Tier 0 系统真不变量**（守其本质）；第二至五节与工作流 Skill 为 **Tier 1 带前提工程启发式**；存量封装、旧测试与局部正则为 **Tier 2 可推翻快照**。
- **反审与破壁修法权**：禁止把「在残缺或过度约束盒子里跑绿门禁」冒充「真正完成目标」。凡发现某条启发式、Skill、`tests/arch` 或 `doccheck` 限制了不该限制的自由度、制造扭曲适配胶水或保护落后设计，须直接突破并在同次变更中重构或清退该缺陷规则/守卫（触及产品承诺或不可逆单向门时直陈缺陷与破壁方案）。

## 一、系统核心不变量（Tier 0）

1. **三模块单向依赖（零反向边）**：
   - `backend/kernel`：仅依赖 Go 标准库（不引入 `net/http`、外部驱动或产品 DTO）。
   - `backend/contracts`：仅依赖 Go 标准库与 `kernel` 公开原语。
   - `backend`：组合四象限扩展（`system`、`platform`、`domains`、`integrations`）、`extensions/assemble` 与静态发行选集（`extensions/catalog/*`）。
2. **单叶自治、显式生命周期与物理可删性**：
   - 扩展叶之间不直接 `import` 彼此的根包、`api/` 或 `internal/`（含测试代码）；跨叶协作由消费叶声明本地窄接口，交由选集 `catalog_gen.go` 在编译期静态适配。
   - 不使用包级 `init()` 自注册业务、包级可变单例/全局缓存或 `context.WithValue` 隐式传参；`extension.go` 薄入口仅做声明与构造委派，不在注册期执行 I/O 或启动后台协程。
   - 宿主与扩展停机遵循 **先关新准入（Stop Admission）→ 等在途消费方排空结清 → 逆序释放底层资源（Dispose to Quiescence）**。
3. **零配置启动、引擎无关持久层与跨叶禁共享事务**：
   - `backend/contracts/infra/{storage,datastore,eventbus}`、`extensions/system/{storage,datastore,eventbus,jobs,auditstore}` 与全部 `domains/*` / `platform/*` 保持引擎无关（零数据库与中间件 SDK 依赖）；SQLite、PostgreSQL 与 MongoDB 封装为对等驱动叶 `extensions/integrations/datastore_{sqlite,postgres,mongo}`，不恢复已退役的 `system/{database,docstore,sqlstore}` 或 `internal/{dbconn,docconn,sqlconn}`。
   - 空环境变量启动默认在 `DATA_DIR` 下以 4 份物理隔离 SQLite（`control.db`、`data.db`、`jobs.db`、`audit.db`）、本地文件与内存通道跑通全部业务与控制台；仅 Tier-0 引导键（`bootstrap.*`）本地只读，其余存储与集成支持控制台动态增删、探测、热切换与在线跨引擎迁移；`CLUSTER_MODE=stateless_ha` 拒绝 `embedded_local` 绑定。
   - 不跨业务域/跨扩展叶共享底层数据库事务；跨域协同走单叶本地事务 + 事务发件箱（`system/eventbus`）或幂等补偿 Saga。
4. **前端工作区、参考控制台与开发脚手架职责边界**：
   - `frontend/` 为 Nuxt 4 + Vue 3 微内核 Monorepo（`apps/console` 管理控制台、`packages/*` 底座、`layers/platform/*` 与 7 个纵向自治 `layers/domains/*`；远期承载 `apps/web`），遵循 `frontend/AGENTS.md` 中的包/层单向拓扑、业务域自动导入隔离、UI 语义原语封装、状态分治与五语种完备不变量。
   - `console/` 为独立 React + Vite + Shadcn Admin 参考控制台，消费受管 OpenAPI 契约，与 `frontend/` 互不耦合。
   - `dev-scaffold/` 为一端一容器跨平台本地开发脚手架（基于 Docker Compose Watch 与 `Air` 托管热重启及连接环境变量接线），与生产镜像物理隔离且不硬编码监听地址或端口。

## 二、全局汇聚争用点与工具收口启发式（Tier 1）

多任务并发或子代理扇出期间，以下四类路径属于全局争用热点：
1. 共享契约与装配层：`backend/kernel/`、`backend/contracts/`、`backend/extensions/assemble/`、`frontend/packages/{kernel,contracts,ui}/`
2. 发行选集与生成绑定：`backend/extensions/catalog/*/profile.json`、`catalog_gen.go`、`frontend/packages/api-sdk/src/generated/`
3. 全局契约锁与底账：`backend/docs/specs/surface-lock.json`、`backend/tests/compat/*`、`backend/go.mod`、`frontend/pnpm-lock.yaml`
4. 本地工作区缓存：`backend/.cache/`（各 Worktree 独立持有各自的 `.cache/go.work`）

**生成与入口收口**：`catalog_gen.go` 统一经 `extcatalog generate` 产出；变更后端 OpenAPI 片段后在 `backend/` 重导出 `.cache/final-openapi.yaml` 并同步 `frontend/`（`pnpm run sync:openapi`）与 `console/`（`pnpm sync:openapi`）派生类型；变基遇到生成文件冲突时丢弃冲突块并在新基线上重跑生成器。后端命令归口 `backend/Makefile` 与 `backend/tools/go`（`tools/devgo` 驱动），前端与参考台归口各自 `package.json` scripts，不在仓库散落野生包装脚本。

## 三、多任务隔离与分支历史启发式（Tier 1）

- **按真实并发冲突决定工作区策略**：单会话在无并发写域冲突（`taskcoord list` 无重叠 `in_progress` 任务）时直接在当前活跃工作区落地并保留在途未提交上下文，不盲目另开旁路 Worktree；多会话并发占用重叠写域或需建立堆叠分支时，在 `backend/` 运行 `./tools/go --fast run ./tools/taskcoord check` 并通过 `taskcoord worktree create` 建立 `.agents/worktrees/<task-id>`。
- **线性变基与租约保护**：默认启用 `git config rerere.enabled true`，变基复用 `rerere` 解决方案后须逐处复核语义再暂存；改写远端历史使用 `--force-with-lease`，不使用裸 `--force`。
- **纯搬迁分刀与守卫极简验证**：纯目录迁移提交保持行为等价以便 `git bisect`（但功能重塑时不得借此保留腐化存量）；新增架构守卫仅锁跨模块不变量（禁止锁死模块内部私有文件名或粗糙词表），且须先在违规样本上观察到红灯报错再恢复变绿。

## 四、创造者主权、时空认知代谢与三端演进（Tier 1）

- **契机泛化与目标驱动闭环**：用户只决策产品目标、体验方向与业务价值取舍；用户的单点指出或举例应视作系统性探针，主动代入创造者视角横向扫清整类同源隐患，自主完成本体查证（成熟上游能力经真源核验后直接内聚复用，不造残缺轮子）、推倒重塑与实跑终验，不把推理与执行过程反抛给用户。
- **时空认知新陈代谢**：多轮追问中守恒未解源头母问题（直至根因核销），同时对随口举例即用即释；一旦用户思想升维，高维目标自动覆盖并消解早期低维旧锚点，不刻舟求剑。
- **人机语态分离与变更涟漪同步**：面向人类的各级 `README.md`、`backend/docs/` 与 `frontend/docs/` 保持纯名词标题、零自我解说与零空洞虚词；代码与契约变更沿依赖图同步受牵连的机器契约、颗粒化说明书、前端 SDK 与拓扑目录，通过 `SyncFacet`、`surface-check` 与 `doccheck` 校验。
- **三端独立勾选与架构先行**：功能清单按 `backend` / `web` / `console` 分卷于 `backend/docs/plans/*-features-*.md`，单次推进被勾选端；`frontend/apps/web` 在完成正式宿主架构与守卫立项前不临时拼凑速成页面。

## 五、分层验证命令

### 后端（在 `backend/` 下执行）

| 层级 | 适用变更面 | Linux 命令 |
|---|---|---|
| **工作区预热** | 新检出或切换工作树首次运行 | `make prepare` |
| **本地外置库** | 默认零 Docker 纯 SQLite 直测；按需启停 PostgreSQL 或 MongoDB 适配器容器 | `make dev-postgres-up` / `make dev-mongo-up`（停止对应 `-down`） |
| **L1 单叶秒级** | 单叶内部逻辑、DTO、词条或局部工具（零外部数据库） | `./tools/go --fast test -count=1 ./extensions/domains/<group>/<leaf>/...` |
| **L1 静态守卫** | 检查导入边界、薄入口、引擎无关性、测试卫生、i18n 与工具存活 | `make arch-static`（或 `make test-l1`） |
| **Auto 图增量** | 按 SPI 依赖图自动计算受影响闭包与契约测试 | `make gate-auto`（仅预览计划：`./tools/go --fast run ./tools/testgate -tier=auto -plan-only`） |
| **表面锁与文档** | 涉及路由、OpenAPI、配置键、`store:` 持久化字段或 `.md` 文档 | `make surface-check` 与 `make doccheck` |
| **核心终验与竞态** | 三模块零外库全量验收与竞态检测（纯 Go SQLite，零 Docker） | `make verify`、`make race`、`make verify-cold` |
| **外置适配器实测** | 修改 PostgreSQL 或 MongoDB 驱动及跨引擎迁移时按需运行 | `make verify-postgres` / `make verify-mongo` |

### 前端、参考台与开发脚手架（分别在 `frontend/`、`console/`、`dev-scaffold/` 下执行）

| 工作区 | 适用变更面 | 命令 |
|---|---|---|
| **`frontend/`** | OpenAPI 同步与漂移检查（变更后端契约后先执行 `./tools/go --fast run ./tools/extcatalog openapi -profile serverfull -out .cache/final-openapi.yaml`） | `pnpm run sync:openapi` / `pnpm run sync:openapi:check` |
| **`frontend/`** | 架构守卫、类型检查、单测、全量门禁与 Playwright 端到端 | `pnpm run arch:check`、`pnpm run typecheck`、`pnpm run test:unit`、`pnpm run verify`、`pnpm run test:e2e` |
| **`console/`** | 参考控制台 OpenAPI 校验、Lint、单测、构建与浏览器测试 | `pnpm check:openapi`、`pnpm lint`、`pnpm test`、`pnpm build`、`pnpm test:browser` |
| **`dev-scaffold/`** | 多容器拓扑语法校验与全栈热重启联调 | `docker compose --profile full config --quiet`、`docker compose up --watch` |

## 六、场景化 Skill 按需加载路由表

遇到对应任务时，按路径加载对应 `SKILL.md`：

| 场景 | 必读 Skill |
|---|---|
| 独立思考、创造者视角泛化、问题谱系与意图升维代谢、约束反审与破壁立法（顶层心智内核） | `.agents/skills/autonomous-thinking-and-breakthrough/SKILL.md` |
| 架构承载力判定、做减法负熵重构、全栈一致性、边界切分与守卫极简主义 | `.agents/skills/architect-design-mindset/SKILL.md` |
| 前端与客户端视觉构图、语义令牌锚定、统一触觉物理场、全状态叙事与无障碍审美 | `.agents/skills/frontend-design-mindset/SKILL.md` |
| 任意代码微调、模块增删或架构重构的五环上下文涟漪追踪与可插拔探针同步 | `.agents/skills/context-ripple-and-sync/SKILL.md` |
| 对外接口机器契约完备性与颗粒化调用说明书、多步编排及真实反面错误示范设计 | `.agents/skills/api-contract-and-usage-design/SKILL.md` |
| 编写或修改任何面向人类的 `.md` 文档（纯名词标题、去旁白、去虚词与训话腔） | `.agents/skills/direct-technical-writing/SKILL.md` |
| 设计或修改根 `README.md`、子工程 `README.md` 或调整顶层物理目录布局 | `.agents/skills/repo-facade-design/SKILL.md` |
| 新增/修改 `Makefile`、`backend/tools/*`、`cmd/*` 或同步全仓 CLI 命令存活 | `.agents/skills/dokidoki-tooling-governance/SKILL.md` |
| 创造者意图共鸣、话语升维同步、按三端待建池勾选推进功能与零黑话沟通 | `.agents/skills/dokidoki-product-intent-and-delivery/SKILL.md` |
| 判定并发写域冲突、按需分配 Worktree、选择并行还是堆叠分支 | `.agents/skills/dokidoki-task-triage/SKILL.md` |
| 重构 `kernel`/`contracts`/平台底座、拆包迁移、双线重构 | `.agents/skills/dokidoki-seam-refactor/SKILL.md` |
| 新增或修改 `domains/*` / `integrations/*` 扩展叶 | `.agents/skills/dokidoki-leaf-extension/SKILL.md` |
| 单主控横切多叶扇出 Subagent，或跑长批次 `Ralph` 迭代 | `.agents/skills/dokidoki-domain-fanout/SKILL.md` |
| 提交/推送前按 diff 选择最小充分验证命令 | `.agents/skills/dokidoki-scoped-gates/SKILL.md` |
| 堆叠分支级联变基、解生成冲突、回复评审与写 PR 描述 | `.agents/skills/dokidoki-stacked-integration/SKILL.md` |
| 审查生命周期排空序、并发安全、结构化错误与负向对照 | `.agents/skills/dokidoki-arch-lifecycle-review/SKILL.md` |
| 编写高可靠并发测试、排查 CI/存储/端口/文件锁抖动 | `.agents/skills/dokidoki-test-reliability/SKILL.md` |
| 变更 `store:` 持久化模型/OpenAPI/配置表面、写升级指南、提案转正与 ADR | `.agents/skills/dokidoki-contract-and-adr/SKILL.md` |
| 清理源码注释 AI 会话思维链残留、实跑核验参数与控制字数预算 | `.agents/skills/dokidoki-prose-and-cot-hygiene/SKILL.md` |
| 基于测量卡做性能优化，或按反过度约束标准沉淀系统性防线 | `.agents/skills/dokidoki-perf-and-postmortem/SKILL.md` |
