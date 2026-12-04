# 五个进程如何共用一套业务语义

[专题总览](00-index.md) · [具名绑定](08-internal-matrix.md) · [各域端口](03-domain-ports.md) · [事务与联合查询](04-relational-equivalence.md) · [实施与验收](10-batches-and-gates.md)

每个场景跑两次。一组由已发布形态的 Mongo 副本集持久化，一组用独立的文件型关系数据库；两边都通过工作负载的真实 main、生产路由/作业、现有策略、纯业务用例和具名仓储。可控替身位于远端协议服务器，真实收发字节、保存外部状态，可模拟断连接受或延迟完成。验证者单独打开只读连接，与响应、队列、远端状态核对；跨进程共享数据库文件/服务和正确的逻辑目标身份。每组独立的工作目录、票据、时钟及数据快照保证可重复，避免两路向同一真实供应商重复投递。

## 共同的运行路径

1. `cmd/server` 收信号，serverfull 调 `assemble.Build` 后 `host.New/Start/Wait/Stop`。四个运维入口选各自的静态 catalog；一次性作业经 `RunOnce`，索引 worker 经 `Supervise`。`minimal` 是零单元装配对照。替代验证使用相同 Run 行为和同一信号/退出码，一个隔离工作目录内按负载替换静态 catalog 后编译五个同名二进制。正式 profile 名和对外命令名都不需要 runtime 开关。[server](../../../backend/cmd/server/main.go#L12) · [完整 Run](../../../backend/extensions/catalog/serverfull/run.go#L22) · [job](../../../backend/extensions/assemble/job.go#L14)
2. Build 校验清单/major/显式提供者、配置、贡献 ID 和端点类型并封存 Scope；它不打开数据库。Init 按依赖先开池、登记关闭、预备本负载确实需要的对象；Start 再调监听或受监督工作。每次实际成功取得资源后立即以 owner 登记，登记失败须本地关闭；失败逆序回收。Quiesce 先挡新请求、停止领工、排空在途任务；未退出的依赖者会让宿主记录 retained，禁止先释放仍在使用的上游。[Build](../../../backend/extensions/assemble/start.go#L178) · [资源登记](../../../backend/kernel/host/resources.go#L20) · [逆序与保留](../../../backend/kernel/host/drain.go#L83)
3. 路由分派生成 operation 和 correlation，实际 handler、准入、事务、所有仓储/上游沿用 `r.Context()`。任务由 host 的 TaskScope 派生独立 operation，账本持久保存请求关联而不保存 context/凭证。同步回执若在客户端已断开时仍须落账，仅该动作使用有边界的独立时限，宿主追踪后台存活，注销或超时不误报正向确认。[分派](../../../backend/extensions/system/http/internal/router/build.go#L85) · [任务监督](../../../backend/kernel/host/supervisor.go#L51) · [审计的 2 秒窗口](../../../backend/extensions/platform/audit/extension.go#L66)

## 场景 A　身份、会话、权限与邮件收据

以独立的成功和未决两组邮件挑战、一个未占用邀请码开始。先经验证码 HTTP 触发预留与邮件适配，检查已提交的预留/收据对独立进程可见；伪远端接受后丢应答，`mail-delivery-ops` 用只读身份列出未决项，再换有收据更新权限的凭据按修订号条件确认（只读凭据必须失败）。重启、重复确认、错误修订均不得造成多发。远端拒绝和未知两种发送失败都按原 CAS 有条件恢复，替代实现也须区分被更新挑战超越与真实恢复；收据列表不得带邮件正文/验证码。[发送与补偿](../../../backend/extensions/domains/identity/verification/internal/email/delivery.go#L48) · [收据 CAS](../../../backend/extensions/domains/identity/verification/internal/mongo/statement/ledger.go#L87) · [CLI 最小权限](../../../backend/tests/compat/mail_delivery_ops_test.go#L26)

另起正常已受理的挑战用于注册。注册先做输入、来源、配额、哈希位置预留、验证码核验、随机凭证；验证码校验发生在后续注册事务之前。`Within` 内给出 UID、原子占用邀请码、插账号、初始化资料和设置。成功后按已提交数据核五个 Cookie。用两个并发注册抢同一码；在插账号后、资料初始化前打断，整组写要回滚。模拟 COMMIT 已生效而应答丢失，由稳定业务标识查真值，审计 unconfirmed；不自动重复扣验证码/调用外部发件。[注册顺序](../../../backend/extensions/domains/identity/accounts/internal/registration/register.go#L61) · [事务](../../../backend/extensions/domains/identity/accounts/internal/registration/transaction.go#L12) · [跨表持久断言](../../../backend/tests/compat/identity_wire_test.go#L62)

再登录、授角色/路径、访问管理和签发操作、撤角色或注销、旧令牌重试。用屏障让写者停在 session 锁点，同时撤权/轮换；区分权限检查早于请求、事务内会话重检、已提交先后次序三种事实。撤权已提交后开启的新请求必须拒绝；跨越轮换的投票按串行顺序解释；相应操作的审计 outcome 从实际匹配数和提交结果得出。[RBAC 开通与撤权](../../../backend/tests/compat/identity_wire_test.go#L158) · [会话锁](../../../backend/extensions/domains/identity/accounts/internal/store/session_lock.go#L30)

## 场景 B　投稿、审核、删除与索引恢复

经 /video/upload 读取标签快照、核实投稿人、事务内发 KVID、存分 P/待审视频及媒体引用，待审不得进入公开详情/搜索。审核后台的历史要求是上游索引失败能使业务审核失败/回滚。目前 `ChangeIndex` 在业务事务回调内调用外部 publish/delete，且 `Intent` 独立留底。推荐维持同步对外语义，迁移为三段：短事务记有序意图及需校验的业务修订／身份；事务外执行有代际的幂等投影；短事务再锁定、校验会话与权威版本、原子提交发布或归档及引用，并确认该代。若代际不匹配、上游失败、取消或提交未决，保持原有失败/未确认投影，留下可恢复项。后台按**已提交业务真值**修复，不能替用户完成尚未获准提交的审核。待审时即使搜索端短暂可查，API 仍要回查可见性。旧 Go 嵌入在外层事务未决时已经看见外呼并得到 Reviewed，外层回滚后才补偿；该 ABI 的两种处置及取舍单列在关系等价设计，不复用普通 HTTP 三段流程。[审核回调](../../../backend/extensions/domains/video/videos/internal/publication/review.go#L57) · [事务内存储与引用](../../../backend/extensions/domains/video/videos/internal/persistence/moderation.go#L46) · [嵌入语义与竞态](../../../backend/extensions/domains/video/videos/internal/publication/durable_review_test.go)

令远端在写入后停回包、杀 server、重启 worker，另启 ops 检查 waiting/running/manual 与历史 inventory。按同一 KVID 插入新一代删除，延迟旧 publish 返回；旧 lease/token 不得确认新代。对无法在远端拒绝迟到请求的实现，保留脏标记、回读取证与周期性重投，直到这些已知 KVID 的权威数据和远端投影一致。当前 inventory 扫 live、archive 与已有工作项，远端独有且本地全无记录的文档只能通过提供者端枚举对账或重建索引并切别名来发现和清理；外部阻塞无法给出硬时限时不能宣告已收敛。验证上游明确失败时同步业务结果、公开可见时刻、解除 session 锁后的撤权竞态、归档幂等、同代任务不会被陈旧回执结清；跨轮允许清洁项重新入队纠偏。[领取和 CAS](../../../backend/extensions/domains/video/videos/internal/persistence/indexrepair/claim.go#L17) · [worker](../../../backend/extensions/domains/video/videos/internal/indexworker/worker.go#L44) · [现有跨进程基线](../../../backend/tests/compat/video_repair_release_test.go#L25)

## 场景 C　媒体签发、真实上传、引用与孤儿盘点

头像/封面/分组封面先校验准入和权限，由资产用例决定对象键/归属/时效，持久化预约，再请求图片签名，只在记录签发结果后返回既有票据。客户端把字节发送到票据指定的数据端；视频另走 TUS 创建、取 Location、断线后查询偏移、继续上传。校验数据端长度、摘要及客户端可见的完成头。签名 URL 和客户端给的媒体 ID 均不足以证明对象归属。模拟外呼成功后本地确认失败、上传成功但用户未提交、引用事务回滚或资源更换。[图片](../../../backend/extensions/domains/library/assets/internal/issue/images.go#L27) · [视频](../../../backend/extensions/domains/library/assets/internal/issue/stream.go#L26) · [真实数据通道测试](../../../backend/tests/compat/asset_transfer_capacity_test.go#L22)

用头像写资料、封面改分组、分 P 投稿、审核与归档走实体所有者的事务，同事务写 attach/mark/detach。随后启动 data-maintenance 的显式 assets 报告，按三叶提供的只读游标每页至多 128 条对账。已追踪、仅预约、过期、历史无跟踪/媒体无法证明依归等按真实报告类别核实；孤儿候选仅报告。只读运行前后业务行、索引和票据不能变化。[显式盘点](../../../backend/extensions/domains/library/assets/internal/mongo/report.go#L74) · [页边界](../../../backend/contracts/infra/media/reference.go#L25) · [头像闭环](../../../backend/tests/compat/asset_lifecycle_test.go#L26)

## 场景 D　屏蔽、关注、分组与动态页

设读者 A、公开作者 B、缺资料作者 C、私密列表、待审视频和分组；录入正反向 block/hide、正则/关键词及标签规则。经真实路由创建/撤销关系、写屏蔽、分组增删，再读关系页、feed、评论/弹幕与视频列表。各路由按自己的可见性规则：feed 由会话及 following/group 求作者，再取公开视频；当前 feed 页并无统一的内容屏蔽参数，不能把其他接口的规则推广过来。评论/弹幕等声明了过滤的端口才把对应谓词下推到 count/page 前。同一快照核对全部字段及空页形状、跨页窗口和反向屏蔽注记；禁止逐行回调作者服务。[feed 实际调用](../../../backend/extensions/domains/community/feed/internal/content/query.go#L47) · [关系变化的混合依赖](../../../backend/extensions/domains/community/relationships/extension.json#L33) · [窗口与 join](../../../backend/extensions/domains/community/feedmongo/internal/store/page.go#L51)

断开资料源、移除 feedmongo 实现、分别换入关系组合读适配。缺资料已知金样是两条候选仅一张卡；只有缺资料的候选可返回 count=1、content=[]。还要比较没有关注时 isLonely 为对象、有关注但缺资料时为 false。对重复作者、并列时间、输入 page=0/负数及同一时点不同组做对照。审批、删除、屏蔽变化后列表不可通过缓存暴露原来可见的行。[缺资料线协议](../../../backend/tests/compat/content_wire_test.go#L118) · [现有删叶实验](../../../backend/tests/arch/feed_reader_replacement_test.go#L152)

## 场景 E　详情、观看、进度与互动

同一视频发并发详情请求，同时正常登录、轮换 token 和手动回退播放进度。公共视频投影可按修订共享，每个访问者单独确认会话、计算关注和投票；只有满足当前条件的观看事实可按 (UUID,UID,KVID,本地日窗口) 合并。明示 merge 的 anchor 不能被较晚的一次详情触摸覆盖。历史范围查询含次日零点；合并层专门绕开边界，关系实现需覆盖午夜与时区/夏令时。外层事务内的会话需使用自己的视图；租约失效、满队列、取消、重复历史行与未确认写均不得伪造“已观看”。[详情](../../../backend/extensions/domains/video/videos/internal/read/detail.go#L56) · [窗口与容量](../../../backend/extensions/domains/library/history/internal/watch/buffer.go#L28) · [持久确认](../../../backend/extensions/domains/library/history/internal/store/watch.go#L38) · [显式进度回退](../../../backend/tests/compat/watch_confirmation_test.go#L88)

继续并发进行正/反票、取消、评论楼层与弹幕写。视频投票用例在同一事务重检 session，持久适配只管自己的事实；评论投票目前先验账户，再锁评论修订，不把它的并发承诺提升为视频投票的强度。历史 UID-only 票和 UUID 已绑定到其他人的行分别播种；重复同向票不刷新原始投票时间，反向票逻辑失效，结果数与已提交状态一致。检查楼层计数器被删后的恢复、嵌套标签/署名的 null/空字段。量化每页语句数随行数斜率为零（固定批窗口内）、缓存/观看缓冲只共享允许的字段；SIGTERM 后已确认工作仍可读。[历史票合并](../../../backend/extensions/domains/video/votes/internal/persistence/change.go#L35) · [楼层](../../../backend/extensions/domains/video/comments/internal/persistence/floor.go#L21) · [缓存模式](../../../backend/tests/compat/video_detail_revision_test.go#L111)

## 场景 F　离线巡检、断点修复、审计补投

在同一测试谱系里制造业务操作和旧高水位缺口。依次执行 inspect、plan、apply、verify、retention。只读模式在只读账号/只读文件上跑，校验没有隐式 DDL/checkpoint；apply 与并行分配器争用，在一页提交前/后停进程。每页业务改动、前进游标、计数与租约验证属于同一事务，第二个进程只能从已提交进度恢复；定义摘要、owner 或源谱系不兼容须显式失败。verify 重新扫描，输出与 CLI 表对应。一次性作业完毕应退出。[现运行器](../../../backend/extensions/system/mongomaintenance/internal/migrations/run.go#L69) · [连续性](../../../backend/contracts/infra/maintenance/repair.go#L60) · [实际命令门禁](../../../backend/tests/compat/maintenance_command_test.go#L21)

以注册/撤权/审核产生真实审计事实，断开远端落盘端并保留本地 journal，然后断电式退出、恢复相同目标身份、重放并核验一次；同 ID 不同事实需报冲突，旧事实的时间比较按存储规格。测试本地队列满、fsync 未知、远端已写回执丢失、确认和清理之间崩溃、审计禁用时私控不可启用。读取审计事实的凭据与业务、索引和运维权限独立。交付三份证据：匿名脱敏事实和请求关联、journal 已排空或有明确未决、host 逆序资源记录/退出码。[真实 HTTPS 审计](../../../backend/tests/compat/audit_wire_test.go#L36) · [有界单写者](../../../backend/extensions/system/auditstore/internal/ledger/submit.go#L17) · [补投](../../../backend/extensions/system/auditstore/internal/ledger/replay.go#L9)

以上均为待实施的双路径场景。当前源码里存在的 Mongo 测试及分叶替换夹具提供初始断言；同一替代主库贯穿五个负载、回执/队列跨重启可验证后，才可签这一项验收。[实施门禁和复现命令](10-batches-and-gates.md)
