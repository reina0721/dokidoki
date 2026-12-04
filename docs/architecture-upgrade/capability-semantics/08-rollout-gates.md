# 可独立回退的实施批与三层验收

[总览与已定边界](README.md) · [数据库边界](04-database-design.md) · [发行与架构守卫](05-catalog-architecture.md) · [HTTP](06-http-compat.md) · [进程与配置](07-process-config.md) · [逐单元输入](09-binding-ledger.md)

跨进程验收按[业务链与存储等价条件](11-workflows.md)定位输入、预期响应、持久事实与恢复动作。以下规程用于连续实施，每个可回退切片通过定向验收后独立提交。

## 每批交付什么

每批从上一已验收提交出发，提交可独立构建的源码、对应清单、受影响选集及其受管生成物、该批必要的测试和活文档。变更注册或可赋值类型时，生产者、消费者、profile、命名字段与生成物同次提交。过渡期间仅为**仍有真实消费者**的旧边保留原签名。基线已运行的 MongoDB、五种上游、外部 URL、数据库格式、索引、权限及 journal 格式是回退锚点。

| 批次与进入条件 | 同批交付及完成条件 | L2 影响面及回退单位 |
|---|---|---|
| 0　评审与冻结 | 确认原生 Go 嵌入的版本边界、单池窄端及旧部署读取规则。冻结基线连边、111 个路由、5 命令/6 选集、旧配置和历史链接目标；针对账本缺口补旧版自动化样本。首个改名前落实历史档案的固定版本阅读/校验路径。 | 只跑新增样本与门禁自身反例。基线结果与预期冲突先纠正分类。可单独撤新增检查。 |
| 1　配置读边与错误语义 | 在原宿主和原集成仍工作的情况下，先给一个真实 loader 接入选中 owner 的旧键解析，验证快照、冲突脱敏，再按叶推广。[配置表](07-process-config.md)列出映射。先在真实错误出口归一未知提交、保留错误链与审计策略，再替换公共标签判断。 | 受影响 loader、配置隔离、同义双给/冲突、提交结果分类、审计 wire。旧键独用、双键等价/冲突、未选中机密隔离均过。回退用旧配置启动上批制品。 |
| 2　五个外部能力，逐叶切换 | 2a 图片、2b 可恢复视频、2c 搜索、2d 逻辑机密、2e 邮件各自是一个可回退提交。每次原位移动一叶，更新 ID/引用和绑定，首尾均为五目录。分别迁回对象命名、TUS 边缘、投影映射、逻辑资源声明、已渲染邮件与投递阶段，保留现有上游线实现。 | 每个子批 serverfull；2c 还涉及 videoindexworker。核验对应协议、重定向/鉴权、取消、成功和不明确认。maildeliveryops 仍不装发送器。回退该子批和两侧接线，已签发对象及上传会话继续指向原地址。 |
| 3　单池与自治仓储 | 原位移动 database 宿主，提供私有仓储可消费的受限连接，接收带固定身份和排序的准备。以完整的域读/写端和 auditstore 私有目的库验证。保留原 extcatalog 根注册。 | 单架构编译各受影响入口；验候选准备失败清理、同一事务、审计授权与重放、物理删叶，以及单池隔离。回退沿用原 journal、索引与角色。[宿主与业务职责](04-database-design.md) |
| 4　域记录与维护动作，按查询和事务切片 | 依次处理身份三方事务，社区关系及 blocking，feed 独立读注册并回本叶，内容读写与视频互动，资产引用和后台账本。抽取一个静态真实操作就更新其双端，不引入语句执行器。维护宿主原位改名为 maintenance，逐 owner 迁巡检、保留、12 项准备与三类序列修复；审批前后都保留修复版本/检查点。每个纵切核销[旧边](09-binding-ledger.md)。 | 每切片只验使用它的发行。收据→maildeliveryops；库存/意图→videoindexops 与 worker；巡检/报告→datamaintain；HTTP→serverfull。复验实际权限、回滚、幂等/确认和缺字段/分页；回退该 slice 的注册、选集和生成物，不反向迁数据。 |
| 5　标签与静态选集收口 | 各叶在其依赖、强类型旧 embedder 和对应测试迁完时即可去除标签；此批清理最后的原生能力、兼容根入口、豁免和残留变体。由生成器重算，不手工修改哈希产物。启用最终路径、清单、实际类型、物理 owner 和字段级例外守卫。 | 六个正式选集均有正常静态装配；minimal 保持空闭包。以无标签物理删除/替换夹具走原行为，验证源扫描正反例。回退清退批需恢复匹配的选集、生成物和断言。 |
| 6　收官与回切演练 | 所有切片合并后在同一候选提交启动一次 L3。保留正常/race 两组 JSONL、架构依赖闭包、公开响应、退出码和兼容配置结果。先旧配置运行新制品，再等价双配置回切上一制品，最后才推广仅新键。 | 失败归因到具体批并暂停发布。可逆提交按依赖逆序回退；已提交的修复、邮件收据、索引意图按原语义恢复，不用重放副作用模拟回退。 |

批 3 与 4 在依赖相交处以**迁完一个操作**为最小提交。例如同一私有排序器暂可接收尚未迁完的旧准备和已迁好的新准备；任一 ID 在一个二进制只出现一次，重复或 rank/suborder 冲突即失败。最后一个 ID 迁完才移除旧槽。所有参与者共用一池。若切片需要扩大权限、改变 wire 金样或复制第二个存储实现才能编译，先回退该切片，按真实消费边重新划分。

## 快反、批验与收官

| 层级 | 触发与范围 | 放行证据 |
|---|---|---|
| **L1 单功能/子步骤** | 一次改一个解析器、映射、故障分支或释放方法；选当前包和具体测试/子测试。并发改动用有界同步与确定性故障样例复现。 | 确有用例执行，可用明确输入区分改动前后。失败留在本层修正。 |
| **L2 单批影响面** | 接口双方、涉及的选集、命令及该批改变的外部面。 | 执行相关包测试、受影响选集的生成/check、本机单架构命令构建、装配和相关 HTTP 或 CLI 子集。资源变更补取消、回滚、逆序和故障验证。注明实际运行用例及发行。 |
| **L3 一次全量收官** | 所有批次完成后的同一候选树。普通与 race 在这一轮各执行一次；多目标制品审计也归本层。 | 普通 testgate 涵盖产品 tests/arch 及 tests/compat；race 涵盖 kernel、contracts、extensions 和 compat。复用结果，再做制品审计与文档校验。变更候选后标记原证据的有效范围，先定向修正，放行必须覆盖最终提交。 |

以下在 backend 下使用仓库的 Go 工具链和工作区。版本来自 [go.mod](../../../backend/go.mod)，环境见 [go.env](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/go.env) 与 [Taskfile](../../../backend/Taskfile.yml)。工作区缺失时，未来实施批先执行一次 `make prepare`；无参数的 workspace 只准备本地 go.work。带 check 参数时才枚举校验选集，受管源码由 extcatalog generate 生成。原始 go 命令应使用与 Taskfile 相同的 GOWORK（backend/.cache/go.work）。[工作区准备程序](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/workspace/main.go)

**L1 示例**。从下列三个不同改动中只选相关一行。涉及真实池时使用专用副本集；改名后改用该批实际包路径。不要对全仓做空选择。

```bash
go -C kernel test -count=1 ./host -run '^TestOrderDrainAndIsolation$'
go test -count=1 ./extensions/assemble -run '^TestSectionsComeFromOneSnapshotBeforeAnyConstructor$'
go test -count=1 ./extensions/system/database/internal/pool -run '^TestSetupRollbackAndPublication$'
```

新增确有消费者的注册包或私有实现包，也须在该批 L2 跑包级真实用例。例如注册包验证选入、重复项和具名输出，私有实现验证一个实际读写/失败边界。当前 testgate 会将 package-level skip 计为失败，不能留到 L3 才发现，也不应添加空测试来制造 pass。[事件校验用例](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/testgate/main_test.go)

**L2 示例**。以下对应搜索子批。受共享签名/生成器影响的发行以实际生成差异扩大集合。缺供给必须在 I/O 前报错；生成成功或编译成功不能替代正常装配与运行断言。[具名生成与检查](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/extcatalog/main.go) · [装配](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/assemble/start.go) · [依赖闭包](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/closure_test.go)

```bash
for profile in serverfull videoindexworker; do
  go run ./tools/extcatalog generate -profile "$profile" || exit 1
  go run ./tools/extcatalog check -profile "$profile" || exit 1
done
go build ./cmd/server ./cmd/video-index-worker
go test -count=1 ./extensions/catalog/serverfull ./extensions/catalog/videoindexworker
go test -count=1 ./tests/compat -run '^(TestServerfullSearchObservation|TestServerfullIsolatesSearchConcurrency)$'
```

**L3 放行规程**。在 backend 使用专用、可写且已选出 primary 的副本集，设置 `DOKIDOKI_TEST_MONGODB_URI`，提供隔离授权测试所需的本机 `mongod`。记录工具链、目标与候选 Git SHA，按既有入口各跑一次。

```bash
make verify
make race
make release-audit
make doccheck
```

verify 包含工作区检查、vet 和普通 testgate；race 开启 CGO。两次 testgate 均逐模块以 `-count=1` 运行，拒绝 skip、fail、无用例或未配对的结束事件，分别写独立证据。普通产品集覆盖架构和兼容，race 的产品包范围不含 tests/arch。发布审计核对主机与 Linux amd64/arm64 的五个入口，minimal 另走空包闭包及空计划。避免在 verify 后再单独重复全量 arch、compat 或 go test ./...。[testgate 实际选择](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/testgate/main.go) · [CI 依赖与发布步骤](../../../.github/workflows/backend.yml) · [制品工具](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tools/localrelease)

本次运行的候选、逐批提交与真实结果见[终验简报](12-acceptance.md)。

## 回切判据

- **保持现状**。稳定的状态、头、Cookie 顺序和实体字节对照旧版；Date、token、时间戳比较格式、持久对应关系及已定义容差。旧/新使用同输入但隔离测试库、journal 和上游会话。[HTTP 核验](06-http-compat.md)
- **增量补齐**。证据记录 SHA、owner/字段、绑定、profile、命令与退出码。配置仅记录“缺失/显式空/已设”及合成输入。单次匿名请求无法证明已认证成功、未知提交或取消后释放。[配置与进程](07-process-config.md)
- **局部重构**。发布阶段保留旧二进制与原始兼容配置。回切前暂停相关任务领取，等待 graph drain、journal 和租约到已知状态；保留 checkpoint、外部回执、主键及持久标识。真实数据修复另作逐项审计。[宿主排空](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/kernel/host/drain.go) · [维护运行器](https://github.com/reina0721/dokidoki/tree/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/maintenance)
- **全景预留**。以后有真实新引擎、上游或消费者时，再评估语义与运维代价。本轮只以原实现、真实消费者、具名接线和可验证行为为完成条件。
