# 视频链路、跨扩展一致性与验收

**上一轮迁移前基线。** 文中“当前”、旧目录和 P0–P6 均以当时快照为准，供回查迁移责任与行为。现行实现见 [审核及即时修复](../../../backend/extensions/domains/video/videos/internal/publication) · [视频持久化](../../../backend/extensions/domains/video/videos/internal/persistence) · [索引适配](../../../backend/extensions/integrations/elasticvideo)。

这些约束来自当前 Go 路由、服务、Mongo 仓储与测试。迁移阶段 P5 保留其 HTTP 和持久化行为，P6 再从完整装配入口复验。服务端历史实现、网页/控制台调用与现有 Go 行为有差异时，验收以现有 Go 的可观察行为及已确认的接口规范为准。[文件迁移账本](video-files.md) · [接口规范](../../distill-spec.md) · [固定参考提交](../../../.references/AGENTS.md)

## 按调用点拆装

| 调用方 → 提供方 | 必须完成的交互 | 生命周期和失败边界 |
| --- | --- | --- |
| videos、comments、danmaku、votes → 账号、资料、关系、屏蔽 | 同步查会话、主体、发布者、关注/屏蔽关系，按端点区分 UID、UUID、token 和首页初始化提示。事务内的账户核对用传入的同一事务 ctx。 | 命中屏蔽、无账号、无会话和存储失败要分别映射原响应。视频读取、评论发送、弹幕发送各自拥有决策。禁止把同一 cookie 在所有端点统一视作已登录。 |
| videos → tags、votes、history | 投稿中的旧标签文档按快照导入，沿用下文投稿规则保留非零 _id。票数和个人状态同步进入详情包。写历史完成或返回错误后再继续。 | 标签快照可由无 I/O 的同步契约生成。详情当前吞掉观看、历史和票数的个别错误。若票的一个方向查询失败，保留另一个方向已查到的字段。 |
| comments、danmaku → videos | 同步取得写讨论所需的作者标识。现有 PostingRules 查询 videos 只按 videoId，接着用作者 UUID 查 UID，再查询双向屏蔽。 | 不能用须 pendingReview=false 的公开详情替换该查询。两者分别用调用者 UID、他人屏蔽、自己屏蔽的优先顺序生成中文消息。 |
| videos → elasticvideo | 关键词查询返回按命中排序的 KVID；审核通过前写索引，删除提交前清理索引。 | 搜索未配置、上游失败、零命中、命中但无公开实体是不同结果。审批与删除需要上游确认；不应由后台订阅者执行。 |
| videos／头像／动态组 → cfimages，videos → cfstream | 分别同步预留上传 URL 和 TUS Location。调用者保留自身的 HTTP 编码、命名上下文和鉴权。 | 单次预约有外部副作用。每次请求只发一次，取消随请求传递，缺 client 或凭据时原地失败。HTTP 宿主统一挂载路由，出站连接池由 outboundhttp 托管。 |
| 可选观察者 ← 已提交的事实 | 将来若接入非关键统计，提交成功后可用内核有界事件通知，载荷只含事件 ID、KVID、时间和必要关联 ID。 | 当前视频实现没有靠事件完成的票数、审核、上传、观看或评论。无订阅者时必须得到与今天一致的结果。请求 context 含有的会话、token、事务句柄绝不进入事件。 |

### Mongo 托管与稳定的投影边界

`system/mongo` 管连接、事务及索引执行。它的通用事务端口可用 `Within(context.Context, func(context.Context) error) error` 表示；回调返回触发提交或回滚，所有参与者保留该回调收到的上下文，以支持驱动重试和读写一致性。每个域的数据适配器单独绑定同一数据库宿主，向上只给出领域方法及结构体。`bson.ObjectID` 在适配器边缘与十六进制字符串互转，`mongo.ErrNoDocuments` 只在适配器转成明确的未找到结果。保留瞬态驱动错误的原始包装以供重试。视频事务写入（旧 `internal/repo/video_management.go`） · 评论事务写入（旧 `internal/repo/video_discussion.go`）

首页、评论、标签搜索和审核队列已有跨集合的 `$lookup`。迁移时可声明只读、版本化的资料投影，私有 Mongo 适配器共同遵守物理字段/索引和 collation，不获取另一扩展内部仓储。需要拼屏蔽规则的读侧调用纯契约获取该查看者的规则结果及来源语义，消费者的私有查询适配器生成原先的 Mongo 阶段。把按内容集合评估的动态反向屏蔽条件作为查询计划的一部分，保留原有计算位置、类型及缺值行为。既存的单查询侧连接仍在该查询内完成，避免逐行调用账号接口造成 N+1 和翻页漂移。若变更集合或资料投影，先让新旧版本共存，再由消费者滚动切换。共享依赖是显式的读模型协议，装配清单校验所需版本与提供方。跨域写入必须经所有者的同步端口。首页等投影（旧 `internal/repo/video_read.go`） · 评论投影（旧 `internal/repo/video_discussion.go`）

## 读取顺序与弱失败路径

- **首页和详情。** 首页只查公开视频，先关联作者、追加屏蔽 stages，再 limit 100、展开作者、按 uploadDate 降序、应用已有 projection 和附加屏蔽标记。将 limit 挪至最后会改变入选样本。详情按视频 ID 和公开状态取一条，关联指定作者字段；缺作者等价于未获取视频。存在性最多数两条，恰一条才是存在。按作者查询保留原选择字段、空列表消息与可见性标志。读取仓储（旧 `internal/repo/video_read.go`） · 响应编排（旧 `internal/service/video_read.go`）
- **详情中的个人状态。** 匿名保留作者 isSelf/isFollowing 初始 false。凭有效 UUID/token 查双方可见性，主动屏蔽时 success 可为 true 而无 video；只有有效会话才向返回视频加入票数及个人投票状态。uid>0 且 videoId 非零时同步调用 history 尝试写观看，uid>0 时尝试写历史，两者错误均不阻断返回。关注查询恰有一条才为 true。不可把首页 hint 复用为详情会话证明。详情用例（旧 `internal/service/video_read.go`）
- **观看与历史。** 观看按 viewer UUID、uid、videoId 和本地日历日匹配，时间区间右端为包含次日零点的 `$lte`。首次写 `watchDateTime`，不补历史部署可能存在的 `watchDate`。旧唯一索引存在时隔日可能触发重复键，继续保留。观看及浏览历史新行 ID 均取参与键组成的字符串数组 JSON 的 SHA-256 前 12 字节；已有行保留原 ID。历史按 UUID、uid、category、id 合并，upsert 冲突后更新既有行。详情自动更新保留旧播放锚点，显式 `POST /history/merge` 遗漏 anchor 时写 null。观看/历史仓储（旧 `internal/repo/video_read.go`） · 旧索引回归（旧 `internal/repo/video_watch_test.go`） · [显式合并接口](../../distill-spec.md)
- **两种搜索。** 关键词交给 ES，按首次出现顺序去重，再由 Mongo 筛 pendingReview=false、每 KVID 至多一条、关联作者按 ES 命中序还原。ES 零命中、Mongo 零公开结果、Mongo 回表失败均有独立中文消息。标签搜索接受 JSON 数字及有限数值字符串，直接用 `$all` 的多个 `$elemMatch`。按 uploaderId 查 uid，缺作者返回 null，嵌套文档已有 ObjectID 时补虚拟 id；这与关键词查询的作者内连接不同。HTTP 参数（旧 `internal/handler/video_read.go`） · 搜索与虚拟 ID（旧 `internal/repo/video_read.go`）

## 审批、归档、标签与投票

1. **投稿。** PrepareVideoUpload 将缺 uploaderId/duration 补 -1 再沿用 DTO 验证，uploaderId 还要对齐会话 UID。复制分 P 切片并写 editDateTime。深复制每份标签快照中的语言与名称，校验名字及 isDefault，缺省列表编码为空数组。分 P、标签、语言、名称四处的 `_id` 均沿用 P4 的存储与回读行为：显式提供的非零 ObjectID 保留原值，缺失或 `null` 时生成新的非零 ObjectID。显式全零 ObjectID（24 个零）或旧解码器接受的空字符串使新视频省略对应的 `_id` 字段，后续详情也省略该字段。从标签库原样提交的快照适用同一规则。copyright、来源作者/链接、分类、pushToFeed 等只按原字段持久化。上传事务重新核验 token、取序号、插入 pendingReview=true 的视频。启动对 videos 和 removed-videos 的 videoId 分别建唯一索引，取两边最大 ID 以 `$max` 修复 sequence-values 中的 `video`。分配跳过 9、42、233、404、2233、10388、10492、114514，并守住 MaxUID。投稿当前不向 ES 发发布请求。投稿编排（旧 `internal/service/video_management.go`） · 初始化与入库（旧 `internal/repo/video_management.go`）
2. **审核与删除。** 待审队列 pendingReview=true、按 editDateTime 降序，作者缺失保留 null。队列为空是带空 videos 的业务失败。删除只允许已公开且作者资料存在的记录。事务内核实操作者身份，强制写临时 _reviewIndexLock 产生跨实例冲突，包括重复审批。审批置为公开，或归档至 removed-videos（含操作者、编辑时间和原字段）再删除源行。向 ES 同步发布或移除，收到确认才允许 Mongo 提交；保留原有锁字段值，无原值则移除。须允许驱动重试同一幂等索引动作。已尝试上游且事务最终失败时，使用 `context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)`，以同一写锁按主库事实补偿，记录失败告警。补偿也可能失败，进程崩溃仍可能形成跨系统部分成功。验收需在假 ES 模拟超时、失败响应和重复处理，并对照主库与归档。审核编排（旧 `internal/service/video_management.go`） · 事务与锁（旧 `internal/repo/video_management.go`）
3. **索引客户端。** 无用户、密码或有效节点时实例不可用。非空节点缺协议默认 HTTPS；逐节点 8 秒含读 body、禁跟跳转。单节点禁重试，多节点至多重试节点数减一，502/503/504 或请求未取消时的传输错误可切换。显式索引名直接使用，否则请求 `_resolve/index/search-*-video-elasticsearch?allow_no_indices=true`，合并 indices 与 aliases；均缺失为坏元数据，空数组选 search-dokidoki-video-elasticsearch，单项绑定实例，歧义则报错。用实例的 atomic.Pointer 首次成功后缓存。输出读取限制 4 MiB。搜索走 query_string，只取 _source.kvid。发布 `PUT _doc/{id}?refresh=true` 接受 created/updated/noop；删除按 term.kvid 调 `_delete_by_query?refresh=true`，覆盖旧非数字文档 ID，要求 deleted 存在、未超时且无 failures。实现（旧 `internal/service/video_search.go`） · 协议测试（旧 `internal/service/video_search_test.go`）
4. **标签登记。** create 的输入保留原始 JSON 和已解码结构两份，以原始 tagNameList 回显。入库只在副本上补三级 _id，保留 isDefault 和 isOriginalTagName 的缺省/false。tagId 与 tagNameList.tagName.name 分别设唯一索引，sequence-values[video-tag] 在事务中取 max(已存序列、集合最大 tagId)+1，再插入。重复标签失败必须回滚取号。search 的合法表达式走大小写不敏感正则，get 用 ID 数组，查询结果空为 success true 和 []。投稿快照不可偷偷按最新标签库重写。路由（旧 `internal/handler/video_tag.go`） · 仓储（旧 `internal/repo/video_tag.go`）
5. **视频投票。** 操作者 UUID/token 在同一事务条件写账户 _blockWriteLock 并恢复原像。优先认 UUID，再认 uid 且 UUID 为空/缺失的旧行，不能认领已绑定其他 UUID 的行。按需撤销反向、清理重叠有效记录、重复激活保持原时刻；动作以 invalidFlag=false 的活动票为准。成功响应带回同方向总数。重复动作即使内部已对账并计算总数，对外仍按失败文案返回且省略票数。读个人状态则沿用按数值 uid 聚合，未知查看者仍能查询总数。该域不管理评论票。视频票写入（旧 `internal/repo/video_vote.go`） · 汇总（旧 `internal/repo/video_vote_read.go`）
6. **评论楼层、归档、评论票。** 以 `KVID-<video>` 序号取楼层。缺计数器时同时读活动/已删评论的最后楼层，再创建；并发首建击中专用冲突时完整重跑一次事务。评论插入与按 uid 读取发送者资料在同一事务；资料缺失时回滚，仍沿用 success=false 和“视频评论发送成功，请尝试刷新页面”。列表先过滤并计数，再分页，检查 skip 溢出，左连接作者以保留缺资料的行。无内容时省略 videoCommentCount，校验失败时带 0 和 []。删除按 route、videoId 查，非管理员需属主匹配，先归档再移除。评论票先条件更新评论 voteRevision，在同一事务对指定评论的正反向票对账、更新 upvoteCount/downvoteCount；旧十六进制大小写兼容，写小写，活动条件同时含 invalidFlag=false 与 deleteFlag=false。评论列表关联个人票据另有自己的 lookup 条件，保留原查询。楼层及读写（旧 `internal/repo/video_discussion.go`） · 评论票事务（旧 `internal/repo/video_comment_vote.go`） · 响应（旧 `internal/service/video_discussion.go`）
7. **弹幕。** UUID 主体 Guard 后验证 videoId 非零、time、文本、颜色、fontSize、mode 和可为 false 的 enableRainbow。列表保留实际用户匹配/初始化提示、阻止及隐藏附加字段、UUID 与 uuid 投影，按 editDateTime 升序。未知旧 fontSize 回退 medium。发布回原始输入，空列表仍为成功。评论要求文本 UTF-16 长度小于 20000，应与弹幕的校验和成功回包分别测试。输入定义（旧 `internal/model/video_discussion.go`） · 列表实现（旧 `internal/repo/video_discussion.go`）

## 云上传与 HTTP 细节

`GET /video/cover/preUpload` 读取 uid 的十进制前缀并核验 token。会话无效时返回 HTTP 200 和失败 JSON；会话有效而 Images 签发失败时是 204 空体；成功回 result.signedUrl/fileName。Images 进行一次 multipart POST，带 Bearer、表单 id 与 UTC RFC3339 expiry，签发期 660 秒。名字由 avatar-{uid}、video-cover-{uid} 或 feed-group-cover-{uuid} 加 16 字节随机十六进制和 UTC 毫秒时间组成。读取上游按 1 MiB 限制解码，HTTP 成功且 success 与 result.uploadURL 均有效才认可，关闭原始响应体。头像和动态组的回包仍由各自域控制。签发实现（旧 `internal/service/images.go`） · 视频传输入口（旧 `internal/handler/video_transfer.go`）

`POST /video/tus` 先按 UID 过路径授权与会话检查。Upload-Length 取十进制前缀，缺失或无法解析时转为字面值 NaN；透传 Upload-Metadata。cfstream 发零长度 POST、Bearer、Tus-Resumable: 1.0.0，检查上游 2xx 和非空 Location。当前服务回 HTTP 200、纯文本 true，设置 Location、Access-Control-Expose-Headers: Location、Access-Control-Allow-Headers: *。无 Origin 才自行设 Allow-Origin: *；浏览器有 Origin 则沿用 CORS 中间件结果。专属失败分支删 Allow-Origin/Credentials、返回 500 和纯文本 Internal Server Error，路径权限拒绝仍由 Guard 编码。不要启用重试重复预约，也不要将视频字节转发到本服务。TUS 入站（旧 `internal/handler/video_transfer.go`） · TUS 出站（旧 `internal/service/video_stream.go`） · 协议用例（旧 `internal/handler/video_transfer_test.go`）

## 客户端证据与切换步骤

- 网页首页在 SSR 期间主动执行 fetchHomePageVideoData，把 headerCookie 带给 getHomePageThumbVideo，并消费 uploaderNickname/uploader、watchedCount、duration 等卡片字段。详情、搜索、审核分别用各自返回体。网页设置页会预取待审列表，审批、删除成功后重读。控制台首页判 loginResult.success 与 UUID，用户审核页 passUserInfo 调 adminEditUserInfo；两处对应登录和用户审核，视频审核的实调用例取自网页设置页。网页 UploadEditor 先签发封面、向 signedUrl 上传，再以 TusFileUploader 直传并另行 commitVideo。[网页 SSR](../../../.references/web/pages/index.vue) · [上传界面](../../../.references/web/components/UploadEditor.vue) · [网页视频 API](../../../.references/web/composables/api/Video/VideoController.ts) · [网页审核](../../../.references/web/pages/settings/content.vue) · [控制台入口](../../../.references/console/src/pages/index.vue) · [控制台审核](../../../.references/console/src/pages/user/recent.vue)
- 原服务端参考的 VideoController/VideoService 及结构定义可定位传输、持久化和 ES 的旧外部依赖。现有确认的 107 条中，两端调用未检出的 24 条也需保留，包括四条视频投票、显式历史合并及两个收藏夹接口。TUS 的失败文本、封面 204、旧观看唯一索引是当前 Go 明确行为。三方生产证书、权限、代理 CORS 和实际索引映射仍需在对应部署核验。[原控制器](../../../.references/backend/src/controller/VideoController.ts) · [原服务](../../../.references/backend/src/service/VideoService.ts) · [原模型](../../../.references/backend/src/dbPool/schema/VideoSchema.ts) · [接口与部署边界](../../distill-spec.md)
- **P5 准入。** P1 生命周期和请求 ctx 已可用，P2 Mongo、出站 HTTP、路由/中间件已能装配，P3 账号/鉴权和 P4 关系、屏蔽、历史已过协议测试。扩展以实例持有所需依赖，不得保留隐式 NewUserProfiles、全局服务定位器或包级初始化。视频代码中包级变量实际包括 ErrVideoActor/ID/Missing/Archive、ErrCommentOwner/Sender、errSequenceContended、ErrVideoVoteExists/Absent 等错误哨兵；无注册型 init。索引缓存为每对象状态。各域索引由自己的准备钩子负责，迁移期绝不在 import 时创建资源。当时构造与缓存（旧 `internal/service/video_search.go`） · [原文件表](video-files.md)
- **P5 对照与回退。** 先并存旧装配与新适配器，分别在同一份匿名化数据的两个独立数据库上跑原 HTTP + 副本集测试，配对比较 method、path、status、头、JSON 形状及中文消息。对修改操作仅由一个实际处理器执行；覆盖并发首建标签/楼层、旧 uid-only 票、旧 watchDate 索引、ES 部分失败、失败时库内锁字段还原、逐个节点超时和单次上传预约。P5 逐组完成同一路径切换、新旧结果及回退验证后，清退相应旧文件。P6 的完整 catalog 对比路由清单、启动失败与逆序关闭，完成全站兼容装配的清退。回退切换同一路径的所有者，继续使用原集合、索引、配置及序列，运行中不双写。以上为验收计划，本轮仅静态核对。[旧测试逐项对应](video-files.md)
