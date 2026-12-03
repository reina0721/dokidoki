# 批 7 主体准入、连接池与全量列表

[批次全景](../panorama.md) · [视频读取与灰度](07-hot-reads.md) · [235 行容量复跑](07-performance.md) · [池与背压设计](../concurrency.md)

| 所有者 | 默认值与资源边界 | 验收动作 |
| --- | --- | --- |
| webpolicy ingress | 已校验主体的稳定 32 字节键包含身份类型域分离。匿名走原有对端配额。主体表保留容量与溢出席位。 | 固定向量、同一主体跨请求、同值异型、匿名、容量、释放与取消。 |
| Mongo pool | 每进程每拓扑服务器的池默认最多 100 条连接、最少 0 条，空闲 90 秒，同时新建连接 2 条。正值 URI 握手配置优先。操作、连接与服务器选择的默认超时 8 秒。 | 用一个 tailable 游标持有 size=1 的真实池，第二个请求超时，游标释放后再次 Ping 成功。 |
| outboundhttp | 自有 Transport 缺省保留 100 条空闲连接，每主机 8 条空闲、最多 32 条连接，拨号 8 秒、响应头 10 秒。流式读取的总时长由调用者的上下文控制。 | 慢目的地的饱和及取消与另一个正常目的地并存，关闭单元时清其自有空闲连接。 |
| 收藏夹与历史 | 同一 serverfull 内两条全量路由共享 `webpolicy.complete-list`。缺省同时 8 条，排队 128 条。先拿席位再查询，取得完整响应、编码和写出后释放。 | 真实站点的首个收藏响应阻塞在写出阶段。随后请求收藏与历史，两者均返回各自的既有错误响应，数据库读写数没有增加。放行首个响应后，原有收藏字节与历史列表均可读回。 |

保留入站的 64 KiB 请求头上限与现有读头、读请求、写响应、空闲超时。访问控制继续读取真实 session，稳定键只用于已验证主体的限流。出站可分别设置 `OUTBOUND_HTTP_IDLE_CONNECTIONS`、`OUTBOUND_HTTP_IDLE_PER_HOST`、`OUTBOUND_HTTP_CONNECTIONS_PER_HOST`、`OUTBOUND_HTTP_DIAL_TIMEOUT`、`OUTBOUND_HTTP_HEADER_TIMEOUT`。收藏夹和历史由 `WEBPOLICY_LIST_ACTIVE`、`WEBPOLICY_LIST_WAITING` 控制。active=0 回切，waiting=0 允许满额时立即按原分支返回。[主体与固定向量](../../../../backend/contracts/infra/admission) · [入站实现](../../../../backend/extensions/platform/webpolicy/internal/ingress) · [Mongo 边界](../../../../backend/extensions/system/mongo/internal/pool/limits_test.go) · [HTTP 池](../../../../backend/extensions/system/outboundhttp/internal/pool) · [跨路由席位](../../../../backend/tests/compat/list_budget_routes_test.go)

旧调用者可继续装配原来的 JSON 能力。全量列表按原对象顺序生成，最后一条记录或 JSON 编码失败时，尚未发送成功响应头和部分列表。测试逐字节比较关闭与启用预算的结果，连同完整 body 的 SHA-256 及实际字节数一同记录。[完整编码与失败](../../../../backend/extensions/platform/webpolicy/internal/codec/lists_test.go) · [真实增长夹具](../../../../backend/tests/compat/video_list_capacity_test.go)

## 台架实测

每个规模和路由单独启动测试进程，连同播种、两个 HTTPS 应用、客户端、响应及采样器记录整进程的 Windows 峰值工作集（RSS）。活跃堆增量只计算请求窗口。下表的响应 SHA 在关闭和开启预算两端相同。各行的完整字节摘要保存在[定向验收输出](07-functional.txt)。

| 条数 | 请求 | 响应字节 | 请求窗口堆增量 MiB | 整进程峰值 RSS MiB |
| ---: | --- | ---: | ---: | ---: |
| 128 | favorites | 12012 | 1.15 | 33.40 |
| 128 | history/filter | 22679 | 1.42 | 33.29 |
| 512 | favorites | 48492 | 2.42 | 35.16 |
| 512 | history/filter | 91799 | 2.59 | 35.56 |
| 1024 | favorites | 97182 | 3.82 | 36.46 |
| 1024 | history/filter | 184059 | 5.67 | 37.53 |
| 2048 | favorites | 196510 | 5.62 | 39.92 |
| 2048 | history/filter | 372475 | 7.15 | 42.04 |

这 8 组响应每请求堆增量均低于实验采用的 32 MiB 预算。2,048 条历史响应有 372,475 字节。现有完整编码配合并发限制即可覆盖本次测量范围，超过该规模时应重新实测。控制席位数量只能限制同时进行的请求数。单个任意大小的历史列表仍能继续增长。

固定公共投影不再逐次构造字段表。使用同一 BSON 编码器，每组 1,000 次、5 轮，逐请求构造与共享字段的中位分配分别为 4,831 和 1,783 B/op，分配次数分别为 72 和 49，耗时中位数为 7,019 与 4,818 ns/op。该测量只含构造和编码，不代表端到端请求时延。[投影与基准实现](../../../../backend/extensions/domains/video/videos/internal/persistence)
