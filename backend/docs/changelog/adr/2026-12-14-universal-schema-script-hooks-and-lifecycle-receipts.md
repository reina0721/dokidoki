# ADR: 万能更新源 Schema v2、角色中立多目标驱动、白名单脚本钩子与统一生命周期回执

Status: implemented

[← 自研组件收敛与成熟开源库选型](2026-12-06-mature-foundations-and-wheel-convergence.md) · [架构演进与决策记录](../architecture-evolution.md) · [文档中心](../../README.md)

## Problem

在私有化单机部署、容器化部署、前后端分离部署与多服务协同演进场景下，早期绑定固定目录拓扑与单一服务端归档的自更新设计面临四项结构性瓶颈：

1. **更新源路径拼接耦合**：若客户端在配置的 URL 后硬编码拼接 `/channels/<channel>.json` 或 `.sig`，更新源将无法部署在根域名（`https://ota.example.com`）、任意深层网关路由（`https://example.com/xx/xx/xx`）或带租户查询参数的动态端点上，且无法安全引用跨域 CDN 预签名无后缀下载地址。
2. **前后端与多服务更新策略固化**：不同阶段对服务拓扑有截然不同的诉求——初期可能不希望把前端放入后端容器托管更新，后期业务增长后又可能需要切换为后端托管静态包热切、调用宿主机自定义部署脚本或通过签名 Webhook 通知外部前端/CDN 自更新，同时必须在某端禁用更新时拦截跨端协议不兼容的单边升级。
3. **动态自定义脚本的远程代码执行（RCE）与 SSRF 风险**：若控制台允许管理员直接输入任意 Shell 命令字符串或向第三方 CDN 转发私有源 `Authorization` 凭据，管理会话泄露或镜像跳转将演变为宿主机任意命令执行与凭据泄露。
4. **跨重启与远端异步更新的黑盒盲区**：守护进程重启交接期间 HTTP 连接中断，远端 Webhook 目标异步执行耗时不确定，缺乏统一的阶段进度模型向控制台、客户端与运维通道实时告知生命周期各阶段结果。

## Decision

在 [`contracts/infra/release`](../../../contracts/infra/release/manifest.go)、[`integrations/releasefeed`](../../../extensions/integrations/releasefeed/extension.go)、[`system/releasehost`](../../../extensions/system/releasehost/extension.go)、[`domains/site/systemupdate`](../../../extensions/domains/site/systemupdate/extension.go) 与 [`tools/localrelease`](../../../tools/localrelease/feed.go) 中落地 **Universal Update Source Schema v2 + 角色中立多目标驱动 + 白名单脚本钩子 + 8 阶段 `PhaseReceipt` 实时回执架构**，微内核 `kernel/` 保持零侵入：

1. **零路径硬编码的 Universal Update Source Schema v2（[`contracts/infra/release`](../../../contracts/infra/release/manifest.go)）**：
   - 客户端直接请求配置的入口 URL 获取 `UpdateIndex`，支持内联规范化 JSON `Ed25519` 多重签名（`signature`，域分隔前缀 `"dokidoki-release-v2\n"`）与可选外置 `signatureUrl`，支持内联 `releases[]` 与按需分拆外链 `manifestUrl`。
   - 扁平 `resources[]` 资源池完全按结构化字段（`component`、`kind`、`match.{profile,os,arch,labels}`，支持 `*` 通配跨平台前端资源包）计算特异度匹配，显式声明 `format`（`tar.zst`、`tar.gz`、`zip`、`raw`）与 `extract`（`single_file`、`multi_binary`、`directory`）；下载地址按 RFC 3986 双步解析 `Resolve(Resolve(docURL, baseUrl), url/urls[])`，兼容相对路径、站点根路径与跨域预签名直链。
   - Schema 内置声明式策略：基于 `SHA-256(nodeId + ":" + seed)` 的无状态确定性灰度放量（`rollout`）、故障版本毒丸撤回熔断（`retracted`）、跨版本跳板与 `minRollbackVersion` 数据库单向门约束、`Masterminds/semver/v3` 驱动的 `compatiblePeers` 跨组件协同版本范围校验，以及 `allStagedBeforeApply` 两阶段屏障编排。
2. **双层防 SSRF 与跨域凭据自动剥离拉取器（[`extensions/integrations/releasefeed`](../../../extensions/integrations/releasefeed/extension.go)）**：
   - 在 `RoundTrip` 与 `net.Dialer.Control` 双层阻断环回、私网与云元数据地址（除显式 `allowed_private_cidrs` 白名单外），阻断 DNS Rebinding；支持 `urls[]` 多镜像流式回退与字节级进度回调。
   - 仅当解析后的资源 Origin 与更新索引入口 Origin 完全一致时才附加私有源 `Bearer` 令牌，跳往第三方对象存储或 CDN 时自动剥离鉴权头。
3. **六类角色中立目标驱动与宿主机白名单生命周期脚本（[`extensions/system/releasehost`](../../../extensions/system/releasehost/extension.go) + [`domains/site/systemupdate`](../../../extensions/domains/site/systemupdate/extension.go)）**：
   - 系统不预置固定的“前端”或“后端”更新分支，所有可更新单元抽象为控制台可动态增删改的 `TargetRecord`，按需切换 `disabled`、`observe_only`、`managed_daemon`（`cmd/system-updater` 多守护进程不可变世代切换与 `/readyz` 自愈回退）、`hosted_directory`（后端托管不可变多世代静态目录原子热切换，兼容容器持久化数据卷并通过 `GET /hosted-ui/{targetId}` 注入 `X-DokiDoki-Bundle-Version` 响应头）、`custom_script` 与 `remote_webhook`。
   - 自定义生命周期钩子（`beforeSwitch`、`apply`、`afterSwitch`、`validateService`、`rollback`）仅允许引用宿主机只读目录 `UPDATE_SCRIPTS_DIR` 中预置的单段脚本文件名，采用无 Shell 直接 `exec.CommandContext` 执行并注入净化后的 `DD_UPDATE_*` 环境变量与临时 `DD_REPORT_FILE` NDJSON 回执文件，消除控制台任意命令注入面。
4. **统一 8 阶段 `PhaseReceipt` 回执、三通道远端收敛与跨重启 SSE 续连**：
   - 所有驱动统一输出 8 个正向阶段（`preflight`、`fetching`、`verifying_artifact`、`staging`、`draining`、`switching`、`verifying_health`、`post_switch`）及 2 个自愈阶段（`rolling_back`、`verifying_rollback`）的标准 `PhaseReceipt`。
   - `managed_daemon` 在移交 `system-updater` 前主动下发 `event: handover_restarting`（`retry: 1500`）即时闭合当前 SSE 连接以避免阻塞 HTTP 优雅排空；监管进程将重启期各阶段回执追加写入 `<UPDATE_ROOT_DIR>/operations/<opId>.ndjson`，新世代启动后自动导入合并回执并继续执行后续批次目标。
   - `remote_webhook` 采用 **HMAC-SHA256 签名推流回调（`POST /api/v1/system-update/hooks/{operationId}/feedback`）+ 主动健康/版本探针轮询（`statusProbeUrl`/`versionProbeUrl`）+ 阶段租约看门狗（`leaseSeconds`）** 三通道收敛，租约超时或探活失败时自动触发逆向回滚。
   - 对外同时提供管理端 `Last-Event-ID` SSE 实时流、公开脱敏生命周期端点（`GET /api/v1/system-update/lifecycle`）以及通过 `systemupdate` 动态配置命名空间热更新的运维通知 Webhook 与 `robfig/cron/v3` 维护窗口巡检。

## Alternatives considered

- **在控制台提供内联 Shell 脚本输入框并以 `sh -c` 执行**：否决。一旦管理员会话或控制库凭据失守，内联脚本等同于直接授予宿主机远程命令执行权限；宿主机目录白名单脚本 + 受控环境变量参数化可在保留任意部署扩展性的同时守住宿主权限边界。
- **整包引入平台绑定的自更新 SDK（如 `creativeprojects/go-selfupdate`）或完整四角色 TUF 服务端**：否决。前者强耦合 GitHub/GitLab API 且仅支持单文件覆盖，无法编排多守护进程、静态资源目录与远端 Webhook；后者要求高频离线重签短周期时间戳清单，抬高私有静态对象存储源的维护成本。
- **把前端与后端更新顺序写死在编译期代码中**：否决。不同规模与合规环境下的前后端托管关系差异显著，通过角色中立 `TargetRecord`、`batchOrder` 与 Schema `applyOrder` / `compatiblePeers` 声明式组合，无需改代码即可在纯外部前端、后端托管前端与 Webhook 联动前端之间平滑演进。

## Consequences

- **正向收益**：任何根域名、深层路径或网关形式的静态/动态源只需满足 Schema v2 字段契约即可接入；前后端与周边服务可随时在控制台调整驱动、批次与脚本钩子；管理员与外部系统在下载、解包、重启交接、探活与自愈回滚全链路均具备毫秒级可观测回执。
- **持续约束与守卫**：
  - [`imports_test.go`](../../../tests/arch/imports_test.go) 与 [`closure_test.go`](../../../tests/arch/closure_test.go) 持续锁定 `contracts/infra/release` 零第三方依赖以及 `cmd/system-updater` 最小编译闭包；
  - [`release_test.go`](../../../contracts/infra/release/release_test.go)、[`client_test.go`](../../../extensions/integrations/releasefeed/internal/client/client_test.go)、[`supervisor_test.go`](../../../extensions/system/releasehost/internal/hostmgr/supervisor_test.go) 与 [`handler_test.go`](../../../extensions/domains/site/systemupdate/internal/httpapi/handler_test.go) 持续验证双步 URI 解析、跨域凭据剥离、白名单脚本路径越界拦截、`compatiblePeers` 协同版本阻断、HMAC 回执鉴权与启动失败自动回滚。

---

[← 自研组件收敛与成熟开源库选型](2026-12-06-mature-foundations-and-wheel-convergence.md) · [架构演进与决策记录](../architecture-evolution.md) · [文档中心](../../README.md)
