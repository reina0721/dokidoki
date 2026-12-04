# 批 7 视频公共投影与写者覆盖

[批次全景](../panorama.md) · [热读蓝图](../hot-reads.md) · [资源预算](07-budgets.md) · [235 行容量复跑](07-performance.md) · [批 0 的同负载基线](00-video-capacity.md)

服务器默认使用 `VIDEO_DETAIL_MODE=direct`。一次读取只可共享公开的视频与作者投影。区分主体的 cookie 校验、双向屏蔽、关注、投票、观看和历史仍然逐请求执行。每位读取者从不可变的公开 BSON 解码出独享的对象。原生事务或会话始终读取调用者自己的视图。[业务详情](../../../../backend/extensions/domains/video/videos/internal/read/detail.go) · [查询与版本](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/detail_revision.go) · [请求私有视图与迟到的游标错误](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/detail_session_test.go)

| 配置及状态 | 实际读取 |
| --- | --- |
| `direct`，或未填 `VIDEO_DETAIL_WRITER_EPOCH` | 调用原来的详情 reader。旧程序、维护脚本和资料清理仍可写入时保持这个状态。 |
| `shadow`、有效数据源代际、已选中的 KVID | 原查询返回后，排队比较公开基本行的摘要。进程一名影子 worker，最多 16 个待比较项。请求已取消、队满或单项过大时跳过。 |
| `flight`、有效代际、已选中的 KVID | 先在主库一致快照读取视频与作者实体 ID、正整数修订和公开状态。相同完整键在途合并。加载后重新校验修订。 |
| `l1`、有效代际、已选中的 KVID | 每次请求仍在主库验证相同版本。有效命中复用公开的原始投影。视频或作者缺失、不唯一、缺少有效修订时，执行完整权威查询。 |
| `VIDEO_DETAIL_PERCENT` | 0 到 100 按 KVID 稳定分组。0 关闭。有新写者、恢复备份或切换数据源时先撤回严格模式，核清写入者后更换代际并重启。 |

视频创建或审核和资料创建或修改，在同一文档写入中推进 `_publicDetailRevision`。版本还包括原生视频和作者的文档 ID，因此同一 KVID 删除重建不会复用原实体。切回直读的新程序仍然推进修订。单调版本以所有写入实际进入上述路径为前提。下架、无行、重复作者或无版本行都不收录负值。[灰度解析](../../../../backend/extensions/domains/video/videos/internal/publicdetail/settings.go) · [两个实例与直读写者的 HTTP 对照](../../../../backend/tests/compat/video_detail_revision_test.go)

进程有 16 个加载 worker，每键 64 名等待者，所有键合计 256 名。版本核验和回退分别最多同时占 32 和 16 个调用槽，每个通道至多接纳 256 个活动或等待的调用。一个调用取消只释放自己的席位，最后一名离开会取消所属 loader。单次版本读取和 loader 分别有 3 秒预算。只有关联 ID 与跟踪链接可带入宿主任务。L1 用 16 个分片，按原始切片容量计费，单项上限 64 KiB、总计 32 MiB、总项数 4,096，驻留时长分散于 25 至 35 秒。返回副本、键、链表及等待对象另占内存。[实际 worker 和准入](../../../../backend/extensions/domains/video/videos/internal/publicdetail/reader.go) · [分片和逐出](../../../../backend/extensions/domains/video/videos/internal/publicdetail/l1.go) · [取消、换代和高基数测试](../../../../backend/extensions/domains/video/videos/internal/publicdetail/reader_test.go)

## 混合写入者及真回切

使用批 5 归档的 Windows serverfull（SHA-256 `9879222730f664783ee8f2513cfadf540b32261a78a1d4a0894c1981091bc836`）、一个 mongotest 随机库、两个没有设置写者覆盖的候选读端及一个故意填错覆盖状态的读端。旧进程通过自己的 HTTP 路由修改已有版本号的作者，并走完投稿、审核与删除。归档进程提交改名后，作者的修订仍为 1。两个未启用共享的读端立即读到新名，依次看到视频待审、已公开和已删除。已预热且人为错报覆盖的 L1 仍读旧作者，验证了“旧写者全部退场”这个前置条件。

另一组在视频修订恒为 1 时使用驱动的快照会话取 `SnapshotTime()`，空闲连读的 32 次中 32 次与上次相同。每次读前向无关浏览历史写入一条，32 次中 0 次相同。用整个库的时钟作键会让这个负载的 32 次热读全部失配。两个试验共 1.528 秒。长期回归同时覆盖缺少修订、两个读副本、错报覆盖、两种用户视图和事务私有读。[HTTP 回归](../../../../backend/tests/compat/video_detail_revision_test.go) · [已归档发布形态](06-release.md)

合法的历史数据可以有重复作者。旧查询会读完整个游标再选择第一条。为检验这一点，给真实聚合加入取到第二行后的失败，在初始批 7 候选 `88c7d306` 上得到错误的成功首行，回归用时 0.363 秒。修正后的原始读取与主库回退均返回该错误，回归通过，用时 0.336 秒。覆盖正常单行和历史认证副作用的用例另从真实 HTTPS 入口运行。[原查询与回退](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/detail.go) · [回归夹具](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/detail_session_test.go)

## 真实影子比较与低基数指标

真实 serverfull 启用影子读，用有版本的 Mongo 视频和作者取到一次相同的公开投影。随后模拟一个未推进版本的旧写者改标题，HTTP 立即返回新标题，异步比较从 `shadow_equal` 转为 `shadow_different`。对被新代际取代的 loader、已取消等待者、超过单项上限的加载分别记固定结果。逐出计数按释放切片的实际容量累计。验证临期和换版各逐出容量 64 字节的切片，共计 128，一次性清算后再观察保持 128。每个实例只为这项字节数导出一个 `read_model="video.detail"` 序列。请求内容、主体及 KVID 均未进入指标标签。[影子测试](../../../../backend/tests/compat/video_detail_revision_test.go) · [指标边界](../../../../backend/extensions/system/observability/internal/metrics/registry_test.go) · [定向输出](07-functional.txt)

容量试验的源文件清单从批 6 的 `643c896` 计算。初次归档 `88c7d306`，随后修复游标后段错误并补上缓存观测。容量候选 53 个路径的 LF 归一化清单 SHA-256 为 `3da273a0b8b0546768555fd6336beb270df3dbdf3944c7db627edad6de4b95ec`。两项受影响发行 serverfull 与 videoindexworker 的选集均完成字节检查。此前试跑在 Mongo 服务中断时留下 3 个单主体 flight 失败样本，该轮原始输出单独保留。

真实公开投影、连接池、入站预算、收藏与历史的实际请求及两项改动的反例均已覆盖。批 0 的容量组与新热读组合共 235 行五轮样本，见[逐场景对照与完整原始输出](07-performance.md)。
