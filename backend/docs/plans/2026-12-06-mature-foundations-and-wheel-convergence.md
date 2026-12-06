# Plan: 「外简内熟」自研轮子收敛与成熟开源内核换血计划（Batch W1–W4）

Status: proposed

[← 上一篇：独立实时长连接网关与多副本扩容蓝图](2026-12-06-realtime-gateway-and-scaling.md) · [社区演进总览](community-evolution-roadmap.md) · [文档中心](../README.md)

## Problem

当前后端仓库依靠自研微内核 `kernel`、编译期静态接线 `assemble`/`extcatalog` 与 `tests/arch` 架构门禁，已经稳稳立住了“多人改代码零冲突、物理删叶零残留”的架构护城河。但全量清查 `kernel/`、`contracts/`、`extensions/`、`tools/`、`tests/` 真实源码后，暴露出三类典型的**“过度手搓基础轮子”**病灶：

### 1. 同一套“锁 + 双向链表 + map 淘汰 / 手写通道合并”在多处重复造轮子，且带算法短板
- **经典链表 LRU 缺乏抗扫描污染能力，还逼着 6 个业务叶手算内存字节**：[`system/hotcache/internal/store/cache.go`](../../extensions/system/hotcache/internal/store/cache.go#L189-L221)（487 行）手搓了 32 分片 `sync.Mutex + container/list + map` 经典 LRU 与 `map[string]*flight` 通道合并。经典 LRU 没有访问频率保护，一旦后台巡检或爬虫顺序扫过一批冷门视频，就会把真正高频访问的热门条目挤出缓存；同时 [`contracts/infra/hotcache/cache.go`](../../contracts/infra/hotcache/cache.go#L17-L42) 强迫调用方每次返回 `Bytes` 估算值，导致 [`videos`](../../extensions/domains/video/videos/internal/store/videos.go#L102-L108)（`512 + ... + len(Parts)*128`）、[`blocking`](../../extensions/domains/community/blocking/internal/store/cache.go#L38-L44)（`256 + len*48 + len(Expressions)*256`）、[`rbac`](../../extensions/domains/identity/rbac/internal/store/path_permission.go#L59-L66)（`64 + len*48`）、[`profiles`](../../extensions/domains/identity/profiles/internal/store/sender.go#L55-L57)、[`accounts`](../../extensions/domains/identity/accounts/internal/store/sessions.go#L82-L98)、[`votes`](../../extensions/domains/video/votes/internal/store/votes.go#L166-L172) 全部在业务层拍脑袋写假字节算式。
- **业务叶与平台叶各自重复维护双向链表**：[`videos/internal/viewcount/buffer.go`](../../extensions/domains/video/videos/internal/viewcount/buffer.go#L40-L60)（241 行）为做 6 小时观看去重，又手搓了一套单锁 `container/list + map`，让高频判重与攒批落盘争抢同一把锁；[`webpolicy/internal/ingress/budget.go`](../../extensions/platform/webpolicy/internal/ingress/budget.go#L87-L112)（219 行）也手写了 `container/list + map` 回收空闲令牌桶，且队首只扫 8 个节点的写法一旦遇到慢恢复桶还会阻塞后方已回满空闲桶的回收。

### 2. 工具链存在靠“数空格缩进”硬切 YAML 与手写围栏计数的脆弱解析器
- **OpenAPI 拼装器靠数空格硬切文本**：[`tools/extcatalog/openapi.go`](../../tools/extcatalog/openapi.go#L144-L212) 中的 `parseOpenAPIPaths` 靠硬数 `indent == 0 / 2 / 4` 个前导空格和冒号后缀切分 YAML。只要合法 YAML 出现行尾注释（如 `paths: # routes`）、多行块字符串 `|`/`>` 内含冒号或空行、锚点引用 `&/*`、4 空格合法缩进，就会直接误切报错或静默丢内容；同时各叶无法声明本地 `components.schemas`，也无法静态拦截写错的 `$ref` 断链。
- **文档门禁局部残留手写扫描**：[`tools/doccheck/governance.mjs`](../../tools/doccheck/governance.mjs#L23-L59) 在隔壁 [`check.mjs`](../../tools/doccheck/check.mjs#L19-L20) 已经加载成熟 `markdown-it` 解析器的情况下，仍手写正则数反引号翻转 `inFence` 提取二级标题（遇到四反引号嵌套三反引号代码块即翻转错乱），并手写了仅支持极简缩进的 `parseSimpleFrontmatter`。

### 3. 架构守卫与发布许可证门禁存在“两头失衡”
- **局部过严误伤与内部适配特判**：[`neutral_ports_test.go`](../../tests/arch/neutral_ports_test.go#L35-L42) 将标准库 `"database/sql"` 列为 `vendorSDK`，导致 [`capability_layout_test.go`](../../tests/arch/capability_layout_test.go#L227-L276) 在检查传递依赖闭包时，连仅顺手实现了 `sql.Scanner`/`driver.Valuer` 纯接口的零 SQL 纯算法开源库（如 `google/uuid` 等）也会一刀切误杀；同时 `nativeAdapter` 未覆盖 `system/*/internal`，迫使第 268 行写死 `symbol == "toZipkin"` 特判。
- **许可证门禁有探测无拦截、业务叶缺防倒退约束**：[`tools/localrelease/licenses.go`](../../tools/localrelease/licenses.go#L159-L182) 虽调用 `go-license-detector` 生成 `licenses.json`，但未对传染性许可证（`GPL`/`AGPL`/`SSPL`）或无法识别许可证（`Review == true`）执行失败阻断；同时 `tests/arch` 尚未禁止 `extensions/domains/**` 直接导入 `container/list` 自造淘汰表。

## Proposal

确立 **「外简内熟」** 工程总则：**对外契约（`contracts/`）与跨叶窄端口（`api/`）100% 保持极简纯协议、零三方类型外泄；微内核与静态接线核心骨架坚定自研；扩展 `internal/` 与研发工具 `tools/` 内部涉及复杂淘汰算法、并发原语或标准语法解析时，果断封装经过大规模生产验证的纯 Go 成熟开源库，坚决消灭重复手搓链表与脆弱解析器。**

```mermaid
flowchart TB
    subgraph Keep["坚定保留自研 · 独门护城河与短小纯算法"]
        K["kernel/ (1,525L)<br/>拓扑图 · 槽封存 · 逆序优雅停机"]
        A["assemble/ + extcatalog 接线主干<br/>官方 go/ast 静态生成 · 删叶净退"]
        P["短小无状态纯算法<br/>UUIDv7 (32L) · DK1 短码 (84L) · 词典轻量替换"]
    end

    subgraph Swap["换装成熟工业轮子 · 严密封装在 internal/ 与 tools/"]
        H["system/hotcache/internal<br/>换装 otter/v2 (W-TinyLFU) + x/sync/singleflight<br/>砍掉 6 个业务叶手算字节公式"]
        O["tools/extcatalog/openapi.go<br/>换装 go.yaml.in/yaml/v3 AST<br/>支持 components 合并与 $ref 断链校验"]
        D["tools/doccheck/governance.mjs<br/>复用已装 markdown-it AST + 标准 YAML 解析"]
    end

    subgraph Converge["精准收敛 · 保核心语义、去重复链表"]
        V["videos/internal/viewcount<br/>拆掉手搓 list.List 去重表，复用有界 TTL 能力<br/>仅留 ~100L 异步差量攒批与 Quiesce 刷盘"]
        I["webpolicy/internal/ingress<br/>保住满表走 overflow 绝不驱逐受限键安全红线<br/>去掉 list.List，改为定长游标无阻塞空闲回收"]
        W["history/internal/watch (保留现态)<br/>同步多数派落盘确认 + 事务旁路 + 二次核实<br/>与缓存单飞语义完全不同，严禁硬塞进缓存"]
    end

    subgraph Guard["守卫与集群演进边界"]
        G["tests/arch + localrelease<br/>放行受控好库 · 禁业务叶手搓链表 · 自动拦传染性协议"]
        M["多副本扩容阶段 (integrations/)<br/>达量化门槛后直连 Redis / NATS<br/>严禁单机内存手搓伪分布式状态机"]
    end

    Keep --> Swap
    Swap --> Converge
    Converge --> Guard
```

### 一、全仓自研代码大起底总账与多人协作选型铁律

#### 1. 全仓自研与第三方封装盘点裁决总表

| 模块 / 路径（非测试源码行数） | 当前实现形态 | 处置裁决 | 核心依据（大白话讲透） |
|---|---|---|---|
| `kernel/{graph,bind,host,operation,bus}`（1,525L） | 纯标准库拓扑排序、槽封存、逆序 `Quiesce`/`Defer` 状态机 | **坚定保留自研** | 体量小、零外部依赖，直接保证“停机绝不在写库收尾前关连接池”与零反射接线，外部 DI 库无法替代。 |
| `extensions/assemble`（935L）+ `tools/{extcatalog,testgate,taskcoord,surfacecheck,workspace}`（除 `openapi.go` 外约 6,330L） | 基于官方 `go/ast`、`go/types`、`encoding/json` 静态分析与代码生成 | **坚定保留自研** | Go 标准库 `go/*` 本就是官方正统编译器前端；支撑多人并行防冲突与物理删叶净退。 |
| `contracts/infra/entropy/uuidv7.go`（32L） | 纯位运算编码 RFC 9562 UUIDv7 | **保留自研** | 仅 32 行无状态位拼接；避免引入 `google/uuid` 附带的 `database/sql/driver` 污染纯契约模块。 |
| `domains/video/videos/internal/shortcode`（84L） | 4 轮 Feistel 48 位双射置换 + Base58 `DK1` 短码 | **保留自研** | 业务专属双射编号协议，84 行无锁纯算术，对偶单测完备。 |
| `contracts/expression`（731L）+ `platform/patterncheck`（110L） | 标准库 `text/html template` 封装、嵌入词典 `{param}` 替换、`regexp2/syntax` 嵌套量词扫描 | **保留现状** | `Accept-Language` 协商已在 `platform/webpolicy` 采用官方 `x/text/language`；契约层保持零外部依赖。 |
| 已封装成熟库的 `system/*`、`platform/*`、`integrations/*`、`identity/{accounts,verification}` | `mongo-driver/v2`、`chi/v5`、`bbolt`、`gobreaker/v2`、`env/v11`、`prometheus`、`otel`、`validator/v10`、`rs/cors`、`x/time/rate`、`argon2`、`pquerna/otp`、`aws-sdk-go-v2`、`go-mail`、`resty/v2` | **保持典范封装** | 成熟库均严密关在各自 `internal/` 内，对外只暴露窄接口，符合“外简内熟”。 |
| `system/hotcache`（535L）+ `contracts/infra/hotcache`（85L）+ 6 个业务叶字节估算函数 | 手搓 32 分片 `Mutex + list.List` 经典 LRU + 手写通道单飞 + 业务拍脑袋算字节 | **换成熟库封装** | 内部换装 `otter/v2`（自适应 W-TinyLFU）+ `x/sync/singleflight`；对外免除手算字节负担，根治扫描污染。 |
| `domains/video/videos/internal/viewcount`（241L） | 手搓单锁 `list.List + map` 6h 去重表 + 异步差量攒批刷盘 | **统一收敛** | 拆掉手搓链表去重表，复用统一有界 TTL 去重能力；仅保留约 100 行异步差量攒批与 `Quiesce` 刷盘。 |
| `platform/webpolicy/internal/ingress/budget.go`（219L） | `x/time/rate` 令牌桶 + 手搓 `list.List` 键回收 + 满表走 `overflow` 兜底桶 | **精简收敛** | **严守“满表走溢出桶、绝不驱逐未回满受限键”防刷红线**；去掉 `list.List`，改为定长游标无阻塞空闲回收。 |
| `domains/library/history/internal/watch`（324L） | 16 分片同步多数派落盘确认合并 + 事务旁路 + 超时二次核实 | **独立保留** | 每次调用须等 MongoDB 持久落盘确认才返回，含事务旁路与未知状态二次查库确认，绝非内存缓存或异步缓冲。 |
| `integrations/videosearch/internal/index/discovery.go`（194L）与 `domains/site/probes/internal/readiness/state.go`（171L） | 单键探测合并（末位等待者退出才连带取消底层探测） | **保留现状** | 无链表与内存膨胀问题，具备 `singleflight` 不支持的“末位等待者取消透传”语义；禁止第 3 处复制。 |
| `tools/extcatalog/openapi.go`（212L） | 靠数 0/2/4 前导空格切分 YAML 文本 | **换成熟库封装** | 换装 YAML 官方组织维护的 `go.yaml.in/yaml/v3` `yaml.Node` AST，补齐 `components` 合并与 `$ref` 校验。 |
| `tools/doccheck/governance.mjs`（177L） | 手写反引号围栏计数提取 H2 + 手写极简 frontmatter 解析 | **换成熟库收敛** | 直接复用 `doccheck` 已加载的 `markdown-it` Token 流提取标题，用标准 YAML 库解析 frontmatter。 |
| 跨实例共享缓存 / 全局防刷限流 / 跨网关实时广播 | 当前单机内存独立运行 | **多副本换中间件** | 达扩容阈值后直接在 `integrations/` 接入 Redis / NATS，严禁在单机内存手搓伪分布式协议。 |

#### 2. 后续多人协作选型标尺（动工前必答三问）

1. **什么时候才允许自研？** 仅限三类：① 决定单叶自治与停机安全的微内核/静态接线骨架；② 100 行以内、无锁无状态、标准库直出的纯算术或固定编码（如 UUIDv7、DK1 短码）；③ 带有特殊持久落盘确认或反驱逐安全不变量、且通用开源库语义刚好相反的局部控制流（如 `history/watch`、`ingress` 溢出桶）。
2. **什么时候必须引成熟库包进 `internal/` 或 `tools/`？** 凡命中任一情况：① 需要抗扫描缓存淘汰（W-TinyLFU / S3-FIFO）、分层时间轮、熔断器、令牌桶等成熟算法；② 需要解析 YAML、OpenAPI、TOML、HTML/Markdown、复杂正则、BCP-47、密码学格式等标准语法；③ 仓内准备写第 2 套相似的锁表淘汰或并发合并样板时。
3. **第三方库准入五条硬门槛**：① `CGO_ENABLED=0` 跨平台纯 Go 编译；② 宽松开源许可证（`MIT`、`Apache-2.0`、`BSD-2/3-Clause`、`ISC`、`0BSD`），零传染性条款；③ 零 `init()` 全局副作用与失控常驻协程，支持宿主 `Quiesce` 停稳回收；④ 支持注入虚拟时钟保证单测零 `time.Sleep`、零偶发抖动；⑤ 严密封装在所属叶 `internal/` 或 `tools/` 内，公开接口零三方类型泄漏。

---

### 二、候选成熟开源库实证对比

#### 1. `system/hotcache` 进程内缓存内核候选对比

| 维度 | `maypok86/otter/v2` + `x/sync/singleflight`（★ 推荐） | `Yiling-J/theine-go` | `dgraph-io/ristretto/v2` | `hashicorp/golang-lru/v2` |
|---|---|---|---|---|
| **淘汰算法与抗扫描** | 自适应 **W-TinyLFU** + 分层时间轮，抗全表扫描污染极强 | W-TinyLFU + 分层时间轮 | TinyLFU + Sampled LFU | 经典链表 LRU / 2Q（无抗扫描能力） |
| **写入可见性与测试确定性** | **`Set` 同步立即可见**，单测无需 `Wait()` | `Set` 同步可见 | **`Set` 异步走有损缓冲**，刚写完立刻读可能未命中，易造测试偶发失败 | 同步可见 |
| **容量与免手算字节** | 原生支持纯条数 `MaximumSize`（免算字节）及可选 `MaximumWeight` | 支持条数或权重 | 强绑定 `MaxCost` + `NumCounters` 调参，仍需算 `Cost` | 仅固定条数、无按条目动态 TTL |
| **虚拟时钟与生命周期** | 原生 `Options.Clock` + `ExpiryCalculator` + 可控 `Options.Executor` + `OnAtomicDeletion` | 支持自定义时钟，但内部维护协程控制不如 `otter/v2` 干净 | 每实例常驻后台协程，自定义时钟支持弱 | 无精细动态条目 TTL |
| **CGO / 依赖体量 / 许可证** | 零 CGO、零额外三方依赖（Go 1.24+，本仓 `1.27.4`）、`Apache-2.0` + `BSD-3-Clause` | 零 CGO、极少依赖、`MIT` | 零 CGO、含 `xxhash` 等子依赖、`Apache-2.0` | 零 CGO、**`MPL-2.0`（弱传染性，淘汰）** |

#### 2. `tools/extcatalog/openapi.go` YAML / OpenAPI 解析候选对比

| 维度 | `go.yaml.in/yaml/v3` `yaml.Node` AST（★ 推荐） | `goccy/go-yaml` | `pb33f/libopenapi` | `getkin/kin-openapi` / `gopkg.in/yaml.v3` |
|---|---|---|---|---|
| **维护状态与许可证** | **YAML 官方组织积极维护**（原 `gopkg.in/yaml.v3` 官方继任），`MIT + Apache-2.0` | 社区活跃，`MIT` | 社区活跃，`MIT` | `gopkg.in/yaml.v3` 已归档停更；`kin-openapi` 偏重 OAS 3.0 |
| **OpenAPI 3.1 与语法兼容** | 100% 解析任意合法 YAML 1.2 AST，完美保留 OAS 3.1 全部结构并确定性写出 | 支持 YAML 1.2 AST | 原生支持完整 OAS 3.1 + JSON Schema 2020-12 语义模型 | OAS 3.1 历史兼容包袱较重 |
| **依赖体量与产物影响** | **零额外三方传递依赖**、零 CGO；仅 `tools/` 引用，**生产二进制 `cmd/*` 零字节增量** | 零 CGO、轻量 | 拉入十余个重型分析子包（适合独立重型 Linter） | 携带路由匹配等无关运行时包 |

---

### 三、分批可回滚实施设计（Batch W1–W4）

#### Batch W1：工具链解析器排雷（零运行时波及，最先独立合入）
1. **重写 `tools/extcatalog/openapi.go`**：
   - 引入 `go.yaml.in/yaml/v3`，删除手写 `parseOpenAPIPaths` 缩进扫描器；
   - 基于 `yaml.Node` AST 解析 `contracts/transport/openapi-base.yaml` 与各选中路由叶的 `openapi.yaml`：严格保持 `extension.json` 路由声明与 `paths` 操作 1:1 对齐校验；支持叶子可选声明 `components.{schemas,parameters,requestBodies,responses}` 并安全合并（同名异构直接报错指明冲突叶子与行号）；
   - 新增全树 `$ref` 目标存在性静态校验：遍历合并后 AST 中所有本地 `#/...` 引用，一旦指向不存在的组件立即报错阻断；最后按固定字典序与 `openAPIMethodOrder` 经 `yaml.Encoder`（2 空格缩进）输出字节级确定性文档。
2. **加固 `tools/doccheck`**：
   - 将 `check.mjs` 已解析的 `markdown-it` Token 流传入 `governance.mjs` 提取顶层 `##` 标题，删掉手写反引号计数 `extractH2Headings`；将 `parseSimpleFrontmatter` 替换为锁入 `tools/doccheck/package-lock.json` 的零依赖标准 `yaml` 解析器，彻底消除嵌套围栏与多行描述解析隐患。

#### Batch W2：校准 `tests/arch` 守卫与 `localrelease` 许可证白名单（守卫先行 + 负向对照）
1. **补齐 `tools/localrelease/licenses.go` 自动拦截白名单**：
   - 定义受控宽松 SPDX 白名单（`MIT`、`Apache-2.0`、`BSD-2-Clause`、`BSD-3-Clause`、`ISC`、`0BSD`、`Unlicense`、`CC0-1.0`）；凡编译进生产二进制的第三方模块出现未识别许可证（`Review == true`）或不在白名单内的传染性协议，`make release-audit` 立即返回非零错误阻断发布。
2. **消除 `tests/arch` 误伤并收紧业务叶防倒退红线**：
   - 在 `neutral_ports_test.go` 与 `capability_layout_test.go` 中：保留对直接导入 `database/sql` 及手写 SQL 语句的拦截，但不再因第三方纯工具库实现标准库 `database/sql/driver` 接口而在传递闭包扫描中误杀；将 `extensions/system/*/internal` 与 `extensions/platform/*/internal` 纳入内部适配实现域（移除 `toZipkin` 硬编码特判，同时严守公开包 `extension.go`、`api/`、`contracts/` 零三方类型与零供应商命名泄漏）；在 `vendorSDK` 与 `supplier` 中预登记 `redis`、`nats` 等多副本外部中间件前缀，确保未来只能落位在 `integrations/*/internal`；
   - 在 `imports_test.go` 新增业务叶防手搓守卫（在 `videos/viewcount` 未拆前先做负向对照验证，Batch W4 拆完后清零基线）：**禁止 `extensions/domains/**` 导入 `container/list`、`container/ring` 或 `golang.org/x/sync/singleflight`**，强制业务域复用统一底座。

#### Batch W3：`system/hotcache` 换装 `otter/v2 + singleflight` 内核与业务免算字节瘦身
1. **契约减负（`contracts/infra/hotcache`）**：
   - `Spec.MaxEntries` 保持必填（`> 0`），将 `Spec.MaxBytes` 与 `Entry.Bytes` 改为可选（`MaxBytes == 0` 时启用纯条数限容模式，`MaxBytes > 0` 时启用带权限容模式）；
   - 新增极简泛型函数 `GetOrLoad[T any](ctx, ns, key, func(context.Context) (T, error))` 与 `GetOrLoadWithTTL[T any](ctx, ns, key, func(context.Context) (T, time.Duration, error))`。
2. **内核换血（`extensions/system/hotcache/internal/store`）**：
   - 内部封装 `github.com/maypok86/otter/v2`（`MaximumSize` / `MaximumWeight`、`Options.Clock` 桥接 `clock.Source`、`ExpiryCalculator` 支持单条目独立 TTL、`Options.Executor` 纳入 `Factory` `WaitGroup` 管控、`OnAtomicDeletion` 统计驱逐指标）与 `golang.org/x/sync/singleflight`；
   - 保留三大宿主不变量：① 独立 `rootCtx + loadTimeout`（透传 `operation.Info`）保证首个请求取消不误杀同键后续等待者；② 原子世代号（`Delete(key)` / `Purge()` 递增世代）保证删除期间的在途旧回源绝不脏写回缓存并准确上报 `superseded`；③ `Factory.Close(ctx)` 在 `Quiesce` 与 `Defer` 阶段取消在途回源、等待全部协程停稳并清空缓存。
3. **清理 6 处业务叶假字节公式**：
   - 将 `videos`、`blocking`、`rbac`、`profiles`、`accounts`、`votes` 切换至 `GetOrLoad` / `GetOrLoadWithTTL`，彻底删除 `estimateVideoBytes`、`estimatePolicyBytes`、`cardByteSize` 等手算内存字节代码。

#### Batch W4：收敛 `videos/viewcount` 去重链表与精简 `webpolicy/ingress` 键表
1. **拆掉 `videos/internal/viewcount` 手搓链表**：
   - `domains.videos.views` 通过可选 `hotcache.Factory` 创建独立 `videos-view-dedup` 有界 TTL 命名空间（`MaxEntries: 200_000`，`DefaultTTL: DedupWindow`；若宿主未装配 `hotcache` 则使用内部轻量有界集兜底）完成观看判重；
   - `viewcount.Buffer` 删除 `container/list` 与 `seen` 表，收缩为专注异步差量累加（`pending map[string]int64`）、失败回退与 `Quiesce` 停机刷盘的百行组件，消除判重热路径与刷盘锁竞争。
2. **精简 `platform/webpolicy/internal/ingress/budget.go`**：
   - 完整保留 `x/time/rate` 双键配额退还、`Retry-After` 精确计算与“满表走 `peerOverflow`/`accountOverflow` 绝不驱逐未回满受限键”的安全不变量；
   - 去掉 `container/list` 包装，改为紧凑切片/环形扫描游标按步长回收“空闲超 `idleTTL` 且令牌已回满”的槽位，消除队首慢桶阻塞后方空闲槽回收的问题并降低指针分配。

---

### 四、收官转正与核销路径

全部四个批次合入并通过一次性 L3 终验后，在收官提交中原子执行：
1. **更新常驻架构与指南文档（只写终态事实）**：原位更新 [`architecture/overview.md`](../architecture/overview.md)、[`architecture/data-and-integrations.md`](../architecture/data-and-integrations.md)（L1 缓存 W-TinyLFU 与免手算字节契约）、[`guides/development-and-testing.md`](../guides/development-and-testing.md)（第三方成熟库准入五条硬门槛与业务叶禁手搓守卫）；
2. **沉淀正式 ADR**：新建 `backend/docs/changelog/adr/2026-12-06-mature-foundations-and-wheel-convergence.md`（`Status: implemented`），记录“外简内熟”选型标尺、候选库取舍与 `history/watch` / `webpolicy/ingress` 保留边界，并与[阶段一 ADR](../changelog/adr/2026-12-06-phase1-closed-loop-and-hot-concurrency.md) 双向互链；
3. **核销临时计划**：删除本文件 `backend/docs/plans/2026-12-06-mature-foundations-and-wheel-convergence.md`，同步清理 [`docs/README.md`](../README.md) 索引行并跑通 `make doccheck`。

## Write & Seam Scopes

- **Batch W1（工具链排雷 · 纯独立分支）**：
  - Write Scopes: `backend/tools/extcatalog/openapi.go`, `backend/tools/extcatalog/openapi_test.go`, `backend/tools/doccheck/{check.mjs,governance.mjs,governance.test.mjs,package.json,package-lock.json}`, `backend/go.mod`, `backend/go.sum`
  - Frozen Scopes: `backend/kernel`, `backend/contracts`, `backend/extensions`
  - Touched Seams: `none`
- **Batch W2（守卫校准与许可证门禁 · 纯测试与构建审计分支）**：
  - Write Scopes: `backend/tests/arch/{imports_test.go,neutral_ports_test.go,capability_layout_test.go}`, `backend/tools/localrelease/{licenses.go,main_test.go}`
  - Frozen Scopes: `backend/kernel`, `backend/contracts`, `backend/extensions`
  - Touched Seams: `none`
- **Batch W3（`hotcache` 换核与免算字节 · Seam-First 堆叠分支）**：
  - Write Scopes: `backend/contracts/infra/hotcache`, `backend/extensions/system/hotcache`, `backend/extensions/domains/{video/videos,video/votes,community/blocking,identity/rbac,identity/profiles,identity/accounts}/internal/store`, `backend/go.mod`, `backend/go.sum`
  - Frozen Scopes: `backend/kernel`, `backend/extensions/assemble`
  - Touched Seams: `hotcache.factory@1`（保持能力版本号兼容演进，零 HTTP / BSON / 环境变量变更）
- **Batch W4（`viewcount` 去链表与 `webpolicy/ingress` 精简 · 挂 `-depends batch-w3`）**：
  - Write Scopes: `backend/extensions/domains/video/videos/{views.go,extension.json,internal/viewcount}`, `backend/extensions/platform/webpolicy/internal/ingress`, `backend/extensions/catalog/*/catalog_gen.go`
  - Frozen Scopes: `backend/kernel`, `backend/contracts`
  - Touched Seams: `hotcache.factory@1`（`domains.videos.views` 新增 `optional: true` 消费边）

## Alternatives considered

- **把微内核 `kernel` 与静态装配 `extcatalog` 也换成 `uber-go/fx`、`google/wire` 或通用插件框架**：否决。`fx`/`dig` 依赖运行期反射图且曾是本仓已清退的历史包袱（见 [`imports_test.go`](../../tests/arch/imports_test.go#L81-L85)）；现有 1,525 行 `kernel` 与 `extcatalog` 静态生成直接保障了编译期缺依赖即报错、停机逆拓扑安全排空与物理删叶 100% 净退，换掉等于自毁核心护城河。
- **把 `system/hotcache` 换成 `dgraph-io/ristretto/v2` 或 `hashicorp/golang-lru/v2`**：否决。`ristretto` 的 `Set` 异步走有损队列，破坏同步写后即读确定性且仍强依赖调用方算 `Cost`；`golang-lru` 为 `MPL-2.0` 弱传染性许可证且仍是无抗扫描能力的链表 LRU。
- **一刀切把 `webpolicy/ingress` 限流表与 `history/watch` 写合并也塞进 `hotcache`**：否决。普通缓存满额驱逐旧键会让攻击者用海量伪造 IP 挤掉受限 IP 重置配额（`ingress` 必须满表走 `overflow` 兜底桶）；`history/watch` 要求每个请求阻塞等待 MongoDB 多数派持久确认并支持事务旁路，与内存缓存语义截然不同。
- **在单机阶段手搓节点间 Gossip 缓存失效或内存分布式限流**：否决。维护复杂度极高且必出脑裂隐患；单机靠进程内成熟库跑满，多副本达量化门槛后直接在 `integrations/` 接入 Redis / NATS。

## Verification

严格执行 L1 / L2 / L3 分层测试纪律，开发中间批次绝不空转全量测试：

1. **Batch W1（L1，约 10 秒）**：
   - 在 `backend/` 下运行 `go test -count=1 ./tools/extcatalog/...`（新增含块标量 `|`、行尾注释、锚点 `&/*`、4 空格缩进、叶级 `components` 合并与损坏 `$ref` 负向拦截单测）与 `go test -count=1 -run TestModernAPILeafLocalesAndOpenAPICoverage ./tests/arch`；
   - 运行 `make doccheck` 确认全部文档与嵌套围栏用例 `issues: 0`。
2. **Batch W2（L1，约 15 秒）**：
   - 先对故意注入的 `domains/` 导入 `container/list` 违规样本与非白名单许可证样本执行负向对照，亲眼确认测试变红报出精确位置；再跑通 `go run ./tools/testgate -tier=l1 -pkgs=./tests/arch` 与 `go test -count=1 ./tools/localrelease/...`。
3. **Batch W3 & Batch W4（L1 + L2，单批 30–90 秒）**：
   - 运行 `go test -count=1 -bench=. ./contracts/infra/hotcache/... ./extensions/system/hotcache/...`（验证虚拟时钟过期、`Delete/Purge` 防脏回填、首请求取消不杀跟随者、`Quiesce` 停机排空，以及新增“突发海量一次性冷键扫描下热点键留存率 > 95%”的 W-TinyLFU 抗扫描实证单测）；
   - 运行 `go test -count=1 ./extensions/domains/video/videos/... ./extensions/platform/webpolicy/...` 与 `go run ./tools/testgate -tier=auto`、`go run ./tools/surfacecheck check`（确认外部 HTTP 路由、环境变量与 BSON 表面锁零意外漂移）。
4. **收官一次性终验（L3，仅四批全部就绪后执行一次）**：
   - 在 `backend/` 下依次执行 `make verify`、`make race`（可写 MongoDB 副本集环境）、`make release-audit`（核验双架构零 CGO 产物与新许可证白名单门禁全绿）及 `make doccheck`。

## Risks

- **`otter/v2` 异步维护任务与宿主停机排空交错风险**：若使用默认不受控 `go fn()` 执行器，极端停机瞬间可能有维护协程晚于 `Close` 退出。缓解措施：通过 `Options.Executor` 统一接入 `Factory` 内部受控 `sync.WaitGroup`（停机封口后拒绝新任务并在 `Close(ctx)` 中显式等待归零），配合 `-race` 并发单测锁死。
- **纯条数限容（`MaxEntries`）下的极端大对象内存波动风险**：免除业务手算字节后，若某业务误将数 MB 原始附件塞进 `hotcache` 可能放大单条内存。缓解措施：现有 6 个消费叶缓存的均为字段长度受业务上限严格约束的结构体（会话、权限集、资料卡、赞踩计数、视频元数据、单账号屏蔽规则）；同时在 `Spec` 中保留可选 `MaxBytes` + `MaxEntryBytes` 带权模式供未来大字节块场景显式启用。
- **`extcatalog openapi` 切换标准 YAML 编码器后的缩进风格微调**：`yaml.Encoder` 对个别引号或长行的规范化输出可能与原先原样拼接文本存在空白差异，但语义 100% 等价且跨平台确定性一致；由于不改变 `openapi.yaml` 源文件哈希，`surface-lock.json` 完全不受影响。

---

[← 上一篇：独立实时长连接网关与多副本扩容蓝图](2026-12-06-realtime-gateway-and-scaling.md) · [文档中心](../README.md)
