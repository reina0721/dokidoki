# 审阅、实施与回切门禁

[专题总览](README.md) · [分批实施](rollout.md) · [既有发布及隔离恢复边界](../foundation-review/gates.md)

## 设计审阅的文档门禁

在仓库根逐条执行并检查退出码。第一条验证文档检查器本身，第二条检查当前工作树的 Markdown 链接、标题锚点、源码行号、路径大小写及固定参考提交。第二条输出的 `issues` 必须为零。证据在 `backend/.cache/architecture-evidence/ci/documentation-links.json`，用其中的 gitHead 和 scopeSha256 对应本次提交与实际文档树。[检查实现](../../../backend/tools/doccheck/check.mjs) · [检查器测试](../../../backend/tools/doccheck/check.test.mjs)

```powershell
node --test backend/tools/doccheck/check.test.mjs
node backend/tools/doccheck/check.mjs
```

设计审阅阶段用 `git status --short --untracked-files=all` 对照开始时的工作树，检查设计文档范围与固定参考源码。进入实施后，每批运行受影响的门禁并保存实测记录，最终集中验证当前候选。当前状态和结果列在[实施全景](panorama.md)。

## 任一实施批次如何签收

| 四项证据 | 合格条件 |
|---|---|
| 实现归位 | 指明叶、真正拥有的业务状态/机制与薄入口。私有实现只在本叶 `internal/` 深入。静态短句与确定性纯函数可以直接随消费包链接。无真实调用者的 Redis、SQL 宿主、网关、回收 worker 只保留蓝图及触发条件。 |
| 声明、命名与所有权 | 列出所选单元、版本、提供/索取、提交/接受槽、to/from 或现存明确映射、真实消费符号和产物。发行单元实际参加装配。资源只有一个关闭者，Init/Start 成功取得每份资源后立即登记到 host；第二份失败、初始化取消、正常停机均核对逆序释放。无需 I/O 的单元直接说明其无释放义务。[资源账本](../../../backend/kernel/host/resources.go) · [释放顺序与保留语义](../../../backend/kernel/host/drain.go) |
| 三条链 | Build 时绑定真实 typed 端口且可证明封存，错误和 panic 同样清理视图。运行时每个持续工作者有实际 Start、Quiesce、宿主监督、取消与退出；忽略取消时报告 outstanding/retained，依赖资源保持可诊断状态。真实请求从入口把标准 context 传到仓储或上游，阻塞时取消只影响应受影响的工作，ctx 中只携带受控元信息。禁止从 handler、任务或 ctx 查服务表。[装配](../../../backend/extensions/assemble/start.go) · [监督](../../../backend/kernel/host/supervisor.go) · [已有红线](../../../backend/tests/arch/thin_entry_test.go) |
| 消费、淘汰与回切 | 从选中 profile 的真实 HTTP/运维/worker 路径触发一次。保存旧/新外部输出、持久终态、调用次数与副作用顺序。列出已移除的旧键、包、调用者和资源；兼容桥要有实际消费者、撤销条件。经物理删叶或替换后重新生成、冷编译、运行，再用配套的旧 profile/配置/实物做一次回切。 |

每批留存旧基线与候选的 revision、dirty 状态、profile、目标、输入 fixture、测试名、退出码、可回切产物摘要、已知限制。用例先注入一个足以违反目标的反例，看到指定断言失败，再恢复正确分支重跑。只列测试文件名或只声明“可以替换”不足以签收。

## 架构守卫和兼容验收

| 门禁 | 正例、反例与通过条件 |
|---|---|
| 逐域 wire | 逐 method/path/分支固定独立原始 HTTP 金样，包含 status、public header 的值与重复顺序、Set-Cookie 全部属性、正文原始字节和 JSON 字段缺席/空/null/false/0。用独立 fixture 固定时间、nonce、数据库 ID、供应商回包和动态 URL，单列由传输生成的易变头。校验 HEAD 无正文、OPTIONS/Allow/CORS、断连、历史 GET 的写入、TUS POST 及错误头、空列表、恶意或错误输入转换、不完整 JSON、权限拒绝、先后写 Cookie 与上游尝试。若 body 字段和消息相同但字节顺序/空白不同仍判失败。登录态双主体、遮蔽、已撤权以及不同分支共用旧提示均必须区分。[逐域底账](wire-inventory.md) · [路由清单](../../../backend/tests/compat/route_inventory_test.go) · [真实 HTTP](../../../backend/tests/compat/reverse_http_test.go) · [Cookie](../../../backend/tests/compat/cookie_write_origin_test.go) |
| 四象限与去驱动/厂商 | 对所有声明和各 profile 的已解析图分别检查主动 requires、被动贡献、After 与未选/optional。Go import 加类型递归展开 aliases、struct 字段、接口方法、泛型和返回值，检查 contracts、业务 api、HTTP/用例及平台。负例含底层索取上层、假通用 Database 返回 Mongo、map 包装 BSON 运算符、供应商能力键；正例含驱动私有 adapter、已有兼容字段与合法被动贡献。每个错误报告 owner、符号、键或边、路径和允许归位。历史例外只随真实迁移缩减。[图及守卫分工](boundaries.md) · [逐边底账](dependency-inventory.md) · [导入守卫](../../../backend/tests/arch/imports_test.go) |
| 语义结果与表达净退 | 直接用标准 ctx 调纯用例验证事实，再经旧 HTTP 投影验证字节。扫描已迁包的 HTTP DTO/Reply、业务结果文案、错误透传、Map 和 Sprintf 数据流；英/中、常量拼接、转义文字、间接 helper 都有反例。技术日志、用户输入、旧协议枚举与叶内表达词条为正例。删叶后构建闭包及二进制均无该叶独有词条，删前先证实测量能捕获该标记。保留邮件的 fallback、HTML 转义和实例隔离。[表达与资源](expression.md) · [资源移除实验](../../../backend/tests/arch/expression_removal_test.go) |
| 同型错接 | 把两个同型值 A/B 同时送往两个真实消费字段，分别随机/反序 requires、provides、输入输出型字段及同型贡献槽。每次编译运行均观察同一 A/B 去向。重复/漏字段在生成前拒绝，不同方法集或名义角色交换必须拒编，人为将完全同型合法映射对调必须使手写行为金样失败。v1 错接基线要复现；v1/v2 reader、选集、构建条件、外部 template 和两实例组装分别验收。[具名矩阵](binding-design.md) · [生成器已有夹具](../../../backend/tools/extcatalog/main_test.go) |
| 物理删除 / 提供者替换 | 在独立临时 checkout 带走源叶及资源，原 full 保留必需项时首个配置/DB/监听调用前报告 owner/缺项；合法缩减选集重生成后冷编译、运行一个幸存路径，用 `go list -deps` 与实物确认缺叶。用另一实现替换身份、权限、出站或存储后，运行相同用例核对持久副作用及旧 wire。SQL/第二云蓝图触发后增加一个真实替代宿主/协议集成，内存替身只能验证上层边界。每个新策略做关闭、移除、缺接收者三例。[收藏删叶](../../../backend/tests/arch/favorites_removal_test.go) · [身份替代](../../../backend/tests/arch/identity_replacement_test.go) · [权限缺失](../../../backend/tests/arch/permission_provider_test.go) · [出站替换](../../../backend/tests/arch/p2_outbound_test.go) · [编译闭包](../../../backend/tests/arch/closure_test.go) |

## 选集、三模块、race 和本地交付

以下 PowerShell 从仓库根运行，以生成器或 schema 影响全部选集为例。若改动只影响一个发行，第一轮只生成受影响的 profile；第二轮仍检查全部六项。最小发行是 Go 包；五个命令各有自己的实际 profile。

```powershell
$reviewProfiles = 'serverfull','minimal','datamaintain','maildeliveryops','videoindexops','videoindexworker'
foreach ($reviewProfile in $reviewProfiles) {
    .\backend\tools\go.ps1 run ./tools/extcatalog generate -profile $reviewProfile
    if ($LASTEXITCODE -ne 0) { throw "catalog generation failed for $reviewProfile" }
}
foreach ($reviewProfile in $reviewProfiles) {
    .\backend\tools\go.ps1 run ./tools/extcatalog check -profile $reviewProfile
    if ($LASTEXITCODE -ne 0) { throw "catalog check failed for $reviewProfile" }
}
.\backend\tools\go.ps1 build ./extensions/catalog/...
if ($LASTEXITCODE -ne 0) { throw 'catalog compile failed' }
.\backend\tools\go.ps1 --task verify
if ($LASTEXITCODE -ne 0) { throw 'three-module verification failed' }
.\backend\tools\go.ps1 --task race
if ($LASTEXITCODE -ne 0) { throw 'race verification failed' }
.\backend\tools\go.ps1 release
if ($LASTEXITCODE -ne 0) { throw 'release failed' }
```

运行 generate 后也须检查其退出码。使用 `DOKIDOKI_TEST_MONGODB_URI` 指向专用可写副本集，审计权限测试从 PATH 找 `mongod` 或通过 `DOKIDOKI_TEST_MONGOD_EXE` 指定。verify 依次 vet、testgate，三个 Go 模块均跑未缓存测试，校验每个测试的 pass、零跳过、完整结束；race 需 CGO 工具链，覆盖 kernel、contracts、产品 extensions/compat，arch 的物理实验由 verify 覆盖。Windows 缺 CGO 环境可在同一候选的 Linux runner 从 backend 执行 `make race`。保存两次 `backend/.cache/architecture-evidence/ci/run-*/` 各自的 kernel/contracts/product JSONL。release 检查目标选集，构建本机及 Linux amd64/arm64 五个实物，检查每件 SHA-256、ProfileSHA256、BindingSHA256 与依赖闭包。生成、字节 check、真实编译、执行与停机各留单独结果。[Go 包装器](../../../backend/tools/go.ps1) · [Task 入口](../../../backend/Taskfile.yml) · [testgate 判定](../../../backend/tools/testgate/main.go) · [实物与目标](../../../backend/tools/localrelease/README.md)

## 并发、异常与失效实验

按同机器、同副本集/索引、同上游延迟、同样本分布对比旧版、新版关闭和新版启用。分别跑冷启动、预热、突发、长时间稳态、依赖中断、耗尽与排空。记录请求数、实际并行度、响应分位、错误分类、拒绝、DB 命令/重试、池等待、heap/RSS、allocs、GC 时间、goroutine 和副作用确认。全部阈值须在开启前签收，以下为台架建议而非生产 SLO。

| 专项 | 推荐负载与验收信号 |
|---|---|
| L1/并发合并 | 按 1/32/128 读者、同键/1,000 冷键、10 倍基数、热点撤销、空值、慢加载、最后等待者退出分别测。一个允许范围内的同版本并发冷键只启动一个 loader；进程内条目/字节/等待者/工作者均不超过设置的硬边界。两个用户的可见性、权限变更、下架后投影与每次 GET 副作用完全一致。新旧 writer、迟到回源、L2 断线与乱序失效若不能维持安全，关闭该模型缓存。[热读参数与启动阈值](hot-reads.md) |
| 池与写缓冲 | 一个超时上游与另一个正常上游混跑，验证慢端不会耗尽正常端配额，取消后资源实际结束再释放；暂停消费，核实上限与回压。写入覆盖同日/跨日、取消、满分片、局部写失败、确认未知、进程强杀。每个已确认观看重启可见，投票互斥、历史进度、楼层顺序逐项对账。对大对象释放后观察 heap 回稳、字节池容量和敏感内容跨请求隔离。[池预算、同步确认与写合并](concurrency.md) · [既有慢搜索对照](../../../backend/tests/compat/dependency_policy_test.go) |
| 实时与分布式配额（达到蓝图条件后） | 取两个真实节点，慢/断/重复会话、旧租约续约或释放、新代持有者、Pub/Sub 断线、回放、网络分区逐一验证。记录每会话队列字节上限、丢弃/断开原因、消息顺序/游标、有限补放时间、跨节点最大配额偏差。独立扩容网关时 HTTP 仍按原协议处理请求，并验证取消选择网关后的闭包。[实时边界与触发条件](realtime.md) |
| 文件与媒体 | 按真实头像、封面、视频直传分别核对签发、限额、断点恢复/失败、重复及晚到回调、未提交孤儿到期、与投稿并发、删除失败重试。观测 API 请求和堆的字节增长，1 个大对象的大小增 10 倍不得使 API 承载该文件正文。对象删除先用租约/版本重验引用和保护期，先执行仅报告与可恢复隔离，保存真实资产终态与恢复证据。回调验签使用供应商支持的固定测试向量；无此能力时以受信查询查实。[媒体状态与回切](media.md) |
| 存储迁移（达到蓝图条件后） | 同一逻辑数据放入当前/候选存储，覆盖旧行、缺字段、空值、重复身份、排序/分页、事务重试、唯一约束、并发更新、时钟与数值边界。按水位验证回填/追赶、对账、影子读、停止写入窗口与切点。已确认事务保留一次效果；差异按业务键定位再处理。[存储替换与双写](storage-migration.md) |

容量实验复用 [完整读取容量](../../../backend/tests/compat/read_capacity_test.go)、[基础能力容量](../../../backend/tests/compat/capacity_test.go) 和[装配 benchmark](../../../backend/tests/compat/composition_test.go)。建议固定负载至少 5 轮并保存原始样本；小流量试点的 p99、错误率、内存和回源预算写在发布记录内。安全数据泄漏、权限撤销失效、已确认写丢失、串用户和资产误删均以零容忍计，无需等待统计显著性。

## 回切与恢复

1. 保存上一版与候选版的配套实物、配置、生成绑定和数据库读写兼容矩阵；先在隔离环境实际运行两者并比对持续读写。涉及持久状态时先发能读新旧状态的 reader，再启用新写，保留回补路径和高水位。
2. 超预算先停止扩量，关闭新读策略/写入模式，停止工作者领取；等待飞行中合并、队列、租约和回调按各自协议结算。核对未决项与新旧 reader 的差异，必要时只读。确认无旧 writer 跨过 fence 后，按清单摘要启动旧实物，发真实样例，检查审计/任务/持久终态。已投递邮件、已提交投票、已下发的直传票及完成的物理删除需分别补偿或核对。
3. 对数据迁移、资产删除与恢复性写入另作隔离备份还原。恢复演练的现有入口接收 PolicyFile、Mongod、DatabaseToolsDirectory、MaintenanceExecutable，只操作新建的本机副本集，输出实际 RPO、RTO 与证据。旧专题的 15 分钟/30 分钟目标属于那次演练，正式部署采用本次约定的恢复点、保留期与时限。实机部署、外部发布及有破坏性的生产操作不在本次文档审阅范围。[隔离演练](../../../backend/tools/recoverydrill/run.ps1) · [既有验收边界](../foundation-review/gates.md)
