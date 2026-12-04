# 新增扩展

生产叶使用 manifest format 2。每项 `requires`、`contributes`、`accepts` 用 `to` 指向注册入参或其导出字段，每项 `provides` 用 `from` 指向具名结果或其导出字段。生命周期和配置分别写 `unitSink` 与 `settings`，loader 同时标明 `loadMode`。单端口可以直接绑定整个参数；多端口使用按字段赋值的 Go 结构。单一兼容版本可写成 `"range":"1.0"`。运行 `go.ps1 run ./tools/extcatalog describe -profile serverfull` 可查看该目标选中单元的完整版本区间和所有绑定端点。发行仍需 generate、check 及 Go 编译。[动态流输入](domains/community/feed/extension.go) · [同型输出](system/primitives/extension.go) · [完整映射和诊断](../../docs/architecture-upgrade/community-evolution/binding-design.md)

同一个发行可以同时选择 v1 与 v2 的外部叶。格式由每份 `extension.json` 的 `format` 指定。六个发行的 `profile.json` 继续使用格式 1，叶的 SPI 版本按自己的协议区间填写。新建叶采用格式 2；独立归档中的格式 1 清单保留给仍按旧位置读取的部署。新工具能在同一选集中消费这两类清单，冻结的旧工具遇到格式 2 会拒绝。替换部署时将生成器、叶清单、选集和生成结果配套留存。[外部归档的具名模板](../tests/arch/testdata/archive-bindings/README.md) · [已发布格式的读者](../tests/arch/archive_reader_test.go)

单元声明只使用一个具名输入根和一个具名输出根，按实际需要省略任一侧，注册函数末尾返回 `error`。接收贡献的单元声明 `factory`、`method`、`identity` 以及可选 `ownedMethod`，注册时仅交付构造结果或生命周期回调。实际客户端连接、监听与任务启动属于宿主生命周期。同一 Go 类型可以承担两种业务能力；在消费测试中分别送入可辨认的值并检查最终去向，能发现作者显式互换两个合法字段的错误。[双向跨格式与反序消费测试](../tools/extcatalog/named_wiring_test.go) · [生产具名守卫](../tests/arch/named_production_test.go)

每个叶目录持有自己的 `extension.json` 和注册代码。从[机密读取路由声明](domains/site/secrets/extension.json)、[注册函数](domains/site/secrets/extension.go)和[实际处理函数](domains/site/secrets/internal/httpapi/handler.go)开始。声明写明稳定 ID、端口版本、必需能力和贡献槽。提供者可在自己的 `api/` 发布输出类型，也可直接提供标准库类型（如遥测的 `*slog.Logger`），消费方在本叶构造器声明所需的窄接口。生成的发行包导入双方并校验赋值，叶之间直接导入其他叶的包（含 `api/`）会触发守卫。私有实现放在各叶的 `internal/`。[提供者示例](internal/dbconn/connection.go) · [生成绑定](catalog/serverfull/catalog_gen.go) · [导入守卫](../tests/arch/imports_test.go)

| 新增内容 | 落位和活模板 |
|---|---|
| 宿主资源、传输或配置源 | `system/<名称>/`，参照 [HTTP](system/http/extension.go)、[配置源](system/config/extension.go) |
| 跨业务策略 | `platform/<名称>/`，参照[会话守卫](platform/sessionguard/extension.go) |
| 可复用的文本或 HTML | 将布局、译文和加载函数放在资源所属叶。资源单元向 `expression.resources@1` 贡献唯一 ID；消费单元按需取得 `expression.renderer@1`，在初始化后用该 ID 取得视图。[verification 的资源](domains/identity/verification/internal/mailcopy/embed.go) · [跨叶协议](../contracts/expression/expression.go) |
| 业务用例与路由 | `domains/<identity、community、library、video 或 site>/<名称>/`，参照[轻量机密读取](domains/site/secrets/extension.go)或[视频](domains/video/videos/extension.go) |
| 外部服务适配 | `integrations/<名称>/`，参照[图片签名](integrations/imageupload/extension.go) |

将所需单元加入目标发行的 [profile.json](catalog/serverfull/profile.json)。从仓库根运行下列命令，对其他发行替换 profile 名。全量验证使用 `DOKIDOKI_TEST_MONGODB_URI` 指定的专用可写副本集。

```powershell
.\backend\tools\go.ps1 run ./tools/extcatalog generate -profile serverfull
.\backend\tools\go.ps1 run ./tools/extcatalog check -profile serverfull
.\backend\tools\go.ps1 --task verify
```

已有协议、当前接线和待交付能力在[底座全景](../../docs/architecture-upgrade/foundation-review/panorama.md)中分别标出。选中单元按自己的私有段获取配置；当前 HTTP 接受路由与管线，站点 probes 接受就绪项，full 通过 `domains.probes.require-writer` 消费 `storage.write-readiness@1`，默认由 `system.database.readiness` 检查当前可写主节点。独立 worker 可单选数据库池，池接收 `database.setup` 的被动准备，validation 接受规则。新增任务入口见[交付形态指南](../cmd/README.md)。

运维核查通过 `verification.delivery-statements@1` 读取投递记录。`domains.verification.mail` 使用 `verification.committed-delivery@1` 在原预留事务中记账，后者由 `domains.verification.committed-delivery` 提供。SMTP 适配按一次实际投递提供结果分类。只读运维发行选择投递记录、时钟与独立 Mongo 池。[邮件域绑定](domains/identity/verification/mail_binding.go) · [运维选集](catalog/maildeliveryops/profile.json)

在线审核与删除、视频索引修复任务和运维发行都依赖 `videos.index-intents@1`。视频域拥有业务键、索引语义和按代确认，Mongo 提供事务与连接。索引提供方通过 `video-search.projection@1` 确认具名投影或撤回操作，通过 `video-search.candidates@1` 为搜索返回候选视频 ID。公开可见性仍由视频主库判定。自定义发行若选择 `domains.videos.management-http`，须一并选择 `domains.videos.index-intents` 和 `domains.videos.index-preparation`，以便在启用索引时确认证据存储。Go 嵌入方和生成绑定使用具名业务端口传递索引与账本。长期任务及人工入口在各自发行内运行。[在线绑定](domains/video/videos/extension.json) · [工作进程](catalog/videoindexworker/profile.json) · [运维选集](catalog/videoindexops/profile.json)

`datamaintain` 接收域提供的 `maintenance.inspect@1`、`maintenance.repair@1` 与 `maintenance.retention@1` 动作。域的私有适配持有检查条件、集合和序列规则。命令通过所选账本运行器按批调用修复动作，保留 owner 的进度。HTTP 与 minimal 的构建闭包独立于维护执行器。[维护发行](catalog/datamaintain/profile.json) · [命令与权限](../../docs/architecture-upgrade/foundation-review/evidence/13-maintenance.md)

业务时间、可取消等待和安全随机分别按实际用途注入。业务域决定何时取样、输出格式和故障后的事务行为。`system.primitives.clock` 提供 `time.clock@1` 与 `time.wait@1`，`system.primitives.random` 提供 `random.strings@1` 与 `random.bytes@1`。域的私有存储适配持有取号及索引规则，内部主键统一采用纯标准库 RFC 9562 UUIDv7（`contracts/infra/entropy`）。宿主、HTTP deadline 和 TLS 使用真实的系统截止时间。[系统原语](system/primitives/extension.json) · [事务内 UID 取号](domains/identity/accounts/internal/store/account.go) · [UUIDv7 原语](../contracts/infra/entropy/uuidv7.go) · [完整发行消费表](catalog/serverfull/catalog_test.go)

高风险用例在业务裁决处显式消费可选 `audit.recorder@1`，普通扩展无需接线。动作和引用种类在 owner 代码中声明为字面量。只在身份已经证明时填写操作者，持久适配器通过生成选集注入平台。部署的保留天数、检索角色、补投文件及运维调级入口见[审计策略与启用](../../docs/architecture-upgrade/foundation-review/evidence/09-audit-policy.md)。

同一视图以语言、词条和模板名选择输出。各资源 ID 的词条可以同名。将每次调用的参数传入 `View.Render`，静态译文字段与参数分别声明。平台在每个实例的 Init 中加载所选资源，编译并校验所有布局和词条。邮件主题可预先计算，HTML 在使用验证码时按上下文转义。[平台接收者](platform/expression/extension.json) · [编译与渲染](../contracts/expression/compile.go)

上传站点通过 `assets.video-stream@2` 预约视频直传，由资产用例向 `media.resumable-upload@1` 申请地址。头像、视频封面和动态分组封面分别消费 assets.avatar、assets.video-cover、assets.group-cover，资产用例先分配并持久化稳定对象名与到期时间，再经 media.image-upload 签发。选择自有提供方时，可用独立测试中的三种图片签发、TUS、搜索、审核和修复任务验证完整消费链。[视频注册](domains/video/videos/extension.go) · [可替换适配验收](../tests/arch/media_replacement_test.go)

持久化叶在原根包通过具名注册接收 `database.connection`，将引用传给本叶私有仓储。本叶的 `database.setup` 准备以候选连接创建原有约束，返回后候选访问失效。业务结果、投影及审核继续通过领域端口传递。替换整个叶或其存储时，移除未选择的注册及其私有实现，使用常规 `go build` 验证剩余选集。[连接边界](internal/dbconn/connection.go) · [身份存储替换](../tests/arch/identity_storage_replacement_test.go)
