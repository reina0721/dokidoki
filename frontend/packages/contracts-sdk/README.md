# @dokidoki/contracts-sdk

纯 TypeScript 前后端通信与实时长连接底座，严禁引入 React 或 UI 组件库依赖。

## 模块分工

- `src/generated/openapi.d.ts`：由 `backend/.cache/final-openapi.yaml` 经 `pnpm run sync:openapi` 自动生成的强类型契约。
- `src/transport/`：统一信封解包、422 字段错误映射、429 退避、以及带跨上下文互斥锁和双重校验的防并发重放刷新协调器。
- `src/realtime/`：不依赖 `SharedWorker` 的单窗口直连 `RealtimeConnectionPool`（应对后端单连接 16 频道硬上限、后台退订视频频道与满额分片裂变）及可选桌面多标签协调器。
