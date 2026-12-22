# 光学亚克力与动效系统

[← 上一篇：跨端架构与选型边界](overview-and-cross-platform.md) · [前端文档](../README.md) · [下一篇：契约、实时池与模块隔离 →](domain-isolation-and-contracts.md)

`packages/design-system` 承载社区客户端全部色彩令牌、无框光学亚克力、水波纹、五彩纸屑微庆典、昼夜视图过渡与七大通用交互组件族。`app-shell`、`domains/*` 与 `apps/*` 统一消费设计系统导出的受管原语与 `--dkf-*` 语义令牌，静态守卫禁止在设计系统外散落裸色值或裸写原生 `<button>` / `<input>` / `<select>` / `<textarea>`。

## 净白画布与高明度色彩令牌

1. **纯净画布与零色雾秩序**：浅色主画布 `--dkf-bg` 固定为纯净白 `#ffffff`（占视口 90% 以上面积），内凹输入槽、验证码格与分页底轨固定为无色相净灰 `rgb(0 0 0 / 0.034)`，深色主画布为 `#141416`、提亮层为 `#1e1f23`。切换任意主题色均保持画布与骨架屏纯净无色雾。
2. **高明度主色与四级语义功能色**：出厂默认主色为清透樱花粉 `#f06e8e`（内置 7 组二次元角色清透色板与支持 Alpha 不透明度的 2D 光谱拾色器），并配套清透翠绿 `--dkf-success`（`#10b981`）、明亮琥珀 `--dkf-warning`（`#f59e0b`）与清亮珊瑚红 `--dkf-danger`（`#ef4444`）。悬停态统一经 `OKLab` 混白柔和提亮，实心按钮在相对亮度 `Y > 0.42` 时自动将前景文字翻转为深色 `#18181b`。
3. **银灰主导空气阴影与首帧防闪白**：环境阴影由 `80%` 浅银灰 `#b3b3b3` 与 `20%` 主题色在 `OKLab` 混合后以低不透明度弥散；`tokens/boot-script.ts` 在 `<head>` 样式表之前同步锁定 `data-theme`、`data-seed`、`data-acrylic`、`data-colored-dock` 与 `data-reduced-motion`。

## 零外描边块面与 GPU 合成器约束

| 图层类别 | 承载元素 | 材质与合成器约束 |
|---|---|---|
| 内容舞台（无框融白） | 作品卡 `ThumbCard`、页签 `TabBar`、输入与验证族（`TextField` / `Textarea` / `OtpInput` / `NumberField` / `TagInput`）、选择与滑条族（`Switch` / `Checkbox` / `RadioGroup` / `Slider`）、分页与折叠族（`Pagination` / `Accordion`）、提示与状态族（`InlineAlert` / `Skeleton` / `Tag` / `Badge`） | 统一 `border: 0`；输入框聚焦或报错仅展开底部 `2px` 主题色/珊瑚红指示条；作品卡静息态零边框零底框，细指针悬停时上浮 `-6px` 并浮现空气光晕。 |
| 一级无框亚克力浮层 | 悬浮胶囊 Dock、吸顶搜索顶栏、`Flyout` / `Popover`、`EmojiKaomojiPicker`、`Select` / `Combobox` 下拉层、`DropdownMenu` / `ContextMenu`、`Tooltip`、`HoverCard`、`CapsuleSlider`、3 层叠卡 `ToastStack` | `border: 0`，双写 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(20px) saturate(180%)`，锁死静态圆角，配纯白极细内高光与空气阴影。 |
| 二级无框亚克力浮层 | `Dialog`、`AlertDialog`、`Drawer`（侧边与跟手阻尼底部抽屉）、`Lightbox` 看图灯箱、外观与个性色面板 | `border: 0`，双写 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(28px) saturate(180%)`，退场首帧即刻 `pointer-events: none`。 |

**GPU 合成器与分包约束（由 `tests/arch/*` 强制校验）**：
- 所有带 `backdrop-filter` / `-webkit-backdrop-filter` 的表面均锁死静态圆角，其 `transition` **禁止包含 `border-radius`、`width`、`height` 或 `all`**；命中 `prefers-reduced-transparency: reduce`、`prefers-contrast: more` 或 `data-acrylic="off"` 时自动退回干净实心表面。
- 常规按钮保持恒定温润圆角，禁止对 `>= 100px` 哨兵圆角做过渡或对 `border-radius` 套过冲 `linear()` 曲线。
- `packages/design-system/package.json` 声明 `"sideEffects": ["./src/styles/*.css", "*.css"]` 保障未引用原语 100% Tree-Shake；`/dev/components` 全组件演练场拆为独立 `React.lazy` 异步分包并受环境开关门控，对正式路由首屏体积零拖累。

## 触觉物理、频次分级与昼夜圆切

1. **稳态圆角微沉、柔边水波纹与微庆典**：按钮按下即时微沉 `scale(0.972)`，水波纹以 `920ms cubic-bezier(0, 0, 0, 1)` 径向羽化荡开并启用触屏 `70ms` 滚动防误触窗；`fireConfetti` 在里程碑交互时抛洒轻量 Canvas 纸屑并在 `reducedMotion` 下自动静默。
2. **频次分级与跟手捕获**：右键 `ContextMenu` `0ms` 瞬发直出，`TooltipProvider` 相邻悬停 `0ms` 热交接且触屏抑制，`AlertDialog` 默认初始焦点落于安全取消按钮，底部 `Drawer` 与 `Slider` / `Lightbox` 全程基于 `setPointerCapture` 与 `transform` 保持 `1:1` 跟手响应。
3. **零残留昼夜圆切与阻尼叠卡通知**：`syncDualThemePaletteStylesheet` 仅在主题色变化时一次性预编译浅/深双态样式表，明暗切换退化为 `O(1)` 的 `data-theme` 单属性翻转与静态 `:root[data-vt-running='true']` 过渡锁（同步暂停背景无限 `@keyframes`，零动态样式表重建）；`runThemeCircleViewTransition` 严禁在 `::view-transition-*(root)` 上使用 `fill: 'forwards'`，显式锁定垫底伪元素 `clipPath: 'none'` 并在 `finally` 中 `.cancel()` 清理 WAAPI 实例，采用零死区非对称缓动（扩散 `420ms cubic-bezier(0.22, 1, 0.36, 1)` / 收拢 `400ms cubic-bezier(0.32, 0.08, 0.24, 1)`）与指针/焦点自动圆心回退；`ToastStack` 支持四级语义色、3 层微缩叠卡、悬停展开与行内撤销动作。
