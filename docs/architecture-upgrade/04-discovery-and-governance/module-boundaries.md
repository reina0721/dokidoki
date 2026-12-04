# 三个 Go 模块的边界与本地工作区

内核提供任务与资源的生命周期管理，协议模块提供扩展声明和共享接口，服务模块按发行装配扩展。[任务宿主](../../../backend/kernel/host/app.go) · [扩展协议](../../../backend/contracts/spi/extension.go) · [服务入口](../../../backend/cmd/server/main.go)

| 目录及 Go 模块路径 | 公开责任 | 依赖边界 |
|---|---|---|
| [`backend/kernel/`](../../../backend/kernel/go.mod) · `github.com/reina0721/dokidoki/backend/kernel` | 可复用的状态机、资源启动/回收、DAG、事件和 `context.Context` 上的不可变执行标识 | 除内核自身外只使用 Go 标准库，守卫同时排除 net/http。 |
| [`backend/contracts/`](../../../backend/contracts/go.mod) · `github.com/reina0721/dokidoki/backend/contracts` | 扩展声明、版本化能力键、贡献协议及其通用操作。[`expression`](../../../backend/contracts/expression/expression.go) 定义资源和视图，并用 Go 标准库编译文本与 HTML | 此模块只依赖标准库和 `kernel` 的公开 API。可选传输协议位于独立子包。业务接口、事件载荷、模板文件与译文由各领域持有。 |
| [`backend/`](../../../backend/go.mod) · `github.com/reina0721/dokidoki/backend` | `cmd/`、`extensions/{system,platform,domains,integrations}`、`extensions/catalog/`、测试与仓库工具 | 按需使用 `contracts`、`kernel`、驱动和外部 SDK。每个可执行文件只链接该形态的依赖闭包。各扩展叶目录都属于服务模块。 |

移除扩展叶目录时，重新生成受影响的发行。如果移除的是某个外部模块的最后一个使用者，在服务模块中整理依赖。[发行生成流程](discovery-and-build.md)

## 在同一个仓库开发，按独立模块验收

1. 从 `backend/` 运行 `make prepare` 或 `.\tools\go.ps1 --task prepare` 生成 `.cache/go.work`。工作区通过相对路径加载三个本地模块，并把 `v0.0.0` 的内核和协议依赖解析到本地目录。构建入口会设置 `GOWORK`，模块、构建和测试缓存也放在 `.cache/`。[工作区工具](../../../backend/tools/workspace/main.go) · [Go 环境配置](../../../backend/tools/go.env)
2. 在 `backend/` 运行 `make vet` 和 `make test`，或运行 `.\tools\go.ps1 --task vet` 和 `.\tools\go.ps1 --task test`。任务先校验发行生成文件，再分别检查三个模块。[构建与验收](../../../README.md#构建与验收)
3. 架构测试使用 `GOWORK=off` 验证独立消费场景。测试在临时消费方的 `go.mod` 中声明所需模块，并通过本地 `replace` 解析模块依赖。[独立消费测试](../../../backend/tests/arch/consumer_test.go)

## 代码依赖如何守住自治

- **代码私有性。** 复杂扩展的存储、业务用例、私有配置、供应商实现放在本叶 `internal/` 下。叶的手写代码不能直接导入其他叶的根、api 或 internal，测试源码也受该规则约束。同一叶的实现包可以共享该叶的私有子包。协议所有者可在本叶 `api/` 定义输出类型，例如身份的业务 DTO。数据库准备沿用产品内的 `dbconn.Preparation`。标准库已有合适类型时可以直接提供，例如 telemetry 的 `*slog.Logger`。[候选连接与准备项](../../../backend/extensions/internal/dbconn/connection.go) · [日志提供者](../../../backend/extensions/system/telemetry/extension.go)
- **物理删除的编译检查。** 跨叶调用通过生成的发行绑定。消费者以本地窄接口表示需要的行为，形态生成层同时引用在场双方的公开端口并做 Go 静态适配。若两端 DTO 是不同包的具名类型，仅复制字段不会使签名相等。优先用小动作、标准类型或明确可互换的结构别名；必要的领域值转换由所属适配器显式编写并测试。面对依赖强、同时更改同一业务不变量的实现，应重新评估同域归属。 [Go 类型同一性](https://go.dev/ref/spec#Type_identity)
- **依赖图检查。** 对生产包、测试包和生成包分别核验。内核及协议的 import 按上表白名单，宿主入口不得直接引入业务实现。允许同时引用不同扩展公开契约的仅是经过验证的具体形态绑定层。检查也应覆盖嵌套模块、构建标签、测试夹具和 `internal/` 之外的脚本，防止出现在一个文件里维护全域路由、集合、类型或产品配置的旁路。 [导入边界测试](../../../backend/tests/arch/imports_test.go) · [编译闭包测试](../../../backend/tests/arch/closure_test.go) · [静态发现](discovery-and-build.md)
- **独立运行验证。** 外部临时 Go 模块只导入 kernel，运行一个内存任务，由故障和正常停止两条路径检查顺序及回收；另一个临时消费方添加 contracts 和自己的资源扩展。两者均无需本站 .env、业务扩展、HTTP、Mongo 或云凭据。用 `go list -deps` 与 `go list -m all` 分别检查链接依赖和模块闭包，再在测试工作树实际拿走全部业务目录、主传输并重复验证。设计阶段的模块图或源码字符串搜索不能代替这组试验。

