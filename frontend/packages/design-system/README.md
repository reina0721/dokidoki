# @dokidoki/design-system

DokiDoki 社区跨端光学与触觉交互底座，封装净白/曜黑高明度 OKLab 色彩与语义色体系、无框高透亚克力表面、触屏防误触柔边水波纹、零依赖五彩纸屑、零闪烁昼夜圆切过渡及七大通用无障碍组件族。

## 模块结构

- `src/tokens/`：7 组清透角色主题色、四级语义色（`success` / `warning` / `danger`）、OKLab/HSV/HEX/Alpha 转换与 `<head>` 首帧防闪白引导脚本。
- `src/motion/`：触屏防误触柔边水波纹（`attachRipple`）、零闪烁昼夜圆形视图过渡（`runThemeCircleViewTransition`）与遵循 `reducedMotion` 的五彩纸屑引擎（`fireConfetti`）。
- `src/primitives/actions/`：`Button`（主/次/从 × 四级语义 × 保宽异步加载）、`SoftIconButton`、`Fab`、`ToggleButton` / `ToggleGroup`、`CopyButton`。
- `src/primitives/forms/`：`Field` / `Fieldset`、`TextField`（密码眼、错误底条、IME 保护）、`Textarea`（自动长高与字数统计）、`OtpInput` / `CountdownCodeButton`、`NumberField`、`TagInput`、`FileDropzone`。
- `src/primitives/selection/`：`Switch`、`Checkbox` / `CheckboxGroup`（全选/半选联动） / `CheckCard`、`RadioGroup`、`Select`、`Combobox`、`Slider`（缓冲段/双滑块/悬浮气泡/中键复位）、`CapsuleSlider`（双层裁切反白胶囊滑条）。
- `src/primitives/navigation/`：`TabBar`（水平/垂直 + 角标）、`Segmented`、`Pagination`（滑动页码块 + 直输跳页）、`Breadcrumb`、`SortControl`、`Accordion` / `Collapsible`、`ScrollArea`。
- `src/primitives/overlays/`：`AcrylicSurface`、`Dialog`、`AlertDialog`、`Drawer`（侧边与跟手阻尼底部抽屉）、`Popover` / `Flyout`、`EmojiKaomojiPicker`、`DropdownMenu` / `ContextMenu`、`Tooltip` / `TooltipProvider`、`HoverCard`。
- `src/primitives/feedback/`：`ToastStack`（四级语义 + 3 层叠卡 + 撤销动作）、`InlineAlert`、`ProgressBar` / `ProgressRing`（定值与不定态）、`Skeleton`、`EmptyState` / `ErrorState`。
- `src/primitives/display/`：`Avatar` / `AvatarGroup`、`Badge` / `SectionHeader`、`Tag`、`Spoiler`、`Kbd` / `Divider`、`Lightbox`、`ThumbCard`、`PaletteCard`、`ThemeSchemeCard`、`ColorPicker`（支持 Alpha）、`StageTransition`、`CoverSceneArt`。
- `src/styles/`：全部块级表面零外描边（`border: 0`）、静态圆角毛玻璃与阻尼物理样式表。
