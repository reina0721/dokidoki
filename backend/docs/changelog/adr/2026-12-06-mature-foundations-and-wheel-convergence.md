# ADR: 「外简内熟」自研轮子收敛与成熟开源内核换血

Status: implemented

[← 阶段一 ADR：社区业务闭环与单机高并发底座](2026-12-06-phase1-closed-loop-and-hot-concurrency.md) · [架构演进与 ADR](../architecture-evolution.md) · [文档中心](../../README.md)

## Problem

在[阶段一社区业务闭环与单机高并发底座](2026-12-06-phase1-closed-loop-and-hot-concurrency.md)落地后，全仓审计暴露出三类基础轮子过度手搓与门禁失衡问题：

1. **重复手搓链表淘汰与拍脑袋估算内存字节**：`system/hotcache` 原先手写 32 分片 `sync.Mutex + container/list + map` 经典 LRU 与通道单飞，缺乏频率保护，面对后台巡检或爬虫顺序扫描冷键时易发生缓存污染；同时契约强迫调用方返回 `Bytes` 估算值，导致 `videos`、`blocking`、`rbac`、`profiles`、`accounts`、`votes` 6 个业务叶各自硬编码失真的字节公式。此外 `videos/internal/viewcount` 与 `webpolicy/internal/ingress` 也各自维护 `container/list`，前者造成高频判重与刷盘争抢单锁，后者在队首遇到慢恢复限流桶时会阻塞后方已回满空闲槽的回收。
2. **工具链残留缩进硬切与围栏计数解析器**：`tools/extcatalog/openapi.go` 原先靠硬数 0/2/4 个前导空格切分 YAML，遇到行尾注释、多行块标量 `|`、锚点引用或 4 空格合法缩进即易误切，且不支持叶级 `components` 合并与本地 `$ref` 断链校验；`tools/doccheck/governance.mjs` 在已加载 `markdown-it` 的前提下仍手写反引号翻转与极简 frontmatter 扫描，遇到四反引号嵌套围栏或复杂 YAML 标量即失效。
3. **架构守卫与发布许可证门禁两头失衡**：`tests/arch` 将标准库 `database/sql/driver` 连带纳入 `vendorSDK` 闭包拦截，易误伤仅实现 `sql.Scanner`/`driver.Valuer` 的纯算法三方库，且未覆盖 `system/*/internal` 与 `platform/*/internal` 的内部适配地位；同时 `tools/localrelease/licenses.go` 仅生成许可证报告而未对弱传染/强传染或未识别协议执行自动阻断，`extensions/domains/**` 亦缺少禁止重造淘汰链表的防倒退守卫。

## Decision

确立 **「外简内熟」** 工程选型铁律（对[阶段一 ADR](2026-12-06-phase1-closed-loop-and-hot-concurrency.md) 中 `hotcache`、`viewcount` 与 `ingress` 内部内核做非破坏性升级，外部 HTTP、BSON 与环境变量表面 100% 兼容）：

1. **划定自研与引入成熟库的硬边界**：
   - **坚定保留自研**：决定单叶自治与逆序优雅停机的微内核 [`kernel/`](../../../kernel) 与基于官方 `go/ast`、`go/types` 的静态装配器 [`extensions/assemble`](../../../extensions/assemble) / `tools/extcatalog` 主干；百行以内无锁纯编码算法（[`uuidv7.go`](../../../contracts/infra/entropy/uuidv7.go)、[`shortcode.go`](../../../extensions/domains/video/videos/internal/shortcode/shortcode.go)）。
   - **严密封装成熟开源库**：凡涉及抗扫描缓存淘汰、标准语法（YAML 1.2 / CommonMark）解析或通用并发原语，一律在 `internal/` 或 `tools/` 内封装满足五条准入硬门槛（零 CGO、纯宽松 SPDX 许可证、零 `init()` 失控协程且支持 `Quiesce`、支持虚拟时钟注入、公开契约零三方类型外泄）的成熟库。
2. **`system/hotcache` 换装 `otter/v2 + x/sync/singleflight` 并免除业务算字节**：
   - [`contracts/infra/hotcache`](../../../contracts/infra/hotcache/cache.go) 将 `Spec.MaxBytes` 与 `Entry.Bytes` 降为可选，默认按 `Spec.MaxEntries > 0` 纯条数限容，提供 `GetOrLoad` 与 `GetOrLoadWithTTL` 泛型辅助函数；纯条数模式下不向 `read_cache_evicted_bytes` 写入假估算值，仅在显式开启 `MaxBytes > 0` 时统计字节驱逐；彻底删除 6 个业务叶的手算字节函数。
   - [`system/hotcache/internal/store`](../../../extensions/system/hotcache/internal/store/cache.go) 内部封装 `github.com/maypok86/otter/v2`（自适应 W-TinyLFU、桥接 `clock.Source`、按条目动态 TTL、受 `Factory` `WaitGroup` 管控的 `Executor`）与 `golang.org/x/sync/singleflight`，完整保留首请求取消不误杀同键等待者、`Delete`/`Purge` 原子世代防脏回填（`superseded`）及宿主 `Quiesce`/`Defer` 停机排空三大不变量。
3. **四分法精准收敛并发与淘汰组件**：
   - **`videos/internal/viewcount`**：拆掉手搓 `container/list` 去重表，`domains.videos.views` 通过可选 `hotcache.factory@1` 分配独立 `videos-view-dedup` TTL 命名空间在锁外完成观看去重（未装配 `hotcache` 时回退至内部轻量有界集），`Buffer` 专注异步差量累加与 `Quiesce` `BulkWrite` 落盘。
   - **`webpolicy/internal/ingress`**：移除 `container/list` 节点包装，改为紧凑切片 + 环形扫描游标按定长步长回收“空闲超 `idleTTL` 且令牌已回满”的槽位，消除队首慢恢复桶阻塞后方空闲槽回收的问题；**严守满表走 `peerOverflow`/`accountOverflow` 兜底桶、绝不驱逐未回满受限键的防刷安全红线**。
   - **`history/internal/watch` 与 `videosearch`/`probes` 探测合并**：独立保留现状——前者每次调用须阻塞等待 MongoDB 多数派持久确认并含事务旁路与超时二次核实，后者具备“末位等待者取消才连带取消底层探测”语义，均与内存缓存单飞语义正交。
4. **工具链标准语法 AST 化**：
   - [`tools/extcatalog/openapi.go`](../../../tools/extcatalog/openapi.go) 换装 YAML 官方组织维护的 `go.yaml.in/yaml/v3` `yaml.Node` AST（仅 `tools/` 引用，生产二进制零字节增量），支持块标量、注释、锚点合并、叶级 `components` 安全合并（同名异构精确定位冲突叶子与行号）及全树本地 `#/...` `$ref` 断链静态校验。
   - [`tools/doccheck`](../../../tools/doccheck/governance.mjs) 直接复用 `check.mjs` 已解析的 `markdown-it` Token 流提取顶层 `##` 标题，并使用锁入 `package-lock.json` 的零依赖标准 `yaml` 库解析 `SKILL.md` frontmatter。
5. **纯宽松许可证白名单与防倒退架构守卫**：
   - [`tools/localrelease/licenses.go`](../../../tools/localrelease/licenses.go) 强制执行生产二进制 10 项纯宽松 SPDX 白名单（`MIT`、`MIT-0`、`Apache-2.0`、`BSD-2-Clause`、`BSD-3-Clause`、`ISC`、`0BSD`、`Unlicense`、`CC0-1.0`、`BlueOak-1.0.0`），自动拦截 `MPL-2.0`、`GPL`/`AGPL`/`SSPL` 及 `Review == true` 未识别许可证（实测 `otter/v2` 在 `license-detector` 下识别为 `Apache-2.0`、`Review: false`）。
   - [`tests/arch`](../../../tests/arch/imports_test.go) 禁止 `extensions/domains/**` 导入 `container/list`、`container/ring` 或 `golang.org/x/sync/singleflight`（存量基线已清零）；校准 `database/sql/driver` 闭包扫描与 `system/*/internal`、`platform/*/internal` 内部适配域（移除 `toZipkin` 硬编码特判），并预登记 `redis`、`nats` 供应商边界确保未来多副本中间件只能落位 `integrations/*/internal`。

## Alternatives considered

- **用 `uber-go/fx`、`google/wire` 或重型 `pb33f/libopenapi` 替换装配与工具链**：否决。运行期反射 DI 已被本仓清退，现有微内核与 `extcatalog` 直接保障编译期缺依赖即报错、逆序安全排空与删叶净退；`extcatalog openapi` 仅需精准 YAML 1.2 AST 合并与本地 `$ref` 校验，`go.yaml.in/yaml/v3` 零额外子依赖即可完备覆盖，无需拉入十余个重型分析包。
- **将 `system/hotcache` 换为 `dgraph-io/ristretto/v2` 或 `hashicorp/golang-lru/v2`**：否决。`ristretto` 的 `Set` 走异步有损缓冲，写后即读不具备确定性且仍强耦合字节 `Cost` 估算；`golang-lru/v2` 采用 `MPL-2.0` 弱传染性许可证（已被新门禁拦截）且仍是缺乏抗扫描能力的经典 LRU。
- **把 `webpolicy/ingress` 限流表与 `history/watch` 写合并强行塞进 `hotcache`**：否决。常规缓存满容淘汰会让攻击者通过海量伪造源挤掉受限键从而重置限流配额；`history/watch` 是带事务旁路的持久落盘确认合并器而非内存缓存。
- **在单机内存手搓节点间 Gossip 缓存失效或分布式限流状态机**：否决。自研伪分布式内存协议极易引发脑裂与排障灾难；单机阶段由成熟进程内内核跑满，达到多副本量化阈值后直接在 `integrations/` 接入 Redis / NATS。

## Consequences

- **正向收益**：L1 热读缓存在突发 50 倍容量一次性冷键扫描下保持 `> 95%` 热点工作集留存率，单键并发命中延迟约 `218 ns/op`，6 个业务叶彻底摆脱手工估算内存字节负担；`videos/viewcount` 消除判重与落盘锁竞争，`webpolicy/ingress` 消除队首慢桶阻塞；OpenAPI 拼装与文档门禁具备完整标准语法鲁棒性。
- **持续约束与守卫**：
  - 任何业务叶尝试引入 `container/list`、`container/ring` 或 `singleflight` 均会被 `TestSourceBoundaries` 立即阻断；
  - 任何引入生产二进制的新第三方依赖若超出 10 项纯宽松 SPDX 白名单或缺少可识别根 `LICENSE`，均会被 `make release-audit` 自动拦截。

---

[← 阶段一 ADR：社区业务闭环与单机高并发底座](2026-12-06-phase1-closed-loop-and-hot-concurrency.md) · [文档中心](../../README.md)
