# ADR: 契约驱动的通用自我更新、多代际切换与就绪门禁自动回退

Status: implemented

[← 「外简内熟」自研轮子收敛与成熟开源内核换血](2026-12-06-mature-foundations-and-wheel-convergence.md) · [架构演进与 ADR](../architecture-evolution.md) · [文档中心](../../README.md)

## Problem

在宿主机私有化部署、边缘单机部署与多地区镜像分发场景下，手工下载多进程静态产物、逐一校对 SHA-256 并人工停启存在三项结构性痛点：

1. **托管平台耦合与自定义镜像障碍**：常见开源自更新方案强绑定 GitHub / GitLab API，无法让管理员在后台面板自由指定任意静态对象存储（OSS / S3 / R2）、CDN 目录或内网镜像源。
2. **原地单文件覆盖引发跨进程版本撕裂与死锁风险**：后端单次发布同时交付 `dokidoki`（`server`）、`video-index-worker` 与运维命令；若仅让运行中的 `server` 原地覆盖自身可执行文件，不仅在 Windows 下受制于运行期文件锁，更会在新版本因配置缺失或 `database.setup@1` 校验失败而启动退出时彻底失去 Web 控制面，无法自救回退。
3. **动态自定义下载地址的远程代码执行（RCE）与内网探测（SSRF）风险**：若后台允许配置任意 URL 却缺乏编译期/宿主机固化的离线非对称签名校验与连接层地址拦截，管理员会话泄露或镜像劫持将直接演变为任意代码执行与云元数据探测漏洞。

## Decision

确立 **「双层静态契约 + 离线 Ed25519 信任锚 + 宿主机不可变多代际健康门禁切换」** 架构，严格分布在 `contracts/infra/release` 与三个正交扩展叶及极薄守护选集中，微内核 `kernel/` 保持零侵入：

1. **零服务端计算要求的 `Update Feed v1` 静态契约（[`contracts/infra/release`](../../../contracts/infra/release/manifest.go) + [`tools/localrelease`](../../../tools/localrelease/feed.go)）**：
   - 采用 `channels/<channel>.json(.sig)` 与 `releases/v<ver>/release-<os>-<arch>.json(.sig)` 双层 JSON 结构，内部引用一律采用受根路径约束的相对路径，任意静态目录整树同步至新域名后无需修改 JSON 或重新签名即可直接作为更新源。
   - 清单内置单调递增 `sequence` 与 `expiresAt` 拦截重放与冻结攻击，并通过 `minUpgradeFrom` 与 `minRollbackVersion` 显式编码跨版本升级基线及不可逆数据库/索引演进的回退下界。
   - 升级 `tools/localrelease` 支持编译期 `-X` 注入版本元信息（`Stamp`）、`-keygen` 生成离线密钥对，以及 `-publish-feed` 一键将多平台产物打包签名为标准静态更新源目录。
2. **安全隔离的动态源拉取集成（[`extensions/integrations/releasefeed`](../../../extensions/integrations/releasefeed/extension.go)）**：
   - 复用 `outboundhttp` 连接池与 `dependency` 熔断器，按调用入参接收动态 `Endpoint`；在 `RoundTrip` 与 `net.Dialer.Control` 双层实时拦截环回、局域网、CGNAT 与链路本地/云元数据 IP（除非显式配置 `UPDATE_ALLOWED_PRIVATE_CIDRS`），阻断 DNS Rebinding SSRF。
   - 强制校验基于域分隔前缀 `"dokidoki-release-v1\n"` 的标准库 `crypto/ed25519` 多签集合（支持新旧密钥并存轮换），受信任公钥仅从宿主机只读配置 `UPDATE_TRUSTED_PUBLIC_KEYS` 加载，绝不暴露任何 HTTP 写入口；携带私有源 `Bearer` 凭据时通过 `transport.SameOriginClient` 严格锁死源站 Origin。
3. **跨平台无锁代际目录与就绪门禁自动回退（[`extensions/system/releasehost`](../../../extensions/system/releasehost/extension.go) + [`cmd/system-updater`](../../../cmd/system-updater/main.go)）**：
   - 独立守护选集 [`systemupdater`](../../../extensions/catalog/systemupdater/profile.json) 仅装配配置、时钟与 `system.releasehost.supervisor` 共 3 个单元，不链接数据库驱动、HTTP 路由树或公网下载客户端。
   - 新版本在后台静默流式解压校验至 `<UPDATE_ROOT_DIR>/releases/<ver>/` 独立只读目录；切换时守护进程二次独立验签，向旧代际发送优雅停机信号等待完整 `Quiesce` 排空，拉起新代际进程并连续探测环回 `GET /readyz`：若候选进程提前退出或超时未就绪，立即终止异常候选进程并自动拉起上一代际已验证目录，向 `state.json` 记录 `rolled_back` 诊断。
   - 未配置宿主机代际目录（如 Distroless 容器部署）时自动运行于 `advisory` 只读提醒模式，保留后台版本检查而禁绝容器内原地改写。
4. **管理端控制面、源凭据锁源站与安全审计（[`extensions/domains/site/systemupdate`](../../../extensions/domains/site/systemupdate/extension.go)）**：
   - 拆分 `domains.systemupdate.store`、`domains.systemupdate.setup`、`domains.systemupdate.index-inspections` 与 `domains.systemupdate.http`，暴露 `/api/v1/admin/system-update/*` 8 条路由及叶内 `openapi.yaml`、`systemupdate.*` 双语词条。
   - 源修改、契约连通性预检、预下载与切换触发全部强制 `RequireBearerOnly` 直查主库核验 `admin.system_update.manage` 权限并写入 `audit.recorder@1`；更换自定义源 Origin 时若未同步重传新凭据则拒绝复用旧凭据，且 GET 接口永不回显凭据明文。

## Alternatives considered

- **整包引入 `creativeprojects/go-selfupdate`**：否决。该库传递依赖包含 GitHub、GitLab、Gitea 与 OAuth2 等大量第三方托管平台 SDK，违背平台中立契约与最小编译闭包原则，且仅面向单文件原地覆盖，不支持多进程同代际切换与启动期就绪探针失败自动回退。
- **强制要求自定义镜像源部署完整四角色 TUF（`theupdateframework/go-tuf`）仓库**：否决。完整 TUF 要求镜像维护者高频离线重签短周期 `timestamp.json`，大幅抬高站长自建纯静态对象存储镜像的运维门槛；吸收其 `sequence` 单调水位、`expiresAt` 过期保护与多公钥离线签名即可在零动态运维成本下覆盖同等防篡改与防重放目标。
- **由在线 `cmd/server` 直接原地重命名自身可执行文件并自重启**：否决。使处理公网流量的 API 进程持有可执行目录写权限违反最小权限原则，且一旦新二进制在 `Init` 阶段崩溃，失去父级监督者将导致实例彻底失联无法回滚。

## Consequences

- **正向收益**：任何对齐 `Update Feed v1` JSON 与签名的静态存储均可直接在后台配置启用；宿主机部署获得零文件锁冲突的多进程成套升级、秒级断网回退与新版本启动异常自动回切能力；容器部署安全降级为只读版本提醒；定制发行取消选中相关单元即可物理净退。
- **持续约束与守卫**：
  - [`imports_test.go`](../../../tests/arch/imports_test.go) 与 [`closure_test.go`](../../../tests/arch/closure_test.go) 锁定 `cmd/system-updater` 仅能绑定 `systemupdater` 最小选集，禁止混入数据库或业务域依赖；
  - [`supervisor_test.go`](../../../extensions/system/releasehost/internal/hostmgr/supervisor_test.go) 通过真实子进程启动崩溃样本持续验证自动回退闭环，[`client_test.go`](../../../extensions/integrations/releasefeed/internal/client/client_test.go) 与 [`handler_test.go`](../../../extensions/domains/site/systemupdate/internal/httpapi/handler_test.go) 持续守护 SSRF 拦截、跨源凭据隔离与 `minRollbackVersion` 数据库单向门拦截。

---

[← 「外简内熟」自研轮子收敛与成熟开源内核换血](2026-12-06-mature-foundations-and-wheel-convergence.md) · [架构演进与 ADR](../architecture-evolution.md) · [文档中心](../../README.md)
