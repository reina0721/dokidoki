# 批次 11　Mongo 序列和稳定插入键

`system.mongo.adapters` 继续提供 `mongo.adapters@1`，并从同一单元提供 `mongo.sequence@1` 和 `mongo.stable-key@1`。完整发行把窄端口注入实际写入者。Mongo 适配器负责在调用方给出的数据库和上下文中更新一条序列并读回新值，或将稳定摘要转换为 BSON ObjectID。业务域继续决定更新键、初始值、恢复来源、可表示范围和冲突处置。[能力清单](../../../../backend/extensions/system/mongo/extension.json) · [注册入口](../../../../backend/extensions/system/mongo/adapters.go) · [驱动实现](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/system/mongo/api/sequence.go)

## 五种取号契约

所有取号均读写 `sequence-values` 的字符串 `_id` 和原数值字段 `sequenceValue`。共享操作调用一次 `FindOneAndUpdate`，使用域传入的文档或更新管线，只在该域允许时启用 upsert，以 `ReturnDocument: After` 取回新值。该操作保留 Mongo 原错误和调用方事务上下文。不同业务的整数上界与历史缺号处理可分别核对。

| 写入者与序列键 | 取号、边界和恢复 |
|---|---|
| `domains.accounts.store` · `user` | 先确认当前会话在本库客户端开启了事务，再以 `$inc` 加一，缺序列允许 upsert。已存在账户的最大 UID 不参与初始化。定向测试从已有账户但缺序列的库起步，验证首次发号为 1、事务回滚后可重取，并确认旧 int64 列可从 `2^53−1` 增至 `2^53`。[账户取号](../../../../backend/extensions/domains/identity/accounts/internal/store/account.go) · [新旧绑定同库测试](../../../../backend/extensions/domains/identity/accounts/internal/store/uid_sequence_test.go) |
| 视频管理写入 · `video` | 启动索引准备从活动和归档视频提高下限。事务内取号要求序列已存在，跳过原有八个保留号，校验正数且不超过 `2^53−1`。越界和视频插入失败均回滚。已覆盖从 8 恢复后发出 10、四个并行发布者领取不同编号及全部保留号。[准备阶段](../../../../backend/extensions/domains/video/videos/internal/persistence/indexes.go) · [发布取号](../../../../backend/extensions/domains/video/videos/internal/persistence/sequence.go) · [并发及越界](../../../../backend/extensions/domains/video/videos/internal/persistence/write_test.go) |
| 标签创建 · `video-tag` | 索引准备使用 `$setOnInsert` 补初始 0。事务内先读已存最大 `tagId`，再把序列更新为现有序列与最大标签 ID 中的较大者加一。取号自身不另做 upsert。恢复库中最大旧 ID 为 50 时，两个并发创建分别取得 51、52。[初始化](../../../../backend/extensions/domains/video/tags/internal/persistence/indexes.go) · [分配](../../../../backend/extensions/domains/video/tags/internal/persistence/create_sequence.go) · [恢复并发](../../../../backend/extensions/domains/video/tags/internal/persistence/snapshot_test.go) |
| 收藏夹创建 · `favorites` | 每次先读最大 `favoritesId`。序列值缺失时以 0 参与比较，以两者的较大值加一并允许 upsert。已存在编号 22 时，同主键插入失败会回滚新建的序列，随后正常发出 23，手工嵌入使用同库继续发出 24。[分配](../../../../backend/extensions/domains/library/favorites/internal/store/sequence.go) · [事务与嵌入](../../../../backend/extensions/domains/library/favorites/internal/store/sequence_test.go) |
| 评论写入 · `KVID-<视频号>` | 有序列时在评论事务中原子加一；缺序列时按视频在活动和归档评论中查最大楼层。恢复分支保留 JS 安全整数检查及并发初始化重复键处理，由原评论逻辑决定重试。四个并发首发从历史楼层之后继续，写入失败会撤回序列和评论。[楼层与恢复](../../../../backend/extensions/domains/video/comments/internal/persistence/floor.go) · [调用方事务](../../../../backend/extensions/domains/video/comments/internal/persistence/create.go) · [实库并发与回滚](../../../../backend/extensions/domains/video/comments/internal/persistence/write_test.go) |

## 两个所有者、三个稳定键

已有自然键按顺序组成字符串切片，由 Go `encoding/json` 编码后取 SHA-256 的前 12 字节。原位置、大小写和转义均属于持久格式。空切片编码为 `[]`，nil 切片编码为 `null`。金样另覆盖字符串分隔、HTML 特殊字符和换行。生成月日边界的业务时间仍由调用者提供。[唯一的编码与摘要算法](../../../../backend/contracts/infra/naturalkey/digest.go) · [冻结摘要](../../../../backend/contracts/infra/naturalkey/digest_test.go)

| 写入点 | 输入顺序与实库结果 |
|---|---|
| 浏览历史合并、观看后刷新 | `UUID, 十进制 uid, category, id`。同一记录并发合并最终只有一行，已存的任意旧 ObjectID 原位更新。以 `viewer, 3, video, 10` 为输入，键为 `9ea6a2b64768396dde7cfcda`。[历史 upsert](../../../../backend/extensions/domains/library/history/internal/store/upsert.go) · [旧行与并发](../../../../backend/extensions/domains/library/history/internal/store/stable_keys_test.go) |
| 每日观看记录 | `UUID, 十进制 uid, 十进制 videoId, 本地自然日开始的 Unix 毫秒十进制串`。对 `viewer, 3, 10, 1781481600000`，键为 `8758166f312faca6efb6e5fd`。更新仍只用 `$setOnInsert`，原日期查询保留两端包含的历史边界，跨夏令时使用下一本地自然日的零点。[观看写入](../../../../backend/extensions/domains/library/history/internal/store/watch.go) · [夏令时边界](../../../../backend/extensions/domains/library/history/internal/store/watch_day_test.go) |
| 订阅分组首次认领 | `feed-group, feedGroupUuid`。先更新已有所有者的记录，缺失时再检查其他所有者，最后以稳定主键认领。对 `feed-group, sample`，键为 `49c6196739e597994d5a3534`。新旧绑定并发认领只留一个所有者和一行，已有任意旧 ObjectID 继续使用。[认领顺序](../../../../backend/extensions/domains/community/feedgroups/internal/store/review.go) · [主键及所有权实测](../../../../backend/extensions/domains/community/feedgroups/internal/store/stable_keys_test.go) |

## 装配、手工调用与回切

老 `RegisterAdapters()` 仍返回原单项 `api.Adapters`。新增能力采用 `optional` 与 `fallback: empty`，v1 调用者或只提供旧能力的发行可继续沿原入口注册。完整发行的五个序列消费者都使用同一个提供单元。未收到新端口的老取号构造器会选择本叶最小的原生驱动适配，只兼容原子的更新读回；它与已选提供者共用所属域的号段、恢复及重试逻辑。旧构造器原本仅接收数据库或旧文档接口，不能假设替代提供者另外实现新能力。[账户绑定](../../../../backend/extensions/domains/identity/accounts/persistence.go) · [标签绑定](../../../../backend/extensions/domains/video/tags/extension.go) · [生成的完整发行](../../../../backend/extensions/catalog/serverfull/catalog_gen.go)

历史和分组的旧手工构造可以省略 `Keys` 字段。三个生成点均通过零值安全的 `naturalkey.Resolve` 选择已注入提供者或原算法。Mongo 只在首次插入时使用推导的主键，读取已有主键不要求重新推导。回切无需重写集合、字段、历史时间或索引，也无需配置环境变量。[手工构造实测](../../../../backend/extensions/domains/library/history/internal/store/watch_index_test.go) · [可选提供者调用次数](../../../../backend/contracts/infra/naturalkey/digest_test.go) · [分批计划](../implementation.md)

2026-12-02 在测试专用副本集的独立临时库运行 9 个包。每个测试执行两轮，66 次顶层测试通过，无失败或跳过。驱动专项另外验证：未开启 upsert 时缺行返回原 `mongo.ErrNoDocuments`，事务中已读回的新值可随事务回滚，已取消上下文不会推进序列。serverfull 与 minimal 的生成一致性检查均通过。这些结果属于批次开发验证。[驱动专项](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/system/mongo/api/sequence_test.go) · [去值测试索引](../../../../backend/.cache/architecture-evidence/foundation-review/11/mongo-tests.txt)
