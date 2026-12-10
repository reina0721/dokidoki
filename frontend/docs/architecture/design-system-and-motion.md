# 设计系统、空间布局与涟漪交互

[← 上一篇：大体量承载与平台工程底座](scale-and-platform.md) · [架构设计总索引](overview.md) · [下一篇：架构守卫与分阶段实施路线 →](guards-and-roadmap.md)

控制台通过 `@dokidoki/ui` 使用 Material Design 3。亮暗色板、紧凑密度和表面圆角由共享令牌控制。

## 控件与交互

| 场景 | Vue 组件 | 渲染与交互 |
|---|---|---|
| 操作与表单 | `DkButton`、`DkIconButton`、`DkField` | Material Web 按钮与文本框。纯图标操作提供本地化名称。日期和本地日期时间使用 Reka UI 分段输入和共享日历，日历语言跟随控制台。 |
| 选择与筛选 | `DkSelect`、`DkRadio`、`DkFilterChips`、`DkCheckbox`、`DkSwitch` | 表单选择器使用 Material Web。顶栏使用 `DkSelect appearance="compact"` 展示当前语言，Reka UI 负责菜单定位、键盘选择与焦点返回。`DkSelect` 保留选项的字符串值，空字符串可表示“全部”。 |
| 标签页与弹窗 | `DkTabs`、`DkDialog`、`DkConfirmDangerDialog` | Material Web 标签页与模态对话框。标签页使用业务 ID 和随选择移动的胶囊指示器，对话框通过 `v-model:open` 同步。 |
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

## 工作台布局

| 区域 | 布局与行为 |
|---|---|
| 侧栏 | 分组导航由各域贡献，按权限过滤。当前页使用主题色胶囊。导航列表独立滚动，品牌、社区链接和账号操作保留在上下两端。桌面可折叠为图标栏，手机通过顶栏按钮打开导航。 |
| 顶栏 | 顶栏随页面滚动保持可见，容纳导航开关、命令搜索、提权状态、语言、外观和诊断入口。 |
| 正文 | `DkInsetCanvas` 从顶栏下方延展至视口底部。长页面使用文档滚动。业务页通过 `DkWorkPage` 提供标题、说明与操作区，窄屏下操作自然换行。 |
| 巡查面板 | `DkReviewPanel` 分开标题、工具栏与结果视口。视频巡查的列表和处置面板在同一网格内等高，窄屏按业务顺序排列。查询和空状态都保留在各自的结果区内。 |
| 总览 | `overview.kpi.cards@1` 的指标卡随可见贡献数和正文宽度换列。服务探针与快捷操作分别使用 `overview.health.probes@1` 和 `overview.quick-actions@1`。 |

## 表面色阶

主题种子产生 MD3 中性色板。亮色的容器色调从 100 递减至 90，暗色从 4 递增至 22。画布、卡片、结果区、输入和浮层分别使用 `--dk-surface-canvas`、`--dk-surface-card`、`--dk-surface-inset`、`--dk-surface-field` 和 `--dk-surface-overlay`。改变种子或切换明暗时，各区域共同更新。[Material 颜色角色](https://m3.material.io/styles/color/roles)

同一查询工具栏内的输入、选择和操作按钮共用 40px 的高度和圆角。行内次要操作可以采用紧凑尺寸。标题、工具栏、结果及分页按数据浏览顺序排列。[Carbon 数据表布局](https://carbondesignsystem.com/components/data-table/usage/)

## 键盘操作

| 按键 | 作用 |
|---|---|
| `Ctrl+K` 或 `⌘K` | 打开命令面板，可搜索各域命令或输入实体标识。 |
| `/` | 聚焦正文首个可见搜索框。编辑文本或操作弹层时保留原有输入行为。 |
| `Enter` | 在支持提交的查询框中执行查询。输入法组词期间保留选词行为。 |
| `Esc` | 关闭当前菜单、对话框或展开的手机导航。 |

搜索框有值时可清空并继续输入。高危操作保留目标、原因或确认条件，标准对话框关闭后焦点回到触发控件。
