# 跨端架构与选型边界

[← 前端文档](../README.md) · [下一篇：光学亚克力与动效系统 →](optical-and-motion-system.md)

`frontend/` 以统一 Monorepo 共享核心业务与视觉器物底座，阶段一聚焦 Web 社区完整交付且不预置空的桌面或安卓目录，阶段二基于现代 WebView 容器（桌面与安卓采用 Tauri v2，安卓亦支持同源替换 Capacitor）在 `apps/` 与 `packages/host-ports/` 原位平级长出宿主外壳与薄适配器，共享全部界面组件、光学亚克力、多剧种动效、弹幕播放器与业务域状态。

## 两阶段演进拓扑

```mermaid
flowchart TD
    subgraph Apps["薄宿主外壳层"]
        Web["apps/web (TanStack Start: Hybrid SSR/SWR + CSR)"]
        Desktop["apps/desktop (阶段二原位生长: Tauri v2 桌面端)"]
        Android["apps/android (阶段二原位生长: Tauri v2 安卓端)"]
    end

    subgraph Shared["三端共享包层 (packages/*)"]
        Domains["domains/* (自治业务域, 自持五语种词包)"]
        Shell["app-shell (悬浮亚克力 Dock / 窄屏胶囊底栏 + 原位意图插槽)"]
        Media["media-stage (第 2 波按需落盘: 跨路由 ABR 播放器 + 60fps 弹幕)"]
        Upload["upload-and-drafts (第 3 波按需落盘: 全局 TUS 队列 + 轻量草稿同步)"]
        DS["design-system (OKLab/OKLCH 色阶 + 双层光学亚克力 + 多剧种编排与器物原语)"]
        I18n["i18n (五语种协商与格式器)"]
        Ports["host-ports (7 个跨端宿主窄插口 + adapters-web)"]
        SDK["contracts-sdk (OpenAPI 派生契约 + 单飞防重放传输 + 16 频道实时池)"]
    end

    Web --> Domains
    Web --> Shell
    Web --> Ports
    Desktop -.-> Domains
    Desktop -.-> Shell
    Desktop -.-> Ports
    Android -.-> Domains
    Android -.-> Shell
    Android -.-> Ports

    Domains --> Shell
    Domains --> Media
    Domains --> Upload
    Domains --> DS
    Domains --> I18n
    Domains --> Ports
    Domains --> SDK

    Shell --> Media
    Shell --> DS
    Shell --> I18n
    Shell --> Ports

    Media --> DS
    Media --> Ports
    Media --> SDK

    Upload --> Ports
    Upload --> SDK

    DS --> I18n
    DS --> Ports
    SDK --> Ports
```

## 单向依赖结构

1. `packages/host-ports` 与 `packages/contracts-sdk` 仅使用标准 TypeScript 与 Web 标准原语，零 React 依赖、零框架路由绑定，可直接运行在 Node SSR、浏览器主线程、Web Worker 或 Tauri 离线静态容器。
2. `packages/design-system` 专注视觉令牌、光学材质、多剧种动效、器物触感与无障碍组件原语，不耦合业务接口或业务领域状态。
3. `packages/domains/<A>` 与 `packages/domains/<B>` 物理隔离、彼此不直接导入；跨业务域协作（如原位登录续接、全场景举报、分享海报、详情页挂载评论与推荐槽）统一经 `packages/app-shell` 声明的纯类型意图与插槽契约解耦。
4. `packages/*` 不反向导入 `apps/*` 模块；框架服务端钩子与部署适配统一收敛在 `apps/web`。

## 自研与成熟工业内核分工

复杂协议解析、音视频编解码与富文本选区状态机统一封装经过大规模实战检验的工业内核并按路由动态分包，把自研心血集中投向自家视觉光学、器物触感、多剧种空间编排与后端契约状态机。

| 能力领域 | 自家深耕范围 | 成熟工业内核 | 分包与落地阶段 |
|---|---|---|---|
| 光学材质、器物触感与空间编排 | WAAPI 主题染光水波纹、OKLCH 提色双钳制、无框双层托盘、触底收影与直接跟手拖拽、多剧种动效与 `<ViewTransition>` 空间编排、昼夜非对称圆形过渡与 `<head>` 首帧脚本 | `@base-ui/react`（WAI-ARIA、焦点陷阱、嵌套浮层 `Esc` 栈、合成器跟手抽屉与 Floating UI 锚点） | 第零章实装 |
| 接口契约与实时通信 | 信封解包、422/429 错误归类、跨上下文锁内复核双模刷新器、单窗口基准 16 频道分片实时池、原位登录意图总线 | `openapi-typescript`、`@tanstack/react-query`、`@tanstack/react-start`、`@tanstack/react-router` | 第零章实装 |
| 流媒体播放、弹幕与字幕 | 跨路由不断流持久宿主外壳、显存确定性释放、60fps Canvas 弹幕无重叠轨道与 SVG 人像防挡蒙版、SRT/WebVTT 双语轻量字幕层 | `hls.js`（ABR HLS，Safari 原生直通；DASH 按需懒加载 `shaka-player`）；`.ass` 特效字幕按需动态加载 `libass` WASM Worker（`jassub`） | 第 2 波按路由动态分包封装 |
| 大文件上传与草稿 | 脱离单页存活的全局后台上传调度队列、`< 4 KB` 文件指纹秒续引导、轻量文本草稿同步 | `tus-js-client`（TUS 1.0.0 分片握手、`HEAD` 偏移探测与 `PATCH` 续传） | 第 3 波动态分包封装 |
| 双模长文编辑与互动节点画布 | 亚克力浮动工具条、站内作品/投票嵌入卡、TOC 大纲与段落批注锚点 | `Tiptap`（ProseMirror）或 `Lexical` 富文本内核（配 `shiki` / `KaTeX`）；`@xyflow/react` 节点流画布内核 | 第 3 波动态分包封装 |

## 按路由混合渲染与返回手势衔接

- **公开内容与发现入口（`SSR + 短周期 SWR`）**：首页发现流、分区榜、公开视频详情（`/video/DK1...`）、图文专栏、圈子帖与公开个人空间（`/@handle`）由 `apps/web` 首屏服务端直出 HTML 与 OpenGraph / Twitter Card 社交预览元数据，同时透传 `dokidoki_session` Cookie 与 `Accept-Language`；受限、私密或下架资源不向匿名首屏 `<meta>` 输出敏感标题或受保护媒体地址。
- **重交互登录工作区（`CSR`）**：创作者工作台、双模编辑器、私信、设置中心与实时互动舞台省去无收益的服务端 HTML 拼装，直接进入零等待客户端交互；阶段二 `apps/desktop` 与 `apps/android` 以纯 SPA 模式复用同一套 TanStack Router 路由定义与强类型搜索参数。
- **浏览器 `popstate` 与移动端原生返回手势瞬切旁路**：`NavigationPort` 监听 `popstate` 与宿主原生边缘侧滑返回信号，在后退手势完成瞬间跳过页面级方向滑移 `<ViewTransition>`，直接落位并恢复滚动位置，消除二次动画重影。
