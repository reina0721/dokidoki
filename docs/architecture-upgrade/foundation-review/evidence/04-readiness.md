# 批次 04　宿主就绪与独立 Mongo 池

完整版显式选用 `system.mongo.readiness` 和 `domains.probes.require-primary`。前者从 `mongo.database@1` 产生一个可调用的 `mongo.primary-probe@1`，后者验证 ID 与检查函数并将 `mongo.primary` 交给站点接收器。每次实际检查只执行一次 primary Ping。池发布的数据库访问器和事务签名保持兼容，旧嵌入入口仍可自行登记检查。独立后台发行只选 `system.mongo.pool` 即可启动。[提供方](../../../../backend/extensions/system/mongo/extension.go) · [消费方](../../../../backend/extensions/domains/site/probes/extension.go) · [完整选集](../../../../backend/extensions/catalog/serverfull/profile.json)

## 当前运行行为

| 使用场景 | 实际边界 |
|---|---|
| 无 HTTP 的 Mongo 工作单元 | 隔离副本物理移除 HTTP 叶与领域叶，仅生成一个池单元的发行，实际连接专用副本集。宿主发布一个客户端资源、零后台任务，停止后资源显示 released。数据库替身仅实现 `Database()` 也能接入就绪桥。[独立发行测试](../../../../backend/tests/arch/mongo_only_test.go) · [替代数据库测试](../../../../backend/extensions/system/mongo/extension_test.go) |
| full 缺少主库桥 | 生成检查指出消费方及缺少的 `mongo.primary-probe@1`，启动在读取配置前失败。实跑命令退出 1，stderr 仅给出 profile 和阶段等受控字段。物理卸除 HTTP 或所有领域时，详细拓扑由静态检查提供。[完整图和单一贡献项](../../../../backend/extensions/catalog/serverfull/catalog_test.go) · [删叶及真实命令](../../../../backend/tests/arch/p2_platform_test.go) |
| 就绪、降级和退出 | 站点在宿主 Init 绑定只读函数。Ready 和非致命 Degraded 为真，启动、排空、致命故障及停止为假。默认响应继续按依赖检查判定，选配的观测端记录两种判断的组合。显式启用 `PROBES_REQUIRE_HOST_READY=true` 后，宿主未就绪时立即返回既有 503/unavailable，并可由 `skipped_host_unready` 区分。关闭该配置并滚动重启即可回切。[生命周期测试](../../../../backend/kernel/host/state_test.go) · [HTTP 阶段回归](../../../../backend/extensions/domains/site/probes/runtime_test.go) |
| 请求预算与并发 | `/healthz` 独立返回原有 200/ok。`/readyz` 保留原 JSON、no-store 和两秒预算。实例内一个受监督的工作任务执行依赖检查，并发请求共用在途结果，各等待者按自己的取消和期限退出。普通依赖失败沿用 503，回调 panic 经既有恢复层保留 500 和安全正文。超过预算的回调占用原工作任务，后续请求重新检查依赖。严格模式在依赖结果返回后再确认宿主状态。[就绪处理器](../../../../backend/extensions/domains/site/probes/internal/http.go) · [在途检查](../../../../backend/extensions/domains/site/probes/internal/readiness.go) |

## 定向读数与回切

完整发行 35 个叶、80 个选中单元、111 个公开路由。单独的私有指标监听没有贡献公开路由。`extcatalog config -profile serverfull` 列出 15 个配置 owner、55 个不同字面键和一个 SMTP 后缀选择器。专项读取 `backend/.cache/architecture-evidence/foundation-review/04/` 的 `config-inventory.txt` 和 `profile-http.txt` 即可复核。集中验收时重新生成并检查两个 profile。

沿用批次 00 的 Windows/amd64、Core i5-12400、回环 ES、真实 TLS 服务和专用 Mongo，六个场景各采样 100 次。未配置外部导出或抓取。此次定向开发测量共 600/600 次业务断言通过。冷启动至 ready、问候、邮箱、首页过滤、登录和本地 ES 的 p95 分别为 19.95、0.128、0.735、4.907、19.63、0.343 ms。每个场景的 B/op 均高于 00（例如问候由 11,244 增至 13,138，搜索由 21,723 增至 27,319）。这些读数覆盖客户端、服务端与夹具，用于同机复测，不能单独归因于某个组件。最终 worker 候选的百分位与分配见本地 `04/worker-capacity.txt`，前一次同机采样保存在 `04/capacity.txt`，复跑命令见[批次 00](00-baseline.md)。

当前 Windows/amd64 开发候选的 SHA-256 为 `fc759930a87d416761865984006690f7e06785cd036a5ccccedd0e62ed1945c8`。实际命令启停、搜索观察和最后一笔 span 的退出检查见本地 `04/worker-build-tests.json`。此证据仅针对当前平台。

回切时同时恢复本批 profile、两叶 manifest、生成绑定及宿主/路由改动。先启动回切实例并通过原主库就绪检查，再移除旧实例。本批仅变更内存状态与装配，对 Mongo 数据无需迁移。所有共同门禁和标记核销留到[最终验收](../gates.md)。
