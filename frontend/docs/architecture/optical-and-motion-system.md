# 光学亚克力与动效系统

[← 上一篇：跨端架构与选型边界](overview-and-cross-platform.md) · [前端文档](../README.md) · [下一篇：契约、实时池与模块隔离 →](domain-isolation-and-contracts.md)

`packages/design-system` 承载社区客户端全部色彩令牌、无框光学亚克力、水波纹、五彩纸屑微庆典、昼夜视图过渡、统一 `32 / 38 / 44px` 几何控制网格与七大通用无障碍组件族。`app-shell`、`domains/*` 与 `apps/*` 统一消费设计系统导出的受管原语（单一按钮权重词表 `primary | secondary | tertiary`）与 `--dkf-*` 语义令牌，静态守卫禁止在设计系统外散落裸色值或裸写原生 `<button>` / `<input>` / `<select>` / `<textarea>`。

## 净白画布、多空间色彩与可选柔光壁纸

1. **纯净画布与零色雾秩序**：浅色默认主画布 `--dkf-bg` 固定为纯净白 `#ffffff`（占视口 90% 以上面积），内凹输入槽、验证码格与分页底轨固定为无色相净灰 `rgb(0 0 0 / 0.034)`，深色主画布为 `#141416`、提亮层为 `#1e1f23`。切换任意主题色均保持画布与骨架屏纯净无色雾。用户仅在设置工作台显式开启可选背景壁纸预设时，画布才叠加高明度柔光保护遮罩以维持正文对比度，一键复位即刻回到纯净 `#ffffff`。
2. **高明度主色、OKLab 十阶色板、动态跟色波纹与多空间拾色器**：出厂默认主色为清透樱花粉 `#f06e8e`（内置 7 组二次元角色清透色板、支持 `deriveOklabColorRamp` 10 阶 OKLab 感知梯队派生与 `HSB / HSL / RGB` 三模式通道数值输入、全键盘方向键与 Alpha 轨的 2D 光谱 `ColorPicker`，分离 `onValueChange` 实时预览与 `onValueCommit` 存储落点），并配套清透翠绿 `--dkf-success`（`#10b981`）、明亮琥珀 `--dkf-warning`（`#f59e0b`）与清亮珊瑚红 `--dkf-danger`（`#ef4444`）。悬停态与水波纹（`--dkf-ripple-neutral / tinted / success / warning / danger / on-accent`）及通知光晕（`--dkf-glow-accent / success / warning / danger`）均随当前种子色与语义色在 `OKLab` 中实时派生，实心表面在相对亮度 `Y > 0.42` 时自动将前景墨水翻转为深色 `#18181b`。
3. **银灰主导空气阴影与首帧防闪白**：环境阴影由 `80%` 浅银灰 `#b3b3b3` 与 `20%` 主题色在 `OKLab` 混合后以低不透明度弥散；`tokens/boot-script.ts` 在 `<head>` 样式表之前同步锁定 `data-theme`、`data-seed`、`data-acrylic`、`data-colored-dock`、`data-wallpaper` 与 `data-reduced-motion`。

## 零外描边块面、共线几何与 GPU 合成器约束

| 图层类别 | 承载元素 | 材质与合成器约束 |
|---|---|---|
| 内容舞台（无框融白） | 三态作品卡 `ThumbCard`（`grid / list / tile`）、弹性毛毛虫页签 `TabBar`、双层裁切反白分段器 `Segmented`、全链路 `<Field>` 表单与时间族（`TextField` / `Textarea` / `RichCommentBox` / `TimecodePicker` / `DatePicker` / `DateTimePicker` / `OtpInput` / `NumberField` / `TagInput`）、选择与双极滑条族（`Switch` / `Checkbox` / `RadioGroup` / `Slider`）、实测滑块分页与一体式手风琴（`Pagination` / `Accordion`）、图像裁剪器 `ImageCropper`、16 步弹性角标水印 `ShadingIcon` 与全码状态舞台 `StatusStage`（`233 / 403 / 404 / 500 / 502 / 503 / offline`） | 统一 `border: 0`；同行控件严格对齐 `32px / 38px / 44px` 高度网格；输入框聚焦或报错自动经 `DkfFieldContext` 传导底部 `2px` 主题色/珊瑚红指示条并在非法提交时触发阻尼摇头；`ImageCropper` 采用纯 CSS 棋盘格与 8 点圆形控制柄（零 PaintWorklet MIME 依赖）。 |
| 一级无框亚克力浮层 | 悬浮胶囊 Dock（配 `Tooltip`）、吸顶搜索顶栏（含 `BrandLogo` 与 `Autocomplete`）、`Flyout` / `Popover`、`EmojiKaomojiPicker`、时间与日期滚轮浮窗、`Select` / `Combobox` / `Autocomplete` 下拉层、`DropdownMenu`（右向渐入与微滑）/ `ContextMenu`（`0ms` 瞬开）、`HoverCard`、基于 `@base-ui/react/toast` 的五语义着色发光紧凑叠卡 `ToastStack`（支持 `bottom-right` 与 `top-center`） | `border: 0`，双写 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(20px) saturate(180%)`，锁死静态圆角，配纯白极细内高光与空气/语义光晕阴影。 |
| 二级无框亚克力浮层 | 阻断式钟摆摇晃提示框 `AlertModal`（`grayscale(0.4)` 失饱和遮罩）、高危确认窗 `AlertDialog`（`useConfirmQueue`）、`Dialog`（支持 `dismissible={false}` 外部点击摇晃与 90° 旋转关闭钮）、基于 `@base-ui/react/drawer` 全方向合成器跟手的 `Drawer`、60fps 焦点缩放胶片条 `Lightbox`、可检索多栏「设置与个性化工作台」（含实时微缩舞台预览） | `border: 0`，双写 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(28px) saturate(180%)`，退场首帧即刻 `pointer-events: none`。 |

**GPU 合成器与分包约束（由 `tests/arch/*` 强制校验）**：
- 所有带 `backdrop-filter` / `-webkit-backdrop-filter` 的表面均锁死静态圆角，其 `transition` **禁止包含 `border-radius`、`width`、`height` 或 `all`**；命中 `prefers-reduced-transparency: reduce`、`prefers-contrast: more` 或 `data-acrylic="off"` 时自动退回干净实心表面。
- 常规按钮保持恒定温润圆角，禁止对 `>= 100px` 哨兵圆角做过渡或对 `border-radius` 套过冲 `linear()` 曲线。
- `packages/design-system/package.json` 声明 `"sideEffects": ["./src/styles/*.css", "*.css"]` 保障未引用原语 100% Tree-Shake；`/dev` 开发测试总控台与 `/dev/components` 全生态组件靶场均拆为独立 `React.lazy` 异步分包并受环境开关门控，对正式路由首屏体积零拖累。

## 触觉物理、四层立体反馈与昼夜圆切

1. **统一曲线词汇、全组件跟色波纹与高危浮动装饰**：核心动效统一使用四条具名物理曲线——急速出鞘 `--dkf-ease-expo-out`（`cubic-bezier(0.16, 1, 0.3, 1)`）、弹性回弹 `--dkf-ease-back-out`（`cubic-bezier(0.175, 0.885, 0.32, 1.275)`）、钟摆摇晃 `--dkf-ease-swing`（`cubic-bezier(0.39, 0.575, 0.565, 1)`）与 27 节点线性弹簧 `--dkf-ease-icon-spring`。所有交互表面统一接入带 `70ms` 触屏滚动防误触与实时遥测（`subscribeRippleTelemetry`）的柔边跟色水波纹；主警告/危险按钮内嵌 5 枚漂浮半透明矢量角标（悬停膨大、危险态伴 `90deg` 旋转）与保宽底部双波浪加载条；`CopyButton` 采用双层 `inline-grid` 锁定最大标签宽度（`0.00px` CLS）；`fireConfetti` 与 `AnimatedStateIcon` 在 `reducedMotion` 下自动退化为瞬时无闪烁切换。
2. **四层立体反馈体系**：按打断等级严格分工——（1）轻量非阻断提示由 `ToastStack` 承载，图标圆章、正文墨水、语义光晕与底部 `2px` 进度条全量随 `info / success / warning / danger / loading` 语义着色，悬停或聚焦自动冻结计时；（2）阻断式重要提醒由 `AlertModal`（`useAlertQueue` / `showAlert`）承载，以 `grayscale(0.4)` 失饱和幕布衬托三拍错峰入场卡片，点击弹窗外空白区域不静默忽略，而是围绕顶部中心轴心触发零回流双别名阻尼钟摆摇晃（`-5° → +4° → -3° → +2° → -1° → 0°`）；（3）不可逆危险操作由 `AlertDialog`（`useConfirmQueue` / `confirm`）承载，默认聚焦安全「取消」键并同样启用外部点击钟摆防呆；（4）表单校验失败（`TextField` / `OtpInput` / `TagInput` / `Autocomplete`）就地触发水平阻尼摇头（`headshake`）与底部珊瑚红指示条。
3. **弹性微交互、实测几何与零残留昼夜圆切**：`TabBar` 指示条采用前进/回退非对称双端点拉伸（领先边急出 + 拖尾边 `42ms` 延迟弹簧追赶 + 按住挤压）；`Segmented` 采用双层同步 `clip-path` 反白文字覆层与 `ResizeObserver` 实测几何；`Checkbox` / `RadioGroup` / `Switch` / `Slider` 配备 `9px` 柔光触摸光环、两拍内填描边勾选与中心圆点微弹反馈；`ShadingIcon` 以 16 步 `22.5°` 弹性步进机械旋转点缀状态页与总控页角落；`syncDualThemePaletteStylesheet` 仅在种子色变化时预编译浅/深双态样式表，明暗切换退化为 `O(1)` 的 `data-theme` 单属性翻转与零残留圆形视图过渡（保持 `document.documentElement.style.length === 0`）。
