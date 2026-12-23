# 光学亚克力与动效系统

[← 上一篇：跨端架构与选型边界](overview-and-cross-platform.md) · [前端文档](../README.md) · [下一篇：页面装配、空间编排与多体裁组合 →](composition-and-choreography.md)

`packages/design-system` 承载社区客户端全部色彩令牌、五语种 CJK 字族路由、无框光学亚克力、O(1) 委托跟色水波纹、五彩纸屑微庆典、昼夜视图过渡、统一 `26 / 32 / 38 / 44px` 几何控制网格、无障碍基础组件族与声明式空间编排原语。`app-shell`、`domains/*` 与 `apps/*` 统一消费设计系统导出的受管原语（单一按钮权重词表 `primary | secondary | tertiary`）与 `--dkf-*` 语义令牌，静态守卫禁止在设计系统外散落裸色值、裸写原生 `<button>` / `<input>` / `<select>` / `<textarea>` 或内联覆盖原语几何尺寸与过渡曲线。

## 净白画布、多空间色彩与可选柔光壁纸

1. **纯净画布与零色雾秩序**：浅色默认主画布 `--dkf-bg` 固定为纯净白 `#ffffff`（占视口 90% 以上面积），内凹输入槽、验证码格与分页底轨固定为无色相净灰 `rgb(0 0 0 / 0.034)`，深色主画布为 `#141416`、提亮层为 `#1e1f23`。切换任意主题色均保持画布与骨架屏纯净无色雾。用户仅在设置工作台显式开启可选背景壁纸预设时，画布才叠加高明度柔光保护遮罩以维持正文对比度，一键复位即刻回到纯净 `#ffffff`。
2. **高明度主色、OKLab 十阶色板、动态跟色波纹与多空间拾色器**：出厂默认主色为清透樱花粉 `#f06e8e`（内置 7 组二次元角色清透色板、支持 `deriveOklabColorRamp` 10 阶 OKLab 感知梯队派生与 `HSB / HSL / RGB` 三模式通道数值输入、全键盘方向键与 Alpha 轨的 2D 光谱 `ColorPicker`，分离 `onValueChange` 实时预览与 `onValueCommit` 存储落点），并配套清透翠绿 `--dkf-success`（`#10b981`）、明亮琥珀 `--dkf-warning`（`#f59e0b`）与清亮珊瑚红 `--dkf-danger`（`#ef4444`）。悬停态与水波纹（`--dkf-ripple-neutral / tinted / success / warning / danger / on-accent`）及通知光晕（`--dkf-glow-accent / success / warning / danger`）均随当前种子色与语义色在 `OKLab` 中实时派生，实心表面在相对亮度 `Y > 0.42` 时自动将前景墨水翻转为深色 `#18181b`。
3. **银灰主导空气阴影、首帧防闪白与浏览器 `theme-color` 同步**：环境阴影由 `80%` 浅银灰 `#b3b3b3` 与 `20%` 主题色在 `OKLab` 混合后以低不透明度弥散；`tokens/boot-script.ts` 在 `<head>` 样式表之前同步锁定 `data-theme`、`data-seed`、`data-acrylic`、`data-colored-dock`、`data-wallpaper`、`data-reduced-motion` 并即时同步 `<meta name="theme-color">`（运行期切换明暗或跟随系统主题时经 `syncThemeColorMeta` 实时刷新）。

## 零外描边块面、共线几何与 GPU 合成器约束

| 图层类别 | 承载元素 | 材质与合成器约束 |
|---|---|---|
| 内容舞台（无框融白） | 三态作品卡 `ThumbCard`（`grid / list / tile`）、弹性毛毛虫页签 `TabBar`、双层裁切反白分段器 `Segmented`、全链路 `<Field>` 表单与时间族（`TextField` / `Textarea` / `RichCommentBox` / `TimecodePicker` / `DatePicker` / `DateTimePicker` / `OtpInput` / `NumberField` / `TagInput`）、选择与双极滑条族（`Switch` / `Checkbox` / `RadioGroup` / `Slider`）、实测滑块分页与一体式手风琴（`Pagination` / `Accordion`）、图像裁剪器 `ImageCropper`、16 步弹性角标水印 `ShadingIcon` 与全码状态舞台 `StatusStage`（`233 / 403 / 404 / 500 / 502 / 503 / offline`） | 统一 `border: 0`；同行控件严格对齐 `32px / 38px / 44px` 高度网格；输入框聚焦或报错自动经 `DkfFieldContext` 传导底部 `2px` 主题色/珊瑚红指示条并在非法提交时触发阻尼摇头；`ImageCropper` 采用纯 CSS 棋盘格与 8 点圆形控制柄（零 PaintWorklet MIME 依赖）。 |
| 一级无框亚克力浮层 | 悬浮胶囊 Dock（配 `Tooltip`）、吸顶搜索顶栏（含 `BrandLogo`、`Autocomplete` 与快捷键聚焦微脉冲）、`Flyout` / `Popover`、`EmojiKaomojiPicker`、时间与日期滚轮浮窗、`Select` / `Combobox` / `Autocomplete` 下拉层、`DropdownMenu`（紧凑级联与快收离场）/ `ContextMenu`（`0ms` 瞬开）、`HoverCard`（`420ms` 冷却窗热交接）、基于 `@base-ui/react/toast` 的五语义着色发光紧凑叠卡 `ToastStack`（支持 `bottom-right` 与 `top-center`） | `border: 0`，双写 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(20px) saturate(180%)`，锁死静态圆角，按 `data-side` 叠加方位微移与非对称快收离场，退场首帧 `pointer-events: none`。 |
| 二级无框亚克力浮层 | 三阶风险分级提示框 `AlertModal`（`info/success` 清透软关闭，`warning/danger` 或显式 `dismissible={false}` 去饱和灰幕与钟摆摇晃）、高危确认窗 `AlertDialog`（`useConfirmQueue`）、`Dialog`（`dismissible={false}` / `unsavedChanges` 同步拦截外部点击与 `Esc` 摇晃）、基于 `@base-ui/react/drawer` 全方向合成器跟手的 `Drawer`（`unsavedChanges` 轴向阻尼微震）、60fps 速度识别快划与 `1x` 下拉收起 `Lightbox`、可检索多栏「设置与个性化工作台」（含实时微缩舞台预览） | `border: 0`，双写 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(28px) saturate(180%)`，退场首帧即刻 `pointer-events: none` 并走非对称快收退场，退场期全程冻结载荷与变换并于 `onOpenChangeComplete(false)` 闭环复位。 |

**GPU 合成器与分包约束（由 `tests/arch/*` 强制校验）**：
- 所有带 `backdrop-filter` / `-webkit-backdrop-filter` 的表面均锁死静态圆角，其 `transition` **禁止包含 `border-radius`、`width`、`height` 或 `all`**；命中 `prefers-reduced-transparency: reduce`、`prefers-contrast: more` 或 `data-acrylic="off"` 时自动退回干净实心表面。
- 常规按钮保持恒定温润圆角，禁止对 `>= 100px` 哨兵圆角做过渡或对 `border-radius` 套过冲 `linear()` 曲线。
- `packages/design-system/package.json` 声明 `"sideEffects": ["./src/styles/*.css", "*.css"]` 保障未引用原语 100% Tree-Shake；`/dev` 开发测试总控台与 `/dev/components` 全生态组件靶场均拆为独立 `React.lazy` 异步分包并受环境开关门控，对正式路由首屏体积零拖累。

## 触觉物理、四层立体反馈与昼夜圆切

1. **具名缓动曲线、三档非对称按压阻尼与 O(1) 全局委托跟色波纹**：核心动效统一消费 `:root` 定义的具名缓动令牌——`--dkf-ease-out-max`（`cubic-bezier(0, 0, 0, 1)`）、`--dkf-ease-expo-out`（`cubic-bezier(0.19, 1, 0.22, 1)`）、`--dkf-ease-out-smooth`（`cubic-bezier(0.1, 0.9, 0.2, 1)`）、`--dkf-ease-out-damped`（`cubic-bezier(0.16, 1, 0.3, 1)`）、`--dkf-ease-back-out`（`cubic-bezier(0.175, 0.885, 0.32, 1.275)`）、`--dkf-ease-swing`（`cubic-bezier(0.39, 0.575, 0.565, 1)`）、`--dkf-ease-in-out-smooth`（`cubic-bezier(0.4, 0, 0.2, 1)`）、快收离场 `--dkf-ease-in-fast`（`cubic-bezier(0.6, 0, 1, 0.8)`）与多节点线性弹簧 `--dkf-ease-icon-spring`，样式表与视图过渡脚本在 `:root` 外禁止散落匿名 `cubic-bezier(...)`。按压缩放严格收敛为三档语义令牌：`--dkf-press-card`（`0.984`，卡片与手风琴）、`--dkf-press-control`（`0.972`，按钮/标签/选项/分段/页码）、`--dkf-press-icon`（`0.90`，软图标按钮与微小热区），按下阶段约 `95ms` 快沉贴手、松手阶段约 `240ms` 柔韧回弹。水波纹采用 `document` 级单监听 O(1) 事件委托引擎（`rippleProps` / `data-dkf-ripple`），配合 `70ms` / `8px` 触屏滚动防误触、嵌套控件隔离（`closest('[data-dkf-ripple]')`）与实时遥测（`subscribeRippleTelemetry`），所有原语内部原生 `<button>` 均由静态守卫强制纳入水波纹体系；开启 `reducedMotion` 时执行双轨语义降级，剥离空间位移、摇晃、圆切与礼花粒子，同时保活功能性加载旋转器、温和呼吸的不定态进度条、通知倒计时与原地透明度过渡。
2. **四层立体反馈与三阶风险 `ModalShell` 骨架**：按打断等级严格分工——（1）轻量非阻断提示由 `ToastStack` 承载，图标圆章、正文墨水、语义光晕与底部 `2px` 进度条全量随 `info / success / warning / danger / loading` 语义着色，悬停或聚焦自动冻结计时并桥接展开态卡片间隙；（2）单按钮知会与必读提醒由 `AlertModal`（`useAlertQueue` / `showAlert`）承载，默认按风险自动分流——`info / success` 采用清透不灰幕与外部点击/`Esc` 顺滑软关闭（`success` 叠翠绿柔光），`warning / danger` 或显式 `dismissible: false` 启用去饱和聚焦幕布并拦截外部点击与 `Esc` 触发顶部轴心钟摆摇晃；（3）不可逆危险操作由 `AlertDialog`（`useConfirmQueue` / `confirm`）承载，默认聚焦安全「取消」键，点外部空白触发钟摆摇晃、按 `Esc` 安全归结取消；`AlertModal` 与 `AlertDialog` 共用同一 `BlockingAlertShell`（`--dkf-z-alert: 118` 高于常规模态 `--dkf-z-modal: 95` 与浮层 `--dkf-z-popover: 112`、双色面卡身、圆形语义图标与内部 `ScrollArea` 正文防溢），全系浮层均实现退场载荷冻结与 `onOpenChangeComplete` 闭环复位；（4）表单校验失败（`TextField` / `Textarea` / `OtpInput` / `TagInput` / `Autocomplete` / `DateTimePicker` / `FileDropzone`）共用 `useValidationShake` 就地触发水平阻尼摇头与底部珊瑚红指示条。
3. **弹性微交互、实测几何与零残留昼夜圆切**：`TabBar` 指示条采用前进/回退非对称双端点拉伸；`Segmented` 采用 `280ms` 双层同步 `clip-path` 反白文字覆层、`ResizeObserver` 实测几何与激活项按压微缩；`Slider` 与 `CapsuleSlider` 支持越界纯 `transform` 双曲橡皮筋伸展、双极零点指针微磁吸与程序化复位平滑滑回；`AnimatedStateIcon` 初次挂载静态直出、正向激活微弹而逆向取消零过冲收敛；`Checkbox`、`CheckCard`、`RadioGroup`、`Switch`、`Slider` 共用 `9px` 柔光触摸光环与两拍内填描边勾选动画；`ShadingIcon` 以 16 步 `22.5°` 弹性步进机械旋转点缀状态页与总控页角落；`syncDualThemePaletteStylesheet` 仅在种子色变化时预编译浅/深双态样式表，明暗切换退化为 `O(1)` 的 `data-theme` 单属性翻转与零残留圆形视图过渡（保持 `document.documentElement.style.length === 0`）。

## 组件职责正交选用矩阵

| 交互问题域 | 推荐原语与严格边界 | 禁止混用模式 |
|---|---|---|
| 切换与分栏（5 项） | `TabBar`（内容分区切换）、`Segmented`（2–5 项紧凑视图/模式互斥切换）、`SortControl`（带升序/降序二次翻转的排序条）、`ToggleGroup`（多选/表态切换组）、`Button variant="primary/secondary"`（动作触发或主题预设选择） | 禁止用 `Tag checked` 充当单选主题预设按钮或视图模式分段器。 |
| 选择与输入联想（4 项） | `Select`（少量固定枚举）、`Combobox`（可检索受控单选/多选枚举）、`Autocomplete`（自由文本输入 + 建议补全）、`TagInput`（自由创建、批量逗号粘贴与原位改名多标签） | 四类浮层共用 Portal 定位、`--available-height` 限高滚动与统一 `.dkf-option-item` 悬停逻辑微滑；禁止自建非 Portal 绝对定位下拉层。 |
| 弹窗与抽屉（3 项） | `Dialog`（复合表单/工作台，支持 `scrollBody={false}` 分栏滚动与 `unsavedChanges` 钟摆防呆）、`BlockingAlertShell`（`AlertModal` 提示 / `AlertDialog` 高危确认，始终压在常规模态之上）、`Drawer`（侧边队列 / 底部筛选抽屉） | 禁止直接手写裸弹层或跳过 `ModalShell` 另起一套 z-index 与关闭动画。 |
| 连续数值滑条（2 项） | `Slider`（常规表单、音量、时间区间、双极性中心零点与 RTL 镜像）、`CapsuleSlider`（仅限播放器与弹幕紧凑浮层的双层反白滑块） | 禁止在常规表单卡片中用 `CapsuleSlider` 替代 `Slider`。 |
| 图标与图像载体 | `SoftIconButton` 提供 `xs (26px, 带外扩热区) / sm / md / lg` 四档；真实媒体封面与头像统一经 `MediaImage` 渲染（固有宽高比、渐显、断链降级、剧透遮罩） | 禁止在设计系统外写 `style={{ width: '26px', height: '26px' }}` 或裸 `<div onClick>` 充当可点击画廊卡片。 |

## 容器滚动、浮层视口与 SPA 软导航红线

1. **Flex 感知 `ScrollArea` 高度传导**：`.dkf-scroll-area` 固定为 `display: flex; flex-direction: column; min-height: 0; overflow: clip`，其视口 `.dkf-scroll-area__viewport` 为 `flex: 1 1 auto; min-height: 0; overflow: auto`，滚动轨为绝对定位且不占用流式高度。在 `Dialog`、`Drawer`、`AlertModal` 等仅约束 `max-height` 的柔性父容器中，禁止回退为 `display: block` + `height: 100%`（否则高度坍缩为 `auto` 导致矮屏锁死无法滚动）。
2. **分栏工作台与移动软键盘避让**：`SettingsCenterModal` 采用 `Dialog scrollBody={false}` 固定顶部搜索栏与左侧分栏（窄屏切换为顶部固定横向 `TabBar`），右侧内容区与搜索结果各自独立包裹 `<ScrollArea>` 并懒加载拆分出首屏包；所有模态壳层与底部抽屉统一接入 `useVisualViewportOffset`（`--dkf-vkb-inset`）响应移动端软键盘视口收缩；桌面浮动 `Dock` 具备 `max-height: calc(100dvh - 32px); overflow-y: auto` 防截断，底部 `bottomSlot` 通过 `ResizeObserver` 实测让位；所有下拉浮层（`Select` / `Combobox` / `Autocomplete` / `TagInput` / `Menu` / `Popover` / `HoverCard`）均通过 Portal 脱离 `overflow: clip` 并遵循 `var(--available-height)` 限高滚动。
3. **SPA 软路由桥、RTL 镜像与跨页签同步**：`DesignSystemProvider` / `AppShellProvider` 注入 `renderLink`，`Button href`、`Tag href`、`Breadcrumb` 与 `BrandLogo` 内部站内链接自动走路由器软跳转（保留内存状态与持续播放），外链自动识别保持原生 `<a>`；关键方向控件（`Slider`、`CapsuleSlider`、`Segmented`、`ScrollArea`、选项高亮条）全部采用 CSS 逻辑属性与运行时 `dir="rtl"` 方向感知；外观偏好通过 `storage` 事件实现跨浏览器页签实时同步。
