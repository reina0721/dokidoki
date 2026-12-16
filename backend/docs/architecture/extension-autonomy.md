# 单叶自治与具名扩展协议

[← 上一篇：微内核原语与生命周期](kernel-and-lifecycle.md) · [文档中心](../README.md) · [下一篇：数据存储、安全审计与外部集成 →](data-and-integrations.md)

后端面向多人长期并行演进的核心工程标尺只有两条：**① 两位工程师同时修改两个不同业务叶的路由、错误码、多语言词条或数据模型时，不需要触碰任何全局共享文件；② 物理删除任意业务叶目录并重新生成选集后，该叶的路由、错误码、译文与 OpenAPI 片段在产物中 100% 净退，零字节残留。**

---

## 一、Manifest Format 2 具名绑定协议

全仓所有生产扩展统一使用 `format: 2` 的 `extension.json`（协议结构见 [`contracts/spi/manifest.go`](../../contracts/spi/manifest.go) 与 [`bindings.go`](../../contracts/spi/bindings.go)）。代码生成工具 [`tools/extcatalog`](../../tools/extcatalog/main.go) 通过静态 AST 解析各叶声明与 Go 注册函数签名，生成编译期强类型绑定代码。

### 1. 端点映射规则（只给值一个明确的起点和终点）

| 声明角色 | `extension.json` 映射字段 | Go 注册函数对应位置 | 静态校验约束 |
|---|---|---|---|
| **消费单值能力**（`requires`） | `"to": "in.FieldName"`（单入参可写 `"to": "dep"`） | 输入结构体的导出字段（或唯一入参） | 输入结构体全部导出非嵌入字段必须 100% 被核销，禁止遗漏、重复或未实例化泛型。 |
| **提交集合贡献**（`contributes`） | `"to": "in.Routes"` | 输入结构体中的受限 Sink 字段 | 生成器按 `slot@major` 注入仅允许提交预声明 `items` 且绑定当前 `owner` 的短寿命视图。 |
| **接收集合贡献**（`accepts`） | `"to": "in.Collector"` + `"factory"` / `"method"` / `"identity"`（可选 `"ownedMethod"`） | 输入结构体中的接收器字段 | 收集器在绑定期按稳定顺序接收各叶贡献，封存后禁止二次提交。 |
| **提供单值能力**（`provides`） | `"from": "result.FieldName"`（单输出可写 `"from": "out"`） | 具名返回结构体的导出字段（最后一个返回值固定为 `error`） | 输出结构体的导出字段与 `provides` 一一对应，生成器对每条消费边做真实 Go 类型可赋值性验证。 |
| **生命周期与配置** | `"unitSink": "in.Units"`、`"settings": "in.Settings"` + `"load"` / `"loadMode"` | `spi.UnitSink` 字段与强类型配置入参 | 配置加载在完整图预检通过后、任何资源 `Init` 前执行；缺失或格式错误仅报告 `owner + key`，绝不回显机密原值。 |

### 2. 多输出与多输入真实样例

提供方示例（[`extensions/system/primitives/extension.json`](../../extensions/system/primitives/extension.json) 与 [`extension.go`](../../extensions/system/primitives/extension.go)）：

```json
{
  "id": "system.primitives.clock",
  "register": "BindClock",
  "provides": [
    { "name": "time.clock", "version": "1.0.0", "from": "result.Clock" },
    { "name": "time.wait", "version": "1.0.0", "from": "result.Wait" }
  ]
}
```

消费与贡献方示例（[`extensions/domains/site/secrets/extension.json`](../../extensions/domains/site/secrets/extension.json)）：通过单一具名输入结构体同时接收配置、路由贡献槽 `transport.http.routes@1`、会话守卫 `guard.http@1`、密钥读取器 `secrets.read@1` 与可选审计记录器 `audit.recorder@1`，注册函数只做薄装配委派并立即返回。

> **同型端口防错接纪律**：若同一单元需要接收两个底层方法集完全相同的接口（例如主库读与从库读），在适配边界使用不同具名结构体包装（而非仅定义方法集相同的接口别名），配合独立语义单测拦截“两个合法字段被作者显式写反”的逻辑错误。

---

## 二、标准单叶内部解剖结构

每个业务域叶在 `backend/extensions/domains/<group>/<leaf>/` 下自成一体：

```text
backend/extensions/domains/<group>/<leaf>/
├── extension.json          # 精简 manifest v2 声明（仅声明跨叶能力与真实发行切面单元）
├── extension.go            # 极薄装配入口（仅做构造委派与贡献提交，严禁在注册期执行 I/O）
├── openapi.yaml            # 本叶独有的 OpenAPI 3.1 路径、Schema 与错误码片段（HTTP 叶必备）
├── api/                    # 【按需建立】仅当确有其他扩展消费本叶能力时暴露的极窄语义契约
│                           #   100% 语言无关、传输无关，不暴露厂商数据库类型或 HTTP 类型
└── internal/               # 完全私有的自治实现（受 Go 编译器与 imports_test 双重保护）
    ├── <domain>/           #   纯领域用例、状态枚举与业务规则（零 net/http、零数据库驱动、零文案硬编码）
    ├── locales/            #   本叶专属多语言词条（embed.go + en.json + zh-Hans.json + ...，仅含 <leaf>.* 键）
    ├── http/ 或 httpapi/   #   HTTP 路由处理器、强类型请求/响应 DTO、状态枚举到本地化信封的投影
    └── store/              #   私有持久化仓储、索引准备与维护诊断（物理 _id 严禁漏出本包）
```

### `extension.json` 单元拆分克制三原则

**仅在满足以下三种客观条件之一时，才允许在一个扩展叶内拆分多个单元**：
1. **跨发行选集物理隔离**：例如 `ops` 选集只需装载索引诊断/修复/保留动作与离线应急能力，`asyncworker` 只需装载后台重任务与索引恢复工作器，不能将 HTTP 路由及其依赖拉入后台进程闭包；
2. **独立对外提供基础能力以消除环依赖**：例如 `accounts` 的轻量会话校验单元被平台守卫与十余个域消费，必须与自身依赖平台守卫的 HTTP 路由单元分开；
3. **明确的部署级可选特性开关**：如 [`site/probes`](../../extensions/domains/site/probes/extension.json) 中按需选配的主库写就绪要求单元。

凡仅在本叶内部由 `store` 传给同叶 `http`、无任何跨发行或跨叶独立消费者的内部胶水，一律合并收口，避免无意义的清单与 `profile.json` 膨胀。

---

## 三、隔离与可删性静态守卫

单叶自治不靠口头约定，而由 [`backend/tests/arch/`](../../tests/arch) 下的静态 AST 扫描与隔离冷构建门禁全链路闭环守护：

| 守卫维度 | 核心测试文件 | 强制拦截的违规行为 |
|---|---|---|
| **导入与模块边界** | [`imports_test.go`](../../tests/arch/imports_test.go) | 跨叶手写 `import`（含导入他叶 `api/`、别名/匿名导入）、`kernel`/`contracts` 越界依赖、包级可变注册表。 |
| **薄入口与上下文纯洁** | [`thin_entry_test.go`](../../tests/arch/thin_entry_test.go) | 在 `extension.go` 注册期打开网络/连接数据库/解 JSON/起协程；业务代码直调 `context.WithValue` / `ctx.Value` 或持有 `bind` 作用域。 |
| **反全局堆积** | [`anti_pileup_test.go`](../../tests/arch/anti_pileup_test.go) | 在 `contracts/`、`kernel/`、`extensions/internal/` 建立全局 `locales/`、全局业务错误码表、业务 DTO 或在 `system/` 硬编码具体业务叶名。 |
| **多语言完备与命名空间** | [`i18n_guard_test.go`](../../tests/arch/i18n_guard_test.go) | 缺译/多译（各语种键集与 `en.json` 不一致）、`{param}` 占位符不匹配、越权使用他叶错误码前缀、代码引用缺失键或孤儿词条。 |
| **语义流与零内部错误外泄** | [`semantic_guard_test.go`](../../tests/arch/semantic_guard_test.go)、[`semantic_flow_test.go`](../../tests/arch/semantic_flow_test.go) | 业务用例混入面向人的自然语言文案，或任意 `err.Error()` 技术错误经数据流流入公开 HTTP 响应结构。 |
| **四象限有向无环图** | [`quadrant_graph_test.go`](../../tests/arch/quadrant_graph_test.go)、[`named_production_test.go`](../../tests/arch/named_production_test.go) | 象限依赖倒挂（如 `system` 依赖 `domains`）、未采用具名 manifest v2、残留指向已删除单元的悬空 `afterIfSelected`。 |
| **最小闭包、物理删叶与测试卫生** | [`closure_test.go`](../../tests/arch/closure_test.go)、[`test_hygiene_test.go`](../../tests/arch/test_hygiene_test.go)、[`wholesale_removal_test.go`](../../tests/archcold/wholesale_removal_test.go) | 生成绑定过期、孤立测试支撑包与冷构建腐化；在隔离副本中物理删除整组叶目录后重生成并编译，校验可执行产物中 **0 依赖残留、0 路由残留、0 词条字节残留**。 |

---

[← 上一篇：微内核原语与生命周期](kernel-and-lifecycle.md) · [文档中心](../README.md) · [下一篇：数据存储、安全审计与外部集成 →](data-and-integrations.md)
