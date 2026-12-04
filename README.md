# DokiDoki

面向现代视频与互动社区的全栈工程仓库。仓库按独立子工程划分职责边界，配套客户端与管理控制台基于统一现代 `/api/v1` 与去中心化多语言契约构建。

## 子工程目录

| 子工程 | 目录 | 状态与职责说明 |
|---|---|---|
| **后端服务与任务矩阵** | [`backend/`](backend/README.md) | 基于三 Go 模块微内核（`kernel` / `contracts` / `backend`）、四象限自治扩展与五个可交付进程构建的后端服务。 |
| **持续集成门禁** | [`.github/workflows/`](.github/workflows/backend.yml) | 执行三模块验证、竞态检测、文档完整性与落位守卫（`doccheck`）及双架构供应链审计。 |

> `web/`（新一代社区前端）与 `console/`（新一代管理控制台）将在顶层并列演进，直接消费后端各业务扩展自持的 OpenAPI 3.1 契约。

## 后端快速入口

- **5 分钟启动与常用命令**：[`backend/README.md`](backend/README.md)
- **后端文档中心（总索引与治理规范）**：[`backend/docs/README.md`](backend/docs/README.md)
  - **实操指南**：[研发与分层测试](backend/docs/guides/development-and-testing.md) · [五进程运维与发布审计](backend/docs/guides/operations-and-release.md)
  - **契约说明**：[现代 HTTP 与认证权限](backend/docs/specs/http-and-auth.md) · [去中心化 i18n 与表达](backend/docs/specs/i18n-and-expression.md) · [20 业务域目录](backend/docs/specs/domain-catalog.md) · [运行配置字典](backend/docs/specs/configuration.md)
  - **系统架构**：[模块与四象限全景](backend/docs/architecture/overview.md) · [微内核与生命周期](backend/docs/architecture/kernel-and-lifecycle.md) · [单叶自治与绑定协议](backend/docs/architecture/extension-autonomy.md) · [数据与外部集成边界](backend/docs/architecture/data-and-integrations.md)
  - **演进计划**：[现代 API 收官看板](backend/docs/plans/active-modernization.md) · [高可玩性编号与社区玩法蓝图](backend/docs/plans/playful-ids-and-community.md)
  - **架构变更**：[六阶段架构演进史与 ADR](backend/docs/changelog/architecture-evolution.md) · [历史包袱清退对照台账](backend/docs/changelog/legacy-retirement-ledger.md)
