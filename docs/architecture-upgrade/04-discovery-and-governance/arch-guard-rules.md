# 架构守卫与 CI 判定

生产发行的静态与动态门禁集中在 tests/arch。TestSourceBoundaries 遍历含测试和条件文件的 Go 源码，跳过 .cache、dist、.git、testdata；负例及实验目录另由专门测试检查。TestBindingAndRuntimeTypes 对当前构建目标的叶与 cmd/server 做类型及注册调用检查。下表列出约束与具体覆盖边界。[源码与退役检查](../../../backend/tests/arch/imports_test.go) · [注册调用图与违规样本](../../../backend/tests/arch/thin_entry_test.go) · [替身组合检查](../../../backend/tests/arch/composition_test.go)

## 源码与类型检查

| 红线 | 证据、检查范围与报错举例 |
|---|---|
| kernel 只导入标准库，contracts 只导入标准库及 kernel | 扫描两个独立模块全部源码、`_test.go`、外部测试包、条件编译文件及生成文件。用 Go 标准包元数据确认来源；按 Go import 路径核对允许闭包。kernel 的生命周期、状态与事件公共类型也禁止引入具体传输、驱动、认证 DTO 和站点字段。例如用标准 `net/http` 作为强制 Start 参数仍违反边界。 |
| 产品命令、装配器与叶子各有唯一职责 | `cmd/server` 只能进入发行装配入口或其形态包，不能自己打开数据库、安装某域路由或构造外部客户端。通用装配器只处理协议与构造计划。允许知晓多个域实际包的代码限于指定形态目录中由生成器复算验证的绑定文件。不能仅凭 `// Code generated` 字样放行任意代码。 |
| 叶子间不越过私有边界 | Go 编译器拒绝跨别的叶子 `internal/` 导入；架构测试再拒绝业务实现、测试夹具或根包直接 import 另一叶的实现。不同叶的源码（含测试）也不能直接 import 对方 `api`；由本域窄接口与选中形态的静态适配完成绑定。检查别名 import、点导入、匿名副作用 import，报告来源包、目标包及所属扩展。 |
| 运行期无法查询依赖 | 每个叶按装配入口、业务执行包、资源适配包及后台任务边界标明职责。handler、用例和 repo 不得持有或返回 `kernel/bind` 作用域、装配上下文、宿主资源集合，不能接收万能 `Resolve`/按键取服务的函数。用类型信息追踪别名、字段、函数参数/返回值和被调用符号，不能只搜方法名。后台任务可以接收自己的受限监督/上报端口；请求只用标准 ctx、窄能力和显式业务参数。 |
| context 不承载服务或凭据容器 | `executionViolation` 识别到叶或服务命令直接引用标准库 `context.WithValue` 或 `context.Context.Value` 就报错，含对函数的直接取值。现行操作标识使用 `kernel/operation`，事务沿驱动派生的 ctx 传递。新增追踪传播要按相同边界验证。第三方包装、接口动态派发与载荷的业务含义还需评审及专项用例。 |
| 登记、选择和配置不能绕行 | 禁止包级 `init` 挂路由或扩展、全局注册表、隐式构造业务客户端、在请求期重新读全局环境。按目标平台识别实际挂载或开资源的调用，校对它是否归声明所有者。TestFinalRetirement 检查已退役的横向目录与依赖。CI 的错误列出 owner、符号、文件位置和该阶段应使用的入口。 |
| 防止新的横向公共目录 | 新增跨域公共类型要标明所有者。对启用形态比对修改的集合、业务 env 键、嵌入资源和路由贡献的归属。不能靠给 `model` 或 `repository` 改名重新聚集多个业务。联合查询须使用提供者的公开投影；允许哪些聚合片段由领域契约及回归测试确定。 |

这些规则组合 AST、Go 工具链导出类型和编译闭包；类型调用检查具有明确的符号集，不能代替检查接口动态派发、字符串拼装或业务权限语义。TestSelectedResourceOwnership 检查 serverfull 选中的叶、字面配置键与集合名、embed 资源归属；动态读取和 Mongo 查询逻辑需要 owner 测试。高风险动作名、引用种类需在叶内静态声明，TestSourceBoundaries 检查实际使用，TestAuditDeclarationExamples 覆盖别名和正反例。[审计声明守卫](../../../backend/tests/arch/audit_declarations_test.go)[资源所有权](../../../backend/tests/arch/ownership_test.go) · [编译闭包](../../../backend/tests/arch/closure_test.go)

### 薄入口和内部深度如何验收

入口允许声明元信息、绑定现成构造器和提交贡献。在 `extension.go` 内监听、访问 Mongo、执行供应商 API、解析业务请求、当场启动 goroutine 或实现事务补偿，都应使评审或自动检查失败。把这些动作藏在注册时立即调用的辅助函数里仍违反规则。生命周期所有者的资源构造与启动必须可以分别替换、测试和回滚。

不按文件行数、包数设硬阈值。几十行的 greeting 可以保留简单实现文件；Mongo 的池管理、事务和准备工作，或视频审核的并发、索引写与对账，各有不同变化原因，应在本叶内分开。新抽象若只有转发、没有独立实现、约束或测试价值，应退回所属实现。静态规则能查出入口执行 I/O，能否减少认知成本以及模块是否过细仍由评审结合实际变更和测试判断。 [自写职责边界](../05-tech-stack/minimal-custom-scope.md)

## 编译闭包与二进制隔离

1. **按模块、形态和目标取证。** 各模块运行其 `go list -deps -test -json`，另外对每个形态的实际 main 或最小测试宿主取得不含测试依赖的闭包。CI 覆盖原生测试、linux/amd64 与 linux/arm64 的构建标签。源码扫描仍处理本机未参与构建的条件文件。根 `go test ./...` 不能代表两个嵌套模块已被测试。
2. **分别衡量包和模块。** `go list -m all` 检查模块图，`go list -deps` 检查某个包/命令的编译闭包；最终用 `go version -m <产物>` 检查可执行文件记录的模块并与对应形态比对。根模块允许有完整站点的驱动依赖，最小程序不得链接站点、HTTP 适配器、Mongo、AWS 或迁移桥。模块信息无法列出同一模块每个叶包，必须配合包闭包和实际移除试验。 [模块与发布边界](module-boundaries.md)
3. **临时独立消费者。** 在项目测试缓存内建立无关 Go 模块，`GOWORK=off` 显式引用单独的 kernel，在内存任务测试后另跑 contracts 消费场景。使用本地替换和真实发布版本时分别记录结果。只给该临时项目核验所需的目录，可暴露偷用产品测试夹具、.env 或根工作区的依赖。
4. **实际删包后冷构建。** 在隔离副本拿掉业务或 HTTP 叶目录，从独立工具重生成；用空缓存及含旧索引缓存分别构建 minimal 测试宿主。完整站点若仍明确需要该能力，预检必须点名缺失，任何监听或连接都不得发生。核对生成文件的 import、链接闭包、运行时安装清单和端点四组证据。 [注册与发行流程](discovery-and-build.md)

## CI 与行为门槛

| 门禁 | 当前执行的检查 |
|---|---|
| 发行与兼容 | TestCheckedInCatalogs 比较入库生成源，TestProductInventoryBeforeStartup 核对独立冻结的路由预期，setup 顺序另验。缺单元、孤儿贡献与路径权限提供者必须在业务 I/O 前暴露。[闭包与发行](../../../backend/tests/arch/closure_test.go) · [路由底账](../../../backend/tests/compat/route_inventory_test.go) · [权限提供者](../../../backend/tests/arch/permission_provider_test.go) |
| 卸除与替换 | TestIndependentKernelCommand、TestExternalArchiveConsumption 用独立模块运行；TestProductWithoutDomains、TestPlatformRemoveNativeHTTP、TestFavoritesPhysicalRemoval 实际改动隔离副本；TestPlatformSubstituteOutbound 验真实调用记录。原有去 HTTP 夹具使用内存适配器。另有[真实 Mongo 池无 HTTP 的独立发行](../foundation-review/evidence/04-readiness.md)与[只读维护命令](../foundation-review/evidence/16-data-governance.md)。[独立消费](../../../backend/tests/arch/archive_consumer_test.go) · [去域和传输](../../../backend/tests/arch/p2_platform_test.go) · [出站替换](../../../backend/tests/arch/p2_outbound_test.go) |
| 三模块及发布 | 工作区 check 比较 profile 生成结果；verify 先 vet，再用 testgate 和专用可写副本集验三个模块及零跳过。race 运行两个独立模块及产品 extensions/compat；release 生成五个命令的本机及 Linux 双架构实物。CI 从同一入口验证每件的构建信息、依赖与 SBOM，并检查文档链接和标题。[任务](../../../backend/Taskfile.yml) · [测试门禁](../../../backend/tools/testgate/main.go) · [CI](../../../.github/workflows/backend.yml) |

测试临时数据与本地证据放在 `backend/.cache/`，发布产物位于 `backend/dist/`。P0–P6 各时期用途见[历史验收](../06-migration-and-acceptance/review-and-gates.md)，新批次验证及回退见[共同门禁](../foundation-review/gates.md)。
