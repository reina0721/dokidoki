# 工作区结构与扩展协议

[← 上一篇：技术选型校验与业界标杆](stack-and-benchmarks.md) · [架构总览](overview.md) · [下一篇：大体量承载与平台工程底座 →](scale-and-platform.md)

管理控制台以仓库根部 `console/` 作为独立单包 Nuxt 4 工程（与 `backend/` 平级），通过严格的单向目录分层（`ui <- sdk <- platform <- domains/* <- app/server`）、轻量静态业务域注册表（`platform/shell/registry.ts`）与 `dependency-cruiser` / ESLint / Vitest 架构守卫，保持零工作区套娃开销与业务域严格隔离。

---

## 工作区目录结构

```text
console/                                   # 专职单包 Nuxt 4 管理控制台（Node 22 LTS + pnpm 12）
├── app/                                   # Nuxt 4 客户端入口（app.vue、error.vue、assets/main.css、00-kernel.client.ts）
├── server/                                # Nitro BFF 层（流式反向代理、AES-256-GCM High-Sec 提权桥接、healthz、robots.txt 与首帧偏好注入）
├── ui/                                    # 10 层桌面级设计系统（零网络/业务依赖）
│   ├── tokens/                            #   OKLab 色彩衍生、无边框表面阶梯、桌面紧凑几何标尺与 boot-script.ts 首帧水合脚本
│   ├── motion/ & motion-ripple/           #   KIRAKIRA 缓动曲线、昼夜圆形 View Transition 与双平面多波水波纹封装层
│   ├── overlays-adapter/                  #   Reka UI 无头无障碍原语、焦点模态协调与 TanStack 虚拟表格适配层
│   └── components/                        #   语义化基础与复合控件（虚拟滚动 DataTable、⌘K 命令面板、分栏审单与设置中心原语）
├── sdk/                                   # OpenAPI 3.1 生成类型（generated/openapi.d.ts）、扩展协议类型、ofetch 传输层与配置校验
├── platform/                              # 跨业务域平台层（严禁反向依赖 domains/*、app/ 或 server/）
│   ├── auth/                              #   单 Cookie 会话同步、动态 RBAC 守卫、High-Sec 与 Passkey 二次提权、三层偏好同步
│   ├── data/                              #   TanStack Vue Query 封装、游标/有界分页 URL 双向同步、批量异步任务控制器
│   ├── i18n/                              #   基于 import.meta.glob 的五语种多语言底座与语义错误码本地化
│   └── shell/                             #   紧凑控制台外壳、7 分区 /settings/[section]、静态域注册表 registry.ts 与懒加载槽位渲染器
├── domains/                               # 纵向自治业务域（单向依赖 platform/*、sdk/ 与 ui/，域间零直接导入）
│   ├── overview/                          #   总览仪表盘、服务探针状态条与 BI 趋势留存报表
│   ├── identity/                          #   用户目录、资料审批、阶梯禁言封禁、RBAC 角色权限（High-Sec 门控）、邀请码、装扮与徽章
│   ├── site/                              #   动态配置、多存储拓扑/热切/迁移/备份、特性开关、审计日志、密钥、SSE 自更新与运营位
│   ├── moderation/                        #   多模态审单工作台、敏感词、举报/申诉/风纪众裁、版权与风控
│   ├── video/                             #   视频审核、评论/弹幕巡查与多语言标签归并
│   ├── community/                         #   图文/专栏/视觉作品/问答/百科/发现分区/圈子/话题/搜索/成长/靓号/游乐场/开放平台治理
│   └── commerce/                          #   VIP 权益、装扮商城、商单资金仲裁与财务清结算
├── internal/
│   ├── lint-config/                       #   Oxlint + ESLint Flat Config + dependency-cruiser 单向边界配置
│   └── scripts/                           #   OpenAPI 3.1 类型同步与漂移检查脚本（sync-openapi.mjs）
├── tests/
│   ├── arch/                              #   11 类负向对照自动化架构守卫
│   └── e2e/                               #   Playwright 控制台交互、布局与无障碍端到端测试
├── nuxt.config.ts                         # 单一 Nuxt 4 配置（ssr: false、pages:extend 域路由注册、按需代码分包、关闭全局自动导入）
├── Dockerfile                             # 多阶段非特权 Node 22 Alpine 生产镜像构建定义
├── vitest.config.ts
├── playwright.config.ts
├── tsconfig.json
└── package.json                           # @dokidoki/console 单包清单
```

### 后端七大域到控制台治理域的映射

后端 63 个业务叶按领域分组为 7 大类，控制台按运维治理工作流而非后端包名做内聚划分：

1. **独立 `commerce` 域**：承接后端 `domains/commerce/{monetization,storefront,promotions}` 的商城目录、商单托管资金仲裁与高敏 `RequireBearerOnly` 钱包调账/激励结算界面，使财务权限与普通社区运营物理隔离。
2. **独立 `moderation` 域**：聚合后端 `community/moderation`、`community/riskcontrol` 与 `community/studio`（版权 DMCA/换源）审单工作流，把高频快捷键审单与多媒体预览分包独立出来。
3. **不预建空 `library` 域**：后端 `domains/library/*` 当前无 `/api/v1/admin/*` 管理端路由，遵循零空壳原则不建空目录。
4. **单一构建产物**：`pnpm run build` 直接输出自包含 Nitro 服务端与前端静态资源至 `console/.output/`。

---

## 单向依赖矩阵与自动导入隔离

### 严格单向分层

```mermaid
flowchart LR
    Entry["app/ & server/"] --> Dom["domains/*"]
    Entry --> Plat["platform/*"]
    Entry --> SDK["sdk/"]
    Entry --> UI["ui/"]
    Dom --> Plat
    Dom --> SDK
    Dom --> UI
    Plat --> SDK
    Plat --> UI
```

| 源目录 | 允许依赖 | 禁止依赖 |
|---|---|---|
| `ui/` | Vue、自封装的无头原语（`reka-ui`、`@tanstack/vue-table`、`@tanstack/vue-virtual`、`vue-directive-ripple`）与 Web 标准 API | `sdk/`、`platform/*`、`domains/*`、`app/`、`server/` 或任何业务/网络请求 |
| `sdk/` | `ofetch`、纯 TypeScript 类型与生成产物 `sdk/generated/openapi.d.ts` | `ui/`、`platform/*`、`domains/*`、`app/`、`server/`、`vue`、`nuxt` |
| `platform/*` | `sdk/`、`ui/` 及更低阶平台子模块（`shell` → `auth`/`data`/`i18n`，无环） | `domains/*`、`app/`、`server/` |
| `domains/<A>` | `platform/*`、`sdk/`、`ui/` | **任何其他 `domains/<B>`**、`app/`、`server/`，以及绕过 `ui/` 直接导入 `reka-ui`、`vue-directive-ripple` 或 `@tanstack/vue-table` |
| `app/` & `server/` | 按职责组合 `domains/*`（静态清单与路由）、`platform/*`、`sdk/`、`ui/` | 在 `app/` 内直接堆砌具体业务页面或绕过 `sdk/` 裸调管理接口 |

### 关闭 Nuxt 4 全局自动导入

Nuxt 默认会扫描组件与组合式函数注入全局命名空间，容易让业务域在不写 `import` 的情况下隐式耦合他域符号。`console/nuxt.config.ts` 显式关闭全局扫描：

```ts
export default defineNuxtConfig({
  components: [],
  imports: {
    scan: false,
  },
})
```

同时支持通过环境变量 `DOKIDOKI_EXCLUDE_DOMAINS`（逗号分隔域名）在路由注册与域清单引导时同步裁剪指定业务域。

---

## 单业务域自治结构

复杂业务域按职责展开，简单域只保留实际消费的文件，不保留空目录：

```text
console/domains/video/
├── extension.manifest.ts                  # 轻量静态域清单（id、permissions、静态 nav/commands 元数据与懒加载 widgets/slots 引用）
├── contributions/                         # 控制反转贡献（导航项、命令面板项与异步组件懒加载工厂，零同步拉取重型页面依赖）
├── api/ 或 types/                         # 从 ~/sdk OpenAPI components['schemas'] 编译期派生的领域 API 封装
├── composables/                           # Query/Mutation、URL 分页与审单交互逻辑
├── components/                            # 本域私有业务组件（仅消费 ~/ui 语义控件）
├── pages/                                 # 本域路由页面（由 nuxt.config.ts pages:extend 按域挂载并独立拆包）
└── locales/                               # 本域自治五语种词条（en / zh-Hans / zh-Hant / ja / ko.json，键名以 video.* 开头）
```

---

## 轻量静态域注册表与按需懒加载槽位协议

### 1. 零首屏瀑布的静态元数据注册（`platform/shell/registry.ts`）

控制台外壳启动（`app/plugins/00-kernel.client.ts`）仅向 `platform/shell/registry.ts` 注册已启用业务域的**轻量静态导航、命令与槽位声明**，不在启动期串行动态下载各业务域的页面或抽屉组件包：
- 访问 `/login` 或首页时，浏览器不会预先下载未访问业务域的页面代码；
- 侧栏菜单与 `⌘K` 命令面板直接按当前操作员的 RBAC 权限码过滤可见条目；
- 支持通过 `DOKIDOKI_EXCLUDE_DOMAINS` 一致过滤路由表与域清单。

### 2. 跨域协作的两类零耦合机制

1. **语义实体寻址跳转（`useEntityNavigator`）**：
   - `sdk/extension.ts` 定义统一的只读 `EntityRef`（`account`、`video`、`comment`、`moderation_case`、`circle`、`audit_log` 等）；
   - 各业务域在自身清单注册对目标实体的路由解析函数（例如已发布视频与 `DK*` 短码跳转至 `/video/patrol`，用户跳转至 `/identity/users` 抽屉）；若目标域未启用，自动降级为只读可复制编号徽章。
2. **版本化 UI 扩展槽（`<DkExtensionSlot>`）**：
   - 宿主页面声明带主版本号的插槽（如 `overview.kpi.cards@1`、`identity.user-detail.tabs@1`）并传入只读 `context`；
   - 当插槽以 `layout="tabs"` 挂载在 `UserDetailDrawer.vue` 等抽屉内时，仅渲染具备权限的页签标题，**只有当操作员真正点击切换到该扩展页签时才触发对应域组件的异步加载与接口查询**，并包裹独立错误边界实现局部故障隔离。
