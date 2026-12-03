# 具名绑定的最小规格与验收

[专题总览](README.md) · [装配源码审计与体积账本](assembly.md)。以下是供审阅的格式草案和实验规格，仓库当前读写 v1。先迁移确有消费者的注册边界，业务对象沿用自己的窄 Go 接口。

## 只给值一个明确的起点和终点

**重新设计**注册 ABI。保留 `requires/provides/contributes/accepts` 的协议角色、版本与 item 身份；v2 只在原来的条目上补 Go 端点。requires、contributes、accepts 用 `to`，provides 用 `from`。目标为注册函数的具名参数或其导出字段，来源为具名返回值或其导出字段。一个根只有一段字段选择，不接受表达式、路径递归、数字下标或隐式命名约定。多个业务输入统一使用一份叶内输入记录，多个业务输出使用一份输出记录，禁止跨叶 import 对侧的记录。方法体、私有端口与仓储不感知该格式。

| 情况 | 叶作者写什么 | 工具检查什么 |
|---|---|---|
| 零输入、零输出 | 继续 `Register() error` | 无隐式注入。 |
| 单参数/单输出 | 如问候的 `to:"out"` 指向 `RegisterHTTP(out transport.Routes) error`；单能力返回 `from:"result"` 指向具名 Go 返回值 | 名字匹配、唯一、方向一致；最后的 error 是固定 ABI。实际零输出的问候无需 Inputs、Outputs 或翻译 renderer。[原入口](../../../backend/extensions/domains/site/greeting/extension.go) |
| 多输入 | 同一具名参数如 `in`，每个角色直接指定 `in.Field`；一字段一来源 | 当前目标的导出非嵌入实例字段须全部核销；重复、未知、匿名、私有、泛型未实例化或有字段却无法扫描均报告位置。叶自由在内部缩窄大结构。 |
| 多输出 | 同一具名输出记录如 `result.Clock` 和 `result.Wait` | 输出记录的全部导出字段与 provides 一一对应。由输出的真实 Go 类型建立签名表，再对每条消费边进行可赋值性检查。 |
| 生命周期与配置 | 声明 `unitSink:"in.Units"` 与 `settings:"in.Settings"`（单输入同理）。保留 load/source 具名入口；加载器只接固定 context 或 context + Section，必须显式声明选用的 loader 形状，例如 `loadMode:"section"` | sink 精确限定为 `spi.UnitSink` 或等同别名，只可 Add；cfg 的类型必须接受该 loader 的真实返回值。工具精准校验 source、loader、factory、method、identity、ownedMethod 的固定调用形状。旧的按 key 从注册期 Scope 读配置的外部调用者继续走 v1，新绑定通过声明 section 或 Settings 取得。 |
| 贡献与接收 | 在各自原 slot 条目加 `to:"in.Routes"`、`to:"in.Checks"` 等；单槽贡献仍可用单参数 | 已选 receiver、factory 实例、其普通或带 owner 的提交方法与 identity 均由 slot@major 和显式符号确定。每实例一份，提交方只得到带 owner 的短寿命视图。 |
| 选配与版本 | 保留 optional、fallback 及范围；建议 v2 可用 `"range":"1.0"` 表示唯一的 1.0 minor。范围 1.0..2 等仍用原有结构表达 | 展开后比较 major、含端点的 minor 和同名 provider 选择。无 provider 仅允许 optional 且未强选，给明确字段零值；绑定到 fixture 观察叶是否作出了声明的 fallback。禁止对未知字符串默认打开兼容。 |

格式检查可在生成前完成。按 region 建立“owner、role、协议键、Go 参数/字段名、类型、源位置”记录，对每个标识做键联接，按标识稳定排序后输出。每个 v2 注册函数最多一个业务输入和一个业务输出记录（标量同样可以），只有最终 error 占固定返回位。v2 缺少必需的具名绑定立即报错。v1 只在明确的 v1 读取分支使用现行约定。AST 需保留参数/结果名字与选择器，扫描时保留可定位的声明行列；struct tag、通用注解引擎、mapper 插件与运行期反射解析均不需要。

### 实际入口的黄金样例

问候叶只增加一个 `"to":"out"`。routes 的版本与四条真实路由 IDs 沿用原声明，生成端通过 `RegisterHTTP(routesView)` 把具名槽送进唯一参数。其消费者仍是已选 HTTP 路由接收器。[问候声明](../../../backend/extensions/domains/site/greeting/extension.json)

以已有真实消费者的 `system.primitives.clock` 为多输出样例。以下仅展示该单元的关键片段；源声明还有 format、owner、SPI。选集选取的仍是同一个时钟单元。

```json
{
  "id": "system.primitives.clock",
  "register": "BindClock",
  "provides": [
    {"name": "time.wait", "version": "1.0.0", "from": "result.Wait"},
    {"name": "time.clock", "version": "1.0.0", "from": "result.Clock"}
  ]
}
```

```go
type ClockOutputs struct {
    Clock clock.Source
    Wait  clock.Waiter
}

func BindClock() (result ClockOutputs, err error) {
    c := systemClock{}
    return ClockOutputs{Wait: c, Clock: c}, nil
}
```

生成器按 `time.wait@1 ← result.Wait` 和 `time.clock@1 ← result.Clock` 发布；签名表也从这两个 selector 取得类型。先调整真实 clock 实现以返回 record，之前承诺保留的旧 Go 函数可转调新实现并显式取字段，外部旧签名单列迁移期。对照现有时钟、等待消费者和多实例替代测试。[当前实现](../../../backend/extensions/system/primitives/extension.go) · [真实消费表](../../../backend/extensions/catalog/serverfull/catalog_test.go) · [替换夹具](../../../backend/tests/arch/primitives_replacement_test.go)

以 feed 为多输入样例，`transport.http.routes@1 → in.Routes`、`relationships.feed-authors@1 → in.Following`、`feedgroups.authors@1 → in.Groups`。现有其余六项 requires 同列。将原来的 `RegisterHTTP(out, ports)` 收成一个具名输入，以 `feed.Inputs{Groups: ..., Following: ..., Routes: ...}` 初始化；真实请求仍只调用已注入的 Store、Identity、Cookies、JSON。存储端口调整见[依赖边界](boundaries.md)，可与字段归位分开编译回退。[feed 用例装配](../../../backend/extensions/domains/community/feed/extension.go)

生成侧每单元可使用一个装配期局部错误变量组；以下为对照阅读的生成片段，类型名以导入别名简写，省略其余字段。顶层泛型 `read[T]` 通过现有 `assemble.Require[T]` 取值，把首个错误记入局部读取器；后续读取短路。先检查错误，再允许进入叶构造器。这样保留实际提供者类型到消费方字段的普通 Go 赋值检查，消除每项重复五行模板。不能用 `any.(T)`、吞错后构造或把读取器放入 handler 来压缩代码。

```go
inputs := feed.Inputs{
    Routes:    routeView,
    Groups:    read[groupsAPI.Authors](&reads, "feedgroups.authors", 1),
    Following: read[relationsAPI.FeedAuthors](&reads, "relationships.feed-authors", 1),
    // 其余访问按同样规则展开
}
if reads.err != nil {
    return reads.err
}
return feed.BindHTTP(inputs)
```

**局部重构**生成物。共用的小函数只处理读取错误或生成等价 SPI 值，把协议键、选择器和叶函数名直接留在调用现场。保留 `Catalog() assemble.Catalog`、独立 profile 的包闭包和 Go 格式化；将生成器私有的 `to/from` 解析信息保留在工具中，运行时声明只需选择、版本、preflight 和 owner 验收用到的字段。对手工构造 Catalog 和外部 template 的兼容性分别测试。紧凑语法仅是对相同 `spi.Span` 的构造，完整声明仍可经工具打印。总字节与冷启动开销按[体积账本](assembly.md)分别验收。

## 同型错接如何被发现

编译器可以证明字段存在、消费方窄接口可被提供方类型赋值、注册函数形状正确；两个完全相同的 io.Reader 本身没有业务身份。若作者同时把两条有效 mapping 的意图写反，裸 Go 类型仍会通过。普通 ABI 的防线是名称双射加独立可观察行为。对必须在 Go 编译时禁止角色互换的少数边，可在叶适配边界使用两个不同的具名 struct 包装同一窄接口（如 PrimaryReader、ReplicaReader）。装配输入保留其不同类型，参数互换应直接无法编译；仅创建具名 interface 而保持同一 method set 不能提供这种保证。主动把错误原始值包装成合法角色仍要用行为金样查出。角色类型不进入 kernel 或所有业务端口。

| 实验（均为待实施门禁） | 最小 fixture 操作 | 唯一可接受结果 |
|---|---|---|
| 同型输入 / 输出，正例 | 独立模块提供 First、Second 两个同型 Reader，分别读出字面量 A、B；消费者两个字段也接收同型 Reader。独立交换 requires、provides 列表、输入 struct 与输出 struct 字段的声明次序，令构造代码中的 keyed literal 再反序。对每个排列同时跑 check、Go 编译、实例启动。 | 一直读到 Primary=A、Replica=B。预期字面量在消费者断言中手写，不取自清单。相同语义的声明排序获得相同接线；非语义文件枚举反序仍 byte-for-byte 相同。 |
| 同型错接，反证与编译负例 | 先让 v1 对同型双端口只反序一次，编译后运行旧夹具确认 A/B 断言变红。v2 重复或遗漏 to/from、大小写或角色拼错，另用不同具名 struct 的 fixture 显式把 Replica 输出赋 Primary 字段。最后刻意将两条合法同型 mapping 同时对调。 | 名称不合法在扫描/校验时指出字段；具名角色交换 Go 编译失败；最后一种虽然可编译，独立 A/B 语义断言必须失败。不存在“编译成功即语义正确”的豁免。 |
| 同型贡献 / 接收，正反例 | 两个不同 slot 共享 `Add(string) error` 形状。两个 collector 都收同一合法 item ID，各自记下独立 owner/payload。分别逆序 contributes 和 accepts，再对调实际 view。 | 正例两边分别只收自己的消息。反例由分槽检查和实际内容断言变红；重复、未知 item、伪造 owner、无 receiver 和封存后再次提交各自失败。 |
| 函数签名与声明不符 | 未声明的 sink、配置字段或 loader；有输入未绑定、提供字段重复、缺接口方法、factory 或 identity 方法错误、同一参数混用标量和记录；可选依赖缺失与强选缺失各一次。 | 新格式不得用参数个数猜测或自动退回 v1。类型不合法的选择必须被 Go 拒编；未选 optional 只喂该字段零值，fallback 真实执行。缺必需项配置读取、Mongo 连接、监听计数全为零。 |
| 按目标选集、物理替换 | Linux/Windows 同名符号在 build tags 下有不同字段，交换目标运行；两实例同时 Build，替换时钟提供者，在临时副本物理删真实叶后重生成；外部工程只依赖 kernel/contracts 及当前 adapter 模板。 | 错误指出目标；同轮生成不互删其他变体。替换后业务调用取到替代者；缺选叶的 full 诊断、保留子集冷编译/冷运行、go list -deps/实物闭包分别符合预期。复用现有 [跨模块生成测试](../../../backend/tools/extcatalog/main_test.go)、[编译闭包](../../../backend/tests/arch/closure_test.go)、[独立应用](../../../backend/tests/arch/archive_consumer_test.go)。 |

## 拆批、退出与错误归因

1. **固定 v1 基线。** 在工具测试加入上述可编译的同型错接复现、字节基线及正确语义金样；归档现有六份输出与可重建的工具版本。验证现有旧输入、外部 v1 manifest 和 profile 的真实解析。此批仅使回归可见。[v1 fixtures](../../../backend/contracts/spi/testdata)
2. **先发读者。** 将 manifest format 和宿主协商的 SPI 版本分开，旧 format 1 读者继续严格拒绝 v2，profile 若无需新字段继续 format 1。新工具接受 v1/v2，内部归一化，仍产生原 v1 内容并保留原 API，先在外部模板 fixture 验证新旧 schema 标记的产物识别、checksum 和恢复。禁止对未知 v2 字段宽容解码。与旧工具并行时回退到成套的 v1 清单、模板、生成源码及工具；只降一个二进制不能重生成 v2。[严格 JSON](../../../backend/tools/extcatalog/internal/scan/json.go) · [已有读者基线](../../../backend/contracts/spi/manifest_test.go)
3. **一批完成真实提供者与消费者。** 从问候路由、时钟多输出和 feed 聚合开始，先手工按清单、注册函数、实际构造器与已冻结消费行为签收映射。v2 按叶升级；同叶其他注册单元须在同批具名，或明确继续用上一代完整清单，禁止给同一注册入口混用两套推断。生成所有受影响 profile、实际编译、用独立值验证绑定。逐叶迁移到全部生产 117 个当前声明（改动期间重新盘点），替换旧输出转接时确认已知 Go 调用者、独立模板、归档和实际生产 profile 均能编译。每批回退前一版本选集、叶和生成物。
4. **精简和清退。** 每个 region 共享已验证声明全集，生成紧凑 Need 与读取代码；先用原/新解析结果逐边核对 owner、minor、fallback、集合与拓扑，再核对分目标编译闭包。生产清单全部迁入 v2 后，守卫拒绝新 v1 生产声明、`inputN/outputN` 位置配对与按形参数量注入。外部 v1 若仍有支持承诺，将兼容读者放在独立分支并使用存量 fixture；有版本退役决定后再清理 reader 和仅为 v1 留下的 wrapper。[薄入口守卫](../../../backend/tests/arch/thin_entry_test.go) · [外部消费](../../../backend/tests/compat/testdata/archive)

三条链在同一用例上验。注册期只构造具名端口，并在单元结束封存所有视图；需要 I/O 的资源在 Init/Start 取得后立即向 `host.ResourceScope.Defer` 登记，模拟第二资源失败并断言第一份被逆序释放一次。持续任务经 `host.TaskScope.Go` 取得宿主 context，由 Quiesce 停领、Stop 等待。请求或有限任务的 context 由入口一路传进所注入端口，取消后下游可观察，handler 内不保留或查询装配期读取器。无资源的问候只注册 route；可用现成的[Mongo 池注册](../../../backend/extensions/system/mongo/extension.go)、[读就绪任务](../../../backend/extensions/domains/site/probes/extension.go)和[宿主监督](../../../backend/kernel/host/supervisor.go)校验有资源、有任务的闭环。

**增量补齐**诊断。错误至少携带 profile、目标与 tags、叶/单元、阶段、角色、能力或 slot@major、to/from 选择器、预期与实际 Go 类型或合法字段，以及可点击定位的 manifest/Go 文件行号。缺供给列候选 provider 和 minor；同型配错但仍合法时由测试显示“预期 A / 实得 B”与真实消费位置。示例为 `serverfull linux/arm64 | domains.feed.http | requires feedgroups.authors@1 → in.Group | no such field | available: Groups, Following …`。CLI 给出同目标的 generate/check 与编译命令，启动日志只报可证明为公开的 owner/字段/阶段。源码定位信息来自扫描器；配置值、请求数据、凭据、叶 panic 载荷均不得进入诊断。保留现有的脱敏和模板修复提示测试。[CLI 错误提示](../../../backend/tools/extcatalog/main.go) · [装配异常与配置隔离测试](../../../backend/extensions/assemble/plan_test.go)
