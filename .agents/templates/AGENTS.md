# AGENTS.md — DokiDoki Engineering Constitution

本文件是检出目录本地生效的 Agent 常驻宪章（由 `.agents/templates/AGENTS.md` 派生，根目录 `/AGENTS.md` 被 `.gitignore` 忽略）。前端工作区细则见 `frontend/AGENTS.md`；详细操作流按需加载 `.agents/skills/<skill-name>/SKILL.md`，切勿将长篇流程复述进本文件。

## 一、架构与模块硬红线

1. **三模块单向依赖（零反向边）**：
   - `backend/kernel`：仅依赖 Go 标准库（严禁引入 `net/http`、驱动或产品 DTO）。
   - `backend/contracts`：仅依赖 Go 标准库与 `kernel` 公开原语。
   - `backend`：组合四象限扩展（`system`、`platform`、`domains`、`integrations`）、`extensions/assemble` 与静态发行选集（`extensions/catalog/*`）。
2. **单叶自治与物理可删性**：
   - 任何扩展叶禁止直接 `import` 其他叶的根包、`api/` 或 `internal/`（含测试代码）；跨叶协作统一由消费叶声明本地窄接口，交由选集 `catalog_gen.go` 在编译期静态适配。
   - 严禁包级 `init()` 注册业务、严禁包级可变单例/全局缓存、严禁业务代码调用 `context.WithValue` / `Context.Value`。
   - `extension.go` 薄入口仅做声明与构造委派，严禁在注册期执行 I/O、解析配置或启动后台协程。
   - 宿主与扩展停机遵循 **先关新准入（Stop Admission）→ 等在途消费方排空结清 → 逆序释放底层资源（Dispose to Quiescence）**。
3. **零配置启动、引擎无关持久层与跨叶禁共享事务**：
   - `backend/contracts/infra/{storage,datastore,eventbus}`、`extensions/system/{storage,datastore,eventbus,jobs,auditstore}` 与全部 `domains/*` / `platform/*` 保持 100% 引擎无关（零数据库与中间件 SDK 依赖）；SQLite、PostgreSQL 与 MongoDB 封装为三路对等驱动叶 `extensions/integrations/datastore_{sqlite,postgres,mongo}`，严禁恢复已退役的 `system/{database,docstore,sqlstore}` 或 `internal/{dbconn,docconn,sqlconn}`。
   - 空环境变量启动默认在 `DATA_DIR` 下以 4 份物理隔离 SQLite（`control.db`、`data.db`、`jobs.db`、`audit.db`）、本地文件与内存通道跑通全部业务与控制台，并支持首次运行管理员与存储引导初始化；仅 Tier-0 引导键（`bootstrap.*`）本地只读，其余存储与集成均支持控制台动态增删、探测、热切换与在线跨引擎迁移；`CLUSTER_MODE=stateless_ha` 强制拒绝任意 `embedded_local` 绑定。
   - 严禁跨业务域/跨扩展叶共享底层数据库事务（由 `datastore` 归属防火墙与 `tests/arch` 守卫双重拦截）；跨域协同统一走单叶本地事务 + 事务发件箱（`system/eventbus`）或幂等补偿 Saga。
4. **前端工作区、参考控制台与开发脚手架边界**：
   - `frontend/` 为 Nuxt 4 + Vue 3 微内核 Monorepo（`apps/console` 管理控制台、`packages/*` 底座、`layers/platform/*` 与 7 个纵向自治 `layers/domains/*`；远期承载 `apps/web`）；修改 `frontend/` 须同步遵守 `frontend/AGENTS.md` 中的包/层单向依赖、业务域关闭自动导入、UI 封装与无原生控件禁令、服务端状态分治及五语种对齐红线。
   - `console/` 为独立 React + Vite + Shadcn Admin 参考控制台，仅消费受管 OpenAPI 契约与既有组件边界，与 `frontend/` 互不耦合。
   - `dev-scaffold/` 为一端一容器跨平台本地开发脚手架（基于 Docker Compose Watch 与 `Air` 托管后端源码热重启及各端连接环境变量接线），与各端生产代码和生产镜像物理隔离；各端监听地址、端口与上游连接严禁硬编码。

## 二、四类全局汇聚争用点与工具收口纪律

多任务并发或子代理扇出期间，以下四类路径属于全局争用热点：
1. 共享契约与装配层：`backend/kernel/`、`backend/contracts/`、`backend/extensions/assemble/`、`frontend/packages/{kernel,contracts,ui}/`
2. 发行选集与生成绑定：`backend/extensions/catalog/*/profile.json`、`catalog_gen.go`、`frontend/packages/api-sdk/src/generated/`
3. 全局契约锁与底账：`backend/docs/specs/surface-lock.json`、`backend/tests/compat/*`、`backend/go.mod`、`frontend/pnpm-lock.yaml`
4. 本地工作区缓存：`backend/.cache/`（各 Worktree 独立持有各自的 `.cache/go.work`）

**铁律**：`catalog_gen.go` 永远只通过 `extcatalog generate` 产出，严禁手改；变更后端 OpenAPI 片段后须在 `backend/` 重导出 `.cache/final-openapi.yaml` 并同步 `frontend/`（`pnpm run sync:openapi`）与 `console/`（`pnpm sync:openapi`）派生类型；变基（rebase）遇到生成文件冲突时，一律丢弃冲突块并在新基线上重跑生成器。后端执行入口统一归口 `backend/Makefile` 与 `backend/tools/go`（纯 Go `tools/devgo` 驱动），前端与参考台归口各自 `package.json` scripts，全仓严禁散落野生脚本。

## 三、多任务隔离与分支历史规范

- **多任务并发隔离与主工作区直达**：单会话在无并发冲突（`taskcoord list` 无重叠 `in_progress` 任务）时直接在当前工作区落地并保留既有未提交改动，严禁盲目另开旁路 Worktree 丢弃在途上下文；多窗口并发或需独立分支堆叠时，在 `backend/` 运行 `./tools/go --fast run ./tools/taskcoord check` 并通过 `taskcoord worktree create` 建立 `.agents/worktrees/<task-id>`。
- **线性变基与租约保护**：新检出默认启用 `git config rerere.enabled true`。独立与堆叠分支均采用 `git rebase` 刷新（检查每一处 `rerere` 复用的冲突解决后再暂存）；改写远端历史必须使用 `--force-with-lease`，严禁裸 `--force`。
- **搬运与改语义分刀**：目录迁移或拆包提交必须保持可观测行为、错误码与副作用顺序全等；途中发现的存量缺陷另开独立提交修复。
- **守卫必过负向对照**：新增任何 `tests/arch` 守卫、`doccheck` 规则或回归测试，必须先在未修复代码或故意构造的违规样本上观察到预期报错，再恢复变绿。

## 四、产品意图兜底、直陈语感与三端演进纪律

- **目标驱动闭环与存量批判重塑**：用户只决策产品目标与功能取舍；Agent 必须自主完成真源查证、腐化存量/双轨妥协推倒重塑、守卫与测试同步及实跑终验全闭环（有成熟开源上游包直接复用，禁造残缺轮子、禁贴未实装参考链接、禁包扭曲适配胶水、**禁把执行过程或内部技术细节反抛给用户**）。
- **人机文档语态物理分离**：面向人类读者的各级 `README.md`、`backend/docs/` 与 `frontend/docs/` 严格保持纯名词标题、零自我解说旁白、零宣传虚词与零训话腔；内部刚性口令仅限 `.agents/` 与 `AGENTS.md` 使用。
- **变更涟漪与就近契约同步**：任何微调、新增/下线扩展或底座重构均须沿依赖图同步受牵连的机器契约、扩展叶颗粒化说明书、前端 OpenAPI SDK 与拓扑目录，通过全部 `SyncFacet`、`surface-check` 与 `doccheck` 门禁。
- **三端独立勾选与防速成硬熔断**：功能清单按 `backend` / `web` / `console` 物理分卷于 `backend/docs/plans/*-features-*.md`，单次只推进被勾选端；管理台（`frontend/apps/console`）架构骨架与静态守卫已立项落地，社区前台（`frontend/apps/web`）在未完成正式宿主架构与静态守卫立项前，**绝对禁止临时跑脚手架拼凑速成页面**。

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

遇到对应任务时，先按路径加载对应 `SKILL.md`，不要凭记忆猜测步骤：

| 场景 | 必读 Skill |
|---|---|
| 架构承载力判定、强制升维、全栈一致性审查、边界切分与防降格交付 | `.agents/skills/architect-design-mindset/SKILL.md` |
| 前端与客户端视觉构图、设计令牌锚定、物理动效、全状态叙事与无障碍审美自审 | `.agents/skills/frontend-design-mindset/SKILL.md` |
| 任意代码微调、模块增删或架构重构的五环上下文涟漪追踪与可插拔探针同步 | `.agents/skills/context-ripple-and-sync/SKILL.md` |
| 对外接口机器契约完备性与颗粒化调用说明书、多步编排及真实反面错误示范设计 | `.agents/skills/api-contract-and-usage-design/SKILL.md` |
| 编写或修改任何面向人类的 `.md` 文档（纯名词标题、去旁白、去虚词与训话腔） | `.agents/skills/direct-technical-writing/SKILL.md` |
| 设计或修改根 `README.md`、子工程 `README.md` 或调整顶层物理目录布局 | `.agents/skills/repo-facade-design/SKILL.md` |
| 新增/修改 `Makefile`、`backend/tools/*`、`cmd/*` 或同步全仓 CLI 命令存活 | `.agents/skills/dokidoki-tooling-governance/SKILL.md` |
| 需求澄清、按三端待建池勾选推进功能、缺底座升级与零黑话沟通 | `.agents/skills/dokidoki-product-intent-and-delivery/SKILL.md` |
| 启动多任务、创建 Worktree、判定并行还是堆叠分支 | `.agents/skills/dokidoki-task-triage/SKILL.md` |
| 重构 `kernel`/`contracts`/平台底座、拆包迁移、双线重构 | `.agents/skills/dokidoki-seam-refactor/SKILL.md` |
| 新增或修改 `domains/*` / `integrations/*` 扩展叶 | `.agents/skills/dokidoki-leaf-extension/SKILL.md` |
| 单主控横切多叶扇出 Subagent，或跑长批次 `Ralph` 迭代 | `.agents/skills/dokidoki-domain-fanout/SKILL.md` |
| 提交/推送前按 diff 选择最小充分验证命令 | `.agents/skills/dokidoki-scoped-gates/SKILL.md` |
| 堆叠分支级联变基、解生成冲突、回复评审与写 PR 描述 | `.agents/skills/dokidoki-stacked-integration/SKILL.md` |
| 审查生命周期排空序、并发安全、结构化错误与负向对照 | `.agents/skills/dokidoki-arch-lifecycle-review/SKILL.md` |
| 编写高可靠并发测试、排查 CI/存储/端口/文件锁抖动 | `.agents/skills/dokidoki-test-reliability/SKILL.md` |
| 变更 `store:` 持久化模型/OpenAPI/配置表面、写升级指南、提案转正与 ADR | `.agents/skills/dokidoki-contract-and-adr/SKILL.md` |
| 清理源码注释 AI 会话思维链残留、实跑核验参数与控制字数预算 | `.agents/skills/dokidoki-prose-and-cot-hygiene/SKILL.md` |
| 基于测量卡做性能优化，或为漏检系统性缺陷写复盘转守卫 | `.agents/skills/dokidoki-perf-and-postmortem/SKILL.md` |
