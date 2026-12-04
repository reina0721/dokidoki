# 分批交付、双路径验收与回滚

[专题总览](00-index.md) · [存储与宿主](02-storage-contracts.md) · [等价设计](04-relational-equivalence.md) · [真实链路](09-end-to-end.md) · [上线扩容蓝图](11-production-roadmap.md)

## 发行基线与替代形态

下表实选数来自批 0 的 Mongo 基线。批 8 收官时，serverfull、datamaintain、maildeliveryops、videoindexops、videoindexworker 和 minimal 的 Mongo 实选数依次为 156、32、5、5、12、0，SQLite 分别为 162、60、6、9、15、0。[终验记录](evidence/batch-8.md)

| 现发行选集 | 入口与实选数 | 两路验证的出口 |
|---|---|---|
| [serverfull](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/serverfull/profile.json#L4) | server，124 | 111 条路由、登录态与业务写、真实出站及 journal，SIGTERM 排空 |
| [datamaintain](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/datamaintain/profile.json#L4) | data-maintenance，28 | 只读巡检/保留，断点修复及复验，资产显式盘点 |
| [maildeliveryops](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/maildeliveryops/profile.json#L4) | mail-delivery-ops，5 | 最小权限查询，分页，CAS 确认；进程不获得发件能力 |
| [videoindexops](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/videoindexops/profile.json#L4) | video-index-ops，5 | 只读 status/manual 与有条件 replay/inventory，核对报表与退码 |
| [videoindexworker](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/catalog/videoindexworker/profile.json#L4) | video-index-worker，11 | 从持久化意图取工，恢复、退避、转人工、干净退出；与 ops/HTTP 共享真值 |
| [minimal](../../../backend/extensions/catalog/minimal/profile.json#L4) | 空选集，0，无独立 main | 构建空 catalog，零未选叶；两路都保留这个控制组 |

**建议采用文件型 SQLite 作为本轮真实关系适配。** 选择可随现有 CGO_ENABLED=0 发行矩阵构建的驱动，锁版本并做许可证、重启、并发和取消检查。主库使用文件、外键、唯一约束、固定事务边界与等待预算；同一文件可供五个独立进程重开。写入忙/快照失败区分于唯一冲突与提交未决。读账号用只读打开，检查 journal/WAL 模式下的授权和打开副作用；表级读写授权、HA、PG/MySQL MVCC 各在原生引擎验。每个用例的事务一致性域在主文件内，关键原子写禁止拆文件。SQLite 事务中再开独立连接写同一文件会争同一写锁；先独立提交的预约、外呼、最后的业务 CAS 明确分段。若保留旧 Mongo 专属 Go 嵌入，隔离测试其外层事务语义，不能以独立 SQLite 写连接假装嵌套已提交。[既有构建基线](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/localrelease/main.go#L102) · [现有小范围替换](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/identity_storage_replacement_test.go#L64)

替代发行是仓内版本化的选集声明。可在 `extensions/catalog/<负载>/relational.profile.json` 保存五份具名选择（`minimal` 复用）；验证打包在隔离 checkout 仅用它们替换同目录 `profile.json` 并重生成。这样选集 ID、所有 `cmd/*/main.go`、catalog.Run、Go 模块与路由均与生产相同；产物用 edition、清单哈希、生成文件哈希和二进制哈希区分。输入名单应是可独立审阅的文件，禁止测试代码临时合成提供者、改 main 或删掉半数路由。所有必选 SDK 适配按能力用协议端点启动；另从同一份 HTTP 形态做逐供应商删叶替换。可在 release 工具中将 staging 自动化，任一目录下编辑同名已检入 Mongo 选集来回切换的工作流不作为发行凭证。[现有 profile 发现](../../../backend/tools/workspace/main.go#L91) · [现有产物追溯](../../../backend/tools/localrelease/inputs.go#L60)

## 分批裁决

每批交付一个可单独编译、可发布的提交组，同时变更成对的提供者、消费者、生成清单、守卫和运行测试。Mongo 六选集每批保持可检查，替代路径从第一组真实消费者开始逐批扩容。中间替代子集按已选业务明确标记；完整替代发行到批 7 才能验收。增加的字段/表/索引先兼容旧二进制；切换只靠已冻结的选集或版本开关。每批保留上一版制品、配置及数据迁移水位。下表保留经确认的各批交付与回滚边界，实际提交和验收结果已归档至专题索引。

| 批 | 交付物与真实消费者 | 独立验收 | 回滚界线 |
|---|---|---|---|
| 0 · 基线（增量补齐） | 封存运行版与数据种子、111 项 wire、CLI 标准输出/错误输出与操作元数据、事务/索引/媒体落点。登记每项标签、原生导入、ABI 所有者和迁移批。 | 现有五进程/hash、空选集、恢复用例、权限与并发用例运行；缺成功/故障样本按所有者补齐。 | 测试和观测独立，可回旧制品；不得通过刷新期望抹差异。 |
| 1 · 适配发现与事务宿主（局部重构） | 为已有叶增加受限的适配注册子包描述、生成器与守卫；用探针和首个有事务的真实仓储消费 SQLite。Mongo 同时输出中立事务、故障映射、writer readiness。 | 普通无标签构建两种小选集；遗漏提供者、错误 major、重复贡献、类型错位在 Build 或编译前报出具体 owner；启动失败按逆序回收。 | 旧根入口和旧 profile 可回装，清理已迁移叶的标签，过渡账按行单调下降。 |
| 2 · 普通维护、审计（重新设计） | 通用执行器＋两套检查点实现、域动作；本地 journal＋Mongo/SQLite 落盘，写/读权限和目标身份验证；先用 serverfull 的现有审计消费者跑 Mongo 注册，关系子集通过真实有审计依赖的私有日志控制入口驱动 ledger；为 SQLite 接首个可执行的域修复（账号 UID 高水位及最小计数表、权威聚合查询）与 inspect/plan/apply/verify。三域资产盘点此时仍在 Mongo 路径，待批 6 关系写模型齐备再双跑。 | 通过维护命令触发一页事务，通过有审计保障的私有控制请求触发事实与补投；只读模式零写入、两个维护进程续跑、错误目的地、ACK 丢失时检查数据和 CLI。 | 旧版读取原有检查点/账本。新格式独立版本；有未决记录时继续用原目标排空或按登记迁回，禁止丢弃 journal 或把旧游标直接交给另一引擎。 |
| 3 · 身份（局部重构） | accounts、profiles、rbac、invitations、verification，以及现有无仓储 avatars 的消费测试；抽出发号、会话锁、身份域应用端口及邮件收据；迁移注册、注销、签发权限、旧登录/部署配置。 | 双后端跑场景 A；模拟注册每步故障与重复 token、权限并发、邮件未知和收据核查，实际 CLI 重开状态。 | 保留旧 ID/凭据、收据版本/修订，先回服务和 provider 组合；旧工具读不到的新收据留新版 ops 处理至清零。 |
| 4 · 社区与资料读模型（局部重构） | blocking、relationships、feedgroups、feed 吸收 feedmongo；按 owner 投影协议供 profiles/视频等联查，真实列表与写用例同批接入。 | 实跑 D 中的关注、分组、屏蔽列表；同批提供 feed.content-page 所需的公开视频只读源（沿逻辑 KVID/权威状态的最小只读投影，从固定关系种子加载，批 6 接上真实发布写者）。比较 count、空页及歧义样本，删 feed 原生适配重建；评论/弹幕和动态随业务写变化的完整 D 在批 6 复跑。 | 旧版从同一原始业务实体读取；投影保留版本/可重建进度，读流量回原选集。 |
| 5 · 资产/个人库与互动（局部重构） | assets、favorites、history、comments、danmaku、tags、votes；图片/流媒体、时钟、随机、引用和会话验证具名注入。将 signedUrl/TUS 旧字段封在边缘，源端点保持可访问。 | 在 C/E 已接通的入口先验头像/封面、真实上传、显式进度、互动、引用回滚及旧数据；视频依赖用批 4 的真实只读模型加当批必需的 posting-author 读端口，选入真实用户。含投稿、完整详情访问触发观看、三源资产盘点与审核的 C/E 在批 6 完成；每叶去掉标签并冷编译。 | 保留预约/历史别名及旧票据有效期，回滚后仍可使用已签发目标；受控投影与日志恢复前不能清除。 |
| 6 · 视频投稿、审核及恢复（重新设计） | videos 写/读、代际、权威版本、索引 worker/ops 与搜索引擎适配；落地可恢复的事务外调用，review 状态/提交权显式化。跑完整场景 B、C、D、E，含 server 投稿产生的权威视频、详情读、三源媒体盘点与受监督索引恢复。 | 在远端写前后、业务提交前后分别硬退出；两套选集各起 HTTP/worker/ops；老租约晚完成、索引部分失败、COMMIT 未决、嵌入外层回滚和 manual 再启。 | 停新领工、保留新代标识；同一意图禁止旧/新 worker 同时无条件确认。确认兼容或排空后启旧 worker；若待处理，回旧 HTTP 配专用新版恢复器直到清账。 |
| 7 · 集成、站点与完整发行（局部重构） | 拆离五种集成的实现名、公共协议和政策/指标旧桥，接 greeting、probes、stagingsecrets 真实路由；把此前各批积累的关系实现组成五负载及空图。用独立协议服务器替代供应商和目录，接实际请求。 | 两个完整发行、111 路由、流 A–F 和四种运维进程；全部能力/贡献/配置/观测归属可查，零 Mongo 依赖，拒绝缺供应商能力的组合。 | 切回旧 provider 的完整制品和已部署键；保留同一逻辑 secret/媒体命名与查找、索引对账和未决投递归属。 |
| 8 · 清债和删叶（局部重构） | 迁移或退役全部登记 ABI，删除旧 build tags、失效的生成变体、架构豁免与冗余桥。v1 SPI 的独立产品测试按真实支持承诺保留，不得混入生产 ABI。 | 两种 release 在物理删目录、空缓存时仍通过相应验证；全部涉改域纯包（含测试）依赖闭包合格；没有无消费者新增单元。 | 支持中的历史 Go 客户用独立兼容制品；保留上一发行可重新部署。遗留离线文件或配置窗口尚未结束，不提前做破坏性收缩。 |

审核、直传与邮件的重构跨批共享同一份端口规格。每个存储批同时提供该域最小的 Mongo 和替代适配、真实用例、运行证据。批 7 的工作是发行整合和五个集成整体删换验证，不能把前批的落地集成或关系语义全推迟到最后。

## 可复现门禁

**编译和选择。** 在各自独立 backend 工作目录，用仓库固定 Go 版本及 workspace 环境，无存储 build tags，检查 host、linux/amd64、linux/arm64。每版每 profile 执行 `go run ./tools/extcatalog generate -profile NAME`、`go run ./tools/extcatalog check -profile NAME`；每个目标都在宿主运行生成工具，向 generate/check 显式传 `-goos TARGET_OS -goarch TARGET_ARCH`，使用 `-reverse` 打乱发现顺序再生成必须产物一致。仅对后续目标 go list/build 设置 GOOS、GOARCH 和 CGO_ENABLED=0。按上表 entry 执行 `go list -deps -json ENTRY` 和 `go build -mod=readonly -trimpath -o OUT ENTRY`，minimal 用 `go test ./extensions/catalog/minimal` 和包闭包。按 ImportPath/Module.Path 结构化检索 `go.mongodb.org/mongo-driver` 及子路径、`system/mongo` 及具体 Mongo 适配路径，目标替代的五个二进制均须零命中。`go version -m OUT` 与 release manifest/绑定哈希互证。不要用主模块 go.mod 出现驱动依赖或 grep 二进制字符串替代编译闭包判定。两种发行的生成清单逐行给出按 owner 的实际选中数及路由/动作集合。[现有闭包验证](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/closure_test.go#L64) · [生成工具参数](../../../backend/tools/extcatalog/main.go#L51)

**独立测试入口。** 保留 Mongo 原有 `go run ./tools/testgate` 和 race 路径、受限角色的真实副本集与恢复演习；现 testgate 启动时强制需要 Mongo URI。新加同一测试门的关系运行方式，只在 Mongo 目标要求该 URI；把通用 HTTP 驱动、业务种子、期望、外部协议服务独立成无驱动测试包，现有 Mongo 私有播种与检查留私有测试入口。关系测试自身 `go list -deps -test` 同样不能引入 Mongo。两个目标分别输出非空且无 skip 的测试事件，并对照同一份 A–F 用例 ID 清单。需运行的 Go 测试可跨目标编译；执行时选择本机或对应原生 runner。CI 不可只因 go test 串完成就认定未运行的外部/子进程测试通过。[testgate 的 skip 判定](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/testgate/main.go#L41) · [现 URI 前置](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/testgate/main.go#L106) · [旧身份夹具的数据库入口](../../../backend/tests/compat/identity_wire_test.go#L28)

**架构红线。** 在现有 tests/arch 的 manifest、AST、go/types、传递依赖及隔离 checkout 检查上加以下约束：

- 根业务清单、公共 API、transport/usecase/port、普通 system/platform 禁止出现 mongo.* / bson / 原生句柄、SQL 片段、具体厂商字段、物理集合/表名与按字符串定位服务。追踪别名、嵌套结构、返回值与函数间数据流；拒绝隐式跨域接口断言切换功能。字面量兼容限定到具体旧 DTO/错误/配置翻译函数，附消费者和金样。私有驱动包与适配注册包只对其申明的实现开口。拒绝把驱动藏进 any、map 或全站 CRUD/查询表达式。[现有扫描范围](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/neutral_ports_test.go#L170) · [已退名的三个键](../../../backend/tests/arch/neutral_debt_test.go#L46)
- 发现并验证适配子清单、完整源指纹及其实际注册包；拒绝从业务根导入任一适配、从相邻叶导入 Go 类型、以 build tag 选择存储和来自测试的“只要有人引用就合法”豁免。测试种下匿名别名/隐藏 driver、伪造中立键、无 ID 贡献、错误提供者、同名异型、限定 OS 的有效源码等正反例。组合查询只能用登记的只读源，SQL migration/权限脚本与读模型一并检查。[现有发现范围](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/named_production_test.go#L62) · [旧投影规则](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/projection_ownership_test.go#L23) · [旧嵌入例外](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/native_embedding_test.go#L101)
- 在一次性 checkout A 物理去除 Mongo 宿主、所有 Mongo 注册子包及其叶内深层实现、旧 feedmongo 整叶和 Mongo 独占测试支持，使用新的私有空 GOCACHE，重生并启动完整关系发行；B 对称删除关系宿主、注册子包和叶内深层关系实现，独立冷缓存下重建完整 Mongo 发行；C 对每种集成删去原 provider，以替代外部端点和实现重建，消费端文件散列相同；D 故意删必选提供者验证准确报 owner/能力、零监听、零打开账本。负例允许生成诊断产物，运行或 check 必须拒绝，不能把“编成诊断壳”计为通过。保留生成日志、依赖图、启动输出、权威状态和退出码。删除实验只在临时副本操作。[现有 feed 删叶](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/feed_reader_replacement_test.go#L152) · [旧标签替换范围](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/identity_storage_replacement_test.go#L16)

**行为、容量与发布。** 相同逻辑种子双跑 [六个场景](09-end-to-end.md) 与 [逐路由表](07-route-ledger.md)，包括两个进程、两连接、部分失败、最多一次的外部副作用/允许的幂等重投、持久游标与权威状态。统计固定页 1/20/200 项的往返数，批量窗口以内多读项不得线性多发 SQL；声明的页前过滤须有解释计划，完整列表沿用原预算与失败原子性。测固定机器/数据的直连与替代 p95、p99、峰值堆、池等待、审计与意图积压、排空后活跃资源数；建议相同发行同后端连续三轮 p95 或峰值堆回退超过 10% 即暂缓该批并解释差异。SQLite 吞吐不作生产 PG/MySQL 的容量依据。稳定字段/状态与外部副作用数不容许有误差。[原列表容量](../../../backend/tests/compat/video_list_capacity_test.go#L22) · [实际观看压力](../../../backend/tests/compat/watch_confirmation_test.go#L197) · [详情基准](../../../backend/tests/compat/video_detail_capacity_test.go#L29)

每批评审记录应能回答四个问题：哪一个真实实现已归位、谁以哪个 v2 端点接它、宿主和请求如何结束、哪个真实消费端观察到了哪一条数据和失败结果。缺任一附件，该批保留上一发行。最后重跑 doccheck、六选集（含空图）、五个等价关系负载、目标平台冷构建与物理删换，再评估 [重型依赖启动条件](11-production-roadmap.md)。
