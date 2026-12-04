# 批 6 · 投稿、审核与搜索恢复

[专题索引](../00-index.md) · [分批验收](../10-batches-and-gates.md)

审核请求用第一个短事务锁定会话并记录操作号、视频身份、业务版本和账本代际。外部索引应答后，第二个短事务重新验证会话、版本、代际和提交期限，一起结算业务、资产引用与不可变提交收据。操作在已开始的外层事务中会被拒绝。Mongo 事务回调重试实测只向索引发出一次业务投影。丢失提交应答时，按原操作号查询收据，按已提交真值修复投影，并按旧 HTTP 文案返回未确认。即使后来出现新代任务，原收据仍可查询。[审核协调器](../../../../backend/extensions/domains/video/videos/internal/publication/writer.go) · [真实事务测例](../../../../backend/extensions/domains/video/videos/internal/store/mongo/video/durable_review_test.go)

- 两端从签发目标上传真实图片和两个可续传视频分 P，经 HTTP 投稿、关注、审核、观看、投票、删除；独立连接核实业务行、引用、归档、意图和审计。四次硬退出分别发生在准备事务已提交、远端已写入、进程已获远端 ACK 和业务已提交。重启 HTTP、独立 worker 及 ops 后核实权威状态。[进程测试](../../../../backend/tests/editions/video_lifecycle_test.go)
- 过期 worker 的应答无法覆盖继任者。旧发布确实晚于新删除落入远端，同步补偿失败后由新 worker 清除；另验连续失败转人工及 replay。SQL 以只读打开执行 status 和 manual，显式写模式才可变更代际。[租约与接管](../../../../backend/extensions/domains/video/videos/internal/store/sqlite/indexrepair/worker_test.go)
- 详情与搜索分页沿用各自历史字段范围。标签搜索原先会返回上传者的完整历史对象，因此单设只读资料来源，未知键和嵌套 ID 保留；详情使用受限投影。SQLite 从有序分 P 与标签子表生成详情、索引和归档，覆盖直接写入、并发快照和旧数据的缺失、null 与类型。Mongo 归档按原生值复制未知字段，即使旧标签含 NaN 也可删除。分 P 与标签共用原 12 字节递增 ID 语义。[SQLite 等价测试](../../../../backend/extensions/domains/video/videos/internal/store/sqlite/video/equivalence_test.go)
- 视频发号沿用 JS 安全整数上限与八个历史保留值。维护命令分批核对活跃库与归档，把高水位修复与检查点一起提交。本批的关系 HTTP 验证选集包含维护检查点初始化，后续只读 CLI 可在同一文件上启动。[维护测试](../../../../backend/extensions/domains/video/videos/internal/store/sqlite/maintenance/video_test.go)
- 回滚时先停新领工，保留未决代际和旧票据；未结意图使用理解本次提交收据的恢复器排空。原 Mongo 嵌入 API 按已批准裁决退役。

## L2 实测

按包和完整测试名去重，执行的用例全部通过，无具名跳过。首次验收发现一个无 ID 生成器的旧测试装配与一处共享配置归属误判。补齐装配，并对每个实际解析者分别验证其清单；失败项均已精确复验。HTTP 与 CLI 金样未刷新。

| 范围 | 顶层通过 | 子测试通过 |
|---|---:|---:|
| 相关模块、双存储与审核协议 | 112 | 34 |
| 架构闭包、具名绑定、配置所有权 | 9 | 0 |
| 四个生产选集 | 14 | 8 |
| Mongo HTTP、命令及三种读取者 | 16 | 31 |
| 双发行业务链与四处硬退出 | 3 | 8 |

| linux/amd64 制品 | SHA-256 |
|---|---|
| server | `a0cd9f45cf3948566497e7cd2d69225ae667893a4a308f11179a0711cd548642` |
| data-maintenance | `5398886cdfe743e30bc9e581317791163228e36c02317c5d0652c51ce063c71f` |
| video-index-worker | `e6040c7efa770ded3cbc1e223a484de046c2faeec2157713c15ee1484cc59b58` |
| video-index-ops | `3178155ee6c61af3f12488f568f418017207ee962660f79e2d458fd02f207865` |
