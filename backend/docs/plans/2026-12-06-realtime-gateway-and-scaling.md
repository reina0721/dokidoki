# Plan: 独立实时长连接网关与多副本平滑扩容蓝图（阶段三 · Batch D1–D4）

Status: proposed

[← 上一篇：单叶自治社区互动与治理积木](2026-12-06-community-interaction-and-governance.md) · [社区演进总览](community-evolution-roadmap.md) · [文档中心](../README.md)

## Problem

在阶段一、二完成常规 HTTP 互动闭环后，真正让多人在线视频社区拥有“实时弹幕同屏飞过、X 人正在一起看、秒级红点提醒、一起看房间（Watch Party）”在场感时，当前架构存在**两处源码级底层阻断**与**一处跨副本状态瓶颈**：

### 1. 现有短连接 HTTP 监听器与关停机制从根上排斥长连接
逐行核验 [`extensions/system/http`](../../extensions/system/http/internal/listener/server.go#L111-L115) 与 [`extensions/platform/webpolicy`](../../extensions/platform/webpolicy/extension.go#L38-L54) 后，确认把 WebSocket / SSE 硬塞进现有 `cmd/server` 会触发五个致命冲突：
1. **硬超时强杀**：`http.Server` 写死 `ReadTimeout: 15s`、`WriteTimeout: 25s`、`IdleTimeout: 75s`；且 `webpolicy` 全局注册了 `chi/v5/middleware.Timeout(20 * time.Second)`，任何超过 20 秒的 SSE 流或尊重 `r.Context()` 的长连接都会被取消并尝试写出 `504`。
2. **指标与错误处理污染**：`access.Observe` 会把数小时在线的长连接持续计入短 RPC 活跃数与延迟直方图，且把客户端正常断开 SSE 标为 `write_error`；`recovery` 发生 panic 时会试图向已 Hijack/已 Flush 的流写入 JSON 500。
3. **最致命的关停级联锁死（[`drain.go`](../../extensions/system/http/internal/listener/drain.go#L19-L50) + [`kernel/host/drain.go`](../../kernel/host/drain.go#L73-L81)）**：
   - `system.http.accept` 停机时**先调 `server.Shutdown(10s)`，之后才调 `cancel(BaseContext)`**（这是为保证短请求平稳收尾而特意锁定的行为）。
   - 若上面挂着长驻 SSE 连接，10 秒内连接收不到取消信号，`Shutdown` 必然卡满 10 秒并返回 `DeadlineExceeded`；若挂着已 Hijack 的 WebSocket，`Shutdown` 忽略连接后 `drain.go` 最多只等 **6 秒**便报错退出。
   - 一旦 `Quiesce` 返回非空错误，微内核 `kernel/host/drain.go:73-81` 会把其所有前置依赖（MongoDB 连接池、遥测等）标为 **`retained` 拒绝释放**，造成关停失败与滚动发布中断！
4. **发布与扩缩容互相拖累**：短平快 API 需要高频无状态滚动发布与按 CPU 扩缩容；长连接需要低频发布、大内存/文件描述符配额与温和的重连打散窗口，绑在同一进程里每次发版都会把全站在线观众一次性踢下线。

### 2. `kernel/bus` 与 `TaskScope` 均不适合承载运行期动态房间连接
- [`kernel/bus/topic.go`](../../kernel/bus/topic.go#L95-L140) 是**装配期静态总线**：`Start()` 后永久封存，调用 `Subscribe` 直接返回 `"subscriptions sealed"`；没有 `Unsubscribe`、没有按房间号路由能力、每订阅者起固定协程池，且队列满溢出时会把宿主标记降级甚至致命停机。
- [`kernel/host/supervisor.go`](../../kernel/host/supervisor.go#L42-L45) 的 `TaskScope.Go` 会把每个任务名永久记在 `n.taskNames` 集合里从不回收，**绝对禁止**用它给每个动态进出的 WebSocket 客户端起协程，否则运行几小时就会内存泄漏。

### 3. 四象限 DAG 与多副本跨节点互通约束
- [`quadrant_graph_test.go`](../../tests/arch/quadrant_graph_test.go#L118-L124) 硬性规定 `system (0)` **绝不能** `requires` `integrations (1)`（即便 `optional: true` 也禁止）；且 [`thin_entry_test.go`](../../tests/arch/thin_entry_test.go#L194-L195) 规定全仓只有 `extensions/system/http` 允许调用 `net.Listen*`。
- 单实例部署时希望**零外部新中间件（纯内存）就能跑通全部实时功能**；扩展到多副本（或 `cmd/server` 与 `cmd/realtime-gateway` 分进程部署）时，需要不改任何业务代码，只通过接入外部消息背板与共享状态即可全网互通。

## Proposal

本提案归属**阶段三（达到量化触发条件后立项实施，当下严禁提前建空目录）**，按 **Batch D1–D4** 分步落地，严格遵守四象限依赖方向、微内核资源逆序释放与零厂商词汇污染原则。

```mermaid
flowchart LR
    Client["浏览器 / App<br/>短 API + 长连接双通道"]

    subgraph ServerProc["进程 1：cmd/server（profile: serverfull）"]
        API["短连接 HTTP API<br/>(system.http.accept · 20s/25s)"]
        Domains["业务叶：danmaku / notifications / videos"]
    end

    subgraph RealtimeProc["进程 2：cmd/realtime-gateway（profile: realtimegateway）"]
        StreamHTTP["流式监听单元<br/>(system.http.stream · 0 读写超时 · 反向 Quiesce)"]
        Hub["分片房间中心<br/>(platform/realtimehub · 慢连接保护)"]
        GatewayLeaf["实时接入叶<br/>(domains/realtime/gateway · 鉴权/协议/房间路由)"]
    end

    subgraph OptionalBackplane["多副本可选插头（达阈值后挂载 integrations/）"]
        PubSub["integrations/pubsub<br/>(Redis PubSub / NATS 适配)"]
        State["integrations/cachestore & ratestore<br/>(可选 L2 缓存 / 分布式限流)"]
    end

    Client -- "REST /api/v1" --> API
    API --> Domains
    Client -- "WebSocket / SSE" --> StreamHTTP
    StreamHTTP --> GatewayLeaf
    GatewayLeaf --> Hub
    Domains -. "单机同进程直通 / 分进程经 realtime.broker@1" .-> PubSub
    PubSub -. "跨副本广播与在线计数同步" .-> Hub
```

### Batch D1：长短连接物理进程分流与流式 HTTP 监听宿主
1. **在 `extensions/system/http` 新增独立流式监听单元 `system.http.stream`**：
   - 保留在 `extensions/system/http` 内部（天然合规 [`thin_entry_test.go`](../../tests/arch/thin_entry_test.go#L194-L195)，不扩大网络监听特权面）；但与 `system.http.accept` 完全拆分为两个可选单元，互不拉入对方选集。
   - **流式监听参数**：`ReadHeaderTimeout: 10s`、`ReadTimeout: 0`、`WriteTimeout: 0`、`IdleTimeout: 120s`；独立配置项 `REALTIME_LISTEN_HOST`、`REALTIME_LISTEN_PORT`、`REALTIME_TLS_MODE`、`REALTIME_DRAIN_GRACE_SECONDS`（默认 `15s`）；不装载 20 秒 `request-timeout` 中间件与短 RPC 延迟直方图，改用独立的 `realtime.connections` / `realtime.messages` 中立指标。
   - **反向修正 `Quiesce` 优雅排空顺序**：
     1. 停止接收新连接（关闭新升级入口并返回 `503`）；
     2. **先广播关停通知**（通过 `realtime.drain@1` 通知 Hub 向所有在线客户端发送 WebSocket `Close 1001 Going Away` 帧或 SSE `event: reconnect` + 随机重连抖动提示 `retry: <2000..8000ms>`，防止重连惊群）；
     3. 等待业务连接私有 `WaitGroup` 在宽限期内归零（超时则主动关闭残余连接套接字并等待读/写协程完全退出）；
     4. 确保 `Quiesce` 干净返回 `nil`，让微内核按逆拓扑安全关闭数据库与背板连接池（彻底消灭 `retained` 泄漏）。
2. **独立进程入口与最小发行选集**：
   - 新增 `backend/cmd/realtime-gateway/main.go` 与 `backend/extensions/catalog/realtimegateway/profile.json`（仅选中 `system.http.stream`、`system.database`、轻鉴权与实时相关单元，**不拉入视频上传、搜索、维护或无关 REST 路由**，二进制精简、冷启快、可按在线人数独立水平扩缩容）。
   - 同步在 `tests/arch/imports_test.go` 与 `tests/arch/closure_test.go` 登记新进程入口和选集闭包验收。

### Batch D2：运行期动态分片房间与会话中心（`platform/realtimehub`）
1. **为什么放在 `extensions/platform/realtimehub`（rank 2）而非 `system/`**：
   - 因为它需要消费 `system` 层的时钟/遥测/配置（rank 0），同时支持 **`optional: true` 消费 `integrations/pubsub`（rank 1）**——放在 `platform`（rank 2）100% 符合 `quadrant_graph_test.go` 四象限单向 DAG，又保持零业务语义（不出现任何 `domains.*` 字面量）。
2. **分片房间表与慢客户端隔离（防单连接拖垮整机内存）**：
   - **分片锁设计**：按 `fnv32a(roomKey) % N`（默认 64 或 256 分片）拆分房间注册表 `map[roomKey]map[connID]*Session`，不同视频房间并发进出零全局锁竞争。
   - **连接协程生命周期纪律**：**绝不使用 `host.TaskScope.Go` 启动每连接协程**；仅用 `TaskScope.Go` 托管固定数量的后台守护协程（心跳巡检、房间空表回收、背板订阅分发）；每条连接的读/写双协程由 Hub 内部的原子计数与 `sync.WaitGroup` 严密跟踪，并在 `Quiesce` 内保证完全退出。
   - **有界发送队列与分级背压**：
     - 每条连接独占一个有界发送通道（如 `cap = 64` 帧，单帧硬限 16 KiB）；
     - **非关键高频帧**（实时弹幕、在线人数更新）：队列满时**非阻塞直接丢弃**并递增 `realtime.dropped` 指标，绝不阻塞房间广播循环影响其他 9,999 位观众；
     - **持续慢消费者保护**：单连接连续丢帧超阈值（如连续 32 帧）或写超时（如 10 秒）时，服务端主动发送 `Close 1008 Policy Violation` 断开并释放内存。
   - **心跳与防泄漏**：WebSocket 每 30 秒服务端发 Ping，60 秒无 Pong 自动摘除连接并清理所在房间引用；单账号最大并发连接数上限（默认 10 条，防单账号开满文件描述符）。
3. **实时业务接入叶（`domains/realtime/gateway`，单叶自治）**：
   - **认证与防 CSWSH**：支持复用的 `dokidoki_session` Cookie（严格校验 `Origin` 白名单，防跨站 WebSocket 劫持）或短寿命一次性票据（`POST /api/v1/realtime/tickets`，TTL 30s，便于未来独立域名部署）；同时允许游客以只读身份订阅公开视频房间（只能收弹幕和在线数，不可发互动帧）。
   - **四大实时场景（分步开放）**：
     - **实时弹幕广播**（`room:video:<videoUuid>`）：`video/danmaku` 落库成功后调用极窄可选端口 `realtime.publish@1` 推送精简弹幕帧（由接收端按各自屏蔽规则过滤或在广播前携带作者 ID）；
     - **同屏在线人数（X 人正在看）**：房间内统计实时连接数，通过**节流聚合器每 3~5 秒广播一次**当前人数（严禁每进出 1 人就向万人全量广播造成 $O(N^2)$ 广播风暴）；
     - **个人即时通知推送**（`user:<accountId>`）：`community/notifications` 落库后可选推一条轻量红点/新通知事件，前端免轮询；
     - **一起看房间（Watch Party，独立后续子项）**：单独的 `room:party:<partyId>` 状态机（房主权、播放/暂停/进度时间戳校准、防漂移宽容阈值 ±1.5s、房主掉线 30s 自动移交与房员上限如 50 人）。

### Batch D3：单机先行 ↔ 多副本平滑扩容契约（零业务代码改动）
在 `contracts/infra/` 定义极窄、零第三方依赖、零供应商名称（严禁出现 Redis / NATS 等词）的三条可插拔中立端口，单机与集群共用同一套业务代码：

| 中立能力端口（`contracts/infra/`） | 单机零依赖默认实现 | 多副本扩容时的 `integrations/` 适配叶 | 量化准入触发条件（未达条件严禁建包） |
|---|---|---|---|
| **`realtime.broker@1`**<br/>（`Publish(ctx, channel, payload)` + `Subscribe(ctx, channel, handler)`） | 内存直通实现（`platform/realtimehub` 内置，仅同进程投递） | `integrations/pubsub`（内部可选 Redis Pub/Sub 或 NATS JetStream/Core） | ① 部署 `>= 2` 个 `realtime-gateway` 副本（单机长连接 `> 20,000` 或要求双活无中断发布）；或 ② `cmd/server` 与 `cmd/realtime-gateway` 分离部署需要跨进程转发弹幕/通知。 |
| **`cache.remote@1`**<br/>（`Get/Set/Delete` + 轻量失效频道） | 缺省关闭，仅走 `system/hotcache` 进程内 L1 缓存 | `integrations/cachestore`（内部适配 Redis，在 `platform/cachecoord` 与 L1 组合形成 L1+L2） | `>= 2` 个 `server` 副本且连续两个高峰窗口源库读负载超预算，经采样证明 L2 可再削减 `>= 25%` 回源。 |
| **`admission.store@1`**<br/>（原子窗口计数扣减） | `platform/webpolicy` 内置单机内存令牌桶 | `integrations/ratestore`（内部适配 Redis Lua 滑动窗口） | `>= 3` 个 API 副本且出现跨节点分散刷接口，单机限流配额放大超出风控容忍阈值。 |

> **跨副本在线人数汇总规则**：多副本模式下，每个网关节点每 5 秒把本机活跃房间的 `(nodeId, roomKey, localCount)` 心跳写入带 15 秒 TTL 的共享状态（或定时广播节点快照），节点宕机后最多 15 秒自动剔除残余计数，绝不做每次进出房间都打一次 `INCR/DECR` 的热键轰炸。

### Batch D4：单机合体模式（过渡期可选最小部署）
- 如果初期业务希望先在一台机器跑通实时弹幕与在线人数、但暂不想同时部署 Redis/NATS，可在评估后提供一个仅用于中小站点的单机选集（由同一进程同时启动 `system.http.accept` 与 `system.http.stream` 两个独立端口，共享同一个内存 `platform/realtimehub`），**物理端口与超时策略仍然彻底隔离**；一旦拆分为双进程或多副本，只需切换选集并注入 `integrations/pubsub`，业务代码零修改。

## Write & Seam Scopes

- **Seam-D0（中立实时与流式监听底座，须单人先行合入）**：
  - Write Scopes: `backend/contracts/infra/realtime`, `backend/extensions/system/http`（仅新增 `system.http.stream` 单元，不破坏现有 `system.http.accept` 行为）, `backend/extensions/platform/realtimehub`, `backend/go.mod`（仅在正式立项实施 D1 时按需引入轻量纯 Go WebSocket 库如 `github.com/coder/websocket`）
  - Frozen Scopes: `backend/kernel`, `backend/extensions/domains`
  - Touched Seams: `transport.stream.routes@1`, `realtime.hub@1`, `realtime.publish@1`, `realtime.broker@1`
- **并行业务对接与进程装配分支（挂 `-depends seam-d0`）**：
  - **Branch D-Gateway**: `backend/extensions/domains/realtime/gateway`, `backend/cmd/realtime-gateway`, `backend/extensions/catalog/realtimegateway`, `backend/tests/arch/{imports_test.go,closure_test.go}`
  - **Branch D-Publishers**: `backend/extensions/domains/video/danmaku`、`backend/extensions/domains/community/notifications`（仅添加 `optional: true` 的 `realtime.publish@1` 投递钩子）
  - **Branch D-Backplane（仅达多副本触发阈值后立项）**: `backend/extensions/integrations/pubsub`（以及达各自阈值后的 `integrations/cachestore`、`integrations/ratestore`）

## Alternatives considered

- **备选方案 A：直接在现有 `cmd/server` 的 `system.http.accept` 上为 WS/SSE 路径做超时豁免**
  - 落选原因：不仅要穿透改造 `listener/server.go`、`drain.go`、`requests.go`、`webpolicy` 超时与访问观测，破坏短请求的确定性排空契约，还会让 API 滚动发版与长连接断线强绑定、互为故障域。独立监听单元 + 独立网关进程成本更低且边界干净。
- **备选方案 B：扩展 `kernel/bus` 让它支持运行期动态 `Subscribe`/`Unsubscribe` 和房间路由**
  - 落选原因：`kernel` 的核心价值是极简、零业务、零第三方依赖且生命周期静态可证明的微内核；把万级客户端房间连接池、心跳与背压策略塞进 `kernel/bus` 会严重污染微内核定位，且混用静态拓扑事件与动态客户端连接会引发宿主误判降级。
- **备选方案 C：跳过 WebSocket，全部用 SSE + HTTP POST 实现实时弹幕与一起看**
  - 落选原因：对于“单向服务端推送”（如实时弹幕、在线人数、红点通知），SSE 确实极简且对代理友好（方案允许首期优先支持 SSE 或统一 WS）；但“一起看房间（Watch Party）”需要低延迟双向播控同步与快速心跳检测，WebSocket 更合适。在 `domains/realtime/gateway` 统一面向 `platform/realtimehub` 抽象传输帧，可同时支持 WS 主通道与 SSE 降级通道。

## Verification

1. **L1 定向快反**：
   - `go test -count=1 -short ./extensions/system/http/... ./extensions/platform/realtimehub/... ./extensions/domains/realtime/gateway/...`
   - `go run ./tools/testgate -tier=l1 -pkgs=./tests/arch`（重点验证 `quadrant_graph_test.go`、`thin_entry_test.go`、`neutral_ports_test.go`、`anti_pileup_test.go` 零违例）
2. **L2 关键稳定性与负向对照验证**：
   - **长连接存活测试**：连接持续保持 `> 30s`（超过短 API 的 `20s`/`25s` 上限），验证不超时断线、不污染短 RPC 指标；
   - **慢客户端隔离测试**：同一房间 100 个正常客户端 + 1 个刻意停止读取的慢客户端，持续高速广播 1000 条弹幕，验证 100 个正常客户端零阻塞且慢客户端被主动丢帧/断连释放；
   - **优雅排空回归测试**：向运行中的 `realtime-gateway`（挂 200 条在线连接）发送 `SIGTERM`，验证客户端收到 `Close 1001`、全部连接协程在宽限期内归零、`host.Stop` 返回 `nil` 且**零 `retained` 依赖资源**；
   - **防泄漏竞态检测**：`go test -race` 模拟 500 客户端高频进出房间 + 随机断网，校验结束时房间映射长度与活跃协程数归零；
   - **删叶净退测试**：物理删除 `domains/realtime/gateway` 后 `serverfull` 零报错编译运行。
3. **L3 阶段三收官终验**：`make verify`、`make race`、`make release-audit`（覆盖新增 `realtime-gateway` 二进制双架构构建与审计）、`make doccheck`。

## Risks

- **重连风暴（Thundering Herd）**：网关滚动重启踢下数万在线客户端时，若客户端立刻在 0ms 同时重连会瞬时打爆鉴权与握手 CPU；必须由服务端在 `Close 1001` / SSE 关停帧下发随机退避窗口（2~10 秒），并在前置反代配合连接速率保护。
- **跨站 WebSocket 劫持（CSWSH）**：浏览器建立 WebSocket 握手会自动携带 `dokidoki_session` Cookie 但不受普通 CORS 拦截；网关握手阶段必须强校验 `Origin` 白名单（与 `ADMISSION_ALLOWED_ORIGINS` 一致），或对跨域场景强制使用短寿命一次性 Ticket。
- **单房间万人弹幕/在线数广播风暴**：必须死守“在线人数每 3~5 秒聚合广播”与“爆款房间单秒弹幕抽样/合并帧打包”上限，严禁对单条微事件无节制放大扇出。
- **提前引入外部运维负担风险**：在达到明确量化门槛前严禁引入 Redis/NATS 或创建空 `integrations/` 目录；先让阶段一、二把社区核心价值和单机性能跑实。

---

[← 上一篇：单叶自治社区互动与治理积木](2026-12-06-community-interaction-and-governance.md) · [文档中心](../README.md) · [下一篇：「外简内熟」自研轮子收敛与成熟内核换血计划 →](2026-12-06-mature-foundations-and-wheel-convergence.md)
