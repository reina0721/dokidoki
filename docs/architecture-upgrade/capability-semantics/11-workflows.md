# 跨进程业务链与存储等价条件

[总览](README.md) · [业务叶所有权](03-domain-ledger.md) · [单池与事务](04-database-design.md) · [HTTP 判据](06-http-compat.md) · [分层验收](08-rollout-gates.md)

下表给出同一次业务请求在响应、数据库、外部服务或后台任务间必须同时成立的事实。实施时按受影响的行选择输入。存储使用现有副本集，上游使用本服务实际的协议适配和仓内可控对端。

| 业务链与裁决 | 输入、可见结果与持久事实 | 恢复与回退见证 |
|---|---|---|
| 身份注册与撤权 · 保持现状 | 注册在同一事务发 UID、核销邀请码、建账号并初始化资料及设置。资料初始化注入失败后重新注册，计数器和邀请码均可复用。Cookie 只随相应的响应分支签发。 | 用两实例分别旋转 token 与写票，按相同账户争用判定；旧 UID 记录不能被携带其他 UUID 的调用认领。[注册回调](../../../backend/extensions/domains/identity/accounts/internal/registration/transaction.go#L14) · [序号回滚](../../../backend/extensions/domains/identity/accounts/internal/store/uid_sequence_test.go#L14) · [会话互斥](../../../backend/extensions/domains/identity/accounts/internal/store/session_lock.go#L30) · [投票事务](../../../backend/extensions/domains/video/votes/internal/persistence/change.go#L29) |
| 审核、投影及索引恢复 · 局部重构 | HTTP 审核在业务回调内先取得 fence，独立登记 generation，再同步请求远端。错误须进入原响应和审计分支。嵌套事务由最外层拥有者决定何时可确认。 | 在远端实际收到请求后中断，分别启动 ops 和 worker；前者报告积压，后者从权威内容恢复。抢占后旧 token 不能结束新一代工作。[审核](../../../backend/extensions/domains/video/videos/internal/publication/review.go#L45) · [工作者](../../../backend/extensions/domains/video/videos/internal/indexworker/worker.go#L151) · [恢复验收](../../../backend/tests/compat/video_repair_release_test.go#L25) |
| 媒体签发、引用与盘点 · 局部重构 | 图像签名前已独立提交预约；业务修改头像、封面时在原业务事务中登记引用。按实体与槽位更新；同一对象被多个槽使用、归属不匹配、历史 URL 和默认头像均有既有分类。 | 切断签发确认、回滚资料写入，再由维护命令盘点；对照预约状态、引用和各类计数。仅观察成功 HTTP 响应无法判定三者一致。[两种写入范围](../../../backend/extensions/domains/library/assets/internal/mongo/journal.go#L24) · [盘点](../../../backend/extensions/domains/library/assets/internal/mongo/report.go#L76) · [完整链夹具](../../../backend/tests/compat/asset_lifecycle_test.go#L26) |
| 关注、群组与动态 · 局部重构 | 分别使用空作者集、无匹配视频、有视频但缺作者资料、同一作者多份资料。保留按群组或关注来源鉴权，候选计数、取窗口、展开资料、页内排序各自在原位置生效。 | 以同一批种子对照总数及有序行；离线迁移不能由每张卡逐一回查资料来通过结果比对。屏蔽和隐藏用于其现有消费路径，feed 本身按所选作者与待审状态筛选。[作者选择](../../../backend/extensions/domains/community/feed/internal/content/query.go#L47) · [聚合顺序](../../../backend/extensions/domains/community/feedmongo/internal/store/page.go#L46) · [缺资料实体](../../../backend/tests/compat/content_wire_test.go#L113) |
| 观看确认与互动 · 保持现状 | 同一本地日内并发观看共享可确认的持久事实。日边界和已有会话上下文走各自分支。重复旧数据或写入确认丢失时，仍须能证明每个调用的结果。 | 比较逐个 HTTP 响应、观看行和浏览历史；关闭时由 host 排空。投票另验取消、反向票、账户撤权的事务结果。[按本地日与监督](../../../backend/extensions/domains/library/history/internal/watch/buffer.go#L43) · [确认及旧重复行](../../../backend/extensions/domains/library/history/internal/store/watch.go) · [实测路径](../../../backend/tests/compat/watch_confirmation_test.go#L88) |
| 维护、审计与邮件收据 · 增量补齐 | 维护续用有版本的动作、检查点和服务器租约。审计写方用有界窗口取得持久收据；仅在目标确认后删除本地记录。邮件必须先独立提交预约才可联系上游。 | 在审计目标已确认但本地仍有记录处重启，对照单个审计事实。邮件已发但确认丢失时用只管收据的命令处置；用未来截止时间触发运行阶段失败，观察空 stdout、退出 1 及安全 stderr。[围栏](../../../backend/extensions/system/mongomaintenance/internal/migrations/ledger.go#L123) · [重放](../../../backend/extensions/system/auditstore/internal/ledger/replay.go#L9) · [发信前预约](../../../backend/extensions/domains/identity/verification/internal/mongo/challenge/reserve.go) · [收据命令](../../../backend/extensions/domains/identity/verification/internal/deliveryops/ops.go#L111) |

## 将来评估关系型存储的证据门槛

**全景预留。** 只有实际提出替换引擎才进入实现。下面是对现有契约的反例推演，当前六发行、测试夹具和依赖均无需第二套引擎。

| 约束 | 将来候选实现需要给出的等价证明 |
|---|---|
| 键与序列 | UID 回滚重用；KVID 为正且最多 53 位、跳过八个保留号，缺计数器按旧行为失败；评论楼层按视频从活动和归档两侧取高水位。可用事务内加锁的计数记录，分别验证竞争首次创建和回滚。保留历史 24 位文本及确定性摘要的字节，物理主键单独决定。[KVID 分配](../../../backend/extensions/domains/video/videos/internal/persistence/sequence.go#L12) · [楼层恢复](../../../backend/extensions/domains/video/comments/internal/persistence/floor.go#L15) · [确定性摘要](../../../backend/contracts/infra/naturalkey/digest.go) |
| 有序嵌套与可选字段 | 分P、标签多语言别名等可按父键和序号存储，稀疏历史属性需显式区分缺失、null、空数组与实际值；时间统一到原字段精度，标识及索引比较保持现有二进制语义。HTTP 层负责输出字段排列。样本含空字符串、零和 false，比较持久结构与线上实体。[分P及标签顺序](../../../backend/extensions/domains/video/videos/internal/persistence/upload_document_test.go#L39) · [读投影](../../../backend/extensions/domains/video/videos/internal/persistence/read_document_test.go#L67) |
| 原子性与故障 | 嵌套同一宿主事务时复用事务并保留外层提交权。会话锁、业务记录、资产引用按固定顺序争用；对死锁或冲突只在该用例可重放边界重试，提交未决单独核实。用上表注册、审核及收据三条链验证，尤其保留同步上游调用的可观察时点。[当前事务传播](../../../backend/extensions/system/mongo/internal/session/transaction.go#L16) · [故障分类设计](04-database-design.md) |
| 组合读与切回 | 以一次一致性视图完成关联与计数，先圈定候选窗口再按原规则展开与排序。基线对同值或无显式排序的选择若依赖旧存储顺序，应使用真实数据双读对账，发布前明确定义稳定依据。切换需证明全量回灌、增量追平、关键聚合与收据对账、旧制品回读以及外部副作用去重；尚无生产切换需求时只保留这些验收条件。[物理投影](../../../backend/extensions/domains/community/feedmongo/internal/store/page.go#L53) · [兼容对照](06-http-compat.md) |
