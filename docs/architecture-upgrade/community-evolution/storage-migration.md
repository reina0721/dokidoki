# 换库的编译边界、事务组与回切水位

[专题总览](README.md) · [四象限与公共协议](boundaries.md) · [逐域仓储账本](domain-storage.md) · [分批实施](rollout.md) · [替换验收](gates.md)

本轮可先用现有 Mongo 与一个真实读用例验证端口和删除边界。第二种生产存储属于**全景预留**。未来关系库选定后，按同一数据语义实现 PostgreSQL 或 MySQL 的薄适配，池、驱动事务、错误分类、隔离级别与迁移工具各自验证。把驱动句柄装进通用 Database，或让用例提交 SQL/BSON 片段，无法完成下述替换实验。

## 先证明可以拿走 Mongo 源文件

**局部重构。** 当前选择粒度是单元，Go 编译粒度是包。feed 的注册函数直接 import 私有 store，公开别名也取自该包；store 的 Database 方法返回原生句柄，Videos、Profiles 返回管线与 BSON。只在 manifest 取消 mongo 单元、增加一个 SQL provider，仍会因 feed 根包的直接 import 把旧 store 和 Mongo 驱动编进来。把两个 Bind 分到同一包的不同普通 Go 文件同样如此。测试必须区分“启动不连库”“候选未选择”“删除源码后还能构建”。[feed 注册](../../../backend/extensions/domains/community/feed/extension.go) · [查询实现](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/internal/store/page.go) · [发现边界](../../../backend/tools/extcatalog/internal/scan/discover.go) · [编译闭包](../../../backend/tests/arch/closure_test.go)

| 实际需要 | 最少的可编译切法与成本 |
|---|---|
| 一个用例仍只有 Mongo 消费者 | 先把用例输入改为本叶私有的语义查询/命令，thin register 显式交付已构造实现，驱动查询归私有持久化。这里能证明用例可移植，还不能证明整个叶可脱离 Mongo。纯计算叶和无 DB 业务无需仓储。 |
| 一个查询须独立删去旧适配，或一进程须并存两种提供者 | 原业务叶只注册用例和语义端口；单独可选择的适配叶（仍在已有四象限及业务大类）提供该读模型或命令的具名能力，依赖 system 的真实 Mongo/SQL 资源。各选集明确 provider，两个适配可同时用于影子或迁移。业务叶根及其 api 全部去掉驱动 import、别名和实际驱动构造路径。分到不同叶时两边不互引 private 或 api；用可结构赋值的窄方法与相同标量/公开结构值（必要时中立 struct alias）表达结果，由生成包编译验证。不能把两个分别定义的同名 Go DTO 当成同一返回类型；如果必须共享叶内私有类型，采用下一行的同叶切法。按真实读模型/事务组选择，没有每域创建两套适配叶的要求。 |
| 同一所有者需保留带私有 DTO 的深模块，且只交付互斥的不同二进制 | 让中立入口与用例处在无条件文件，把仅导入 Mongo 或仅导入 SQL 的 register/构造、types 和原生 setup 放入**受互斥构建条件约束**的本叶入口文件及相应私有包，按实际 profile + tags 生成并检查。未选实现的任何无条件别名、方法集、测试依赖都可能把旧包带回。当前 scanner 能处理文件条件/符号变体，但 manifest 的 build 是叶级，不能凭一条普通单元声明就按 tag 变出另一组 requires。两目标若需要不同清单/原生能力拓扑，优先用独立提供者叶或先以真实双目标 fixture 扩展生成支持；不可让业务入口同时硬依赖两种句柄。此法需维护目标矩阵，不能让同一进程靠运行期字符串随时切库。 |

四象限归位保持一致。system/mongo 与将来的 system SQL 宿主拥有原生池、事务执行与唯一关闭者，提供者如实标明 native 类型，只有持久化适配借用。domains 拥有语义端口、状态裁决、提交边界和专用读模型。integrations 管搜索、媒体等外部协议；platform 不持有具体连接对象。业务读取像 `Content(ctx, authors, page, size) → total, rows, err`，每个 row 的可选字段及缺失含义以旧 wire 明定。写侧像“认领有效邀请码并初始化账户资料”或“持有效会话记录这次投票”；具体是否一条 SQL/多次 Mongo 更新由适配决定。公共 `Within(ctx, fn)` 保留同步回调，每个持久化动作均使用传入的准确 tx ctx；ctx 不提供查服务表、换库或导出原生句柄的接口。[事务协议](../../../backend/contracts/infra/transaction/transaction.go) · [Mongo 复用同客户端会话](../../../backend/extensions/system/mongo/internal/session/transaction.go)

## 按一个可确认的效果划迁移单元

| 真实链与裁决 | 必须等价的事务、读取或外部确认 |
|---|---|
| 账号注册，**保持现状**的原子边界 | 同一 Within 回调内依次 NextUID、Claim 邀请、InsertAccount、Profiles.Seed。测试在每一项后失败，验证邀请码、取号和账号/资料可见的提交效果，与旧事务完全一致。跨数据库的两个“本地事务”没有共同提交点；依赖同一写主的整个事务组一起迁移，或者先留在 Mongo。注册前已有的证明消耗等外部步骤按旧用例顺序验，不能被迁移工具重放。[注册事务](../../../backend/extensions/domains/identity/accounts/internal/registration/transaction.go) · [注册用例](../../../backend/extensions/domains/identity/accounts/internal/registration/register.go) |
| 会话锁与投票/互动，**局部重构**窄口 | 当前 LockSession 必须在事务内，用 UUID+token 修改 user-auths 的 _blockWriteLock，与凭据轮换冲突，读 UID，最后 restore 原值或恢复字段缺失。SQL 可采用同库行锁/版本 CAS 及事务内复核，须证明两个实例中改密或撤销 token 与投票争用时，至多产生一份获授权的效果。严守未知用户、无有效会话、数据/依赖错误的独立分类。热锁不可用异步授权投影代替。[会话锁](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/session_lock.go) · [投票变更](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/votes/internal/persistence/change.go) |
| 验证码投递，**保持现状**的提交先行 | ReserveDelivery 拒绝加入已在运行的外层事务；挑战代际与投递收据同事务落地后才可尝试 SMTP。迁移只复制挑战与收据终态，不补发邮件。成功、明确未发送、对端可能已接收、restore 不再匹配各自可核查；同一请求的外部效果次数与旧版核对，收据巡检持续可用。[预留](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/challenge/reserve.go) · [投递](../../../backend/extensions/domains/identity/verification/internal/email/send.go) · [运维发行](../../../backend/extensions/catalog/maildeliveryops/profile.json) |
| 视频审批/删除、搜索索引，**局部重构**原生细节 | 当前 ChangeIndex 回调内有 Fence、独立提交的 Intent 代际和同步外部索引；仅拥有外层提交者能 Confirm，未确认或失败有 Recheck/reconcile。这是当前消费者的实际副作用，不可在影子或复制端二次写 ES；不能用“所有外部副作用均在事务外”描述现状。新库恢复工具要识别历史代际、归档和 worker 未决记录。若拟改为纯异步 outbox 改变同步响应/错误和可见性，另立接口决策；保留单写主时可先原样适配。[审批](../../../backend/extensions/domains/video/videos/internal/publication/review.go) · [账本协议](../../../backend/extensions/domains/video/videos/internal/publication/prepare.go) · [工作进程恢复](../../../backend/tests/compat/video_repair_release_test.go) |
| 跨域聚合/分页，**重新设计**返回存储管线的接口 | feed 的 count 来自匹配候选，rows 先 skip/limit 后 unwind 资料、再页内排序。缺作者、重复资料或相同排序键都可能改变页长与成员。SQL 可在一份一致视图内先形成候选页，再联接、页内排序，并独立统计候选数。若原查询没有定义全局前序，不可把新 SQL 的任意物理行序当作严格兼容；先采两端同一快照证明可复现，无法证明时继续旧读或另行批准稳定排序改动。跨库只能使用经过水位验证的同一代读模型或回源原主整条查询，禁止一页里拼两个互不一致的快照。[feed 管线](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/internal/store/page.go) · [首页排序金样](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/read_test.go) |

对账必须按语义归一化，保留旧字段不存在、显式 null、false、零、空数组/对象的区别；二进制 simple collation、历史大小写 ID/重复值、毫秒边界、旧整数与浮点、ObjectID 对外表示、嵌入数组身份与次序各单列 fixture。主库读、允许副本读与事务 snapshot 不得在 SQL 适配中混为一种读一致性。KVID 跳过保留号且在 JS 安全整数内；评论楼层会从活表与被删记录恢复高水位。SQL identity/autoincrement、空洞、回滚后序列是否消费或 collation 的环境缺省不能作为兼容证明。以原用例要求决定每个逻辑序列。[发号](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/sequence.go) · [楼层](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/floor.go) · [嵌入数据](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/upload_document.go)

## 单写主、双份数据与可逆切流

**全景预留。** 初始读模型通过无驱动冷构建，已选定一个具名事务组、覆盖全部 writer/修复工具、有隔离的第二宿主和可量化的回退窗口后立项。部署方给出峰值写速率、复制时延上限、回读路由 SLA、RPO/RTO 与对账窗口。以下是工程建议，不是已完成的跨库或生产压测。

1. **安装复制证据。** 来源库是唯一权威 writer。业务事实与该事务组的 outbox 在同一持久事务内提交，内容包含不可复用的事务/操作 ID、业务键、单调实体版本、事务内序、目标 schema 版本及删除墓碑。选择数据库可证明的提交游标/日志位置或事务组有序流水；递增取号时刻与真实 commit 顺序可能不同，不能当作无缺口水位。若有旧二进制、维护命令或直接写者不能产出 outbox，建立覆盖全部提交的可靠 CDC，或停旧 writer 并核验最后一笔，覆盖不全禁止切换。应用同步调用两库的两次 insert 会留下单边成功，不能作为成功确认点。
2. **快照、回填、追赶。** 先确保增量日志从 W0 保留，再记录与 W0 严格对应的一致快照，小批限速回填而不阻塞主写。若源环境无法获得匹配的一致视图，用可验证的短暂停写窗口定位切点。消费 W0 之后的增量并持续记录水位；旧快照不得覆盖已经到达的新版或墓碑。目标把完整来源事务组、事件去重与持久消费进度放在同一事务提交，遇重复检测 payload 摘要，乱序缺代阻塞/重拉，禁止只跳过错误并宣布追平。复制器由独立选集监督，定界队列、有限重试和人工隔离，跨崩溃按最后一次已确认水位恢复。
3. **对账与影子。** 在同一已确认水位比较每组主键个数、规范化字段摘要、缺失/重复清单、墓碑及业务不变量，再由真实请求拿候选 **只读** 结果对照原 HTTP 原始响应；时间/随机/会话及对象版本固定。GET 详情有两类历史写，仅权威路径执行。不能把副本落后当业务差异，也不得忽略越权、丢已确认写和错计数。建议两次全量对账零未解释差异，覆盖至少一次高峰、重启并接续；持续两个 15 分钟目标负载窗口复制延迟 p99 在批准预算内、无未修复断档、实测追赶速率大于峰值到达速率。加压记录两库池、写耗时与日志保留空间。
4. **读切换与写主栅栏。** 先将一组独立读模型少量切读。遇 read-your-writes、授权或需要读到至少 W 的请求，候选水位达不到时按整次操作回权威库。写主切换前停止旧端接新事务、等待在途结束，封住旧二进制/工作者/维护写凭据，记录终态 Wf；复核候选已完整应用 Wf。按单一权威控制记录提升 epoch，检查每笔受控业务提交都以当前 epoch 和写权限为前提，再开放目标 writer；持过期 epoch 的旧进程即使网络恢复也必须实际被拒绝。不能改旧程序以验 fence 的路径，应先撤销其写权限/关闭连接并实测写入失败。任一时刻只能有一方具备权威写能力，中断时允许短时零主。
5. **可回切窗口。** 候选开始接真实写之前，先准备候选→旧库的日志、映射及幂等回放并做演练。以 origin/epoch 防正反循环，保留旧 schema 可读表示、执行器及足够长的日志。回切再次封候选主、排空、记 Wb、验旧端追平 Wb、升新 epoch 后才开旧写。目标专有字段或不可逆操作不能映回旧系统时，不得继续宣传无损即时回切；停在只读/隔离状态，使用从受控备份恢复后的事件补放或已批准的前向修复。最后才退役旧主、旧凭据与旧适配。每一步写清谁确认、哪一笔为终态及哪个实物仍可处理未决工作。[回切规程](gates.md)

## 两套物理实验分别验什么

| 实验 | 正例、反例与停止条件 |
|---|---|
| 本轮替换一个读模型 | 在临时 checkout 为无驱动候选 profile 选一份字段可区分的真实 fixture provider，只保留该用例需要的叶；从命令入口实际读出资料缺失/筛选前后/空页等结果。然后物理取走旧 native setup 与适配源码并清冷缓存，重新 generate/check、编译、运行。`go list -deps` 与实物中都须没有被删的旧包；若目标承诺无 Mongo，则驱动模块也必须退出该闭包。先在旧版证明依赖确实存在。保留其它 Mongo 业务的 full 只能证明该读模型已改用新提供者，不能证明整站已无 Mongo。让同叶根残留一次 alias/import 作失败反例。[闭包检查](../../../backend/tests/arch/closure_test.go) · [固定消费链](domain-storage.md) |
| 启动关系库后的真替换 | 同一 HTTP/用例/跨叶 API 源码编两种选择，分别 Ping 并在隔离的真实 Mongo 副本集、目标 SQL 上提交、回滚、读后写、并发撤权/投票，检查旧 wire 和持久终态。注入快照中写入/删除、丢 ACK、乱序重放、复制器强杀、晚到旧 epoch、长事务拖延切点、切后写入再回切。每个已确认事务只生效一次，旧主封存后的新写为零，切回后无漏写、无双发 SMTP/ES。候选 SQL 检查其真实约束、隔离级别、执行计划、扫描与连接预算；双数据库须能各自运行而不带另一方驱动。未满足者仅获准继续影子读。 |
| 供应商替换 | 选图片三个现有中立能力中的一个、再选视频创建或索引验证外部错误。独立 profile 替换 integrations provider，物理删除旧 SDK/适配，模拟断连、取消、成功响应丢失，真实消费者发一次请求。启用第二供应商时在隔离租户验证签发/续传、可信完成、重放和播放，固定网页读取 stream-media-id 并拼 MPD 的路径必须能工作，保留旧上传对象及回调直到 expire/结算。搜索候选另验结果排序、同步写确认及恢复。域内状态和公开能力零厂商改动，适配/config/CDN 与旧客户端兼容成本须分别记录；协议替身只证明消费端边界。[供应商边界](boundaries.md) · [媒体迁移](media.md) · [出站替换实验](../../../backend/tests/arch/p2_outbound_test.go) |

本轮只提交设计。适配代码、索引、DDL、复制 worker、SQL 驱动和双库 profile 均随第一个受验的真实消费链实施；验收需同时给出编译闭包、运行行为、持久终态与切回记录。
