# 新增扩展

生产叶使用 manifest format 2。每项 `requires`、`contributes`、`accepts` 用 `to` 指向注册入参或其导出字段，每项 `provides` 用 `from` 指向具名结果或其导出字段。生命周期和配置分别写 `unitSink` 与 `settings`，loader 同时标明 `loadMode`。单端口可以直接绑定整个参数；多端口使用按字段赋值的 Go 结构。单一兼容版本可写成 `"range":"1.0"`。运行 `go.ps1 run ./tools/extcatalog describe -profile serverfull` 可查看该目标选中单元的完整版本区间和所有绑定端点。发行仍需 generate、check 及 Go 编译。[动态流输入](domains/community/feed/extension.go) · [同型输出](system/primitives/extension.go) · [完整映射和诊断](../../docs/architecture-upgrade/community-evolution/binding-design.md)

每个叶目录持有自己的 `extension.json` 和 `extension.go`。从[问候路由声明](domains/site/greeting/extension.json)、[注册函数](domains/site/greeting/extension.go)和[实际处理函数](domains/site/greeting/internal/http.go)开始。声明写明稳定 ID、端口版本、必需能力和贡献槽。提供者可在自己的 `api/` 发布输出类型，也可直接提供标准库类型（如遥测的 `*slog.Logger`），消费方在本叶构造器声明所需的窄接口。生成的发行包导入双方并校验赋值，叶之间直接导入其他叶的包（含 `api/`）会触发守卫。私有实现放在各叶的 `internal/`。[提供者示例](system/mongo/api/setup.go) · [生成绑定](catalog/serverfull/catalog_gen.go) · [导入守卫](../tests/arch/imports_test.go)

| 新增内容 | 落位和活模板 |
|---|---|
| 宿主资源、传输或配置源 | `system/<名称>/`，参照 [HTTP](system/http/extension.go)、[配置源](system/config/extension.go) |
| 跨业务策略 | `platform/<名称>/`，参照[会话守卫](platform/sessionguard/extension.go) |
| 可复用的文本或 HTML | 将布局、译文和加载函数放在资源所属叶。资源单元向 `expression.resources@1` 贡献唯一 ID；消费单元按需取得 `expression.renderer@1`，在初始化后用该 ID 取得视图。[verification 的资源](domains/identity/verification/internal/mailcopy/embed.go) · [跨叶协议](../contracts/expression/expression.go) |
| 业务用例与路由 | `domains/<identity、community、library、video 或 site>/<名称>/`，参照[轻量问候](domains/site/greeting/extension.go)或[视频](domains/video/videos/extension.go) |
| 外部服务适配 | `integrations/<名称>/`，参照[图片签名](integrations/cfimages/extension.go) |

将所需单元加入目标发行的 [profile.json](catalog/serverfull/profile.json)。从仓库根运行下列命令，对其他发行替换 profile 名。全量验证使用 `DOKIDOKI_TEST_MONGODB_URI` 指定的专用可写副本集。

```powershell
.\backend\tools\go.ps1 run ./tools/extcatalog generate -profile serverfull
.\backend\tools\go.ps1 run ./tools/extcatalog check -profile serverfull
.\backend\tools\go.ps1 --task verify
```

已有协议、当前接线和待交付能力在[底座全景](../../docs/architecture-upgrade/foundation-review/panorama.md)中分别标出。选中单元按自己的私有段获取配置；当前 HTTP 接受路由与管线，站点 probes 接受就绪项，full 通过 `domains.probes.require-primary` 接入 `system.mongo.readiness` 的主库检查。独立 worker 可单选 Mongo 池，Mongo 接受被动 setup，validation 接受规则。新增任务入口见[交付形态指南](../cmd/README.md)。

验证码邮件的可靠发送和运维核查通过 `verification.delivery-statements@1` 接同一数据所有者。`domains.verification.mail` 的可靠绑定在原预留事务中记账，SMTP 适配按一次实际投递提供结果分类。只读运维发行选择投递记录、时钟与独立 Mongo 池。[邮件域绑定](domains/identity/verification/mail_binding.go) · [运维选集](catalog/maildeliveryops/profile.json)

在线审核与删除、视频索引修复任务和运维发行都依赖 `videos.index-intents@1`。视频域拥有业务键、索引语义和按代确认，Mongo 提供事务与连接。索引提供方通过 `video-search.projection@1` 确认具名投影或撤回操作，通过 `video-search.candidates@1` 为搜索返回候选视频 ID。公开可见性仍由视频主库判定。自定义发行若选择 `domains.videos.management-http`，须一并选择 `domains.videos.index-intents` 和 `domains.videos.index-preparation`，以便在启用索引时确认证据存储。旧 Go 构造函数仍可使用原签名；生成的站点绑定显式接入账本。长期任务及人工入口在各自发行内运行。[在线绑定](domains/video/videos/extension.json) · [工作进程](catalog/videoindexworker/profile.json) · [运维选集](catalog/videoindexops/profile.json)

`datamaintain` 接收域提供的 `maintenance.inspect@1`、`maintenance.repair@1` 与 `maintenance.retention@1` 动作。域的私有适配持有检查条件、集合和序列规则。命令通过所选账本运行器按批调用修复动作，保留 owner 的进度。HTTP 与 minimal 的构建闭包独立于维护执行器。[维护发行](catalog/datamaintain/profile.json) · [命令与权限](../../docs/architecture-upgrade/foundation-review/evidence/13-maintenance.md)

业务时间、可取消等待和安全随机分别按实际用途注入。业务域决定何时取样、输出格式和故障后的事务行为。`system.primitives.clock` 提供 `time.clock@1` 与 `time.wait@1`，`system.primitives.random` 提供 `random.strings@1` 与 `random.bytes@1`。Mongo 的取号及稳定 BSON 键由 `system.mongo.adapters` 分别发布窄端口。域持有计数器规则及自然键参数顺序；宿主、HTTP deadline 和 TLS 使用真实的系统截止时间。[系统原语](system/primitives/extension.json) · [Mongo 绑定](system/mongo/extension.json) · [完整发行消费表](catalog/serverfull/catalog_test.go)

高风险用例在业务裁决处显式消费可选 `audit.recorder@1`，普通扩展无需接线。动作和引用种类在 owner 代码中声明为字面量。只在身份已经证明时填写操作者，持久适配器通过生成选集注入平台。部署的保留天数、检索角色、补投文件及运维调级入口见[审计策略与启用](../../docs/architecture-upgrade/foundation-review/evidence/09-audit-policy.md)。

同一视图以语言、词条和模板名选择输出。各资源 ID 的词条可以同名。将每次调用的参数传入 `View.Render`，静态译文字段与参数分别声明。平台在每个实例的 Init 中加载所选资源，编译并校验所有布局和词条。邮件主题可预先计算，HTML 在使用验证码时按上下文转义。[平台接收者](platform/expression/extension.json) · [编译与渲染](../contracts/expression/compile.go)

上传站点选择 `media.resumable-upload@1` 申请视频直传地址。头像、视频封面和动态分组封面分别使用 `images.avatar@1`、`images.video-cover@1` 和 `images.group-cover@1`。选择自有提供方时，可用独立测试中的三种图片签发、TUS、搜索、审核和修复任务验证完整消费链。[视频注册](domains/video/videos/transfer.go) · [可替换适配验收](../tests/arch/media_replacement_test.go)
