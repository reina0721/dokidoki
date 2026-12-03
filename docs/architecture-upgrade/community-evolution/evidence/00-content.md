# 批次 0　视频、历史与动态协议基线

源码基线为 142908c623abd573bf72ae14a5c212aea559058c。测试经 serverfull TLS 监听器进入正式路由，各用专用本机可写副本集上的独立随机数据库。TUS 仅连接测试持有的本机上游。正文期望以固定 UTF-8 字符串写入测试，数据输入、同日去重及外部调用次数独立断言；时钟、运行时 Date、随机关联 ID 不用作固定期望。取回的 JSON 从未反序列化后再比“相等”。[总门禁](../gates.md) · [wire 底账](../wire-inventory.md)

| 观察分支 | 正向证据 |
|---|---|
| 标签写入的三种投影 | stale token 搭配合法输入走 map，正文首键 message、末键 success，末尾换行；拒绝时 Cache-Control 缺省。坏 DTO 在 token 核验前走 struct，键序相反且有 no-store。成功时保留提交的原始 tagNameList 字段次序与 extra，三步检查真实 tag 行数为 0、0、1。[标签金样](../../../../backend/tests/compat/content_wire_test.go) |
| 动态页总数及缺作者 | 没有关注者返回 noFollowing 对象；有一条候选视频却无作者资料时，isLonely 为 false，count=1 且 content=[]。两条候选仅一条有资料时 count=2，输出单行及其固定存储 ID、客户端字段、字节顺序。[动态金样](../../../../backend/tests/compat/content_wire_test.go) |
| 视频详情的个人视图与两个持久副作用 | 匿名与过期 token 缺个人投票字段。有效用户的越源请求仍可读取其投票视图，启用 guarded origin 策略后无观看或历史写。待审视频未找到，主动屏蔽分支 success=true 但无 video。合法访问的两个写入共用一个时间，watch 的 UUID/uid/videoId、历史的 UUID/uid/category/id 和 edit 时间均核对；再次访问保留 anchor、刷新 lastUpdateDateTime，当地自然日只占一个观看记录，视频原 watchedCount 不被该 GET 改写。断言 HTTP 正文、Content-Type、Cache-Control、Origin 和无 Set-Cookie。[详情金样](../../../../backend/tests/compat/content_wire_test.go) |
| TUS 签发与拒绝路径 | 缺身份及没有权限的 UID 各自得到原 403 文本；过期凭据、拒绝的 Origin、上游 503、上游 201 缺 Location 分别得到 500 与精确文本。成功响应 200、正文 true，有/无 Origin 的 CORS、Location、Allow/Expose-Headers 均按头值数组验收。实际供应商只收到一次创建，请求带固定 metadata、TUS 1.0.0、服务凭据，以及规范化的 12 或 NaN；准入/权限失败次数为零。[TUS 金样](../../../../backend/tests/compat/tus_wire_test.go) |

## 两个真实编译反例

在 backend/.cache/tmp 下生成仅供本次实验的 Go overlay，每个 overlay 以绝对路径映射一份生产源到其被篡改的临时副本。每次只在 test 命令指定一个 overlay。生产工作树与另外一个反例互不影响。命令从仓库根运行；overlay 文件名为实验输入路径占位。

| 临时替换 | 执行与真实结果 |
|---|---|
| tags/internal/httpapi/create.go 的 session reject 由 Encode(map) 换成 Encode(reply{Message: …})，保留同样数据。 | 运行 `go.ps1 test -count=1 -run '^TestContentTagReplyWireOrder$/^map_session_rejection$' -overlay <tag-order.json> ./tests/compat`。退出 1，HTTP 仍然 200，实际首键 success，期望首键 message。[被替换位置](../../../../backend/extensions/domains/video/tags/internal/httpapi/create.go) |
| videos/internal/read/detail.go 去掉 RecordHistory 调用及它的失败观察，保留 RecordWatch 和成功回包。 | 运行 `go.ps1 test -count=1 -run '^TestContentVideoVisitWireAndPersistence$' -overlay <history-write.json> ./tests/compat`。退出 1，完成正文与观看记录比对后报 browsing-histories 实际 0、期望 1。[被替换位置](../../../../backend/extensions/domains/video/videos/internal/read/detail.go) |

去掉 overlay 后在同一候选上重跑四项。四项均 PASS，包结果 4.945s，exit 0。

```powershell
.\backend\tools\go.ps1 test -count=1 -v -run '^TestContent(TagReplyWireOrder|FeedMissingProfileWire|VideoVisitWireAndPersistence|TUSWireAndUpstream)$' ./tests/compat
```

## 区域历史测试复核

另外使用同一副本集、`-count=1` 验证已有端到端用例。覆盖五个视频叶、关系/分组/屏蔽、历史和收藏，所有下列包通过。测试中的原有结构化断言用于检验状态，逐字节差异以本页新增金样和全站路由基线另行留证。

```powershell
$cases = '^(TestVideo(TagRoutesMongo|VoteRoutesMongo|DiscussionHTTPMongo|ReadHTTPMongo|ManagementMongo|Transfers)|TestDanmakuHTTPMongo|TestFeed(RelationsAndPrivacyMongo|GroupRoutesMongo)|TestBlockSettingsRoutesMongo|TestHistoryAnchorAndFilter|TestRoutesAndPartialRejection)$'
$packages = @(
  './extensions/domains/video/tags/internal/httpapi', './extensions/domains/video/votes/internal/httpapi',
  './extensions/domains/video/comments/internal/httpapi', './extensions/domains/video/videos/internal/httpapi',
  './extensions/domains/video/danmaku/internal/httpapi', './extensions/domains/community/blocking/internal/acceptance',
  './extensions/domains/community/relationships/internal/acceptance', './extensions/domains/community/feedgroups/internal/acceptance',
  './extensions/domains/library/history/internal/acceptance', './extensions/domains/library/favorites/internal/http'
)
.\backend\tools\go.ps1 test -p 2 -count=1 -run $cases @packages
.\backend\tools\go.ps1 test -count=1 -run '^TestFavoritesOwnershipAndSequence$' ./extensions/domains/library/favorites/internal/acceptance
```
