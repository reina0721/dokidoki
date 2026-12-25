---
name: dokidoki-product-intent-and-delivery
description: >-
  Use on feature discussions, backlog checkbox selection, or multi-workspace delivery
  planning in dokidoki to route three-end decoupled feature checklists (backend,
  console, frontend), keep workspace stacks decoupled, and close verification cleanly.
---

# DokiDoki 三端独立勾选与交付收口工作流

本工作流定义 `dokidoki` 仓库内产品需求对接与三端功能清单流转规范。通用意图求真与边界推演遵循 [autonomous-thinking-and-breakthrough](../autonomous-thinking-and-breakthrough/SKILL.md)，不在此重复通用元认知规则。

## 1. 工程主权闭环与产品分水岭沟通

1. **内部工程细节一步办妥**：对文档归档、目录索引同步、模块边界切分、窄接口设计与过时守卫清理等工程职责范围内的事务直接完整闭环，不将“改不改索引”或“放哪个内部子目录”拆成选择题推回给用户。
2. **仅在外部产品分水岭使用平实语言确认**：只有当不同方案会导致最终用户体验或社区/商业规则出现实质差异时，才提供带明确推荐理由的直观方案对比请用户拍板，沟通中不堆砌内部私有文件名、工具标志位或契约锁术语。

## 2. 三端分卷清单与单端独立交付

仓库功能清单按三个独立子工程分卷维护，互不混排捆绑：
- **后端服务（`backend/`）**：[已实现清单](../../../backend/docs/plans/backend-features-implemented.md) ↔ [待建勾选池](../../../backend/docs/plans/backend-features-unimplemented.md)
- **社区用户客户端（`frontend/`）**：[待建勾选池](../../../backend/docs/plans/web-features-unimplemented.md)
- **管理控制台（`console/`）**：[已实现清单](../../../backend/docs/plans/console-features-implemented.md) ↔ [待建勾选池](../../../backend/docs/plans/console-features-unimplemented.md)

流转规程：
1. **待建池单端勾选 vs 全局体验与完整度闭环**：
   - 当用户仅在某一端待建池单独勾选 `[x]` 特定条目时，按该工作区范围实施（如勾选纯后端底层项仅实现 `backend/` 并导出 OpenAPI 3.1 契约）；
   - 当开展**产品完整度审查、管理台/工作流可用性走查或跨端能力补齐**时，不拿“存量 OpenAPI 暂时没有该接口”当借口交付残缺体验或裸接口填空表单——凡真实管理与业务闭环缺失核心端点（如后台创建账号、会话治理、索引状态可观测与检索重刷等），直接在 `backend/` 对应扩展叶补齐干净契约 → 重新导出 `final-openapi.yaml` 与表面锁 → 同步客户端 `sdk` 并落地完整交互闭环。
2. **收官同步迁档**：功能开发并通过验证门禁后，在同一收官周期内将已完成项从待建池移出（新增能力同步记入已实现清单对应章节并校准顶部统计表），保持待建池零残留 `[x]`。

## 3. 底座前置与多工作区独立选型边界

1. **后端缺底层能力时先补底座接缝**：
   - 若待实现业务缺少底层共享原语、跨叶窄接口或异步执行器支撑，不在业务叶内部硬塞越界特判；联动 [dokidoki-seam-refactor](../dokidoki-seam-refactor/SKILL.md) 先完成底层契约或平台原语升级，再落地业务扩展叶。
2. **各客户端工作区技术栈与设计体系彼此独立**：
   - `console/` 与 `frontend/` 仅共享 `backend/.cache/final-openapi.yaml` 机器接口契约，`console/` 内部选定的视图框架、目录分层、BFF 提权桥接与工作台外观矩阵不作为 `frontend/` 的预设约束；
   - 对尚未建立正式工程骨架的工作区（如当前仅含 `MEMO.md` 的 `frontend/`），在未完成该工作区底座架构立项与设计系统定案前，不跳过底座直接拼装零散业务页面。

## 4. 无遗留收口检查

每次交付结束前在 Linux 环境下完成全链路收尾：代码与回归测试通过 → 代码生成与表面锁同步（若触碰公开契约） → 待建池迁档与计数核准 → 关联文档与 `doccheck` 零告警，直接输出干净可验证的结果。
