# 光学亚克力与动效系统

[← 上一篇：跨端架构与选型边界](overview-and-cross-platform.md) · [前端文档](../README.md) · [下一篇：契约、实时池与模块隔离 →](domain-isolation-and-contracts.md)

`packages/design-system` 承载社区客户端全部色彩令牌、无框光学亚克力、水波纹、昼夜视图过渡、自定义拾色器与交互组件原语。`app-shell`、`domains/*` 与 `apps/*` 统一消费设计系统导出的受管组件与 `--dkf-*` 语义令牌，静态守卫禁止在设计系统外散落裸色值或裸写原生 `<button>` / `<input>` / `<select>` / `<textarea>`。

## 净白画布与鲜活高明度色阶

1. **纯净画布与零色雾秩序**：浅色主画布 `--dkf-bg` 固定为纯净白 `#ffffff`（占视口 90% 以上面积），内凹输入槽与分段底轨固定为无色相净灰 `rgb(0 0 0 / 0.032)`，深色主画布为 `#141416`、提亮层为 `#1e1f23`。切换任意主题色均保持画布纯净清爽，不铺设半屏有色雾罩。
2. **高明度主色 OKLab 混色与极亮色前景色自适应**：出厂默认主色为清透樱花粉 `#f06e8e`（内置 7 组二次元角色清透色板与内聚 2D 光谱拾色器）。`--dkf-accent` 原色直出不压暗；悬停态通过 `color-mix(in oklab, var(--dkf-accent), white 18%)` 柔和提亮并释放同色光晕，按压态混入 `10%` 黑色收稳；仅当自定义极亮色相对亮度 `Y > 0.72` 时自动将主按钮文字翻转为深色 `#18181b` 并提供文本可读变体 `--dkf-accent-text`。
3. **银灰主导空气阴影**：环境阴影 `--dkf-accent-shadow` 由 `80%` 浅银灰 `#b3b3b3` 与 `20%` 主题色在 `OKLab` 混合后以低不透明度弥散，中性图标混入 `7%` 主题色实现克制色温呼应。
4. **首帧零闪白引导**：`tokens/boot-script.ts` 在 `<head>` 样式表之前同步定死 `data-theme`、`data-seed`、`data-acrylic`、`data-colored-dock` 与 `data-reduced-motion`，消除首帧白光闪烁（FOUC）。

## 零外描边块面与 GPU 合成器约束

| 图层类别 | 承载元素 | 材质与合成器约束 |
|---|---|---|
| 内容舞台（无框融白） | 作品网格卡片 `ThumbCard`、开放页签 `TabBar`、内凹输入 `TextField`、滑球开关 `Switch` | 统一 `border: 0`；作品卡静息态零边框零底框、零 `backdrop-filter`，细指针悬停时整卡平滑上浮 `-6px` 并浮现纯白托底与柔和空气光晕，标题染亮为 `--dkf-accent`。 |
| 一级无框亚克力浮层 | 左侧悬浮胶囊 Dock、吸顶通透搜索顶栏、下拉 `Popover`、3 层叠卡 `ToastStack` | `border: 0`，双写 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(20px) saturate(180%)`，配 `isolation: isolate`、`background-clip: padding-box`、纯白极细内高光与柔和空气阴影。 |
| 二级无框亚克力浮层 | 模态对话框 `Dialog`、外观与主题面板 | `border: 0`，双写 `-webkit-backdrop-filter` 与 `backdrop-filter: blur(28px) saturate(180%)` 与深层柔和空气投影。 |

**GPU 合成器与几何硬约束（由 `tests/arch/*` 强制校验）**：
- 所有带 `backdrop-filter` / `-webkit-backdrop-filter` 的表面均锁死静态圆角，其 `transition` **禁止包含 `border-radius`、`width`、`height` 或 `all`**；命中 `prefers-reduced-transparency: reduce`、`prefers-contrast: more` 或 `data-acrylic="off"` 时自动退回干净实心表面。
- 常规按钮保持恒定温润圆角（`10px` 或半高几何胶囊 `19px`），禁止随点击变方；静态守卫永久封杀对 `>= 100px` 哨兵圆角做过渡以及对 `border-radius` 套过冲 `linear()` 曲线。

## 触觉回馈、零闪烁昼夜圆切与阻尼叠卡通知

1. **稳态圆角微沉与触屏防误触柔边水波纹（`motion/ripple.ts`）**：按钮按下即时微沉 `scale(0.972)`（`35/36`）并内收光晕；水波纹从真实触点以 `scale(0 → 1)` 在 `950ms cubic-bezier(0, 0, 0, 1)` 下柔和羽化铺开，置于宿主底色之上、前景图文之下，松手不倍速抽搐并以 `480ms` 平滑消散；触屏指针启用 `70ms` 滚动防误触窗（位移 `> 8px` 静默取消），复合卡片在捕获阶段严格阻断内部子按钮冒泡。
2. **零残影、零二次闪烁昼夜圆切（`motion/view-transition.ts`）**：切换前通过 `adoptedStyleSheets` 全局锁死全树及视图过渡伪元素的 `transition: none !important` 并在 `update` 内强制同步刷新计算样式，确保新主题快照第 0 帧全部控件一步到位；伪元素 `clipPath` WAAPI 动画携带 `fill: 'forwards'` 并在 `vt.finished` 后隔帧解锁，杜绝圆弧内亮白残留与收尾闪回。
3. **3 层阻尼叠卡 `ToastStack` 与方向性内容过渡（`StageTransition`）**：通知支持 `280ms` 阻尼浮入、最多 3 层 `scale(1 / 0.95 / 0.90)` 微缩叠放、悬停自动展开平铺与 `200ms` 非阻塞消散；异步按钮内置防重入锁与保宽加载态；分区与导航视图切换采用 `220ms` 方向性微位移与透明度交叉过渡，并在 `reducedMotion` 下自动降为温和纯淡入。
