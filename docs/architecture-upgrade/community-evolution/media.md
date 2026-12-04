# 头像、封面和视频从直传到回收

[审阅总览](README.md) · [供应商与存储边界](boundaries.md) · [互动与池](concurrency.md) · [实施与回切](rollout.md)

## 四条签发链与两个提交边界

| 实际消费 | 裁决 | 证据及影响 |
|---|---|---|
| 头像、视频封面、动态分组封面 | 保持现状 | 三个输出已叫 `images.avatar`、`images.video-cover`、`images.group-cover`。协议客户端借用同源 HTTP client，按用途、主体、16 随机字节、UTC 毫秒生成 name，上传授权向上游指定 660 秒到期；最多解码 1 MiB 上游响应。头像认证失败与签发失败各有旧 JSON；视频封面、分组封面的部分失败为 204。沿用三种消费者的外观，保留鉴权/限流在签发之前。[图片清单](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/extension.json) · [签发实现](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/internal/client/direct_upload.go) · [分组封面](../../../backend/extensions/domains/community/feedgroups/internal/http/cover.go) |
| 视频 TUS 创建 | 局部重构 | `cfstream.create` 返回一个 Location 字符串。消费层把 Upload-Length 取十进制前缀或字面 NaN，原样传 Upload-Metadata；适配器向上游发一次创建请求，无文件 body，回收响应体。HTTP 成功为 200、text/plain、字节 true、有条件的 CORS 头；失败分支为 500 与固定正文，RBAC 提前拒绝另计。TUS 是传输协议，CF endpoint/token 属于适配器；能力键与业务新端口须中立。[预留请求](../../../backend/extensions/domains/video/videos/internal/transfers/stream.go) · [响应头](../../../backend/extensions/domains/video/videos/internal/httpapi/stream_create.go) · [上游调用](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfstream/internal/client/create.go) |
| 签发后由谁证明文件存在、属于谁 | 重新设计 | 图片适配只返回 URL/name，流适配只取 Location。资料编辑收 avatar 等字符串；分组保存 customCover；投稿持久化 image 与 videoPart.link，生成的 part._id 是内嵌记录标识。这些业务记录不能证明对象已上传完成、拥有者有权引用或可以删除；索引修复账本只跟踪搜索状态。需要真实签发、提交和盘点共同消费的资产账本。[资料字段](../../../backend/extensions/domains/identity/profiles/internal/fields/patch.go) · [分组写入](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedgroups/internal/store/review.go) · [投稿记录](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/upload_document.go) |
| 固定网页的恢复与播放 | 局部重构 | web `f837adbf` 的 `composables/api/Video/VideoController.ts` 用 52,428,800 字节分片、有断点指纹，只对 API 创建请求带 Cookie；后续从上传目的地响应读 `stream-media-id`。`components/UploadEditor.vue` 经 `utils/url.ts` 把 ID 拼成厂商 MPD 链接再投稿。图片页以签发 name 提交头像/封面。旧后端 `5eb7371d` 的三个控制器负责签发，console `41dbf679` 的资料管理调用可改/清头像；对应 Go 路由仍须独立验收。替换后端键名不足以替换这条网页播放链。[固定参考与客户端表](../../distill-spec.md#客户端调用核对) · [完整媒体路由夹具](../../../backend/tests/arch/testdata/outbound/tests/mediafull/server_test.go) |

## 当前批次的最小账本

选择现有 Mongo 和图片直传适配，不引入新的外部服务。多个业务操作已经共享“谁签发、何时到期、谁引用”的事实；首批将资产生命周期放入一个有真实消费者的域叶，候选位置为 `extensions/domains/library/assets`。在当前设计评审中只有此处的文字。第一提交必须同时连通头像签发、资料提交与维护发行的未决盘点；视频封面、分组封面和 TUS 分批加入。厂商调用在 integrations，原生 DB 在域的持久化适配，platform 只保留签发准入/审计等通用策略。若仅给一个用途上线，可先将相同行为私有封在该叶，第二个写入者上线时迁移事实所有者，不能让两个域各自决定删除同一对象。

按消费者拆三个入口。签发路由调用资产用例 `Issue(ctx, owner, purpose, constraints) → ticket`。用例先向选中的图片适配取得沿用原命名规则的 objectName，把它与 reservation 持久化，再要求同一适配按该名字签发一次。适配返回具名的 destination、publicName、可选 providerRef 与 expiresAt。资产用例用私有仓储的 RecordIssued 或 RecordIssueUnknown 条件更新对应代际再返回。当前图片名字生成在 directUpload 内部，这两步必须同批切开；不能在网络超时后用重新随机生成的名字查询。流供应商无法预知关联 ID 时只能记录未知签发并隔离盘点。业务提交调用 `Attach(ctx, reservationOrLegacyName, owner, entity, generation)`；运维入口只读状态、原因与年龄。另有真实验签器或查证工作者时，由它向资产用例提交已验证观察，条件推进 uploaded/ready，普通提交者没有此写权限。

内部保存稳定 assetID、owner、用途、对象版本、size/type/checksum（有证据时）、引用关系、最后状态与重试水位。供应商 ObjectRef 隔离在适配映射；签名 URL、上传 token、用户文件正文与整包回调不进账、不进日志。默认封面、旧外链、历史迁入和哈希未知的对象显式记录来源，禁止因此成为自动删除对象。

| 事件或竞态 | 领域转换 | 确认点与恢复 |
|---|---|---|
| 签发 | 先落 reserved，再调用上游、记录 issued；预先分配可复用的客户端请求键或对象名 | 授权 URL 只在本次响应交付。网络超时/成功响应丢失为 issuing-unknown。用预知的 provider correlation/对象名查证；无可证明映射时进入人工盘点，禁止盲目再建或删。若上游不支持幂等或可靠查询，需要单列残余风险。 |
| 上传完成 | verified receipt 或主动查询把 issued 推进为 uploaded，必要时再进入 processing → ready/rejected | 验证 owner、用途、实际对象大小/版本与服务端约束。不同 vendor 的“上传结束”“转码可播”分开。无回调能力的现有供应商先提供有界主动查询；没有真实上游证明的阶段只能报告 issued/unknown。 |
| 投稿、头像替换、审核、删除或撤回 | 业务引用为独立关系；同库优先同一事务写业务记录与 attachment，条件比较 owner、purpose、版本和可引用状态 | 回调先到或提交先到均可关联。在兼容观察期按旧写入返回，记录“待核实引用”，不会错误回收。替换先建新引用，再释放旧引用；归档/恢复、多个视频或实体共享同一对象均计入活引用。 |
| 未提交、过期、回收 | 超过签发期限 + 恢复上传宽限 + 回调最长延迟，先标 gc-candidate；两次盘点间无引用，再以条件更新领取 deleting，最后 deleted 或 delete-unknown | 领取时核验引用计数和引用事实、对象身份及版本，在 deleting 后拒绝新绑定或以新 generation 重签；远端删用版本条件/不可重用键。无法排除未跟踪的旧写者就维持报告模式。崩溃重启后只查询已领取对象的当前状态并对账，禁止按用户提供 URL 删除。 |

观察期保证旧 wire，不能同时承诺新账本故障时仍成功签发又绝无未记账资产。观察策略允许旧链继续，将降级和未决状态暴露给盘点；严格策略必须在签发前可靠落账，依赖故障会走旧错误外形但增加失败概率。二者分开发行验收。所有已启用写入口都认识“已领取删除”才可开销毁；旧进程混跑、回滚或只完成影子盘点时自动停删。使用 data-maintenance 先报告到期/未决数和最老年龄；发生持续回收或媒体后台负载时才有独立 worker 的消费者。[维护发行](../../../backend/extensions/catalog/datamaintain/profile.json) · [运维与恢复门禁](../foundation-review/gates.md)

## 回调、文件流与交付链

**增量补齐。** 有供应商测试向量、可关联对象和实际消费后，以 integrations 持有回调验签器，经受限 HTTP 适配接收原始小报文。先限制正文长度、按协议验证原始字节签名与 key ID、时间窗和轮换密钥，再解析事件；幂等键为 provider、事件标识和对象版本，重复返回既有确认；未知对象入隔离盘点，乱序只前进到允许状态。签名正确也需核对对象属于本账户/预留用途。成功答复在持久记录后发出，昂贵检查/转码交给受监督任务。缺少可核实的回调协议或上游身份关联时用查询核对，部署方给出真实支持项后再启用对应入口。

**全景预留。** 新对象存储/多源媒体以 `CreateUpload(ctx, asset, spec) → ticket`、`Inspect(ctx, ref) → observed` 和受限回收用的 `DeleteVersion(ctx, ref, version)` 接入。multipart uploadId/partNo/ETag、TUS HEAD/PATCH、厂商校验头和签名算法止于协议适配；服务端限制文件类型、最大长度、过期、每用户未完成配额，回调或 HEAD 检查实际长度/哈希。仅大文件数据面直达外部对象端点或网关；API 处理控制元数据，拒把回源下载、转码或反向代理大文件放进业务 HTTP。上传压测用小控制请求配合 1 GiB 直传，记录 API 读入 body 字节、RSS 和 GC；文件大小增大时 API 堆不随之线性增长。

播放/下载器需支持 GET/HEAD/Range、断点续传、对象版号、内容类型以及适当的缓存策略。公开不可变版本可边缘长缓存；私有或待审内容先校验签名/时限/资源范围，再允许从边缘取字节，避免以通用 CDN key 复用鉴权结论。授权失效、资源撤回与密钥轮换分别验证边缘刷新和已签链接的最长存活时间；播放清单与分片的权限一致。源站收紧到受信边缘，避免把下载 Cookie 传到第三方。多源选择记录在 asset 映射中，已有旧 URL/默认图片仍可解析；新网页按服务端给定的播放地址消费。保留固定网页时替代协议边缘必须模拟其续传、`stream-media-id` 和 MPD 地址行为，或者继续为旧客户端保留旧适配/域名。域内状态和新公共契约可以中立，固定网页的供应商行为仍有迁移成本。

**启动与回切。** 建议连续两周有可归属未引用资产，或其存储/流量费用超过经批准预算时启用延迟清理；启用前覆盖所有写者，完成两轮报告、已引用误判为零、样本恢复验证及明确的保留期。持续任务积压 p95 超处理目标两个观测窗口、或需要转码/检查隔离再拆 cmd/media-worker；第二供应商须有真实租户、签发/回调/下载等价测试与成本目标再启用。按对象版号做读回校验、镜像复制、影子读取、一小组新签发、切换流量；历史大对象迁移限速，不在 API 上中转。回切停止新签发与回收领取，旧上传继续在原 provider 完成到期；保留两个回调验证器、旧播放映射和未决账本直到窗口关闭。已删除对象只能按版本或备份恢复，业务回滚不能恢复字节。[回切计划](rollout.md) · [验收](gates.md)
