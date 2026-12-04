# 批 4 媒体提供方替换

[批次顺序](../rollout.md) · [验收规程](../gates.md) · [媒体状态与回切](../media.md)

## 消费者和旧入口

| 能力 | 实际消费 | 旧形式及兼容 |
|---|---|---|
| `media.resumable-upload@1` | serverfull 的 `domains.videos.transfers` 向提供方交付原始元数据和兼容十进制长度，收回上传地址 | `cfstream.create@1` 退出选集。CF 的 `Bind`、`api.Creator` 继续服务现有 Go 嵌入。 |
| `video-search.candidates@1` | serverfull 的 `domains.videos.read-http` 用关键词换取有序 ID，向主库查询可公开的视频 | `elasticvideo.search@1` 退出选集。Elasticsearch 适配器负责请求字段、解析、保序去重和只读凭据。 |
| `video-search.projection@1` | 审核 HTTP、索引准备单元、videoindexworker 发送具名投影或撤回指定视频 | `elasticvideo.write@1` 退出选集。同步回执、即时纠正和持久修复使用同一语义。Go 嵌入入口 `RegisterManagementHTTP`、`BindManagementHTTP`、`BindManagementSources` 仍交付原先的 Go 类型和值，外部消费金样覆盖。 |
| `images.avatar`、`images.video-cover`、`images.group-cover` | 头像预上传、视频封面签发、动态分组封面签发 | 三个既有语义键与其消费者继续使用原版本。独立站点实验一次换掉完整图片叶。 |

投影区分未存字段、JSON `null` 与空数组。只有 ES 适配与公开的历史写入桥需要将事实映射为 `kvid`、`videoCategory`、`videoTagList`。CF 与 ES 的新具名入口分别复用原先的 `Bind`、`BindManaged`，使用适配器自己的出站限额、密钥与发现生命周期。具体实现与 Go 嵌入测试见 [CF 绑定](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfstream/extension.go)、[ES 绑定](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/access.go)、[历史嵌入](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/legacy_search_test.go)。

## 独立提供方和故障语义

两个独立测试提供方在各自的本地 HTTP 协议上接收请求。媒体提供方通过四个 JSON 操作预留上传、搜索、发布和撤回，图片提供方接收签发目的和主体。临时产品中实际删除 `cfimages/`、`cfstream/` 与 `elasticvideo/`，重生成并检查 serverfull 和 videoindexworker，从空编译缓存构建两个命令。`go list -deps -test` 检查两个命令均无旧厂商包、worker 无图片测试提供方，视频、头像、分组的源代码哈希前后一致。[删除与重装测试](../../../../backend/tests/arch/media_replacement_test.go)

| 真实操作 | 持久终态与上游观测 |
|---|---|
| 连续请求同一 TUS 入口 | `17bytes` 传 `17`，非法长度传 `NaN`，元数据原样传递，站点返回 `true` 及原始 Location。第三次预留已由远端收到但应答连接被切断，站点按旧 wire 返回 500，提供方只收到该次预留一次。 |
| 搜索与审核 | 候选 `[999,8,7,7]` 含缺行、待审及重复 ID，只回公开的 7。搜索提供方返回 503 时客户端继续收到旧的失败结构和空行数组。审核 8 后主库改为已发布，远端投影保留显式 null、空标签数组及缺分类。 |
| 远端完成审核投影后丢失 ACK | 对 9 只发布一次，站点返回原始审核失败，待审行保留。即时按数据库真值撤回 9 一次，修复账本留下待处理项。独立 worker 从旧视频和移除集合读取 41/42，分别发布和撤回。 |
| 三种图片签发 | 过期令牌拒绝后上游零次；成功的头像、视频封面、分组封面各签一次。另一次头像签发返回 503，域投影旧中文失败响应。客户端取消已开始的头像 HTTP，请求上下文传递至独立图片服务器，最终观测 5 次与准确主体。三个成功响应逐字节比较。 |
| 错版本 | 提供方仅将 projection major 从 1 改为 2，再生成两份拒绝启动的产品，check 显示相应 HTTP/worker 所有者与丢失键。两个 Build 的配置读取计数均为 0。 |

这些断言运行在真实的本机副本集随机库与本地协议服务器上。第三方租户的直传、播放与云对象生命周期属于媒体批次的独立边界。[站点及 worker](../../../../backend/tests/arch/testdata/media-replacement/tests/mediareplacement/protocol_test.go) · [图片签发与取消](../../../../backend/tests/arch/testdata/media-replacement/tests/mediareplacement/image_test.go)

## 回切

在同一个随机库与三个固定本地上游路由上轮流启动旧、新、旧、新 Windows server 实物。旧版来自批 3 归档，SHA-256 为 `c605afd0b810ad06102c9a4ac97c79637c8bbf6b1faf418a4313b7d04ae3f924`。每次启动均查 readiness，三个旧客户端调用依次创建 TUS、搜索同一公开视频和审核一条先前已存的待审行。已发布数 2、3、4、5，累计预留/搜索/同步写的三类计数各为 1、2、3、4。四次搜索响应字节一致，并从真实索引请求确认读写凭据相互隔离，缺字段、null 与空标签数组区分准确。候选 SHA 与最终批 4 跨发行回切另见本批实物收据。

## 重跑

从根目录按仓库要求设置专用副本集，再运行以下命令。图试验只在 test checkout 删除目录，生产文件保持原状。

```powershell
.\backend\tools\go.ps1 test -count=1 -run '^TestVideoAcceptsIndependentUploadAndSearchProviders$' ./tests/arch
.\backend\tools\go.ps1 test -count=1 -run '^TestPlatformSubstituteOutbound$' ./tests/arch
.\backend\tools\go.ps1 test -count=1 -run 'TestNeutralPortsPreserveSearchAndProjectionWire|TestHistoricEmbeddedIndexPreservesTypedPayloadAndContext' ./extensions/integrations/elasticvideo ./extensions/domains/video/videos
.\backend\tools\go.ps1 test -count=1 -run 'TestContentTUSWireAndUpstream|TestCanceledVideoApprovalRetainsRequestCorrelation|TestContentUseCaseOutcomeWire|TestLegacyContentRegistrationEntrypoints|TestVideoIndexOperatorAndWorkerRecoverLegacyInventory' ./tests/compat
```


隔离提交基线为 `ea1da95`。候选六发行 generate/check 均为 0；具体 ES 读写凭据与输出字段、旧 Go 接入实参类型均通过。旧字节和恢复回归 68.13 秒，含取消后保留请求关联的索引修复 50.45 秒、真实运维和 worker 5.31 秒。出站 HTTP 客户端替换与厂商 wire 矩阵 112.67 秒，三厂商完整替换及故障测试 182.57 秒。媒体隔离 server SHA-256 为 `ccc28822a9429df15bf94c1c3a5ba6f0254f737ca49ef479f3a338c4ed126db5`，四轮 Windows 回切用时 3.57 秒。原始日志存于 `backend/.cache/architecture-evidence/community-evolution/04/media-trial/` 的 `01-catalog.log`、`03-recovered-leaves.log` 至 `12-physical-images-lost-ack.log`。并发清理编译缓存引起的首次包构建错误保留在 `02-media-leaves.log`；回切夹具一次编译因多余 import 失败的原始日志为 `09-media-rollback.log`，修正后四轮全部通过。

生产合并基于 `09a8535` 的预算与机密接线，同批遥测修订为 `e2b9f05`。六发行 generate/check 通过，只有 serverfull、videoindexworker 的生成绑定改变。具体适配、用例与选集共有 23 个有测试的包通过。真实兼容套件 40.88 秒。物理删三厂商复验 77.68 秒，出站客户端替换复验 76.66 秒，退出均为 0。日志为上述目录的 `13-production-catalog.log` 至 `21-retained-rollback.log`。

生产源码构建的 Windows server SHA-256 为 `ee8b75070d617a70ea76aca50865260efbd8262455b624914451f04cbfadbe4c`。与批 3 实物四轮交叉读写通过；仓库内的 Windows 回切夹具另以 `-count=2` 重复两组，各自使用全新的随机库。设置 `MEDIA_ROLLBACK_OLD` 与 `MEDIA_ROLLBACK_NEW` 指向待比对的两个 server 绝对路径，从仓库根运行 `.\backend\tools\go.ps1 test -count=2 -v ./tests/arch/testdata/media-rollback`。[实物回切夹具](../../../../backend/tests/arch/testdata/media-rollback/rollback_windows_test.go)
