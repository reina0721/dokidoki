# 设计系统、空间布局与涟漪交互

[← 上一篇：大体量承载与平台工程底座](scale-and-platform.md) · [架构设计总索引](overview.md) · [下一篇：架构守卫与分阶段实施路线 →](guards-and-roadmap.md)

视觉与交互体系将三项特征融为一体：**无边框/少线条的 Material Design 3 表面海拔层次（以色彩阶梯、圆角与柔和凸浮阴影替代硬边框与分割线）、紧凑高效的现代控制台凸浮卡片骨架，以及 KIRAKIRA-Cerasus 风格细腻跟手的个性化按压涟漪与缓动手感**。全部视觉令牌、动效引擎与 `@material/web` 封装收口在 `@dokidoki/ui`，业务域零直接触碰底层原语。

---

## 组件封装边界（`packages/ui`）

```text
packages/ui/
├── package.json                           # 仅通过 exports 暴露公开语义组件、令牌与 v-ripple
├── tokens/                                # MD3 HCT 色彩体系、无边框表面阶梯、紧凑密度标尺与无闪烁水合
│   ├── palette.ts                         #   基于 @material/material-color-utilities 生成 Light / Dark / High-Contrast 色板
│   ├── surfaces.css                       #   无边框表面层级与 <md-elevation> 海拔阴影映射（默认零装饰描边与横线）
│   ├── density.css                        #   高密度管理台标尺（compact 默认 / comfortable 可选）
│   ├── appearance.css                     #   响应 sharpAppearanceMode / flatAppearanceMode / coloredSidebar 覆写
│   └── theme-hydrate.ts                   #   首屏内联脚本，确保水合前同步 data-theme 与 color-scheme
├── motion-ripple/                         # 缓动曲线注册表、md-ripple 令牌调校与 KIRAKIRA v-ripple 四阶段引擎
│   ├── easings.ts                         #   MD3 Standard/Emphasized 与 KIRAKIRA 快收慢放曲线（ease-out-max 等）
│   ├── md-ripple-tuning.css               #   统一调校 @material/web 内置 <md-ripple> 的悬停/按压透明度与色调
│   ├── ripple-engine.ts                   #   纯 DOM/WAAPI 状态机（pointerdown → hold → pointerup → fade）
│   ├── directive.ts                       #   v-ripple 指令（用于凸浮卡片、侧栏菜单项、表格行与自定义容器）
│   └── ripple.css                         #   可调 CSS 变量（--dk-ripple-enter-ms、--dk-ripple-exit-ms、--dk-ripple-opacity）
├── material-adapter/                      # @material/web@2.5.0+ 单组件按需懒注册封装（禁导入 @material/web/all.js）
│   ├── buttons.ts                         #   md-filled / filled-tonal / elevated / text / icon-button / fab
│   ├── inputs.ts                          #   md-filled-text-field / outlined-text-field / checkbox / radio / switch / select / slider
│   ├── feedback.ts                        #   md-dialog / menu / list / tabs / chips / progress / elevation / focus-ring / ripple
│   └── custom-elements.css                #   :not(:defined) 防抖占位规则，避免 Custom Elements 升级前布局偏移
├── overlays-adapter/                      # 仅补齐 @material/web 未提供的复合浮层无障碍原语（Reka UI）与虚拟表格内核
└── components/                            # 对外唯一语义组件集合（统一 Dk* 前缀）
    ├── primitives/                        #   DkButton、DkIconButton、DkField、DkSelect、DkSwitch、DkCheckbox、DkChip、DkBadge
    ├── surfaces/                          #   DkElevatedCard（凸浮卡片）、DkInsetCanvas（内嵌圆角画布）、DkTonalRow（无框浅底状态行）
    ├── overlays/                          #   DkDialog、DkDrawer、DkConfirmDangerDialog、DkDropdown、DkTooltip、DkToast
    ├── data/                              #   DkDataTable（虚拟滚动）、DkFilterBar、DkPagination、DkStatCard、DkEmptyState
    └── workbench/                         #   DkCommandPalette（⌘K）、DkBatchTaskBar、DkProbeCard、DkQuickActionsCard、DkSplitReviewPane
```

**边界约束**：

- `layers/domains/*` 与 `layers/platform/*` 只能从 `@dokidoki/ui` 导入 `Dk*` 语义组件与 `v-ripple` 指令。
- 业务代码严禁出现裸 `<md-*>` 自定义元素标签，严禁直接 `import` `@material/web`、`reka-ui`、`@tanstack/vue-table` 或 `@tanstack/vue-virtual`。
- `packages/ui/material-adapter/` 严禁导入 `@material/web/all.js` 桶文件，每个 `Dk*` 组件仅按需引入其对应的单个 `@material/web/*/*.js` 定义模块，由 Vite 8 / Rolldown 按路由与业务域自动树摇拆包。

---

## 无边框 MD3 表面美学、令牌与无闪烁主题水合

### 1. 无线条表面层级原则（Material Design 3 + KIRAKIRA）

authentic Material Design 3 与 KIRAKIRA-Cerasus 均**避免使用装饰性线条、硬边框与横向分割线**来切割页面，而是依靠**表面色调阶梯 + 柔和海拔凸浮阴影 + 留白节奏 + 统一圆角**构建清透的视觉层次：

- **外壳底色与内嵌圆角画布**：外层窗口与侧栏使用柔和低对比基底（`--md-sys-color-surface-container-low`），右侧主工作区采用纯净高对比的内嵌圆角画布（`--md-sys-color-surface-container-lowest`，圆角 `16px`），靠色阶反差与极柔和阴影自然区分，**侧栏与画布之间、顶栏与正文之间均不画硬分割线**。
- **凸浮卡片（`DkElevatedCard`）**：仪表盘 KPI 卡、服务探针卡、快捷治理卡、筛选与数据表格容器一律采用**凸浮圆角卡片**——基底为 `--md-sys-color-surface-container-lowest`（暗色模式自动升阶为 `surface-container-low` / `surface-container`），挂载 `@material/web` 的 `<md-elevation>`（静息 `--md-elevation-level: 1`，可交互卡片悬停平滑抬升至 `2`），**零 `1px` 硬边框**，卡片内部子项（如 `/healthz`、`/readyz` 状态项）采用圆角浅底色块（`surface-container-low`）嵌套表达归属关系。
- **表格与列表去网格线**：高密度虚拟表格不画纵横单元格网格线，改用极轻量的行悬停色块（`surface-container-high` 透明度叠加）与微弱斑马/分组色差维持扫读对齐。
- **显式扁平模式例外**：仅当操作员在个人设置中主动开启 `settings.flatAppearanceMode === true` 时，才切换为无阴影、以极淡 `outline-variant` 界定边界的扁平外观。

### 2. 与后端 `profiles` 用户偏好的直接映射

DokiDoki 后端 `GET /api/v1/me/settings` 已内置与 KIRAKIRA 一致的个性化外观字段，设计令牌引擎直接消费：

| 后端 `settings` 字段 | `@dokidoki/ui` 令牌行为 |
|---|---|
| `themeType`（`system` / `light` / `dark`） | 同步 `<html data-theme>` 与 CSS `color-scheme`，切换 MD3 Light/Dark Tonal Scheme |
| `themeColor` / `themeColorCustom` | 通过 `@material/material-color-utilities` 在 HCT 色彩空间动态生成全套 `--md-sys-color-*` 变量（原生驱动全部 `@material/web` 组件与自定义组件），自动满足 WCAG AA 对比度 |
| `coloredSidebar` | 切换左侧导航栏基底：中性 `surface-container-low` vs 柔和主色浸润的 `primary-container` 混合基底 |
| `sharpAppearanceMode` | 将 `--dk-radius-scale` 归零，卡片、画布、按钮与胶囊统一切换为利落直角 |
| `flatAppearanceMode` | 关闭 `<md-elevation>` 投影海拔，切换为轻量平面色块风格 |
| `reducedMotion` | 与系统 `prefers-reduced-motion: reduce` 联动，自动收敛全部位移动效与波纹扩散 |

### 3. 高密度排版标尺与零闪烁水合（Zero-FOUC）

- **紧凑栅格与排版**：`4px` 步进体系；凸浮卡片圆角 `14px`–`16px`、内边距 `16px`–`20px`，卡片间距 `14px`–`16px`；正文 `13px` / 行高 `1.45`，紧凑控件高 `32px`–`36px`，虚拟表格行高 `40px`（高密模式 `36px`）；所有 KPI 数值、UID、视频号、时间戳与 SHA-256 摘要强制启用 `font-variant-numeric: tabular-nums`。
- **零闪烁水合**：静态 CSS 预置亮/暗默认 `--md-sys-color-*` 令牌；`<head>` 同步内联脚本（`< 1 KiB`）在首帧绘制前读取本地主题镜像写入 `<html>` 属性与覆盖变量；登录拿到 `/api/v1/me/settings` 后静默对齐。

---

## KIRAKIRA 风格动效体系与涟漪物理节奏

将 `@material/web` 内置 `<md-ripple>` 与自研 `v-ripple` 指令纳入同一套缓动曲线与状态层透明度标尺，确保点击原子按钮（`<md-filled-tonal-button>`）与点击凸浮卡片、侧栏菜单项拥有一致的跟手弹性。

### 1. 缓动曲线注册表（`packages/ui/motion-ripple/easings.ts`）

| 令牌名 | 贝塞尔曲线 | 适用交互场景 |
|---|---|---|
| `--dk-ease-out-max` | `cubic-bezier(0, 1, 0, 1)` | KIRAKIRA 招牌极速起手急停：波纹初扩、侧栏选中胶囊切换、抽屉与弹窗展开 |
| `--dk-ease-out-smooth` | `cubic-bezier(0.16, 1, 0.3, 1)` | 凸浮卡片悬停抬升（`<md-elevation>` 过渡）、Tab 指示条滑动、列表项展开 |
| `--dk-ease-in-out-smooth` | `cubic-bezier(0.4, 0, 0.2, 1)` | 侧栏折叠/展开宽度切换、审单分栏比例调整 |
| `--dk-ease-exit` | `cubic-bezier(0.3, 0, 1, 1)` | 波纹消散、Toast 退场、遮罩淡出 |

### 2. `v-ripple` 四阶段物理状态机与 `<md-ripple>` 协同

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Expanding: pointerdown (鼠标/触摸/键盘确认)<br/>锁定落点坐标，计算至最远角覆盖半径 R
    Expanding --> Holding: 扩散达到稳定态且指针仍按下<br/>维持 pressed state-layer 不透明度
    Expanding --> FastCompleting: 极速轻点 (< 140ms 抬起)<br/>将余程扩散速率提至 1.8x，圆润收尾不生硬截断
    Holding --> Fading: pointerup / pointercancel / pointerleave
    FastCompleting --> Fading: 扩散结束无缝衔接淡出
    Fading --> Idle: 透明归零后立即销毁动画层 DOM 节点（零泄漏）
```

- **可调核心参数**：
  - 扩散起手 `--dk-ripple-enter-duration` 默认 `420ms`（图标按钮按半径缩至 `280ms`，大面积卡片上限 `520ms`），缓动 `--dk-ease-out-max`；
  - 消散退场 `--dk-ripple-exit-duration` 默认 `220ms`，缓动 `--dk-ease-exit`；
  - 状态层不透明度与 `@material/web` 同步锁齐：`--md-ripple-hover-opacity: 0.08`、`--md-ripple-pressed-opacity: 0.14`（暗色模式 `0.16`）；
  - **零闲置 DOM 开销**：`v-ripple` 仅在触发瞬间挂载单个 GPU 合成层 `<span class="dk-ripple-wave">`，结束后立即移除；十万行虚拟列表中空闲行保持 **0 个额外涟漪节点**。
- **`reducedMotion` 降级**：当系统 `prefers-reduced-motion: reduce` 或用户 `settings.reducedMotion === true` 生效时，关闭半径扩张动画，统一收敛为 `120ms` 轻量全域透明度点击确认反馈。

---

## 紧凑控制台空间布局与凸浮卡片骨架（`layers/platform/shell`）

空间布局保持「左侧可折叠分组导航 + 右侧无边框圆角内嵌画布 + 轻量顶栏 + 凸浮卡片内容网格」结构，总览页与各治理域页面均以**凸浮圆角卡片（`DkElevatedCard`）**承载信息块，避免扁平横线堆砌：

```text
  [D] DokiDoki Console             [◧]   [ Q Search             ⌘K ]                     [🌐 简体中文]  [☀]  [🔐]  [R]
      社区与视频治理控制台

  总览与治理                       总览仪表盘
  ╭──────────────────────╮         实时查看 DokiDoki 服务健康状态与社区内容治理概览
  │ ⊞ 总览仪表盘         │
  ╰──────────────────────╯         ╭─────────────────╮  ╭─────────────────╮  ╭─────────────────╮  ╭─────────────────╮
    ⛨ 审核工作台     [12]          │ 待审视频稿件  🎬 │  │ 待处理举报单  ⚑ │  │ 24h 活跃用户  👥 │  │ 异常安全审计  🛡 │
    ▷ 视频内容治理                 │                 │  │                 │  │                 │  │                 │
    ◈ 社区与圈子治理               │ 128             │  │ 19              │  │ 42,810          │  │ 0               │
    ◎ 账号与资料治理               ╰─────────────────╯  ╰─────────────────╯  ╰─────────────────╯  ╰─────────────────╯
    ◆ 商业化与结算                 (Level 1 凸浮卡片 · 无边框 · 悬停轻抬 + v-ripple)

  安全与系统运维                   ╭───────────────────────────────────╮  ╭───────────────────────────────────╮
    🔑 后台角色与 RBAC             │ 〰 服务探针状态                    │  │ 🛡 快捷治理入口                    │
    📄 合规审计日志   [🔐]         │                                   │  │                                   │
    ⛁ 存储拓扑管理                 │  ╭─────────────────────────────╮  │  │  [ 审批待审视频 ]  [ 敏感词热更新 ]│
    ⚙ 动态配置与更新 [🔐]         │  │ 存活探针 (/healthz)  ● 正常 │  │  │                                   │
                                   │  ╰─────────────────────────────╯  │  │  [ 存储拓扑管理 ]  [ 合规审计导出 ]│
                                   │  ╭─────────────────────────────╮  │  │                                   │
                                   │  │ 就绪探针 (/readyz)   ● 就绪 │  │  │  [ RBAC 角色授权 ]                 │
                                   │  ╰─────────────────────────────╯  │  │                                   │
                                   │  ╭─────────────────────────────╮  │  │  (由各已启用域经槽位动态注入的     │
                                   │  │ 存储拓扑  4×SQLite · 单机   │  │  │   md-filled-tonal-button 胶囊)    │
  ↗ 前往社区主站                   │  ╰─────────────────────────────╯  │  ╰───────────────────────────────────╯
  [AV] Reina                       ╰───────────────────────────────────╯  (并排凸浮双卡 · 内部柔和浅底色块)
       admin@dokidoki.moe  ↕
                                   [ 底部悬浮批量任务卡（仅任务运行时浮现）：批量通过 14/50 · 暂停 ]
```

### 壳层区域职责与扩展槽位

| 布局区域 | 无边框 MD3 视觉与交互规范 | 对应的壳层槽位 / 贡献点 |
|---|---|---|
| **左侧分组导航栏** | 展开宽 `232px`，折叠宽 `64px`（仅图标 + Tooltip），基底 `surface-container-low`、**无右侧硬分割线**；选中项为柔和圆角胶囊（`secondary-container` + `v-ripple`），高敏入口附锁标；底部固定「前往社区主站」跳转与操作员账号卡（个人偏好、活跃会话、系统诊断、登出）。 | 消费 `NavContribution`（按 `group` 与 `order` 排序、按 RBAC 过滤，空分组自动隐藏） |
| **内嵌圆角画布（`DkInsetCanvas`）** | 主内容区以 `16px` 圆角嵌于柔和外框内（`surface-container-lowest` + 轻量凸浮阴影），内部自带独立滚动上下文，支撑虚拟表格吸顶表头与右侧抽屉分栏。 | 托管 `<NuxtPage />` 与 `<NuxtErrorBoundary>` |
| **顶栏轻量工具条** | 高 `52px`、**无底部横线**；左侧放置侧栏折叠按钮与圆角胶囊搜索触发器（`Search ⌘K`）；右侧放置语言切换、明暗/色板切换、High-Sec 提权状态胶囊与账号头像。 | 消费 `CommandContribution` 与 `shell.topbar.actions@1` |
| **总览凸浮 KPI 四卡行** | 4 列响应式凸浮卡片（`DkStatCard` 基于 `DkElevatedCard`，无边框、`--md-elevation-level: 1`），左上标签、右上柔和图标、左下等宽大字号数字，点击直达对应治理队列。 | 消费 `DashboardWidgetContribution`（`overview.kpi.cards@1`） |
| **总览并排凸浮双卡** | 左侧「服务探针状态」凸浮卡片内嵌无边框柔和圆角色块行（`/healthz`、`/readyz` 与存储拓扑状态 + 语义胶囊标签）；右侧「快捷治理入口」凸浮卡片内排布 `@material/web` 浅色调胶囊按钮（`md-filled-tonal-button`）。移除任意业务域时对应卡片与入口自动净退，不留空位。 | 消费 `overview.health.probes@1` 与 `overview.quick-actions@1` |
| **业务治理页主内容** | 所有筛选条、十万级虚拟滚动表格、分栏审单器与表单分区均包裹于独立 `DkElevatedCard` 凸浮卡片内，延续同一套无线条、通透、低噪点的视觉节奏。 | 支持 `identity.user-detail.tabs@1` 等带版本扩展槽 |

---

## 键盘优先操作与无障碍基线（WCAG 2.2 AA）

1. **全局命令面板（`⌘K` / `Ctrl+K`）**：聚合各域 `CommandContribution` 与实体直达解析器（输入 `uid:10042`、`DK1...` 短码或功能关键词零鼠标直达）。
2. **作用域快捷键注册表**：`layers/platform/shell` 统一管理快捷键（输入元素聚焦时自动静音，按 `?` 呼出当前页面快捷键提示卡）；审单台支持 `J`/`K` 切换、`Space` 选中、`Enter` 展开预览、`A` 通过、`R` 驳回。
3. **语义地标与焦点闭环**：壳层严格划分 `<nav>`、`<header>`、`<main>` 与 `aria-live="polite"` 播报区；所有 `@material/web` 原语保留原生 `<md-focus-ring>` 键盘焦点指示，浮层与抽屉借助 Reka UI 实现完整焦点陷阱与关闭后焦点精确归还。
