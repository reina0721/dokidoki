# 页面装配、空间编排与多体裁组合

[← 上一篇：光学亚克力与动效系统](optical-and-motion-system.md) · [前端文档](../README.md) · [下一篇：交互细节与联动不变量 →](interaction-details-and-invariants.md)

`packages/design-system` 与 `packages/app-shell` 在原子控件与业务域（`packages/domains/*`）之间提供统一的空间连续性编排、复合插槽组合、三级表面海拔约束、五语种字族路由与异步感知延迟协议，使下游业务页面通过声明式装配即可获得自洽的动态连续性与无障碍结构，无需在各业务域重复手写零散过渡样式。

## 声明式空间与状态编排

单控件内部的按压与水波纹无法消除页面级状态更替时的机械瞬切。跨元素、跨状态与跨路由的视图变化统一通过以下声明式原语承载（后续演进若出现新的独立编排问题，按平级模块自然扩展）：

| 编排场景 | 承载原语 | 物理与合成器边界 |
|---|---|---|
| 同位离散状态更替 | `MorphSwap`（光学微模糊原位形变） | 承载按钮常态文案与加载旋转器、复制图标与文案双态、矢量状态图标（`AnimatedStateIcon`）及状态徽章切换；初次挂载 `0ms` 静止直出，状态切换采用 `150ms ~ 190ms` 透明度、微幅缩放（`0.94 → 1`）与瞬态微模糊（`blur(1.5px) → none`）桥接交界帧，稳态零 `filter` 残留。 |
| 集合排序、视图切换与增删 | `FluidCollection` / `FluidItem` / `runFluidTransition`（React 19.3 `<ViewTransition>` + `startTransition` + `addTransitionType`） | 承载作品流排序切换、`grid / list / tile` 三态布局变换、稍后再看移除与条目增删；每个列表项紧贴真实 DOM 节点声明具键 `<ViewTransition default="none">`，默认单屏上限 `24` 项（超限自动降级避免大列表截图掉帧），避免后台静默刷新误触发过渡。 |
| 内禀高度动态伸缩 | `CollapsibleRegion`（零回流抖动高度呼吸） | 承载 `<Field>` 校验错误文案显现、顶部激活过滤横幅插入与可收起提示块；基于 `grid-template-rows: 0fr ↔ 1fr` 与透明度同步展开收拢，折叠态自动冻结最后一帧文案并施加 `inert` 隔离键盘焦点。 |
| 跨路由钻取与封面衔接 | `SharedStageElement`（运行期唯一名守卫 + 后退手势旁路） | 列表卡片封面与详情主舞台通过具名 `<ViewTransition share="morph" default="none">` 衔接；运行期计数表确保全文档同一时刻同名实例唯一，并在 `DesignSystemRuntimeConfig.shouldBypassViewTransition`（由 `NavigationPort` 桥接 `popstate` 历史回退或边缘侧滑返回）触发时自动瞬切旁路，消除二次过渡重影。 |
| 非对称施力与按住蓄力 | 非对称按下/松开时序与 `HoldButton` | 常规控件按下阶段以 `95ms` 快速贴合指尖下沉，松手阶段以 `240ms` 柔韧回位；中高频防误触动作（如清空稍后再看队列、重置画布）支持免弹窗按住蓄力确认（支持指针与键盘 `Space / Enter` 长按，默认 `850ms` 慢速柔光推进充能，中途松手 `160ms` 快速归零）。 |

## 三级表面海拔、容器查询与版式节奏

1. **三级表面海拔上限**：同一视线纵深最多允许三层表面——**L0 纯净主画布**（浅色 `#ffffff` / 深色 `#141416`，信息流卡片静息态零底框直接呼吸于画布之上）→ **L1 轻分区或悬浮表面**（`--dkf-surface-subtle` 页头/空状态块、悬停浮起的白底卡片或 `.dkf-acrylic` 浮岛）→ **L2 内凹控件槽**（`--dkf-inset-bg` 输入槽、分段轨与标签胶囊）。禁止在 L1 区块内部继续层层套嵌带独立背景与投影的 L1 子卡片；同层信息分组依靠留白间距比例（小标题与下方内容间距紧密于与上方区块间距）和字重对比界定。
2. **主次编辑栅格与装饰水印节制**：发现流与专题页支持主推焦点位与常规网格的尺度对比，并在各响应式列数下保持几何边界闭合；正式业务视图严格节制大写装饰水印（`SectionHeader watermark` 单屏仅用于核心主分区点睛，不在每个常规列表头重复铺排）。
3. **组件级 `@container` 容器查询自治**：可跨场景复用的内容卡片、评论区与筛选工具条基于父容器内联宽度（`container-type: inline-size` 与 `@container`）自适应横竖排布与元数据密度，确保同一组件挂载于主舞台、详情页右侧窄栏或 `Drawer` 抽屉内均不挤压破版；设计系统之外避免散落内联魔法字号与间距样式。

## 复合插槽多体裁卡片与主动作热区铺满

社区内容涵盖视频、多图插画集、专栏长文与音频合成器工程等多类媒介，内容卡片遵循两条组合契约：

- **复合插槽与多体裁扩展**：`ThumbCard` 支持 `video`（时长与断点续播条 `resumeProgress`）、`illustration`（图集页数 `pageCount`）、`article`（阅读耗时 `readTimeText`）与 `audio`（无损规格与时长 `audioSpecText`）四类媒介体裁，通过封面舞台、角标槽、右上快捷动作、正文摘要、标签组与底部交互指标组合装配，不在单一卡片上堆砌互斥布尔开关。
- **主动作热区铺满（Stretched Primary Action）**：外层保持纯净 `<article>` 语义容器（**禁止在包含内部操作按钮的卡片外层挂载 `role="button"` 或外层 `<button>`**）；主标题内的触发按钮（挂载 `data-dkf-ripple-passthrough="true"` 将整卡水波纹交还外层媒体覆盖层）通过 `::after` 伪元素铺满整卡点击热区，标题省略裁切收敛在内部 `.dkf-thumb-card__title-clamp` 节点以防裁死热区；右上角收藏按钮、作者触发器与更多菜单作为平级兄弟按钮提升局部 `z-index`（`>= 4`），保障屏幕阅读器与键盘 `Tab` 顺序清晰无冲突。

## 五语种地区字族路由、微排版与局部钳制封面氛围

1. **按 `:lang()` 分流中日韩地区首选字族**：根文档或局部预览容器根据 `:lang(zh-Hans)`、`:lang(zh-Hant)`、`:lang(ja)`、`:lang(ko)` 与 `:lang(en)` 自动匹配对应地区首选无衬线字族栈，避免全站共用简体中文优先字体栈导致日文、繁中与韩文汉字渲染为异体字形；正文开启 `text-autospace: normal` 中西文微间距，标题开启 `text-wrap: balance`，多行说明开启 `text-wrap: pretty` 防止单字孤行；`<head>` 随明暗主题动态同步 `<meta name="theme-color">`。
2. **局部钳制封面氛围作用域（`CoverAtmosphereScope` + `deriveClampedCoverAtmosphere`）**：从作品封面或创作者头图提取代表色时，在 `OKLCH` 空间强制钳制明度（浅色 `L ∈ [0.58, 0.76]` / 深色 `L ∈ [0.62, 0.78]`）与彩度（`C ∈ [0.06, 0.16]`，低彩度灰图 `C < 0.025` 自动回退当前主题主色），仅在局部容器写入 `--dkf-local-*` 变量驱动柔和环境光晕与局部强调，绝不写回 `:root` 污染全局 `--dkf-bg` 纯白画布。

## 异步感知延迟、`1:1` 骨架守恒与乐观回滚

1. **快请求防频闪窗口（`useSpinDelay`）**：`Button onAsyncClick` 与 `TopRouteProgressBar` 在 `120ms` 瞬时感知阈值内完成时静默直出结果，不闪现单帧旋转器或进度条；一旦超过阈值进入可见加载态，至少驻留 `260ms` 再平滑收起。
2. **三态骨架 `1:1` 盒模型守恒**：`SkeletonThumbCard` 在 `grid`、`list` 与 `tile` 三种视图模式下与真实 `ThumbCard` 精确对齐容器内边距、封面宽度比例及标题与元数据行高总和，确保数据水合替换瞬间 `0px` 纵向与横向跳动。
3. **高频表态 `0ms` 乐观更新（`useOptimisticToggle`）与脏表单双路径退出**：点赞、收藏、关注与稍后再看在点击当帧即刻乐观更新并合并快速连点，后台请求失败时平缓回滚并弹出带“重试”动作的非阻断 `Toast`；开启 `unsavedChanges` 的 `Dialog` 与 `Drawer` 在误触外部遮罩或按 `Esc` 时触发钟摆/轴向微震防误关，而在用户显式点击右上角关闭按钮时通过 `DesignSystemRuntimeConfig.confirmDiscardChanges`（或内置 `AlertDialog` 兜底）唤起放弃未保存草稿确认，确保用户始终拥有明确退出路径。

## 双轨减弱动效、高频事件性能与跨宿主顶栏预留

- **双轨 `reduced-motion` 语义降级**：命中 `:root[data-reduced-motion='true']` 或 `@media (prefers-reduced-motion: reduce)` 时，剥离空间位移、弹簧过冲、钟摆摇晃、圆切扩散、级联延迟与礼花粒子，同时保留 `120ms` 原地透明度/色彩确认，并**完整保活功能性加载旋转器、温和呼吸的不定态进度条（`dkf-reduced-pulse`）与通知倒计时条**（禁止使用全局 `0.01ms` 单次迭代一刀切冻死在途状态指示）。
- **高频指针路径零重渲染风暴**：`Slider` 常规模式仅经 `pointerenter / pointerleave` 控制提示显隐，保持零 `pointermove` 重渲染；游标跟随气泡（`tooltip="cursor"`）直接用 `ref` 更新横坐标，仅在步进量化值真正变化时更新气泡文本。
- **跨宿主视口几何预留**：`CommunityAppShell` 读取 `ViewportPort.getWindowChromeMetrics()` 并仅在局部 `.dkf-shell` 容器写入 `--dkf-window-titlebar-inset` 与左右窗口控件避让变量（叠加 `env(safe-area-inset-top)`），使 Web、桌面无边框窗口与移动端共享同一套顶栏布局且不污染根文档行内样式。
