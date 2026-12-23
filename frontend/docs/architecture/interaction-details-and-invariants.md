# 交互细节与联动不变量

[← 上一篇：页面装配、空间编排与多体裁组合](composition-and-choreography.md) · [前端文档](../README.md) · [下一篇：契约、实时池与模块隔离 →](domain-isolation-and-contracts.md)

本文件记录社区客户端（`frontend/`）现行有效的光学边界、阻断分级、微交互物理与受牵连测试靶位。一切样式令牌、原语手感与浮层策略调整均须先对照下表排查牵连面，并在同一次变更中联动更新源码、演示靶场与回归断言。

## 光学、几何与合成器不变量

| 维度 | 现行约束 | 关联令牌 / 守卫 |
|---|---|---|
| 画布、局部氛围与零色雾 | 浅色主画布保持纯白 `#ffffff`，内凹槽保持零色相净灰，骨架屏保持中性流光；仅用户显式启用壁纸预设时叠加柔光保护遮罩；`CoverAtmosphereScope` 仅在局部容器写入 `--dkf-local-accent` 与 `--dkf-local-glow`，绝不写回 `:root` 或污染 `--dkf-bg`。 | `--dkf-bg`、`--dkf-inset-bg`、`--dkf-accent`、`--dkf-local-accent`、`--dkf-local-glow` |
| 块级零外描边 | 所有块面容器、按钮、输入槽、选项、卡片、菜单、抽屉、弹窗、蓄力按钮与局部氛围容器统一 `border: 0`；选中态高亮环采用 `inset` 阴影防滚动裁切；L1 分区卡内不套嵌带独立阴影的 L1 提亮白卡。 | `tests/arch/optical-compositor-safety.test.ts` |
| 亚克力合成器安全 | 凡声明有效 `backdrop-filter` 必双写 `-webkit-backdrop-filter`，锁死静态圆角且禁止过渡 `border-radius / width / height / all`。 | `tests/arch/optical-compositor-safety.test.ts` |
| 几何网格与三档非对称按压 | 同行控件严格对齐 `26 / 32 / 38 / 44px` 网格；按压缩放收敛至三档令牌（按下 `95ms` 快沉、松手 `240ms` 柔回），常规按钮保持恒定温润圆角。 | `--dkf-press-card`、`--dkf-press-control`、`--dkf-press-icon` |
| 具名动效曲线 | `:root` 外与视图过渡脚本内禁止散落匿名 `cubic-bezier(...)` 字面量；统一消费具名缓动与多节点线性弹簧曲线。 | `--dkf-ease-out-max`、`--dkf-ease-expo-out`、`--dkf-ease-out-smooth`、`--dkf-ease-out-damped`、`--dkf-ease-back-out`、`--dkf-ease-swing`、`--dkf-ease-in-out-smooth`、`--dkf-ease-in-fast`、`--dkf-ease-icon-spring` |
| 五语种字族与宿主同色 | 按 `:lang(zh-Hans \| zh-Hant \| ja \| ko \| en)` 路由地区首选字族栈，配合 `text-autospace: normal` 与 `text-wrap: balance / pretty`；`<meta name="theme-color">` 随昼夜切换与系统主题同步刷新；顶栏承接 `ViewportPort` 窗口控件安全区与 `env(safe-area-inset-top)`。 | `--dkf-font-sans`、`--dkf-window-titlebar-inset`、`tests/arch/optical-compositor-safety.test.ts` |
| 双轨减弱动效 | 命中 `:root[data-reduced-motion='true']` 或 `prefers-reduced-motion: reduce` 时剥离位移、过冲、摇晃、圆切与礼花，同时保活加载旋转、不定态进度条柔和呼吸与通知倒计时（禁止通配符 `* { animation-duration: 0.01ms !important }` 一刀切冻死功能状态）。 | `tests/arch/optical-compositor-safety.test.ts` |
| 昼夜圆形视图过渡 | 双态色板预编译进 `<style data-dkf-palette="true">`，明暗切换为 `O(1)` 的 `data-theme` 翻转；伪元素动画严禁 `fill: 'forwards'`，垫底伪元素显式锁 `clipPath: ['none', 'none']` 并在 `finally` 取消回收。 | `packages/design-system/src/motion/view-transition.ts` |
| O(1) 委托跟色水波纹 | 全站共用单份文档级事件委托；触屏设 `70ms / 8px` 滚动防误触窗；复合视觉卡片通过 `data-dkf-ripple-surface` 绑定 `__stage`，不透明媒体载体使用 `layer: 'overlay'`。 | `packages/design-system/src/motion/ripple.ts` |
| 滚动传导与光学出血 | `.dkf-scroll-area` 保持 `display: flex; flex-direction: column; min-height: 0`；带阴影或外扩光环的滚动区通过 `bleed` 负边距补偿裁切边，`.dkf-checkbox-row / .dkf-radio-row / .dkf-color-picker__plane` 不裁切溢出。 | `tests/arch/optical-compositor-safety.test.ts` |

## 三阶风险阻断、焦点栈与输入法契约

| 风险层级 | 适用原语与默认条件 | 幕布材质与情绪表现 | 外部点击与 `Esc` 行为 |
|---|---|---|---|
| L1 轻回执与常规浏览 | `AlertModal`（`severity: 'info' \| 'success'` 且未显式设 `dismissible: false`）、`Dialog`（`dismissible: true` 且无未保存更改）、`Drawer`（无未保存更改） | `.dkf-overlay-backdrop` 清透柔暗幕布（保留背景色彩）；`AlertModal success` 叠加 `--dkf-glow-success` 柔光 | 点击外部空白与按 `Esc` 均顺滑软关闭；退场首帧立即 `pointer-events: none` |
| L2 草稿守护与必读提醒 | `Dialog`（`dismissible: false` 或 `unsavedChanges: true`）、`AlertModal`（显式 `dismissible: false` 或 `severity: 'warning'`）、`Drawer`（`unsavedChanges: true`） | 居中阻断弹窗采用 `.dkf-alert-backdrop` 聚焦幕布（草稿 `Dialog` 保留清透幕布）；抽屉保持清透幕布 | 拦截外部点击与 `Esc` 且拒绝静默假死：居中窗触发顶部轴心钟摆摇晃（`data-swing-parity="odd \| even"`），抽屉触发对应方位轴向阻尼微震（`data-nudge-parity="odd \| even"`）；脏表单显式点击右上角关闭按钮触发放弃草稿确认或受控退出回调而不死锁 |
| L3 不可逆决断与安全拦截 | `AlertDialog`（`useConfirmQueue` / `confirm`）、`AlertModal`（`severity: 'danger'`） | `.dkf-alert-backdrop` 去饱和聚焦幕布（`--dkf-z-alert` 压在 `--dkf-z-modal` 与 `--dkf-z-popover` 之上） | `AlertDialog` 初始焦点锁定安全「取消」键，点空白触发钟摆摇晃、按 `Esc` 安全归结取消；`AlertModal danger` 点空白与按 `Esc` 均触发钟摆摇晃 |

**跨浮层基础契约**：
- 退场首帧释放指针与全系快收：所有浮层、抽屉、通知叠卡与遮罩在 `[data-ending-style]` 立即施加 `pointer-events: none` 并统一走非对称快收曲线（`--dkf-ease-in-fast`），不吞掉背后点击也不拖泥带水；开启减弱动效时剥离空间位移与摇晃弹跳，同时保活功能性加载旋转与进度指示。
- 退场载荷冻结与完整离场闭环：关闭瞬间立即结算队列 Promise 或释放可执行回调，同时在 `AlertModal`、`AlertDialog`、`BlockingAlertShell`、登录 `Dialog`、`SettingsCenterModal`、`Lightbox` 与 `TagInput` 中冻结当前标题、正文、语义色、`dismissible` 底层根节点类型、搜索态布局及拖拽/缩放变换，所有状态复位与队列推进统一延后至 `onOpenChangeComplete(false)` 执行，且半途新弹窗可即时打断接管。
- 嵌套栈顶优先：打开于 `Dialog` 内部的 `Select`、`Combobox`、`TagInput`、`Popover` 均经 Portal 挂载，按 `Esc` 仅关闭最顶层浮层且焦点逐层归还。
- 输入法与软键盘保护：所有输入控件监听 `Enter / Esc / 快捷键` 均检查 `!isComposing`、`keyCode !== 229` 与 `16ms` 组词尾窗；模态壳层与底部抽屉统一响应 `--dkf-vkb-inset` 软键盘避让。

## 组件族、空间编排与外壳有效态索引

| 能力域 | 现行微交互有效态 | 源码与样式锚点 | 靶位（testId） | 回归测试 |
|---|---|---|---|---|
| 动作、蓄力与微庆典 | `Button` 恒定圆角 + 非对称快沉柔回 + `useSpinDelay` 防频闪保宽光学微模糊加载 + `warning/danger` 五角标悬浮；`HoldButton` 慢蓄快退免弹窗确认（支持指针与 `Space/Enter`）；`CopyButton` 原位微模糊保宽切换；`fireConfetti` 减弱动效静默 | `primitives/actions/*`、`motion/async-timing.ts`、`base-tokens-and-core.css` | `dev-hub-ripple-segmented`、`playground-hold-btn`、`playground-fast-spin-btn`、`playground-optimistic-like-btn` | `design-system.test.tsx`、`choreography-and-physics.test.tsx`、`dev-components.spec.ts` |
| 输入与验证 | 底部 `2px` 中心展开条；非法提交 `useValidationShake` 奇偶摇头；`Field` 错误经 `CollapsibleRegion` 平滑撑高；`NumberField` 单击、键盘与长按连发撞极值边界微震；`TagInput` 新标签入场轻弹与 Portal 候选；`RichCommentBox` 切预览锁定编辑区高度实现 `0px` CLS | `primitives/forms/*`、`arsenal-inputs-selection.css` | `dev-hub-trigger-shake`、`dialog-nested-tag-input` | `design-system.test.tsx`、`choreography-and-physics.test.tsx`、`dev-components.spec.ts` |
| 选择与滑条 | `Checkbox` 两拍内填描边 + `CheckCard` 内嵌选中环；`Slider` / `CapsuleSlider` 支持 RTL 镜像、越界纯 `transform` 双曲橡皮筋伸展、双极 `origin` 指针微磁吸（不阻挡键盘）、中键/双击/长按平滑滑回复位，且常规模式 `pointermove` 零 `setState` 重渲染 | `primitives/selection/*`、`arsenal-inputs-selection.css` | `playground-checkbox-parent`、`playground-slider-buffered`、`playground-slider-bipolar`、`playground-capsule-slider` | `design-system.test.tsx`、`choreography-and-physics.test.tsx`、`dev-components.spec.ts` |
| 导航与分页 | `TabBar` / `SortControl` / `ToggleButton` 粗体选中等宽占位（`0px` 挤跳）；`TabBar` 双端点非对称拉伸 + 窄屏自动居中、边缘渐隐与 `dir="rtl"` 方向键镜像；`Segmented` `280ms` 双层 `clip-path` 反白同步 + 激活项按压微缩；`Pagination` 实测滑块与方向滚轮；`ScrollArea` Flex 传导 | `primitives/navigation/*`、`arsenal-nav-overlays-display.css` | `dev-hub-dir-toggle`、`playground-card-layout-switch` | `design-system.test.tsx`、`dev-components.spec.ts` |
| 浮层、菜单与抽屉 | 三阶风险幕布、凝聚式 `<= 260ms` 阻断窗入场与脏表单双路径退出（点空白/`Esc` 摇晃微震，点 `×` 唤起放弃草稿确认不死锁）；全系浮层（含 `Drawer` 与 `Toast`）退场首帧 `pointer-events: none` + `--dkf-ease-in-fast` 快收；`ContextMenu` 主菜单与 Portal 子菜单统一 `0ms` 瞬发；`HoverCard` 按 `Document` 隔离 `420ms` 冷却窗且退场期锁定 `data-instant` | `primitives/overlays/*`、`base-tokens-and-core.css`、`arsenal-nav-overlays-display.css` | `dev-hub-alert-info`、`dev-hub-alert-success`、`dev-hub-alert-warning`、`dev-hub-alert-mandatory`、`dev-hub-confirm-btn`、`open-demo-dialog-btn`、`dialog-unsaved-switch`、`open-bottom-drawer-btn`、`bottom-drawer-unsaved-switch`、`open-long-dropdown-btn`、`playground-context-stage`、`hover-card-trigger`、`hover-card-trigger-2` | `design-system.test.tsx`、`choreography-and-physics.test.tsx`、`app-shell.test.tsx`、`community-stage.spec.ts`、`dev-components.spec.ts` |
| 反馈、骨架与状态舞台 | `ToastStack` 五语义着色光晕、3 层微缩叠卡、悬停/聚焦冻结倒计时与快收退场；`ProgressBar` / `ProgressRing` 双波与定值联动（减动效保活柔和呼吸）；`SkeletonThumbCard` 三态视图 `1:1` 像素对齐真实 `ThumbCard`；`StatusStage` 7 码统一 + 16 步弹性 `ShadingIcon` | `primitives/feedback/*`、`base-tokens-and-core.css`、`arsenal-nav-overlays-display.css` | `toast-stack-region`、`burst-toasts-btn`、`playground-progress-ring-main`、`playground-progress-bar-main`、`playground-skeleton-card`、`playground-skeleton-compare-card`、`dev-hub-status-preview` | `design-system.test.tsx`、`dev-components.spec.ts` |
| 多体裁展示、图标与媒体 | `ThumbCard` 支持视频/插画集/专栏/音频四体裁插槽、`@container` 容器查询自适应与 `<article>` 主动作热区铺满（零嵌套 `role="button"`）；`AnimatedStateIcon` 初次挂载 `0ms` 静默直出、同位经 `MorphSwap` 微模糊过渡与正逆非对称极性；`Lightbox` 纯 `transform` 焦点缩放与 `1x` 纵向拖拽渐透关窗；`MediaImage` 固有比例与剧透遮罩 | `primitives/display/*`、`arsenal-nav-overlays-display.css` | `playground-thumb-card-1`、`playground-editable-tag`、`playground-spoiler-dark`、`open-lightbox-btn`、`playground-media-spoiler` | `design-system.test.tsx`、`community-stage.spec.ts`、`dev-components.spec.ts` |
| 空间编排与局部封面氛围 | `MorphSwap` 同位微模糊融合；`FluidCollection` / `FluidItem` / `runFluidTransition` 驱动排序、三态布局与增删连续位移（单屏上限 `24` 项）；`CollapsibleRegion` `0fr ↔ 1fr` 呼吸折叠并加 `inert`；`SharedStageElement` 同名唯一守卫与 `popstate` 瞬切旁路；`CoverAtmosphereScope` OKLCH 钳制局部氛围且不染脏全局纯白画布；`useOptimisticToggle` `0ms` 乐观回滚 | `primitives/choreography/*`、`primitives/display/CoverAtmosphereScope.tsx`、`motion/async-timing.ts` | `playground-fluid-grid`、`playground-morph-swap`、`playground-collapsible-region`、`playground-cover-atmosphere-scope`、`home-featured-spotlight`、`home-clear-watch-later-hold` | `choreography-and-physics.test.tsx`、`community-stage.spec.ts`、`dev-components.spec.ts` |
| 应用外壳、字族与跨宿主 | 悬浮通透顶栏（`320px–375px` 纯 CSS 紧凑防截断 + `ViewportPort` 窗口控件与安全区避让）与桌面/移动胶囊 Dock；`TopRouteProgressBar` 接入 `useSpinDelay`；`/` 与 `Ctrl+K / ⌘K` 搜索聚焦光晕脉冲；`?` 直达快捷键面板；`<meta name="theme-color">` 与五语种 `:lang()` 字族实时联动 | `packages/app-shell/src/*`、`app-shell.css` | `shell-topbar`、`shell-search-input`、`theme-toggle-btn`、`shell-desktop-dock`、`shell-alert-modal`、`shell-confirm-dialog`、`dev-hub-locale-matrix`、`dev-hub-theme-color`、`dev-hub-chrome-metrics` | `app-shell.test.tsx`、`community-stage.spec.ts`、`dev-components.spec.ts` |

## 变更同刀收敛与多帧自审规程

1. **改前查表**：改动任一组件、空间编排容器、CSS 令牌或外壳交互前，先检索本表与 `composition-and-choreography.md` 确认受影响的兄弟原语、`/dev` 与 `/dev/components` 演示入口及回归测试。
2. **同刀闭环**：源码、样式令牌、本台账、`optical-and-motion-system.md`、`composition-and-choreography.md`、演示文案及单测/静态守卫/E2E 断言在同一变更内同步刷新，不留半截过期断言。
3. **双引擎与双帧核验**：在 Linux 环境通过 `pnpm run verify` 与 Chromium / WebKit `pnpm run test:e2e`，并对涉及光学或动态过渡的场景同时抽查**入场稳态**与**退场中间帧（`[data-ending-style]`）**实拍截图，确认零色雾、零裁切、零退场吞点击、零模板回弹或变换回跳后再交付。
