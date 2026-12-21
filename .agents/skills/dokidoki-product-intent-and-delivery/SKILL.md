---
name: dokidoki-product-intent-and-delivery
description: >-
  Use on feature discussions, backlog checkbox selection, or multi-workspace delivery
  planning in dokidoki to route three-end decoupled feature checklists (backend, console,
  frontend), preserve fog-of-war before frontend foundation lock-in, and close verification without loose ends.
---

# DokiDoki 三端独立勾选交付与未立项战场防早产工作流

保持**「创造者只管表达产品目标与勾选功能，Agent 全权兜底架构严谨性、技术拍板与收尾闭环」**的协作分工。顶层意图四象限重绘、迷雾守恒、双向求真与过时家规破壁统一遵循 [`autonomous-thinking-and-breakthrough`](../autonomous-thinking-and-breakthrough/SKILL.md)，不在本文件重复抄写通用元认知规则。

## 1. 零黑话沟通与工程主权全兜底

1. **工程事项一步到位闭环**：对文档落位、常驻索引同步、模块拆包、窄端口设计与缺陷守卫清理等工程本职工作直接办妥，严禁反问“只改清单还是连 `AGENTS.md` 一起改？”或“文件放目录 A 还是目录 B？”等推卸责任的内部选择题。
2. **仅在真实产品分水岭用大白话确认**：只有当不同走向会导致**最终用户体验或商业/社区规则截然不同**时，才端出带推荐主见的直观产品现象对比请用户拍板，全程零内部文件名、工具标志位或契约锁黑话。

## 2. 三端物理分卷与勾选即派单闭环

全形态综合社区能力按三个独立子工程拆分为正交清单，严禁混排捆绑：
- **后端服务（`backend/`）**：[已实现清单](../../../backend/docs/plans/backend-features-implemented.md) ↔ [待建勾选池](../../../backend/docs/plans/backend-features-unimplemented.md)
- **社区用户前端（`frontend/`，当前仅存探索备忘、尚未立项建工程骨架）**：[待建勾选池](../../../backend/docs/plans/web-features-unimplemented.md)
- **管理控制台（`console/`）**：[已实现清单](../../../backend/docs/plans/console-features-implemented.md) ↔ [待建勾选池](../../../backend/docs/plans/console-features-unimplemented.md)

执行纪律：
1. **单端独立响应**：各待建池静息态保持 100% 未勾选（`- [ ]`）。用户在某一端待建池勾选 `[x]` 时，仅实施该端能力（如勾选后端项只改 `backend/` 并导出标准 OpenAPI 3.1 契约，不强行捆绑开发前端或管理台）。
2. **收官自动迁档**：功能研发并通过门禁后，在同一收官提交中将已完成项从对应待建池移除，附真实模块路径迁入该端已实现清单同编号章节，同步刷新顶部统计表，确保待建池零残留 `[x]`。

## 3. 缺底座先升架构 & 未立项端「既禁野拼速成，亦禁照搬后台锁栈」

1. **后端缺底层支撑时，主动下沉升级底座**：
   - 若所选功能缺少底层原语、跨叶窄接口、异步守护进程或受既有结构制约，严禁在业务叶内硬塞耦合特判；主动联动 [dokidoki-seam-refactor](../dokidoki-seam-refactor/SKILL.md) 先落地底层契约/底座升级，再构建上层业务叶。
2. **用户客户端 `frontend/` 的迷雾保护与未立骨架熔断**：
   - **严禁早产锁死架构**：在 `frontend/` 正式启动底座立项专案并拍板定案前，**严禁将 `console/` 管理后台特有的技术栈选型、目录分层、B2B 高敏 `Bearer` 提权通道或直角/扁平/水波纹外观家规预设为 `frontend/` 的既定模板**——用户端的视图技术栈（React / Vue 等）、混合渲染策略、光学视觉世界与跨宿主（Web / 桌面 / 移动）能力接缝留待立项专案按第一性原理独立裁决。
   - **严禁无底座野拼散乱页面**：只要 `frontend/` 尚未完成正式架构底座立项与验收（注意当前 `frontend/` 内仅存个人备忘，不属于已立工程骨架），即便待建池后续业务页面被勾选，也**绝对禁止临时跑脚手架拼凑散乱业务页面速成交差**；必须先按立项标准建好该端经确认的契约派生管线、视觉/交互底座与极简边界守卫（或用大白话提示先完成用户端底座立项）。

## 4. 一步到位无手尾收口

每次任务结束前自行闭环全部关联动作：代码与测试落地 → 生成器/表面锁同步（若触碰契约） → 待建池迁档至已实现清单并核准计数 → 常驻索引同步 → 在 Linux 环境下实跑对应分层测试与 `doccheck` 确认零告警，直接交付干净结果。
