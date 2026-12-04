# 生产接线与兼容入口

六个内置 profile 均使用格式 1 的选集文件。业务叶的清单独立声明格式 2，每个注册动作使用具名的输入、配置、槽和输出。独立归档原件和部署独立装配器的兼容、替换夹具仍调用旧位置解码。新建外部叶的作者指南使用具名示例，冻结的 v1 归档及其读者继续验证。两个同型能力反向声明时必须绑定到具名输出，名字丢失时须在取得外部资源之前拒绝。[生产守卫](../../../../backend/tests/arch/named_production_test.go) · [具名样例](../../../../backend/tests/arch/testdata/archive-bindings/README.md) · [新旧工具实物对照](01-archive.md)

## 六个发行的消费方

从六个内置 profile 的 extcatalog describe 输出核对每个已选能力的名称、版本区间、提供单元和具名输入。43 个生产叶共有 156 个不同的单元。跨发行共解析 425 条实际 requires 接线，106 个不同的提供端点均有对应消费者。minimal 的选集为空。下表的同一单元在不同发行中分别计数。[解析器](../../../../backend/extensions/assemble/plan.go) · [六发行声明图检查](../../../../backend/tests/arch/quadrant_graph_test.go)

| 发行 | 选中单元 | 实际 requires |
|---|---:|---:|
| serverfull | 124 | 373 |
| datamaintain | 28 | 30 |
| maildeliveryops | 5 | 3 |
| videoindexops | 5 | 5 |
| videoindexworker | 11 | 14 |
| minimal | 0 | 0 |

第一次对账发现 `images.avatar@1`、`images.group-cover@1`、`images.video-cover@1` 仍由适配器发布。资产账本接管站点签发后，六个发行对这三个端点的消费数均为零。仓内独立出站探针还读取旧头像键，现通过 `images.planned@1` 先取得对象名及期限，再签发同名对象。替代适配器和社交域的文件仓储夹具也已迁移。原有 Go 嵌入继续通过其受支持的签名调用适配器。[提供者](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/extension.go) · [独立协议消费者](../../../../backend/tests/arch/testdata/outbound/extensions/integrations/protocolprobe/extension.go) · [资产账本](09-media.md)

四个图片适配包的定向测试通过。对同一个外部格式 1 消费者替换两种出站传输，分别实跑成功、拒绝、慢端取消和不可信 TLS，八次进程演练共 22.14 秒。逐次检查授权对象名和 660 秒期限，以及拒绝响应、上游实见的取消和资源释放。冻结的外部 v1 归档另行生成、检查、编译和运行，生成文件 SHA-256 仍为 `aff6401186b4f398af9e2e5211bbada0ded24e0ff88a332a4eeedcd44993b0ff`，进程正常退出。[协议及生命周期验收](../../../../backend/tests/arch/p2_outbound_test.go) · [独立历史读者](../../../../backend/tests/arch/archive_reader_test.go)

## 运行期与旧构造器

| 项目 | 实际读者和结束条件 |
|---|---|
| 装配字典 | 注册函数只能在属于自己的 Scope 内执行 Need、Provide 和 Contribute。宿主结束注册后关闭作用域，请求侧持有已经绑定的窄接口。[Scope](../../../../backend/extensions/assemble/bind.go) · [装配状态验证](../../../../backend/extensions/assemble/plan_test.go) |
| 旧检查入口 | 旧 Go 嵌入仍通过 RegisterMaintenance 生成无报告订阅的 inspect 任务，测试用尚未启动的数据库和事务验证检查任务能在资源启动前注册。内置发行使用 BindMaintenance 的具名注册。移除旧 Go 签名需要独立的外部版本迁移。[注册与检查](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/extension_test.go) · [原兼容约定](02-system-integrations.md) |
| 原生 Go 调用 | 保留旧图片签发、搜索和 JSON 的已发布 Go 入口。原生调用、轮换测试与独立替换消费者继续覆盖这些路径。内置选集按所选适配器的接口装配。外部 ABI 的退出需要相应调用方迁移。[图片](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/extension.go) · [搜索](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/extension.go) · [独立 JSON 调用方](../../../../backend/tests/arch/identity_replacement_test.go) |
| 部署配置 | 五个出站适配器读取各自的预算，老拼写和新拼写同时存在时检查值冲突。各适配器的配置测试和可回切的旧发行仍读取旧拼写。退役须覆盖真实部署的配置与回切窗口。[预算核对](04-vendor.md) · [正式配置指南](../../../../backend/extensions/README.md) |

原先逐符号记录的跨界豁免已经逐项清零。批次 6 删除了读取豁免的守卫分支，本批移除只剩列说明的 TSV 文件。新的公开键、端口类型和业务用例继续由实际声明图、类型分析及语义守卫检查。[类型与键守卫](../../../../backend/tests/arch/neutral_debt_test.go) · [业务语义守卫](../../../../backend/tests/arch/semantic_guard_test.go) · [三个读模型旧工厂](06-projection-retirement.md)

全站 L2、分布式背板、长连接网关、第二存储宿主和远端资产删除仍按消费方、容量和恢复条件启动。资产盘点通过现有数据维护命令显式选择。旧数据、版本和保护期是后续处置的依据。[分批触发条件](../rollout.md) · [交付状态](../panorama.md)
