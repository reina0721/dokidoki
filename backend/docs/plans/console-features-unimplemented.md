# 管理控制台（`console`）· 待建功能勾选池

[← 文档中心](../README.md) · [⇄ 管理台已实现清单](console-features-implemented.md) · [后端待建勾选池](backend-features-unimplemented.md) · [用户前端待建池](web-features-unimplemented.md)

管理控制台工程底座与覆盖全部 235 个存量后端 `/api/v1/admin/*` 接口的 7 个业务域已落地于 [`frontend/`](../../../frontend/README.md)（详见 [管理台已实现清单](console-features-implemented.md)）。本文件仅保留当前仍受限于后端尚未提供对应 HTTP 契约的 4 项远期控制台扩展能力；待对应后端端点落地后即可直接按域增量接入。

---

## 控制台待建能力统计

| 序号 | 管理台能力域 | 待建条目 `[ ]` | 依赖后端前置项 |
|---:|---|---:|---|
| 一 | 内容审核与多模态安全审单工作台 | 1 | [后端待建 §15.1](backend-features-unimplemented.md) AI 多模态初审策略端点 |
| 三 | 社区结构与条目库管理 | 1 | [后端待建 §3.7](backend-features-unimplemented.md) 番剧/游戏/书籍标准条目库 CRUD 端点 |
| 四 | 商业化外部清结算与财税对账 | 1 | [后端待建 §14.4](backend-features-unimplemented.md) 外部三方支付网关与税务发票端点 |
| 五 | CLI 运维队列 HTTP 可视化视图 | 1 | `cmd/video-index-ops` 与 `cmd/mail-delivery-ops` HTTP 管理端点化（当前管理台提供只读 CLI 操作指引） |
| **合计** | **4 项后端依赖待建扩展** | **4** | **底座与存量 235 接口已全部落地** |

---

## 一、内容审核与多模态安全审单工作台

- [ ] **AI 多模态内容安全阈值配置与误杀样本回流标注视图**（待后端补齐多模态初审模型策略与反馈标注 API 后接入 `frontend/layers/domains/moderation`）

---

## 三、社区结构与条目库管理

- [ ] **番剧影视、游戏与书籍标准条目库维护后台**（待后端补齐条目库管理 CRUD API 后接入 `frontend/layers/domains/community`；社区入站转正答题与成长进阶题库编辑器已落地并归档）

---

## 四、商业化外部清结算与财税对账

- [ ] **第三方外部支付网关对账、打款批次审批与税务发票管理**（待后端补齐外部支付渠道与财税发票 API 后接入 `frontend/layers/domains/commerce`；退款争议、High-Sec 钱包调账与创作者激励结算运行已落地并归档）

---

## 五、CLI 运维队列 HTTP 可视化视图

- [ ] **视频索引积压与验证邮件投递未决收据 HTTP 化交互视图**（当前 `video-index-ops` 与 `mail-delivery-ops` 仅提供 CLI 运维入口，管理台已在 `frontend/layers/domains/site` 提供只读运维指引卡片；待后端暴露 HTTP 管理接口后升级为交互式重放视图）

---

[← 文档中心](../README.md) · [⇄ 管理台已实现清单](console-features-implemented.md) · [后端待建勾选池](backend-features-unimplemented.md) · [用户前端待建池](web-features-unimplemented.md)
