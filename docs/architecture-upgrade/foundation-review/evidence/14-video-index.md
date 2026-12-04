# 批次 14 · 视频索引恢复与回切

审核和删除继续在原 HTTP 请求里核实身份、锁定视频、调用搜索服务并等待 Mongo 提交。每次真正发送索引写入前，视频域先以独立 Mongo 会话持久确认该视频 ID 的新一代修复记录。活动事务的锁与外部确认的记录分属两张集合。原事务回滚、提交结果未知、进程退出时，独立工作进程仍能找到待核对的键。已提交的 Mongo 视频状态决定最后发送的是原文档 ID 的 PUT，还是按 kvid 删除全部历史文档。两种调用都沿用原 refresh 和应答校验。[同步审核与错误分流](../../../../backend/extensions/domains/video/videos/internal/publication/review.go) · [Mongo 事务与对象锁](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/moderation.go) · [账本](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/indexrepair/ledger.go)

| 发行 | 实际权限和职责 |
|---|---|
| `serverfull` | 继续提供 111 条现有显式路由。视频域选择意图提供者与准备单元，索引关闭时跳过相关存储准备。索引启用时在第一笔搜索写入前确认证据能持久保存。 |
| `videoindexworker` | 独立运行一个受宿主监督的任务。用其 Mongo 凭据读取、领取与确认工作，使用原 ES 写端口核对现态。重试受预算与退避约束。进程终止时停止领取，未确认的持久记录留给下一实例。 |
| `videoindexops` | 运行一次即退出。只读身份可查数量、最早等待时间与库存游标。运维写身份按页登记或显式重启一条达到人工处理状态的记录。此发行的生成选集没有 ES 客户端。 |
| `datamaintain`、`minimal` | 数据检查与序列修复仍使用独立的 18 单元选集；minimal 选集为空。两者都不执行视频修复任务。 |

Mongo 按业务 ID 保持单调代际，领取附带唯一令牌与主库租约。工作者在执行远端调用前再次核实租约，完成时只确认匹配记录。ES 可能在调用方超时后实际执行旧请求，因此还需周期性分批核对在库视频、删除归档和已清的历史键。每页最多 64 项，游标也持久化。一轮记录各来源的高水位，让持续新增的视频不会饿死归档检查。[领取与确认](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexrepair/claim.go) · [库存分页](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/video/videos/internal/indexworker/inventory.go) · [工作者](../../../../backend/extensions/domains/video/videos/internal/indexworker/worker.go)

## 启动与回切

1. 为所选发行单独提供 Mongo 身份，视频工作进程另配现有 ES 端点、目标索引及权限。生产启用前由部署方按数据量、索引吞吐和可接受的积压时间填写运行配置与告警预算。对两个必须持久保存的集合 `video-index-repairs`、`video-index-fences`，预建与启动创建均由部署授权。检查现有定义时需要读取集合及索引元数据。集合须为普通持久集合；现有 capped、time-series、集合过期或 TTL 索引等定义会使启动检查返回错误并保留现有数据。账本内容为业务键、状态、代际与有限错误分类。
2. 从仓库根运行 `.\backend\tools\go.ps1 run ./cmd/video-index-ops` 查看状态。用 `.\backend\tools\go.ps1 run ./cmd/video-index-worker` 启动常驻任务。需要推进旧进程留下的库存时，用独立运维进程显式指定 `VIDEO_INDEX_REPAIR_ACTION=inventory` 执行一页；检查其游标并按需要继续。以只读身份运行 `VIDEO_INDEX_REPAIR_ACTION=manual` 按 KVID 升序读一页，用 `VIDEO_INDEX_REPAIR_ID` 传前页的排他游标。输出限制为业务键、尝试次数和有限错误类别。人工确认后指定 `VIDEO_INDEX_REPAIR_ACTION=replay` 和 `VIDEO_INDEX_REPAIR_ID`。
3. 回切时先停止新任务领取并保留全部账本和库存游标，切换 HTTP 二进制、验证就绪及已授权读写。旧实例没有入账能力，保留能读取现有记录的工作者，恢复后覆盖旧实例运行期间的在库与归档数据。部署方通过库存进展、待处理最老时间、人工项和相同业务键的最终可见性确认回切。只读查询和工作任务使用各自的凭据。[命令及选集](../../../../backend/cmd/README.md)

工单存储和工作进程手册分别列出权限、冻结设置、人工分页和部署后的告警口径。[代际与权限](14-ledger.md) · [工作进程及运维手册](14-worker.md)

## 独立验证

在私有认证副本集上启动旧版与当前二进制，提供只实现既有 Elasticsearch 写协议的本地端点。在端点已经改变可见性、Mongo 事务尚无可见提交、独立意图已持久时硬终止本次 HTTP 子进程。回切批次 13，原登录身份的查询字节相同，旧服务正常审核另一视频且没有新增意图。启动批次 14 的工作者，可同时纠正崩溃遗留的错误可见性，并重建旧服务留下的公开项；只读运维进程确认 waiting、running、manual 全部为零。回到批次 14 后同一身份照常审核。最终候选在工作进程启动后 3,589 毫秒完成这两项修复。Mongo 使用真实引擎，搜索端点可延迟执行旧请求以复现时序。[同步链路、故障矩阵及三个实物摘要](14-sync.md)详细实物、耗时和退出码保存在 `backend/.cache/architecture-evidence/foundation-review/14/crash-rollback.txt`。

另用真实独立角色及固定历史 int32/int64 业务键验证，空库 status 没有创建集合，未配置搜索写端时任务拒绝启动；公开和归档两类记录无需 HTTP 重试即可修复。修复后再次注入迟到的远端状态变化，连续库存仍然收敛。原有请求取消与即时补偿的关联日志测试通过；Windows amd64、Linux amd64 和 Linux arm64 的依赖闭包均核对了五个选集。[跨发行回归](../../../../backend/tests/compat/video_repair_release_test.go) · [请求关联](../../../../backend/tests/compat/video_reconciliation_test.go) · [依赖闭包](../../../../backend/tests/arch/closure_test.go) · [全景](../panorama.md)
