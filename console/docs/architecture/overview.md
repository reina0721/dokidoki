# 控制台架构总览

[← 文档中心](../README.md) · [管理台已实现清单](../../../backend/docs/plans/console-features-implemented.md) · [管理台待建清单](../../../backend/docs/plans/console-features-unimplemented.md) · [用户前端待建清单](../../../backend/docs/plans/web-features-unimplemented.md)

DokiDoki 管理控制台（`console/`）采用与 Go 后端同源的工程原则——显式契约、单向分层、业务域自治与自动化架构守卫——以专职单包 Nuxt 4、Vue 3、Vite 8（Rolldown）、Nitro 与 TypeScript Strict 工程落地。社区前台未来在独立 `frontend/` 工作区按需立项建设，不在管理控制台内预置多宿主空壳套娃。

---

## 文档目录

| 专题文档 | 覆盖范围 |
|---|---|
| [技术选型校验与业界标杆](stack-and-benchmarks.md) | Nuxt 4、Vite 8 + Rolldown、Nitro、Node 22 LTS / pnpm、单核 Vue + Reka UI 组件架构、状态与虚拟表格/OpenAPI 选型及开源标杆架构取舍。 |
| [工作区结构与扩展协议](workspace-and-extensions.md) | `console/` 单包目录分层、后端 7 大域到控制台治理域的映射、Nuxt 4 自动导入隔离、单域自治结构、静态业务域注册表与版本化跨域槽位协议。 |
| [大体量承载与平台工程底座](scale-and-platform.md) | 十万级后台游标/有界分页、URL 双向同步、虚拟滚动与异步批处理任务、媒体解码器回收、双轨鉴权与 `RequireBearerOnly` 流式隔离、动态 RBAC、五语种 i18n 与脱敏诊断。 |
| [设计系统、空间布局与涟漪交互](design-system-and-motion.md) | `console/ui/` 十层封装边界、零色度纯净表面与 OKLab 原色衍生令牌、无闪烁首帧水合、KIRAKIRA 同源 `vue-directive-ripple` 双平面多波水波纹、昼夜圆形过渡与无障碍键盘流。 |
| [架构守卫与演进闭环](guards-and-roadmap.md) | 单包单向依赖、自动导入隔离、UI 封装、状态边界、五语种对齐、OpenAPI 契约派生与按域懒加载分包的 11 类自动化守卫。 |
| [管理工作台与巡检范围](console-workflows.md) | 7 大业务域全部工作台页面职责、复合权限分流与明暗分屏端到端验收范围。 |

---

## 核心架构拓扑

```mermaid
flowchart TB
    subgraph Entry["Nuxt 4 入口与 Nitro BFF (console/{app,server}/)"]
        App["app/ · 客户端外壳挂载与静态域元数据注册"]
        BFF["server/ · 流式反向代理、High-Sec 提权桥接与首帧水合"]
    end

    subgraph Domains["纵向自治业务域 (console/domains/)"]
        D1["overview · 总览与探针"]
        D2["identity · 账号与 RBAC"]
        D3["site · 配置、存储、审计与更新"]
        D4["moderation / video / community / commerce"]
    end

    subgraph Platform["平台底座层 (console/platform/)"]
        Shell["shell · 控制台外壳、静态域注册表与懒加载槽位宿主"]
        Auth["auth · 会话、RBAC 门控与 High-Sec/Passkey 提权"]
        Data["data · Query 缓存、分页 URL 双向同步与批处理"]
        I18n["i18n · import.meta.glob 五语种与错误码本地化"]
    end

    subgraph Foundation["设计系统与契约底座 (console/{sdk,ui}/)"]
        SDK["sdk/ · OpenAPI 3.1 派生类型、扩展协议与 ofetch 客户端"]
        UI["ui/ · 10 层 MD3/OKLab 令牌、v-ripple 与语义组件"]
    end

    subgraph Backend["Go 后端服务 (backend/)"]
        API["server · /api/v1、/healthz、/readyz"]
    end

    App --> Domains
    App --> Platform
    Domains --> Platform
    Domains --> SDK
    Domains --> UI
    Platform --> SDK
    Platform --> UI
    BFF --> SDK
    BFF --> UI
    BFF --> API
```

---

## 与后端契约的对齐关系

| 维度 | 后端契约事实 | 控制台架构落点 |
|---|---|---|
| **业务规模与域边界** | 63 个业务扩展叶分布于 7 大域（`identity`、`community`、`library`、`video`、`site`、`realtime`、`commerce`），装配 56 个动态配置命名空间与 `admin.*` 逻辑权限码。 | 控制台按治理职责划分为 `overview`、`identity`、`site`、`moderation`、`video`、`community`、`commerce` 7 个自治目录；`library` 当前无管理端 HTTP 路由，不建空域。 |
| **高敏 `RequireBearerOnly` 隔离** | 密钥只读（`site/secrets`）、安全审计检索导出（`site/auditquery`）、系统更新与数据浏览器（`site/systemupdate`、`site/runtimeconfig`）及金融调账结算（`commerce/monetization`）强制校验短期提权 `Authorization: Bearer` 令牌并拒收 Cookie 与 PAT。 | 后端 `POST /api/v1/auth/elevate` 与 Passkey 提权端点签发 15 分钟短期提权令牌；`console/server/` Nitro BFF 使用 AES-256-GCM 在服务端加密托管并流式注入上游请求，原始 Bearer 令牌永不暴露给浏览器 JS。 |
| **登录态与自身权限查询** | `GET /api/v1/auth/session` 返回身份主体，`GET /api/v1/me/permissions` 返回当前交互式会话展开排序后的全部生效角色与 `admin.*` 权限码。 | `console/platform/auth` 在登录与会话恢复时拉取权限码集合，驱动侧栏导航、命令面板、路由中间件与高危动作按钮门控。 |
| **OpenAPI 3.1 单一结构真源** | `extcatalog openapi -profile serverfull` 导出统一 `backend/.cache/final-openapi.yaml`，覆盖标准信封 `{ data, meta }`、裸探针 `{ status }` 与流式导出。 | `console/sdk/generated/openapi.d.ts` 由 `pnpm run sync:openapi` 生成；7 大业务域与 `platform/auth` 全部从 `components['schemas']` 编译期派生类型，禁止手抄影子 DTO。 |
| **会话与同源防线** | 管理台浏览器交互使用 30 天 `HttpOnly; Secure; SameSite=Lax` `dokidoki_session` Cookie，写请求校验同源 `Origin` 与 `Sec-Fetch-Site`。 | `console/platform/auth` 通过 `BroadcastChannel` 同步多标签页登出态，401 触发原位模态重登弹窗保留审单与编辑现场，提权成功后自动重拉待决高敏查询。 |
| **视觉与无障碍用户偏好** | `GET/PATCH /api/v1/me/settings` 提供 `locale`、`timezone`、`unitSystem`、`reducedMotion`、`themeType`、`themeColor`、`themeColorCustom`、`coloredSidebar`、`sharpAppearanceMode`、`flatAppearanceMode`、`dataSaverMode`。 | `console/ui/tokens` 与 `console/platform/auth` 三层偏好状态机双向同步账户漫游偏好与本机工作台令牌，由 `server/plugins/theme-hydration.ts` 首帧零闪烁注入。 |

---

## 核心工程取舍

1. **单包扁平分层替代多包 Monorepo 套娃**：管理控制台作为单一职责前端应用，直接在 `console/` 单包内通过 `ui <- sdk <- platform <- domains/* <- app/server` 目录边界与 `dependency-cruiser` 强制单向无环，省去 `pnpm-workspace.yaml`、Turborepo 与多子包编译链开销。
2. **原生接入 Nuxt 4 + Vite 8（Rolldown）**：直接利用 Nuxt 4.7+ 内置 Vite 8（Rolldown + Oxc）与路由/异步组件自然分包，静态导航元数据保持极轻首屏，业务域页面与跨域插槽组件按需懒加载。
3. **Node.js 22 LTS + pnpm 严格依赖隔离**：使用 pnpm 严格非扁平 `node_modules` 拦截幽灵依赖；Nitro BFF 运行期直读 `process.env.DOKIDOKI_BACKEND_ORIGIN` 等环境变量并采用非特权 `node` 容器身份运行，实现一次构建跨环境部署。
4. **单核 Vue Light DOM + Reka UI 设计系统**：`console/ui/` 基于纯 Vue Light DOM、Reka UI 无头无障碍原语、TanStack Table/Virtual 与 KIRAKIRA 同源 `vue-directive-ripple` 构建紧凑桌面控件体系，依靠零色度中性表面明度差塑造层次，零 `@material/web` Shadow DOM 双轨摩擦。
5. **关闭全局自动导入**：`console/nuxt.config.ts` 显式声明 `components: []` 与 `imports: { scan: false }`，所有跨层引用均通过显式 `import` 接受 TypeScript、ESLint 与 `dependency-cruiser` 静态审查。
