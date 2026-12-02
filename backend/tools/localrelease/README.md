# 构建和检查本地二进制

从仓库根执行下表的 PowerShell 命令。Make 和 Task 从 `backend/` 运行。构建程序枚举 `cmd` 下的 main 包，从命令的直接 import 确认唯一 profile；新增可交付命令需要自己的 profile。[命令目录](../../cmd/README.md) · [枚举与输入指纹](inputs.go)

| 目的 | PowerShell | Make |
|---|---|---|
| 构建 Linux amd64、Linux arm64 和本机 | `.\backend\tools\go.ps1 release` | `make release` |
| 只构建本机 | `.\backend\tools\go.ps1 --task release-host` | `make release-host` |
| 只构建 Linux 指定架构 | `.\backend\tools\go.ps1 --task release-arm64`，或 `release-amd64` | `make release-arm64`，或 `make release-amd64` |
| 构建并进行供应链检查 | `.\backend\tools\go.ps1 --task release-audit` | `make release-audit` |
| 单独检查刚构建的同一批产物 | `.\backend\tools\go.ps1 run ./tools/localrelease -audit` | `make release-audit` 可重新构建同源产物并检查 |

## 获取、启动和回切

每个目标在 `backend/dist/` 生成五个独立命令和 `release-<os>-<arch>.json`。站点沿用 `dokidoki-linux-amd64`、`dokidoki-linux-arm64` 等文件名，其他按命令名冠以相同平台后缀；Windows 文件另带 `.exe`。Linux 本机若已在矩阵中，只构建一次。

| 命令名 | 实际 profile | 启动行为 |
|---|---|---|
| `server`，实物前缀 `dokidoki` | `serverfull` | 按站点配置监听，`/healthz` 与 `/readyz` 按原协议判断，收到终止信号排空。 |
| `data-maintenance` | `datamaintain` | 运行一次计划、校验、索引或保留报告。带写入的模式另按运维手册授权。 |
| `video-index-worker` | `videoindexworker` | 使用独立 Mongo、ES 配置运行持续核对。 |
| `video-index-ops` | `videoindexops` | 单次查询或显式受控操作后退出。 |
| `mail-delivery-ops` | `maildeliveryops` | 按条件分页核查投递账本，人工确认遵循记录版本。 |

从选定平台的清单取 `Binaries[].File`、`Bytes`、`SHA256`，在目标机用 `Get-FileHash -Algorithm SHA256` 或 `sha256sum` 核实后再启动。保存上一版文件及对应清单，回切时先排空当前进程，再按同样方式验证并运行上一版。各命令所需的专用身份、协议及写入范围见命令指南和各批实物回切验收。[启动与运营说明](../../cmd/README.md) · [验证交付](../../../docs/architecture-upgrade/foundation-review/evidence/16-local-release.md)

## 清单的来源和边界

- `Source.Revision`、`Source.Dirty` 来自当前 Git HEAD 与工作树状态。以源代码归档构建时标记 `source-archive`，无 Git 状态用 null 表示。每件实物还有 `SourceSHA256`，以该命令本地包依赖闭包中真正被编译的 Go、汇编及嵌入文件、三个模块的声明、后端 go.sum 和本 profile 原始 JSON 的路径及内容散列计算。构建前后重算，源输入变化即失败。组件另有 Go 模块版本、模块校验和、实际工具链版本；`ProfileSHA256` 和 `BindingSHA256` 指向选集及生成绑定。[构建实现](main.go) · [输入清单](inputs.go)
- 每个目标先执行既有 extcatalog 检查，再使用只读模块、`CGO_ENABLED=0`、`-trimpath`、`-buildvcs=false`、`-ldflags=-w`。制品保留 Go 符号，去掉 DWARF。基线指令集为 amd64 v1 和 arm64 v8.0。Git 状态另存清单，同源构建可直接按字节比较。这些本地摘要用于对应源与实物，文件可写者也能改清单；交付链尚无外部签名。[构建与跨架构入口](../../Taskfile.yml) · [可选容器打包](../../Dockerfile)
- `dist/audit/summary.json` 记录工具版本、官方 Go 漏洞库快照 SHA-256 和逐项状态。首次安装工具走固定公开模块版本和 Go 校验和数据库；扫描下载完整公开漏洞库后使用本地文件 URL。源码、包名和产物不作为漏洞查询上传。工程不需要部署凭据。三个模块各执行 `go mod verify`；每个平台核对完整工程、kernel、contracts 的源码调用图与每件实物的可解析符号。出现命中、二进制被改写、源与清单不符、工具或数据库失败，审核进程退出非零。[扫描入口](audit.go) · [符号能力检查](symbols.go) · [Go 官方漏洞管理](https://go.dev/security/vuln/)
- 每个 `*.cdx.json` 是固定版本 CycloneDX 工具从该实物生成的组件清单，按产物逐项比对第三方 Go 模块版本。组件主版本以本地源码指纹表示。`licenses.json` 为去重后的运行时模块与 Go 标准库列出许可、NOTICE、PATENTS 等文档 SHA-256 及许可证探测证据。探测器仅收到从模块缓存选出的文档；`Review`、候选、置信度供后续许可复核。仓库自有代码的授权由所有者决定，不从第三方探测结果推断。[许可证检查](licenses.go) · [CycloneDX 工具](https://github.com/CycloneDX/cyclonedx-gomod) · [许可证探测器](https://github.com/go-enry/go-license-detector)
- 更新 Go 工具链、检查工具、Actions 或容器基础镜像时，核对上游新版本的提交、模块校验和或镜像索引摘要，更新源码中的固定值，重跑本节构建、扫描和本地启动。CI 的产品交付步骤只构建本地二进制并检查。CI 测试可启动临时 Mongo 副本集；产品镜像、发布凭据和对外上传均非本地交付前置。[CI 定义](../../../.github/workflows/backend.yml) · [Go 工作区](../workspace/main.go)

