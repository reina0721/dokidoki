# 编译、验证、发布与回切门禁

本页是[实施批次](implementation.md)共用的操作规程。按已授权的批次顺序执行变更和新增用例。依 2026-12-02 的授权，安全边界收紧、遇错拒绝和消除隐式旧行为按专题推荐的严格方案实施，在批次记录保留覆盖范围、兼容差异和验证结果，最终集中汇总。其他公开正文、部署方的数值 SLO、数据保留期和生产策略启用仍依各自门禁。“现有”仅指仓库中可定位到的能力。以每次运行的命令、选集与结果为验收凭证。

2026-12-02 批次 13 的隔离副本集演练已获批准：RPO 上限为 15 分钟，RTO 上限为 30 分钟。备份周期、RPO 上限及 RTO 上限均由该次演练或部署配置显式提供。演练程序读取本次配置，汇报实际恢复点和端到端恢复时间。生产目标由正式部署另行指定。

P16 的本轮发布验收以本地后端二进制为边界。记录本机平台、交叉编译目标、实物摘要、启动方式及结果；使用本地模拟器时单独标明。前端和管理控制台尚未开发。容器镜像推送、对外正式发布及实机双架构部署留到正式部署另行安排。三模块测试、架构守卫、兼容回归、race 与隔离数据恢复仍属仓库验收范围。

## 一批代码怎样进仓

1. 从每行写出的旧消费点和缺口挑一个真实用例，先固定行为。测试期望可来自当前程序已确认的响应、固定客户端输入或业务不变量；保存去敏的 fixture，不从即将修改的路由列表/renderer/序列实现生成预期。先证明回归用例能区分好坏。文档与测试变更也要能独立使用。
2. 新增单值端口时由提供者输出、本叶消费签名限定，偏好结构可赋值的接口。新增多值集合通过现有 manifest 的 accepts/contributes、版本、factory、method、identity 和可选 ownedMethod 接入，声明缺失、重复键、二义或环在首个业务 I/O 前失败。只需要现有接受者的功能不改 SPI；协议确须新增字段时，先拿旧 manifest/profile、旧生成器和新工具做双向读取矩阵。严格解码会拒绝未识别的新增字段，Go 的 omitempty 不保证老工具前向兼容。新格式先发读者后发写者，保留读 v1 及回退窗口；不把未知机制拼进通用 map。
3. 同一提交包含叶、清单、profile、生成绑定及门禁。注册期只构造/提交，Init/Start 才获取资源。拿到一部分资源即登记释放；请求用 ctx、任务用 TaskScope，不从 ctx 取服务。公共 contracts 不引 vendor；kernel 不感知 locale、HTTP、Mongo、RBAC 或产品资源。实现平台策略不能直接 import 对侧叶（含其 api），也不能让平台依赖一个域的业务 DTO。
4. 从仓库根执行下列命令。第一条写生成物。修改清单、选集、Go 签名、目标构建条件或生成器后，对受影响的 profile 和目标核对输出并重新生成有差异的绑定。纯文档或行为金样变更直接执行只读 check。对额外受影响的 profile 同样 generate/check，包括新维护形态。不可依靠本地陈旧绑定能编译这一现象。分阶段开发时执行相关包编译、生成检查及定向回归并留存输入。所有阶段实现后，在同一最终候选上集中跑全量 verify、race、发布、回切和各批独立验收。

```powershell
.\backend\tools\go.ps1 run ./tools/extcatalog generate -profile serverfull
.\backend\tools\go.ps1 run ./tools/extcatalog check -profile serverfull
.\backend\tools\go.ps1 run ./tools/extcatalog check -profile minimal
.\backend\tools\go.ps1 --task check
.\backend\tools\go.ps1 build -o .cache/server-check.exe ./cmd/server
.\backend\tools\go.ps1 --task verify
```

verify 需要调用方设置 `DOKIDOKI_TEST_MONGODB_URI` 为**专用可写副本集**。testgate 在三模块以 `-count=1 -json` 验证完整终态、失败与零跳过，将结果放在 `.cache/architecture-evidence/ci/`。单次 `go test ./...`、缺库跳过、仅生成或仅编译均不能充当全量绿灯。Linux 在 backend/ 用 `make verify`、`make race`（CGO），发布用 `make release` 或 Windows 的 `.\backend\tools\go.ps1 release`；race 检查 kernel/contracts 以及产品 extensions、compat，架构守卫由 verify 覆盖。CI 为本机与 Linux 目标构建全部命令并核对实物依赖。本轮按本地二进制范围验启动与回切。[Task 入口](../../../backend/Taskfile.yml) · [结果判定](../../../backend/tools/testgate/main.go) · [工作区准备](../../../backend/tools/workspace/main.go)

## 新增横切接线时先画三条依赖链

- **遥测导出。** 使用者先取得实例级记录端，业务出站经可观测的 transport。若 exporter 也要 HTTP，将其控制面传输与被插桩的业务传输分开配置，以所选实例/独立生命周期管理。避免形成 “telemetry 等 outboundhttp、outboundhttp 又等 telemetry” 的构图环，避免发送 span 自己再生成无限 span。停机试验要覆盖最后一批业务记录在 exporter 关闭前已被收取。
- **审计和数据库。** sessionguard、rbac 和机密用例只拿能写安全事实的端口。选择 Mongo 持久化的发行中，审计适配可以依赖 Mongo，Mongo 的资源/命令观测只写技术遥测。禁止存储驱动把写审计集合本身当成同一安全动作再触发一次审计。使用事务内审计时必须显式得到同一回调 ctx；外部 sink 的网络调用留在可重试回调之外。
- **资源贡献与渲染。** 资源单元声明贡献，不索取同一接收者提供的 renderer；接收者冻结并校验已选资源后向邮件消费单元提供窄端口。消费方若既提供资源又渲染，拆为本叶两个单元。配置读取发生在 Register 以前，不能把启动时就需要的配置规则藏到 Init 才会收到的贡献中。

用两个 profile 的实例并发启动、一个缺收集者的反例和一个引入环的反例验证上述关系。错误必须指出具体 owner/slot，任何生产请求和供应商请求都不参与预检。

## 架构和行为怎样覆盖

| 门禁 | 现有落点 | 本轮增量、失败时查看什么 |
|---|---|---|
| 可携带与依赖方向 | `imports_test`、`closure_test`、`consumer_test`、`archive_consumer_test`、`thin_entry_test`、`composition_test` | 用源码/类型检查、go list 编译闭包及实际删叶三层互证。故意在叶中留运行期 scope、跨叶 api、原始 env、全局 provider、ctx 存服务的样本要被抓到；新 collector、渲染 provider、worker 均有单独的取消选择实验。外部工程用 `extcatalog template` 的实际 adapter 构建。 |
| 接收者、贡献归属及定义演进 | `contracts/spi/testdata`、`extensions/assemble/plan_test.go`、`tools/extcatalog/internal/{scan,validate,emit}`、arch 的 `ownership_test` | 旧读者/新输入、旧输入/新读者、可选 fallback、版本范围、重复项、带 owner 的错误、顺序、坏资源、缺首个实际消费者均有样例；注册完成后不能再提交。新增资源包移除后重生成、冷编译，构建输入/二进制无其业务译文。 |
| 完整发行与替代提供者 | `tests/compat/{checkout,route_inventory,setup_order,reverse_http}_test.go`、arch 的 favorites removal、identity replacement、permission provider、platform/outbound 试验 | 区分目录存在但未选与物理取走。故意缺权限提供者、故意缺 required 资源，full 应指出 owner/缺失项，监听、DB 连接次数为零。Mongo-only 新实验应真的 Ping/执行受控操作，证明无站点 probes/HTTP 仍可用。fixture 附加的路由只算实验。 |
| 公开协议与安全投影 | `tests/compat/{http_mongo,json_errors,reverse_http,verification_cas}_test.go`、各域 `internal/acceptance` 或 handler 测试 | 逐 method/path 检状态、正文类型/字节或 JSON 字段存在性、null/空、Cookie 属性与顺序、Allow/CORS、GET 副作用、TUS 头，再验 Mongo 终态与上游调用次数。CLI/API 结果按既有协议保留。用合成 secret 检 HTTP、stderr、日志、trace、指标、审计及证据文件。超时后写出错误、部分写出和上下文取消需专例。 |
| 真实副作用和后台恢复 | 事务回调、CAS、SMTP STARTTLS、本地 HTTP/ES 替身、`kernel/host` 退出实验 | 正常、并发、超期、重启、长期不可用、双实例、回退各覆盖。合成请求带唯一测试号，核对语义上的邮件投递/签发/索引最终状态，不能用调用成功率代替。租约丢失后不确认新一代；积压可查询、可隔离和重放，回切时有处理未决项的可用程序。 |
| 性能、脱敏与生产运行 | 装配 benchmark、逐实物 SHA-256、函数级扫描与 SBOM | 基准分开冷启、持续请求、导出失败、压满配额、迁移和排空。记录负载及 p95/p99、分配、并发、标签时序数、修复积压。使用旧版同负载建立明确数值预算，再在分批发布前填入门禁；功能测试通过不能充当容量或生产 RTO 证明。 |

一旦发现输出改变，先复核 pinned web/console 是否读取该字段，再按**当前 Go** 的已确认语义决定回退或另立行为变更。以下几类策略默认用旧行为：限流只观察、未配置远端观测不连网、不自动重发/重签、请求语言不因新语言头改变旧 body 的选择。如果保护策略有意新增拒绝、改变响应时机、依赖变成必需或改变邮件文案，需单列部署配置/协议批准，并将基线和该策略各自验收。部署 SLO、保留期限、可信代理和密钥托管是部署事实，实施前由 owner 提供，不能由源码审计代填。

## 文档怎样持续与代码对齐

| 改变的事实 | 当批更新位置 | 永久校验 |
|---|---|---|
| 模块、命令、配置或代码生成 | 根 README、`backend/cmd/README.md`、架构 04 和本地 AGENTS 的导航 | 根目录命令在干净 checkout 执行；Unix/Windows、主机与目标标志、cache/dist 与对两个嵌套模块的覆盖对齐。仅本机存在的 .references 不作远端 CI 依赖。 |
| 扩展边界或 API | `backend/extensions/README.md`、03 的 contribution/ownership/evolution/extension-points、02 内核上下文（若有改变） | 示例链接可定位到真实符号；对提供者、消费者、未选、删叶、错误方向各有证据。模板从当前可执行 adapter 得出；避免维护手抄第二份 SDK 定义。 |
| 生产 wire、数据与跨端假设 | `docs/distill-spec.md`、相关叶和 compat 的独立预期、01 的历史说明 | 逐条有 owner、当前断言、固定参考来源与未证部署条件。检查文件与 Markdown 标题锚；脱离本机参考树时，外部来源以固定仓库/提交/路径说明，不能用缺参考跳过 Go 契约。 |
| 依赖、门禁与恢复 | 05 选型、06 验收、构建入口和工作流，运维手册、本文总览 | 没有版本/证据时写“待验证”；用实际 profile 和测试运行替代旧固定测试数字。早期计划留历史索引，活跃指南指向唯一实现/入口。 |

## 交付状态核销

集中验收时逐批签收，把实际消费单元或启用的运维入口、通过的测试或演练记录链接到对应专题。同步摘除[全景预览](panorama.md)和专题中该项的 “未实现” 标记，仍有缺口的行写明剩余部分。预留条件满足只触发立项；实际能力接入并通过验收后再摘标。最后核对整批是否也可摘标。

## 发布及回切记录

每批在同一变更中填入 commit、profile 与生成差异、旧接口/新消费映射、涉及的外部副作用、配置缺省、通过的命令/证据目录和可回切产物。新旧实例并存至少验证一次跨版本读取和写入，必要时指定只读窗口；任何持久状态变更先增加向后可读结构，再切读/写，最终清退在观察窗口后另批进行。保留尚可处理新增状态的维护程序，避免业务回滚同时丢掉唯一的修复者。

先在隔离环境校验行为，再将同一二进制投少量实例。比较基线与观察实例的准入拒绝、p95/p99、错误类别、审计缺口、队列滞留及依赖超时。超预算时停止扩量，先关相应新策略或任务领取，核对待处理状态，再回切已知镜像/配置。补偿、密钥吊销、已投递邮件与已写审计不能通过重新发送、清表或删日志“回滚”；须在所属业务边界核对真实终态。
