# 新增交付形态

`server` 启动站点，`data-maintenance` 执行一次索引诊断、序列计划或受控修复，并可用 `retention` 模式读取由数据所有者声明的保留报告。维护发行 `datamaintain` 选择自己的 Mongo 池、检查和修复贡献，运行后即排空；`minimal` 是空选集，`archive` 是独立消费夹具。[维护命令](data-maintenance/main.go) · [维护选集](../extensions/catalog/datamaintain/profile.json) · [底座实施批次](../../docs/architecture-upgrade/foundation-review/implementation.md) 每个独立启动的程序在 `cmd/<形态>/main.go` 持有进程入口。参考 [server 的信号与退出处理](server/main.go)。发行选集在 `extensions/catalog/<形态>/profile.json`，每个 profile 独占一个 Go 包。参考 [完整服务的选集](../extensions/catalog/serverfull/profile.json)和[宿主启动、等待与排空](../extensions/catalog/serverfull/run.go)。

站点用 `VIDEO_DETAIL_MODE=direct` 逐次读取视频详情，这是默认配置。旧写者仍在线时沿用该模式。所有发布、下架和作者资料写者都已维护修订后，给这组写者及数据指定 `VIDEO_DETAIL_WRITER_EPOCH`，再用 `shadow` 对照输出、`flight` 合并在途读取或 `l1` 复用有界快照。`VIDEO_DETAIL_PERCENT` 取 0 到 100，按视频号稳定分流。换主或从备份恢复后使用新代际，回切时恢复 `direct`。身份与个人观看、历史仍按每次请求处理。[热读配置](../extensions/domains/video/videos/internal/publicdetail/settings.go) · [一致性与灰度](../../docs/architecture-upgrade/community-evolution/hot-reads.md)

`HISTORY_WATCH_MODE=coalesce` 让同一主体、视频和当地自然日的重叠观看在写入确认后返回。切回 `sync` 时正常停止并排空站点，再以同步配置启动。原有行和显式浏览进度继续可读。共享出站连接池的空闲上限、单主机上限、拨号及响应头超时由 outboundhttp 的当前配置段控制。[观看模式](../extensions/domains/library/history/watch.go) · [传输池参数](../extensions/system/outboundhttp/internal/pool/settings.go)

资产盘点复用 data-maintenance。设置 `MAINTENANCE_MODE=retention` 和 `MAINTENANCE_REPORT=assets`，新进程输出固定类别的计数、未决签发最老秒数及各来源的已扫描槽数。各来源以每页最多 128 个槽读取到末页，失败时整份报告返回错误，随后重新执行即可复核。该命令需要对 media-asset-reservations、media-asset-references、user-infos、feed-groups、videos、removed-videos 的 find 权限。使用仅供任务的只读身份，操作者消费 JSON 报表。默认保留报告继续输出原先四个所有者。现场发现未追踪的旧写者、未关联 TUS 或历史外链时保留记录供复核。回切先暂停新签发，原授权在原目的地按原期限完成，保留业务引用和账本供复核。[完整盘点与失权](../tools/retentionviews/asset_report_test.go) · [账户及资产寿命边界](../../docs/architecture-upgrade/community-evolution/media.md)

视频索引恢复有两个独立入口。`video-index-worker` 在自己的 Mongo 和 ES 身份下运行，持续核对在库视频、归档与历史修复记录，收到终止信号后停止领取并排空。`video-index-ops` 每次读取状态、登记一页库存或按 ID 重启一条进入人工处理的记录，运行后退出。两个发行复用同一个视频域账本。`status`、`manual` 可使用数据库只读账号。`manual` 按 KVID 分页给出人工项所需的业务键和错误分类。[工作进程](video-index-worker/main.go) · [运维命令](video-index-ops/main.go) · [工作进程选集](../extensions/catalog/videoindexworker/profile.json) · [运维选集](../extensions/catalog/videoindexops/profile.json)

`mail-delivery-ops` 按预留时间和不透明收据 ID 分页核查未决投递。人工确认需要指定刚读到的 ID、版本和同一截止时间。运维 Mongo 角色仅访问投递记录集合；该选集不启动邮件发送器和挑战校验。[运维命令](mail-delivery-ops/main.go) · [发行选集](../extensions/catalog/maildeliveryops/profile.json)

1. 为新发行创建格式 1 的 `profile.json`，列出它实际启用的单元 ID。自建扩展的 `extension.json` 使用具名格式 2。命令只导入所选形态，把上下文传给宿主，按运行结果退出。
2. 新任务型发行可照[外部具名扩展模板](../tests/arch/testdata/archive-bindings/README.md)连接输入、结果和任务驱动；完整的[归档入口](../tests/compat/testdata/archive/cmd/archive/main.go)和[任务选集](../tests/compat/testdata/archive/extensions/catalog/archive/profile.json)演示同一命令如何消费两代叶。只需调度与监督的程序可直接构造 `host.Plan`，参照[独立内核程序](../tests/arch/testdata/kernel-only/main.go)。使用文本与 HTML 的独立发行可选 `platform.expression.renderer` 与自身的资源单元、消费单元。删叶测试中的公告命令按此选集生成并运行。[公告入口](../tests/arch/testdata/expression/cmd/bulletin/main.go) · [选集与冷构建验证](../tests/arch/expression_removal_test.go)
3. 从仓库根执行下列命令，将 `serverfull` 替换为新 profile 的目录名，将 `server` 替换为自己的命令目录名。生成的绑定由 `extcatalog` 维护。

```powershell
.\backend\tools\go.ps1 run ./tools/extcatalog generate -profile serverfull
.\backend\tools\go.ps1 run ./tools/extcatalog check -profile serverfull
.\backend\tools\go.ps1 build -o .cache/server-check.exe ./cmd/server
```

在专用可写 Mongo 副本集上设置 `DOKIDOKI_TEST_MONGODB_URI` 后，运行 `.\backend\tools\go.ps1 --task verify`。审计授权夹具还需本机 `mongod`，可通过 `DOKIDOKI_TEST_MONGOD_EXE` 指定。角色演练在新建的带认证副本集进行。五个命令的本地与 Linux 双架构构建入口为 `.\backend\tools\go.ps1 release`。

同批执行组件、来源、许可证和漏洞检查时，运行 `.\backend\tools\go.ps1 --task release-audit`。[本地构建与供应链核验](../tools/localrelease/README.md)

五个命令分别使用 serverfull、datamaintain、videoindexworker、videoindexops 和 maildeliveryops，minimal 用于验证空选集。维护进程通过 `system.maintenance.run` 消费具名检查、修复及保留动作。从旧部署滚动升级时保留旧拼写，新旧两组矛盾值会在配置阶段拒绝。数据维护的 inspect、plan、apply、verify 和 retention 沿用原操作权限和 JSON 输出。[维护清单](../extensions/system/maintenance/extension.json) · [五个入口的退出与配置](../../docs/architecture-upgrade/capability-semantics/07-process-config.md)
