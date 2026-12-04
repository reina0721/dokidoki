# 现代 API 与全量 i18n 收官及全栈联调计划

[← 文档中心](../README.md) · [下一篇：高可玩性编号体系与社区玩法蓝图 →](playful-ids-and-community.md)

本看板跟踪后端现代 `/api/v1` 协议、去中心化全量 i18n 与单叶自治演进的放行收官工作，以及紧随其后的新 `web` / 新 `console` 客户端接入与全景预留能力准入边界。

---

## 一、后端现代化批次落盘核销状态（Batch 0 – Batch 7）

全部 8 个正交批次的源码改造已在当前工作树完成落盘：

| 批次 | 核心目标 | 关键落盘资产与守卫证据 | 状态 |
|---|---|---|---|
| **Batch 0** | L1 / L2 / L3 分层测试提速 | [`tools/go.ps1`](../../tools/go.ps1) `-Fast`、[`tools/testgate/main.go`](../../tools/testgate/main.go) `-tier`、[`Taskfile.yml`](../../Taskfile.yml) `test-l1` / `arch-static` | 已落盘 |
| **Batch 1** | 旧配置双读桥与旧厂商监控壳清退 | 移除 `extensions/internal/deployment/`、`alias.go`、`greeting`；中立化 [`labels.go`](../../extensions/system/observability/internal/metrics/labels.go) | 已落盘 |
| **Batch 2** | 现代信封、单 Cookie 与 BCP-47 底座 | [`contracts/transport`](../../contracts/transport/envelope.go)、[`contracts/expression/catalog.go`](../../contracts/expression/catalog.go)、[`site/secrets`](../../extensions/domains/site/secrets/extension.go) | 已落盘 |
| **Batch 3** | `identity` 6 叶全面现代化 | `accounts`（多设备会话 + Argon2id + [`allocator.go`](../../extensions/domains/identity/accounts/internal/identifier/allocator.go)）、`verification`、`profiles`、`rbac`、`invitations`、`avatars` | 已落盘 |
| **Batch 4** | `library` 与媒体资产 3 叶现代化 | `assets`（`assets.uses@1` 多提供者槽 + 强所有权）、`favorites`、`history` | 已落盘 |
| **Batch 5** | `community` 4 叶全面现代化 | `blocking`（3 条高内聚路由）、`relationships`、`feedgroups`、`feed`（零直连数据库纯编排） | 已落盘 |
| **Batch 6** | `video` 5 叶现代化与 `naturalkey` 退场 | `videos`（`videoUuid` 草稿态 + [`allocator.go`](../../extensions/domains/video/videos/internal/identifier/allocator.go) + [`shortcode.go`](../../extensions/domains/video/videos/internal/shortcode/shortcode.go)）、`tags`、`votes`、`comments`、`danmaku`；物理删除 `naturalkey` | 已落盘 |
| **Batch 7** | OpenAPI 拼装、契约套件与静态红线收官 | [`tools/extcatalog/openapi.go`](../../tools/extcatalog/openapi.go)、[`modern_api_guard_test.go`](../../tests/arch/modern_api_guard_test.go)、[`i18n_guard_test.go`](../../tests/arch/i18n_guard_test.go)、[`tests/compat/`](../../tests/compat) 现代套件 | 代码已落盘，待执行最终 L3 放行签收 |

---

## 二、待执行任务一：一次性 L3 全量放行门禁签收

在将本轮全部变更正式合入主干前，需在挂载专用可写 MongoDB 副本集与本机 `mongod` 的环境下完整通过以下四道 L3 终验门禁（零 skip、零豁免）：

1. **全量静态检查、六发行校验与物理删叶冷构建矩阵**：
   ```powershell
   .\tools\go.ps1 --task verify
   ```
   核验三模块 `vet`、6 份 `profile.json` 绑定一致性、[`tests/arch/`](../../tests/arch) 全部静态与冷构建删叶零残留测试，以及 [`tests/compat/`](../../tests/compat) 下 `api_envelope_test.go`、`auth_rbac_contract_test.go`、`i18n_negotiation_test.go`、`media_upload_contract_test.go`、`pagination_and_ids_test.go` 等全套契约用例。
2. **全量并发竞态检测**：
   ```powershell
   .\tools\go.ps1 --task race
   ```
3. **五进程双架构构建与供应链安全审计**：
   ```powershell
   .\tools\go.ps1 --task release-audit
   ```
4. **OpenAPI 3.1 完整契约导出与文档门禁核验**：
   ```powershell
   .\tools\go.ps1 run ./tools/extcatalog openapi -profile serverfull -out dist/openapi-serverfull.json
   .\tools\go.ps1 --task doccheck
   ```

> 当本轮 L3 放行正式提交归档后，按[文档维护契约](../README.md#二后端文档治理与维护契约防再次腐化铁律)将本节核销，仅保留下方待推进的新客户端联调与预留路线。

---

## 三、待推进任务二：新一代 `web` 与 `console` 契约对接清单

配套新 `web/`（用户社区前端）与新 `console/`（管理控制台）立项启动时，按以下标准动作与后端无缝对接：

1. **机器生成零手写漂移的客户端类型**：
   - 使用 `extcatalog openapi -profile serverfull` 导出的标准 OpenAPI 3.1 规范直接生成 TypeScript 请求/响应类型与路由客户端，严禁手写重复接口 DTO。
2. **接入单 Cookie 会话与管理端 Bearer 隔离**：
   - 浏览器常规交互依赖单一 `HttpOnly` 的 `dokidoki_session` Cookie；SSR 转发该 Cookie 并在首屏调用 `GET /api/v1/me` 获取当前身份与偏好；
   - 管理台访问高敏只读密钥接口 `GET /api/v1/admin/secrets/{resource}` 时，必须显式使用非 Cookie 的 `Authorization: Bearer <token>` 通道。
3. **打通无状态多语言闭环**：
   - 客户端同步 `GET /api/v1/me/settings` 中的 `locale`、`timezone`、`unitSystem`、`reducedMotion`，在每次 HTTP 请求中发送标准 `Accept-Language: <locale>`；
   - 优先使用错误信封 `error.code` + `error.params` 处理交互分支（如 `429` 结合 `Retry-After` 展示冷却倒计时、2FA 挑战弹窗跳转），通用 Toast 直接渲染服务端按语言返回的 `error.message`。
4. **接入统一媒体直传与标准 TUS 1.0.0**：
   - 头像、视频封面与分组封面统一调用 `POST .../upload-sessions` 获取 `201 Created` 的 `UploadGrant` 直传存储边缘；
   - 视频分片上传先调用 `POST /api/v1/videos/upload-sessions`（传准确正整数 `fileSizeBytes`），再由标准 TUS 客户端向返回的 `Location` 续传。

---

## 四、全景预留能力与严格准入红线（无消费者前禁建空包）

以下能力已完成架构边界论证，在满足明确触发条件前**严禁提前在源码中建立无消费者空包**：

| 预留能力方向 | 归属位置 | 触发准入条件 |
|---|---|---|
| **高可玩性靓号、玩法引擎与全站节庆氛围** | `domains/community/{vanity,playgrounds}`、`domains/site/atmosphere` | 新 `web` 与 `console` 主流程上线后按需逐叶热插拔接入，完整设计见[高可玩性编号与社区玩法蓝图](playful-ids-and-community.md)。 |
| **站内通知与异步摘要推送** | 独立业务叶（短提示走叶内 `Catalog`，富邮件摘要走 `platform/expression`） | 产品正式立项通知中心时接入；异步投递通过 `profiles.preferences@1` 读取接收者语言与时区。 |
| **异步数据导出报表（CSV/HTML/PDF）** | 独立业务叶 + `platform/expression` 富布局 | 管理端或创作者中心需要离线导出能力时新建独立叶。 |
| **多副本跨节点二级缓存（L2 Redis）** | `integrations/<cache>` + 域内窄缓存端口 | 线上至少运行 2 个 `server` 副本，且连续两个高峰窗口源库读负载超预算并经采样证明 L2 可再削减 `>= 25%` 重复回源时再引入。 |
| **独立媒体后台转码/回收守护进程** | `cmd/media-worker` + 对应 `catalog` 选集 | 连续两周存在可归属未引用过期资产需自动销毁（且已完成两轮零误判影子盘点），或需异步验签/转码隔离时再拆分独立进程。 |

---

[← 文档中心](../README.md) · [下一篇：高可玩性编号体系与社区玩法蓝图 →](playful-ids-and-community.md)
