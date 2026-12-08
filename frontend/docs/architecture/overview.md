# 前端架构设计方案

[← 文档中心](../README.md) · [管理台待建清单](../../../backend/docs/plans/console-features-unimplemented.md) · [用户前端待建清单](../../../backend/docs/plans/web-features-unimplemented.md)

DokiDoki 前端采用与 Go 后端同源的工程原则——微内核、显式契约、自治扩展与自动化架构守卫——并以 Nuxt 4、Vue 3 与 TypeScript Monorepo 的原生方式落地。一期交付管理控制台（`apps/console`），共享底座与协议层同步预留社区前台（`apps/web`）的高并发演进空间；未进入实施阶段的远期目录不预先建立空壳。

设计方案在未建立 `frontend/` 工作区前暂存于 `backend/docs/plans/`（与两端待建清单同目录，符合当前仓库 `doccheck` 受管落位规则）。Phase 0 建立 `frontend/` 骨架并扩展 `doccheck` 路径规则后，各专题将迁入 `frontend/docs/architecture/` 作为常驻架构文档。

---

## 文档目录

| 专题文档 | 覆盖范围 |
|---|---|
| [技术选型校验与业界标杆](stack-and-benchmarks.md) | 逐项审视 Nuxt 4、Vite 8 + Rolldown、Nitro、Node 22 LTS / pnpm / Bun、`@material/web` 维护态风险与替代方案、状态与表格/OpenAPI 选型；对比 7 个开源标杆架构的取舍结论。 |
| [工作区结构、微内核与扩展协议](workspace-and-extensions.md) | `frontend/` Monorepo 目录分层、后端 7 大域到控制台业务域的映射、Nuxt 4 Layer 自动导入隔离、单域分形结构、`@dokidoki/kernel` 微内核、声明式贡献点与带版本号的跨域槽位协议。 |
| [大体量承载与平台工程底座](scale-and-platform.md) | 10 万级后台游标/有界分页、URL 状态同步、虚拟滚动与异步批处理任务、媒体内存回收、双轨鉴权与 `RequireBearerOnly` 隔离方案、动态 RBAC、分层配置、域自治五语种 i18n、可观测性及未来 C 端 Nitro 缓存与媒体实时通道契约。 |
| [设计系统、空间布局与涟漪交互](design-system-and-motion.md) | `@dokidoki/ui` 封装边界、基于 `@material/material-color-utilities` 的 MD3 令牌与无闪烁主题水合、与后端 `profiles` 偏好字段对齐、KIRAKIRA 风格 `v-ripple` 四阶段物理节奏与缓动体系、紧凑高密度控制台空间外壳与无障碍键盘流。 |
| [架构守卫与分阶段实施路线](guards-and-roadmap.md) | 导入边界、自动导入泄露、UI 封装、状态分层、五语种对齐、按域分包与物理删域验收的自动化守卫；分阶段实施路线、后端前置小契约项与第零章立项对照表。 |

---

## 核心架构拓扑

```mermaid
flowchart TB
    subgraph Hosts["交付宿主 (frontend/apps/)"]
        Console["apps/console · 一期落地<br/>Nuxt 4 管理控制台 + Nitro BFF"]
        Web["apps/web · 远期演进<br/>Nuxt 4 社区前台 (SWR / ISR)"]
    end

    subgraph Domains["纵向自治业务域 (frontend/layers/domains/)"]
        D1["overview · 总览与探针"]
        D2["identity · 账号与 RBAC"]
        D3["site · 配置、存储、审计与更新"]
        D4["moderation / video / community / commerce · 按期接入"]
    end

    subgraph Platform["平台底座层 (frontend/layers/platform/)"]
        Shell["shell · 紧凑控制台外壳与槽位宿主"]
        Auth["auth · 会话、RBAC 门控与高敏提权"]
        Data["data · Query 缓存、分页 URL 同步与批处理"]
        I18n["i18n · 贡献式五语种与错误码本地化"]
    end

    subgraph Packages["框架无关与共享包 (frontend/packages/)"]
        Kit["@dokidoki/nuxt-kit · 构建期清单校验与分包"]
        UI["@dokidoki/ui · MD3 令牌、v-ripple 与语义组件"]
        SDK["@dokidoki/api-sdk · OpenAPI 类型与传输中间件"]
        Cfg["@dokidoki/config · 分层配置校验与同步"]
        Contracts["@dokidoki/contracts · 清单、槽位、错误与上传/实时契约"]
        Kernel["@dokidoki/kernel · 纯 TS 微内核 (零 Vue/Nuxt 依赖)"]
    end

    subgraph Backend["Go 后端服务 (backend/)"]
        API["server · /api/v1、/healthz、/readyz"]
        RT["realtime-gateway · WS / SSE"]
        Media["library/mediaedge · 直传、分片与 TUS"]
    end

    Console --> Domains
    Console --> Platform
    Web -.-> Auth
    Web -.-> Data
    Web -.-> I18n
    Domains --> Platform
    Domains --> Packages
    Platform --> Packages
    Kit --> Contracts
    SDK --> Contracts
    Cfg --> Contracts
    Contracts --> Kernel
    Console --> API
    Console --> RT
    Console --> Media
```

---

## 与后端事实的对齐校准

通读 `backend/` 源码与全部 63 份业务叶 `openapi.yaml` 后，确认以下直接影响前端底座设计的客观事实与少量待补齐后端契约：

| 事实维度 | 后端现状核实 | 前端架构对应决策 |
|---|---|---|
| **业务规模与域边界** | 64 个业务叶分布于 7 大域（`identity`、`community`、`library`、`video`、`site`、`realtime`、`commerce`），共 925 条路由、233 条 `/api/v1/admin/*` 管理路由、49 个动态配置命名空间与 67 个 `admin.*` 逻辑权限码。 | 控制台业务域按治理职责收敛为 `overview`、`identity`、`site`、`moderation`、`video`、`community`、`commerce`（覆盖被初稿遗漏的商业化域）；`library` 当前无管理端 HTTP 路由，不建空目录。 |
| **高敏 `RequireBearerOnly` 隔离** | 11 条高敏接口强制要求 `Authorization: Bearer <session-token>` 并拒收 Cookie 与 `dk_pat_` PAT（分布于 `site/secrets` 1 条、`site/auditquery` 2 条、`site/systemupdate` 4 条、`commerce/monetization` 4 条）；现有登录接口仅通过 `HttpOnly` Cookie 签发会话令牌。 | **Phase 0A 全量补齐**：在后端 `identity/accounts` 新增 `POST /api/v1/auth/elevate`（二次核验密码/2FA 后签发 15 分钟专用短期提权会话，不覆写主 Cookie）；前端经 `apps/console/server/` Nitro BFF 同源 + Step-Up 桥接托管，原始 Bearer 令牌零暴露给浏览器 JS。 |
| **登录态与自身权限查询** | `GET /api/v1/auth/session` 返回身份主体；`GET /api/v1/me` 返回 `profile.roles` 角色名但未展开权限码；`GET /api/v1/admin/users/{uid}/roles` 自身受 `admin.rbac.users.read` 门控。 | **Phase 0A 全量补齐**：在后端 `identity/rbac` 新增 `GET /api/v1/me/permissions`（交互式会话即可查询自身全部生效角色与排序去重后的 `admin.*` 权限码）；前端 `layers/platform/auth` 按完整权限码精确门控菜单、路由与操作按钮。 |
| **真实响应信封与 OpenAPI 偏差** | 运行期成功信封为 `{ data, meta?: { page?: { page, pageSize, total, hasMore, nextCursor }, notice? } }`；`requestId` 仅存在于 `error.requestId`（无 `X-Request-Id` 响应头）；`/healthz` 与 `/readyz` 返回裸 JSON `{ status }`；审计导出返回流式 CSV/NDJSON 与 `X-Export-SHA256`。`contracts/transport/openapi-base.yaml` 中 `PageMeta` 残留旧字段 `totalPages`/`hasNext`。 | **Phase 0A 全量补齐**：同步修正 `contracts/transport/openapi-base.yaml` 中 `PageMeta` 及 `docs/specs/http-and-auth.md` 与运行期结构体一致；`packages/api-sdk` 统一解包标准信封、裸探针与流式下载。 |
| **会话有效期与刷新模型** | `dokidoki_session` 为固定 30 天不透明 Cookie，支持多设备会话列表与吊销，无静默 Refresh Token 端点；Cookie 写请求通过 `Origin`/`Sec-Fetch-Site` 防 CSRF，无独立 CSRF Cookie。 | `layers/platform/auth` 不引入冗余 JWT 刷新状态机，聚焦跨标签页 `BroadcastChannel` 登出同步与 401 原位重登弹窗（保留表单与审单上下文）。 |
| **视觉与无障碍用户偏好** | `GET /api/v1/me/settings` 已内置 `locale`、`timezone`、`unitSystem`、`reducedMotion`、`themeType`、`themeColor`、`themeColorCustom`、`coloredSidebar`、`sharpAppearanceMode`、`flatAppearanceMode`、`dataSaverMode` 等字段。 | `packages/ui/tokens` 与 `packages/ui/motion-ripple` 直接绑定后端已有偏好字段，实现控制台与未来 C 端跨端一致的主题与动效偏好。 |

---

## 核心设计取舍摘要

1. **移除 Nuxt Bridge，采用 `@nuxt/kit` + Nuxt 4 原生 Layers**：Nuxt Bridge 属于 Nuxt 2 过渡工具，在新立项的 Nuxt 4 工程中无适用场景；装配层全面使用 `@nuxt/kit` 与显式 `extends`。
2. **原生接入 Vite 8 + Rolldown**：Nuxt 4.5+ 已内置 Vite 8（默认 Rolldown 1.0 + Oxc 单通道构建），无需手工覆写实验性 `rolldown-vite`。
3. **Node.js 22 LTS + pnpm + Turborepo 为基线**：开发与生产运行时以 Node 22 LTS 与 pnpm 严格符号链接隔离为准，避免幻影依赖破坏模块边界；同时保持零 Node 私有 API 污染，兼容 Bun 脚本执行与 Nitro `bun` 部署预设。
4. **`@material/web` 核心原语封装与无边框 MD3 美学**：采用持续活跃发布的官方 `@material/web`（`v2.5.0+`，含 `labs/card`、M3 Expressive 与 Lit 3 SSR 修复）作为 `packages/ui/material-adapter/` 的原子组件引擎，按单组件懒注册（禁全量桶导入）；对后台缺失的十万级虚拟滚动表格、命令面板、分栏抽屉等复合控件，以 TanStack Vue Table/Virtual + Reka UI 无障碍原语补齐并统一套用 MD3 表面色阶、`<md-elevation>` 凸浮阴影与 KIRAKIRA 风格涟漪体系。全站遵循 Material Design 3 与 KIRAKIRA 少线条/无边框理念，以表面色差、圆角与凸浮卡片层次替代硬边框与分割线；业务域仅消费 `@dokidoki/ui` 语义组件，严禁裸写 `<md-*>`。
5. **关闭业务域 Layer 全局自动导入**：Nuxt Layers 默认将各层 `components/` 与 `composables/` 注入全局作用域，易导致业务域间绕过 `import` 隐式耦合。方案在每个 `layers/domains/*` 的 `nuxt.config.ts` 中显式关闭目录扫描，把 Nuxt 4 的便利性与 Go 风格的严格物理边界结合起来。
