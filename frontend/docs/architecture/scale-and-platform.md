# 大体量承载与平台工程底座

[← 上一篇：工作区结构、微内核与扩展协议](workspace-and-extensions.md) · [架构设计总索引](overview.md) · [下一篇：设计系统、空间布局与涟漪交互 →](design-system-and-motion.md)

管理控制台按十万级用户、视频稿件、审核队列与合规审计日志的治理体量设计；同时共享底座（`packages/*` 与 `layers/platform/{auth,data,i18n}`）同步对齐未来社区前台（`apps/web`）的高并发渲染、边缘缓存与流式传输需求。

---

## 传输层与 OpenAPI 契约管线（`packages/api-sdk`）

### 1. 零手写类型同步

后端通过 `extcatalog openapi -profile serverfull` 合并 `contracts/transport/openapi-base.yaml` 与 63 个业务叶的 `openapi.yaml`，保证 925 条路由与操作 ID 全局一致。前端流水线：

```sh
# 1. 在 backend/ 导出 serverfull 选集的完整 OpenAPI 3.1 规范
cd backend && ./tools/go --fast run ./tools/extcatalog openapi -profile serverfull -out .cache/final-openapi.yaml

# 2. 在 frontend/ 生成纯静态 TypeScript 契约类型（零运行时膨胀）
cd ../frontend && pnpm run sync:openapi
```

`sync:openapi` 调用 `openapi-typescript` 生成单一类型产物 `packages/api-sdk/src/generated/openapi.d.ts`，并在 CI 中执行漂移校验，禁止任何业务域手抄后端 DTO。

### 2. 统一 `ofetch` 传输中间件与真实信封解包

`@dokidoki/api-sdk` 基于 Nuxt/Nitro 原生同构客户端 `ofetch` 封装统一传输层，严格适配核实后的后端真实线上契约：

| 传输职责 | 实现策略 | 对应的后端事实 |
|---|---|---|
| **成功信封解包** | 区分三种返回形态：① 标准 JSON 信封 `{ data, meta?: { page?, notice? } }`；② 裸 JSON 探针（`/healthz`、`/readyz` 返回 `{ status }`）；③ 二进制/文本下载流（`/api/v1/admin/audit-logs/export` 返回 CSV/NDJSON）。 | 兼容 `data: T[]` 与 `data: { items: T[] }` 两种列表载体，并统一规范化 `meta.page` 中的 `hasMore ?? hasNext` 与 `nextCursor`。 |
| **双轨错误归一化** | 将所有非 `2xx` 响应解析为强类型 `ApiError`：`{ status, code, message, params, details, requestId, retryAfterSeconds }`。 | 后端 `ErrorEnvelope` 在 400–504 均稳定携带 `error.code`、`error.message`、`error.requestId`（422 附 `details[]`），且全错误路径保留 CORS 响应头。 |
| **并发去重与竞态取消** | 同 URL + 同查询参数的在途 `GET` 请求执行单飞合并（Singleflight）；所有查询与筛选变更自动透传 `AbortSignal`，旧请求立即中止，避免慢响应覆盖新筛选结果。 | 保护十万级列表高频切换筛选、排序与翻页时的后端查询预算。 |
| **`429 Retry-After` 退避** | 识别 `429` 与整数 `Retry-After` 头（后端最小 `1` 秒）：对只读幂等 `GET` 在阈值内（如 `<= 5s`）执行带抖动退避重试；对写操作或长冷却（登录/发码/导出频控）不盲目重试，转交 UI 展示真实秒级倒计时并暂停批量队列。 | 对接 `platform/webpolicy` 9 类准入频控（`admission.rate_limited` / `<leaf>.rate_limited`）。 |
| **语言与追踪头透传** | 每次请求自动注入当前生效的 `Accept-Language`（与 `layers/platform/i18n` 同步）；在 BFF 与受信任观测链路中透传 W3C `traceparent`；捕获 `error.requestId` 写入环形诊断缓冲。 | 对接后端无状态 BCP-47 协商（`Order 35`）与 `system/observability` 追踪提取器。 |
| **合规导出完整性核验** | 下载 `POST /api/v1/admin/audit-logs/export` 流时，读取 `X-Export-SHA256` 与 `X-Export-Count`，在浏览器端以 `crypto.subtle.digest('SHA-256', bytes)` 校验一致性后再触发落盘保存。 | 对接 `site/auditquery` 导出完整性保障与防公式注入流。 |

---

## 十万级数据治理模式（`layers/platform/data`）

### 1. 服务端权威态与局部 UI 态物理分治

| 状态归属 | 承载引擎 | 允许存放内容 | 禁止行为 |
|---|---|---|---|
| **服务端权威态** | `@tanstack/vue-query`（v5） | 列表分页、单条详情、BI 指标、探针状态、动态配置 Schema、存储拓扑与迁移进度 | 禁止镜像拷贝进 Pinia Store 造成双源陈旧 |
| **路由与可分享筛选态** | Vue Router Query（`useUrlTableState`） | `page` / `cursor`、`pageSize`、`sortBy`、`sortOrder`、多维筛选条件、当前打开的详情抽屉 ID | 禁止仅存于组件局部变量导致刷新或分享链接丢状态 |
| **客户端局部交互态** | `Pinia`（可选）或组件内 `ref` / `shallowRef` | 侧栏折叠态、跨页批量勾选 ID 集合、未提交审单表单草稿、活动中的批量任务进度队列 | 禁止在 Pinia `actions` 中直接调用 `api-sdk` 缓存实体列表 |

### 2. 双模式服务端分页与偏移窗口护栏

后端同时存在两类分页协议，平台层提供统一控制器 `usePagedQuery`：

1. **游标分页（`?cursor=&limit=`）**：适用于时间线、高写入审核队列与日志流，结合 `useInfiniteQuery` 实现无 `OFFSET` 跳页扫描与「加载更多 / 上下页游标栈」双向回退。
2. **有界页码分页（`?page=&pageSize=`）**：后端在 `contracts/transport/envelope.go` 强制约束 `page * pageSize <= DefaultMaxOffsetWindow (10000)`（越界返回 `422`）。`usePagedQuery` 自动计算当前 `pageSize` 对应的最大合法页码，在 UI 分页器上锁定安全边界，并在结果总数超过 10,000 时于工具栏提示操作员收窄时间窗口或关键字筛选，彻底避免触发 422 报错。
3. **URL 同步策略**：输入框键入筛选使用防抖（250ms）+ `router.replace()`（不污染浏览器后退历史栈）；分页切换、排序变更与详情抽屉打开使用 `router.push()`，保障浏览器前进/后退与复制链接精确复现审单现场。

### 3. 虚拟滚动高密度表格与多媒体内存回收

- **虚拟化渲染**：`DkDataTable` 基于 `@tanstack/vue-table` + `@tanstack/vue-virtual` 构建，固定紧凑行高（默认 40px，高密模式 36px），十万行筛选或无限滚动下 DOM 仅保持视口可见行 + 上下 6 行过扫描缓冲，维持 60fps 滚动与极低内存占用；列表数据在 Vue 响应层使用 `shallowRef` 避免深层 Proxy 遍历开销。
- **多媒体预览与解码器回收**：
  - 视频封面、用户头像与图文缩略图统一经 `DkMediaThumb` 加载，启用 `loading="lazy"`、`decoding="async"` 与 `IntersectionObserver` 视口外暂停，优先展示 `library/mediaedge` 提供的 BlurHash 占位与 WebP/AVIF 衍生档，遵循用户 `dataSaverMode` 偏好。
  - 在审单分栏工作台切换上下条视频稿件时，显式销毁前一条 `<video>` 解码上下文（`video.pause()`、`video.removeAttribute('src')`、`video.load()`）并同步调用 `URL.revokeObjectURL()` 回收本地预览 Blob 句柄，防止审核员连续审阅数小时后浏览器标签页 GPU 内存泄漏崩溃。

### 4. 批量异步治理任务与进度追踪（`useBatchTask`）

十万级治理同时存在「客户端多选逐项批处理」与「服务端长耗时异步任务」两类场景，统一汇入底部悬浮的 `DkBatchTaskBar`：

1. **客户端有界并发执行器**：对不支持服务端原生批接口的操作（如批量清退、批量重发），限定最大并发槽位（默认 `concurrency = 3`），严格遵守后端 `admission.Guarded` 频控；一旦收到 `429 Retry-After`，整个批次自动进入暂停倒计时并支持续跑；执行完成后给出「成功数 / 失败数 / 跳过数」明细与**一键仅重试失败项**，并支持随时中止剩余队列。
2. **服务端长任务追踪器**：对接 `POST /api/v1/admin/moderation/cases/batch-resolve`、`POST /api/v1/admin/runtime-config/migrations`（状态机 `pending → preparing → copying → freezing → verifying → cutting_over → completed | failed`）与 `POST /api/v1/admin/system-update/apply`，按指数退避轮询或实时事件更新进度条，页面切换时进度条常驻壳层底部不中断。

---

## 双轨鉴权、动态 RBAC 与安全基线（`layers/platform/auth`）

### 1. 单 Cookie 常规会话与无感体验边界

后端 `dokidoki_session` 为固定 30 天 `HttpOnly; Secure; SameSite=Lax` 不透明 Cookie，无 Refresh Token 端点，Cookie 写请求通过 `Origin`/`Sec-Fetch-Site` 校验防 CSRF：

- **同域部署与开发代理**：开发环境经由 `apps/console/server/` Nitro BFF 反向代理 `/api/*`、`/healthz`、`/readyz` 至 Go 后端（`https://127.0.0.1:30000`，仅开发环境支持 `DOKIDOKI_BACKEND_INSECURE_TLS=1` 接纳后端自动生成的本机临时自签证书）；生产环境推荐同主域下经反向代理或 Nitro BFF 统一暴露，确保 `SameSite=Lax` 与 `Origin` 校验零摩擦。
- **跨标签页状态同步**：登录、登出或被服务端踢出会话（例如管理员角色被撤销触发全端下线）时，通过 `BroadcastChannel('dokidoki:auth')` 广播状态变更至同源所有标签页。
- **401 原位重登保护**：常规接口突发 `401 auth.unauthenticated` 时，不粗暴整页跳转清空审核员已填写的驳回理由或动态配置草稿，而是弹出**模态重登窗**（支持密码 + TOTP/邮件 2FA + Passkey），验证成功后自动重放被中断的请求并保留页面上下文。

### 2. 11 条 `RequireBearerOnly` 高敏接口的零 XSS 提权闭环

后端共 11 条高敏路由（`site/secrets` 1 条、`site/auditquery` 2 条、`site/systemupdate` 写操作 4 条、`commerce/monetization` 金融账本 4 条）强制经过 `RequireBearerOnly`——既拒收 `dokidoki_session` Cookie，也拒收 `dk_pat_` 个人令牌，并绕过 15 秒 L1 缓存直查主库。

Phase 0A 先在 Go 后端 `domains/identity/accounts` 全量落地 `POST /api/v1/auth/elevate` 短期提权契约，再与 Console Nitro BFF 形成零 XSS 双重防线：

```mermaid
sequenceDiagram
    participant Browser as Console 浏览器端
    participant AuthUI as Step-Up 提权弹窗
    participant BFF as apps/console/server (Nitro BFF)
    participant GoAPI as Go Backend (accounts + RequireBearerOnly)

    Browser->>AuthUI: 操作员进入高敏面板（审计导出 / 密钥检视 / 宿主更新 / 财务结算）
    AuthUI->>BFF: POST /_console/high-sec/elevate<br/>（同源 Origin + Sec-Fetch-Site: same-origin + 密码/2FA 复核）
    BFF->>GoAPI: 透传主会话 Cookie 调用 POST /api/v1/auth/elevate
    GoAPI-->>BFF: 201 Created { sessionId, bearerToken, expiresAt, ttlSeconds: 900 }（不覆写主 Cookie）
    BFF->>BFF: 将短期 bearerToken 加密封存于服务端/HttpOnly 提权会话，仅签发内存态 Nonce
    BFF-->>Browser: 返回 { elevated: true, expiresAt, nonce }（原始 Bearer 永不进入前端 JS）
    Browser->>BFF: 请求 /_console/high-sec/api/v1/admin/audit-logs<br/>携带自定义头 X-DokiDoki-Elevation-Nonce
    BFF->>BFF: 校验 Sec-Fetch-Site=same-origin + Origin 白名单 + Nonce + 提权 TTL
    BFF->>GoAPI: 注入 Authorization: Bearer <elevated-token> 转发（直查主库 + 审计留痕）
    GoAPI-->>BFF: 200 OK (Cache-Control: no-store)
    BFF-->>Browser: 透传响应并保留 Cache-Control: no-store
```

- **全栈安全闭环**：① 后端 `POST /api/v1/auth/elevate` 强制交互式二次复核（Argon2id 密码 + 已开启的 TOTP/邮件 2FA）并写入 `accounts.session.elevate` 持久审计，签发独立 15 分钟短寿命会话（在主账号登出全端、改密、被封禁或 RBAC 降权时自动连带失效）；② 浏览器跨站请求无法伪造 `Sec-Fetch-Site: same-origin` 与自定义 `X-DokiDoki-Elevation-Nonce` 请求头，守住防 CSRF 底线；③ 原始短期 Bearer 令牌留在 Nitro BFF 服务端加密封存态，**永不暴露给浏览器 JS 堆或本地存储**，彻底消除 XSS 窃取高敏令牌风险。

### 3. 动态 RBAC 门控与高危操作二次确认

- **权威在后端，前端防误触（Fail-Closed）**：Phase 0A 在 Go 后端 `domains/identity/rbac` 补齐 `GET /api/v1/me/permissions`（交互式会话即可返回 `{ accountId, uid, roles, permissions }`，其中 `permissions` 为展开、去重并排序后的全部生效逻辑权限码，拒绝 `dk_pat_` PAT）。
- 前端 `layers/platform/auth` 在登录后立即拉取并缓存权限码集合，据此精准隐藏无权菜单、拦截无权路由（展示所需权限码提示页）、禁用无权危险按钮；所有权限裁决仍以 Go 后端五段守卫为最终权威。
- **高危动作确认协议**：对封禁账号、吊销角色、删除存储实例、触发跨引擎迁移、更新宿主版本、资金入账等危险操作，统一通过 `DkConfirmDangerDialog` 执行「影响范围摘要 + 确认输入 / 原因必填（校验 UTF-8 码点上限匹配后端 `300`/`500` 约束）」。

### 4. 安全响应与内容净化基线

- Console 全量页面与 BFF 代理响应强制附带 `Cache-Control: no-store`、`X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: strict-origin-when-cross-origin` 与严格 Content Security Policy（CSP）。
- 审核工作台预览社区 Markdown / 评论 / 专栏正文时，禁止未经净化的 `v-html`；文本默认纯文本转义渲染，富文本预览经白名单 DOMPurify 净化且禁用外链脚本与内联事件。

---

## 分层配置、域自治 i18n 与可观测性

### 1. 分层配置底座（`packages/config`）

将前端配置明确切分为三层，各自有清晰变更周期与校验边界：

| 层级 | 来源 | 消费方式 | 典型项 |
|---|---|---|---|
| **Tier 0 · 构建与宿主引导** | `nuxt.config.ts` / 环境变量（`NUXT_PUBLIC_*` 与服务端私有 `NUXT_*`） | 启动期通过 Zod Schema 严格校验，缺关键项快速失败 | 后端上游地址、Dev TLS 开关、部署环境标识、公开站点链接 |
| **Tier 1 · 后端动态配置与特性开关** | `GET /api/v1/feature-flags/evaluate` 与控制台动态配置 Schema | 由 `@tanstack/vue-query` 缓存消费，支持按特性开关灰度显隐实验性治理能力 | 功能灰度开关、站庆皮肤开关、审单快捷键配置 |
| **Tier 2 · 操作员个人与设备偏好** | `GET/PATCH /api/v1/me/settings`（含 `explicitFields`）+ 本机 `dokidoki:console:prefs:v2`（首屏引导快照、访客槽、5 账号 LRU 镜像、`pendingSync` 快刷补偿槽、本机工作台槽与 `dk_console_prefs` Cookie） | 由 `layers/platform/auth` 单写主状态机按「账户显式值 → 访客显式值 → 浏览器/系统环境探测 → 宿主兜底」四级解析并跨标签页实时同步；经 `DkLocaleProvider` 向全端透传省流与减弱动效上下文，切换语种联动失效服务端查询缓存 | 账户漫游：`locale`、`timezone`、`unitSystem`、`themeType`、`themeColor`、`reducedMotion`、`dataSaverMode`；本机工作台：`sidebarCollapsed`、`tablePageSizes` |

### 2. 贡献式五语种国际化（`layers/platform/i18n`）

严格对齐后端 `docs/specs/i18n-and-expression.md` 的五语种基线（`en`、`zh-Hans`、`zh-Hant`、`ja`、`ko`，`en` 为结构真相源与回退语种）：

- **无全局大词典**：每个 `layers/domains/<domain>/locales/` 与 `layers/platform/<plat>/locales/` 独立持有 5 份 JSON；键名强制以所属命名空间开头（如 `video.review.approve`、`shell.nav.collapse`）。
- **按域与按语种懒加载**：`@dokidoki/nuxt-kit` 在构建期为已启用 Layer 生成懒加载映射，访问某业务域时才加载该域当前语种的 JSON Chunk；移除业务域即彻底移除对应译文。
- **双轨错误处理**：对一般接口错误，前端直接展示后端按 `Accept-Language` 返回的本地化 `error.message`（无需前端重复维护 64 个后端叶的数百条错误翻译）；仅当需要定制交互动作（如 `accounts.totp_required` 切到 2FA 步骤、`accounts.account_deactivating` 弹撤销冷静期确认、`429` 结合 `Retry-After` 倒计时、`validation.failed` 映射 `details[].field` 到表单输入框）时，按 `error.code` + `error.params` 做结构化分支。
- **时间与单位本地化**：封装基于 `Intl.DateTimeFormat` / `Intl.NumberFormat` 的格式化工具，读取用户偏好 `timezone` 与 `unitSystem`，后端传入的 RFC 3339 UTC 时间戳在视图层统一转换为操作员本地时区（悬停 Tooltip 显示原始 UTC 与毫秒值以便排查审计日志）。

### 3. 异常兜底与可观测性

- **两级故障隔离**：页面级使用 `<NuxtErrorBoundary>`，跨域槽位与仪表盘卡片在 `<DkExtensionSlot>` 内包裹独立错误边界与 `<Suspense>`；任一扩展抛错仅在局部显示带「重试」与「复制诊断信息」按钮的紧凑降级卡。
- **脱敏诊断快照**：全局未捕获异常、API 5xx 与 `error.requestId` 自动记入有界环形缓冲（上限 50 条，自动擦除凭据/邮箱/Token 字段），与 `@dokidoki/kernel` 的只读拓扑快照合并，在 `⌘K → 系统诊断` 一键检视与导出。

---

## 面向未来 C 端的高并发预留与联调部署

### 1. Nuxt 4 + Nitro 多级缓存分层

管理台与未来社区前台共享底座，但通过宿主 `nuxt.config.ts` 的 `routeRules` 呈现完全不同的缓存策略：

| 宿主与路由族 | Nitro `routeRules` 策略 | 缓存边界说明 |
|---|---|---|
| **`apps/console` 全部管理路由** | `ssr: false`（或极薄登录态外壳）+ `headers: { 'cache-control': 'no-store' }` | 管理端零 CDN/边缘 HTML 缓存，防止跨管理员数据串读；聚焦极速首屏分包与客户端交互响应。 |
| **`apps/web` 匿名公开页（首页/分区/榜单/标签百科）** | `swr: 30`–`60` + `Vary: Accept-Language` | 仅对无 `dokidoki_session` Cookie 的匿名流量启用边缘 SWR；命中登录 Cookie 自动旁路或采用「公共静态壳 + 客户端轻量水合个性化状态」模式。 |
| **`apps/web` 内容详情壳（视频/专栏/条目）** | `isr: 120` + 透传后端 `ETag` / `If-None-Match` | 保障 SEO、OpenGraph 预览与高并发抗峰，动态评论/弹幕/互动状态在客户端按需增量拉取。 |
| **静态构建资源（`/_nuxt/**`）** | `Cache-Control: public, max-age=31536000, immutable` | 内容哈希指纹永久强缓存。 |

### 2. 大文件分片上传与实时通道契约预留

一期不在 `packages/` 下建立空的 `media-realtime/` 包，但在 `packages/contracts/` 中预先锁定与后端 100% 对齐的传输契约接口，确保未来 C 端与审单/素材上传平滑接入而不返工：

- **三类上传契约（`packages/contracts/src/media.ts`）**：
  1. `UploadGrantClient`：对接图片直传会话（`POST /api/v1/{avatars,videos/cover,feed-groups/cover,me/banner}/upload-sessions` → `201 UploadGrant` 直传 PUT）；
  2. `MultipartUploadClient`：对接 `library/mediaedge` 分片控制面（`/api/v1/media/multipart-uploads*`，支持分片并发上限、失败片重试与中止清理）；
  3. `TusUploadClient`：对接 `POST /api/v1/videos/upload-sessions`（校验 `fileSizeBytes > 0`，向返回 `Location` 执行 TUS 1.0.0 断点续传与进度回调）。
- **实时通道契约（`packages/contracts/src/realtime.ts`）**：
  - 完整建模后端 `domains/realtime/gateway` 两步握手协议：先调 `POST /api/v1/realtime/tickets`（30 秒单次 CAS 票据，单连接最多 16 个频道），再建连 `GET /api/v1/realtime/{ws,sse}?ticket=...`。
  - 约定上行控制帧（`ping`、`subscribe`、`unsubscribe`）、下行消息帧（`{ channel, event, payload, timestamp }`）、服务端优雅排空重连信号（SSE `event: reconnect` + `retryAfterMs`；WebSocket `1001 Going Away` + 指数退避抖动重连）以及浏览器多标签页复用单条连接的 `SharedWorker` / `BroadcastChannel` 选主接口。

### 3. 同仓联调与独立部署拓扑

- **本地零摩擦联调**：前端提供统一开发命令（经 `package.json` + Turborepo），启动 Console Nuxt 开发服务器（默认 `http://127.0.0.1:3100`），通过 Nitro BFF 将 `/api/**`、`/healthz`、`/readyz` 代理到本机 Go `server`（`https://127.0.0.1:30000`）；与 Go 后端零配置四库 SQLite 启动配合，两步即可完成全栈本地联调，零 Docker 强依赖。
- **独立构建与多形态部署**：
  - `apps/console` 独立构建为自包含 Node 22 LTS Nitro 产物（`apps/console/.output/server/index.mjs`），提供自身探针 `/_console/healthz` 并独立打包为多阶段最小 Alpine 容器镜像（`frontend/Dockerfile`）；
  - 前后端代码同仓维护契约一致性，但 CI 流水线按路径过滤独立触发（`.github/workflows/frontend.yml` 与 `backend.yml` 解耦），生产发布支持独立滚动升级与回滚。
