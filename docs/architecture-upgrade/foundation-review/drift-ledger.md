# 当前代码、参考图与既有文档的漂移对账

审阅基线为 2026-12-02 的本地工作树，交付时核对的后端版本为 `83a3c613032fe4025b482a227ca1a38ba4372427`。以下定位用相对路径、声明 ID 和函数名。参考工作树分别核过 HEAD，与 `.references/AGENTS.md` 的 backend `5eb7371d`、web `f837adbf`、console `41dbf679` 一致。参考提交用来辨认兼容行为，当前 Go 代码决定所有者。本文把旧方案中有价值的历史约束保留为回归线索。

## 先按实际调用读架构

1. `cmd/server/main.go` 处理信号和退出；`extensions/catalog/serverfull/run.go` 调 `assemble.Build → host.New → Start → Wait → Stop`。启动预算在发行侧为 15 秒加各单元的 InitBudget，正常关闭设独立 25 秒预算。审计基线的生产命令只有 server。批次 13 增加 [data-maintenance](evidence/13-maintenance.md)。14 增加[视频修复工作进程与运维命令](evidence/14-video-index.md)，15 增加[邮件投递运维](evidence/15-delivery.md)。archive 与 kernel-only 是独立消费实验；增加实际可独立运行的形态才配新的 cmd 与 profile。[完整发行](../../../backend/extensions/catalog/serverfull/run.go) · [外部工程实验](../../../backend/tests/arch/archive_consumer_test.go)
2. `kernel/go.mod` 无第三方依赖。graph 排序带原因的边，bind 限定读写并封存，host 管理 Init/Start/Quiesce、任务及资源账本，operation 复制值，bus 实例管理有界队列。contracts 只依赖标准库和 kernel。产品模块容纳四类叶，目录分类不决定运行顺序。真实守卫还排除 kernel 的 net/http，拦截若干产品字段，验证独立可执行程序。[源码守卫](../../../backend/tests/arch/imports_test.go) · [模块闭包](../../../backend/tests/arch/closure_test.go)
3. 叶清单与 profile 输入生成器。严格 JSON shape 检查、目标平台下的 Go 签名扫描、生成的泛型适配及编译共同成立；`assemble.Resolve` 检查版本、唯一提供者、显式选择、孤儿槽与环。Build 校验 catalog、选取配置键、运行 owner loader、调用 Register、关闭本单元视图，最后 Seal。构造期错误先于监听与业务库 I/O；读取选中配置源本身属于绑定前 I/O。运行期只持窄端口、值和标准 ctx。[严格解码](../../../backend/tools/extcatalog/internal/scan/json.go) · [建图](../../../backend/extensions/assemble/plan.go) · [绑定与配置](../../../backend/extensions/assemble/start.go)
4. 审计基线 83a3c613 有 5 个 system、4 个 platform、20 个 domains、5 个 integrations 叶，共 34 份产品清单。叶内共 76 个可选单元；serverfull 全选，minimal 选 0。跨叶依赖通过生成包把提供者输出赋给消费方签名；生产叶间直接 import（包括别叶的 api）被拦。只有需要跨所有者传递的名义类型才应评估进入 contracts。实际收集槽为 `transport.http.routes`（111 项）、`transport.http.layers`（5）、`transport.http.probes`（1）、`mongo.setup`（12）、`validation.rules`（1），均为 major 1。4 个槽以 afterContributors 形成边，mongo.setup 是被动准备项。[生成实例](../../../backend/extensions/catalog/serverfull/catalog_gen.go) · [五类声明的共同协议](../../../backend/contracts/spi/manifest.go)
5. 业务分布为 identity 6、community 4、library 2、video 5、site 3。稳定 ID 如 `domains.videos.read-http` 不含目录大类；operation owner 如 `video-read` 另有对外观测含义。对外冻结 107 个业务 method/path、2 个显式 HEAD、2 个探针；协商出的响应另验。判据来自独立冻结表和实际装配，领域数、路由组数、贡献数、单元数不能混算。[独立路由表](../../../backend/tests/compat/route_inventory_test.go) · [准备顺序](../../../backend/tests/compat/setup_order_test.go)

## 审计当时的漂移与修订去向

| 对账对象 | 当前证据与差异 | 后续修订与约束 |
|---|---|---|
| 附图中的目录 | cmd、三个模块、四类叶、两个发行、五个业务大类均能定位。附图列主要文件，另外还有 `contracts/transport/codec.go`、`assemble/template.go`、`tests/support`、`tools/workspace`、`tools/testgate`。HTTP 的 probe 接收者在 site/probes；Mongo 的 indexes、bson 实现也属自己的 internal。 | 导航按职责链接当前目录。图中的其他 worker、i18n、clock、cache 等位置是待论证的议题，逐项结论见三个专题和配置发布专题。 |
| 两份早期总方案与 01 诊断 | `docs/architecture-upgrade-plan.md` 写 foundation、扩展 sdk、叶子 go.mod、overlay、Fx；`docs/wheel-replace-plan.md` 和 01 文件族仍指 internal/{app,handler,repo,...}。真实为 kernel/contracts/产品三模块、入库 catalog_gen.go、纯构造、无 Fx/dig；`TestFinalRetirement` 主动阻止回迁。 | 早期方案保留历史标签，从常驻入口移除“当前实现”表述；历史路径写成历史文本，现状另链接真实所有者。01 逐文件、身份、社区、视频、隐藏行为和一致性页用相同基线标签。 |
| 01 路由与 setup 底账 | 111 条路由口径仍成立；“十项”是旧分组。当前独立顺序为 rbac、accounts、profiles、invitations、factors、block、video-management、video-tag、video-vote、history、video-comment、favorites；原 order 20 拆成三个 suborder。 | 标出旧/新口径，指向 `verifySetupOrder`；运行时仍由每叶声明，兼容 oracle 继续手工独立。 |
| 02 内核、上下文、03 贡献协议 | 示例省略 `Unit.InitBudget`；实际 `operation.Info` 仅四个字符串；`With` 覆盖整个值。SPI format 1 / host 1.0，其真实字段含 `Load/ConfigSource/Accepts/AfterIfSelected/Config`、`Need.Fallback`、receiver 的 factory/method/identity/ownedMethod。没有通用 hook 注册器。 | 稳定字段指向代码与 SPI v1 金样；设计示例单列。request locale 不写入内核；引用完整 register 示例直接链接本仓库。[执行原语](../../../backend/kernel/host/app.go) · [SPI fixtures](../../../backend/contracts/spi/testdata) |
| 03 扩展位中的“预留协议”“真实生产者” | `config.Revision/Watcher`、`telemetry.Counter/Tracer`、`transport.Codec[T]`、lifecycle/health 载荷都有源码。serverfull 没有它们的 watch/export/codec 选择或事件桥；`host.Options{}` 与 contracts 中载荷定义本身不会发布通知。整站真实 logger 输出为 `*slog.Logger`。 | 常驻矩阵分列“已声明类型、已绑定 provider、实际消费、验收”。本轮已有场景的观测、驱动、出站从未来假设移入实施。纯预留以触发条件说明。 |
| 图中日志与出站、配置层级 | webpolicy 贡献五层；访问日志处在路由外，router 到 handler 才写 operation。HTTP socket 和 outbound HTTP 池各有 owner。CF/ES/AWS 接 HTTP 视图，SMTP 自建 SMTP 会话。config 只提供启动快照，owner 自己解析，源层另知道发件地址别名。 | 四类叶保持，各项决策见专题。追踪、日志、审计、出站重试不能因“都横切”放进同一个中间件。发件地址兼容见配置批次。 |
| 扩展 README、03 所有权及 onboarding | “提供者 api 持有跨扩展契约”容易被读成消费方可 import。实际 `importViolation` 对不同叶直接依赖一律报错。生成包知道双方，consumer 的 struct/interface 承接所需字段。 | 扩展指南增一个真实 provider→生成赋值→consumer 示例，列出负例；文档中的建议按当前 guard 重写。路由 operation owner 和贡献 owner 分列。 |
| 04 发现、守卫、05 技术选型、06 迁移/验收 | 仍可见“现有 Fx”“未来实施”“P0–P6”；仓库已经有严格 JSON、生成源校验、独立归档任务、物理删叶及替换、闭包与违规夹具、Linux verify/race 和发行对照。05 版本候选不能证明依赖启用（OTel 间接依赖，SDK exporter 没有进入当前选集）。 | 04 对接真实 test 函数及覆盖边界；05 区分 go.mod 中直接/间接和本轮候选；06 标历史验收，当前通过状态须链接本次运行证据。03 协议演进文内旧 repo/handler 链接改到当前所有者。 |
| distill-spec 的来源、错误及运行配置表述 | 文件混合固定 TS 行为、Go 行为及既往验收。如“搜索连接当前跳过 TLS”与当前 ES transport 及 TLS 试验不符；日志支持 debug、空值 info、非法值报字段错误；Mongo 可用完整 URI。CORS 由 webpolicy 注册；守卫对拒绝有专属清头行为。邮件部分的 mailTitle/mailHeading 与英文二次回退来自旧服务。Go 读取 subject/instruction/notice，未知场景报错；九份 notice 固定 30 分钟，两个用途的 TTL 可配置。接口末列大量指已退役 handler 测试。文末 142 项是历史记录。 | 逐行分清 TS 来源、客户端消费、Go 兼容判据和部署待证；用叶 acceptance/compat 替换失效测试映射；不能借修文档修改 wire。[拒绝分支](../../../backend/extensions/platform/sessionguard/internal/guard/permit.go) · [出站替换实验](../../../backend/tests/arch/p2_outbound_test.go) |
| 工程入口、缓存、常驻导航 | Task `check` 经 workspace 枚举所有 profile，只读比较；generate 是开发者显式写出。verify 依赖 vet 后跑 testgate，要求专用可写副本集且拒绝 skip。race 的产品范围是 extensions 和 compat，另跑 kernel/contracts；CI 对两个 Linux 架构校对镜像二进制字节。AGENTS 和 .references 在本地被 .git/info/exclude 排除。 | 入门和 CI 共享可交付的 cmd/扩展 README，协作者不能依赖本机专有路径或把 .references 当 CI 必备。区分 check、generate、verify、race、release；补当前缺少的运行烟测和发布证据。[任务定义](../../../backend/Taskfile.yml) · [CI](../../../.github/workflows/backend.yml) |

## 链接清理的可核对底数

审计前对根 README、根 AGENTS、两份 backend 指南及 docs 下全部 Markdown 共 32 份扫描本地行内链接。去掉围栏代码，只校验文件部分，允许本机存在的 .references，不计外链、页内锚及代码示例。12 份含 393 次指向不存在文件的链接（同一链接多次出现分别计）。以下是按文件的工作量，不能用一个批量前缀替换处理一对多的所有者拆分。

| 既有文档 | 失效出现次数 | 核对人应走的入口 |
|---|---:|---|
| architecture-upgrade-plan / wheel-replace-plan | 61 / 13 | 归档原提案，剥离当前规范措辞 |
| 01 community-files / identity-files / routes-and-setups / video-consistency | 5 / 5 / 144 / 32 | 各域叶、独立路由 oracle 和 setup 顺序 |
| 03 protocol-evolution / 04 arch-guard-rules / 04 discovery-and-build | 2 / 2 / 1 | SPI 金样、tests/arch、extcatalog |
| 05 minimal-custom-scope / 06 review-and-gates | 5 / 2 | 对应叶、tests/support、现行 CI |
| distill-spec | 121 | 各路由协议夹具、叶 acceptance 和固定前后端调用 |

链接可达不代表文字仍准确。其余 20 份仍按上表各专题复核所有者、状态及页内锚。常驻指南从代码链接取事实；旧实验若没有可访问的历史提交，只保留路径文本和时间身份，不能把失效链接指向“看起来相近”的任意测试。执行顺序、验证和退出条件见[分批计划](implementation.md)。

批次 00 将历史诊断、固定版本兼容信息与现行 Go 落点分别标注，并为 111 个显式路由建立实际断言索引。上述 393 次为修订前底数。批次 16 以锁定解析器和固定 Git 对象验证当前文档、锚点及参考链接。当前 41 个产品叶、117 个单元均有实际选集，站点、数据维护和后台独立发行各取所需。[末批守卫](evidence/16-guards.md) · [当前各发行清单与范围](evidence/16-final.md)。[本轮结果与证据](evidence/00-baseline.md) · [逐路由与 setup 对账](../01-current-state/routes-and-setups.md)
