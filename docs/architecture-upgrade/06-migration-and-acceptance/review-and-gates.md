# 文档评审、后续代码门禁与验收证据

**P0–P6 历史验收记录。** 下文描述上一轮迁移的阶段、实验或当时的命令示例。本轮执行以[当前共同门禁](../foundation-review/gates.md)和[分批计划](../foundation-review/implementation.md)为准。现行检查分别覆盖[完整发行](../../../backend/tests/compat)、[卸除与替换](../../../backend/tests/arch)及[三个模块的任务](../../../backend/Taskfile.yml)。

当时的文档审阅先于 P0–P6 代码落地。以下保留该次设计评审使用的检查项。规格中记载的历史测试结果随对应版本保留，新结构须由实际制品重新产生证据。 [现行接口与历史验收](../../distill-spec.md) · [P0–P6](phased-roadmap.md)

## 本轮文档可判定的事项

| 审查问题 | 逐项检查什么 | 不能作为通过的情形 |
|---|---|---|
| 现有源码有没有去向 | 对实际工作树执行只读文件枚举，对照四份总账的旧路径、拆分到的子包/文件、最终清退批次、资源所属者。逐项复查隐藏初始化、集合、索引、配置、嵌入资源、测试、发布工具和静态参考提交。 | 靠目录覆盖推断包内所有文件已覆盖；一个混合文件写成“迁到业务域”但未拆出全部职责；同一路径无理由重复出现。 |
| 目标边界是否可实现 | 从目标树走读一条无传输任务和一条 HTTP+Mongo 用例，标出实际函数签名/构造参数、运行/装配/执行三种上下文、协议所有者、强制依赖、可选能力与作用域。复核扩展根入口只做声明和装配，重模块有私有子包。 | 微内核或全局协议包含 UID、视频、凭据、Mongo/chi 句柄；常驻消费者依靠运行期任意键检索服务；私有实现或者带业务语义的测试夹具散落其他扩展。 |
| 物理移除、故障与资源是否说得通 | 逐项走读七项实验，能写清操作、独立负例、预期错误归属、资源顺序、证据与成功标准；重点追问“最后一个 Start 失败”和“服务端准备项先于监听”。 | 完整发行缺模块却仍报告就绪；未选扩展仍会初始化；部分取得的资源失去关闭者；依靠 HTTP 或完整产品依赖来启动跨项目底座。 |
| 切换能否保留行为 | 从每条正式路由查旧 owner/新 owner 和对应契约测试，从每项 setup 查物理集合/索引和顺序。按 P0–P6 看共享文件末次清退、桥接期限、单一写入者、可读旧 BSON 和回切触发条件。 | 只复核 107 这个总数；只比 HTTP 状态忽略 Cookie、空体、无权响应、写库及已发送的外部请求；旧新同时负责同一资源。 |
| 技术方案和承诺范围是否明确 | 查每个 module 的准确路径、固定版本、用途、替选与实验，判断假设是否需要 P1 原型或真实部署。按扩展位表区分全景协议、一期可执行实现及后续准入条件。 | 把“预留”统计为新增生产能力，或宣称 RPC/持久事件/远端配置/指标导出已落地；把历史测试通过表述成本轮运行结果。 |

文档盘点可从仓库根用 `rg --files --hidden backend docs -g '!.cache/**' -g '!**/.cache/**' -g '!**/dist/**'` 枚举可审阅文件。`git ls-files` 核对受版本控制的源码、工程文件与点文件。另查看 `git status --short --untracked-files=all`，避免漏掉当前工作树已存在而未跟踪的源码。根 README、AGENTS、参考源码、缓存、发布产物分别按总账的范围规则处理。不能将新增方案文档递归算作待迁生产源文件。参考仓固定提交可用 `git -C .references/backend rev-parse HEAD` 等只读命令核对。 [参考工作树](../../../.references/AGENTS.md) · [逐文件盘点](../01-current-state/file-inventory-map.md)

**本轮静态复核记录（2026-12-01）**。按工作树实读的 182 个原路径比对四张文件表，182 个唯一命中，无遗漏、重复或多余条目。其中 157 个 Go 文件分布在 16 个含生产源码的包目录，另有 25 个工程、资源和文档文件。`app/inventory.go` 中的 111 个方法/路径键与路由表集合双向相等。三棵参考源码 HEAD 与记录相同，参考工作树状态干净。按本轮开始时的 SHA-256 逐项回读，182 个原文件内容一致；新增交付均为本专题目录内的 Markdown。这些证据覆盖盘点与文档边界，下一节各实现门禁需到相应阶段独立执行。

## 后续阶段的命令入口

以下 PowerShell 示例以 `backend/` 为当前目录。Go 缓存、下载、测试临时文件保留于 `.cache/`，发布二进制在 `dist/`。P0 能使用现有包装器；P1 以后要求包装器准备正确的多模块工作区，不能让当前的 `GOWORK=off` 掩盖遗漏。测试 URI 由该次测试环境注入，不打印其值。将独立证据保存在 `.cache/architecture-evidence/<批次>/<运行号>/`，版本标识使用实际 Git 提交和制品摘要；正式验收时将脱敏证据附在发布记录。 [现有命令](../../../backend/tools/go.ps1) · [缓存设置](../../../backend/tools/go.env) · [多模块工作区](../04-discovery-and-governance/module-boundaries.md)

**P0 现有入口。** 在专用测试 MongoDB 副本集上执行。现有夹具会创建并清理自己生成名称的数据库。通过 `test -json` 中的包/测试结束项识别跳过，不能从退出 0 推断没有跳过。管道写文件的命令运行后仍检查原生程序退出码。独立提取的 pass/fail/skip 数与相同提交、Go 版本对应。 [实际副本集夹具](../../../backend/tests/support/mongotest/database.go)

```powershell
if (-not $env:DOKIDOKI_TEST_MONGODB_URI) { throw '验收需要专用 MongoDB 副本集' }
$evidenceDir = Join-Path $PWD '.cache/architecture-evidence/P0/baseline'
New-Item -ItemType Directory -Path $evidenceDir -Force | Out-Null
.\tools\go.ps1 version
if ($LASTEXITCODE) { throw '读取 Go 版本失败' }
.\tools\go.ps1 vet ./...
if ($LASTEXITCODE) { throw 'vet 失败' }
.\tools\go.ps1 test -count=1 -json ./... > (Join-Path $evidenceDir 'tests.jsonl')
if ($LASTEXITCODE) { throw '测试失败' }
$events = Get-Content (Join-Path $evidenceDir 'tests.jsonl') | ConvertFrom-Json
if ($events | Where-Object Action -eq 'skip') { throw '存在未执行的验收用例' }
.\tools\go.ps1 release
if ($LASTEXITCODE) { throw '双架构发布失败' }
Get-FileHash -Algorithm SHA256 dist/dokidoki-linux-amd64,dist/dokidoki-linux-arm64
```

**P1 后新增入口。** 下列是拟实施的命令契约，其中生成器的 `generate` 写入本次 checkout 的受管源码，`check` 独立重算并检查陈旧、多余绑定和所选形态的预检错误。CI 先以只读 `check` 校验已提交生成文件；在临时 checkout 做删除或新加叶的实验时则先 `generate`，然后 `check`。工具引导路径独立于旧产品的 import，形态参数固定为目录名 `serverfull` / `minimal`，所需工作区及 Go 的 `-C` 路径处理随 P1 接入。每个命令检查自身退出码。三模块均须产生各自的测试事件。 [构建协议](../04-discovery-and-governance/discovery-and-build.md)

```powershell
.\tools\go.ps1 run ./tools/extcatalog check -profile serverfull
.\tools\go.ps1 run ./tools/extcatalog check -profile minimal
.\tools\go.ps1 -C kernel vet ./...
.\tools\go.ps1 -C kernel test -count=1 -json ./...
.\tools\go.ps1 -C contracts vet ./...
.\tools\go.ps1 -C contracts test -count=1 -json ./...
.\tools\go.ps1 vet ./...
.\tools\go.ps1 test -count=1 -json ./...
.\tools\go.ps1 list -deps -test -json ./cmd/server
.\tools\go.ps1 -C kernel list -deps -test -json ./...
.\tools\go.ps1 -C contracts list -deps -test -json ./...
.\tools\go.ps1 release
```

独立消费方验证从临时模块设 `GOWORK=off` 运行 `go list -m all`、`go list -deps -test ./...`、`go test -count=1 ./...` 并实际运行其入口。需要本地未发版模块时，临时消费方写本地 replace；正式模块发版门槛使用可下载版本再复跑。该 shell 要先继承项目的 Go 缓存/临时文件设置。Linux CI 另用支持 CGO、竞争检测和本机工具链的独立 job 对队列、资源宿主、并行凭据及写入竞态执行 `go test -race -count=1`，发布产物仍走原有 `CGO_ENABLED=0`。P1–P5 的旧桥存在期间，架构检查只按旧路径/owner/移交批次精确登记例外；P6 例外数量为零。

## 放行证据

| 门禁、批次 | 实验与判定 | 可复核证据 |
|---|---|---|
| 文件/依赖、P1–P6 | 三个模块分别检查生产、测试、构建标签和形态选集。kernel 的 Go 依赖仅含标准库及自身；contracts 只加 kernel；叶间不导入他人私有实现。核查改动原因，薄入口中的 DTO、查询管线、多分支领域逻辑均须下沉。P6 检查生产闭包和模块清单中 Fx/dig 以及旧横向包的去向。 | `go list -deps -test -json`、各模块 go.mod/依赖闭包、源码 AST 检查结果、失败的反面 fixture、目录 diff 和逐文件注销记录。区分 Go 包的实际链接闭包与 workspace 下的全部 module 清单。 [架构守卫](../04-discovery-and-governance/arch-guard-rules.md) |
| 发现/装配、P1 开始 | 重复生成对比字节、不同目录枚举顺序、增删叶、同键冲突、主版本不兼容、环、过期 binding 和并发生成。故障诊断需含 owner/原因/环路径。缺必需项先于任何应用 I/O，形态生成可在不存在完整源码的部署机之外完成。 | 每个形态的声明摘要、受管源 diff、错误样例、构造与 I/O 次数、所有权和稳定运行顺序。[删换矩阵](removability-matrix.md) |
| 资源/上下文、P1–P6 | 用同时运行的两个宿主验证隔离；在 Init/Start 每个获得资源的边界注入错误、panic、取消，检查单一关闭者/逆序。HTTP 隔离客户端取消、20 秒请求预算、SIGTERM 和强制关闭中的在途修复；同一事务的每次操作用驱动回调的 ctx，异步任务不继承事务。 | 操作关联 ID、已脱敏的请求与任务事件、资源回收账本、进程退出码、峰值在途/待排空数和 deadline。已有 TestGracefulStopPreservesRequestContext、TestForcedCloseWaitsForInFlightRepair 等样本继续覆盖。 [现有 HTTP 退出测试](../../../backend/extensions/system/http/internal/listener/server_test.go) |
| 全站契约、P0–P6 每批 | 同一夹具分别请求上一验收制品和新制品。按完整方法/路径集合复核 38 GET、51 POST、18 DELETE，另计两个探针 GET、两个显式 HEAD。重放未知路径/方法、HEAD/OPTIONS/CORS、DELETE JSON、查询容错、未授权路径文本 403 与 500、200 业务失败、204 空体。检查 Cookie 原始层级/过期/域/SameSite、TUS Location/暴露头、序列化字段及 JSON 空值。 | 以独立产品基线记录期望，采集 HTTP 状态、相关头、正文、外部调用次数和文档变化。JSON 按字段/类型/缺省比较，纯文本及明确要求原字节的响应逐字节比较。随机 ID/时间采用带类型和不变量的匹配规则。各 owner 运行真实 router 注册枚举，再与外部黑盒比对。 [接口规格](../../distill-spec.md) |
| 副本集和外部协议、P2–P6 | 对比全部十项准备及展开集合/索引定义、唯一/非唯一、顺序、序列修复；兼容同义老索引及冲突启动。独立副本集执行全部事务/并发断言，零跳过；测试 SMTP 首次投递/失败补偿、CF Images 与 TUS、ES 审核/删除和失败后两侧终态、AWS 空对象与异常。对每例记录同步/异步边界和重试次数。 | 脱敏的索引清单、前后 BSON 投影和计数、伪 SMTP/HTTP 记录、AWS SDK 替身调用；数据库和假上游按运行隔离。真实权限、索引映射、证书与邮件接受情况另需部署环境证据。 |
| 构建、部署和回切、P0/P6 与各批切换 | 对 Linux amd64/arm64 用现有发布入口交叉编译；检查 ELF 目标架构与无动态依赖，在对应目标机或明确标注的虚拟执行环境各启动一个进程。验证 direct TLS 和 proxy、生产非 root 容器、stdout 与退出、SIGTERM 排空，实际代理后的网页登录/SSR、控制台鉴权及上传。切上一版读取同一批合法数据验证反向兼容。 | 两个制品 SHA-256、`file` / `readelf -h -l -d`、`go version -m`、容器镜像声明与启动探测、真实代理浏览器记录与回切时间线。保留哪种架构实际运行、哪类仅完成静态检查。 [构建入口](../../../backend/Taskfile.yml) · [当前镜像](../../../backend/Dockerfile) |
| 性能与观测、P0/P2/P5/P6 | 同一设备、Go 版本、数据集、并发度及预热策略，分别测生成/构图、ready 耗时、空闲内存/峰值、HTTP 延迟及分位、每请求存储/外部调用数、fixture 下吞吐与双架构制品体积。特别记录 feed/视频投影的聚合次数与 N+1。 | 基线与候选每轮原始数值、次数、采样边界，记录变差的路径及原因。P0 固化实际部署已有预算，未建立预算的指标先给对照样本与差异供评审，不虚设通用阈值。 |

有三类结论要分开登记。**静态已核实**指可从仓库与固定参考提交复查的事实。**实现验收通过**要求具有该提交、该形态、该环境的新证据。**待部署验收**用于真实凭据、设备架构、浏览器/代理或服务无法现场提供的情形，明确所缺环境和对应契约，不合并为“全通过”。一期需交付的七项实验和全站契约见前两篇；全景预留位只审核其协议、所有权及将来的独立验证条件。 [七项实验](removability-matrix.md) · [一期范围与预留](../03-extension-ecosystem/extension-points.md)

