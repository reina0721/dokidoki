# @dokidoki/design-system

DokiDoki 社区跨端光学与触觉交互底座，封装净白/曜黑高明度 OKLab 色彩体系、无框高透亚克力表面、触屏防误触柔边水波纹、零闪烁昼夜圆切过渡、内聚 2D 光谱拾色器、3 层阻尼叠卡通知及无头可访问原语。

## 模块分工

- `src/tokens/`：7 组清透角色主题色与高明度 OKLab 派生（`deriveThemePalette`、HSV/HEX 色彩转换）及 `<head>` 首帧防闪白脚本。
- `src/motion/`：带触屏 `70ms` 滚动防误触与子控件隔离的柔边水波纹（`attachRipple`），以及带 `adoptedStyleSheets` 全局锁与 `fill: 'forwards'` 防二次闪白的昼夜圆切（`runThemeCircleViewTransition`）。
- `src/primitives/`：`AcrylicSurface`、`Button`（保宽异步加载态）、`SoftIconButton`、`TextField`（无框内凹 + 中心展开底线 + IME 保护）、`Switch`（无框悬浮滑球）、`TabBar`、`Segmented`、`ThumbCard`、`PaletteCard`、`ThemeSchemeCard`、`ColorPicker`、`Dialog`、`Popover`、`ToastStack`、`StageTransition`。
- `src/styles/theme.css`：全部块级表面零外描边（`border: 0`）、静态圆角毛玻璃与阻尼物理曲线。
