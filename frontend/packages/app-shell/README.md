# @dokidoki/app-shell

跨端共享社区应用外壳，提供桌面悬浮亚克力胶囊 Dock、半透明呼吸感搜索顶栏、移动端安全区底部胶囊导航、全局外观偏好同步与原位登录意图续接。

## 目录结构

- `src/intents-and-slots/`：全局意图协议（`useAuthIntent().requireAuthThen`）、外观偏好持久化与常驻媒体槽位。
- `src/chrome/`：`CommunityAppShell` 响应式导航壳与 `app-shell.css` 布局样式。
