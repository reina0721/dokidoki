# @dokidoki/design-system

DokiDoki 社区跨端光学与触觉交互底座，封装净白/曜黑高明度 OKLab 色彩与语义色体系、无框高透亚克力表面、统一 `32 / 38 / 44px` 共线控件几何、触屏防误触柔边水波纹、零闪烁昼夜圆切过渡及七大通用无障碍组件族。

## 模块结构

- `src/tokens/`：7 组清透角色主题色、四级语义色（`success` / `warning` / `danger`）、OKLab 十阶动态梯队（`deriveOklabColorRamp`）、动态跟色水波纹与语义光晕令牌、HSV/HSL/RGB/HEX/Alpha 无损互转与 `<head>` 首帧防闪白引导脚本。
- `src/motion/`：全组件跟色触屏防误触柔边水波纹（`attachRipple` / `useRippleRef` / `subscribeRippleTelemetry`）、零闪烁昼夜圆形视图过渡（`runThemeCircleViewTransition`）与遵循 `reducedMotion` 的五彩纸屑引擎（`fireConfetti`）。
- `src/primitives/control-contract.ts`：`DirectionProvider`（LTR/RTL 封装）、`DesignSystemMessagesProvider` 五语种词条注入与 `DkfFieldContext` / `useFieldControl` 全链路表单域桥接。
- `src/primitives/actions/`：`Button`（统一 `primary | secondary | tertiary` × 四级语义 × 警告/危险浮动矢量装饰 × 保宽底部加载条 × 链接波纹）、`SoftIconButton`、`Fab`、`ToggleButton` / `ToggleGroup`、`CopyButton`（双层网格 `0px` 锁宽 + 弹簧图标切换）。
- `src/primitives/forms/`：`Field` / `Fieldset`（点击标题聚焦 + 错误态自动传导）、`TextField`（校验失败摇头 `shakeTrigger`、弹簧密码眼、内联错误气泡、复合尾槽、IME 保护）、`Textarea`、`DateTimePicker` / `DatePicker` / `TimePicker` / `TimecodePicker`（无框三列滚轮与月历双视图）、`RichCommentBox`（轻量富文本微排版与黑幕/时间码实时预览）、`OtpInput`（错误摇头）/ `CountdownCodeButton`、`NumberField`、`TagInput`（重复/超限摇头、候选联想与批量粘贴）、`FileDropzone`（多图网格预览与体积校验）。
- `src/primitives/selection/`：`Switch`、`Checkbox` / `CheckboxGroup`（两拍内填描边、全选/半选联动与 `9px` 柔光环） / `CheckCard`、`RadioGroup`（跟色水波纹与 `9px` 柔光环）、`Select`（分组与 `ScrollArea`）、`Combobox`（`@base-ui/react/combobox` 单选与多选 Chips）、`Autocomplete`（`@base-ui/react/autocomplete` 自由检索、错误摇头与历史建议）、`Slider` / `CapsuleSlider`（动态内点缩放、尖角提示、`origin` 双极性零点、中键与触屏 `500ms` 长按复位）。
- `src/primitives/navigation/`：`TabBar`（水平/垂直非对称双端点弹性拉伸、按住挤压与边缘渐隐）、`Segmented`（`ResizeObserver` 实测滑块 + 双层同步 `clip-path` 反白文字覆层 + 跟色波纹）、`Pagination`（`ResizeObserver` 四位页码自适应滑块、全钮跟色波纹、省略号快跳与直输跳页）、`Breadcrumb`、`SortControl`、`Accordion` / `Collapsible`（整行标题波纹、一体式柔和浮层与分卡双变体）、`ScrollArea`。
- `src/primitives/overlays/`：`AcrylicSurface`、`AlertModal` / `useAlertQueue`（`grayscale(0.4)` 失饱和幕布、三拍错峰入场与点击空白顶部轴心钟摆摇晃）、`AlertDialog` / `useConfirmQueue`（外部点击防呆摇晃 + 安全取消初焦）、`Dialog`（支持 `dismissible` 与 `90deg` 旋转关闭钮）、`Drawer`（`@base-ui/react/drawer` 全方向合成器跟手抽屉与吸附点）、`Popover` / `Flyout`（自适应碰撞翻转）、`EmojiKaomojiPicker`、`DropdownMenu`（右向渐入与微滑）/ `ContextMenu`（`0ms` 瞬开）、`Tooltip` / `TooltipProvider`、`HoverCard`。
- `src/primitives/feedback/`：`ToastStack`（`@base-ui/react/toast` 五语义着色发光紧凑叠卡、`bottom-right | top-center` 方位、悬停冻结计时器、实测多行高度零叠压、手势滑除与 `promiseToast`）、`InlineAlert`、`ProgressBar` / `ProgressRing`（三层复合弧长扫描不定态）、`Skeleton`（含三态 `SkeletonThumbCard`）、`EmptyState` / `ErrorState`、`StatusStage`（`233 / 403 / 404 / 500 / 502 / 503 / offline` 状态舞台）。
- `src/primitives/display/`：`Avatar` / `AvatarGroup`、`Badge` / `SectionHeader`（含双语 `watermark` 装饰副标）、`Tag`（支持 `editable` 原位胶囊编辑）、`ShadingIcon`（16 步弹性机械旋转角标水印）、`Spoiler`、`Kbd` / `Divider`、`Lightbox`（60fps `useRef` 焦点缩放、边界钳制、双指捏合与胶片缩略图条）、`ImageCropper`（纯 CSS 棋盘格、8 点控制柄、三分网格与多比例导出）、`ThumbCard`（`grid / list / tile` 三态卡片）、`PaletteCard`、`ThemeSchemeCard`、`ColorPicker`（`HSB / HSL / RGB` 三模式 + 通道数值框 + 全键盘）、`BrandLogo`、`AnimatedStateIcon`（27 节点弹簧图标动效）、`StageTransition`、`CoverSceneArt`。
- `src/styles/`：全部块级表面零外描边（`border: 0`）、静态圆角毛玻璃与阻尼物理样式表。
