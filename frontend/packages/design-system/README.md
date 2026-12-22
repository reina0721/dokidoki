# @dokidoki/design-system

DokiDoki 社区跨端光学与触觉交互底座，封装净白/曜黑高明度 OKLab 色彩与语义色体系、无框高透亚克力表面、统一 `32 / 38 / 44px` 共线控件几何、触屏防误触柔边水波纹、零闪烁昼夜圆切过渡及七大通用无障碍组件族。

## 模块结构

- `src/tokens/`：7 组清透角色主题色、四级语义色（`success` / `warning` / `danger`）、OKLab/HSV/HSL/RGB/HEX/Alpha 无损互转与 `<head>` 首帧防闪白引导脚本。
- `src/motion/`：触屏防误触柔边水波纹（`attachRipple`）、零闪烁昼夜圆形视图过渡（`runThemeCircleViewTransition`）与遵循 `reducedMotion` 的五彩纸屑引擎（`fireConfetti`）。
- `src/primitives/control-contract.ts`：`DirectionProvider`（LTR/RTL 封装）、`DesignSystemMessagesProvider` 五语种词条注入与 `DkfFieldContext` / `useFieldControl` 全链路表单域桥接。
- `src/primitives/actions/`：`Button`（统一 `primary | secondary | tertiary` × 四级语义 × 保宽异步加载 × 链接波纹）、`SoftIconButton`、`Fab`、`ToggleButton` / `ToggleGroup`、`CopyButton`（双层网格 `0px` 锁宽）。
- `src/primitives/forms/`：`Field` / `Fieldset`（点击标题聚焦 + 错误态自动传导）、`TextField`（密码眼、内联错误气泡、复合尾槽、IME 保护）、`Textarea`、`DateTimePicker` / `DatePicker` / `TimePicker` / `TimecodePicker`（无框三列滚轮与月历双视图）、`RichCommentBox`（轻量富文本微排版与黑幕/时间码实时预览）、`OtpInput` / `CountdownCodeButton`、`NumberField`、`TagInput`（候选联想与批量粘贴）、`FileDropzone`（多图网格预览与体积校验）。
- `src/primitives/selection/`：`Switch`、`Checkbox` / `CheckboxGroup`（全选/半选联动） / `CheckCard`、`RadioGroup`、`Select`（分组与 `ScrollArea`）、`Combobox`（`@base-ui/react/combobox` 单选与多选 Chips）、`Autocomplete`（`@base-ui/react/autocomplete` 自由检索与历史建议）、`Slider` / `CapsuleSlider`（缓冲段、`origin` 双极性零点、中键与触屏 `500ms` 长按复位）。
- `src/primitives/navigation/`：`TabBar`（水平/垂直 + 窄屏自动居中与边缘渐隐）、`Segmented`（`ResizeObserver` 自适应不等宽滑块）、`Pagination`（`ResizeObserver` 四位页码自适应滑块、方向滚轮动画、省略号快跳与直输跳页）、`Breadcrumb`、`SortControl`、`Accordion` / `Collapsible`（一体式柔和浮层与分卡双变体）、`ScrollArea`。
- `src/primitives/overlays/`：`AcrylicSurface`、`Dialog`、`AlertDialog`、`Drawer`（`@base-ui/react/drawer` 全方向合成器跟手抽屉与吸附点）、`Popover` / `Flyout`（自适应碰撞翻转）、`EmojiKaomojiPicker`、`DropdownMenu` / `ContextMenu`（含 `radio-group` 与 `group`）、`Tooltip` / `TooltipProvider`、`HoverCard`。
- `src/primitives/feedback/`：`ToastStack`（`@base-ui/react/toast` 悬停冻结计时器、实测多行高度零叠压、手势滑除与 `promiseToast`）、`InlineAlert`、`ProgressBar` / `ProgressRing`、`Skeleton`（含三态 `SkeletonThumbCard`）、`EmptyState` / `ErrorState`、`StatusStage`（`403 / 404 / 500 / offline` 状态舞台）。
- `src/primitives/display/`：`Avatar` / `AvatarGroup`、`Badge` / `SectionHeader`（含双语 `watermark` 装饰副标）、`Tag`（支持 `editable` 原位胶囊编辑）、`Spoiler`、`Kbd` / `Divider`、`Lightbox`（60fps `useRef` 焦点缩放、边界钳制、双指捏合与胶片缩略图条）、`ImageCropper`（纯 CSS 棋盘格、8 点控制柄、三分网格与多比例导出）、`ThumbCard`（`grid / list / tile` 三态卡片）、`PaletteCard`、`ThemeSchemeCard`、`ColorPicker`（`HSB / HSL / RGB` 三模式 + 通道数值框 + 全键盘）、`BrandLogo`、`AnimatedStateIcon`、`StageTransition`、`CoverSceneArt`。
- `src/styles/`：全部块级表面零外描边（`border: 0`）、静态圆角毛玻璃与阻尼物理样式表。
