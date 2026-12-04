# 装配审计：正确的图也能接出错误的值

回到[专题总览](README.md)，或接着审阅[具名接线、黄金样例与迁移门禁](binding-design.md)。本页基线为工作树中的六份生产选集及其生成器。以下数字均为源码静态计数，不能推导请求吞吐、二进制体积或冷启动耗时。

## 一条依赖经过的五处

| 阶段 | 当前事实与证据 | 裁决及取舍 |
|---|---|---|
| 发现 | `Discover` 扫四象限约定深度，读每叶根非测试 Go 文件及 `api/`，排除内部、测试目录，按叶 ID、文件排序。严格 JSON 解码拒绝重复、错大小写、缺必填及未知字段。每个 profile 的输入含所有发现叶、公开签名和构建条件。[发现](../../../backend/tools/extcatalog/internal/scan/discover.go) · [解码](../../../backend/tools/extcatalog/internal/scan/json.go) | **保持现状**。全仓 owner/声明冲突即使未选择也应报错。避免运行或编译未选叶以完成发现。保留枚举顺序无关、符号归属和软链接边界。 |
| 规划 | `PlanFor` 按 region 选择活跃签名，分别调用空 selection 的 `Resolve` 与真实 selection 的 `Resolve`。两次都遍历 available 并验证全部清单。后一次才解析版本、profile.providers、多值接收者、环和拓扑。[签名和双重解析](../../../backend/tools/extcatalog/internal/validate/plan.go) · [解析器](../../../backend/extensions/assemble/plan.go) | **局部重构**。把声明全集校验和选择解析分成可复用的两个步骤，每个 region 建一次已验证目录；保留空 selection 时坏清单仍硬失败、缺所选项仍可生成诊断包的区别。 |
| 生成与选择 | `Generate` 对各构建谓词真值组合生成，按等价源码合并区域。生成包仅导入选用的叶与所需类型。输入摘要哈希整个 `scan.Inputs`，故改未选叶公开签名也会让 minimal 的头部漂移；当前 `check` 比对预期文件字节及诊断，不调用 Go compiler。[生成](../../../backend/tools/extcatalog/internal/emit/source.go) · [目标组合](../../../backend/tools/extcatalog/internal/scan/platform.go) · [命令入口](../../../backend/tools/extcatalog/main.go) | **局部重构**。全仓合法性仍逐次检查；产物指纹只覆盖真实生成输入，包含 generator schema、所选符号、候选冲突/选择结果、能改变条件输出的谓词及诊断。用改未选无关符号、改已选别名、改候选冲突的三向 fixture 证明安全。多自定义 tag 会使 `Regions` 枚举增长，先测 region 数和耗时再做剪枝。 |
| Build | 每次 Build 重新 Resolve 传入的可编辑 Catalog，再安装每实例闭包、检查注册器/签名、建 owner 读写视图、取得共享配置、按单元解析配置、最后注册。每个有集合的实例单独用 `sync.OnceValue` 建真实接收器。诊断包在配置和叶注册前终止。[Build 与 checkCatalog](../../../backend/extensions/assemble/start.go) · [测试中变更 selection](../../../backend/tests/compat/composition_test.go) | **保持现状**。工具处理源码的验证与 Build 处理调用方传入对象的验证有不同信任边界。移除后者会破坏手工 Catalog、外部应用、运行前修改选集与零 I/O 缺件诊断。不得共享可变闭包或集合。 |
| 注册、运行、退出 | `Require` 先按消费方和 name@major 找 provider，再以物理键 owner::name 读取有类型的 cell；`finish/Finish/Seal` 核对已提交的 item、已读和已发布槽并封存。运行期进入 host 计划，宿主监督任务并按资源实际取得次序逆向清理。bind 有 `reflect.TypeFor` 和 typed-nil 检查，工具也用 reflect 输出 Go 字面量；真实构造器通过生成的 Go 调用直接执行。[scope](../../../backend/extensions/assemble/bind.go) · [类型键](../../../backend/kernel/bind/key.go) · [封存](../../../backend/kernel/bind/seal.go) · [资源排空](../../../backend/kernel/host/drain.go) | **保持现状**。收益是无反射发现/调用、无请求期服务查询，仍能拒绝 nil、未使用声明和登记越权。删除这组运行断言省下的只是一次装配成本。 |

## 会静默换线的位置

下表记录原版 `142908c623abd573bf72ae14a5c212aea559058c`。用 `git show 142908c:backend/extensions/catalog/serverfull/catalog_gen.go` 可复核当时第 7171 行的视频长调用与第 5740 行的 feed 输入聚合。外部 v1 的生成逻辑现在集中在[旧格式绑定](../../../backend/tools/extcatalog/internal/emit/legacy.go)和[旧格式签名校验](../../../backend/tools/extcatalog/internal/validate/legacy.go)。

| 位置 | 绑定依据、实际影响与边界 | 裁决 |
|---|---|---|
| 普通入参 | AST 的 `refs` 对 `a,b Reader` 按名字个数复制相同 Type，丢掉参数名。`writer.call` 遍历 requires，用 `Params[len(args)]` 选消费方类型。当前视频管理直接接 17 个 requires。仅改清单顺序，互不兼容的类型一般编译失败；同型或方法集可赋值的接口可能编译通过。[扫描](../../../backend/tools/extcatalog/internal/scan/source.go) · [生成](../../../backend/tools/extcatalog/internal/emit/legacy.go) · [实际长调用](../../../backend/extensions/catalog/serverfull/catalog_gen.go) | **重新设计**。复杂入口改为按名字赋值的 Go 输入记录，简单单端口保留单参数。 |
| 输入聚合 | requires 超过一个时试取最后一个参数名对应的非泛型 struct；按导出字段数量、参数数量、首参是否恰为 UnitSink 调整 expected。扫描忽略嵌入、非导出、无法表达类型的字段。只按导出字段顺序同 requires 配对，再输出貌似安全的 `Ports{Groups: input4}`。实际 full 补入聚合的只有 feed.http 一处，8 个字段。[判断](../../../backend/tools/extcatalog/internal/validate/legacy.go) · [feed.Ports](../../../backend/extensions/domains/community/feed/extension.go) · [产物](../../../backend/extensions/catalog/serverfull/catalog_gen.go) | **重新设计**。记录形状由声明显式指定，支持的字段逐名校验，遇遗漏或无法表示的绑定指明字段。字段重排应完全透明。 |
| 生命周期和配置 | `sink := len(params)==expected+1` 会给多一个参数的函数自动传 `*assemble.Scope`。若首参碰巧可接收 Scope（如宽接口）仍能编译。cfg 由 load 是否存在决定，位于 sink 后、集合前。共享配置 Source、Load 的 context、Section 及最终 error 则属于固定 ABI。full 的 24 个加载器全部为 SectionLoader。[判断](../../../backend/tools/extcatalog/internal/validate/legacy.go) · [发射前缀](../../../backend/tools/extcatalog/internal/emit/legacy.go) · [配置断言](../../../backend/extensions/catalog/serverfull/catalog_test.go) | **重新设计**隐式 sink/cfg，**保持现状**固定 loader/source ABI（两个独立裁决）。仅显式生命周期目标可获得窄 UnitSink，加载器返回的设置只绑定具名配置输入。保留独立应用旧式单 context loader 的读取能力。 |
| 提交与接受集合 | 以 slot@major 找 factory、method、identity、ownedMethod 的映射本身按键。随后将 contributes **整组**按清单顺序拼进参数，再拼 accepts **整组**；factory 初筛只核对零入一出及方法名非空，receiver 的实际方法签名留到编译。full 无多 contributes 单元，system.http.accept 接 routes/layers，维护发行另有同入口接 inspections/repairs/reports。若外部应用日后两个收集器实现相同 Add 方法，仅位置变化即可串槽。[拼参](../../../backend/tools/extcatalog/internal/emit/legacy.go) · [HTTP](../../../backend/extensions/system/http/extension.json) · [维护](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/extension.go) | **重新设计**调用侧槽位映射。保留接收者命名、版本、真实 item ID、owner 注入和 AfterContributors。它们控制所有权、重复与启动顺序。 |
| 多返回值与签名 | 提供方 `provides[i]` 决定 `Register.Results[i]` 的 Slot 类型、`outputN` 发布键；消费方先按键找到提供者，再用其清单中的 index 回取返回类型。因而输入、输出、类型账本会一起跟着错误映射变化。全仓 16 个多能力提供单元；accounts.store 一次提供 6 项。简单交换 JSON 两项已能改变产物语义。实际 cfimages 的三个视图来自同一 signer 且有不同方法，缺证据证明站点已接错。[提供方类型](../../../backend/tools/extcatalog/internal/emit/source.go) · [消费者取类型、发布](../../../backend/tools/extcatalog/internal/emit/legacy.go) · [图片签名](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/extension.go) | **重新设计**。对多能力返回具名记录，签名表、发布、需求读取共用同一具名输出描述。Go 最后一个 error 保持固定。 |
| 缺省值与显式顺序 | 选不到 optional provider 且未强选时，生成消费方类型的零值；`fallback` 字符串要求显式填写，但工具不会执行 `local/silent/empty` 对应的策略。After、AfterIfSelected、AfterContributors、按 ID 的拓扑平局处理、资源逆序、HTTP 中间件层位以及声明 IDs 核销各有真实语义。[fallback 生成](../../../backend/tools/extcatalog/internal/emit/legacy.go) · [图](../../../backend/extensions/assemble/plan.go) · [提交核销](../../../backend/extensions/assemble/bind.go) | 缺省行为**增量补齐**消费点测试；显式顺序**保持现状**。校验实际零值和叶内 fallback 的效果。随机打乱接线声明的测试不应随机打乱协议规定的执行顺序。 |

现有 portable fixture 能让 Go 报缺方法，能验证空 optional、重复贡献 owner、孤儿、两次 Build 实例隔离。`-reverse` 反转目录枚举；手工 Catalog 测试还覆盖按 profile 选择两个提供者中的一个。这些均未把两个可互换的同型端口以不同业务值接入同一构造器，再分别重排声明、Go 字段及接收槽。[工具集成测试](../../../backend/tools/extcatalog/main_test.go) · [装配测试](../../../backend/extensions/assemble/plan_test.go)

## 体积账本

以下按 LF 的 UTF-8 字节和结尾换行计数，按 profile.json.selected 选取清单；“提交/接收”是槽声明条数，不是被提交 item 数。全发现 41 叶 117 单元，40 叶 94 单元属于完整 HTTP 发行。

| 选集 | 叶 / 单元 | requires / provides | 提交 / 接收 | 生成字节 / 行 |
|---|---:|---:|---:|---:|
| [serverfull](../../../backend/extensions/catalog/serverfull/catalog_gen.go) | 40 / 94 | 334 / 74 | 38 / 6 | 211,170 / 7,394 |
| [datamaintain](../../../backend/extensions/catalog/datamaintain/catalog_gen.go) | 15 / 22 | 3 / 2 | 19 / 4 | 24,549 / 798 |
| [videoindexworker](../../../backend/extensions/catalog/videoindexworker/catalog_gen.go) | 7 / 9 | 12 / 12 | 0 / 1 | 17,940 / 619 |
| [maildeliveryops](../../../backend/extensions/catalog/maildeliveryops/catalog_gen.go) | 4 / 5 | 4 / 5 | 0 / 1 | 9,170 / 307 |
| [videoindexops](../../../backend/extensions/catalog/videoindexops/catalog_gen.go) | 3 / 4 | 4 / 3 | 0 / 1 | 7,936 / 267 |
| [minimal](../../../backend/extensions/catalog/minimal/catalog_gen.go) | 0 / 0 | 0 / 0 | 0 / 0 | 644 / 23 |

总计 271,409 B。可从仓库根用 `Get-ChildItem backend/extensions/catalog/*/catalog_gen.go | Select-Object DirectoryName,Length` 复核字节数。serverfull 按下列连续、互斥的文本区间拆开。括号内的区间端点是行首符号。

| 区间 | 字节 | 收敛依据 |
|---|---:|---|
| 头、import 和 Catalog 起始（文件开头到 Profile 前） | 7,229 | 所选叶及类型必须能被 Go 编译；缩短哈希别名须仍能区分同名 api/package。 |
| Profile 字面量（Profile 到 Manifests 前） | 3,076 | 保留显式 selection、provider 选择及诊断缺项。 |
| 所选清单字面量（Manifests 到 NewBindings 前） | 94,492 | 占 44.7%；334 个 Need 的 span 全是 major 1、minor 0..0。97 个 optional 含 81 个 empty、15 个 local、1 个 silent。 |
| 绑定、配置、签名及 Catalog 返回（NewBindings 到第一个 Sink 类型前） | 103,543 | 占 49.0%；334 组 Require、错误返回、接口赋值共 59,962 B，74 组 Provide 错误返回另占 7,507 B。两组数均已含在本行。 |
| 六个 typed sink / view 加尾部空行 | 2,737 | 对接不同真实 Go 方法名与 owner 检查，优先级低。 |
| 产物尾部校验行 | 93 | 继续归属与篡改检查。 |

41 份 extension.json 合计 104,153 B（归一 LF），346 个 requires 全部显式重复同一种 range。full 的 selection 文件另占 3,039 B。只有唯一生产数据支持的重复形式优先做语法糖，显式版本、item 清单与 provider 选择仍可审阅。建议先把 Go 字面量生成改成等义的强类型小构造器。例如仅将 full 的 334 段 Need 字面量机械替成 `need10("name")` / `optional10("name","fallback")`，保留原缩进和 LF，片段从 43,707 B 到 12,870 B，差 30,837 B。此数未含 helper 定义、新具名字段或 gofmt 调整，是文本预算而非交付实测。

**局部重构**生成器。第一步用一个按错误短路的装配期读取器替代重复五行，采用 [具名设计](binding-design.md) 的 typed struct literal 保留编译赋值检查；第二步在工具侧将简写展开为同一完整 SPI，继续接受显式版本范围。每个现有受影响发行给出生成前后字节、变更一叶的 diff 行数及编译通过证据。建议试点预算为等价 94 单元/同一能力面的 full 不超过 169,000 B（比 211,170 B 缩减约 20%），不通过时单列最大的三段及替代方案。用 [BenchmarkFullComposition 和 BenchmarkProductComposition](../../../backend/tests/compat/composition_test.go) 比较固定机器、配置、Go 版本下的 ns/op、B/op、allocs/op；冷编译和 generate/check 独立计时。压缩文本不算性能验收。不得靠手改产物、把全集放进运行期 JSON、通用反射调用或跨发行共享包含所有叶的 Go 包来过预算。

**保持现状**的发布保护包括分 profile 文件锁、跨平台输出合并、每文件完整发布、多文件失败回补、拒绝移除非工具所有的 Go 文件，以及从当前实现导出独立应用 adapter 模板。代价主要在开发期，能支持物理删叶和独立消费。[发布与模板](../../../backend/tools/extcatalog/internal/emit/files.go) · [外部模板源](../../../backend/extensions/assemble/template.go) · [物理删叶](../../../backend/tests/arch/favorites_removal_test.go)
