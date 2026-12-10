# 设计系统、空间布局与涟漪交互

[← 上一篇：大体量承载与平台工程底座](scale-and-platform.md) · [架构设计总索引](overview.md) · [下一篇：架构守卫与分阶段实施路线 →](guards-and-roadmap.md)

控制台通过 `@dokidoki/ui` 使用 Material Design 3。亮暗色板、紧凑密度和表面圆角由共享令牌控制。

## 控件与交互

| 场景 | Vue 组件 | 渲染与交互 |
|---|---|---|
| 操作与表单 | `DkButton`、`DkIconButton`、`DkField` | Material Web 按钮与文本框。纯图标操作提供本地化名称。日期和本地日期时间使用 Reka UI 分段输入和共享日历，日历语言跟随控制台。 |
| 选择与筛选 | `DkSelect`、`DkRadio`、`DkFilterChips`、`DkCheckbox`、`DkSwitch` | Material Web 选择器、单选、筛选芯片、复选框和开关。`DkSelect` 保留选项的字符串值，空字符串可表示“全部”。 |
| 标签页与弹窗 | `DkTabs`、`DkDialog`、`DkConfirmDangerDialog` | Material Web 标签页与模态对话框。标签页对外使用业务 ID，对话框通过 `v-model:open` 同步。 |
| 批量任务 | `DkBatchTaskBar` | Material Web 线性进度条显示已完成任务占比。 |
| 复合工作区 | `DkDrawer`、`DkCommandPalette`、`DkDataTable` | Reka UI 管理抽屉和命令面板焦点，TanStack 管理表格与虚拟滚动。内部字段和分页选择器复用同一组表单控件。 |

应用与业务层从 `@dokidoki/ui` 导入语义组件。客户端在 `packages/ui/src/material-adapter/registry.ts` 按组件注册官方元素。Material 控件自带按压反馈，卡片、导航链接等自定义表面使用 `v-ripple`。[Material Web 组件文档](https://material-web.dev/components/button/)

---

## 外观偏好

顶栏的「外观」提供主题模式、预设色、自定义色、彩色侧栏、直角、扁平和减弱动效设置。自定义色使用六位十六进制色值。登录页也提供明暗切换。

| 设置 | 可见效果 |
|---|---|
| `themeType` | 浅色、深色或跟随系统。选择跟随系统时，系统外观变化会即时更新色板。 |
| `themeColor`、`themeColorCustom` | Material Color Utilities 从种子色计算亮暗色板。自定义色优先，选择预设色会清除自定义色。 |
| `coloredSidebar` | 导航区域使用主题色调，正文画布继续使用表面色。 |
| `sharpAppearanceMode` | 控件容器、卡片、弹层及导航项使用直角。单选标记等用于识别控件的固有形状保留。 |
| `flatAppearanceMode` | 卡片和弹层取消装饰阴影，Material 海拔归零。键盘焦点仍可见。 |
| `reducedMotion` | 个人偏好或系统减弱动效任一开启时，按压使用静态反馈，浮层减少位移。 |

登录前的外观保存在本机。已登录控制台读取 `GET /api/v1/me/settings`，修改时用 `PATCH` 提交变化的字段。保存失败会恢复已确认的设置并提示重试。首屏从本地镜像恢复主题与色板。

## 按压与焦点

填充式文本框、数字框和选择框共用厚 `2px` 的焦点线。它从中心向两侧展开，由输入表面的圆角裁切。范围说明、校验提示和展开的菜单位于裁切区域外。日期字段支持键盘分段编辑和日历选择，可清空或回到今天。纯日期按 `YYYY-MM-DD` 提交，本地日期时间保留时分，由调用方处理时区。

命令面板中的搜索框高 `44px`，最大宽度为 `560px`。空值时标签占据输入行，聚焦或已有输入时标签上移，右端的放大镜保留固定位置。回车和放大镜执行当前结果，方向键切换结果。面板底部的「搜索语法」可展开查看实体直达示例。[KIRAKIRA 搜索框](https://github.com/KIRAKIRA-DOUGA/KIRAKIRA-Cerasus/blob/56996ceb4145b4410a5b4a274a3233092c679147/components/TextBox.vue)

KIRAKIRA 的按钮区分悬停、按下和焦点，涟漪从按压位置向边缘扩散。控制台沿用这些状态，针对密集操作使用较短的动画。Material Web 控件显示内置状态层，自定义导航和交互表面使用 `v-ripple`。[参考按钮](https://github.com/KIRAKIRA-DOUGA/KIRAKIRA-Cerasus/blob/56996ceb4145b4410a5b4a274a3233092c679147/components/Button.vue#L109-L155) · [参考涟漪](https://github.com/KIRAKIRA-DOUGA/KIRAKIRA-Cerasus/blob/56996ceb4145b4410a5b4a274a3233092c679147/plugins/vue/ripple.ts#L55-L106)

导航卡片悬停时轻抬，按下时回落，指针留在卡片上松开时恢复悬停高度。主链接支持回车和在新标签页打开，卡片内的次操作各自接收按压。侧栏保留当前页的底色，经过相邻项时，该项显示悬停反馈。

列表及表格的主操作可用键盘聚焦并激活。`DkDataTable` 使用 `row-action-label` 为每行生成带记录标识的主操作，鼠标整行点击与键盘激活均触发 `row-click`。在同一行勾选、编辑或打开菜单时，仅执行对应的行内操作。静态卡片和行不占用 Tab 顺序。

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
| **左侧分组导航栏** | 展开宽 `248px`，折叠宽 `74px`（仅图标 + Tooltip），基底 `surface-container-low`、**无右侧硬分割线**；选中项为柔和圆角胶囊（`secondary-container` + `v-ripple`），高敏入口附锁标；底部固定「前往社区主站」跳转与操作员账号卡（个人偏好、活跃会话、系统诊断、登出）。 | 消费 `NavContribution`（按 `group` 与 `order` 排序、按 RBAC 过滤，空分组自动隐藏） |
| **内嵌圆角画布（`DkInsetCanvas`）** | 主内容区以 `16px` 圆角嵌于柔和外框内（`surface-container-lowest` + 轻量凸浮阴影），内部自带独立滚动上下文，支撑虚拟表格吸顶表头与右侧抽屉分栏。 | 托管 `<NuxtPage />` 与 `<NuxtErrorBoundary>` |
| **顶栏轻量工具条** | 高 `52px`、**无底部横线**；左侧放置侧栏折叠按钮与圆角胶囊搜索触发器（`Search ⌘K`）；右侧放置语言切换、外观设置、明暗切换、High-Sec 提权状态胶囊与账号头像。 | 消费 `CommandContribution` 与 `shell.topbar.actions@1` |
| **总览凸浮 KPI 四卡行** | 4 列响应式凸浮卡片（`DkStatCard` 基于 `DkElevatedCard`，无边框、`--md-elevation-level: 1`），左上标签、右上柔和图标、左下等宽大字号数字，点击直达对应治理队列。 | 消费 `DashboardWidgetContribution`（`overview.kpi.cards@1`） |
| **总览并排凸浮双卡** | 左侧「服务探针状态」凸浮卡片内嵌无边框柔和圆角色块行（`/healthz`、`/readyz` 与存储拓扑状态 + 语义胶囊标签）；右侧「快捷治理入口」凸浮卡片内排布 `@material/web` 浅色调胶囊按钮（`md-filled-tonal-button`）。移除任意业务域时对应卡片与入口自动净退，不留空位。 | 消费 `overview.health.probes@1` 与 `overview.quick-actions@1` |
| **业务治理页主内容** | 所有筛选条、十万级虚拟滚动表格、分栏审单器与表单分区均包裹于独立 `DkElevatedCard` 凸浮卡片内，延续同一套无线条、通透、低噪点的视觉节奏。 | 支持 `identity.user-detail.tabs@1` 等带版本扩展槽 |

---

## 键盘优先操作与无障碍基线（WCAG 2.2 AA）

1. **全局命令面板（`⌘K` / `Ctrl+K`）**：聚合各域 `CommandContribution` 与实体直达解析器（输入 `uid:10042`、`DK1...` 短码或功能关键词零鼠标直达）。
2. **作用域快捷键注册表**：`layers/platform/shell` 统一管理快捷键（输入元素聚焦时自动静音，按 `?` 呼出当前页面快捷键提示卡）；审单台支持 `J`/`K` 切换、`Space` 选中、`Enter` 展开预览、`A` 通过、`R` 驳回。
3. **语义地标与焦点闭环**：壳层严格划分 `<nav>`、`<header>`、`<main>` 与 `aria-live="polite"` 播报区；所有 `@material/web` 原语保留原生 `<md-focus-ring>` 键盘焦点指示，标准对话框使用 Material Web 管理模态交互，抽屉与命令面板由 Reka UI 管理焦点。
