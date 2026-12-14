# 本地多架构构建与供应链审计工具（`tools/localrelease`）

[← 命令入口说明](../../cmd/README.md) · [进程运维与发布手册](../../docs/guides/operations-and-release.md)

`localrelease` 枚举 `backend/cmd/` 下的全部可执行入口，静态校验每个命令导入唯一的发行选集（`extensions/catalog/<profile>`），构建跨平台无 CGO 静态二进制，打包签发 Universal Update Source Schema v2 更新源，并执行离线漏洞调用图扫描、CycloneDX SBOM 生成与第三方许可证探测。[构建主流程](main.go) · [输入闭包散列](inputs.go)

## 构建与审计命令

在 `backend/` 目录下执行（定义见 [`Makefile`](../../Makefile) 与 [`tools/devgo`](../devgo/README.md)）：

| 目的 | 命令 |
|---|---|
| 构建本机、`linux/amd64` 与 `linux/arm64` 产物 | `make release` |
| 仅构建当前宿主机平台产物 | `make release-host` |
| 仅构建指定 Linux 架构（`amd64` 或 `arm64`） | `make release-amd64` |
| 构建全量产物并执行漏洞、SBOM 与许可证审计 | `make release-audit` |
| 单独复核已构建产物 | `./tools/go run ./tools/localrelease -audit` |
| 生成离线 Ed25519 发布签名密钥对（JSON） | `./tools/go run ./tools/localrelease -keygen` |
| 将 `dist/` 产物打包签名为 `Update Source Schema v2` 更新源（默认 `tar.zst` + 内联签名 `index.json`） | `./tools/go run ./tools/localrelease -publish-feed -version 1.5.0 -channel stable` |
| 自定义外置 CDN 下载根与多组件附加资源包发布 | `./tools/go run ./tools/localrelease -publish-feed -version 1.5.0 -channel stable -base-url https://cdn.example.com/dokidoki/ -extra-resource web-spa:dokidoki-web:bundle:tar.zst:dist/web.tar.zst` |

## 产物清单、构建隔离与审计边界

1. **产物命名与校验**：每个目标平台在 `backend/dist/` 下产出十一个独立可执行文件（`server` 前缀为 `dokidoki-<os>-<arch>`，其余 `server-lite`、`realtime-gateway`、`async-worker`、`media-worker`、`data-maintenance`、`video-index-worker`、`video-index-ops`、`mail-delivery-ops`、`account-ops`、`system-updater` 按各自命令名加平台后缀，Windows 附 `.exe`）及 `release-<os>-<arch>.json`。上线或回切前先核对 `Binaries[].SHA256` 再启动进程。
2. **万能更新源索引与归档签发**：`-publish-feed` 在目标目录生成带内联规范化 Ed25519 多重签名（以及外置 `.sig` 备选签名）的 `index.json`，可将 `index.json` 直接挂载在任意根域名（如 `https://ota.example.com`）或任意深层路由上；支持 `-archive-format tar.zst|tar.gz|zip`、`-base-url` 相对/跨站下载基准、`-rollout` 灰度放量比例、`-split-manifests` 分通道外链清单以及 `-extra-resource` 多服务资源同源编排。
3. **源码闭包指纹（`SourceSHA256`）**：清单记录当前 Git `Revision`、`Dirty` 状态，以及按该命令真实编译闭包内全部 Go/汇编/`embed` 文件、三模块 `go.mod`、`backend/go.sum` 与对应 `profile.json` 计算的 `SourceSHA256`、`ProfileSHA256`、`BindingSHA256`。构建前后两次重算，构建期间源文件发生变动立即报错退出。
4. **确定性编译参数**：每个目标先通过 `extcatalog check`，再以只读模块、`CGO_ENABLED=0`、`-trimpath`、`-buildvcs=false`、`-ldflags=-w` 编译（基线指令集 `amd64 v1` 与 `arm64 v8.0`），剥离 DWARF 调试段并保留符号表供静态漏洞调用图分析。[容器多阶段构建定义](../../Dockerfile) · [本地 Go 工作区](../devgo/main.go)
5. **离线漏洞与符号核验**：[`audit.go`](audit.go) 与 [`symbols.go`](symbols.go) 执行三模块 `go mod verify`，下载完整公开 [Go 漏洞库](https://go.dev/security/vuln/) 快照后通过本地文件 URL 扫描源码调用图与各二进制实际可解析符号（不向外上传私有包名或产物），结果写入 `dist/audit/summary.json`。
6. **SBOM 与许可证探测**：[`licenses.go`](licenses.go) 调用固定版本 [CycloneDX](https://github.com/CycloneDX/cyclonedx-gomod) 生成逐产物 `*.cdx.json`，并使用 [go-license-detector](https://github.com/go-enry/go-license-detector) 对运行时第三方模块与标准库的许可文本输出 `licenses.json` 供合规复核。[CI 自动化定义](../../../.github/workflows/backend.yml)
