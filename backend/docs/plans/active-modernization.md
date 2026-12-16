# 接口收官与客户端联调看板

[← 文档首页](../README.md) · [后端已实现清单](backend-features-implemented.md) · [后端待建勾选池](backend-features-unimplemented.md)

## 一、后端现代化批次状态（Batch 0 – Batch 7）

| 批次 | 目标 | 关键落盘资产 | 状态 |
|---|---|---|---|
| **Batch 0** | L1 / L2 / L3 分层测试提速 | [`tools/go`](../../tools/go) `--fast`、[`tools/testgate/main.go`](../../tools/testgate/main.go) `-tier`、[`Makefile`](../../Makefile) `test-l1` / `arch-static` | 已落盘 |
| **Batch 1** | 旧配置双读桥与旧监控投影清退 | 移除 `extensions/internal/deployment/`、`alias.go`、`greeting`；中立化 [`labels.go`](../../extensions/system/observability/internal/metrics/labels.go) | 已落盘 |
| **Batch 2** | 统一信封、单 Cookie 与 BCP-47 底座 | [`contracts/transport`](../../contracts/transport/envelope.go)、[`contracts/expression/catalog.go`](../../contracts/expression/catalog.go)、[`site/secrets`](../../extensions/domains/site/secrets/extension.go) | 已落盘 |
| **Batch 3** | `identity` 域现代化 | `accounts`（多设备会话 + Argon2id + [`allocator.go`](../../extensions/domains/identity/accounts/internal/identifier/allocator.go)）、`verification`、`profiles`、`rbac`、`invitations`、`avatars` | 已落盘 |
| **Batch 4** | `library` 与媒体资产现代化 | `assets`（`assets.uses@1` 多提供者槽 + 所有权校验）、`favorites`、`history` | 已落盘 |
| **Batch 5** | `community` 基础域现代化 | `blocking`、`relationships`、`feedgroups`、`feed` | 已落盘 |
| **Batch 6** | `video` 域现代化与 `naturalkey` 退场 | `videos`（`videoUuid` 草稿态 + [`allocator.go`](../../extensions/domains/video/videos/internal/identifier/allocator.go) + [`shortcode.go`](../../extensions/domains/video/videos/internal/shortcode/shortcode.go)）、`tags`、`votes`、`comments`、`danmaku` | 已落盘 |
| **Batch 7** | OpenAPI 拼装与契约测试收官 | [`tools/extcatalog/openapi.go`](../../tools/extcatalog/openapi.go)、[`modern_api_guard_test.go`](../../tests/arch/modern_api_guard_test.go)、[`i18n_guard_test.go`](../../tests/arch/i18n_guard_test.go)、[`tests/compat/`](../../tests/compat) | 待执行 L3 终验签收 |

---

## 二、全量核心与适配器终验清单

合入主干前，在零外部数据库环境下依次执行核心验证（改动外置存储驱动时补跑对应适配器套）：

1. **三模块全量核心验证、选集校验与 O(1) 物理删叶构建**：
   ```sh
   make verify
   ```
   核验三模块 `vet`、全部 `profile.json` 绑定一致性、[`tests/arch/`](../../tests/arch) 静态守卫、[`tests/archcold/`](../../tests/archcold) 物理删叶构建验证，以及 [`tests/compat/`](../../tests/compat) 全套零外库协议测试。
2. **零外库并发竞态检测**：
   ```sh
   make race
   ```
3. **多架构构建与供应链审计**：
   ```sh
   make release-audit
   ```
4. **OpenAPI 3.1 契约导出与文档检查**：
   ```sh
   ./tools/go --fast run ./tools/extcatalog openapi -profile serverfull -out .cache/final-openapi.yaml
   make doccheck
   ```
5. **外置适配器验证（按需或由 CI 独立作业执行）**：`make verify-postgres`（PostgreSQL）与 `make verify-mongo`（MongoDB）。

> 当 L3 终验提交归档后，将本节核销，仅保留下方客户端联调项（索引见[文档首页](../README.md)）。

---

## 三、`frontend` 与 `console` 客户端契约对接清单

`frontend/`（社区客户端，待立项建仓）与 `console/`（管理控制台）按以下契约与后端对接：

1. **自动生成客户端类型**：
   - 使用 `./tools/go run ./tools/extcatalog openapi -profile serverfull` 导出的 OpenAPI 3.1 规范生成 TypeScript 请求/响应类型与路由客户端，避免手写重复 DTO。
2. **单 Cookie 会话与管理端 Bearer 隔离**：
   - 浏览器常规交互使用 `HttpOnly` 的 `dokidoki_session` Cookie；SSR 转发该 Cookie 并在首屏调用 `GET /api/v1/me` 获取身份与偏好；
   - 管理台访问高敏只读密钥接口 `GET /api/v1/admin/secrets/{resource}` 时，显式使用 `Authorization: Bearer <token>` 通道。
3. **无状态多语言协商**：
   - 客户端同步 `GET /api/v1/me/settings` 中的 `locale`、`timezone`、`unitSystem`、`reducedMotion`，在 HTTP 请求中发送 `Accept-Language: <locale>`；
   - 使用错误信封 `error.code` + `error.params` 处理交互分支（如 `429` 结合 `Retry-After` 展示冷却倒计时），通用提示直接展示服务端按语言返回的 `error.message`。
4. **媒体直传与 TUS 1.0.0 续传**：
   - 头像、视频封面与分组封面调用 `POST .../upload-sessions` 获取 `201 Created` 的 `UploadGrant` 直传存储边缘；
   - 视频分片上传先调用 `POST /api/v1/videos/upload-sessions`（传入正整数 `fileSizeBytes`），再由 TUS 客户端向返回的 `Location` 续传。

---

## 四、扩展能力归档状态

靓号与玩法（`community/vanity`、`community/playgrounds`）、站内通知与摘要（`community/notifications`）、报表异步导出（`community/studio`、`site/auditquery`）、多副本分布式适配（`integrations/{cachestore,ratestore,pubsub}` + `platform/{cachecoord,realtimehub}`）及独立媒体与重任务进程（`cmd/media-worker`、`cmd/async-worker`、`cmd/realtime-gateway`）已归档至 [ADR：动态控制台配置、实时网关与多副本扩容及开放生态](../changelog/adr/2026-12-07-realtime-scaling-growth-governance-and-openplatform.md)；剩余待建后端能力由 [后端待建勾选池](backend-features-unimplemented.md) 跟踪。
