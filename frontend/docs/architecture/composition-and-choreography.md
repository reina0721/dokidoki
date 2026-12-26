# 页面装配、空间编排与多体裁组合

[← 上一篇：光学亚克力与动效系统](optical-and-motion-system.md) · [前端文档](../README.md) · [下一篇：交互细节与联动不变量 →](interaction-details-and-invariants.md)

`packages/design-system` 与 `packages/app-shell` 在底层原子控件与上层业务域（`packages/domains/*`）之间提供统一的多剧种空间编排、复合插槽组合、子热区焦点礼让、三级表面纵深、五语种微排版张力与异步防频闪协议，使业务页面通过声明式装配就能获得富有呼吸感的动态连续性与清晰的无障碍层次。

## 声明式空间与多剧种状态编排

单控件的按压反馈无法替代页面级状态流转时的空间连续感。跨元素、跨状态与跨路由的视图演进按交互语义通过声明式原语分工承载（随着新场景浮现，独立的新编排维度可按平级原语自然生长）：

| 编排场景 | 承载原语与机制 | 物理节奏与合成器边界 |
|---|---|---|
| 同位离散状态更替 | `MorphSwap`（光学微模糊原位形变） | 承载按钮常态文案与加载旋转器、复制图标与回执文案双态、矢量状态图标（`AnimatedStateIcon`）及通知状态流转；初次挂载 `0ms` 静态直出，状态切换采用 `150ms ~ 190ms` 透明度、微缩放（`0.94 → 1`）与瞬态微模糊（`blur(1.5px) → none`）柔和桥接，稳态零 `filter` 残留。 |
| 舞台提示与流式视线阶梯 | `BlockingAlertShell`（`AlertModal` / `AlertDialog`）及卡片流阶梯入场 | 顺应阅读视线节拍展开：外框展开同时上半信纸区（`-14px → 0`）与下半操作底托（`+14px → 0`）反向舒展归位，圆形语义图标率先弹入（`0ms`）→ 标题自右侧轻快滑入（`70ms`）→ 正文与右下主操作按钮右侧滑入、左下辅助区左侧对称滑入（`140ms`），配合 `--dkf-ease-out-max` 首帧即刻响应；关窗时剥离入场延迟，直走 `--dkf-ease-in-fast` 利落快收。 |
| 锚定浮层揭开与数字翻牌 | 卷轴揭开下拉/气泡层 + `RollingNumber` 滚轮翻牌原语 | 下拉菜单、选择器与气泡浮窗顺沿 `data-side` 锚点做非对称卷轴揭开式舒展与条目顺滑落位（亚克力外壳保持静态圆角）；互动计数、`Pagination` 页码、`SectionHeader` 计数角标与时间码通过 `RollingNumber` 结合 `tabular-nums` 等宽锚定与纵向滚轮翻牌（Odometer）传达增减脉搏。 |
| 集合排序、视图切换与增删 | `FluidCollection` / `FluidItem` / `runFluidTransition`（React 19.3 `<ViewTransition>` + `startTransition` + `addTransitionType`） | 承载作品流排序切换、`grid / list / tile` 三态布局变换、稍后再看移除与标签增删；每个列表项紧贴真实 DOM 节点声明具键 `<ViewTransition default="none">`，默认单屏上限 `24` 项（超限自动平滑降级以保护帧率），避免后台静默刷新误触发位移。 |
| 内禀高度动态呼吸 | `CollapsibleRegion`（零回流抖动高度伸缩） | 承载 `<Field>` 校验错误文案显现、顶部激活过滤横幅插入与可收起面板；基于 `grid-template-rows: 0fr ↔ 1fr` 与透明度同步展开收拢，折叠态自动冻结离场文案并施加 `inert` 隔离键盘焦点。 |
| 跨路由钻取与封面衔接 | `SharedStageElement`（运行期唯一名守卫 + 后退手势旁路） | 列表卡片封面与详情主舞台通过具名 `<ViewTransition share="morph" default="none">` 衔接；运行期计数表确保全文档同一时刻同名实例唯一，并在 `DesignSystemRuntimeConfig.shouldBypassViewTransition`（由 `NavigationPort` 桥接 `popstate` 历史回退或边缘侧滑返回）触发时自动瞬切旁路，避免手势完成后重演二次过渡。 |
| 时间维度异步交接与开幕帷幕 | `AsyncStage`、`useAsyncStageState` 与按需 `StageBootVeil` | 将 `useSpinDelay`（`120ms` 快请求静默 + `260ms` 骨架保底驻留）、同相 `1:1` 骨架与真实内容落定时的第 0 帧光学显影衔接为声明式状态机：冷加载落定时在 `grid-area: 1 / 1` 重叠 `155ms` `--dkf-ease-in-fast` 骨架消隐（`pointer-events: none`）与 `240ms` `--dkf-ease-out-max` 内容显影（`optical \| stagger \| none`）；已有数据刷新（`hasData: true`）保持在屏卡片可读并仅叠放顶部细条，数据到达后直接交由 `FluidCollection` 或 `MorphSwap` 演进；重型纯客户端冷启动舞台按需挂载无框清透 `StageBootVeil` 光学揭幕。 |
| 非对称施力、触底收影与蓄力 | 非对称按压时序、触底收影与 `HoldButton` | 常规控件按下 `95ms` 快沉贴手（实心按钮同步收拢底影实现触底反馈）、松手 `240ms` 柔韧回弹；中高频防手滑动作（如清空稍后再看队列、重置画布）支持免弹窗按住蓄力确认（兼容指针与键盘 `Space / Enter` 长按，默认 `850ms` 柔光推进充能，中途松手 `160ms` 快退归零）。 |

## 三级表面纵深、微排版张力与容器查询自治

1. **三级表面海拔纵深**：同一视线纵深保持在三层表面以内——**L0 纯净主画布**（浅色 `#ffffff` / 深色 `#141416`，信息流作品卡静息态零底框直接融于纯白画布呼吸）→ **L1 轻分区或悬浮表面**（`--dkf-surface-subtle` 页头/空状态块、悬停浮起的柔白卡片或 `.dkf-acrylic` 浮岛）→ **L2 内凹控件槽**（`--dkf-inset-bg` 输入槽、开关轨、分段槽与标签胶囊）。L1 区块内部不再层层套嵌带独立背景与阴影的 L1 子卡片，依靠留白疏密比例（小标题距下方所属内容的间距明显紧密于距上方相邻区块的间距）塑造清爽通透的呼吸感。
2. **主次版式节奏与分区标题精神气**：发现流与专题页通过主推焦点位与常规网格的尺度反差建立视觉中心，并在各响应式断点下保持栅格几何边界严整闭合；分区小标题（`SectionHeader`）以**主题色矢量图标 + 主题色粗体标题 + 柔和胶囊计数/状态角标**提亮区块节奏，核心主舞台标题则融入克制的**微斜切字姿与镂空描边副标（`watermark`）**立住精神气（单屏核心主分区点睛，不在每个常规次级列表头机械重复）。
3. **组件级 `@container` 容器查询自治**：跨场景复用的内容卡片、评论区与筛选工具条基于父容器内联宽度（`container-type: inline-size` 与 `@container`）自适应横竖排布与元数据密度，使同一组件挂载于主舞台宽格、详情页右侧窄栏或 `Drawer` 抽屉内均自然舒展合身。

## 复合插槽多体裁卡片、主热区铺满与焦点礼让

社区内容涵盖视频、多图插画集、专栏长文与音频合成器工程等多类媒介，`ThumbCard` 通过复合插槽与细腻的焦点礼让兼顾丰富体裁与清晰交互：

- **复合插槽与多体裁扩展**：`ThumbCard` 支持 `video`（时长与断点续播条 `resumeProgress`）、`illustration`（图集页数 `pageCount`）、`article`（阅读耗时 `readTimeText`）与 `audio`（无损规格与时长 `audioSpecText`）四类媒介体裁，由封面舞台、角标槽、右上快捷动作、正文摘要、标签组与底部创作者/互动指标按需拼装，无需在单一组件上堆砌繁琐的互斥布尔分支。
- **主动作热区铺满（Stretched Primary Action）与无障碍平级结构**：外层采用语义 `<article>` 容器（不在含子按钮的卡片外层挂 `role="button"` 或外层 `<button>`，避免屏幕阅读器压平内部控件或引发键盘双重抢焦）；主标题内的链接或按钮触发器（统一挂载 `data-dkf-ripple-passthrough="true"` 将整卡水波纹委托给外层 `<article>` 的 `overlay` 波纹层）通过 `::after` 伪元素铺满整卡点击热区，多行省略裁切收敛在内部 `.dkf-thumb-card__title-clamp` 节点（`z-index: 4`）以防裁切伪元素热区并保持文字锐利高于 `z-index: 3` 水波纹；右上角收藏按钮、创作者胶囊入口（`ThumbCardCreatorAction`）与更多菜单作为平级兄弟节点抬高局部 `z-index`（`>= 4`），各自拥有独立局部波纹并支持键盘 `Tab` 漫游。
- **融白轻浮与创作者子区域焦点礼让（Focus Deference）**：作品卡在静息态零边框融于纯白画布；细指针悬停整卡时轻盈上浮 `-6px`，浮现柔白底面、银灰空气柔影（`--dkf-shadow-card-hover`）并将主标题点亮为主题色（`--dkf-accent-text`）；当指针进一步移入卡片内的创作者头像/昵称等独立子交互区域时，主标题自动礼让退回常规墨水色，让用户一眼看清“此时点击将访问创作者而非打开主作品”。
- **专栏与圈内讨论卡片（`EditorialPostCard`）的双子热区礼让与富文档编排**：面向不强绑 `16:9` 封面的技术推导、考据长文与圈内快帖，`EditorialPostCard` 复用同一语义 `<article>` + 主标题 `::after` 整卡热区架构，并对所属圈子跳转胶囊、主创/联合主创署名胶囊及右上收藏按钮同时启用多子热区焦点礼让；顶栏 `视听 ⇄ 社区` 双舞台分段器在不膨胀五图标悬浮 Dock 的前提下统领视听流与社区专栏/圈子广场，配合 20 秒圈内快帖抽屉经 `ResilientStoragePort` 一键无损升舱至全屏双模（结构化块 ⇄ Extended GFM Markdown）写作台。

## 五语种字族路由、社区温度与局部钳制封面氛围

1. **按 `:lang()` 路由中日韩地区正统字族与居中标点**：根文档或局部预览容器根据 `:lang(zh-Hans)`、`:lang(zh-Hant)`、`:lang(ja)`、`:lang(ko)` 与 `:lang(en)` 自动匹配对应地区首选无衬线字族栈，消除日文、繁中与韩文汉字退化为简中异体字形的违和感；中日文省略号统一采用垂直居中的 `⋯⋯`，正文开启 `text-autospace: normal` 中西文微间距，标题开启 `text-wrap: balance`，多行说明开启 `text-wrap: pretty`；输入框配有柔和渐变的主题色呼吸光标，配合主题色文本选区（`::selection`）、颜文字选择器（`EmojiKaomojiPicker`）以及角落半透装饰大图标（`ShadingIcon` 16 步弹性旋转），把鲜活亲切的二次元社区温度融入日常读写细节。
2. **局部钳制封面氛围作用域（`CoverAtmosphereScope` + `deriveClampedCoverAtmosphere`）**：从作品封面或创作者头图提取代表色时，在 `OKLCH` 空间钳制明度（浅色 `L ∈ [0.58, 0.76]` / 深色 `L ∈ [0.62, 0.78]`）与彩度（`C ∈ [0.06, 0.16]`，低彩度灰图 `C < 0.025` 自动回退当前主题主色），仅在局部容器写入 `--dkf-local-*` 变量烘托局部空气柔光与进度强调，保持根级 `--dkf-bg` 纯白画布清澈无染。

## 异步交接、同相多体裁骨架、意图预热与边缘韧性

1. **快请求防频闪与真实路由流光条**：`Button onAsyncClick`、`AsyncStage` 与常驻于 `AppShellProvider` 内的 `TopRouteProgressBar`（在 `apps/web/src/routes/__root.tsx` 接入 TanStack Router 实时路由 `isLoading / pending` 状态）均在 `120ms` 瞬时感知阈值内静默直出，超过阈值进入加载态后至少驻留 `260ms` 再平滑收起。
2. **同相多体裁 `1:1` 骨架家族与 SWR 保活分流**：
   - 全部骨架块采用纯中性灰（`--dkf-shimmer-base` → `--dkf-shimmer-peak`）与 GPU 合成器 `transform: translate3d` 扫光（`dkf-shimmer-sweep`），挂载前基于单调时钟写入 `--dkf-skeleton-phase-delay` 使同一视口内多张骨架卡片共享统一扫光相位；
   - 除三态 `SkeletonThumbCard`（`grid | list | tile`）外，配套主推焦点舞台（`SkeletonSpotlightStage`）、作品详情/视频剧场（`SkeletonMediaTheaterStage`）、创作者空间头图（`SkeletonCreatorHero`）、嵌套评论流（`SkeletonCommentThread`）与表单设置面板（`SkeletonFormPanel`）六大社区真实版式骨架；
   - `AsyncStage` 严格分离冷加载（展示骨架并走 `grid-area: 1 / 1` 第 0 帧光学交接）与 SWR 保活刷新（已有数据下保持在屏卡片可读并叠放顶部细条，不回退骨架）。
3. **媒体渐进显影、意图预热与无限流非破坏续载**：
   - `MediaImage` 通过有界解码缓存与 `useIsomorphicLayoutEffect` 对已缓存图片实现 `0ms` 直出（`data-reveal="instant"`，杜绝水合或切页闪白重淡入）；未缓存大图在圆角容器内呈现受限局部主色柔光（`placeholderColor` → OKLCH 钳制 `--dkf-media-placeholder-bg`）与模糊缩略占位（`placeholderSrc`），并经异步 `decode()` 解码完成后触发显影；
   - `createLazyPreloadable`、`useIntentPreload`（悬停/聚焦/触摸起手静默预热，已接入外壳设置入口与重模块靶场）与 `useViewportPreload`（自动尊重 `navigator.connection.saveData`）在打开动作前提前预热按需分包，失败时自动清缓存支持重试；
   - `useInfiniteScrollSentinel` 与 `InfiniteFeedFooter` 为无限流提供前瞻续载轻骨架、失败时保留上方已载内容的原位重试条以及到底部时的星尘社区收尾提示。
4. **五语义空态、两级异常隔离、版本漂移续接与外壳韧性**：
   - `EmptyState` 覆盖 `empty | search（含一键清空筛选 onClearFilters） | auth | restricted | unavailable` 五类语义；
   - `SectionErrorBoundary` 隔离局部组件渲染异常与分包漂移而不破坏外层导航，`apps/web/src/routes/__root.tsx` 的 `RootErrorBoundary` 在路由级异常时仍完整保活 `CommunityAppShell` 顶栏与悬浮 Dock；`NavigationPort` 捕获 `ChunkLoadError` 与 `vite:preloadError`，执行在线门控与 `30s` 防死循环单次静默重载续接；
   - 外壳顶栏下方以 `CollapsibleRegion` 承载非阻断式离线/重连/版本更新提示条（`shell-connectivity-banner`），顶栏内置跨路由常驻的后台任务进度胶囊与 `Popover` 面板（`shell-bg-tasks-trigger` / `shell-bg-tasks-popover`），承接上传与长耗时任务跟踪；
   - 高频表态（`useOptimisticToggle`）保持 `0ms` 乐观更新与温和回滚，脏表单 `Dialog / Drawer` 保持双路径安全退出。

## 双轨减弱动效、高频指针性能与跨宿主顶栏预留

- **双轨 `reduced-motion` 语义降级**：命中 `:root[data-reduced-motion='true']` 或 `@media (prefers-reduced-motion: reduce)` 时，收起空间位移、弹簧过冲、钟摆摇晃、圆切扩散、阶梯延迟与礼花粒子，同时保留 `120ms` 原地透明度/色彩确认，并**完整保活功能性加载旋转器、温和呼吸的不定态进度条与同相骨架屏（`dkf-reduced-pulse`）及通知倒计时条**，避免通配符 `0.01ms` 单次冻结把正在加载的进度条或骨架卡成静止色块。
- **高频指针路径零重渲染风暴**：开关圆球、分段滑块、模态标题栏与滑轨在跟手拖拽热路径中直接以指针捕获与几何偏移驱动位置；`Slider` 常规悬停模式仅经 `pointerenter / pointerleave` 控制提示显隐，游标跟随气泡（`tooltip="cursor"`）直接用 `ref` 更新横坐标、仅在量化步进值真正变化时才更新气泡文本。
- **跨宿主视口几何预留**：`CommunityAppShell` 读取 `ViewportPort.getWindowChromeMetrics()` 并仅在局部 `.dkf-shell` 容器写入 `--dkf-window-titlebar-inset` 与左右窗口控件避让变量（叠加 `env(safe-area-inset-top)`），使 Web、桌面无边框窗口与移动端共享同一套顶栏布局且保持根文档属性干净。
