# 大体量承载与平台工程底座

[← 上一篇：工作区结构与扩展协议](workspace-and-extensions.md) · [架构总览](overview.md) · [下一篇：设计系统、空间布局与涟漪交互 →](design-system-and-motion.md)

管理控制台按十万级用户、视频稿件、审核队列与合规审计日志的治理体量设计，全部数据查询、流式转发与高敏提权收敛于 `console/{sdk,platform,server}/`。

---

## 传输层与 OpenAPI 契约管线（`console/sdk`）

### 1. 零手写类型同步

后端通过 `extcatalog openapi -profile serverfull` 合并 `contracts/transport/openapi-base.yaml` 与 63 个业务叶的 `openapi.yaml`。控制台类型同步流水线：

```sh
# 1. 在 backend/ 导出 serverfull 选集的完整 OpenAPI 3.1 规范
cd backend && ./tools/go --fast run ./tools/extcatalog openapi -profile serverfull -out .cache/final-openapi.yaml

# 2. 在 console/ 生成纯静态 TypeScript 契约类型（零运行时膨胀）
cd ../console && pnpm run sync:openapi
```

`sync:openapi` 调用 `openapi-typescript` 生成单一类型产物 `console/sdk/generated/openapi.d.ts`，并在 `pnpm run verify` 与 CI 中执行漂移校验，禁止任何业务域或认证底座手抄后端 DTO。

### 2. 统一 `ofetch` 传输客户端与信封解包

`console/sdk/client.ts` 基于 `ofetch` 封装统一传输客户端，适配后端线上协议：

| 传输职责 | 实现策略 | 对应的后端契约 |
|---|---|---|
| **成功信封解包** | 区分标准 JSON 信封 `{ data, meta?: { page?, notice? } }`、裸 JSON 探针（`/healthz`、`/readyz` 返回 `{ status }`）与二进制/文本导出流（`/api/v1/admin/audit-logs/export`）。 | 兼容数组与 `{ items }` 列表载体，统一规范化 `meta.page` 中的 `hasMore` 与 `nextCursor`。 |
| **双轨错误归一化** | 将非 `2xx` 响应解析为强类型 `ApiError`：`{ status, code, message, params, details, requestId, retryAfterSeconds }`。 | 后端 `ErrorEnvelope` 在 400–504 稳定携带 `error.code`、`error.message`、`error.requestId`（422 附字段级 `details[]`）。 |
| **并发去重与竞态取消** | 同 URL + 同查询参数的在途 `GET` 请求执行单飞合并；筛选与翻页变更透传 `AbortSignal` 立即中止旧请求。 | 防止慢响应覆盖最新筛选条件，保护后端数据库查询预算。 |
| **`429 Retry-After` 退避** | 解析整数 `Retry-After` 响应头：短冷却幂等 `GET` 执行带抖动可取消退避重试，写操作或长冷却转交界面展示倒计时并暂停批处理队列。 | 对接后端 `platform/webpolicy` 9 类准入限流策略。 |
| **语言与追踪头透传** | 自动注入当前生效的 `Accept-Language`（与 `platform/i18n` 同步），透传 W3C `traceparent`，并将 `error.requestId` 记入环形诊断缓冲。 | 对接后端无状态 BCP-47 协商与 `system/observability` 追踪提取器。 |
| **合规导出完整性核验** | 下载审计导出流时读取 `X-Export-SHA256`，在浏览器端使用 Web Crypto `SHA-256` 校验字节摘要一致后再触发保存。 | 对接 `site/auditquery` 导出完整性校验与防公式注入流。 |

---

## 十万级数据治理模式（`console/platform/data`）

### 1. 服务端权威态与局部 UI 态分治

| 状态归属 | 承载引擎 | 允许存放内容 | 禁止行为 |
|---|---|---|---|
| **服务端权威态** | `@tanstack/vue-query`（v5） | 列表分页、单条详情、BI 指标、探针状态、动态配置 Schema、存储拓扑与迁移进度 | 禁止镜像拷贝进 Pinia Store 造成双源陈旧 |
| **路由与可分享筛选态** | Vue Router Query（`useUrlTableState`） | `page` / `cursor`、`pageSize`、`sortBy`、`sortOrder`、服务端搜索关键字与筛选条件、详情抽屉 ID | 禁止仅存于局部变量或忽略 `route.query` 前进后退变化；禁止在前端仅对单页 20 行做假搜索 |
| **客户端局部交互态** | `Pinia` 或组件内 `ref` / `shallowRef` | 侧栏折叠态、跨页批量勾选 ID 集合、未提交表单草稿、活动中的批处理任务状态 | 禁止在 `stores/` 中直接调用 `~/sdk` 缓存实体列表 |

### 2. 双模式服务端分页与偏移窗口护栏

平台层统一提供分页与 URL 双向同步控制器：

1. **游标分页（`?cursor=&limit=`）**：适用于时间线、高写入审核队列与审计日志流，避免深翻页 `OFFSET` 扫描。
2. **有界页码分页（`?page=&pageSize=`）**：对齐后端 `contracts/transport/envelope.go` 的 `page * pageSize <= 10000` 偏移保护窗口，自动锁定分页器最大页码并在结果超限时提示操作员收窄时间或关键字条件。
3. **双向 URL 同步**：输入筛选防抖合并单次 `router.replace()`（搜索词变化自动重置回第 1 页且不重复触发双次路由替换）；监听外部 `route.query` 变化同步回表格状态，确保浏览器前进/后退与页内快捷筛选链接即时生效。

### 3. 虚拟滚动表格与多媒体解码器安全回收

- **虚拟化与键盘可达**：`DkDataTable` 基于 `@tanstack/vue-table` + `@tanstack/vue-virtual` 渲染视口可见行与缓冲行，列表数据采用 `shallowRef` 降低响应式开销，并支持 `ArrowUp` / `ArrowDown` 行间焦点移动与筛选无结果一键清空。
- **无闪错媒体预览回收**：`VideoPreviewPlayer` 与审单分栏切换稿件或卸载抽屉时，先标记静默拆卸状态再暂停、移除 `src` 并释放解码句柄与 `ObjectURL`，既防止连续审阅数小时后浏览器 GPU 内存泄漏，又避免关闭瞬间误闪媒体加载失败横幅。

### 4. 批量异步治理任务（`useBatchTask`）

1. **客户端有界并发执行器**：限定最大并发度，每个子任务结束后即时清理 `AbortController` 引用防止长批次内存驻留；遇到 `429 Retry-After` 时进入可随时被 `AbortSignal` 立即唤醒中止的退避等待，支持完成后一键仅重试失败项。
2. **服务端长任务追踪**：对接批量审单、在线跨引擎数据迁移与 8 阶段系统自更新 SSE 事件流，页面切换时进度条常驻底栏。

---

## 双轨鉴权、Nitro BFF 防线与动态 RBAC（`console/platform/auth` & `console/server`）

### 1. Nitro BFF 四道边界防线

`console/server/` 作为浏览器与 Go 后端之间的同源安全网关，强制执行以下边界保护：

1. **URL 归一化后再验路径前缀**：所有代理路由先通过 `new URL()` 完成路径归一化并拦截含 `%2e`、`%2f`、`\` 等编码穿越段，再严格核验 `targetUrl.origin` 与归一化后的 `targetUrl.pathname`（高敏代理仅放行 `/api/v1/admin/`，通用代理仅放行 `/api/`），彻底封堵 `..` 路径穿越。
2. **请求体零缓冲流式转发与提权包体限额**：通用 API 与文件代理直接将上游请求流带背压管道转发至 Go 后端，绝不调用无上限 `readRawBody` 把大请求吞入 Node 内存；提权认证端点（`/_console/high-sec/elevate*`）限制最大 `64 KiB` JSON 包体并对上游非 JSON 异常响应兜底返回干净的 `502`。
3. **反向代理友好的同源校验**：`elevate*`、`lock` 与高敏代理统一校验 `Sec-Fetch-Site` 与同源 `Origin`，在受信反向代理下正确识别 `X-Forwarded-Host` / `X-Forwarded-Proto` 并剥离客户端伪造的转发头。
4. **运行期环境变量直读与独立存活探针**：`resolveBackendRuntimeConfig` 在运行期优先读取 `process.env.DOKIDOKI_BACKEND_ORIGIN` 等环境变量（支持同一 Docker 镜像在不同环境直连不同后端地址），生产环境缺失 `DOKIDOKI_HIGHSEC_SECRET` 时明确告警拒绝裸奔；`GET /_console/healthz` 仅执行控制台进程自身快检，避免后端滚动重启时引发控制台容器连环误杀；内置 `/robots.txt` 与 `X-Robots-Tag: noindex, nofollow` 阻断搜索引擎抓取管理后台。

### 2. `RequireBearerOnly` 高敏接口的零 XSS 提权闭环

```mermaid
sequenceDiagram
    participant Browser as Console 浏览器端
    participant AuthUI as Step-Up 提权弹窗
    participant BFF as console/server (Nitro BFF)
    participant GoAPI as Go Backend (accounts + RequireBearerOnly)

    Browser->>AuthUI: 访问高敏工作区触发提权（抑制背景重复报错提示）
    AuthUI->>BFF: POST /_console/high-sec/elevate (或 elevate-passkey)<br/>同源 Origin + Sec-Fetch-Site: same-origin + 密码/2FA/Passkey
    BFF->>GoAPI: 透传主会话 Cookie 请求短期提权会话
    GoAPI-->>BFF: 201 Created { sessionId, bearerToken, expiresAt, ttlSeconds: 900 }
    BFF->>BFF: AES-256-GCM 加密托管短期 bearerToken 至 HttpOnly 提权票据，签发内存态 Nonce
    BFF-->>Browser: 返回 { elevated: true, expiresAt, nonce }（原始 Bearer 永不进入前端 JS）
    AuthUI->>Browser: 广播 onHighSecElevated 自动重拉刚才待决的高敏查询
    Browser->>BFF: 请求 /_console/high-sec/proxy/api/v1/admin/... + X-DokiDoki-Elevation-Nonce
    BFF->>GoAPI: 归一化校验 /api/v1/admin/ 前缀后注入 Authorization: Bearer 流式转发
    GoAPI-->>BFF: 200 OK (Cache-Control: no-store)
    BFF-->>Browser: 流式透传响应与 Cache-Control: no-store
```

### 3. 动态 RBAC 与高危动作核对确认

- 登录后即刻拉取 `GET /api/v1/me/permissions` 门控菜单、路由与操作按钮；后端五段守卫保持最终裁决权。
- 封禁、降权、配置版本回滚、删除存储节点、商单仲裁放款与人工调账统一经 `DkConfirmDangerDialog` 展示明确的影响范围摘要（`:impact-summary`）与关联单据核对信息，强制校验审计原因长度与确认口令。

---

## 分层配置、五语种国际化与可观测性

1. **三层配置与偏好**：
   - **运行期宿主配置**：Nitro BFF 运行期读取后端源站、提权密钥与受信代理配置；客户端构建产物对 `/_nuxt/**` 施加 `public, max-age=31536000, immutable` 强缓存，对 HTML 与 API 保持 `no-store` 与安全响应头。
   - **后端动态配置与开关**：通过 `@tanstack/vue-query` 消费 `/api/v1/admin/runtime-config/schemas`（56 命名空间，多语种元数据按当前激活语种从 `locales/*.json` 加载）与 `/api/v1/admin/feature-flags*`。
   - **操作员三层偏好**：账户漫游偏好（`GET/PATCH /api/v1/me/settings`）、本机工作台令牌与未登录余温槽统一由 `platform/auth` 单写状态机与 `~/ui/boot-script` 协同。
2. **域自治五语种国际化（`platform/i18n`）**：
   - `platform/*` 与 `domains/*` 各自维护 `en`、`zh-Hans`、`zh-Hant`、`ja`、`ko` 五份词包（含全部下拉枚举选项、运行时配置目录与错误兜底文案，`error.vue` 优先展示本地化说明而非裸英文异常）。
3. **局部错误详情与脱敏诊断**：
   - `<DkQueryError>` 直接呈现本地化错误原因、HTTP 状态码与 `error.requestId` 便于值班排障；最近异常自动记入脱敏环形缓冲供设置中心诊断面板检视。
