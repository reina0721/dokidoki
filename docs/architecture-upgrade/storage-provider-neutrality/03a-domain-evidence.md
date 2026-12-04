# 业务源码底账：原生接触、组合读与能力探测

[业务叶逐项裁决](03-domain-ports.md) · [关系型等价规则](04-relational-equivalence.md) · [专题总览](00-index.md)

以仓库 `b5b21ea320bf` 的每个 `backend/extensions/domains/*/*/extension.json` 确定边界，递归检查非 `*_test.go` 且不在 `testdata` 的 Go 文件。结果为 22 个物理叶、480 个文件，其中 147 个文件直接引用 Go Mongo 驱动。统计包括挂构建标签的文件。原生 DDL、BSON codec、事务 CAS 归薄适配可保留；归属、提交边界与可观察代价按[逐叶裁决](03-domain-ports.md)判定。逐个导入的路径及行号只在[驱动导入底账](01e-driver-imports.md)维护。根包导出与清单跨界另见[根类型](01d-native-types.md)和[清单底账](01a-manifest-edges.md)。

| 组 | 叶（直接导入驱动的文件数 / 生产 Go 文件数） |
|---|---|
| identity | accounts 15/44、avatars 0/3、invitations 6/17、profiles 14/37、rbac 11/35、verification 15/52 |
| community | blocking 10/30、feed 0/5、feedgroups 5/21、feedmongo 1/3、relationships 4/13 |
| library | assets 2/7、favorites 6/15、history 6/18 |
| video | comments 12/35、danmaku 2/18、tags 7/16、videos 26/79、votes 5/18 |
| site | greeting 0/2、probes 0/4、stagingsecrets 0/8 |

## 原生连接与计数的位置

下表逐文件列出上述源码中出现 `"$lookup"` 或 `"$facet"` 字面量的位置；函数动态拼出的表名另外追到其调用方，不能拿本表替代语义阅读。例如 RBAC 的两个默认账号查询从 `roleSource` 取硬编码账号表，profiles 的 `NewProfileReads` 把本叶内置 join 源同时塞给 Accounts/Invitations；videos 的首页是先限制到 100 再 unwind 作者和排序。这三处不靠 import 邻叶也能偷读其物理布局。[账号源](../../../backend/extensions/domains/identity/rbac/internal/store/subjects.go#L21-L29) · [自己安装其他域的投影](../../../backend/extensions/domains/identity/profiles/internal/store/join_sources.go#L11-L18) · [首页](../../../backend/extensions/domains/video/videos/internal/persistence/card.go#L59-L75)

| 相对 domains 的路径 | 所有命中行 | 边界裁决及必须维持的结果 |
|---|---|---|
| `community/blocking/internal/store/list.go` | [L60](../../../backend/extensions/domains/community/blocking/internal/store/list.go#L60) · [L63](../../../backend/extensions/domains/community/blocking/internal/store/list.go#L63) | 局部重构。页后批读资料或标签，左连接缺项、坏 tag 转换和总数不变。 |
| `community/feedmongo/internal/store/page.go` | [L53](../../../backend/extensions/domains/community/feedmongo/internal/store/page.go#L53) · [L56](../../../backend/extensions/domains/community/feedmongo/internal/store/page.go#L56) | 重新设计。原初级视频候选先计数/取窗，再内连接资料并在页内排序，归 feed 组合视图。 |
| `community/relationships/internal/store/lists.go` | [L35](../../../backend/extensions/domains/community/relationships/internal/store/lists.go#L35) · [L98](../../../backend/extensions/domains/community/relationships/internal/store/lists.go#L98) | 局部重构。裸关系 count 与资料左连/扩行后分页分支同快照计。 |
| `identity/profiles/internal/store/join_sources.go` | [L61](../../../backend/extensions/domains/identity/profiles/internal/store/join_sources.go#L61) | 重新设计。邀请归 invitations 发布只读投影，self 取受让关联，保留多条导致的歧义。 |
| `identity/profiles/internal/store/self.go` | [L62](../../../backend/extensions/domains/identity/profiles/internal/store/self.go#L62) | 重新设计。按端点限定账户/资料/邀请/设置的字段与基数，Bootstrap 不可借 Self 的 email。 |
| `identity/rbac/internal/store/grants.go` | [L56](../../../backend/extensions/domains/identity/rbac/internal/store/grants.go#L56) · [L60](../../../backend/extensions/domains/identity/rbac/internal/store/grants.go#L60) | 局部重构。角色信息归本域；账号及资料分别经 source-owner 的授权读视图，保留缺资料无行。 |
| `identity/rbac/internal/store/list.go` | [L55](../../../backend/extensions/domains/identity/rbac/internal/store/list.go#L55) | 保持现状。角色与路径定义同属 RBAC；原生连接语句留在底层，测试零计数和页后装饰。 |
| `identity/rbac/internal/store/path_permission.go` | [L28](../../../backend/extensions/domains/identity/rbac/internal/store/path_permission.go#L28) | 局部重构。对账户有效角色的读取申请所有者授权；RBAC 自己判路径的存在性。 |
| `library/history/internal/store/filter.go` | [L37](../../../backend/extensions/domains/library/history/internal/store/filter.go#L37) · [L41](../../../backend/extensions/domains/library/history/internal/store/filter.go#L41) | 重新设计。浏览者、原 id 的有界整数转换、标题和作者过滤顺序固定。 |
| `video/comments/internal/persistence/list.go` | [L37](../../../backend/extensions/domains/video/comments/internal/persistence/list.go#L37) · [L81](../../../backend/extensions/domains/video/comments/internal/persistence/list.go#L81) | 局部重构。投票子查询属本叶，作者须受控左连接，个人结果只装饰取窗后行。 |
| `video/comments/internal/persistence/visibility.go` | [L55](../../../backend/extensions/domains/video/comments/internal/persistence/visibility.go#L55) | 局部重构。反向屏蔽回查归 blocking 所有者的只读视图，保留标志且不删该行。 |
| `video/danmaku/internal/persistence/visibility.go` | [L55](../../../backend/extensions/domains/video/danmaku/internal/persistence/visibility.go#L55) | 局部重构。反向标记与评论相同，但 actor/hint、列表顺序不同。 |
| `video/videos/internal/persistence/detail_revision.go` | [L33](../../../backend/extensions/domains/video/videos/internal/persistence/detail_revision.go#L33) | 重新设计。双实体身份/revision 必须来自同快照，作者不唯一、重建或无版本走严格读。 |
| `video/videos/internal/persistence/joins.go` | [L14](../../../backend/extensions/domains/video/videos/internal/persistence/joins.go#L14) · [L17](../../../backend/extensions/domains/video/videos/internal/persistence/joins.go#L17) · [L22](../../../backend/extensions/domains/video/videos/internal/persistence/joins.go#L22) · [L79](../../../backend/extensions/domains/video/videos/internal/persistence/joins.go#L79) | 局部重构。公开/待审作者字段分级，反向屏蔽标志限 viewer，缺资料分支按端点验。 |

## 环境事务的全部直接读取

| 相对 domains 的路径 | 所有 `mongo.SessionFromContext` 命中行 | 语义与裁决 |
|---|---|---|
| `identity/accounts/internal/store/transaction.go` | [L10](../../../backend/extensions/domains/identity/accounts/internal/store/transaction.go#L10) | 局部重构。向业务提供明确的必须加入本宿主事务语义，驱动宿主及具体 adapter 仍查原生绑定是否属于同池/已开启。 |
| `identity/invitations/internal/store/claim.go` | [L23](../../../backend/extensions/domains/identity/invitations/internal/store/claim.go#L23) | 局部重构。向业务提供明确的必须加入本宿主事务语义，驱动宿主及具体 adapter 仍查原生绑定是否属于同池/已开启。 |
| `identity/profiles/internal/store/bootstrap_write.go` | [L19](../../../backend/extensions/domains/identity/profiles/internal/store/bootstrap_write.go#L19) | 局部重构。向业务提供明确的必须加入本宿主事务语义，驱动宿主及具体 adapter 仍查原生绑定是否属于同池/已开启。 |
| `identity/verification/internal/mongo/challenge/reserve.go` | [L39](../../../backend/extensions/domains/identity/verification/internal/mongo/challenge/reserve.go#L39) | 重新设计。Send 需要独立已提交的预留；提交不确定时不取得发送权。 |
| `identity/verification/internal/mongo/statement/ledger.go` | [L49](../../../backend/extensions/domains/identity/verification/internal/mongo/statement/ledger.go#L49) | 局部重构。向业务提供明确的必须加入本宿主事务语义，驱动宿主及具体 adapter 仍查原生绑定是否属于同池/已开启。 |
| `library/assets/internal/mongo/journal.go` | [L24](../../../backend/extensions/domains/library/assets/internal/mongo/journal.go#L24) · [L32](../../../backend/extensions/domains/library/assets/internal/mongo/journal.go#L32) | 局部重构。签发独立持久，引用写必须同业务 tx，两种能力分别具名。 |
| `library/history/internal/store/watch.go` | [L37](../../../backend/extensions/domains/library/history/internal/store/watch.go#L37) | 局部重构。区分可共享读/写和调用者私有视图；历史存在 session 即绕过共享。 |
| `video/videos/internal/persistence/detail_revision.go` | [L22](../../../backend/extensions/domains/video/videos/internal/persistence/detail_revision.go#L22) | 局部重构。区分可共享读/写和调用者私有视图；历史存在 session 即绕过共享。 |
| `video/videos/internal/persistence/indexrepair/ledger.go` | [L165](../../../backend/extensions/domains/video/videos/internal/persistence/indexrepair/ledger.go#L165) | 局部重构。向业务提供明确的必须加入本宿主事务语义，驱动宿主及具体 adapter 仍查原生绑定是否属于同池/已开启。 |
| `video/videos/internal/persistence/moderation.go` | [L39](../../../backend/extensions/domains/video/videos/internal/persistence/moderation.go#L39) | 重新设计。完成权/未决恢复显式绑定，不能用私自剥离 session 来代表提交。 |

业务动作的标准 ctx 保留取消、截止和业务追踪；加入主事务由具名事务宿主和所属 adapter 解释。事务内调用者的因果视图即使不含未提交写也不能与其他请求合并。现历史合并器直接选 `Independent(ctx)`，视频公共详情明确说明 session/causal view 的特殊性。SQL 若支持 pin 到调用者连接，必须把相应请求视为不可共享，无须向缓存暴露数据库连接。[观看合并](../../../backend/extensions/domains/library/history/internal/watch/buffer.go#L219-L237) · [详情](../../../backend/extensions/domains/video/videos/internal/persistence/detail_revision.go#L19-L26)

## 能力由运行时断言决定的分支

只把改变功能、错误或索引的一类纳入改签名；JSON 值/驱动错误的类型判别仍属于其解码和分类边缘。每项均需让真实消费者通过具名装配选择其语义等级。

| 路径和行为 | 裁决、还原途径及代价 |
|---|---|
| [账号 LogoutMatched](../../../backend/extensions/domains/identity/accounts/internal/session/status.go#L53-L72)，[RBAC DeletePathMatched](../../../backend/extensions/domains/identity/rbac/internal/paths/commands.go#L44-L65) 与 [DeleteRoleMatched](../../../backend/extensions/domains/identity/rbac/internal/roles/commands.go#L43-L61) | 局部重构。命名结果区分 matched/unchanged/unconfirmed，强类型输入决定审计事实；增加未命中、重复注销/删除、提交未决金样。 |
| [资料轮换](../../../backend/extensions/domains/identity/profiles/internal/review/commands.go#L164-L191) | 局部重构。显式传可返回错误的随机生成及时间，去掉老 callback 中利用 panic 传错的桥；熵失败不得部分返回成功，重测旧轮换计数和审计。 |
| [邮件分类](../../../backend/extensions/domains/identity/verification/internal/email/delivery.go#L23-L43) 与 [旧恢复函数不报告命中](../../../backend/extensions/domains/identity/verification/internal/email/delivery.go#L10-L21) | 重新设计。邮件接入必须能回答发送程度，可靠 profile 必选真实收据；保留失败补偿与“不知道”结果，消除任意 mailer 悄悄失去分类的通道。 |
| [视频审核完成权](../../../backend/extensions/domains/video/videos/internal/publication/review.go#L43-L71) 与 [公开 ExistsResult](../../../backend/extensions/domains/video/videos/internal/read/home.go#L20-L27) | 重新设计审核栅栏、局部重构存在性查询。分别显式绑定持久意图/完成者、带错误的存在性。分清视频缺失与读失败；嵌入版仍按其已发布契约独立验证。 |
| [block](../../../backend/extensions/domains/community/blocking/internal/store/indexes.go#L18)、[favorites](../../../backend/extensions/domains/library/favorites/internal/store/indexes.go#L18)、[watch](../../../backend/extensions/domains/library/history/internal/store/watch_indexes.go#L17)、[comments](../../../backend/extensions/domains/video/comments/internal/persistence/indexes.go#L18)、[video](../../../backend/extensions/domains/video/videos/internal/persistence/indexes.go#L39) 的 EnsureReadIndex | 局部重构。具体提供者的 Prepare 引用必需的方言 DDL 能力；读性能随“对象刚好实现方法”变化会导致已就绪但查询退化。达到准备状态前核对实际索引/迁移版本。付出五域准备与缺索引测试，线协议无改动。 |
| [公开缓存的 Counter](../../../backend/extensions/domains/video/videos/internal/publicdetail/reader.go#L154-L168) | 增量补齐。计数能力显式可选，装配为廉价 no-op 或明确 collector；即使关闭指标，业务结果不能改变。 |
| [关系错误](../../../backend/extensions/domains/community/relationships/internal/relations/record.go#L29-L38)、[隐私缺失](../../../backend/extensions/domains/community/relationships/internal/store/privacy.go#L13-L22)、[锁失败](../../../backend/extensions/domains/community/blocking/internal/rules/ports.go#L35-L43)、[跨叶缺账号](../../../backend/extensions/domains/identity/verification/internal/mongo/factor/repository.go#L46-L58) | 局部重构。以 owner 定义的分类结果或协议中的具名原因传递；查询未命中、操作者失效、授权拒绝、系统不可用要分开。保留各 HTTP/审计原分支；去除 duck typing 后两池跑同一故障表。 |

## 物理约束无法按接口名推断的差别

- **局部重构。** 标签准备阶段可播种计数器，在线创建时必须已有计数；视频准备从 live/removed 补高水位。为实现 SQL 等价，在启动/维护和在线分配分别测试缺行。标签多键唯一规则还约束不同标签间的嵌套名称，可用 `tag_name_owner(name_bytes UNIQUE,tag_id)` 约束跨标签占用，同标签的多次历史出现由带 ordinal 的表保留。先盘点重复、null、缺字段及二进制比较结果，再建约束。[标签准备](../../../backend/extensions/domains/video/tags/internal/persistence/indexes.go#L15-L22) · [视频准备](../../../backend/extensions/domains/video/videos/internal/persistence/indexes.go#L16-L44)
- **局部重构。** 验证码两个集合的 verificationCreatedDate 也被声明 unique，TOTP 的 `otpAuth` 和 `(UUID,secret)` 有各自唯一约束。SQL 第一次等价迁移要按原约束区分“同毫秒、不同用户”冲突和代际冲突，重放错误响应与重试次数。若要取消旧全局时间唯一性，需要单列因果影响；不可在还原旧 receipt 时挤掉后代。[验证码索引](../../../backend/extensions/domains/identity/verification/internal/store/indexes.go#L14-L21) · [预留重试](../../../backend/extensions/domains/identity/verification/internal/mongo/challenge/reserve.go#L110-L121)
- **保持现状（可观察分类）。** 旧投票是按方向各有 `(videoId,UUID)` 唯一约束、允许历史 UID-only 行存在；归并后读摘要只数 `invalidFlag == false`，修改时未设 invalidFlag 的匹配记录却可能视为已赞。不能直接把旧表按 (uid,video) SUM 去重；先在分支上双读观测，再迁移活跃/取消数据。[索引](../../../backend/extensions/domains/video/votes/internal/persistence/indexes.go#L12-L20) · [写判定](../../../backend/extensions/domains/video/votes/internal/persistence/change.go#L59-L82) · [读判定](../../../backend/extensions/domains/video/votes/internal/persistence/summary.go#L20-L32)
- **局部重构。** 稳定窗口不是通用默认排序。视频首页由历史顺序取最多 100 项再去缺作者、页内排时间，和 feed、关键词搜索均不同。两种存储都应对有 101 个候选且第 1 个无作者的种子运行同样的测试。[首页](../../../backend/extensions/domains/video/videos/internal/persistence/card.go#L69-L75) · [原索引故意维护该次序](../../../backend/extensions/domains/video/videos/internal/persistence/indexes.go#L39-L44)

[逐叶实施代价](03-domain-ports.md) · [异构写入、读取及验收矩阵](04-relational-equivalence.md) · [返回总览](00-index.md)
