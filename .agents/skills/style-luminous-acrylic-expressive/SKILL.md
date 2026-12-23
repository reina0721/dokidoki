---
name: style-luminous-acrylic-expressive
description: >-
  Use ONLY when designing, building, restyling, or reviewing interfaces that
  explicitly opt into the clean luminous acrylic and expressive tactile style:
  crisp pure-white light canvas showcasing vivid high-lightness pastel accents
  mixed in OKLab, 3-level borderless surface ceiling with scoped cover atmosphere,
  high-saturation specular frosted-glass floating chrome, asymmetric tactile press
  with touch-protected feathered water ripples, optical blur-bridged state morphs,
  ViewTransition list/stage choreography, zero-flash circular theme transitions,
  and damped 3-layer stacked notifications.
---

# 净白清透光学亚克力、鲜活高明度主色与灵动编排流派准则

本文件属于**按需显式挂载的特定视觉与交互流派包（`style-*`）**，仅在目标工作区明确选定「净白清透画布 + 高明度二次元鲜活主色 + 无框光学亚克力浮岛 + 柔和染光水波纹与空间连续编排」风格时激活。跨流派通用的几何稳态、复合组合与微交互物理遵循 `frontend-design-mindset`、`frontend-system-composition` 与 `master-craft-rauno-emil`。精确色彩混色比、缓动曲线与组件/编排配方见 [optical-and-spring-recipes.md](references/optical-and-spring-recipes.md)。

## 核心判断模型

### 1. 90% 净白画布、鲜活高明度主色与局部钳制封面氛围
- 清透灵动感的根源在于**底子极净、点缀极亮、氛围守界**——若把全局大画布、输入框与骨架统统染上主题色雾，整屏立刻沦为浑浊老气的脏色水；反之若在作品详情页或创作者空间完全禁止局部氛围呼应，又会显得寡淡机械。
- **净底亮色与局部氛围法则**：
  - **全局画布与中性底槽零色雾污染**：浅色主画布保持 **100% 纯净白 `#ffffff`**（占视口 90% 以上面积），内凹输入槽、验证码格与分段轨采用零色相极浅净灰（`rgb(0 0 0 / 0.034)`），深色主画布采用克制净曜黑（`#141416`）与微提亮层（`#1e1f23`）；仅当用户在个性化工作台显式开启壁纸预设时才叠加高明度柔光保护遮罩；
  - **主色与四级语义色保持高明度清透感，悬停混白提亮**：主交互色（默认清透樱花粉 `#f06e8e`）及成功绿（`#10b981`）、警告琥珀（`#f59e0b`）、危险珊瑚红（`#ef4444`）原色直出；细指针悬停时在 `OKLab` 向白色混入 `15% ~ 20%` 透亮发光，按下时混入 `4% ~ 8%` 黑色收稳；实心表面相对亮度 `Y > 0.42` 时自动将前景墨水翻转为 `#18181b`；
  - **局部钳制封面氛围作用域（Scoped Clamped Atmosphere）**：从作品封面或创作者头图提取氛围色时，必须在 `OKLab / OKLCH` 内严格钳制明度与彩度上下界，且**仅允许注入局部卡片或详情头图容器作用域变量（如 `--dkf-local-accent`）驱动柔和空气光晕或局部强调件，严禁写回 `:root` 污染全局 `--dkf-bg` 纯白画布**；
  - **银灰主导空气光晕与五语种字形正统性**：环境阴影由 `80%` 浅银灰 `#b3b3b3` 与 `20%` 主题色低不透明度弥散；按 `:lang(zh-Hans | zh-Hant | ja | ko | en)` 自动切换对应地区首选 CJK 字族栈，同步 `<meta name="theme-color">`。

### 2. 块元素零外描边、三级表面天花板与主次版式节奏
- **三级表面海拔天花板（拒绝“卡套卡”塑料堆砌）**：
  1. **L0 纯净主舞台（`--dkf-bg`）**：信息流内容卡片在静息态零边框、零底色框、零毛玻璃，图文直接呼吸于纯白画布之上，仅在细指针悬停时平滑上浮 `-6px` 浮现白底与银灰空气光晕；
  2. **L1 轻分区或亚克力浮岛（`--dkf-surface-subtle` / `.dkf-acrylic`）**：用于页头横幅、空状态或常驻悬浮导航壳；**严禁在 L1 区块内层层套娃带阴影的白卡片**；
  3. **L2 内凹交互槽（`--dkf-inset-bg`）**：输入框、分段器、分页轨、标签胶囊统一 `border: 0`，聚焦或报错靠底部中心展开的 `2px` 主题色/珊瑚红指示条表达。
- **编辑级主次节奏与组件级 `@container`**：发现流支持焦点推荐位与常规流的主次尺度组合并保持响应式栅格严整闭合；正式业务页面克制使用大写装饰水印（单屏不重复铺排）；多体裁内容卡片（视频、插画集、专栏、音频）采用复合插槽 + 主动作热区铺满语义（零嵌套 `role="button"`）并基于 `@container` 自适应主舞台、窄侧栏与抽屉。

### 3. 非对称触觉物理、空间连续编排与双轨减动效
- **非对称稳态圆角点击感与按住蓄力**：常规按钮保持恒定温润圆角，按下快沉（`~100ms` `scale(0.972)`）、松手柔弹（`~240ms`），配合 `O(1)` 文档委托羽化水波纹（触屏 `70ms / 8px` 防滚动误触）；支持免弹窗打扰的按住蓄力确认（`HoldButton` 主题/珊瑚柔光充能推进、中途松手瞬退归零）。
- **突破单控件局限的空间与状态编排原语**：
  1. **同位光学微模糊形变（`MorphSwap`）**：按钮文案 ↔ 加载转圈、复制按钮双态切换、状态图标矢量切换、通知 `loading → success/danger` 及评论编辑/预览切换，统一以 `150ms ~ 190ms` 微缩放 + 瞬态 `blur(1.5px)` 柔和融合，消灭 `visibility: hidden` 第 0 帧硬切（初次挂载 `0ms` 静止直出，稳态零 `filter` 残留）；
  2. **集合重排与视图切换连续性（`FluidCollection`）**：基于 React 19.3 `<ViewTransition>`（`default="none"`）与 `startTransition`，让作品排序、网格/列表/磁贴三态切换、收藏移除与多标签增删平滑滑移落位，单屏条目超限自动降级避免大列表掉帧；
  3. **内禀高度呼吸与防频闪异步节奏（`CollapsibleRegion` + `useSpinDelay` + `useOptimisticToggle`）**：动态报错条、激活筛选栏与多行标签以 `0fr ↔ 1fr` 平滑展开收拢（折叠态冻结内容并施加 `inert`）；`< 120ms` 快响应不闪转圈，骨架屏与真实卡片在三态视图下 `1:1` 像素对齐（`0px` CLS），点赞/收藏 `0ms` 乐观绽放并在失败时温和回滚；
  4. **三阶风险浮层与利落快收**：`L1 info/success` 提示窗采用清透幕布、点空白/`Esc` 顺滑关闭且内部内容 `< 260ms` 同向凝聚浮现（不四向拖沓飞散）；脏表单弹窗/抽屉点外部空白触发钟摆/轴向微震，显式点右上角 `×` 唤起放弃草稿确认而不死锁；**全部浮层、抽屉与叠卡通知在 `[data-ending-style]` 首帧即刻 `pointer-events: none` 并统一走 `--dkf-ease-in-fast` 快收曲线**。
- **零残留昼夜圆形 `ViewTransition` 与双轨 `reduced-motion`**：预编译双态色板实现 `O(1)` `data-theme` 翻转与零 `fill: 'forwards'` 圆切；开启减弱动效时剥离一切空间位移、摇晃、圆切与礼花，但**完整保活功能性加载旋转、温和呼吸的不定态进度条、通知倒计时条与 `120ms` 原地透明度确认**。

## 高发缺陷征兆（交付前双引擎多帧实测必查）

- 浅色画布、输入框或骨架屏染上粉蓝主题色雾，或局部封面提色越界写回全局背景；L1 灰卡内又套多层白卡与 `1px` 描边。
- 切换日文/繁中/韩文仍命中简体中文字体渲染错异体字，或卡片外层挂 `role="button"` 包裹子按钮、骨架屏切换真实卡片时发生十余像素高度跳变。
- 排序、切换网格/列表/磁贴视图、删标签或切按钮加载态出现 `0ms` 硬切瞬移；`Drawer` / `Toast` 退场漏掉快收曲线，或开启减弱动效后加载转圈被 `0.01ms` 一刀切冻死。
