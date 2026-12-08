# 设计系统、空间布局与涟漪交互

[← 上一篇：大体量承载与平台工程底座](frontend-arch-scale-and-platform.md) · [架构设计总索引](frontend-architecture.md) · [下一篇：架构守卫与分阶段实施路线 →](frontend-arch-guards-and-roadmap.md)

视觉与交互体系同时满足两项看似矛盾的要求：**空间结构走紧凑、克制、高信息密度的现代管理台骨架，视觉气质与操作手感走个性化封装的 Material Design 3 路线**（借鉴 KIRAKIRA-Cerasus 对色彩层次、按压反馈与缓动节奏的精细打磨）。全部视觉令牌、动效引擎与组件封装收口在 `@dokidoki/ui`，业务域零直接触碰底层组件原语。

---

## 组件封装边界（`packages/ui`）

```text
packages/ui/
├── package.json                           # 仅通过 exports 暴露公开语义组件、令牌与 v-ripple
├── tokens/                                # MD3 HCT 色彩体系、紧凑密度标尺、圆角/阴影/排版与无闪烁水合脚本
│   ├── palette.ts                         #   基于 @material/material-color-utilities 生成 Light / Dark / High-Contrast 色阶
│   ├── density.css                        #   高密度管理台标尺（compact 默认 / comfortable 可选）
│   ├── appearance.css                     #   响应 sharpAppearanceMode / flatAppearanceMode / coloredSidebar 变量覆写
│   └── theme-hydrate.ts                   #   首屏内联脚本，确保水合前同步 data-theme 与 color-scheme
├── motion-ripple/                         # 缓动曲线注册表与四阶段物理涟漪引擎
│   ├── easings.ts                         #   MD3 Standard/Emphasized 与 KIRAKIRA 风格快收慢放曲线（ease-out-max 等）
│   ├── ripple-engine.ts                   #   纯 DOM/WAAPI 状态机（pointerdown → hold → pointerup → fade）
│   ├── directive.ts                       #   v-ripple 指令（支持 bounded / unbounded / centered / disabled / reducedMotion）
│   └── ripple.css                         #   可调 CSS 变量（--dk-ripple-enter-ms、--dk-ripple-exit-ms、--dk-ripple-opacity）
├── primitives-adapter/                    # 底层无障碍交互原语隔离带（默认封装 Reka UI；若需 @material/web 仅限此处）
└── components/                            # 对外唯一语义组件集合（统一 Dk* 前缀）
    ├── primitives/                        #   DkButton、DkIconButton、DkField、DkSelect、DkSwitch、DkCheckbox、DkChip、DkBadge
    ├── overlays/                          #   DkDialog、DkDrawer、DkConfirmDangerDialog、DkDropdown、DkTooltip、DkToast
    ├── data/                              #   DkDataTable（虚拟滚动）、DkFilterBar、DkPagination、DkStatCard、DkEmptyState
    └── workbench/                         #   DkCommandPalette（⌘K）、DkBatchTaskBar、DkProbeStrip、DkSplitReviewPane
```

**边界约束**：

- `layers/domains/*` 与 `layers/platform/*` 只能从 `@dokidoki/ui` 导入 `Dk*` 语义组件与 `v-ripple` 指令。
- 业务代码严禁出现裸 `<md-*>` 自定义元素标签，严禁直接 `import` `reka-ui`、`@material/web` 或 `@tanstack/vue-table` 内部原语。
- 未来若替换 `primitives-adapter/` 底层库（例如从 Reka UI 切换或局部替换某原子），仅修改 `packages/ui/` 内部实现，所有业务域代码与单测零改动。

---

## MD3 设计令牌、密度标尺与无闪烁主题水合

### 1. 与后端 `profiles` 用户偏好的直接映射

DokiDoki 后端 `GET /api/v1/me/settings` 已内置完整的个性化外观偏好字段，设计令牌引擎直接对接，不再造第二套独立偏好字段：

| 后端 `settings` 字段 | `@dokidoki/ui` 令牌行为 |
|---|---|
| `themeType`（`system` / `light` / `dark`） | 同步 `<html data-theme>` 与 CSS `color-scheme`，切换 MD3 Light/Dark Tonal Scheme |
| `themeColor` / `themeColorCustom` | 通过 `@material/material-color-utilities` 在 HCT 色彩空间动态生成完整 `--md-sys-color-{primary,secondary,surface-container*,outline-variant,...}` 色板，保证前景/背景对比度满足 WCAG AA |
| `coloredSidebar` | 切换左侧导航栏表面令牌：`surface-container-low`（中性克制）vs 轻度主色着色的 `primary-container` 混合表面 |
| `sharpAppearanceMode` | 将 `--dk-radius-scale` 归零，全站卡片、按钮与内嵌画布切换为利落直角风格 |
| `flatAppearanceMode` | 将 `--dk-elevation-scale` 归零，以 `1px solid var(--md-sys-color-outline-variant)` 细边框替代层次投影 |
| `reducedMotion` | 与系统 `prefers-reduced-motion: reduce` 取逻辑或，立即将动效时长收敛为即时渐变（详见下文涟漪降级规则） |

### 2. 高密度中后台视觉标尺

避免展示型后台常见的「大留白、大字号、低信息密度」问题，建立专为高频运营与审核打造的紧凑标尺：

- **基础栅格**：`4px` 步进体系；主画布内边距 `16px`–`20px`，卡片内边距 `12px`–`16px`，模块间距 `12px`。
- **紧凑控件高度**：标准输入/按钮/筛选条 `32px`（默认紧凑）与 `36px`（舒适切换）；虚拟表格行高 `40px`（默认）与 `36px`（高密模式），单屏 1080p 视口可稳定呈现 18–22 条记录。
- **数据排版**：正文 `13px` / 行高 `1.45`，表头与分组标签 `11px`–`12px` 中等字重；所有 UID、视频号、时间戳、计数指标、SHA-256 摘要强制启用 `font-variant-numeric: tabular-nums`，保障列对齐与数值跳变不抖动。
- **表面层次（MD3 Surface Container 阶梯）**：
  - 外壳底框与侧栏：`--md-sys-color-surface-container`（柔和底色）
  - 右侧内嵌圆角画布：`--md-sys-color-surface-container-lowest`（纯净高对比工作纸面）+ `1px` `outline-variant` 细描边
  - 浮层/卡片/表头：`--md-sys-color-surface-container-low` 与 `surface-container-high`

### 3. 零闪烁水合（Zero-FOUC）

1. 静态构建 CSS 内置默认亮色与暗色基线 `--md-sys-color-*` 变量。
2. 宿主在 `<head>` 注入极简同步内联脚本（`< 1 KiB`），在浏览器首次绘制前读取 `localStorage` 镜像的 `themeType` / `themeColor` / `appearance` 并立即写入 `<html>` 属性与覆盖变量，消除亮暗切换闪烁。
3. 会话登录后若 `GET /api/v1/me/settings` 与本地镜像存在差异，静默同步并刷新本地镜像。

---

## KIRAKIRA 风格动效体系与 `v-ripple` 物理节奏

借鉴 KIRAKIRA-Cerasus 对 Material Design 交互质感的雕琢，将「缓动曲线」与「点击涟漪状态机」拆解为精确可调的工程参数，做到**跟手、利落、绝不拖泥带水**：

### 1. 缓动曲线注册表（`packages/ui/motion-ripple/easings.ts`）

| 令牌名 | 贝塞尔曲线 | 适用交互场景 |
|---|---|---|
| `--dk-ease-out-max` | `cubic-bezier(0, 1, 0, 1)` | KIRAKIRA 招牌极速起手急停：波纹初扩、侧栏选中态指示器、抽屉滑出、弹窗弹出 |
| `--dk-ease-out-smooth` | `cubic-bezier(0.16, 1, 0.3, 1)` | 卡片悬停微抬、表格行展开、Tab 下划线切换 |
| `--dk-ease-in-out-smooth` | `cubic-bezier(0.4, 0, 0.2, 1)` | 侧栏折叠/展开宽度过渡、分栏尺寸切换 |
| `--dk-ease-exit` | `cubic-bezier(0.3, 0, 1, 1)` | 提示条消失、遮罩退场、波纹消散 |

### 2. `v-ripple` 四阶段物理状态机

普通 CSS `:active` 伪类无法区分「轻点快放」与「长按拖拽取消」的手感差异。`packages/ui/motion-ripple` 基于 Web Animations API（WAAPI）+ 合成层 `transform`/`opacity` 实现零重排的四阶段状态机：

```mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Expanding: pointerdown (主按键/触摸/键盘 Space-Enter)<br/>锁定落点坐标，计算至最远角覆盖半径 R
    Expanding --> Holding: 扩散达到稳定态，指针仍按下<br/>维持 MD3 pressed state-layer 不透明度
    Expanding --> FastCompleting: 指针极速抬起 (轻点)<br/>动态加速余程扩散，绝不中途生硬截断
    Holding --> Fading: pointerup / pointercancel / pointerleave
    FastCompleting --> Fading: 扩散完成立即平滑衔接消散
    Fading --> Idle: 透明归零，立即移除动画层 DOM 节点（零泄漏）
```

- **精细节奏参数（全部暴露为 CSS 变量，支持按组件尺寸覆写）**：
  - 扩散起手：`--dk-ripple-enter-duration` 默认 `420ms`（小图标按钮自动缩放至 `280ms`，大卡片按半径 `R` 动态映射上限 `520ms`），缓动采用 `--dk-ease-out-max`（按下瞬间迅速响应，后段柔和延展）；
  - 轻点快放加速：若在按下 `< 140ms` 内抬起，将剩余扩散速率提升至 `1.8x` 并衔接 `220ms` 淡出（`--dk-ripple-exit-duration`），既保留完整圆润波纹，又不拖慢高频点击节奏；
  - 叠加层状态（MD3 State Layer）：独立于涟漪的轻量悬停层（`hover: 0.08`、焦点 `focus-visible: 0.12`、按压波纹峰值 `0.14`–`0.18`，暗色模式自动微调对比系数）；
  - 边界模式：`v-ripple` 默认有界裁剪（`overflow: hidden` 跟随宿主圆角）；对圆形图标按钮、复选框、开关提供 `v-ripple="{ unbounded: true, centered: true }"` 居中无界扩散；
  - 性能与内存卫生：仅在交互触发时动态挂载单个合成层 `<span class="dk-ripple-wave">`，动画结束后立即移除节点；列表虚拟滚动 10 万行中，空闲行 **0 个额外涟漪 DOM 节点**。
- **`reducedMotion` 无障碍降级**：当系统 `prefers-reduced-motion: reduce` 或用户设置 `settings.reducedMotion === true` 时，`v-ripple` 自动禁用半径位移扩散，降级为 `120ms` 极轻量全域透明度闪烁反馈，既保证点击确认感，又消除前庭眩晕风险。

---

## 紧凑控制台空间布局外壳（`layers/platform/shell`）

控制台布局采用「可折叠分组侧栏 + 右侧内嵌圆角画布 + 轻量顶栏工具条」结构，信息层级紧凑利落：

```text
┌──────────────────────┬───────────────────────────────────────────────────────────────────────┐
│ [D] DokiDoki Console │ 首页 / 总览                 [ ⌘K 搜索命令、UID、视频号... ] [🌐][☀][🔐] │
├──────────────────────┤ ┌───────────────────────────────────────────────────────────────────┐ │
│ 工作区               │ │ 系统总览                                        [ 刷新 ] [ + 操作 ]│ │
│  ▸ 总览仪表盘        │ │ ───────────────────────────────────────────────────────────────── │ │
│                      │ │ ● /healthz OK (4ms)  ● /readyz Ready  ● 存储拓扑 4×SQLite · 单机   │ │
│ 内容与审核           │ │ ───────────────────────────────────────────────────────────────── │ │
│    审核队列      [12]│ │ ┌─────────────┐ ┌─────────────┐ ┌─────────────┐ ┌─────────────┐   │ │
│    视频治理          │ │ │ 待审视频    │ │ 待处理举报  │ │ 24h 活跃用户│ │ 异常审计    │   │ │
│    社区内容          │ │ │   128       │ │    19       │ │   42,810    │ │     0       │   │ │
│                      │ │ └─────────────┘ └─────────────┘ └─────────────┘ └─────────────┘   │ │
│ 身份与风控           │ │                                                                   │ │
│    用户目录          │ │ 快捷治理入口（由已启用业务域通过 overview.quick-actions@1 注入）   │ │
│    RBAC 权限         │ │ [ 审批待审资料 ]  [ 敏感词热更新 ]  [ 动态存储拓扑 ]  [ 审计导出 ]│ │
│                      │ │                                                                   │ │
│ 站点与运维           │ │ ───────────────────────────────────────────────────────────────── │ │
│    动态配置与存储    │ │                                                                   │ │
│    安全审计      [🔐]│ │   主内容区 / 虚拟滚动表格 / 分栏审单工作台                         │ │
│    宿主机更新    [🔐]│ │                                                                   │ │
│                      │ │                                                                   │ │
├──────────────────────┤ └───────────────────────────────────────────────────────────────────┘ │
│ ↗ 前往社区主站       │ [ 底部悬浮批量任务条（仅任务进行中出现）：批量通过 14/50 · 暂停 ]     │
│ [AV] Reina  ···      │                                                                       │
└──────────────────────┴───────────────────────────────────────────────────────────────────────┘
```

### 壳层区域职责与扩展插槽

| 布局区域 | 交互与设计规范 | 对应的壳层槽位 / 贡献点 |
|---|---|---|
| **左侧分组导航栏** | 展开宽 `224px`，折叠后 `60px`（仅图标 + Tooltip）；顶部品牌标识与折叠按钮，中部按 5 个固定语义分组渲染菜单与异步待办角标，高敏菜单附小锁标识；底部固定「前往社区主站」外链与操作员账号菜单（个人设置、会话管理、登出、诊断快照）。 | 消费 `NavContribution`（按 `group` 与 `order` 自动排序，按 RBAC 过滤，空分组自动隐藏） |
| **内嵌圆角主画布（Inset Shell）** | 主工作区嵌于外层 `surface-container` 内，圆角 `12px`（`sharpAppearanceMode` 下为 `0px`），自带独立滚动容器以支撑虚拟表格吸顶表头与右侧抽屉分栏，消除整页双滚动条。 | 托管 `<NuxtPage />` 与页面级 `<NuxtErrorBoundary>` |
| **顶栏轻量工具条** | 高 `44px`，左侧面包屑与域标题；右侧固定 4 项高频工具：`⌘K` 全局命令搜索入口、五语种快速切换、明暗/外观快捷切换、High-Sec 高敏提权状态指示器（未提权时为灰态，提权中展示剩余倒计时与一键锁定）。 | 消费 `CommandContribution` 与 `shell.topbar.actions@1` |
| **总览 KPI 与探针行** | 页面顶部紧凑排布服务探针状态条（聚合 `/healthz`、`/readyz` 与延迟毫秒）与 4 列响应式 KPI 卡片行；快捷治理入口与统计卡片全部通过反转槽由已启用业务域注入，移除某域时总览页自动收缩无空洞。 | 消费 `DashboardWidgetContribution` 与 `overview.quick-actions@1` |

---

## 键盘优先操作与无障碍基线（WCAG 2.2 AA）

管理控制台面向高强度日常运营与审单，把键盘可达性与无障碍作为一等体验：

1. **全局命令面板（`⌘K` / `Ctrl+K`）**：聚合各域 `CommandContribution` 与直达解析器（输入 `uid:10042`、`DK1...` 视频短码或功能关键字即可零鼠标跳转）。
2. **作用域快捷键注册表**：`layers/platform/shell` 提供统一的快捷键管理器（自动在 `<input>`、`<textarea>`、`[contenteditable]` 聚焦时静音，并支持按 `?` 弹出当前页面可用快捷键速查表）；例如审单工作台支持 `J`/`K` 上下切换、`Space` 选中、`Enter` 展开分栏预览、`A` 通过、`R` 驳回。
3. **语义地标与焦点闭环**：壳层严格划分 `<nav>`、`<header>`、`<main>` 与 `aria-live="polite"` Toast 播报区；所有弹窗、抽屉与命令面板借助 Reka UI 自动实现焦点陷阱（Focus Trap）与关闭后焦点精确归还触发元素；全交互控件具备高对比度 `:focus-visible` 外轮廓。
