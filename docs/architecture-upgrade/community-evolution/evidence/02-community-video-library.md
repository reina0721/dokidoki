# 批次 2 · 社区、视频与个人资料库的具名接线

首迁基线为 `f83ce30`。本组迁移 10 个生产叶的 45 个单元，覆盖 175 个 requires（其中 35 个 optional）、15 个 provides、30 个贡献槽、4 个 section 配置加载器和 3 个生命周期单元入口。各叶均在自己的注册边界编译赋值，实际业务代码继续使用原有端口。[具名契约](../binding-design.md) · [真实 wire 与存储基线](00-content.md)

## 业务映射

- 关系读取从同一份关系存储提供 Following 和 FeedAuthors 两个类型化结果。feed 使用后者，视频详情使用前者。feedgroups 的作者供给与关系读取保持不同的能力键。已核对重复作者和缺作者情况下的列表行为。[关系入口](../../../../backend/extensions/domains/community/relationships/extension.go) · [重复和缺作者金样](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/relationships/api/read_test.go)
- 视频投影向 feed 和 history 暴露各自的接口。标签的阻挡投影来自 `persistence.BlockProjection{}`，标签快照来自 `persistence.Snapshots{}`。现有外部 Go 消费者仍调用原投影函数，旧入口显式从具名输出中取回对应字段。[视频投影行为](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/api/projections_test.go) · [外部历史投影消费](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/tests/compat/testdata/videoprojection/fixture.go) · [标签快照](../../../../backend/extensions/domains/video/tags/api/snapshot_test.go)
- 视频详情分别取得 Reader、作者关系、可见性、history.watch 和 votes.summary。投稿管理把 videos.read 注入审核队列，把 elasticvideo.write 注入索引写口，把 videos.index-intents 注入修复账本。TUS 通过 stream 创建能力发起请求，封面签名通过单独的图片能力发起请求。[详情与管理](../../../../backend/extensions/domains/video/videos/extension.go) · [上传入口](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/transfer.go) · [TUS 上游金样](../../../../backend/tests/compat/tus_wire_test.go)
- 视频索引准备、worker、ops 三个单元显式声明 `in.Units`。准备阶段只将账本与索引引用带入 Init 回调。index-intents、worker、ops 与标签查询超时共四个 loader 通过 `in.Settings` 接收自己的 section。worker 的等待实现来自 time.wait。[索引准备](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/repair_intents.go) · [worker 与 ops](../../../../backend/extensions/domains/video/videos/repair_worker.go)
- history.watch 使用稳定键，收藏事务使用递增序号，评论与弹幕分别使用自己的读端口，block 的标签聚合依赖 tags.block-list。收藏 setup、history HTTP、votes HTTP 的替换夹具也改为接收同一叶的具名输入，保留物理删除与遗漏路由的独立断言。[历史入口](../../../../backend/extensions/domains/library/history/extension.go) · [收藏夹具](../../../../backend/tests/compat/testdata/composition/favorites/fixture.go) · [历史夹具](../../../../backend/tests/compat/testdata/composition/history/fixture.go) · [投票夹具](../../../../backend/tests/compat/testdata/composition/votes/fixture.go)

签名清理后核对历史嵌入承诺，再为 9 个叶保留了 19 个公开转接函数及 6 个旧输入类型。关系叶的两项旧入口、分组和评论的 RegisterHTTP 已在首轮保留。独立嵌入夹具按旧版的具体参数类型和顺序编译 23 个公开签名，并实际通过三个旧视频管理入口分别注册四条路由、核对方法、路径与 owner。旧调用使用空业务时钟或空熵源，同步视频管理转接不提供 index-intents。最终移除 8 个冗余转发或私有装配函数及一个重复的传输入口记录。[历史业务取时承诺](../../foundation-review/evidence/11-time.md) · [同步视频索引承诺](../../foundation-review/evidence/14-sync.md) · [外部调用断言](../../../../backend/tests/compat/testdata/contentlegacy/registration_test.go)

## 逐叶验证

每一行均在前一个可构建候选的基础上运行六份发行的 generate 和 check、当前叶全部子包测试、六个 catalog 包测试及 `TestFullHTTPAnonymousWire`。表中列出另外运行的真实消费测试；各样本使用专用本机副本集的隔离库。下表的单元数取自实际清单。

| 候选叶 | 单元 | 额外真实消费测试 |
|---|---:|---|
| domains.relationships | 2 | TestContentFeedMissingProfileWire、TestContentHTTPMemberWire |
| domains.feedgroups | 2 | TestContentFeedMissingProfileWire、TestContentHTTPMemberWire |
| domains.tags | 4 | TestContentTagReplyWireOrder |
| domains.blocking | 4 | TestContentHTTPMemberWire |
| domains.history | 4 | TestContentVideoVisitWireAndPersistence |
| domains.votes | 4 | TestContentVideoVisitWireAndPersistence、TestContentHTTPMemberWire |
| domains.danmaku | 2 | TestContentHTTPMemberWire |
| domains.comments | 6 | TestContentHTTPMemberWire |
| domains.favorites | 3 | TestOptionalFavoritesKeepsUnrelatedHTTP、TestContentHTTPMemberWire |
| domains.videos | 14 | TestContentVideoVisitWireAndPersistence、TestContentTUSWireAndUpstream、TestVideoIndexOperatorAndWorkerRecoverLegacyInventory |

逐叶实测的命令、逐包结果及完成时间存于本机 `backend/.cache/architecture-evidence/community-evolution/02/<叶 ID>.txt`。独立暂存组合还在干净模块中重生成了六个选集，运行匿名路由、已登录内容路由、视频观看/历史持久化及 TUS 上游用例，共耗时 4.217 秒。该组合另跑了带认证临时副本集的索引 worker/ops 库存恢复（4.417 秒），并物理移除旧时钟、随机数提供叶，验证两份实例的可替换时间与随机源（27.141 秒）。[已登录与匿名路由](../../../../backend/tests/compat/route_wire_test.go) · [索引命令及历史库存恢复](../../../../backend/tests/compat/video_repair_release_test.go) · [跨实例替换](../../../../backend/tests/arch/primitives_replacement_test.go) · [实施顺序](../rollout.md)
