# 批次 16 · 本地发行与供应链验收

`go.ps1 release` 从当前 `cmd` 找到五个命令，在 Windows/amd64 构建本机及 Linux/amd64、Linux/arm64 共 15 件二进制。三个目标先分别校验六个 profile 的真实输入；`make release`、`release-amd64`、`release-arm64` 和原站点文件名继续可用。完整构建与扫描分别走 `release` 和 `release-audit`。两种入口都不向外发布。[命令与选集](../../../../backend/cmd/README.md) · [本地发行手册](../../../../backend/tools/localrelease/README.md) · [Task 入口](../../../../backend/Taskfile.yml)

## 实际交付件

下表为最终实物的 SHA-256 前 12 位，供定位。验收以 `backend/dist/release-<os>-<arch>.json` 中的完整 64 位摘要、字节数、Go 版本、profile 及源码指纹为准。构建使用 Go 1.27.4、三个工作区模块与只读依赖。Git HEAD 为 `83a3c613032fe4025b482a227ca1a38ba4372427`，`Dirty=true`，本次实际输入包含未提交变更。一个提交号不足以复现该工作树；每件实物另有选中源码、选集及生成绑定的 SHA-256。[输入收集](../../../../backend/tools/localrelease/inputs.go) · [实际构建](../../../../backend/tools/localrelease/main.go)

| 命令 | Linux/amd64 | Linux/arm64 | Windows/amd64 |
|---|---|---|---|
| `server` | `67df33439500` | `cec2bcc8dc8a` | `6a8ebcd58407` |
| `data-maintenance` | `4e8ee2018e10` | `1f30ae6815e6` | `84d2faa34f6d` |
| `video-index-worker` | `b4d0bb03f039` | `5cedd2c15ee2` | `65dee310a7ca` |
| `video-index-ops` | `0040d22bf290` | `a89d1f92eaa3` | `ea225fac0d07` |
| `mail-delivery-ops` | `41c73d25870e` | `f53b2331a9dd` | `846633521b98` |

每个命令的二进制均由 Go 标准 buildinfo 读取模块、版本和校验和。当前本机 `server` 的外形及编译输入与 Linux 略有不同，两个 Linux 架构的独立实物摘要也不同。保留的 Dockerfile 按相同 `-w` 与基线参数编译站点，锁定官方 Go builder 和 distroless nonroot 镜像索引 digest。CI 使用锁定提交的 checkout、setup-go，临时 Mongo 镜像也锁定 digest；verify 工作运行文档检查并生成本地发行和扫描结果。[可选镜像定义](../../../../backend/Dockerfile) · [CI 工作流](../../../../.github/workflows/backend.yml)

## 安全公告、符号和许可

1. 本次使用完整官方 Go 漏洞库快照 `a71565a40a0bd2bf5b1b46bcc333df3c4645ea7543c559d87350889c35702674`。扫描程序先下载无项目参数的公共归档，随后使用本地 file URL。三个工作区模块分别通过 `go mod verify`。每种目标的 govulncheck 源扫描覆盖 `./... ./kernel/... ./contracts/...`；每件二进制分别生成 CycloneDX 清单并检查符号。扫描失败、源指纹不符、实物摘要不符或扫描器读不到该命令的符号都会阻止通过。所用工具为 govulncheck v1.10.0、cyclonedx-gomod v1.12.0、go-license-detector v4.3.1，仅进入工程审计工具缓存。[本地检查实现](../../../../backend/tools/localrelease/audit.go) · [符号检查](../../../../backend/tools/localrelease/symbols.go) · [Go 官方扫描器及限制](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck)
2. Go 公告 GO-2026-6975 涉及本仓库依赖的 OTel v1.29.0 中 W3C Baggage 解析。旧 `-s -w` 去掉符号表时，govulncheck 会按已知模块列出公告中的函数。改用 `-w` 保留链接符号和内联元数据后，以最终发出的同一件实物扫描。三个目标对应用及其命令均未报告可达漏洞函数，verbose 报告仍列出该受影响依赖包。现有观测入口只对验证后的 `traceparent` 使用 `propagation.TraceContext`，未接入 `baggage.Parse` 或 `propagation.Baggage.Extract`。任何引入上述解析器、改变传播协议或更换依赖版本的变更都须重跑门禁。检测不使用漏洞 ID 白名单。[实际传播边界](../../../../backend/extensions/system/observability/internal/tracing/propagation.go) · [官方安全公告](https://pkg.go.dev/vuln/GO-2026-6975)
3. `go tool nm` 只能对照独立符号。以同一个无网络、无敏感输入的小函数 `answer.Adjust` 编译三个目标，三件实物都没有该函数的独立符号；固定版本 govulncheck 均从内联信息提取出它，分别提取 2,710、2,682 和 2,790 个函数。日常审计另核对每件实物的扫描器结果确含 `main.main` 且目标、命令路径和工具链匹配。[反例测试](../../../../backend/tools/localrelease/main_test.go)
4. 直接升至官方修复版本 OTel v1.47.0 时，Elastic transport 导入的 global tracer 会引入 auto/sdk。已分别构建 v1.2.1 与 v1.2.2 两个隔离候选，给 `OTEL_SPAN_ATTRIBUTE_COUNT_LIMIT` 设置无敏感信息的非法测试值，两者都在 main 之前把原值写入标准错误。保留原有的进程配置与脱敏约束。本批未修改产品 go.mod/go.sum 的 OTel 版本；后续应在可取消自动 SDK 初始化、或切换到保持多节点/认证/TLS/重试契约的受支持 ES 接口后重评，再跑此次进程隔离和交付检查。[观测选型依据](03-sdk-isolation.md) · [Elastic 连接选择](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/internal/transport/nodes.go) · [进程隔离测试](../../../../backend/extensions/system/observability/internal/tracing/reporter_test.go)
5. 每件交付的外部模块版本与 CycloneDX 二进制组件记录逐项核对。跨目标去重后，对 54 个外部 Go 模块和 Go 标准库的许可/NOTICE/PATENTS 原文文件记录 SHA-256，并对文件执行检测。每条结果保留文件哈希、候选 SPDX 名和置信度，同一份文档的并列结果需结合原文解释。仓库自有模块的授权不由该扫描推定。此份本地报告不授予额外分发许可。[许可检查](../../../../backend/tools/localrelease/licenses.go) · [CycloneDX 组件说明](https://github.com/CycloneDX/cyclonedx-gomod)

## 复跑与收据

从仓库根运行。第一条复跑三目标全部真命令的交付和供应链门禁。第二条只跑工程工具自身的有效目标、符号退化、清单错配、模块漏报和许可证输入边界测试。

```powershell
.\backend\tools\go.ps1 --task release-audit
.\backend\tools\go.ps1 test -count=1 -v ./tools/localrelease
```

在同一工作树、工具链和官方漏洞库快照上，第二次完整执行 `release-audit` 退出码为 0。逐文件从磁盘重新计算 SHA-256，15 件二进制与第一次一致，三个目标的发行清单逐字节一致。34 项检查全部通过，包含三个目标的源码扫描、15 份 CycloneDX 清单、15 次实物符号扫描和一次跨产物许可证核对。单件实物提取到 13,067 至 35,578 个函数。发布工具的四个定向测试与独立文档门禁也通过。重复构建记录见同批缓存的 `release-audit-repeat.txt` 和 `reproducibility.json`。

正式收据在 `backend/dist/audit/summary.json`，各实物另有 `*.cdx.json`、`*.vuln.txt`。原始本地实验保存在 `backend/.cache/architecture-evidence/foundation-review/16/` 中的 `release-build.txt`、`supply-final.txt`、`release-tool-tests.txt`、`inlining.json` 和 `unsafe-initialization.json`。同目录 `linux-startup.txt` 记录 Windows 本机运行两个 Linux 客体、各自核对二进制摘要并启动五个命令的结果。
