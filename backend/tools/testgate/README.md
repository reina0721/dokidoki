# 发行测试入口

在 `backend/` 执行命令。三种调用都使用当前 Go 工作区和 `GO` 指定的工具链。测试以 `-count=1` 运行。

| 命令 | 依赖与实跑范围 |
| --- | --- |
| `go run ./tools/testgate` 或 `go run ./tools/testgate -edition mongo` | `DOKIDOKI_TEST_MONGODB_URI` 指向可写的专用副本集。编译 kernel、contracts、产品三个模块，执行各模块全部含测试源码的包。完整发行场景选择 Mongo 的 A–F。 |
| `go run ./tools/testgate -edition sqlite` | 使用临时 SQLite 文件。执行同一套 A–F 的 SQLite 分支和完整服务器的 111 个匿名 HTTP 请求，可在无 Mongo 环境中单独运行。 |
| `go run ./tools/testgate -race` | 使用与 Mongo 全仓入口相同的前置条件与包集合，编译和测试均打开 Go 的 race detector。 |

全仓入口先在每个模块执行 `go build ./...` 和 `go list`，记录全部包及其 `TestGoFiles`、`XTestGoFiles`，再将有测试源码的包逐一列为 `go test` 的入参。命令行过长时分段执行。任一包编译失败、任何测试或包发生 skip/fail、测试事件未闭合、预期包或场景没有通过记录，都会使门禁失败。

两版均要求 A–F 和 F 的 maintenance、audit 子项分别通过。SQLite 匿名测试逐条比对既有冻结路由名及真实 HTTP 响应。完整发行场景为 server、data-maintenance、mail-delivery-ops、video-index-ops、video-index-worker 检查依赖闭包、构建静态程序。SQLite 的结构化依赖检查覆盖 Mongo 驱动、宿主与存储适配包。

每次运行都会打印本次 `.cache/architecture-evidence/ci/run-*/` 目录。可从 `result.json` 查看模式、最终状态及错误，`*.jsonl` 保存包与测试的终态。全仓运行的 `*-packages.json` 包含模块枚举，`<edition>-release.json` 包含五个程序的选集、绑定与二进制散列及依赖包数量。失败步骤另存 `*.log`，包括编译诊断或按包标记的测试输出。物理移除 provider 的冷检验使用独立的 `tools/editiongate` 入口。

`make verify-sqlite` 可独立执行 SQLite 发行门禁。运行 `make verify-providers` 前准备两版所需的固定模块下载、专用 Mongo 副本集、mongod 和 ffmpeg。各删源分支从本机模块下载目录读取已校验的源包，使用独立空 GOCACHE 和 GOMODCACHE 冷编译。程序、编译清单、负例和端到端的测试事件写入本次 .cache/architecture-evidence/cold/run-* 目录。CI 的 verify 作业在原三模块验证后执行两项门禁。
