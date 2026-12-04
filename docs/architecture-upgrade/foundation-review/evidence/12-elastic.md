# 批次 12 · Elasticsearch 索引发现

`integrations.elasticvideo.index` 继续向关键词查询提供 `elasticvideo.search@1`，向审核与删除提供 `elasticvideo.write@1`。两个端口共用本实例首次成功确认的索引名。分权配置下，即使首笔是写入，也以 reader 凭据解析元数据，再以 writer 凭据操作文档。每笔已准入业务调用继续使用自己的上下文、通道预算与索引数据请求。[注册与凭据边界](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/access.go) · [物理请求](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/index/resolver.go) · [领域消费](../../../../backend/extensions/domains/video/videos/extension.go)

## 一次在途发现的边界

- 显式配置索引名或别名时直接使用配置值。未配置且适配器可用时，第一次请求调用 `_resolve/index/search-*-video-elasticsearch`。一个匹配的索引或别名沿用返回名；空匹配沿用 `search-dokidoki-video-elasticsearch`；缺少已知元数据字段、名字为空或多目标继续返回错误。活跃调用接受成功结果后，实例只保存索引名字。失败后后续调用重新发现，另一实例独立选择。[解析与 wire 测试](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/index/resolver_test.go) · [实例隔离](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/extension_test.go)
- 冷启动时，同一实例最多执行一个元数据请求序列，沿用既有节点切换规则。该序列携带发起者的观测上下文和已获准的绝对截止；每个节点继续应用 8 秒读取期限。发起者主动离开，还有等待者时继续读取。发起者的预算先到期时，仍有剩余预算的调用可以发起下一次发现。独立等待者取消或超时时立即返回；单纯退出共享等待不对通道记上游故障。实际收到的元数据错误沿原逻辑操作口径返回，同时出站指标记录物理尝试数。[在途状态](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/index/discovery.go) · [每节点超时与故障转移](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/transport/nodes.go) · [端到端通道预算](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/channel_test.go)
- 最后一位等待者离开会取消物理发现。已经发出的请求尚未返回时，下一笔可在自己的截止内等它收尾，晚到的成功结果舍弃。完整发行沿原单元登记 Quiesce 和 Init 回滚清理；显式索引及未配置实例无需登记发现资源。宿主排空会唤醒调用方、取消发现、按宿主截止等待真实完成。若借入的传输忽略取消，最多占用该实例的一个发现位置，宿主能报告尚未排空。旧的 `Register`、`Bind` 和 `BindAccess` 保留原签名。[宿主验证](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/lifecycle_test.go) · [取消、逾期、重试与晚到响应](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/index/discovery_test.go)
- 评估了现有间接依赖 `golang.org/x/sync/singleflight` 的 `DoChan` 和 `Forget`。调用者可以放弃等结果，但这两个入口不提供最后一位等待者的取消与排空通知；直接 Forget 也允许下一次调用与旧物理请求重叠。本叶只需维护一个索引的在途状态，复用标准库同步原语与既有 Elastic 传输即可。会话、搜索结果、视频、凭据和其他主体数据均无缓存写入点。[依赖版本](../../../../backend/go.mod) · [实例状态](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/index/discovery.go)

## 同负载实测

Windows amd64、Go 1.27.4。基准的每个突发使用新实例和 24 个已就绪的并发关键词查询，本机 HTTP 上游对元数据固定延迟 25 ms。每组五个突发，运行三组。表中延迟为单笔搜索耗时，每列展示三组结果的范围。[基准源码](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/index/discovery_benchmark_test.go)

| 实现 | 每突发元数据 GET | 每突发搜索 POST | p50 | p95 |
| --- | ---: | ---: | ---: | ---: |
| 改前，首次成功后缓存 | 24 | 24 | 27.74–28.20 ms | 28.54–29.31 ms |
| 改后，共享在途发现 | 1 | 24 | 27.21–28.19 ms | 28.48–29.25 ms |

在该负载下每突发减少 23 次元数据读取，两组延迟区间重叠。此基准使用本地上游，生产集群可在常规观测中另行测量。原始输出位于 `backend/.cache/architecture-evidence/foundation-review/12/elastic-before.txt` 与 `elastic-after.txt`。

## 复验与回切

仓库根可运行以下命令。测试使用进程内 HTTP/TLS 供应商和真实 host 启停，无需部署 Elasticsearch。

```powershell
.\backend\tools\go.ps1 -C extensions/integrations/elasticvideo test -count=5 ./...
.\backend\tools\go.ps1 -C extensions/integrations/elasticvideo test -run '^$' -bench '^BenchmarkColdDiscovery$' -benchtime=5x -count=3 ./internal/index
```

Windows 四个包五轮全过，记录在同目录的 `elastic-windows.txt`。Linux amd64 的离线专项使用 Go 1.27.4、GCC 12.2、CGO 与 `-race`，记录在 `elastic-linux-race.txt`。覆盖首次请求取消、等待者单独离场、全部取消后的晚到成功、真实上游缺失或歧义、存活调用接替到期预算、分权凭据和关联上下文、非合作传输的停机期限与启动失败回滚。

回切原发行后，新进程从既有显式设置或同一元数据协议重建自己的名字缓存。此改动对 Elasticsearch、Mongo 均没有缓存回写或迁移操作。正在执行的发行按宿主顺序排空再切换。[实施批次](../implementation.md)
