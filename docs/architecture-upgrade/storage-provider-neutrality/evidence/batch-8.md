# 批 8 · 存储与上游发行终验

[专题索引](../00-index.md) · [部署兼容窗口](../06-config-cli.md) · [两版发行命令](../../../../backend/tools/edition/README.md) · [独立门禁](../../../../backend/tools/testgate/README.md)

## 清债与兼容裁决

- 旧 Go 嵌入无仓外消费者。未被发行选择的根注册函数、存储构建标签、签名例外和仅为该 ABI 存在的夹具退役。原生事务及取消仍由实际适配的运行测试保护。普通根和其测试按真实 Go 依赖闭包检查，支持的独立 v1 SPI 消费者仍有自己的编译与运行测试。[根包闭包守卫](../../../../backend/tests/arch/root_closures_test.go) · [冻结迁移底账](../../../../backend/tests/arch/testdata/storage-migration.tsv)
- 历史 ID、分页候选顺序、缺字段和空页延续已批准的逐端点规则。审核沿用同步索引确认，持久预留和复核提交分为两次短事务。不确定结果可按原收据核查，过期写入按最新权威状态补偿。
- 文件型 SQLite 用与 Mongo 相同的五个入口，进程可重开同一文件。私有上传凭据核验使用专用数据维护选集，读取票据并持久核对预约与对象版本。既有入口的路由及 CLI 模式保留原协议。[维护选集](../../../../backend/extensions/catalog/datamaintain/verify-upload.sqlite.profile.json)
- 新旧部署键至少共存两个正常发行周期，待全部部署覆盖且连续 30 天无旧键使用后再公告退役。回切前继续由原提供者服务已发媒体目标、未决邮件收据、未结索引和审计目标。PG/MySQL 的原生角色、锁及高可用由部署专项实测。

## 复现实验

`make verify` 和 `make race` 在专用 Mongo 副本集执行三模块门禁。另用无 Mongo 环境的 `make verify-sqlite` 比对 SQLite 的业务与 111 路由。两版在各自 staging 中执行 `go run ./tools/localrelease -target all`。host 与 linux/amd64 为同一目标，arm64 单独编译。五个正式命令和空选集均由各自声明生成绑定。[完整业务链](../../../../backend/tests/editions/full_release_test.go)

`make verify-providers` 在独立缓存和临时源码中物理删除 Mongo、SQLite 或原上游目录；D 删除必选提供者，检查具体诊断和无 I/O。用于挂入冷实验的 overlay 只影响测试入口，所有产品程序从实存的源文件编译。[存储和缺提供者实验](../../../../backend/tests/editions/testdata/cold/storage_matrix.go.txt) · [上游实验](../../../../backend/tests/editions/testdata/cold/provider_matrix.go.txt)

## 冷删与发行制品

| 实验 | 实测结果 |
|---|---|
| A · 删除 Mongo | 实际删除 127 个路径，SQLite 五个负载均冷构建并运行。视频业务行保留两项引用，第 4 代索引状态为 clean，发布可见。 |
| B · 删除 SQLite | 实际删除 45 个路径，Mongo 五个负载冷构建并运行。相同业务种子得到了相同引用、代际和搜索结果。 |
| C · 更换五种上游 | 图片、视频、搜索、密钥、邮件均通过。搜索分支另编译删源后的 worker，FTS 确认 KVID 77 的发布后第 17 代意图转为 clean。每项替换都核对 111 项路由及消费端源文件散列。 |
| D · 缺提供者 | 两版十份非空选集共 232 个必选提供者逐一删除，诊断含 owner 和缺失边。另物理删宿主启动十个命令，均在 assemble 阶段以 1 退出，无 stdout、数据库连接、账本或数据库文件。 |
| 本地正式发行 | Go 1.27.4，两种发行各有 linux/amd64、linux/arm64 两个目标，每目标五个可执行文件。已从每个文件重新计算 SHA-256 并核对清单。[20 份制品摘要](batch-8-artifacts.json) |

C/search 首次冷编译发现隔离副本缺少 worker 测试导入的 testcheckout。补齐这项测试源码后只重跑该冷分支，真实 worker、搜索端点与持久状态全部验过。C 的首支和后续分支间还修复了 go vet 检出的七个历史测试字面量。用同一源文件遍历器重算可精确复原两份含测试的散列，在这两份冷删快照中，去掉测试后的消费源码散列均为 `adab8d76bfd99793045790b6a7cbb150a231468de7fd23becb414e1059b5bdfe`。


三模块 verify 首轮发现三处架构回归。单 owner 测试夹具改为只认可真实清单中已登记的原生适配入口，独立原语夹具补齐被移除叶所提供的嵌套 ID，SQLite 标签存储将私有 JSON 记录的转换留在实际写入函数内部。标签校验仍在进入事务前完成，缺失与空列表的旧字节语义保持。三项精确复验均通过。已重跑标签真实写入、完整 SQLite 场景 E 和 F 的维护命令，并逐平台重建 SQLite 发行；SHA 变化范围为 server 与 data-maintenance，其余制品逐个复算一致。最终业务源散列为 `cc820b32628938273f3ea156e2d90d9bfc21f2e389280f7cdee5fa4d351b61f6`。

另在温缓存、实际删源的隔离副本中，用更新后的源码生成并重编七个直接受影响的命令组合。A 的 server 和 data-maintenance 与最终 SQLite 场景的二进制逐字节相同，五个 C 的 server 也逐项核对。七个生产包、模块和版本集合与各自首次冷证据的差异均为零。

## L3 终态

| 覆盖 | 执行结果 |
|---|---|
| Mongo 三模块 | 编译 389 个包，318 个含测试源码的包执行。首轮三项架构用例失败，保留原始非零退出和定向复验记录。按完整包名及测试名累计核对，971 项顶层测试、1,185 项子测试全部有通过事件，零跳过、零未解决失败。 |
| 全仓 race | 同一组 389 个包以 race 配置编译。318 个测试包、971 项顶层及 1,185 项子测试。首轮仅独立原语夹具失败，使用修复后夹具带 race 复验通过，无数据竞争报告。 |
| 对外协议 | Mongo 完整 compat 包有 408 个通过事件，含全部 111 个匿名路由。SQLite 在解除 Mongo 环境依赖后用同一份冻结金样通过 111 路由，A–F、维护、审计和容量见证通过。两版五进程均实际运行；最终 SQLite 五个生产闭包分别含 server 692、data-maintenance 363、mail-delivery-ops 284、video-index-ops 271、worker 298 个包，均无 Mongo 驱动、宿主或适配包。 |
| 容量与退出 | 两版每个窗口各发 100 次请求，1、20、200 行三档响应摘要逐档相同。实际子进程 GC 堆峰样本为 Mongo 5 MiB、SQLite 4 MiB，排空后池中在途数归零。SQL 三档均执行两条查询，原始 EXPLAIN 命中分页索引。采样来自本机回环单并发。 |
| vet 与文档 | 三模块 vet 首轮仅报告历史观看测试中的七处未具名字段初始化，该包修复后 vet 通过。文档解析器两项测试通过。完整检查首轮找出九个刚退役的 ABI 文件或行号引用，原审计链接已固定至仍含这些实现的历史 Git 对象。复验结果见[文档校验实录](batch-8-doccheck.json)。 |

[测试事件、冷删、业务摘要与原始记录散列](batch-8-gates.json) · [独立事件核对脚本](verify-batch-8.py)

在保留本次原始记录的工作区，从仓库根目录运行以下命令，可复核三个入口的测试、包清单、全量路由、六链及八个冷实验分支。原始整轮的非零退出仍可从对应 run 的 result.json 和 events.jsonl 查到。

```sh
python3 docs/architecture-upgrade/storage-provider-neutrality/evidence/verify-batch-8.py backend/.cache
```
