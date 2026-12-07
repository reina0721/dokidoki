# 存活与就绪探针（`domains.probes`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

对外暴露面向容器编排器与负载均衡器的进程存活探针与流量就绪探针，聚合 `transport.http.probes@1` 扩展槽（含 `storage.write-readiness@1` 存储可写性检查），并通过单工作协程请求合并与 `2s` 硬超时预算防止探测风暴。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /healthz` | 匿名公开（`transport.MarkProbe` 标记探针上下文） | 只读 · 无外部 I/O | 验证进程 HTTP 服务循环存活，固定返回顶层 `{"status":"ok"}` |
| `GET /readyz` | 匿名公开（`transport.MarkProbe` 标记探针上下文） | 只读 · 单协程合并探测 · `Cache-Control: no-store` | 在 `2s` 预算内校验宿主排空状态与全部注册依赖探针，就绪返回 `200`，失能或排空返回 `503` |

## 能力详解与调用示例

### 进程存活与流量就绪分工

- **双探针职责边界**：
  - `/healthz` 仅确认当前 Go 进程与 HTTP 监听协程处于可响应状态，不访问任何存储引擎或外部组件；响应直接输出顶层 JSON 对象（不包裹 `{"data": ...}` 业务信封）。
  - `/readyz` 用于控制实例是否继续接收外部业务流量。当选集启用 `domains.probes.require-writer` 单元时，`storage.write` 探针自动接入 `system.storage.readiness` 提供的引擎中立聚合能力 `storage.write-readiness@1`，汇总检查全部已激活存储宿主（`controlconfig`、`docstore`、`sqlstore`）经 `storage.probes@1` 注册的可写就绪状态。
- **并发请求合并与 `2s` 预算（防探测风暴）**：
  - 每个宿主实例仅运行一个受监管的后台探测协程，单次检查硬预算为 `2s`（`readiness.Budget`）；
  - 同一时刻到达的多个并发 `/readyz` 请求共享同一次在途依赖探测（Single-flight Coalescing），不会对数据库叠加并发 Ping；若所有等待中的 HTTP 调用方均提前断开，该次在途探测上下文会自动取消。
- **宿主优雅停机联动（`PROBES_REQUIRE_HOST_READY`）**：
  - 配置项 `PROBES_REQUIRE_HOST_READY=true` 开启后，`/readyz` 在执行依赖检查前后均会核验宿主就绪视图；
  - 一旦宿主收到停机信号进入关准入排空阶段（Drain），即使底层数据库仍可连通，`/readyz` 也会立即切换为 `503 Service Unavailable`，引导上游网关将该节点摘除流量池，随后再记录 `readiness.compare` 遥测信号。

请求与响应示例（存活探针）：

```http
GET /healthz HTTP/1.1
Host: dokidoki.example
```

```json
{"status":"ok"}
```

请求与响应示例（就绪探针正常 / 失能）：

```http
GET /readyz HTTP/1.1
Host: dokidoki.example
```

`200 OK`（`Cache-Control: no-store`）：

```json
{"status":"ready"}
```

`503 Service Unavailable`（`Cache-Control: no-store`）：

```json
{"status":"unavailable"}
```

## 错误示范与排障

### 将 `/readyz` 配置为容器存活探针（`livenessProbe`）引发级联重启风暴

- **错误写法**：在 Kubernetes 或容器编排配置中将 `livenessProbe.httpGet.path` 指向 `/readyz`。
- **错误响应（`503 Service Unavailable`）**：
  ```json
  {"status":"unavailable"}
  ```
- **原因与正确写法**：当任一激活存储宿主（文档库主从切换、关系库主库不可用或控制面存储短暂抖动）失能时，`/readyz` 按设计返回 `503` 以摘除入口流量；若将其绑为存活探针，编排器会误判进程死锁并反复强杀重启所有副本，导致连接池雪崩且无法优雅排空在途请求。存活探针（`livenessProbe`）固定绑定 `/healthz`，仅就绪探针（`readinessProbe`）与负载均衡健康检查绑定 `/readyz`。

### 滚动发布未开启 `PROBES_REQUIRE_HOST_READY` 或探针超时小于 `2s`

- **错误写法**：
  1. 零停机滚动更新环境中未设置 `PROBES_REQUIRE_HOST_READY=true`，导致实例进入停机排空期后 `/readyz` 在短暂窗口内仍返回 `200`；
  2. 上游网关将 `/readyz` 客户端超时设为 `200ms`，在高负载下频繁主动断连。
- **原因与正确写法**：生产滚动发布环境开启 `PROBES_REQUIRE_HOST_READY=true` 使宿主进入排空态时立即对负载均衡器返回 `503`；同时将编排器对 `/readyz` 的客户端超时设为 `3s`（略大于服务端 `2s` 内部探测预算），确保能完整接收服务端明确返回的 `503 {"status":"unavailable"}` 载荷。

### 按常规业务接口 `{"data": ...}` 信封解析探针响应

- **错误写法**：监控脚本读取 `resp.data.status === "ready"` 判断健康状态，恒定得到 `undefined`。
- **原因与正确写法**：基础设施探针直接输出顶层 `{"status":"ok"}`、`{"status":"ready"}` 或 `{"status":"unavailable"}`，不封装业务 `data` / `error` 信封；监控端直接判断 HTTP 状态码（`200` vs `503`）及顶层 `status` 字段。

### 业务错误码对照

`domains.probes` 不走多语言业务错误信封，亦不分配 `probes.*` 业务错误码；探针异常统一通过 HTTP 状态码与顶层 `status` 枚举表达：

| 响应状态与载荷 | 触发条件 | 运维与客户端处理建议 |
|---|---|---|
| `503` `{"status":"unavailable"}` | 任一已注册 `transport.http.probes`（如 `storage.write` 聚合的 `controlconfig` / `docstore` / `sqlstore` 可写探测）返回错误或触发 panic 隔离 | 保持实例进程存活并从负载均衡摘流，排查对应存储引擎主节点选举、控制面库连通性或连接池状态 |
| `503` `{"status":"unavailable"}` | 依赖探测耗时超出 `2s` 硬预算（`readiness.Budget`） | 检查数据库慢响应或连接池耗尽，避免调小上游探针间隔造成无效轮询 |
| `503` `{"status":"unavailable"}` | `PROBES_REQUIRE_HOST_READY=true` 且宿主尚未完成启动或已进入停机排空阶段 | 属于启动预热或滚动下线的正常生命周期过渡，等待新实例就绪接管流量 |
