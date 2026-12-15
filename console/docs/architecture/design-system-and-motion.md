# 设计系统、空间布局与涟漪交互

[← 上一篇：大体量承载与平台工程底座](scale-and-platform.md) · [架构设计总索引](overview.md) · [下一篇：架构守卫与分阶段实施路线 →](guards-and-roadmap.md)

控制台通过 `@dokidoki/ui` 提供十层统一的桌面级设计系统：
- **令牌与多维偏好水合（`tokens/`）**：`scales.css` 统一字阶（`--dk-text-3xs` 至 `--dk-text-display` 及动态字阶倍率 `--dk-font-scale`）、字重、间距（`4px`～`40px`）、紧凑/舒展/宽适三档界面密度（`data-density`）、四档圆角预设（`data-radius` / `--dk-radius-scale`）、三档动效速率倍率（`--dk-motion-scale`）、双向进退场与弹性滑块缓动及 `z-index` 海拔；`surfaces.css` 与 `palette.ts` 保持 1:1 零色度中性灰阶、深浅对称语义表面阶梯（`--dk-surface-{canvas,card,subtle,inset,field,overlay}`）与 OKLab 8 预设种子色衍生对齐，并经 `boot-script.ts` 在首帧前同步水合主题、圆角、字阶、密度、动效速率、页面切换风格、水波纹开关、加载过渡偏好、骨架动效风格与减弱动效状态。
- **排版与微复制（`typography/`）**：通过 `DkText`、`DkCellMeta`、`DkKeyValue`、`DkCodeBlock`、`DkKbd` 与 `DkCopyable`（内联一键复制与勾选过渡）统一全站阅读层级与等宽数值对齐。
- **空间布局、受管导航与独立滚动分栏（`layout/`）**：通过 `DkStack`、`DkGrid`、`DkSection`、`DkNavItem`、`DkQueueItem`、`DkWorkPage`、`DkMasterDetailLayout`、`DkSettingGroup`、`DkSettingRow` 与 `DkStickyActionBar` 统一页面、侧栏及列表导航、视口粘性独立滚动主从工作区、多模态审单队列项、桌面级设置行与脏改粘性底栏的空间节奏。
- **双向过渡、昼夜圆形视口揭示、双平面水波纹与触觉物理（`motion-ripple/`、`motion/`）**：全部可交互表面由 `vue-directive-ripple` 提供 KIRAKIRA 同源多波水波纹（普通控件采用 `z-index: -1` 前景下层涟漪，不透明图文预览选卡采用 `v-ripple.overlay` 上层状态波纹投影，支持独立开关 `data-ripple`）；昼夜明暗切换由 `theme-view-transition.ts` 驱动与 `KIRAKIRA-Cerasus` 同源的 View Transitions API 非对称圆形裁切过渡（`300ms × --dk-motion-scale`、`cubic-bezier(0.75, 0, 0, 1)`，过渡期临时冻结常规 CSS `transition`）；触觉形变按组件拓扑分流为紧凑控件微缩（`0.98`）与通栏列表/表格行零位移色面响应；跨路由导航由 `DkRouteProgress` 与 `<NuxtPage>` 双向 `out-in`（`type="transition"`，支持 `slide` / `fade` / `scale` / `none` 四档 `data-page-transition`）承接；页签面板、向导与分栏切单通过高度瞬态锚定的 `DkStageTransition` 实现无重叠方向滑移；异步视图通过 `DkStateTransition`、`DkRefreshVeil` 与 `useAsyncVisualState` 协调。
- **可组合 DIY 骨架屏与结构蓝图（`skeleton/`）**：提供原子骨块（`DkSkeletonGroup`、`DkSkeletonBone`、`DkSkeletonAvatar`、`DkSkeletonText`、`DkSkeletonControl`、`DkSkeletonCell`）与 6 套可插槽复合蓝图（`DkSkeletonStatGrid`、`DkSkeletonChart`、`DkSkeletonTable`、`DkSkeletonForm`、`DkSkeletonKeyValue`、`DkSkeletonSplitView`），支持 `shimmer` 流光、`pulse` 脉动与 `static` 静态三种渲染风格。
- **单一焦点异步状态边界与反馈（`feedback/`）**：遵循单一异步反馈焦点原则，禁止在 `DkStatCard` 或多张同源子卡片顶部并发堆叠进度条；通过 `DkAsyncBoundary`、`DkRefreshVeil` 与 `DkDataTable` 同时支持三种用户可配置加载策略——默认 **柔光过渡（`veil`）**（首载展示 1:1 结构骨架，热刷新由触发控件旋转并对整块画布施加柔和降噪幕布与最小驻留回升）、可选 **骨架重绘（`skeleton`）**（首载与手动刷新均经双向淡出淡入切换至对应版式的 DIY 结构骨架）与 **极简静默（`minimal` / `reducedMotion`）**。
- **表单选卡、弹性纵横标签、矩阵表与浮层（`components/`、`overlays-adapter/`）**：涵盖 `DkButton`（配 `DkSpinner` 光学等尺寸加载）、共享滑块 `DkSegmentedControl`、纯按钮单选卡 `DkOptionCard`（含图文预览卡 `variant="media"`）、KIRAKIRA 弹性滑动竖杠侧栏 `DkVerticalTabs`、横向胶囊滑块 `DkTabs`、`DkStepper`、`DkBreadcrumbs`、等高内联 `DkPagination`、列级骨架感知 `DkDataTable`、语义粘性矩阵表 `DkSimpleTable`、`DkMeter`、`DkAvatar`、紧凑操作者标识 `DkActorBadge` 及 Reka UI 无头无障碍模态框、抽屉与提示框。

## 控件与交互

| 场景 | Vue 组件 | 渲染与交互 |
|---|---|---|
| 操作与表单 | `DkButton`、`DkIconButton`、`DkField` | 按钮区分主操作、次要操作、提权、维护与高危写入。图标按钮接入全局共享 `DkTooltipProvider`，随容器悬停或真实键盘聚焦即时响应。表单文本框采用外置紧凑标签与圆角裁剪焦点线；筛选栏内自动切换为单行等高内联态；搜索框支持清空并恢复焦点。 |
| 日期 | `DkField`、`DkDateRangePicker` | 日期与本地日期时间使用分段输入和日历。范围选择支持编辑两端，点击应用才提交整段日期，关闭日历保留原选区。 |
| 选择与筛选 | `DkSelect`、`DkSegmentedControl`、`DkOptionCard`、`DkRadio`、`DkFilterChips`、`DkCheckbox`、`DkSwitch` | 表单选择框与顶栏 `DkSelect appearance="compact"` 统一由 Reka UI 管理菜单定位、键盘导航与焦点归还，支持色卡预览圆点与空字符串“全部”选项值。`DkSegmentedControl` 提供带滑动底块的分段筛选；`DkOptionCard` 承载纯按钮单选卡片与主题预览卡；`DkRadio` 专注标准圆形表单单选；`DkFilterChips` 预留固定勾选槽位以保持零宽度抖动；`DkSwitch` 支持按压拇指微拉伸与桌面两端对齐设置行。 |
| 纵横标签页 | `DkVerticalTabs`、`DkTabs` | 页内双栏工作区（设置中心 `/settings/[section]` 与运行时配置 `/site/runtime-config`）统一采用 `DkVerticalTabs`，共用单根 `3px × 16px` 圆头弹性竖杠指示器，切换时前缘先行拉伸探出、尾端随后收拢落位，悬停内容轻移 `+3px`，按住当前项时竖杠微缩反馈。横向 `DkTabs` 共用胶囊滑块指示器并为选中字重预留宽度，窄屏溢出时自动折叠为紧凑选择菜单。 |
| 模态对话框 | `DkDialog`、`DkConfirmDangerDialog` | 基于 Reka UI `DialogRoot` 构建，全屏单层遮罩覆盖侧栏、顶栏和粘性表头并锁定背景滚动。嵌套菜单或日历优先响应 `Esc` 逐层退栈；关闭后经输入模态感知焦点归还机制恢复原触发控件焦点，鼠标关闭零残留键盘焦点环与粘留提示框。 |
| 提示与通知 | `DkTooltip`、`DkToastHost` | 全局共享 `220ms` 悬停触发与 `250ms` 相邻零延迟滑移窗口，指针移出容器即刻收起，弹层焦点归还期间自动抑制误弹。通知支持悬停或聚焦暂停计时，可在当前对话框内聚焦读取和关闭。 |
| 批量任务 | `DkBatchTaskBar` | Reka UI 进度条实时展示批量任务完成占比与退避状态。 |
| 复合工作区 | `DkDrawer`、`DkCommandPalette`、`DkDataTable`、`DkQueueItem` | Reka UI 管理抽屉和命令面板焦点，TanStack 管理表格与虚拟滚动。表格行按压保持零横向缩放偏移以严守列头对齐，首载渲染列对齐骨架行，翻页与重查挂载粘性表头进度条并对跨页旧行启用 `inert` 锁定；分栏审单队列统一通过 `DkQueueItem` 隔离批量复选框与主预览触发区。 |
| 排版、布局与反馈 | `DkText`、`DkCellMeta`、`DkKeyValue`、`DkCodeBlock`、`DkKbd`、`DkStack`、`DkGrid`、`DkSection`、`DkNavItem`、`DkAsyncBoundary`、`DkStageTransition`、`DkStateTransition`、`DkAnimatedList`、`DkCollapse`、`DkRouteProgress`、`DkSkeleton`、`DkLinearProgress`、`DkBanner` | 统一全站阅读层级、双行实体单元格、受管导航项、区块节奏与四态异步边界；页签、向导与审单详情面板按序执行高度锚定的双向 `out-in` 过渡；热刷新进度条完成最短驻留与满格淡出收尾，减弱动效开启时自动降级为 `0ms` 静态色面。 |

应用与业务层仅从 `@dokidoki/ui` 导入语义组件。所有按钮、纯图标按钮、筛选芯片、菜单项、选择项、导航链接与可交互表面统一使用 `packages/ui/src/motion-ripple/directive.ts` 封装的 `v-ripple`（直接复用 `KIRAKIRA-Cerasus` 官方采用的 `vue-directive-ripple`）。

---

## 设置中心与动态设计系统配置

顶栏「外观」按钮、诊断按钮、命令面板与 `Ctrl+,` / `Ctrl+Shift+D` 统一导航至双栏独立滚动的设置中心（`/settings/[section]`）。左侧粘性分类栏集成跨分类实时过滤框（`搜索设置`）与 7 个分段（`appearance`、`layout`、`motion`、`language`、`preferences`、`shortcuts`、`diagnostics`），右上角关闭按钮返回进入设置前的工作区路由并保留查询参数与触发焦点。初始化向导与登录页保留独立语言和明暗切换。

| 设置 | 可见效果 |
|---|---|
| `themeType` | 浅色、深色或跟随系统，由 3 张微缩界面预览卡驱动（声明 `:ripple="false"` 让位于全屏过渡）。明暗翻转时浅色层始终置顶：深转浅从点击坐标向外扩散 `::view-transition-new(root)`，浅转深将 `::view-transition-old(root)` 向点击坐标收拢；键盘触发取目标控件几何中心，系统色板变化取视口中心，开启减弱动效时瞬时切换。 |
| `themeColor`、`themeColorCustom` | 8 张 OKLab 感知色彩空间预设色卡与自定义色工作室（`Make It Yours` 六位十六进制色值），背景与中性容器保持零色度纯净灰阶。自定义色优先，选择预设色自动清除自定义色。 |
| `cornerRadius`、`sharpAppearanceMode` | 四档全局圆角倍率（`sharp` `0x`、`subtle` `0.65x`、`default` `1x`、`soft` `1.35x`）驱动 `data-radius` 与 `--dk-radius-scale`，并与 `sharpAppearanceMode` 双向兼容。 |
| `density`、`fontScale` | 三档界面密度（`compact`、`comfortable`、`spacious`）与四档字阶倍率（`0.92`、`1`、`1.08`、`1.15`）实时更新 `data-density` 与 `--dk-font-scale`。 |
| `coloredSidebar`、`flatAppearanceMode` | 彩色侧栏切换主题色底与高对比前景；扁平模式取消卡片与弹层阴影并将海拔归零，保留键盘焦点环。 |
| `motionScale`、`pageTransition`、`rippleEnabled`、`reducedMotion` | 支持三档动效速率（`0.75`、`1`、`1.3`）、四档路由页面过渡风格（`slide`、`fade`、`scale`、`none`）、独立点击水波纹开关（`data-ripple`）与减弱动效总开关。 |
| `loadingStyle`、`skeletonAnimation` | 支持三种加载与刷新过渡模式（`veil` 柔光过渡、`skeleton` 骨架重绘、`minimal` 极简静默）、三种骨架屏动效（`shimmer`、`pulse`、`static`）及设置页内联实时刷新沙盒。 |
| `locale`、`timezone`、`unitSystem`、`dataSaverMode`、`defaultPageSize` | 统一同步五语种界面词包、后端 `Accept-Language`、IANA 时区、度量单位、省流媒体档位与数据表默认分页条数（`20` / `50` / `100`）。 |

偏好状态按三层归属管理：账户漫游偏好以 `GET/PATCH /api/v1/me/settings`（附服务端只读 `explicitFields`）为权威，并在本机 `dokidoki:console:prefs:v2` 维护最多 5 个账号的 LRU 本地镜像、`pendingSync` 快刷补偿槽与宿主隔离摘要 Cookie `dk_console_prefs`；本机动态设计系统令牌（圆角档位、字阶倍率、动效速率、页面切换风格、水波纹开关、桌面侧栏折叠态与默认页大小）存于工作台设备槽位；未登录态偏好支持「跟随系统 / 浅色 / 深色」三态循环，在初始化向导、含未配置字段的新账号首登或登录页当次手改后自动增量写入账号，退出登录与会话过期时将非敏感显示偏好保留至登录页余温槽。修改失败时按字段恢复已确认值并提示重试，设置中心提供一键恢复默认入口，多标签页通过 `storage` 事件与 `BroadcastChannel('dokidoki:prefs')` 实时同步。首屏 `<head>` 引导脚本与偏好存储键集中收口于零依赖子路径 `@dokidoki/ui/boot-script`（`packages/ui/src/tokens/boot-script.ts`），由 `apps/console/server/plugins/theme-hydration.ts` 在 Nitro `render:html` 阶段动态插在 `<meta charset="utf-8">` 之后、样式表之前，在首帧前同步还原 `lang`、主题色板、动态尺寸/动效令牌、侧栏折叠态及 `data-booting` 过渡屏蔽标记，并支持开发态热重编即时生效。

## 按压与焦点

填充式文本框、数字框和选择框共用厚 `2px` 的焦点线。它从中心向两侧展开，由输入表面的圆角裁切。范围说明、校验提示和展开的菜单位于裁切区域外。日期字段支持键盘分段编辑和日历选择，可清空或回到今天。纯日期按 `YYYY-MM-DD` 提交，本地日期时间保留时分，由调用方处理时区。

命令面板顶部是通栏搜索框。空值时标签占据输入行，聚焦或已有输入时标签上移。右端的搜索按钮占 `44 × 44px`，与面板右沿对齐。清空按钮出现在它左侧，清空后焦点回到输入框。两个按钮均有本地化的无障碍名称，悬停时不弹出工具提示。[KIRAKIRA 搜索框](https://github.com/KIRAKIRA-DOUGA/KIRAKIRA-Cerasus/blob/56996ceb4145b4410a5b4a274a3233092c679147/components/TextBox.vue)

结果按图标列和文字列对齐，分组说明在命令名称下方。提权徽章与快捷键位于行尾，窄屏下换到说明下方。移动指针或按上下方向键选择结果，按回车或点击搜索按钮执行。面板底部的「搜索语法」可展开查看实体直达示例。

按钮、纯图标按钮、筛选芯片、菜单项、表格行、导航链接与可点击卡片统一采用 `vue-directive-ripple`（配置对齐 KIRAKIRA-Cerasus `plugins/vue/ripple.ts`：`accelerateOnRelease: false`、`materialDesignVersion: 2`）：每次按压从触点以 `1000ms` `cubic-bezier(0, 0, 0, 1)` 向外舒展扩散，连点时多道水波叠加共存，松开后以 `500ms` 曲线消散；宿主建立 `isolation: isolate` 层叠上下文并将 `.ripple-circle` 置于 `z-index: -1`，确保波纹始终在前景文字与图标下层流动。键盘激活与减弱动效模式切换为无扩散动画的静态按压层。[KIRAKIRA 涟漪配置](https://github.com/KIRAKIRA-DOUGA/KIRAKIRA-Cerasus/blob/develop/plugins/vue/ripple.ts) · [vue-directive-ripple](https://github.com/otomad/vue-directive-ripple)

导航卡片悬停时轻抬，按下时回落，指针留在卡片上松开时恢复悬停高度。主链接支持回车和在新标签页打开，卡片内的次操作各自接收按压。侧栏保留当前页的底色，经过相邻项时，该项显示悬停反馈。

列表及表格的主操作可用键盘聚焦并激活。`DkDataTable` 使用 `row-action-label` 为每行生成带记录标识的主操作，鼠标整行点击与键盘激活均触发 `row-click`。在同一行勾选、编辑或打开菜单时，仅执行对应的行内操作。静态卡片和行不占用 Tab 顺序。

## 工作台布局

| 区域 | 布局与行为 |
|---|---|
| 侧栏 | 业务域贡献页面，宿主按权限生成分组。空组隐藏，单页组直接链接，多页组展开后显示页面链接。宽侧栏默认展开当前组，一次展开一组。折叠为图标栏后，点击组图标或用键盘激活可打开 `DkNavFlyout`，初始焦点在当前页或首个链接。手机通过顶栏按钮平滑侧滑打开侧栏并锁定背景。 |
| 顶栏 | 顶栏随页面滚动保持可见，容纳导航开关、命令搜索、提权状态、语言、外观和诊断入口；下滚离开顶部时自动切换为通透表面分离层（扁平模式下切换为无阴影明度阶梯）。 |
| 正文 | `DkInsetCanvas` 从顶栏下方延展至视口底部。长页面使用文档滚动，传统滚动条预留宽度。业务页通过 `DkWorkPage` 提供标题、说明、操作区与路由到达过渡，窄屏下操作自然换行。 |
| 巡查面板 | `DkReviewPanel` 分开标题、工具栏与结果视口，在途查询于结果槽顶沿显示 `DkLinearProgress`。视频巡查的列表和处置面板在同一网格内等高，窄屏按业务顺序排列。查询和空状态都保留在各自的结果区内。 |
| 总览 | `overview.kpi.cards@1` 的指标卡随可见贡献数和正文宽度换列，支持结构化首载骨架与热刷新进度条。服务探针与快捷操作分别使用 `overview.health.probes@1` 和 `overview.quick-actions@1`。 |

侧栏仅导航列表滚动，品牌、社区链接和账号操作保留在上下两端。当前页链接使用主题色胶囊与 `aria-current="page"`。图标栏浮层优先靠右打开，遇到视口边缘时调整位置。按 Esc 返回组按钮，点击浮层之外的控件可直接操作该控件。

## 表面色阶

背景与容器采用与种子色色相解耦的零色度中性灰阶，且静态 `surfaces.css` 与运行时 `palette.ts` 保持 1:1 严格一致，避免主题色污染大面积阅读画布。浅色模式下侧栏、卡片与浮层使用纯白 `--md-sys-color-surface-container-lowest`（`#ffffff`），工作区画布使用 `--dk-surface-canvas`（`#f6f6f6`），卡片内部行与快捷磁贴使用 `--dk-surface-subtle`（`#f7f7f7`），输入与结果槽使用 `--dk-surface-inset` / `--dk-surface-field`（`#f0f0f0`）；深色模式从 `#101010` 逐级提亮至 `#2b2b2b`。品牌种子色在 OKLab 空间衍生主操作色、清透激活微底与高可读同色系前景文本，交互式切换明暗或种子色时各表面平滑过渡。

同一查询工具栏内的输入、选择和操作按钮共用 `36px`（`--dk-control-height`）的容器高度和圆角；顶栏工具条内的导航开关、搜索触发器、提权状态、语言选择与图标工具共用 `34px`（`--dk-compact-height`）等高基线。标题、工具栏、结果及分页按数据浏览顺序排列。[Carbon 数据表布局](https://carbondesignsystem.com/components/data-table/usage/)

## 键盘操作

| 按键 | 作用 |
|---|---|
| `Ctrl+K` 或 `⌘K` | 打开命令面板，可搜索各域命令或输入实体标识。 |
| `Ctrl+,` 或 `⌘,` | 打开设置中心的外观与动态令牌工作区（`/settings/appearance`）。 |
| `Ctrl+Shift+D` | 打开设置中心的微内核与设计系统令牌诊断工作区（`/settings/diagnostics`）。 |
| `/` | 聚焦正文首个可见搜索框。编辑文本或操作弹层时保留原有输入行为。 |
| `Enter` | 在支持提交的查询框中执行查询。输入法组词期间保留选词行为。 |
| `F8` | 聚焦通知区，可用 Tab 访问关闭和复制操作。 |
| `Esc` | 关闭当前菜单、对话框或展开的手机导航。 |

高危操作保留目标、原因或确认条件。标准弹窗打开时，焦点落在显式指定 `autofocus` 的控件或标题上。嵌套菜单先响应 Esc，弹窗关闭后焦点回到仍在页面上的触发控件。

## 工作区和命令的语义

| 使用位置 | 组件与约定 |
|---|---|
| 跨日统计 | `DkDateRangePicker` 维护起止两端，在同一日历内选择范围。快照、期间累计和同比较分别使用各自响应字段；缺少样本显示「—」。 |
| 低频操作 | 页头的维护入口使用 `maintenance`，提权入口使用 `security`。查询工具栏仅包含过滤和刷新。破坏性写入在确认视图中列出对象与影响。 |
| 分屏工具 | 1024px 及以下将外观、主题和诊断收进 `DkActionMenu`。语言菜单、工具菜单和提示框的色面样式绑定到浮层内容，定位包装元素仅负责避障和锚定。 |
| 列表状态 | `DkDataTable` 通过 `loading`、`failed`、`@retry` 和本地化空态区分等待、失败与空列表。有记录时，表头和虚拟行采用同一最小宽度，宽表在数据窗口内横向滚动。虚拟行按内容实测高度，本页全选保留其他页的选择。空列表和失败状态沿可见宽度展示，不绘制表头。 |
| 单项授权 | 服务端校验每次请求。侧栏和工作区入口共用导航贡献的权限要求。直接访问无权工作区时保留外壳、显示返回入口，不挂载业务页面。复合路由依据当前账号权限选定页签，并在首次加载和变更筛选时限制请求范围。 |
| 动效与反馈 | 导航按压层锚定于链接自己的数据属性。路由更改链接的激活类时，裁剪层仍跟随同一链接的边界。松开、窗口失焦、指针离开或取消后，动画与临时节点一并回收。 |

中性背景与灰阶保持零色度，主操作、当前导航、激活页签、选中筛选芯片和焦点指示使用品牌主题色；已激活的高危提权窗口使用琥珀色，维护入口使用蓝灰色。成功、警告、错误和信息同时显示文字或图标。表格数字与 KPI 使用等宽数字。

[逐页能力与验收范围](console-workflows.md)
