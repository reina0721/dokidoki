# @dokidoki/web

DokiDoki 社区 Web 宿主应用，基于 TanStack Start、TanStack Router 与 Vite 8 构建。

## 职责边界

- 负责 Web 端路由装配、SSR 首帧防闪白主题脚本注入、同源 `/api/**` 反向代理与 `/_web/healthz` 存活探针。
- 业务界面、视觉原语、跨端接口与宿主适配均消费自 `frontend/packages/*`，不向共享包回传 Web 宿主专有依赖。
