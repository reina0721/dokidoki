# 接入与撤除演练：从 Hello 到带事务的用例

[总览](../README.md) · [贡献协议](contribution-protocol.md) · [生成与删包](../04-discovery-and-governance/discovery-and-build.md)

## 一条轻量入口的整个闭环

greeting 的四项 method/path 由现有清单逐项声明；RegisterHTTP 枚举两个路径及 GET/HEAD，绑定历史 operation owner hello 和私有 Hello handler。[实际清单](../../../backend/extensions/domains/site/greeting/extension.json) · [注册函数](../../../backend/extensions/domains/site/greeting/extension.go) · [请求处理与测试](../../../backend/extensions/domains/site/greeting/internal)

1. `extcatalog` 在四个物理分区发现该声明，验证路径、ID、导出符号和 slot 类型。`serverfull/profile.json` 的 `selected` 列表包含 `domains.greeting.http` 和能消费该槽的 HTTP 单元。本仓库 `minimal/profile.json` 的 selected 为空。未选择的声明只在构建端参与冲突检查。
2. 此单元以 `RegisterHTTP(out transport.Routes) error` 逐项调用受限的 AddRoute。生成器为 full 创建归属固定的 sink，调用该符号；`AddRoute` 验证方法、路径、handler、重复与 owner。编译器检查签名，普通 Go 测试能替换为只记录贡献的 sink。未选择槽宿主却选择依赖该槽的路由单元，报 orphan contribution；未选择 HTTP 单元的领域用例仍能装配。
3. `assemble` 收集纯描述后冻结；HTTP 私有适配器将四条声明绑定操作 owner、组成真实 router，执行实际方法去重检查。依赖的强制准备就绪才开放 listener。greeting 不打开 goroutine，不贡献索引，不注册空生命周期。
4. 从一个测试发行移除 greeting 并重新生成，二进制中没有其注册符号或 import。若仍以旧 full 选择启动，得到带 `domains.greeting.http` 与该发行名的预检错误。不会安静地变成一组 404。在磁盘拔掉未选扩展时，应能直接通过该发行的独立引导工具重生成，无需手改公共源码。

## 有状态能力的分解

账户注册提供一个反例检验点：把 accounts、profiles、invitations 各自做成只含单个 Start 的节点，若用 handler 依赖 handler，便会引入假的环。实际单元分工如下，完整依赖见[账号清单](../../../backend/extensions/domains/identity/accounts/extension.json)与[验证清单](../../../backend/extensions/domains/identity/verification/extension.json)。

| 单元 | 需要 | 产物、资源或贡献 |
|---|---|---|
| `system.database.pool` | 所选配置段、各域被动 setup 描述 | 绑定时交付受限连接引用和事务端口。Init 创建 client、登记关闭并 ping，再以候选连接执行各叶准备，成功后发布连接。独立存储消费者可只选池。完整发行选 readiness 及 require-primary，把同一个主库检查接到 HTTP。 |
| `domains.accounts.subject` | Mongo 读面 | 主体查询/会话证明，供 guard 和多个域复用。 |
| `domains.profiles.seed`、`domains.invitations.claim` | Mongo 的同 client 持久化端口 | 只接显式 tx，分别写初始化资料/设置、条件更新邀请码；不反向依赖注册用例。 |
| `domains.verification.proof` | 验证码 store、配置等该用例实际使用的端口 | 普通/绑定/设备 proof 的窄接口。邮件发送有独立单元，以便无发送场景不持 SMTP 实例。 |
| `domains.accounts.registration` | proof、claim、seed、账户 store 与事务执行器 | 注入注册编排；回复的生成、旧错误与消费 proof 的实际时点留在本域。 |
| `domains.accounts.http`、`system.http.accept` | 注册服务、Cookie 策略，及实际选中的入口贡献集合 | 接收请求、保留操作名与响应，关闭前完成已提交的外部或事务补偿。 |

以上每个真实能力都有公开语义和私有实现；Mongo 初始化不会回调一个尚需“已发布数据库”才能生成的 store，索引贡献为只接候选 DB 的无状态函数。各叶（含测试）均不能手写 import 其他叶或其 api。跨叶同步绑定原则是双方公开边界可编译、消费者接显式参数、实现包不可见。可拔除的 DTO 桥把本域的转换保留在本域：例如两端分别公开 `EncodeLocal(Value) WireValue`、`FromFields(...) LocalValue` 一类可独立编译的窄转换入口，生成文件只在选中双方时调用。WireValue 可采用稳定的基础字段元组或已共同同意的结构别名；若无法无损表达，合同要显式版本化，禁止生成器推断字段。这样任何常驻手写文件都不必 import 被删除的目录。

## 移植到第二个仓库

发布 kernel/contracts 的独立模块；发现器采用可独立编译的命令入口，发布工具可执行件或带版本的源码。发现工具发布可版本化的通用装配模板，外部项目据此生成/引入自己项目的 `extensions/assemble` 薄适配，把本地选集和 SPI 描述翻译为内核计划。标准拓扑、绑定槽和状态机各只有 kernel 中的一份实现，新项目的 go.mod 只需要通用 kernel/contracts 和它自己的实现依赖。生成器以消费方 module 路径、扩展根路径和 profile 作为输入，禁止硬编码本仓库 module 路径、集合或路由。若外部仓库只需要执行原语，可以直接依赖 kernel 构造 Plan；若采用完整生态，按同一 SPI 提交扩展，生成器只 import 其选择的本地叶与公共模块。当前仓库已用[独立内核命令](../../../backend/tests/arch/consumer_test.go)和[临时归档工程](../../../backend/tests/arch/archive_consumer_test.go)验证两条路径及依赖闭包。
