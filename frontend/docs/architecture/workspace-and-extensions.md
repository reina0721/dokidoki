# 工作区结构、微内核与扩展协议

[← 上一篇：技术选型校验与业界标杆](stack-and-benchmarks.md) · [架构设计总索引](overview.md) · [下一篇：大体量承载与平台工程底座 →](scale-and-platform.md)

前端以仓库根部 `frontend/` 作为独立 Monorepo 工作区（与 `backend/` 平级），借由 pnpm Workspace 的严格依赖隔离、Nuxt 4 显式 Layer 装配与纯 TypeScript 微内核，复刻后端「单向依赖、单叶自治、物理可删」的架构属性，同时保持贴合前端直觉的精简心智模型。

---

## 工作区目录结构与演进分层

下表区分「一期落地」与「远期按需启用」路径；标为远期演进的目录在一期**不创建空目录**，仅在 `packages/contracts` 预留协议类型：

```text
frontend/                                  # 前端独立 Workspace（pnpm workspace + Turborepo + Node 22 LTS）
├── apps/                                  # 薄交付宿主（仅负责 Nuxt 4 装配入口、extends 选集与 Nitro BFF，不堆业务）
│   ├── console/                           # 【一期落地】管理控制台宿主（标准 Nuxt 4 结构）
│   │   ├── app/                           #   宿主入口（app.vue、error.vue、app.config.ts、assets/main.css）
│   │   ├── server/                        #   Nitro BFF 层（/api 反向代理、High-Sec 提权桥接、探针聚合与 render:html 首帧偏好脚本注入插件）
│   │   ├── shared/                        #   宿主级前后端同构类型（BFF 错误/探针聚合类型）
│   │   └── nuxt.config.ts                 #   显式 extends 所选 platform/domains layers、挂载 @dokidoki/nuxt-kit
│   └── web/                               # 【远期演进 · 一期不建目录】社区前台宿主，复用 packages/* 与 platform/{auth,data,i18n}
│
├── packages/                              # 框架无关或跨宿主共享包（以 package.json exports 锁死公开表面）
│   ├── kernel/                            # 【一期落地】极简纯 TS 微内核（零 Vue/Nuxt 依赖：注册表、拓扑/版本校验、槽位引擎、故障隔离、诊断快照）
│   ├── contracts/                         # 【一期落地】纯协议与类型包（ExtensionManifest、槽位/贡献点协议、Go Envelope/Error 语义码、EntityRef、上传与实时通道契约）
│   ├── config/                            # 【一期落地】分层配置底座（构建期/运行时 runtimeConfig Schema 校验、动态站点配置与特性开关消费）
│   ├── api-sdk/                           # 【一期落地】OpenAPI 3.1 生成类型 + 统一 ofetch 传输层（解包、单飞去重、取消、429 退避、流式下载校验）
│   ├── ui/                                # 【一期落地】自有 MD3 设计系统（业务域唯一 UI 入口，彻底隔离底层组件原语）
│   │   ├── tokens/                        #   MD3 Tonal Palette、无边框表面阶梯、紧凑密度标尺、无闪烁主题引擎与零依赖 @dokidoki/ui/boot-script 子路径
│   │   ├── motion-ripple/                 #   KIRAKIRA _eases.scss 缓动曲线与 vue-directive-ripple 单轨水波纹封装层
│   │   ├── material-adapter/              #   @material/web@2.5.0+ 单组件按需懒注册封装、Custom Elements 桥接与缺口隔离
│   │   ├── overlays-adapter/              #   仅补齐 @material/web 缺失的高级浮层无障碍原语（Reka UI）与虚拟表格引擎
│   │   └── components/                    #   语义化基础组件 + 凸浮卡片 + 高密度后台复合控件（虚拟滚动 DataTable、⌘K 命令面板、批量任务条、FilterBar）
│   ├── nuxt-kit/                          # 【一期落地】基于 @nuxt/kit 的装配模块（静态校验扩展清单、注入 md-* Custom Elements 编译配置、域级 i18n 与按域分包）
│   └── media-realtime/                    # 【远期演进 · 一期不建目录】TUS 1.0.0 / 分片上传队列与 WS/SSE 实时通道运行时引擎
│
├── layers/                                # Nuxt 4 原生 Layers（置于工作区根部而非 apps/*/layers，避免无序自动加载）
│   ├── platform/                          # 跨业务域平台层（严禁反向依赖 layers/domains/*）
│   │   ├── shell/                         #   【一期落地 · Console 专用】紧凑控制台外壳（可折叠分组侧栏、Inset 圆角画布、顶栏、⌘K 宿主、槽位渲染器）
│   │   ├── auth/                          #   【一期落地 · 跨宿主共享】单 Cookie 会话同步、动态 RBAC 守卫、High-Sec 提权门控、高危二次确认
│   │   ├── data/                          #   【一期落地 · 跨宿主共享】TanStack Vue Query 封装、游标/有界分页 URL 同步、批量异步任务控制器、错误边界
│   │   └── i18n/                          #   【一期落地 · 跨宿主共享】贡献式五语种多语言底座与后端语义错误码本地化
│   └── domains/                           # 纵向自治业务域 Layer（只能单向依赖 platform/* 与 packages/*，域间零直接导入）
│       ├── overview/                      #   【一期落地】总览仪表盘、服务探针状态条（/healthz /readyz）与各域 KPI 聚合宿主
│       ├── identity/                      #   【一期落地】用户目录与资料审批、阶梯禁言封禁、RBAC 角色权限、邀请码、认证徽章与装扮
│       ├── site/                          #   【二期落地】49 命名空间动态配置、多存储拓扑/探测/热切/迁移、特性开关、审计日志、密钥与自更新、运营位
│       ├── moderation/                    #   【三期落地】多模态审单工作台（防撞单租约锁 + 快捷键）、敏感词、举报/申诉/风纪众裁与风控
│       ├── video/                         #   【三期落地】视频先审后发、评论/弹幕巡查、多语言标签归并与转码任务检视
│       ├── community/                     #   【按需落地】图文/专栏/圈子/话题/发现分区/搜索/成长题库/靓号/百科/开放平台治理
│       └── commerce/                      #   【按需落地】VIP 权益、装扮商城、商单推广与财务清结算（含 4 条 RequireBearerOnly 写接口）
│
├── internal/                              # 内部工程基础设施（参考 Vben v5 / Directus）
│   ├── tsconfig/                          # base / package / nuxt-app / nuxt-server / shared 五份严格配置
│   ├── lint-config/                       # Oxlint + ESLint Flat Config + Stylelint + 架构边界规则
│   └── scripts/                           # OpenAPI 类型同步、扩展清单校验、MD3 Token/缓动生成脚本
│
├── tests/
│   ├── arch/                              # 自动化架构守卫与物理删域/替换适配器验收测试
│   └── e2e/                               # Playwright 控制台核心链路端到端测试
├── docs/                                  # Phase 0 建仓后承接本系列设计文档（同步纳入 doccheck 治理）
├── pnpm-workspace.yaml
├── turbo.json
├── package.json
└── AGENTS.md                              # 给后续 Agent 的前端目录导航、依赖边界与验证命令
```

### 后端七大域到控制台业务域的映射说明

后端 64 个业务叶按领域分组为 7 大类，控制台按运维治理工作流而非后端包名做适度内聚：

1. **补入 `commerce` 域**：后端 `domains/commerce/{monetization,storefront,promotions}` 已有 16 条管理接口（含 4 条高敏 `RequireBearerOnly` 钱包与激励结算接口），在控制台作为独立业务域挂接，防止财务权限与普通运营混杂。
2. **独立 `moderation` 域**：后端 `community/moderation`（22 条管理接口）与 `community/riskcontrol`（5 条管理接口）服务于跨视频、图文、专栏、评论的高吞吐专职审核团队，单独成域便于按需隔离路由与大体积审单快捷键/多媒体预览分包。
3. **不预建空 `library` 域**：核查后端全部 925 条路由后，确认 `domains/library/*`（`assets`/`mediaedge`/`favorites`/`history`/`bookmarks`）当前存在 **0 条** `/api/v1/admin/*` 接口。待后续后端新增媒体库治理接口时，再新增 `layers/domains/library/`。
4. **交付产物路径**：Nuxt 4 + Nitro 构建产物默认输出至 `apps/console/.output/`（自包含服务端与静态资源），不在工作区根目录堆叠全局 `dist/`；打包归档由 CI 或发布脚本统一消费 `.output/`。

---

## 单向依赖图与 Nuxt 4 自动导入隔离

### 严格单向依赖矩阵

```mermaid
flowchart LR
    App["apps/*"] --> Dom["layers/domains/*"]
    App --> Plat["layers/platform/*"]
    App --> Pkg["packages/*"]
    Dom --> Plat
    Dom --> Pkg
    Plat --> Pkg
    Kit["packages/nuxt-kit"] --> Contracts["packages/contracts"]
    SDK["packages/api-sdk"] --> Contracts
    Cfg["packages/config"] --> Contracts
    UI["packages/ui"] --> Contracts
    Contracts --> Kernel["packages/kernel"]
```

| 源层级 | 允许依赖 | 禁止依赖 |
|---|---|---|
| `packages/kernel` | 仅标准 TypeScript / Web 标准原语 | 任何 Vue、Nuxt、UI、业务协议、外部框架 |
| `packages/contracts` | `packages/kernel` 公开类型 | 任何 Vue/Nuxt 运行时、API 实现、业务域 |
| `packages/{config,api-sdk,ui,nuxt-kit}` | `packages/contracts`、`packages/kernel` 及各自封装的私有第三方库 | `layers/*`、`apps/*`；其中 `ui` 不依赖 `api-sdk` |
| `layers/platform/*` | `packages/*` 及同层更低阶平台层（`shell` → `auth`/`data`/`i18n`，禁止环依赖） | `layers/domains/*`、`apps/*` |
| `layers/domains/<A>` | `layers/platform/*`、`packages/*` | **任何其他 `layers/domains/<B>`**、`apps/*`、直接导入底层 UI 原语（`reka-ui` / `@material/web` / `vue-directive-ripple`） |
| `apps/<host>` | 显式声明在 `nuxt.config.ts` 的 `layers/*` 与 `packages/*` | 直接编写业务页面或绕过 `packages/api-sdk` 裸发请求 |

### 关闭 Nuxt 4 业务域全局自动导入

Nuxt 4 Layers 默认具备两项「隐式全局共享」行为：其一是 `<app>/layers/` 目录自动按字母序加载，其二是所有 extended Layer 下的 `app/components/` 与 `app/composables/` 会自动注册进全局自动导入表——如果不加约束，`layers/domains/community` 无需写任何 `import` 语句即可直接渲染 `layers/domains/video` 的内部组件，绕过 ESLint 与 `dependency-cruiser` 静态检查。

方案采用双重收口彻底关闭这一漏洞：

1. **显式选集（对应后端 `profile.json`）**：将 `layers/` 置于 `frontend/layers/`（`apps/console/` 之外），Nuxt 不会自动扫描。宿主必须在 `apps/console/nuxt.config.ts` 的 `extends` 数组中显式列出启用的工作区包名（如 `'@dokidoki/layer-shell'`、`'@dokidoki/domain-overview'`、`'@dokidoki/domain-identity'`），顺序完全确定。
2. **业务域关闭全局扫描**：每个 `layers/domains/<domain>/nuxt.config.ts` 固定声明关闭本域组件与组合式函数的全局自动导入，域内文件通过相对路径或本域别名（`#domain-<name>/*`）显式导入，平台层与 `@dokidoki/ui` 仍可保持清晰导入体验：

```ts
// layers/domains/video/nuxt.config.ts
export default defineNuxtConfig({
  // 禁止将本域私有组件与组合式函数泄露到全局 Nuxt 自动导入命名空间
  components: [],
  imports: {
    scan: false,
  },
})
```

---

## 单个业务域的细颗粒度分形结构

遵循「简 + 扩展」的分形自治原则：复杂治理域按职责展开，简单域按需裁剪，**绝不为了凑目录形式保留空目录或样板空文件**。

### 复杂业务域标准结构（以 `layers/domains/video/` 为例）

```text
layers/domains/video/
├── package.json                           # name: "@dokidoki/domain-video", 仅声明对 platform/* 与 packages/* 的依赖
├── nuxt.config.ts                         # 极薄 Layer 配置（仅关闭自动导入与声明本域私有别名，不修改全局配置）
├── extension.manifest.ts                  # 扩展唯一声明入口（id、version、hosts、permissions、contributions 懒引用）
├── contributions/                         # 声明式控制反转贡献（纯数据或异步懒工厂，严禁侵入 shell 或他域）
│   ├── nav.ts                             #   向侧栏导航贡献分组、菜单项、图标、权重与所需 RBAC 权限码
│   ├── commands.ts                        #   向全局 ⌘K 命令面板贡献快捷跳转与治理动作
│   ├── widgets.ts                         #   向总览仪表盘贡献 KPI 卡片或待审队列计数微件（异步懒加载）
│   └── slots.ts                           #   向他域暴露的带版本 ExtensionPoint 挂载组件（如向用户详情页挂载投稿视频 Tab）
├── app/                                   # 域内自治前端实现（按路由与槽位自动切分独立异步 Chunk）
│   ├── pages/                             #   路由页面（如 /videos/review、/videos/index）
│   ├── components/                        #   域私有组件（仅消费 @dokidoki/ui，严禁裸写 <md-*> 或直引 reka-ui）
│   ├── composables/                       #   Query/Mutation、游标分页、虚拟滚动、批量审单逻辑（仅经 api-sdk 与 platform/data）
│   └── stores/                            #   【可选】仅存域内跨组件临时 UI 态（严禁缓存服务端实体数据）
├── locales/                               # 域自治五语种词条（en / zh-Hans / zh-Hant / ja / ko.json，键强制以 video.* 开头）
├── shared/                                # 【可选】域内同构纯类型、Zod 表单校验 Schema 与领域枚举常量
├── server/                                # 【可选】仅在该域确有专属 Nitro BFF 聚合逻辑时存在
└── tests/                                 # 域独立单测、贡献契约测试与组件测试
```

### 简单域极简裁剪示例（以 `layers/domains/overview/` 为例）

简单域无需建立 `stores/`、`server/`、`shared/` 或 `contributions/slots.ts`，只保留实际使用的文件：

```text
layers/domains/overview/
├── package.json
├── nuxt.config.ts
├── extension.manifest.ts                  # 仅声明 nav.ts 与 overview 自身提供的槽位定义
├── contributions/
│   └── nav.ts
├── app/
│   ├── pages/index.vue                    # 渲染 /healthz /readyz 探针状态条 + 托管 overview.kpi.cards@1 槽位
│   └── components/ProbeStatusStrip.vue
├── locales/
│   ├── en.json
│   ├── zh-Hans.json
│   ├── zh-Hant.json
│   ├── ja.json
│   └── ko.json
└── tests/
    └── overview.spec.ts
```

---

## 微内核、契约与构建期装配机制

### 1. `@dokidoki/kernel`：极简纯 TypeScript 微内核

`@dokidoki/kernel` 对标后端 `backend/kernel` 的纯洁性：零 Vue、零 Nuxt、零 DOM/浏览器全局假设（可同时在 Node/SSR、浏览器与 Vitest 中独立运行）。仅保留四项核心原语：

1. **扩展注册表与依赖校验（`ExtensionRegistry`）**：按 `manifest.id` 去重注册，基于 `requiresCapabilities` 执行确定性拓扑排序与环检测（Kahn 算法，与输入顺序无关），在应用挂载前识别缺失能力或版本冲突。
2. **带版本的槽位引擎（`ExtensionPointEngine`）**：按 `<pointId>@<major>` 管理 `ExtensionPoint` 定义与贡献项，按 `priority` + 稳定 `contributionId` 排序输出只读快照；支持动态权限谓词过滤（结合 `auth` 传入的权限检查函数）。
3. **资源生命周期与故障隔离（`KernelHost`）**：管理扩展级 `setup()` 与逆序 `dispose()` 清理钩子（用于释放 `BroadcastChannel`、定时轮询或实时订阅）；单扩展初始化或渲染失败时将其状态标记为 `degraded` 并记录错误摘要，绝不阻断宿主与其他扩展运行。
4. **只读诊断快照（`getDiagnosticsSnapshot()`）**：返回已加载扩展清单、版本、槽位绑定图谱、降级原因与只读状态，不含任何令牌、Cookie 或用户输入。

### 2. `@dokidoki/contracts`：核心契约接口草图

```ts
// packages/contracts/src/extension.ts
export type HostProfile = 'console' | 'web'

/** 跨实体统一寻址引用，用于域间语义跳转与只读槽位上下文 */
export type EntityRef =
  | { kind: 'account'; accountId: string; uid: number }
  | { kind: 'video'; videoUuid: string; videoId?: number; shortCode?: string }
  | { kind: 'comment'; commentId: string; targetType: string; targetRef: string }
  | { kind: 'moderation_case'; caseId: string; targetType: string; targetRef: string }
  | { kind: 'audit_log'; id: string; correlationId: string }

/** 权限门控声明：与后端 67 个 admin.* 逻辑权限码保持 1:1 一致 */
export interface PermissionRequirement {
  /** 全部满足 */
  allOf?: readonly string[]
  /** 任一满足 */
  anyOf?: readonly string[]
  /** 是否涉及 RequireBearerOnly 高敏通道（用于 UI 展示提权角标） */
  requiresHighSec?: boolean
}

export interface ExtensionManifest {
  readonly id: string                        // 如 "domain.video"
  readonly version: string                   // SemVer，如 "1.0.0"
  readonly hosts: readonly HostProfile[]     // 允许装配的宿主白名单
  readonly permissions?: PermissionRequirement
  readonly requiresCapabilities?: readonly `${string}@${number}`[]
  readonly providesCapabilities?: readonly `${string}@${number}`[]
  readonly contributions?: {
    readonly nav?: () => Promise<readonly NavContribution[]>
    readonly commands?: () => Promise<readonly CommandContribution[]>
    readonly widgets?: () => Promise<readonly DashboardWidgetContribution[]>
    readonly slots?: () => Promise<readonly SlotContribution[]>
  }
}

/** 左侧分组导航贡献（完全控制反转，shell 不写死任何业务菜单） */
export interface NavContribution {
  readonly id: string
  readonly group: 'workspace' | 'content' | 'community' | 'operations' | 'system'
  readonly labelKey: string                  // 强制以 <domain>.* 开头
  readonly icon: string
  readonly to: string
  readonly order: number
  readonly permissions?: PermissionRequirement
  /** 可选异步角标提供器（如待审计数），仅在具备权限且侧栏可见时低频轮询 */
  readonly badgeSource?: () => Promise<{ count: number; tone?: 'neutral' | 'warning' | 'danger' }>
}

/** 带版本号的 UI 扩展槽定义 */
export interface ExtensionPointDefinition<TContext extends Record<string, unknown>> {
  readonly id: `${string}@${number}`         // 如 "identity.user-detail.tabs@1"
  readonly description: string
  readonly owner: string
  /** 仅用于 TypeScript 编译期上下文类型锚定 */
  readonly __contextType?: Readonly<TContext>
}

export interface SlotContribution<TPointId extends `${string}@${number}` = `${string}@${number}`> {
  readonly id: string
  readonly pointId: TPointId
  readonly order: number
  readonly titleKey?: string
  readonly permissions?: PermissionRequirement
  /** 强制异步懒加载，确保贡献组件按域独立分包，不打入宿主首屏 */
  readonly component: () => Promise<{ default: unknown }>
  /** 可选上下文匹配谓词（纯函数，不得产生副作用） */
  readonly when?: (ctx: Readonly<Record<string, unknown>>) => boolean
}
```

### 3. `@dokidoki/nuxt-kit`：构建期静态校验与虚拟装配（对应后端 `extcatalog`）

前端不靠运行期扫描文件夹发现插件，而由 `@dokidoki/nuxt-kit` 模块在 Nuxt 构建准备期完成静态校验并生成虚拟模块 `#dokidoki/extensions`：

1. **枚举生效层**：调用 `@nuxt/kit` 的 `getLayerDirectories()` 获取当前宿主 `extends` 中实际启用的全部 Layer 根目录。
2. **静态校验清单**：检测每个 `layers/domains/*` 是否包含合法 `extension.manifest.ts`，验证 `hosts` 包含当前宿主 Profile、无重复 `id`、无缺失必需能力、无循环依赖，校验失败直接中断构建并输出精确归属诊断。
3. **生成强类型虚拟注册表**：通过 `addTemplate()` 生成 `#dokidoki/extensions.mjs` 与 `#dokidoki/extensions.d.ts`，仅导入当前已启用域的清单入口与异步懒工厂，实现 **移除一行 `extends` 即从产物中 100% 剔除该域路由、组件、贡献与多语言词条**。
4. **生成域自治 i18n 懒加载映射与开发态热刷新**：收集已启用域下的 `locales/<lang>.json` 路径，按域与语种拆分为独立异步 Chunk，避免首屏下载未访问域或未启用语种的译文包；开发态通过 `builder:watch` 监听各层 `locales/` 目录的增删事件并调用 `updateTemplates()` 即时刷新 `#dokidoki/extensions`，同时按 SHA-256 内容哈希监听模块源码目录，避免容器同步刷新 `mtime` 触发多余软重启。
5. **注入 Custom Elements 配置与 Vite 8 / Rolldown 按域分包策略**：自动配置 Vue 编译器的 `isCustomElement: (tag) => tag.startsWith('md-')`，并通过 Vite 8 / Rolldown `advancedChunks` 规则将共享基建、`@material/web` 原子包与每个 `layers/domains/<name>` 切分为独立 Chunk 组，保证首屏只加载 `shell + auth + overview`。

---

## 跨域协作协议与物理可删性验证

当两个业务域需要协作时，**禁止任何形式的跨 `layers/domains/*` 文件导入**，统一通过以下两类零耦合机制解决：

### 机制 A：语义路由与纯实体引用（跳转联动）

场景：在 `moderation` 或 `community` 的举报工单页，点击「查看原视频」或「定位到该用户封禁面板」。

- `packages/contracts` 维护纯数据型**语义导航解析器契约**（`SemanticTargetResolver`）：目标域在自身清单注册对某 `EntityRef.kind` 的跳转路由模板（如 `video` 域注册 `video → /videos/:videoUuid`，`identity` 域注册 `account → /identity/users/:uid`）。
- 发起域仅调用平台层 `useEntityNavigator().resolve(entityRef)`：
  - 若目标域已启用，返回合法站内路由并高亮可点击链接；
  - 若目标域已被从 `extends` 中移除，返回 `null`，界面自动降级为只读实体编号展示（如 `UID #10042` / `videoUuid` 可复制徽章），零死链、零 404 崩溃。

### 机制 B：带版本号的 UI `ExtensionPoint` 槽位挂载（嵌入式聚合）

场景：在 `identity` 域的用户详情抽屉/页面中，展示该用户的「投稿视频列表」Tab（由 `video` 域提供）和「违规处罚与申诉记录」Tab（由 `moderation` 域提供）。

```mermaid
sequenceDiagram
    participant Identity as layers/domains/identity (宿主页面)
    participant Slot as layers/platform/shell (DkExtensionSlot)
    participant Kernel as packages/kernel (SlotEngine)
    participant Auth as layers/platform/auth (RBAC)
    participant Video as layers/domains/video (贡献组件 · 懒分包)

    Identity->>Slot: 渲染 pointId="identity.user-detail.tabs@1"<br/>传入只读 context={ accountId, uid }
    Slot->>Kernel: 查询该槽位已注册贡献列表
    Kernel->>Auth: 过滤当前操作员具备权限的贡献项
    Auth-->>Slot: 返回可见贡献元信息（标题、排序、懒加载器）
    Note over Slot,Video: 仅当操作员切到「Ta 的投稿视频」Tab 时触发动态 import()
    Slot->>Video: 懒加载挂载，外包独立 ErrorBoundary + Suspense
    Video-->>Identity: 仅通过只读 context 拉取数据，零反向状态侵入
```

- **单向契约归属**：`identity.user-detail.tabs@1` 的 `ExtensionPointDefinition` 与只读上下文类型 `UserDetailSlotContext` 定义在 `packages/contracts/src/slots/identity.ts`（或由 `contracts` 统一版本演进）。`identity` 只依赖 `contracts` 与 `shell` 的 `<DkExtensionSlot>`；`video` 也只依赖 `contracts`，在自身 `contributions/slots.ts` 注册贡献项。
- **物理移除验证**：将 `layers/domains/video` 从 `apps/console/nuxt.config.ts` 的 `extends` 删除后：
  - `identity` 用户的详情页编译、类型检查与运行均零报错；
  - 左侧导航自动消失「视频治理」菜单，`⌘K` 命令面板自动移除视频命令，总览仪表盘自动移除视频待审 KPI 卡，用户详情页自动不渲染「Ta 的投稿视频」Tab；
  - 生产构建产物中零字节 `domain-video` 代码与词条残留。
