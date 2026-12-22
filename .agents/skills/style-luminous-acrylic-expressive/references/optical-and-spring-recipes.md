# 净白清透光学配比、无框原语与逐帧零故障动效配方

本参考文件提供 `style-luminous-acrylic-expressive` 流派的精确数值配方（汲取 `KIRAKIRA-Cerasus` 与 `BewlyBewly` 真实光学实现并修复全部浏览器合成器边界陷阱）。

## 一、色彩与空气光晕配比

### 1. 画布与中性表面（零主题色雾）

| 语义令牌 | 浅色态（Light） | 深色态（Dark） | 说明 |
|---|---|---|---|
| `--dkf-bg` | `#ffffff` | `#141416` | 主画布（浅色占视口 90%+ 纯净白） |
| `--dkf-surface-elevated` | `#ffffff` | `#1e1f23` | 悬停浮起卡片、实心降级浮层 |
| `--dkf-inset-bg` | `rgb(0 0 0 / 0.032)` | `rgb(255 255 255 / 0.055)` | 搜索框、分段器轨道内凹净灰底（零色相污染） |
| `--dkf-hover-overlay` | `rgb(0 0 0 / 0.045)` | `rgb(255 255 255 / 0.065)` | 中性无背景控件悬停柔光 |
| `--dkf-text-1` | `#1f2328` | `#f4f5f7` | 一级标题与正文 |
| `--dkf-text-2` | `#596069` | `#b8bec6` | 次要说明文本 |
| `--dkf-text-3` | `#8a919a` | `#7d848d` | 占位符与辅助元数据 |

### 2. 高明度清透主题色阶（OKLab 混色，不压暗主色）

预设种子色板：
- `pink`: `#f06e8e`（默认樱花粉）
- `blue`: `#4581e1`（智乃蓝）
- `purple`: `#9b5de5`（理世紫）
- `green`: `#3eb489`（千夜绿）
- `amber`: `#f59e0b`（纱路琥珀）
- `cyan`: `#199bb6`（麻耶青）
- `coral`: `#ef476f`（珊瑚红）

派生公式：
- `--dkf-accent`: 原色直出（如 `#f06e8e`）；
- `--dkf-on-accent`: 当种子色相对亮度 `Y <= 0.72` 时取 `#ffffff`，当用户自定义极亮色 `Y > 0.72` 时自动翻转取 `#18181b`；
- `--dkf-accent-hover`: 浅色 `color-mix(in oklab, var(--dkf-accent), white 18%)`，深色 `color-mix(in oklab, var(--dkf-accent), white 12%)`；
- `--dkf-accent-pressed`: `color-mix(in oklab, var(--dkf-accent), black 10%)`；
- `--dkf-accent-soft`: `color-mix(in oklab, var(--dkf-accent), transparent 90%)`；
- `--dkf-accent-soft-hover`: `color-mix(in oklab, var(--dkf-accent), transparent 83%)`；
- `--dkf-accent-shadow`: 浅色 `color-mix(in oklab, var(--dkf-accent), #b3b3b3 80%)`，深色 `rgb(0 0 0 / 0.55)`；
- `--dkf-icon-color`: 浅色 `color-mix(in oklab, var(--dkf-accent), #64686e 93%)`，深色 `color-mix(in oklab, var(--dkf-accent), #d8dce2 93%)`。

## 二、无框通透亚克力与空气投影

- **悬浮栏 / 浮岛 Dock / Popover（一级亚克力）**：
  - `border: 0`；`isolation: isolate`；`background-clip: padding-box`；
  - 浅色：`background-color: rgb(255 255 255 / 0.78)`；
  - 深色：`background-color: rgb(26 27 31 / 0.76)`；
  - 双写 `-webkit-backdrop-filter: blur(20px) saturate(180%)` 与 `backdrop-filter: blur(20px) saturate(180%)`；
  - 浅色高光与投影：`box-shadow: inset 0 1px 0.5px rgb(255 255 255 / 0.9), inset 0 0 0 0.5px rgb(255 255 255 / 0.65), 0 8px 24px -4px color-mix(in oklab, var(--dkf-accent-shadow), transparent 76%), 0 2px 6px rgb(0 0 0 / 0.03)`。
- **模态框 Dialog / 外观面板（二级亚克力）**：
  - `border: 0`；双写 `blur(28px) saturate(180%)`；浅色底 `rgb(255 255 255 / 0.84)`，深色底 `rgb(28 29 34 / 0.82)`。

## 三、缓动曲线与四大零故障动画约束

- `--dkf-ease-out-max`: `cubic-bezier(0, 0, 0, 1)`（水波纹扩散与消散、焦点底线展开）
- `--dkf-ease-out-smooth`: `cubic-bezier(0.1, 0.9, 0.2, 1)`（按钮按压微沉 `scale(0.972)`、卡片 `-6px` 上浮、局部内容方向性切换）
- `--dkf-ease-out-damped`: `cubic-bezier(0.16, 1, 0.3, 1)`（Toast 浮入与叠卡位移、浮层锚定展开）
- `--dkf-ease-vt`: `cubic-bezier(0.75, 0, 0, 1)`（昼夜非对称圆切 `340ms`）

**四大动画防崩铁律**：
1. **禁止按钮乱变方与 `999px` 圆角插值**：常规按钮保持固定圆角（`10px` 或半高几何胶囊 `19px`）；任何需要圆角过渡的特殊状态控件只能使用真实像素值（`<= 24px`）配零过冲曲线，严禁出现负圆角截断。
2. **毛玻璃静态圆角锁死**：任何含 `backdrop-filter` 的选择器，其 `transition` 严禁包含 `border-radius`、`width`、`height` 或 `all`。
3. **昼夜 `ViewTransition` 双重防闪锁**：启动前通过 `adoptedStyleSheets` 注入 `* , ::before, ::after, ::view-transition-old(*), ::view-transition-new(*) { transition: none !important; }` 并在 `update` 内强制读取 `offsetHeight` 同步刷样式；伪元素 `clipPath` WAAPI 动画必须传 `fill: 'forwards'`，并在 `await Promise.all([anim.finished, vt.finished])` 后经 `requestAnimationFrame` 再卸载锁。
4. **触屏 `70ms` 水波纹滚动隔离**：`pointerType === 'touch'` 时延迟 `70ms` 生成波纹，期间位移 `> 8px` 立即取消，杜绝手指上下滑屏浏览卡片流时满屏乱闪波纹。
