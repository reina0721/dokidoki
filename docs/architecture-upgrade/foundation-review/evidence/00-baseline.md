# 批次 00 验收记录

**批次 00 已建立事实基线，待统一验收。** 生产基线为 `83a3c613032fe4025b482a227ca1a38ba4372427`。变更限于文档、测试及其合成数据。生产清单、生成绑定、配置缺省和业务副作用沿用该版本。当前工作树未提交，以通过门禁时的输入和结果核销。[实施批次](../implementation.md) · [共同门禁](../gates.md)

## 协议和副作用

| 验收对象 | 本轮可复核的结果 |
|---|---|
| 路由全集 | 固定服务端提交有 107 个唯一 method/path。当前 serverfull 的 76 个选中单元贡献 111 项，与独立冻结表双向差集为空、重复项为零。Go 增量为两个问候 HEAD 和两个健康探针 GET。按键排序、UTF-8、每行 LF（含末行）所得 SHA-256 为 `66883e9669f27c55378770d746fc27f552d66074ba2f97284e65cee1b00de293`。逐条列出贡献者、操作 owner、网页/控制台及实际请求或处理器断言。[111 项核对表](../../01-current-state/routes-and-setups.md) · [独立冻结表](../../../../backend/tests/compat/route_inventory_test.go) |
| HEAD、协商和准入 | `TestExplicitGreetingHEAD` 已经实际通过完整发行的 TLS 监听器发出两个 GET、两个 HEAD，逐项断言 200、文本类型和响应体。其他 GET 的回退与 Allow 由协商守卫覆盖。RBAC 在缺主体或拒绝分支的状态、正文和 CORS 头分别由 HTTP/Mongo 与替换发行用例固定。[问候与 Allow](../../../../backend/tests/compat/server_test.go) · [RBAC 与 CORS](../../../../backend/tests/compat/http_mongo_test.go) · [替换发行](../../../../backend/tests/compat/reverse_http_test.go) |
| 账号、Cookie 和输入 | 浏览器生命周期用例固定跨请求 Cookie 变化、登录/续期/登出。解码入口锁定坏请求在账号访问之前结束；Cookie-only 用例覆盖可空请求体。业务 `success:false`、空数组及 200/403/500 的落点按各路由核对。[账号生命周期](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/acceptance/browser_lifecycle_test.go) · [坏输入](../../../../backend/tests/compat/json_errors_test.go) · [请求体策略](../../../../backend/extensions/platform/webpolicy/api/body_test.go) |
| 公开邮件 | 9 种语言 × 8 个场景各保存完整主题与 HTML，含前导零。测试只读取冻结文件作为预期；将英文主题的一个 ASCII 字节改在临时编译覆盖层后，正常用例反转为失败。未知场景还断言投递次数和库中预留数均为零。[72 组金样](../../../../backend/extensions/domains/identity/verification/internal/mailcopy/testdata/verification-mail.golden.json) · [逐字节测试](../../../../backend/extensions/domains/identity/verification/internal/mailcopy/render_test.go) · [早失败](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/email/delivery_test.go) |
| Mongo、ES 与 SMTP 的先后 | 邮件投递入口用独立 DB 读取检查本代预留已提交，邮件中的码与持久记录一致。同步投递失败只回补本代，出现更新一代时保留新值。视频在外部写完后取消、提交确认丢失等情况下核对 PUT/DELETE 的实际调用序列与主库终态。专用可写副本集运行验证域、SMTP、视频 publication 共 17 个包通过。[邮件代际与独立读取](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/email/compensation_test.go) · [视频事务与索引](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/publication/review_test.go) |

## 本机运行成本

Windows/amd64，Core i5-12400。每项串行运行 100 次，走 serverfull 的 TLS listener、专用可写 Mongo 副本集和回环 ES 替身。每个热路径先预热一次，六个场景共 600/600 次通过响应断言。分配量包含客户端、服务端与测试断言。冷启是在已有 schema 上创建全新实例、执行 setup、握手并取得 ready；同一组还单独测量空闲关停。[基准和数据构造](../../../../backend/tests/compat/capacity_test.go)

| 操作 | p50 / p95 / p99（ms） | B/op | allocs/op |
|---|---|---:|---:|
| 冷启至 TLS ready | 26.3335 / 47.6109 / 66.1305 | 2,140,772（完整启停） | 17,280（完整启停） |
| 空闲关停 | 0.8182 / 2.0025 / 4.4104 | 计入上一行 | 计入上一行 |
| 问候 GET | 0.0863 / 0.1196 / 0.1587 | 11,244 | 106 |
| Mongo 邮箱存在性查询 | 0.6226 / 0.8951 / 1.1761 | 23,020 | 233 |
| 首页读取、应用屏蔽并核对可见项 | 3.5091 / 4.4925 / 5.1700 | 82,528 | 842 |
| bcrypt cost 8 登录 | 15.1093 / 17.7749 / 19.4241 | 36,160 | 301 |
| 视频搜索，经本地 ES | 0.2378 / 0.3353 / 0.4799 | 21,723 | 242 |

100 个计时搜索实际触发 100 次上游请求。既有装配 benchmark 同样各运行 100 次，serverfull 平均 2.726 ms、1,199,307 B/op，静态预检 0.512 ms、311,913 B/op，使用合成配置的 ProductComposition 3.070 ms、1,143,213 B/op。这组数据可在同一数据量、并发度和机器上复测。饱和吞吐、真实数据规模和生产 SLO 仍须到对应部署测定。[装配基准](../../../../backend/tests/compat/composition_test.go)

从仓库根运行，先让 `DOKIDOKI_TEST_MONGODB_URI` 指向专用可写副本集。

```powershell
.\backend\tools\go.ps1 test -count=1 -run '^$' -bench '^BenchmarkFoundationCapacity$' -benchtime=100x -benchmem ./tests/compat
.\backend\tools\go.ps1 test -count=1 -run '^$' -bench '^Benchmark(Full|Product)Composition$' -benchtime=100x -benchmem ./tests/compat
```

## 构建和回切

本机已通过 `extcatalog check -profile serverfull`、`extcatalog check -profile minimal`、`--task check` 和 `build -o .cache/server-check.exe ./cmd/server`。两个 Linux 目标已从本轮生产输入编译。全量测试、竞态及镜像比对分别登记，单项结果不核销整批标记。本地脱敏明细在 `backend/.cache/architecture-evidence/foundation-review/00/`。

此批没有部署配置变更、持久数据迁移或新运行依赖。回切单位为对应的文档、特征断言及其 fixture；撤回有误断言时在此记录原由。恢复基线二进制可继续读取原 BSON，批次测试只在隔离临时库造数与清理。

## 2026-12-02 中止与恢复条件

全量验收期间，专用 Mongo 主节点在 10:01:47（美东时间）处理 `createIndexes` 返回 `OutOfDiskSpace`（14031）。该次命令测得可用 17,752,064 字节，低于 Mongo 强制的 524,288,000 字节。此前同一副本集已完成临时库读、写、删除。Windows 验证进程和本轮 Linux 验收虚拟机已停止，原专用副本集保留。

| 实测项目 | 截止中止时的结果 |
|---|---|
| Windows 三模块 verify | `run-411435112` 已回收 kernel 76 个、contracts 8 个通过的测试事件。产品已记录 558 个通过、11 个失败测试事件；整次运行未完成，停止后退出码 201。不得将其余未结束项计为通过。 |
| Linux verify / race | 最终输入未跑完。环境恢复后从头实跑、留存三模块终态。 |
| 容器启动 | 最终映像首项 amd64/proxy 进程已启动，随后在 ready 前退出；当前记录不足以单独确认退出原因。中间快照结果不替代最终候选。 |
| 运行成本与文档审计 | 上表 600 个容量样本均通过。常驻文档、专题、固定参考目标与标题锚已有全树校验；恢复时随最终文档再验。 |

本机脱敏诊断为 `backend/.cache/architecture-evidence/foundation-review/00/space-interruption.json`，完整的测试终态事件在 `backend/.cache/architecture-evidence/ci/run-411435112/`。恢复前由操作者为构建临时目录和测试副本集提供足够磁盘空间，或指定有足够容量的验收工作区和专用可写副本集。500 MiB 是该 Mongo 命令自身的最低余量；冷构建、并行测试和数据库数据还需额外空间。恢复时系统盘实测可用 4,898 MiB，同一专用副本集重新通过临时库写入、读取与删除。按最新执行顺序，已停止本次刚启动的全量验证，继续阶段 01；在 00–16 全部实现后，用最终候选复跑共同门禁、各阶段专项及映像 ready 与回切，逐项核销。
