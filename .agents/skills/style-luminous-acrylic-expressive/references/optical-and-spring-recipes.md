# 净白清透光学配比、基础组件族与空间连续编排配方

本参考文件提供 `style-luminous-acrylic-expressive` 流派的精确数值配方、多语种排版栈、局部封面提色钳制边界与原语/编排光学约定。

## 一、色彩、局部氛围钳制与五语种字形栈

### 1. 画布与中性表面（零全局主题色雾，最多三级表面纵深）

| 语义令牌 | 浅色态（Light） | 深色态（Dark） | 海拔归属与说明 |
|---|---|---|---|
| `--dkf-bg` | `#ffffff` | `#141416` | L0 主画布（浅色占视口 90%+ 纯净白，切换任何种子色均零色雾） |
| `--dkf-surface-elevated` | `#ffffff` | `#1e1f23` | L1 悬停浮起卡片、实心降级浮层 |
| `--dkf-surface-subtle` | `#f8f9fa` | `#191a1e` | L1 空状态横幅、页头轻分区块（禁止在其内部套娃带阴影 L1 白卡） |
| `--dkf-inset-bg` | `rgb(0 0 0 / 0.034)` | `rgb(255 255 255 / 0.06)` | L2 输入框、文本域、验证码格、分段器、分页轨内凹净灰底 |
| `--dkf-hover-overlay` | `rgb(0 0 0 / 0.045)` | `rgb(255 255 255 / 0.065)` | 中性无背景控件与菜单行悬停柔光 |
| `--dkf-divider` | `rgb(0 0 0 / 0.06)` | `rgb(255 255 255 / 0.075)` | 极轻明度分隔柔线（仅用于 `Divider` 与菜单组间距） |
| `--dkf-text-1` | `#1f2328` | `#f4f5f7` | 一级标题与正文 |
| `--dkf-text-2` | `#596069` | `#b8bec6` | 次要说明文本 |
| `--dkf-text-3` | `#8a919a` | `#7d848d` | 占位符与辅助元数据 |

### 2. 高明度清透主题色、四级语义色与局部封面氛围双钳制

预设角色色板：`pink (#f06e8e)` · `blue (#4581e1)` · `purple (#9b5de5)` · `green (#3eb489)` · `amber (#f59e0b)` · `cyan (#199bb6)` · `coral (#ef476f)`。

语义功能种子色：
- `--dkf-success`: `#10b981`（清透翠绿，前景色 `#ffffff`，轻底 `11%` alpha，悬停 `OKLab` 混白 `16%`）
- `--dkf-warning`: `#f59e0b`（明亮琥珀，实心按钮前景色 `#18181b`，文本态微调可读琥珀 `#b87407` / 深色 `#fbbf24`，轻底 `12%` alpha）
- `--dkf-danger`: `#ef4444`（清亮珊瑚红，前景色 `#ffffff`，轻底 `11%` alpha，悬停 `OKLab` 混白 `16%`）

主色与局部封面氛围派生公式：
- `--dkf-accent`: 原色直出（如 `#f06e8e`）；相对亮度 `Y <= 0.42` 时 `--dkf-on-accent` 取 `#ffffff`，`Y > 0.42` 时自动翻转取 `#18181b`；
- `--dkf-accent-hover`: 浅色 `mixOklab(accent, #ffffff, 18%)`，深色 `mixOklab(accent, #ffffff, 14%)`；`--dkf-accent-pressed`: `mixOklab(accent, #000000, 4.5%)`；
- `--dkf-shadow-air`: 基于 `mixOklab(accent, #b3b3b3, 80%)` 低不透明度弥散；
- **局部封面氛围双钳制（Scoped Clamped Cover Atmosphere）**：从任意用户封面或头图提取代表色时，在 `OKLCH` 空间强制钳制明度（浅色 `L ∈ [0.58, 0.76]`，深色 `L ∈ [0.62, 0.78]`）与彩度（`C ∈ [0.06, 0.16]`；输入纯黑、纯白或低饱和灰图 `C < 0.025` 自动回退当前 `--dkf-accent`），仅挂载于单张卡片或详情页头图局部容器作用域（写入 `--dkf-local-*` 驱动局部环境柔光或局部进度强调），严禁写回根文档污染 `--dkf-bg`。

### 3. 五语种 CJK 地区首选字族路由与微排版

- `:lang(zh-Hans)` / 默认：`Inter` → `Noto Sans CJK SC` → `Source Han Sans SC` → `PingFang SC` → `Microsoft YaHei UI`
- `:lang(zh-Hant)`：`Inter` → `Noto Sans CJK TC` → `Source Han Sans TC` → `PingFang TC` → `Microsoft JhengHei UI` → `Noto Sans CJK HK`
- `:lang(ja)`：`Inter` → `Noto Sans CJK JP` → `Source Han Sans JP` → `Hiragino Kaku Gothic ProN` → `Hiragino Sans` → `Yu Gothic UI` → `Meiryo`
- `:lang(ko)`：`Inter` → `Noto Sans CJK KR` → `Source Han Sans KR` → `Apple SD Gothic Neo` → `Malgun Gothic`
- `:lang(en)`：`Inter` → `-apple-system` → `BlinkMacSystemFont` → `Segoe UI` → `Noto Sans CJK SC`
- 全局微排版：正文与标签开启 `text-autospace: normal`；大标题与空状态标题开启 `text-wrap: balance`；多行摘要与弹窗说明开启 `text-wrap: pretty`；`<head>` 动态同步 `<meta name="theme-color">` 与当前浅/深画布底色一致（`#ffffff` ↔ `#141416`）。

## 二、基础无框组件族设计要点

1. **动作与微庆典（Actions）**：
   - `Button` 提供 `primary | secondary | tertiary` 三级权重 × 四级语义 × `sm(32px) / md(38px) / lg(44px)` 三档高度；按下采用非对称时序（按下 `~100ms` 贴手微沉，释放 `~240ms` 柔弹）；异步加载启用 `120ms` 延迟防频闪窗与 `260ms` 最小驻留，通过同位光学微模糊平滑过渡文案与转圈且锁定盒宽 `0px` 跳变；支持免弹窗的按住蓄力确认 `HoldButton`（按住 `850ms` 柔光推进充能，中途松手 `160ms` 快退归零）；`CopyButton` 双文案同格微模糊滚轮切换；`fireConfetti` 在 `reducedMotion` 下静默跳过。
2. **输入与验证（Forms）**：
   - `TextField`、`Textarea`、`OtpInput`、`NumberField`、`TagInput` 统一 `border: 0` + `--dkf-inset-bg` 内凹槽与底部 `2px` 中心展开指示条；`<Field>` 报错信息经内禀高度平滑展开；`NumberField` 同时覆盖点击、键盘与长按连发撞极值边界的轴向微震；`RichCommentBox` 编辑与预览同高锁定并以微模糊柔和切换。
3. **选择与弹性滑条（Selection & Sliders）**：
   - `Checkbox` 两拍内填描边勾选，`CheckCard` 内嵌选中环；`Select` / `Combobox` / `Autocomplete` 共享一级亚克力浮层与 `.dkf-option-item` 悬停微滑；`Slider` 与 `CapsuleSlider` 支持越界纯 `transform` 双曲橡皮筋伸展、双极零点指针微磁吸与平滑复位，且在非 `cursor` 气泡模式下移动指针保持零 React `setState` 重渲染。
4. **导航、分页与折叠滚动（Navigation & Disclosure）**：
   - `TabBar` 预留粗体选中隐形等宽测量层（`0px` 邻项挤跳）、双端点非对称胶囊指示条与 `dir="rtl"` 键盘方向键自动镜像；`Segmented` 采用 `280ms` 双层 `clip-path` 同步反白；`Pagination` 实测页码滑块与方向滚轮；`Accordion` 零边框折叠；`ScrollArea` Flex 高度传导与光学出血补偿。
5. **浮层、菜单与阻尼抽屉（Overlays & Menus）**：
   - 三阶风险分流：`L1 info/success` 清透幕布、点空白/`Esc` 软关闭且内部 `< 240ms` 同向凝聚入场；`L2` 脏表单弹窗/抽屉点外部空白触发钟摆/轴向微震，**显式点击右上角 `×` 按钮触发放弃草稿确认或受控退出而不死锁**；`L3` 去饱和灰幕与安全取消初焦；**全系浮层（含 `Drawer` 与 `Toast`）在 `[data-ending-style]` 首帧即刻 `pointer-events: none` 并走 `--dkf-ease-in-fast` 快收离场**；`ContextMenu` 主菜单及级联子菜单统一 `0ms` 瞬发；`HoverCard` 在整个退场周期保持 `data-instant` 锁定不回弹。
6. **进度、骨架与异步状态（Feedback）**：
   - `ToastStack` 五语义发光叠卡、悬停暂停与展开热区桥接，`promiseToast` 状态切换采用微模糊平滑衔接；`SkeletonThumbCard` 在 `grid / list / tile` 三态下与真实卡片盒模型 `1:1` 像素对齐；高频点赞/收藏采用 `0ms` 乐观更新与失败平缓回滚重试协议。
7. **多体裁媒体展示基元（Display & Media）**：
   - 多体裁作品卡片支持视频、插画图集、专栏长文与音频插槽扩展，采用 `<article>` + 主标题伪元素热区铺满（Stretched Primary Action）+ 平级浮层子按钮的合法无障碍结构，并基于 `@container` 容器查询自适应主舞台、窄侧栏与抽屉；`AnimatedStateIcon` 首次挂载静态直出，状态切换采用光学微模糊与正向微绽/逆向平缓非对称物理；`Lightbox` 支持速度识别快划与 `1x` 下拉渐透收起。

## 三、空间连续编排、昼夜圆切与双轨减动效红线

1. **声明式空间与状态编排原语**：
   - `MorphSwap`：`150ms ~ 190ms` `opacity` + `scale(0.94 → 1)` + `blur(1.5px → 0px)` 桥接同位图标、按钮加载与文案状态更替（首次挂载 `0ms` 静止直出，稳态零 `filter` 残留）；
   - `FluidCollection` / `FluidItem` / `runFluidTransition`：基于 React 19.3 `<ViewTransition>`（`default="none"`）、`startTransition` 与 `addTransitionType`，驱动列表排序、三态视图切换、收藏移除与标签增删的平滑位移重排（单屏默认上限 `24` 项，超限自动降级）；
   - `CollapsibleRegion`：基于 `grid-template-rows: 0fr → 1fr` + `opacity` 平滑展开报错提示、搜索条件横幅与折叠面板（折叠态冻结离场内容并施加 `inert`）；
   - `SharedStageElement`：跨路由封面共享形变通过运行期计数表保证全文档同一时刻唯一 `view-transition-name`，并在检测到 `popstate` 历史回退或原生侧滑返回时自动瞬切旁路；
   - `CoverAtmosphereScope`：基于 `deriveClampedCoverAtmosphere` 仅在局部容器写入 `--dkf-local-*` 氛围变量，绝不染脏 `:root` 与 `--dkf-bg`。
2. **双态预编译样式表 + 零残留昼夜圆切**：仅在 `seedHex` 变更时编译 `<style data-dkf-palette="true">`，明暗切换为 `O(1)` 的 `data-theme` 翻转；`::view-transition-*(root)` 消费 `:root` 具名缓动曲线、严禁 `fill: 'forwards'`，垫底伪元素锁 `clipPath: ['none', 'none']` 并在 `finally` `.cancel()` 回收。
3. **双轨 `reduced-motion` 语义降级**：命中 `:root[data-reduced-motion='true']` 或 `@media (prefers-reduced-motion: reduce)` 时，仅抑制空间平移、缩放过冲、钟摆摇晃、圆切扩散、级联入场与礼花粒子，**保留 `120ms` 温和透明度/颜色确认，并保活 `Button` / `Toast` 加载旋转器、`ProgressBar` 不定态柔和原地呼吸与通知倒计时进度条的正常运转**（禁止全局 `0.01ms !important` 一刀切冻死功能态）。
