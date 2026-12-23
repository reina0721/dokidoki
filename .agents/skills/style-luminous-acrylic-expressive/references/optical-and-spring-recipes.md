# 净白清透光学配比、七大无框组件族与逐帧零故障动效配方

本参考文件提供 `style-luminous-acrylic-expressive` 流派的精确数值配方与全量基础原语光学约定。

## 一、色彩与空气光晕配比

### 1. 画布与中性表面（零主题色雾）

| 语义令牌 | 浅色态（Light） | 深色态（Dark） | 说明 |
|---|---|---|---|
| `--dkf-bg` | `#ffffff` | `#141416` | 主画布（浅色占视口 90%+ 纯净白） |
| `--dkf-surface-elevated` | `#ffffff` | `#1e1f23` | 悬停浮起卡片、实心降级浮层 |
| `--dkf-surface-subtle` | `#f8f9fa` | `#191a1e` | 空状态横幅、骨架底与轻分区块 |
| `--dkf-inset-bg` | `rgb(0 0 0 / 0.034)` | `rgb(255 255 255 / 0.06)` | 输入框、文本域、验证码格、分段器、分页轨内凹净灰底 |
| `--dkf-hover-overlay` | `rgb(0 0 0 / 0.045)` | `rgb(255 255 255 / 0.065)` | 中性无背景控件与菜单行悬停柔光 |
| `--dkf-divider` | `rgb(0 0 0 / 0.06)` | `rgb(255 255 255 / 0.075)` | 极轻明度分隔柔线（仅用于 `Divider` 与菜单组间距） |
| `--dkf-text-1` | `#1f2328` | `#f4f5f7` | 一级标题与正文 |
| `--dkf-text-2` | `#596069` | `#b8bec6` | 次要说明文本 |
| `--dkf-text-3` | `#8a919a` | `#7d848d` | 占位符与辅助元数据 |

### 2. 高明度清透主题色与四级语义功能色（OKLab 混色）

预设角色色板：`pink (#f06e8e)` · `blue (#4581e1)` · `purple (#9b5de5)` · `green (#3eb489)` · `amber (#f59e0b)` · `cyan (#199bb6)` · `coral (#ef476f)`。

语义功能种子色：
- `--dkf-success`: `#10b981`（清透翠绿，前景色 `#ffffff`，轻底 `11%` alpha，悬停 `OKLab` 混白 `16%`）
- `--dkf-warning`: `#f59e0b`（明亮琥珀，实心按钮前景色 `#18181b`，文本态微调可读琥珀 `#c97a04` / 深色 `#fbbf24`，轻底 `13%` alpha）
- `--dkf-danger`: `#ef4444`（清亮珊瑚红，前景色 `#ffffff`，轻底 `11%` alpha，悬停 `OKLab` 混白 `16%`）

主色派生公式：
- `--dkf-accent`: 原色直出（如 `#f06e8e`）；
- `--dkf-on-accent`: 相对亮度 `Y <= 0.42` 时取 `#ffffff`，`Y > 0.42`（如琥珀金或自定义亮黄）时自动翻转取 `#18181b`；
- `--dkf-accent-hover`: 浅色 `mixOklab(accent, #ffffff, 18%)`，深色 `mixOklab(accent, #ffffff, 14%)`；
- `--dkf-accent-pressed`: `mixOklab(accent, #000000, 4.5%)`；
- `--dkf-shadow-air`: 基于 `mixOklab(accent, #b3b3b3, 80%)` 低不透明度弥散。

## 二、七大无框基础组件族设计要点

1. **动作与微庆典（Actions）**：
   - `Button` 提供 `primary`（实心发光）、`secondary`（主题/语义轻底着色文字）、`tertiary`（无背景中性/着色文字）三级权重，叠加 `default / success / warning / danger` 四级语义与 `sm(32px) / md(38px) / lg(44px)` 三档高度；异步加载锁定原标签盒宽 `0px` 跳变；`CopyButton` 原位切换翠绿对勾；`fireConfetti` 使用 7 角色色板渲染轻量 Canvas 礼花并在 `reducedMotion` 下自动跳过。
2. **输入与验证（Forms）**：
   - `TextField`、`Textarea`、`OtpInput`、`NumberField`、`TagInput` 均采用 `border: 0` + `--dkf-inset-bg` 内凹槽；聚焦时底部 `2px` 主题色条从中心平滑展开（`scaleX(0 → 1)`），`invalid` 态展开 `--dkf-danger` 底条并配 `Field` 语义错误说明，绝不画四边红框；`FileDropzone` 封装隐藏文件输入与拖拽预览。
3. **选择与弹性滑条（Selection & Sliders）**：
   - `Checkbox` 采用 `18px` 圆润方框向内实心收缩染色动画，完整支持 `indeterminate` 半选横杠与全选联动及 `CheckCard` 封面批量复选；`Select` 与 `Combobox` 打开一级毛玻璃浮层并以左侧 `3px` 圆头主题色竖条标记当前选中项；`Slider` 支持单/双滑块、`buffered` 缓冲段、悬浮预览气泡、越界双曲橡皮筋微伸展、双极 `origin` 指针微磁吸与中键/双击/触屏长按平滑滑回复位；`CapsuleSlider` 采用双层 `clip-path` 实现推进填充时等宽数值跨交界线实时反白，并同样支持越界橡皮筋阻尼与平滑归零。
4. **导航、分页与折叠滚动（Navigation & Disclosure）**：
   - `TabBar` 支持水平与垂直双方向滑动 `3px` 胶囊条及计数徽标；`Pagination` 在无框净灰轨道上驱动平滑横移的主题色页码滑块、方向性页码滚轮动画与点击直输跳页；`SortControl` 点击激活项 `180°` 翻转升降序箭头；`Accordion` 零边框线折叠；`ScrollArea` 提供悬浮自显半透明细胶囊滚动条。
5. **浮层、菜单与阻尼抽屉（Overlays & Menus）**：
   - 弹窗与抽屉遵循三阶风险分流：`AlertModal` 中 `info`/`success` 默认清透非灰幕且点外部空白与 `Esc` 顺滑关闭（`success` 叠翠绿光晕），`warning`/`danger` 或显式 `dismissible={false}` 启用去饱和聚焦幕布并拦截外部点击与 `Esc` 触发顶部轴心钟摆摇晃；`AlertDialog` 默认禁点遮罩关闭、初始焦点置于安全取消按钮、按 `Esc` 安全归结取消；`Dialog` 在 `dismissible={false}` 时同步拦截外部点击与 `Esc` 触发钟摆摇晃；`Drawer` 支持左/右侧边抽屉与带顶部抓手、`setPointerCapture` `1:1` 跟手阻尼拖拽的底部抽屉，`unsavedChanges={true}` 被拦截关闭时触发对应轴向阻尼微震；锚定浮层均按落位 `data-side` 微移入场并采用非对称快收离场；`EmojiKaomojiPicker` 提供分类颜文字/Emoji 与最近使用无框浮窗；`ContextMenu` 右键 `0ms` 瞬发，`TooltipProvider` 相邻悬停 `0ms` 热交接且触屏静默，`HoverCard` 提供安全指针桥与相邻短冷却热交接悬浮名片。
6. **进度、骨架与异步状态（Feedback）**：
   - `ToastStack` 支持四级语义色、3 层微缩叠卡、展开态连续悬停热区桥接、底部 `2px` 进度条与行内撤销动作；`InlineAlert` 提供无框轻底提示横幅；`ProgressBar` 与 `ProgressRing` 同时支持定值推进与双波/旋转弧不定态；`Skeleton` 保持零色偏纯净灰流光；`EmptyState` 与 `ErrorState` 区分空列表、筛选无结果与保宽原位重试。
7. **社区展示与媒体基元（Display & Media）**：
   - `Avatar` 支持在线绿点、官方认证 V 标、头像框挂件环插槽与 `AvatarGroup` 叠放；`AnimatedStateIcon` 首次挂载静态直出，正向激活轻弹微绽而逆向取消零过冲平滑收敛；`Badge`、`SectionHeader` 与 `Tag`（支持选中前置对勾滑入、原名星标与可删按钮）统一 `border: 0`；`Spoiler` 支持萌娘黑幕/主题彩幕（含 `<ruby>` 注音）与块级剧透遮罩；`Lightbox` 提供纯 `transform` 滚轮/拖拽无极缩放、速度识别快划切图、方向滑入衔接与 `1x` 纵向拖拽阻尼关窗体验。

## 三、零残留昼夜圆切视图过渡红线

1. **双态预编译样式表 + `O(1)` 切明暗**：仅在 `seedHex` 变更时将浅/深两套令牌一次性编译进 `<style data-dkf-palette="true">`（`:root[data-seed][data-theme='light'|'dark']`），**严禁在明暗切换路径上循环调用 `root.style.setProperty`**；切换瞬间仅翻转 `root.dataset.theme` 并经 `flushSync` 与快照帧对齐，将存储持久化延后至过渡结束。
2. **伪元素 `fill: 'forwards'` 禁令与显式回收**：`document.documentElement.animate(..., { pseudoElement: '::view-transition-*(root)' })` **严禁设置 `fill: 'forwards'`**（否则首轮 `Light → Dark` 会把 `::view-transition-old(root)` 永久钉死在 `circle(0px)`，直接炸毁第二轮 `Dark → Light` 底图）；垫底伪元素须显式驱动 `clipPath: ['none', 'none']`，全部 WAAPI 实例在 `finally` 中 `.cancel()` 回收，并用单调 `transitionEpoch` + `skipTransition()` 守卫快速连点。
3. **静态属性过渡锁与零死区曲线**：通过静态预编译规则 `:root[data-vt-running='true']` 锁死过渡并暂停底层无限 `@keyframes`，零动态 `CSSStyleSheet` 分配；扩散采用 `420ms cubic-bezier(0.22, 1, 0.36, 1)`、收拢采用 `400ms cubic-bezier(0.32, 0.08, 0.24, 1)`，彻底消除 `cubic-bezier(0.75, 0, 0, 1)` 前 `130ms` 视觉停滞死区，并通过指针捕获 + 键盘焦点中心回退精准定位圆心。
