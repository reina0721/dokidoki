# 批次 0 的负载、发行与回切输入

2026-12-03，Windows amd64、Go 1.27.4、12th Gen Intel Core i5-12400，专用本机可写副本集。生产代码来自 `142908c623abd573bf72ae14a5c212aea559058c`，工作树包含新增文档和测试。容量表使用固定 100 次操作、五轮同配置，取各轮报告值的中位数。每轮完整样本均保留，测量期间有本机编译和其他夹具运行，冷启动波动可见。实测用于同台架后续复跑。[85 行原始样本](00-capacity.txt) · [基础请求](../../../../backend/tests/compat/capacity_test.go) · [完整列表](../../../../backend/tests/compat/read_capacity_test.go) · [装配](../../../../backend/tests/compat/composition_test.go)

| 操作 | 五轮 ns/op 中位数 | 单轮 p99 的中位数（ms） | B/op 中位数 | allocs/op 中位数 |
|---|---:|---:|---:|---:|
| FoundationCapacity/cold-lifecycle | 33027737 | 60.699 | 3211289 | 33090 |
| FoundationCapacity/greeting | 131444 | 0.332 | 13572 | 149 |
| FoundationCapacity/mongo-email | 855267 | 1.728 | 25939 | 281 |
| FoundationCapacity/home-blocklist | 5938978 | 12.214 | 83075 | 895 |
| FoundationCapacity/bcrypt-login | 16818964 | 25.435 | 41344 | 362 |
| FoundationCapacity/local-es | 362795 | 1.014 | 28317 | 306 |
| FullComposition/serverfull | 3337431 | 未采样 | 1520413 | 12143 |
| FullComposition/static-preflight | 1566234 | 未采样 | 395297 | 3459 |
| ProductComposition | 4858700 | 未采样 | 1446635 | 11746 |
| CompleteFolderGrowth/128 | 3291757 | 未采样 | 878761 | 6727 |
| CompleteFolderGrowth/512 | 6495034 | 未采样 | 3325298 | 25469 |
| CompleteFolderGrowth/1024 | 10797461 | 未采样 | 6481311 | 50577 |
| CompleteReadCapacity/favorites-complete | 2962194 | 4.161 | 878209 | 6727 |
| CompleteReadCapacity/history-complete | 15420428 | 23.487 | 1164957 | 13975 |
| CompleteReadCapacity/filtered-deep-page | 42754321 | 64.473 | 232980 | 2588 |
| CompleteReadCapacity/empty-history | 10216372 | 15.976 | 54208 | 621 |
| CompleteReadCapacity/empty-comments | 6877417 | 10.520 | 128299 | 1336 |

```powershell
.\backend\tools\go.ps1 test -count=5 -run '^$' -bench '^Benchmark(FoundationCapacity|CompleteReadCapacity|CompleteFolderGrowth|ProductComposition|FullComposition)$' -benchtime=100x -benchmem -timeout 45m ./tests/compat
```

## 六个选集

从仓库根运行 `.\backend\tools\go.ps1 test -count=1 -timeout 18m ./extensions/catalog/... ./tests/compat`。六个选集测试均通过，完整 compat 用时 90.525 秒，进程退出 0。首次整包运行在索引 worker 启动处报错；同一时段视频基准明确记录了 Mongo 的可用空间不足错误。释放仓库专用编译缓存后两组分别完整重跑，首次结果未计入通过样本。[视频负载与数据库终态](00-video-capacity.md)

每个 profile 按 generate、check 顺序执行，两命令退出码均为 0。LF 字节和摘要从生成文件去除 CRLF 差异后计算，profile 摘要覆盖磁盘原始 JSON。完整及运维选集均通过原生编译；minimal 没有发布命令，由选集测试构建。[选集](../../../../backend/extensions/catalog) · [原基线统计](../assembly.md)

| profile | LF 字节 | 生成文件 SHA-256（LF） | profile SHA-256 |
|---|---:|---|---|
| datamaintain | 24549 | 33447a28c02c838f38008432a22e6bce6cfcec6930c35a9b10b3cf611b0f361d | bfd6cec69be024a30642f4795c2a2910af273126ed42f19bf927cf9f085a7ba3 |
| maildeliveryops | 9170 | 4175f4e5dd29f19a74c6dbd84715f6f37cff4012df077f2c7f8c7a16cc6ce749 | 4b74ee700a4e123d7f9ec7e5822fdf9b5756a347f9f322bbfd4dcf4f485d20d0 |
| minimal | 644 | 00f8ed55410886514363cad9fb67886cc5a594edc9347bd002a6e3023fbe7d2e | 53025f0f929138a620539b7f569360be658fb5f351520faed27c59e3b90b0f22 |
| serverfull | 211170 | 419fd0184910f6dd0adc48bb289d2d891deda7796cb8803ecfe0cf582c7d3233 | 58d779b49df319252a38b23e4f71aaa2f23e6d60a975611fa4e4928aaa375f9f |
| videoindexops | 7936 | d1338e38a2bcc27e1918e54848922db366a5efe2735396c98cc0ae67452377ee | 73e28ff3c41f18310ebbe8953eaf5e77484f4688494981675e7b5c5f457a2f7e |
| videoindexworker | 17940 | 5a1c1e1db5aa910d900ddc43bfa283f80d3959d358a38f7f066a3338a2e4c7a9 | 8065db963c358812374be9d6c61fb1c5f8833b32ac87020c8e2fd8279ec7f634 |

仓库根执行 `.\backend\tools\go.ps1 --task release-host` 后逐件校验五个 Windows 实物及清单，保存于 `backend/dist/community-evolution/00`。同目录保留原始 profile、绑定及 SHA-256 为 `11a1a224fa1b561a2553e0f1dfa18f30d923c6e96292629c848545fd342ec419` 的旧 extcatalog 二进制。源码与实物的关联按 release 清单、SHA 和冻结输入核对。旧站点的进程启动、端口、请求和退出另附实测。[原生回切](00-rollback.md)
