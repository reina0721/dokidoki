# 设计系统、空间布局与涟漪交互

[← 上一篇：大体量承载与平台工程底座](scale-and-platform.md) · [架构设计总索引](overview.md) · [下一篇：架构守卫与分阶段实施路线 →](guards-and-roadmap.md)

控制台通过 `@dokidoki/ui` 使用 Material Design 3 色彩与表面体系。按钮、纯图标按钮、筛选芯片、菜单项、导航链接与可交互卡片及表格行统一由 `vue-directive-ripple` 提供 KIRAKIRA 同源多波水波纹；Material Web 提供文本框、选择框、复选框、单选框、开关、标签页、对话框与线性进度条；Reka UI 管理浮层、日期选择、提示和通知。三者共用亮暗色板、密度、圆角与动效令牌。

## 控件与交互

| 场景 | Vue 组件 | 渲染与交互 |
|---|---|---|
| 操作与表单 | `DkButton`、`DkIconButton`、`DkField` | 按钮区分主操作、次要操作、提权、维护与高危写入。图标按钮提供本地化名称与键盘提示。文本框支持校验，搜索框支持清空并恢复焦点。 |
| 日期 | `DkField`、`DkDateRangePicker` | 日期与本地日期时间使用分段输入和日历。范围选择支持编辑两端，点击应用才提交整段日期，关闭日历保留原选区。 |
| 选择与筛选 | `DkSelect`、`DkRadio`、`DkFilterChips`、`DkCheckbox`、`DkSwitch` | 表单选择器使用 Material Web。顶栏使用 `DkSelect appearance="compact"` 展示当前语言，Reka UI 负责菜单定位、键盘选择与焦点返回。`DkSelect` 保留选项的字符串值，空字符串可表示“全部”。 |
| 标签页 | `DkTabs` | 标签页按业务 ID 切换，轨道共用一个胶囊指示器。标签为选中字重预留宽度，点击时各按钮保持原位。徽标宽度变化时，指示器重新对齐。窄屏折叠菜单的按钮按最长选项预留空间。 |
| 模态对话框 | `DkDialog`、`DkConfirmDangerDialog` | `v-model:open` 控制开闭。浏览器顶层的 `dialog::backdrop` 同时覆盖侧栏、顶栏和粘性表头，背景页面在弹窗打开期间锁定滚动。可关闭的弹窗把关闭按钮放在标题右侧，底部保留业务操作。 |
| 提示与通知 | `DkTooltip`、`DkToastHost` | 图标提示随悬停或键盘聚焦出现。通知容许悬停或聚焦暂停计时，可在当前对话框内读取和关闭。 |
| 批量任务 | `DkBatchTaskBar` | Material Web 线性进度条显示已完成任务占比。 |
| 复合工作区 | `DkDrawer`、`DkCommandPalette`、`DkDataTable` | Reka UI 管理抽屉和命令面板焦点，TanStack 管理表格与虚拟滚动。内部字段和分页选择器复用同一组表单控件。 |

应用与业务层从 `@dokidoki/ui` 导入语义组件。客户端在 `packages/ui/src/material-adapter/registry.ts` 按需注册表单、标签页与对话框自定义元素；所有按钮、纯图标按钮、筛选芯片、菜单项、导航链接与可交互表面统一使用 `packages/ui/src/motion-ripple/directive.ts` 封装的 `v-ripple`（直接复用 `KIRAKIRA-Cerasus` 官方采用的 `vue-directive-ripple`）。

---

## 外观与区域偏好

顶栏的「外观」弹窗按「外观」与「区域与数据」两个页签组织。外观页签提供主题模式、预设色、自定义色、彩色侧栏、直角、扁平和减弱动效设置；区域与数据页签提供界面语言、IANA 时区（附当前设备时区快捷切换）、度量单位与省流预览模式。自定义色使用六位十六进制色值。初始化向导与登录页提供语言和明暗切换。

| 设置 | 可见效果 |
|---|---|
| `themeType` | 浅色、深色或跟随系统。选择跟随系统时，系统外观变化会即时更新色板。 |
| `themeColor`、`themeColorCustom` | Material Color Utilities 从种子色计算亮暗色板。自定义色优先，选择预设色会清除自定义色。 |
| `coloredSidebar` | 导航区域使用主题色调，正文画布继续使用表面色。 |
| `sharpAppearanceMode` | 控件容器、卡片、弹层及导航项使用直角。单选标记等用于识别控件的固有形状保留。 |
| `flatAppearanceMode` | 卡片和弹层取消装饰阴影，Material 海拔归零。键盘焦点仍可见。 |
| `reducedMotion` | 个人偏好或系统减弱动效任一开启时，按压使用静态反馈，浮层减少位移，并即时响应系统 `prefers-reduced-motion` 变化。 |
| `locale`、`timezone`、`unitSystem`、`dataSaverMode` | 顶栏与区域页签共用同一偏好写通道，统一同步界面词包、后端 `Accept-Language`、时间与数值格式化及省流媒体档位。 |

偏好状态按三层归属管理：账户漫游偏好以 `GET/PATCH /api/v1/me/settings`（附服务端只读 `explicitFields`）为权威，并在本机 `dokidoki:console:prefs:v2` 维护最多 5 个账号的 LRU 本地镜像、`pendingSync` 快刷补偿槽与宿主隔离摘要 Cookie `dk_console_prefs`；桌面侧栏折叠态与路由级默认页大小仅存于本机工作台槽位；未登录态偏好支持「跟随系统 / 浅色 / 深色」三态循环，在初始化向导、含未配置字段的新账号首登或登录页当次手改后自动增量写入账号，退出登录与会话过期时将非敏感显示偏好保留至登录页余温槽。修改失败时按字段恢复已确认值并提示重试，`AppearanceSettings` 底部提供一键恢复默认入口，多标签页通过 `storage` 事件与 `BroadcastChannel('dokidoki:prefs')` 实时同步。首屏 `<head>` 引导脚本与偏好存储键集中收口于零依赖子路径 `@dokidoki/ui/boot-script`（`packages/ui/src/tokens/boot-script.ts`），由 `apps/console/server/plugins/theme-hydration.ts` 在 Nitro `render:html` 阶段动态插在 `<meta charset="utf-8">` 之后、样式表之前，在首帧前同步还原 `lang`、主题色板、减弱动效、侧栏折叠态及 `data-booting` 过渡屏蔽标记，并支持开发态热重编即时生效。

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
| 侧栏 | 业务域贡献页面，宿主按权限生成分组。空组隐藏，单页组直接链接，多页组展开后显示页面链接。宽侧栏默认展开当前组，一次展开一组。折叠为图标栏后，点击组图标或用键盘激活可打开 `DkNavFlyout`，初始焦点在当前页或首个链接。手机通过顶栏按钮打开侧栏。 |
| 顶栏 | 顶栏随页面滚动保持可见，容纳导航开关、命令搜索、提权状态、语言、外观和诊断入口。 |
| 正文 | `DkInsetCanvas` 从顶栏下方延展至视口底部。长页面使用文档滚动，传统滚动条预留宽度。业务页通过 `DkWorkPage` 提供标题、说明与操作区，窄屏下操作自然换行。 |
| 巡查面板 | `DkReviewPanel` 分开标题、工具栏与结果视口。视频巡查的列表和处置面板在同一网格内等高，窄屏按业务顺序排列。查询和空状态都保留在各自的结果区内。 |
| 总览 | `overview.kpi.cards@1` 的指标卡随可见贡献数和正文宽度换列。服务探针与快捷操作分别使用 `overview.health.probes@1` 和 `overview.quick-actions@1`。 |

侧栏仅导航列表滚动，品牌、社区链接和账号操作保留在上下两端。当前页链接使用主题色胶囊与 `aria-current="page"`。图标栏浮层优先靠右打开，遇到视口边缘时调整位置。按 Esc 返回组按钮，点击浮层之外的控件可直接操作该控件。

## 表面色阶

主题种子产生 MD3 中性色板。亮色的容器色调从 100 递减至 90，暗色从 4 递增至 22。画布、卡片、结果区、输入和浮层分别使用 `--dk-surface-canvas`、`--dk-surface-card`、`--dk-surface-inset`、`--dk-surface-field` 和 `--dk-surface-overlay`。改变种子或切换明暗时，各区域共同更新。[Material 颜色角色](https://m3.material.io/styles/color/roles)

同一查询工具栏内的输入、选择和操作按钮共用 40px 的高度和圆角。行内次要操作可以采用紧凑尺寸。标题、工具栏、结果及分页按数据浏览顺序排列。[Carbon 数据表布局](https://carbondesignsystem.com/components/data-table/usage/)

## 键盘操作

| 按键 | 作用 |
|---|---|
| `Ctrl+K` 或 `⌘K` | 打开命令面板，可搜索各域命令或输入实体标识。 |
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

中性色板按主题色相生成，容器采用低彩度的色阶。主操作、选中状态和焦点使用品牌色；提权使用琥珀色，维护使用蓝灰色。成功、警告、错误和信息同时显示文字或图标。表格数字与 KPI 使用等宽数字。

[逐页能力与验收范围](console-workflows.md)
