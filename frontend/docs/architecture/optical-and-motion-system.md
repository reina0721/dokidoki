# 光学亚克力与动效系统

[← 上一篇：跨端架构与选型边界](overview-and-cross-platform.md) · [前端文档](../README.md) · [下一篇：页面装配、空间编排与多体裁组合 →](composition-and-choreography.md)

`packages/design-system` 承载社区客户端的色彩体系、五语种 CJK 字族路由、无框双层光学亚克力、多剧种动效分工、器物级触觉物理、O(1) 委托跟色水波纹、昼夜圆形视图过渡、统一 `26 / 32 / 38 / 44px` 几何控制网格与声明式空间编排原语。`app-shell`、`domains/*` 与 `apps/*` 统一消费设计系统导出的受管原语（按钮权重词表 `primary | secondary | tertiary`）与 `--dkf-*` 语义令牌，使全站保持统一的光学通透度、触觉手感与无障碍键盘体验。

## 净白画布、多空间色彩与原生边角温度

1. **纯净画布与零色雾秩序**：浅色默认主画布 `--dkf-bg` 固定为纯净白 `#ffffff`（占视口 90% 以上面积），内凹输入槽、验证码格、开关底轨与分页底槽采用无色相净灰 `rgb(0 0 0 / 0.034)`，深色主画布为 `#141416`、提亮层为 `#1e1f23`。切换任意主题色均保持画布与骨架屏清透无色雾，避免大面积背景染上浑浊底色；仅当用户在个性化工作台主动启用背景壁纸预设时，画布才叠加高明度柔光保护遮罩以维持正文对比度，复位后即刻回到纯净 `#ffffff`。
2. **高明度角色色板、OKLab 十阶混色与多空间拾色器**：默认主色为清透樱花粉 `#f06e8e`（内置 7 组二次元角色清透色板，由 `deriveOklabColorRamp` 派生 10 阶 `OKLab` 感知色阶，并配备支持 `HSB / HSL / RGB` 通道输入、全键盘方向键与 Alpha 轨的 2D 光谱 `ColorPicker`，分离 `onValueChange` 实时预览与 `onValueCommit` 落盘时机），搭配清透翠绿 `--dkf-success`（`#10b981`）、明亮琥珀 `--dkf-warning`（`#f59e0b`）与清亮珊瑚红 `--dkf-danger`（`#ef4444`）。悬停混白提亮、水波纹（`--dkf-ripple-neutral / tinted / success / warning / danger / on-accent`）与通知光晕（`--dkf-glow-accent / success / warning / danger`）均在 `OKLab` 中随种子色实时派生；实心表面相对亮度 `Y > 0.42` 时自动将前景墨水翻转为深色 `#18181b`。
3. **首帧零穿帮防线、度量校准字族、空气柔影与按需开幕帷幕**：
   - `apps/web/src/routes/__root.tsx` 在 `<head>` 最前端依次注入 `getCriticalBootCss()`（`<style data-dkf-critical="true">`，同步锁死浅色 `#ffffff` / 深色 `#141416` 底色、文字墨水色、`color-scheme` 及未定尺寸裸 `<svg>` 尺寸上限）与 `getThemeBootInlineScript()`（`<script data-dkf-boot="true">`，在首次绘制前锁定 `data-theme` / `data-seed` / `data-acrylic` / `data-colored-dock` / `data-wallpaper` / `data-reduced-motion` 并同步预编译完整浅/深 OKLab 衍生色板 `<style data-dkf-palette="true">`，根元素保持零内联样式残留）及 `<meta name="theme-color">` 实时同步；`base-tokens-and-core.css` 配套 `@font-face` `'Dkf Sans Fallback'`（`size-adjust` / `ascent-override` / `descent-override`）校准五语种字族落定前后的行高度量；
   - 常规 SSR 社区浏览页保持零遮挡秒出；针对重型纯客户端冷启动工作台提供按需挂载的无框清透舞台开幕帷幕 `StageBootVeil`（`scope="viewport" | "container"`），就绪后经 `minDwellMs` 稳态缓冲与 `[data-ending-style]` 首帧释放指针（`pointer-events: none`）+ `--dkf-ease-in-fast` 光学揭幕；
   - 环境阴影由 `80%` 浅银灰 `#b3b3b3` 与 `20%` 主题色混合后低不透明度弥散；全局文本选区（`::selection`）采用清透主题柔色底，文本输入控件聚焦时呈现柔和渐变的主题色呼吸光标。

## 零外描边块面、无框双层托盘与合成器帧率保护

| 图层类别 | 承载元素 | 材质结构与合成器因果 |
|---|---|---|
| 内容舞台（无框融白） | 三态作品卡 `ThumbCard`（`grid / list / tile`）、弹性页签 `TabBar`、双层裁切反白分段器 `Segmented`、`<Field>` 表单与时间族（`TextField` / `Textarea` / `RichCommentBox` / `TimecodePicker` / `DatePicker` / `DateTimePicker` / `OtpInput` / `NumberField` / `TagInput`）、选择与双极滑条族（`Switch` / `Checkbox` / `RadioGroup` / `Slider`）、实测滑块分页与手风琴（`Pagination` / `Accordion`）、图像裁剪器 `ImageCropper`、16 步弹性角落装饰大图标 `ShadingIcon` 与全码状态舞台 `StatusStage`（`233 / 403 / 404 / 500 / 502 / 503 / offline`） | 块面统一 `border: 0`，依靠明度差与留白划分边界；同行控件对齐 `32px / 38px / 44px` 高度网格；输入框聚焦或报错经 `DkfFieldContext` 驱动底部 `2px` 主题色/珊瑚红中心展开指示条，伴随柔和渐变呼吸光标；`ImageCropper` 采用纯 CSS 棋盘格与 8 点圆形控制柄。 |
| 一级无框亚克力浮层 | 悬浮胶囊 Dock（配 `Tooltip`）、吸顶搜索顶栏（含 `BrandLogo`、`Autocomplete` 与快捷键聚焦微脉冲）、`Flyout` / `Popover`、`EmojiKaomojiPicker` 颜文字与表情面板、时间与日期滚轮浮窗、`Select` / `Combobox` / `Autocomplete` 下拉层、`DropdownMenu` / `ContextMenu`、`HoverCard`（`420ms` 冷却窗热交接）、五语义着色发光叠卡 `ToastStack`（`bottom-right` / `top-center`） | `border: 0`，成对声明 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(20px) saturate(180%)` 并保持静态圆角；锚定浮层顺沿 `data-side` 做卷轴揭开式舒展与内容顺滑落位，退场首帧 `pointer-events: none` 并走 `--dkf-ease-in-fast` 快收曲线。 |
| 二级无框双层托盘与模态 | 三阶风险分级提示框 `AlertModal`、高危确认窗 `AlertDialog`（共用 `BlockingAlertShell`）、复合工作台 `Dialog`（支持桌面标题栏独立 CSS `translate` 跟手拖拽与 `unsavedChanges` 草稿保护）、全方向合成器跟手 `Drawer`、速度识别快划与 `1x` 下拉渐透收起 `Lightbox`、可检索多栏「设置与个性化工作台」（含实时微缩舞台预览） | `border: 0`，基底采用 `--dkf-acrylic-bg-2`（浅色 `0.70` / 深色 `0.72`）双写 `blur(28px) saturate(180%)`；`BlockingAlertShell` 采用**上半温润信纸阅读区（`--dkf-tray-sheet-bg` 浅 `0.95` / 深 `0.93`）+ 下半高通透磨砂底托 + 交界处极淡空气微柔影（`--dkf-tray-sheet-shadow`）**的无框双层托盘结构；多层叠放或宿主失焦时后景 `Dialog` 柔和退让通透对比度，突出活跃前景焦点；退场期全程冻结载荷并于 `onOpenChangeComplete(false)` 复位。 |

**合成器帧率与按需分包原理**：
- 浏览器在带 `backdrop-filter` 的节点发生圆角或尺寸插值时，每一帧都会重新分配并模糊离屏遮罩纹理，极易引发掉帧或边缘闪烁。因此所有亚克力表面保持静态圆角，其 `transition` 不包含 `border-radius`、`width`、`height` 或 `all`；命中 `prefers-reduced-transparency: reduce`、`prefers-contrast: more` 或 `data-acrylic="off"` 时自动退回干净的高对比实心表面。
- 常规按钮保持恒定温润圆角，不对 `>= 100px` 哨兵胶囊圆角做几何插值（避免大数值圆角在回缩初期经历漫长空行程或被过冲曲线钳制为直角砖块）。
- `packages/design-system/package.json` 声明 `"sideEffects": ["./src/styles/*.css", "*.css"]` 确保未引用原语完整 Tree-Shake；`/dev` 开发总控台、`/dev/components` 组件靶场与 `SettingsCenterModal` 统一经 `createLazyPreloadable` 拆为独立异步分包，不占用正式社区首屏体积，并支持触发器悬停/聚焦静默意图预热（`useIntentPreload`）与视口前瞻预热（`useViewportPreload`）。

## 多剧种动效分工、器物触觉物理与昼夜圆切

1. **多剧种动效分工（告别全站单一缩放淡入）**：全站动效统一消费 `:root` 具名缓动令牌——核心瞬时启动强减速曲线 `--dkf-ease-out-max`（`cubic-bezier(0, 0, 0, 1)`）、`--dkf-ease-expo-out`、`--dkf-ease-out-smooth`、`--dkf-ease-out-damped`、`--dkf-ease-back-out`、`--dkf-ease-swing`、`--dkf-ease-in-out-smooth`、快收离场 `--dkf-ease-in-fast`（`cubic-bezier(0.6, 0, 1, 0.8)`）与多节点线性弹簧 `--dkf-ease-icon-spring`，按组件性格各司其职：
   - **提示窗与卡片流的阅读视线阶梯编舞**：`AlertModal` 与 `AlertDialog` 入场时，外框展开同时上半信纸区（`-14px → 0`）与下半操作底托（`+14px → 0`）反向舒展归位，左侧圆形语义图标率先弹入定调（`0ms`）→ 标题从右侧轻快滑入（`70ms`）→ 正文说明与右下主操作按钮从右侧错落滑入、左下辅助区从左侧对称滑入（`140ms`），搭载 `--dkf-ease-out-max` 首帧即刻响应曲线；
   - **气泡浮窗、下拉面板与顶部消息的卷轴揭开**：`Select`、`Combobox`、`Autocomplete`、`DropdownMenu`、`Popover` 与 `top-center` 轻提示顺沿展开方位如卷轴揭开般舒展并让内部条目顺滑落位；超高频右键 `ContextMenu` 及 Portal 级联子菜单保持 `0ms` 瞬发，相邻 `HoverCard` 在 `420ms` 冷却窗内瞬切接力；
   - **计数、页码与时长的滚轮翻牌过渡（`RollingNumber`）**：互动计数器、`Pagination` 页码、`SectionHeader` 计数角标与媒体时长通过 `RollingNumber` 结合 `tabular-nums` 等宽数字与带方向感的纵向滚轮翻牌（Odometer），锁住水平零抖动的同时呈现鲜活的数量脉搏；
   - **导航非对称拉伸、齿轮旋转与警示按钮暗纹上漂**：`TabBar` 指示条按物理起点坐标差值驱动双端点非对称弹性拉伸（横纵与 RTL 统一适配）；`Segmented` 采用 `280ms` 双层同步 `clip-path` 反白覆层；`warning / danger` 实心主按钮内衬极低不透明度的半透矢量暗纹轻柔上漂（细指针悬停时柔和放大或轻旋）；顶栏与浮岛设置齿轮在悬停与激活态弹性旋转；
   - **同相净灰骨架第 0 帧接棒与媒体渐进显影**：全站骨架屏（`Skeleton` 与多体裁 `1:1` 组合）采用纯中性灰阶（`--dkf-shimmer-base` / `--dkf-shimmer-peak`，零主题色雾），经 `::after` 合成器 `transform: translate3d` 扫光（`dkf-shimmer-sweep`）与单调视口时钟负延迟（`--dkf-skeleton-phase-delay`）实现同视口同相轻扫，减弱动效双轨下优雅退守原地柔和呼吸（`dkf-reduced-pulse`）；真实数据落定时由 `AsyncStage` 在同格内衔接骨架消隐与内容 `--dkf-ease-out-max` 渐显；`MediaImage` 已缓存图当帧直出（`data-reveal="instant"`），未缓存大图在圆角容器内展示 OKLCH 钳制局部柔光底（`--dkf-media-placeholder-bg`）与模糊缩略占位并待异步 `decode()` 解码就绪后显影；
   - **阻断钟摆、3D 校验摇头与越界橡皮筋**：受阻居中模态触发顶部轴心钟摆摇晃，受阻抽屉触发轴向阻尼微震，表单校验失败（`useValidationShake`）触发带立体感的 3D 阻尼摇头，滑轨与 `NumberField`（含长按连发撞极值）触发双曲橡皮筋伸展或节流微震。
2. **器物级触觉物理：按下触底收影、内凹滑槽光晕与直接跟手拖拽**：
   - **三档非对称按压与实心按钮“触底收影”**：按压缩放收敛为 `--dkf-press-card`（`0.984`）、`--dkf-press-control`（`0.972`）与 `--dkf-press-icon`（`0.90`），按下 `95ms` 快沉贴手、松手 `240ms` 柔韧回弹；全色系实心按钮与 `Fab` 悬停时混白提亮并抬升彩色空气柔影（`--dkf-shadow-accent-hover / success-hover / warning-hover / danger-hover`），**按下的瞬间同步切换暗压色并将底影收拢归零（`box-shadow: none`）**，配合 `document` 级 O(1) 事件委托柔边水波纹（`70ms / 8px` 触屏滚动防误触），传递实体按键按到底紧贴面板的扎实触感；
   - **内凹滑槽微影、柔和呼吸光晕圈与按住跟手拖拽吸附**：`Switch` 圆球（`--dkf-shadow-ball-off / --dkf-shadow-ball-on`）与 `Checkbox`（两拍内填描边勾选）、`RadioGroup` 均具备细腻的内凹滑槽微影（`--dkf-shadow-track-inset`）与悬停/聚焦 `8px ~ 9px` 柔和呼吸光晕圈；`Switch` 圆球、`Segmented` 分段滑块与桌面端 `Dialog` 标题栏（偏移独立合成于 CSS `translate`）支持**直接按住 `1:1` 跟手拖拽并在松手时磁吸落位**，`Slider` / `CapsuleSlider` 支持双极中心零点指针微磁吸。
3. **四层立体反馈、预编译昼夜圆切与双轨减动效**：
   - 反馈按打断权重分层：轻量回执走五语义发光叠卡 `ToastStack`（悬停冻结计时并桥接展开间隙）；单按钮知会走 `AlertModal`（`info / success` 清透幕布软关闭，`warning / danger` 或显式 `dismissible: false` 去饱和聚焦幕布与钟摆摇晃）；不可逆确认走 `AlertDialog`（默认聚焦安全「取消」键）；字段错误走原位 3D 摇头与底部珊瑚红指示条；
   - `syncDualThemePaletteStylesheet` 仅在种子色变更时预编译浅/深双态样式表，明暗切换简化为 `O(1)` 的 `data-theme` 翻转与零残留圆形视图过渡；开启 `reducedMotion` 时执行双轨降级——收起空间位移、过冲、摇晃、圆切与礼花，同时完整保活加载旋转器、温和呼吸的不定态进度条与通知倒计时。

## 组件职责分工与选用对照

| 交互问题域 | 适用原语与职责边界 | 避免混用的场景 |
|---|---|---|
| 切换与分栏（6 项） | `TabBar`（开放底线弹性拉伸指示条，支持 `md / sm` 与横纵双轴）、`Segmented`（四套舒展可滑动/可拖拽视觉变体：`recessed` KIRAKIRA 满高内凹双层反白、`surface` 悬浮白瓷、`soft` 无轨柔光胶囊、`glass` 光学亚克力胶囊）、`PillSwitcher`（单行平滑滑动胶囊与多行自适应回退）、`SortControl`（带升序/降序二次翻转的排序条）、`ToggleGroup`（多选/表态切换组）、`Button variant="primary/secondary"`（动作触发或主题预设选择） | 按容器表面与权重选用匹配的滑动风格（浅灰设置卡用 `surface`，轻盈白底用 `soft`，悬浮媒体舞台用 `glass`，主模式用满高精致 `recessed`）；`Tag checked` 服务于内容筛选标签。 |
| 选择与输入联想（4 项） | `Select`（固定短枚举，无框内凹槽触发器 + 一级通透亚克力弹层）、`Combobox`（可检索受控单选/多选枚举）、`Autocomplete`（自由文本输入 + 建议补全）、`TagInput`（自由创建、批量逗号粘贴与原位改名多标签） | 四类浮层与 `DropdownMenu` 共用一级通透亚克力、`--available-height` 限高滚动、`:empty` 零顶隙空槽折叠以及纯 `transform` 零弹层晃动选项微滑。 |
| 弹窗与抽屉（3 项） | `Dialog`（复合表单与工作台，支持 `scrollBody={false}` 分栏滚动、标题栏跟手拖拽与 `unsavedChanges` 草稿保护）、`BlockingAlertShell`（`AlertModal` 知会 / `AlertDialog` 高危确认，无框双层托盘并压在常规模态之上）、`Drawer`（侧边队列 / 底部筛选抽屉） | 统一复用 `ModalShell` 的焦点栈、层级与快收退场机制，避免另起孤立弹层导致 `Esc` 栈错乱。 |
| 连续数值滑条（2 项） | `Slider`（常规表单、音量、时间区间、双极性中心零点与 RTL 镜像）、`CapsuleSlider`（播放器与弹幕紧凑浮层专用的双层反白胶囊滑块） | 常规设置表单保持使用带清晰轨道与拇指热区的 `Slider`。 |
| 图标、水印与图像载体 | `SoftIconButton` 提供 `xs (26px, 带外扩热区) / sm / md / lg` 四档（偶数像素字形盒与独立 `rotate/scale` 零抖动）；`AnimatedIcon` 承载 16 组多构件 `data-part` 物理编舞与开放式 `customMotion` 预设；角落氛围点缀使用 16 步弹性旋转的半透 `ShadingIcon`；真实媒体封面与头像统一经 `MediaImage` 渲染（固有宽高比、已缓存 0ms 直出、局部钳制 `placeholderColor` / `placeholderSrc`、异步 `decode()`、断链降级与剧透遮罩） | 通过标准尺寸属性与语义组件承载，避免在业务层散落手写宽高像素或无语义的 `<div onClick>` 画廊卡。 |
| 等待、续载与边缘韧性 | `StageBootVeil`（按需重舞台开幕帷幕）、`AsyncStage`（冷加载第 0 帧骨架接棒 / SWR 保活刷新）、6 体裁同相 `1:1` 骨架族、`InfiniteFeedFooter`（前瞻续载 / 原位重试 / 星尘社区收尾）、五语义 `EmptyState`（`empty / search / auth / restricted / unavailable`）与 `SectionErrorBoundary`（区块级异常隔离） | 常规 SSR 浏览页不挂载启动帷幕；已有数据下的筛选/排序刷新不回退全屏骨架；分页失败不清空上方已加载作品。 |

## 容器滚动、视口避让与软路由衔接

1. **Flex 感知 `ScrollArea` 高度传导**：`.dkf-scroll-area` 保持 `display: flex; flex-direction: column; min-height: 0; overflow: clip`，内部 `.dkf-scroll-area__viewport` 保持 `flex: 1 1 auto; min-height: 0; overflow: auto`，滚动轨绝对定位不占流式高度。这样在 `Dialog`、`Drawer`、`AlertModal` 等仅声明 `max-height` 的柔性父容器中能自然传导滚动高度，避免 `height: 100%` 坍缩为 `auto` 导致矮屏无法滚动。
2. **分栏工作台与移动软键盘避让**：`SettingsCenterModal` 采用 `Dialog scrollBody={false}` 固定顶部搜索栏与左侧分栏（窄屏切换为横向 `TabBar`），右侧内容区与搜索结果各自包裹 `<ScrollArea>` 并按需懒加载；模态壳层与底部抽屉接入 `useVisualViewportOffset`（`--dkf-vkb-inset`）避让移动端软键盘；桌面浮动 `Dock` 配备 `max-height: calc(100dvh - 32px); overflow-y: auto` 与 `ResizeObserver` 底部让位；全部下拉与气泡浮层经 Portal 挂载并遵循 `var(--available-height)` 限高滚动。
3. **SPA 软路由桥、RTL 镜像与跨页签同步**：`DesignSystemProvider` / `AppShellProvider` 注入 `renderLink`，使 `Button href`、`Tag href`、`Breadcrumb` 与 `BrandLogo` 的站内链接自动走客户端软跳转（保留内存状态与音视频连续播放），外链保持原生 `<a>`；方向敏感控件（`Slider`、`CapsuleSlider`、`Segmented`、`ScrollArea`、选项高亮条）采用 CSS 逻辑属性与 `dir="rtl"` 方向感知；外观偏好经 `storage` 事件跨页签实时同步。
