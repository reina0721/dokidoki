# 契约、实时池与模块隔离

[← 上一篇：交互细节与联动不变量](interaction-details-and-invariants.md) · [前端文档](../README.md)

`packages/contracts-sdk`、`packages/host-ports` 与 `packages/app-shell` 共同构成前端与 DokiDoki Go 后端之间的强类型传输、鉴权防重放、实时分片调度与大文件磁盘保护契约。

## OpenAPI 零影子类型派生与双模单飞防误杀刷新

1. **单一契约真源**：`pnpm run sync:openapi` 读取 `backend/.cache/final-openapi.yaml` 并生成纯类型声明 `packages/contracts-sdk/src/generated/openapi.d.ts`。业务域与请求封装全部从 `paths` 与 `components['schemas']` 编译期推导类型，配合静态架构测试省去易失步的手写影子 DTO。
2. **统一信封与状态码协议**：`transport/client.ts` 统一处理成功信封 `Envelope[T]` 解包、`422` 逐字段 `details[]` 校验映射、`429 Retry-After` 倒计时与 GET 安全退避重试、`AbortSignal` 过期请求自动作废，以及 `Accept-Language` 五语种协商头注入。
3. **跨上下文排他锁 + 锁内快照复核防重放误杀**：
   - Web 端默认采用浏览器 `HttpOnly; SameSite=Lax` 单 Cookie（`dokidoki_session`），前端零明文会话令牌暴露；
   - 桌面端、安卓端或显式启用 `tokenDelivery: "bearer"` 的终端走后端 `30` 分钟 `accessToken` + `90` 天单次轮换 `refreshToken`。由于后端检测到已消费的旧 `refreshToken` 重放时会吊销整族 `familyId` 设备会话，`transport/token-refresh-coordinator.ts` 采用两级协调机制：
     1. 进程内并发 `401` 合并为单次刷新 Promise；
     2. 通过 `AuthSessionPort.withExclusiveRefreshLock` 获取跨上下文排他锁（Web 走 `navigator.locks` + 租约存储兜底，阶段二原生壳走 OS 级互斥锁），**拿到锁后先重读底层最新令牌快照**：若发现最新 `accessToken` 已更新，直接复用新令牌重放原请求，避免多标签页重复提交旧 `refreshToken`。

## 无 `SharedWorker` 强依赖的 16 频道分片实时连接池

Android System WebView 与 iOS WKWebView 均未提供 `SharedWorker`，且后端 `realtime-gateway` 对单条长连接设有 `16` 频道上限（认证连接由服务端自动注入 `user:<accountId>` 占 1 槽，动态可用 `15` 槽；匿名连接可用 `16` 个公开 `video:*` 槽）。

1. **单窗口直连分片池作为全平台统一基准（`realtime/connection-pool.ts`）**：
   - 认证连接遵循「先调用 `POST /api/v1/realtime/tickets` 换取 30 秒单次票据 → 再携 `?ticket=` 建立 WebSocket/SSE」两步握手，断线或收到 `1001 Going Away ("server_draining")` / `503 gateway.draining` 时按指数退避加全随机抖动换取新票据重连。
   - **切后台自动让槽**：监听页面 `visibilitychange`，切入后台超过 `5s` 防抖窗口后自动对高频氛围频道（`video:*` 弹幕/同接）发送 `unsubscribe` 释放槽位与电量，同时保留 `user:<accountId>` 接收重要通知；切回前台即时恢复订阅。
   - **满额自动裂变与空闲回收**：当活跃动态频道数超过当前连接剩余槽位（登录态 `15` / 匿名态 `16`）时，连接池自动换取新票据裂变副连接承载溢出订阅，避免触发 `422 gateway.too_many_channels`；副连接无动态业务订阅持续 `30s` 后平滑关闭回收。
2. **桌面浏览器多标签复用作为渐进增强（`realtime/multitab-enhancer.ts`）**：当宿主同时具备 `navigator.locks` 与 `BroadcastChannel` 时，由前台活跃 Leader 标签页代理 `user:<accountId>` 长连接并向同源从属标签页广播未读通知帧；Android WebView 与 Tauri 单窗口宿主直接运行基准单窗口池，无需额外降级分支。

## 跨端宿主 7 个窄插口与大文件上传磁盘保护

`packages/host-ports` 隔离全部平台专有能力（`HostPorts` 共声明 7 个窄插口）：

| 窄插口 | 阶段一 Web 实现（`adapters-web`） | 阶段二桌面 / 安卓扩展职责 |
|---|---|---|
| `AuthSessionPort` | `cookie` 默认模式 + `navigator.locks` 刷新互斥锁 | OS Keychain / Android Keystore Bearer 令牌持久化与原生互斥锁 |
| `NavigationPort` | 浏览器 History、深链打开、`popstate` 瞬切状态追踪、在线/离线连通性订阅（`isOnline` / `subscribeConnectivity`）以及发版后 `ChunkLoadError` / `vite:preloadError` 在线门控 + `30s` 防环静默重载（`attemptVersionSkewReload` / `installPreloadErrorObserver`） | 安卓系统返回键/边缘手势栈拦截、原生网络可达性广播与桌面深链协议唤起 |
| `ResilientStoragePort` | IndexedDB/localStorage 纯 JSON 镜像（含首帧水合同步只读窥探 `peekJSON`）+ `BroadcastChannel` 同步 | 原生 SQLite / 安全本地配置文件存储 |
| `ViewportPort` | 视口断点、CSS `env(safe-area-inset-*)` 与窗口控制区几何（`WindowChromeMetrics`） | 桌面无边框标题栏拖拽区留白、安卓全面屏沉浸安全区几何 |
| `MediaBridgePort` | `navigator.mediaSession`、画中画与解码器显存清理工具 | 桌面全局媒体快捷键、安卓锁屏通知栏媒体卡片与音频焦点 |
| `PushSharePort` | VAPID Web Push 订阅、Web Share API 与剪贴板 | 桌面系统托盘通知、安卓 FCM 推送与系统原生分享面板 |
| `FileHandlePort` | 探测浏览器 `showOpenFilePicker` 能力（Web 端默认走内存 `File` 引用 + `< 4 KB` 指纹续传） | 桌面/移动端本地安全文件路径句柄无感断点续传 |

**大视频原片上传磁盘保护协议**：
- `ResilientStoragePort.setJSON` 在契约与运行期保持单值序列化体积 **`<= 64 KiB`**，并拒绝写入 `Blob`、`File`、`ArrayBuffer` 或 `TypedArray`，避免数 GB 的视频原片被误拷入 IndexedDB/OPFS 占满用户磁盘。
- SPA 运行期内全局 TUS 队列（封装 `tus-js-client`）在内存中零拷贝持有 `File` 引用并配合 `beforeunload` 防误关提醒；强刷或意外关页仅通过 `ResilientStoragePort` 保存 `< 4 KB` 文件指纹存根（文件名、字节数、`lastModified`、首尾 `64 KiB` 哈希与 `uploadUrl`），重进页面后引导重选原文件核对指纹并通过 `HEAD` 对齐服务端偏移量续传；免重选本地路径续传由阶段二原生 `FileHandlePort` 承接。

## 跨域意图与插槽总线（`packages/app-shell`）

业务域间协作无需跨包直接导入，统一经 `app-shell/intents-and-slots` 提供的强类型总线衔接：
- **原位无损鉴权续接（`requireAuthThen(intent, action)`）**：匿名用户在任意卡片触发点赞、投币、收藏或回复时，外壳原位唤起登录浮层并在认证完成后自动续执行原操作与恢复浏览焦点；
- **全站统一浮层意图**：举报举证窗（`openReport`）、分享海报（`openShare`）与常驻迷你播客入队（`enqueueMiniAudio`）均由意图总线分发至对应已注册视图槽位；
- **外壳级连通性反馈与跨路由后台任务**：`AppShellProvider` 统一维护在线/离线/重连与版本漂移降级状态（顶栏下方非阻断 `CollapsibleRegion` 提示带），并提供 `backgroundTasks` / `upsertBackgroundTask` / `removeBackgroundTask` / `clearCompletedBackgroundTasks` 窄接口在顶栏常驻承载上传或长耗时处理进度，切页不中断跟踪。
