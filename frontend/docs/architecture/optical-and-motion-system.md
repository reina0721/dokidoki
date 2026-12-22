# 光学亚克力与动效系统

[← 上一篇：跨端架构与选型边界](overview-and-cross-platform.md) · [前端文档](../README.md) · [下一篇：契约、实时池与模块隔离 →](domain-isolation-and-contracts.md)

`packages/design-system` 承载社区客户端全部色彩令牌、无框光学亚克力、水波纹、五彩纸屑微庆典、昼夜视图过渡、统一 `32 / 38 / 44px` 几何控制网格与七大通用无障碍组件族。`app-shell`、`domains/*` 与 `apps/*` 统一消费设计系统导出的受管原语（单一按钮权重词表 `primary | secondary | tertiary`）与 `--dkf-*` 语义令牌，静态守卫禁止在设计系统外散落裸色值或裸写原生 `<button>` / `<input>` / `<select>` / `<textarea>`。

## 净白画布、多空间色彩与可选柔光壁纸

1. **纯净画布与零色雾秩序**：浅色默认主画布 `--dkf-bg` 固定为纯净白 `#ffffff`（占视口 90% 以上面积），内凹输入槽、验证码格与分页底轨固定为无色相净灰 `rgb(0 0 0 / 0.034)`，深色主画布为 `#141416`、提亮层为 `#1e1f23`。切换任意主题色均保持画布与骨架屏纯净无色雾。用户仅在设置工作台显式开启可选背景壁纸预设时，画布才叠加高明度柔光保护遮罩以维持正文对比度，一键复位即刻回到纯净 `#ffffff`。
2. **高明度主色、四级语义色与多空间拾色器**：出厂默认主色为清透樱花粉 `#f06e8e`（内置 7 组二次元角色清透色板与支持 `HSB / HSL / RGB` 三模式通道数值输入、全键盘方向键与 Alpha 轨的 2D 光谱 `ColorPicker`，分离 `onValueChange` 实时预览与 `onValueCommit` 存储落点），并配套清透翠绿 `--dkf-success`（`#10b981`）、明亮琥珀 `--dkf-warning`（`#f59e0b`）与清亮珊瑚红 `--dkf-danger`（`#ef4444`）。悬停态统一经 `OKLab` 混白柔和提亮，实心按钮在相对亮度 `Y > 0.42` 时自动将前景文字翻转为深色 `#18181b`。
3. **银灰主导空气阴影与首帧防闪白**：环境阴影由 `80%` 浅银灰 `#b3b3b3` 与 `20%` 主题色在 `OKLab` 混合后以低不透明度弥散；`tokens/boot-script.ts` 在 `<head>` 样式表之前同步锁定 `data-theme`、`data-seed`、`data-acrylic`、`data-colored-dock`、`data-wallpaper` 与 `data-reduced-motion`。

## 零外描边块面、共线几何与 GPU 合成器约束

| 图层类别 | 承载元素 | 材质与合成器约束 |
|---|---|---|
| 内容舞台（无框融白） | 三态作品卡 `ThumbCard`（`grid / list / tile`）、页签 `TabBar`、全链路 `<Field>` 表单与时间族（`TextField` / `Textarea` / `RichCommentBox` / `TimecodePicker` / `DatePicker` / `DateTimePicker` / `OtpInput` / `NumberField` / `TagInput`）、选择与双极滑条族（`Switch` / `Checkbox` / `RadioGroup` / `Slider`）、实测滑块分页与一体式手风琴（`Pagination` / `Accordion`）、图像裁剪器 `ImageCropper` 与状态舞台 `StatusStage` | 统一 `border: 0`；同行控件严格对齐 `32px / 38px / 44px` 高度网格；输入框聚焦或报错自动经 `DkfFieldContext` 传导底部 `2px` 主题色/珊瑚红指示条；`ImageCropper` 采用纯 CSS 棋盘格与 8 点圆形控制柄（零 PaintWorklet MIME 依赖）。 |
| 一级无框亚克力浮层 | 悬浮胶囊 Dock（配 `Tooltip`）、吸顶搜索顶栏（含 `BrandLogo` 与 `Autocomplete`）、`Flyout` / `Popover`、`EmojiKaomojiPicker`、时间与日期滚轮浮窗、`Select` / `Combobox` / `Autocomplete` 下拉层、`DropdownMenu` / `ContextMenu`、`HoverCard`、基于 `@base-ui/react/toast` 的悬停暂停 3 层叠卡 `ToastStack` | `border: 0`，双写 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(20px) saturate(180%)`，锁死静态圆角，配纯白极细内高光与空气阴影。 |
| 二级无框亚克力浮层 | `Dialog`、`AlertDialog`、基于 `@base-ui/react/drawer` 全方向合成器跟手的 `Drawer`、60fps 焦点缩放胶片条 `Lightbox`、可检索多栏「设置与个性化工作台」（含实时微缩舞台预览） | `border: 0`，双写 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(28px) saturate(180%)`，退场首帧即刻 `pointer-events: none`。 |

**GPU 合成器与分包约束（由 `tests/arch/*` 强制校验）**：
- 所有带 `backdrop-filter` / `-webkit-backdrop-filter` 的表面均锁死静态圆角，其 `transition` **禁止包含 `border-radius`、`width`、`height` 或 `all`**；命中 `prefers-reduced-transparency: reduce`、`prefers-contrast: more` 或 `data-acrylic="off"` 时自动退回干净实心表面。
- 常规按钮保持恒定温润圆角，禁止对 `>= 100px` 哨兵圆角做过渡或对 `border-radius` 套过冲 `linear()` 曲线。
- `packages/design-system/package.json` 声明 `"sideEffects": ["./src/styles/*.css", "*.css"]` 保障未引用原语 100% Tree-Shake；`/dev/components` 全生态诊断实验室拆为独立 `React.lazy` 异步分包并受环境开关门控，对正式路由首屏体积零拖累。

## 触觉物理、频次分级与昼夜圆切

1. **稳态圆角微沉、柔边水波纹与双层保宽**：按钮按下即时微沉 `scale(0.972)`，水波纹以 `920ms cubic-bezier(0, 0, 0, 1)` 径向羽化荡开并启用触屏 `70ms` 滚动防误触窗；`CopyButton` 采用双层 `inline-grid` 锁定最大标签宽度（`0.00px` CLS）；`fireConfetti` 与 `AnimatedStateIcon` 在 `reducedMotion` 下自动退化为瞬时无闪烁切换。
2. **无头状态机、跟手捕获与实测几何**：`Combobox`、`Autocomplete`、`Drawer` 与 `ToastStack` 由 `@base-ui/react` 真无头内核驱动；`Pagination` 与 `Segmented` 通过 `ResizeObserver` 实测真实槽位几何（四位页码与不等长词条零偏移）；`Slider` 与 `CapsuleSlider` 支持 `origin` 双极性中心零点展开及中键/`500ms` 触屏长按复位；`Lightbox` 基于 `useRef` 直接驱动 `style.transform`，实现 60fps 焦点缩放、弹性平移边界钳制、双指捏合与 `1x` 水平阻尼滑切。
3. **零残留昼夜圆切与悬停冻结叠卡通知**：`syncDualThemePaletteStylesheet` 仅在主题色变化时一次性预编译浅/深双态样式表，明暗切换退化为 `O(1)` 的 `data-theme` 单属性翻转与静态 `:root[data-vt-running='true']` 过渡锁（保持 `document.documentElement.style.length === 0`）；`runThemeCircleViewTransition` 严禁在 `::view-transition-*(root)` 上使用 `fill: 'forwards'`，显式锁定垫底伪元素 `clipPath: 'none'` 并在 `finally` 中 `.cancel()` 清理 WAAPI 实例；`ToastStack` 利用实测 `--toast-offset-y` 自适应多行卡片高度并在悬停或键盘聚焦时同步冻结计时器与底部进度条。
