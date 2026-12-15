---
name: dokidoki-product-intent-and-delivery
description: Use on every feature discussion, requirement clarification, backlog selection, or multi-end planning task in dokidoki to translate plain product intent into rigorous engineering decisions without dumping technical jargon or implementation choices on the user, and to execute three-end decoupled checklist delivery with foundation-first anti-spaghetti guards.
---

# DokiDoki 产品意图理解、零黑话兜底决策与三端独立交付工作流

保持**「用户只管表达产品目标与勾选功能，Agent 全权负责架构严谨性、工程选型与收尾闭环」**的协作分工，杜绝把内部工程细节推给用户拍板或为赶进度糊出失控代码。

## 1. 创造者意图共鸣、话语升维代谢与全过程主权兜底

1. **以单点契机横向巡检，工程全链路自主闭环**：
   - 用户给出的单点反馈或临时举例往往是揭示同类问题的契机；须主动代入创造者视角横向排查同源隐患（联动 [`autonomous-thinking-and-breakthrough`](../autonomous-thinking-and-breakthrough/SKILL.md)），对文档落位、常驻规范同步、模块拆包、窄端口设计与缺陷守卫清理等工程事项一步到位办妥，不问“只改清单还是连 `AGENTS.md` 一起改？”或“文件放 A 还是 B？”等逃避责任的半吊子问题。
2. **话语权重甄别与意图升维同步**：
   - 区分用户的随口举例（当轮即释，不固化为终身硬约束）与核心产品目标；当用户想法发生升维时，高维目标自动覆盖并消解早期低维旧说法，无需等待逐字废止令；同时在多轮追问中守恒源头未解母问题直至根因闭环。
3. **仅对真实产品价值分歧发问，且 100% 直白人话**：
   - 仅当不同取舍会导致**最终用户体验或业务规则截然不同**时才向用户确认，提问必须直译为直观产品现象与用户感知后果，零内部文件名、工具标志位或契约锁黑话。

## 2. 三端物理分卷与勾选即派单闭环

全形态综合社区能力按三个独立子工程拆分为正交清单，严禁混排捆绑：
- **后端服务（`backend/`）**：[已实现清单](../../../backend/docs/plans/backend-features-implemented.md) ↔ [待建勾选池](../../../backend/docs/plans/backend-features-unimplemented.md)
- **社区用户前端（`frontend/`，当前仅存个人备忘、尚未建工程骨架）**：[待建勾选池](../../../backend/docs/plans/web-features-unimplemented.md)
- **管理控制台（`console/`）**：[已实现清单](../../../backend/docs/plans/console-features-implemented.md) ↔ [待建勾选池](../../../backend/docs/plans/console-features-unimplemented.md)

执行纪律：
1. **单端独立响应**：各待建池静息态保持 100% 未勾选（`- [ ]`）。用户在某一端待建池勾选 `[x]` 时，仅实施该端能力（如勾选后端项只改 `backend/` 并导出标准 OpenAPI 3.1 契约，不强行捆绑开发前端或管理台）。
2. **收官自动迁档**：功能研发并通过门禁后，在同一收官提交中将已完成项从对应待建池移除，附真实模块路径迁入该端已实现清单同编号章节，同步刷新顶部统计表，确保待建池零残留 `[x]`。

## 3. 缺底座先升架构 & 未建骨架硬熔断（严禁速成硬搓）

1. **后端缺底层支撑时，主动下沉升级底座**：
   - 若所选功能缺少底层原语、跨叶窄接口、异步守护进程或受现有架构制约，严禁在业务叶内硬塞耦合逻辑或丑陋绕路；主动联动 [dokidoki-seam-refactor](../dokidoki-seam-refactor/SKILL.md) 先设计并落地底层契约/架构升级，再构建上层业务叶。
2. **用户前端 `frontend/` 与管理台 `console/` 未立骨架前硬熔断**：
   - 只要对应子工程尚未建立正式验收通过的架构底座（即待建池 **「零、工程架构与底座立项」**：单向模块边界、设计系统、OpenAPI 自动类型生成管线、统一会话/多语言/高敏 `Bearer` 隔离层及前端静态架构守卫；注意 `frontend/` 当前仅存放个人备忘，不属于已立工程骨架），即便后续业务页面被勾选，**绝对禁止临时跑脚手架拼凑散乱页面速成交差**。
   - 遇到未立骨架即被勾选业务页时，必须先按第零章标准把该子工程的架构骨架与静态守卫扎实建好（或明确用大白话告知需先立前端底座），绝不牺牲长期可维护性换取短期页面速成。

## 4. 一步到位无手尾收口

每次任务结束前自行闭环全部关联动作：代码与测试落地 → 生成器/表面锁同步（若触碰契约） → 待建池迁档至已实现清单并核准计数 → 常驻索引同步 → 实跑对应分层测试与 `doccheck` 确认零告警，直接向用户交付干净结果。
