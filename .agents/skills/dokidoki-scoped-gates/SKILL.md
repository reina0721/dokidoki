---
name: dokidoki-scoped-gates
description: Use before committing, pushing, rebasing, or claiming verification passes on a dokidoki branch, and immediately after cascading stack syncs, to select the smallest sufficient tests and static checks for the actual diff without reflexively running the full core and cold-build suite.
---

# DokiDoki 增量精准门禁工作流

对标 `deepseek-harness` 的 `dsh-pre-push-checks`：每次提交或推送前仅运行与本次变更面精确匹配的最小充分证据，既杜绝漏检，也避免改一行局部代码就盲跑全套重型冷构建门禁。

## 1. 计算已验证基准线上的精确变更面

在 `backend/` 下指定真实上游基准分支或 commit，生成静态 SPI 影响面计划：

```sh
git status --short --branch
./tools/go --fast run ./tools/testgate -tier=auto -plan-only -git-base <verified-base-ref>
```

命令输出的 `ImpactPlan` JSON 会精确给出（配合 [context-ripple-and-sync](../context-ripple-and-sync/SKILL.md) 核查关联上下文）：
- `class`：`none` | `class-1`（纯叶子自治）| `class-2`（跨叶被动插槽或多发行）| `class-3`（向其他叶提供能力）| `base-l3`（触碰微内核/共享契约/平台底座）
- `changedLeaves` 与反向传播算出的传递消费叶 `downstreamLeaves`
- `affectedProfiles`、`needOpenAPICheck` 与最小测试包集合 `unitTestPkgs`
- `contextRipples`：由依赖图投射出的受牵连机器契约、扩展就近说明书、全局目录索引与底座规范目标

## 2. 按耦合等级选择必跑门禁

| 变更面 / `ImpactClass` | 必跑最小验证命令（在 `backend/` 下） |
|---|---|
| **仅 `.md` 文档、Skill 或注释**（`none`） | `make doccheck` + `git diff --check` |
| **单叶内部改动**（`class-1`） | `make gate-auto`（自动跑受影响选集 `check`、OpenAPI 1:1 校验、`arch-static`、本叶单测与免库宿主装配契约） |
| **跨插槽 / 提供者叶改动**（`class-2` / `class-3`） | `make gate-auto`（零外部数据库、纯 Go SQLite 直测）；若改动涉及 PostgreSQL 或 MongoDB 驱动，按需运行 `make verify-postgres` 或 `make verify-mongo` |
| **改动契约 / 配置键 / `store:` 持久化字段** | 在上述基础上必跑 `make surface-check` |
| **触碰共享底座或收官合流**（`base-l3`） | 三模块 `make vet` + `make test-l1`；合入主干前在零外库环境下执行完整 `make verify`、`make race` 与 `make doccheck`（改动特定存储驱动时补跑对应适配器套） |
| **`console/` 管理控制台改动** | 轻量逻辑/样式改动跑 `pnpm run arch:check`、`pnpm run typecheck`、`pnpm run test:unit`；触碰 OpenAPI、分包或收官合流跑 `pnpm run verify` 与 `pnpm run test:e2e` |

## 3. 执行纪律与历史改写后的复验（Post-Sync Validation）

- **不重复空转**：同一代码状态下已通过的检查，不要因为紧接着要 `git commit` 或 `git push` 再手动重复跑第二遍。
- **级联变基后必复验**：在堆叠分支执行级联 `rebase`（或上游基线前移并合入）后，旧 commit OID 上的通过记录立即失效；必须对每一个被改写的分支重新运行 `testgate -tier=auto -git-base <new-parent-ref>`，全部变绿前严禁合入或声称就绪。
- **诚实汇报**：仅报告本次实际执行过的命令与真实输出计数；可选外部适配器环境缺失（如本机未启动 PostgreSQL、MongoDB 或无 C 编译器跑 `-race`）必须显式注明待对应环境或 CI 补验，严禁将未执行项表述为“已通过”。
