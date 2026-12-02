# 三种上下文与强类型绑定

[索引](../README.md) · [生命周期](kernel-primitives.md) · [跨域契约](../03-extension-ecosystem/contract-ownership.md)

| 生命周期 | 谁持有，何时失效 | 允许内容 | 明确的反例 |
|---|---|---|---|
| Binding scope | 生成装配器在一次装配内创建，每 owner 一对受限读写视图，构造完成封存 | 声明过的能力、输入配置快照、静态贡献、校验结果 | handler 持有 Resolver、构造器缓存整个作用域、按用户输入的字符串查服务 |
| Runtime host | 单个 app 的根生命周期至停止 | 资源账本、只读状态、故障通知、任务所有权和取消 | Runtime.DB、Runtime.Resolve、跨 app 的包级默认实例 |
| `context.Context` | 一次请求、任务或回调，作为参数第一项 | 取消、deadline、不可变操作标识、追踪 span、驱动要求的事务/session | 客户端、整份配置、权限服务、HTTP 响应器、注册表放入 Value |

### 绑定 API

以下是一个自包含的 Go 包**接口签名示例**。能力以域的稳定名字、主版本和 Go 类型匹配；类型参数在包级函数上。Writer/Reader 属于装配阶段，实际注册表实现在不导出的 storage 上。示例用函数类型表达两个私有存储操作，使声明和函数体都可直接由 Go 解析、类型检查。生产视图由宿主签发并控制字段访问。类型参数在下列自由函数上推断或显式给出；上下文派生须保留调用者的值与取消关系。[Go 类型与方法声明](https://go.dev/ref/spec#Method_declarations) · [标准库 context](https://pkg.go.dev/context#WithoutCancel)

```go
package bind

import "reflect"

type Key[T any] struct { name string; major uint16 }
func NewKey[T any](name string, major uint16) Key[T] {
    return Key[T]{name: name, major: major}
}

type slot struct { name string; major uint16; typ reflect.Type }
type cell[T any] struct { value T }
type Writer struct { put func(slot, any) error }
type Reader struct { get func(slot) (any, error) }

func Provide[T any](w Writer, k Key[T], value T) error {
    return w.put(slot{k.name, k.major, reflect.TypeFor[T]()}, cell[T]{value})
}
func Require[T any](r Reader, k Key[T]) (T, error) {
    var zero T
    v, err := r.get(slot{k.name, k.major, reflect.TypeFor[T]()})
    if err != nil { return zero, err }
    return v.(cell[T]).value, nil
}
```

`cell[T]` 解决接口值的静态类型被擦除问题。唯一写入口按 `reflect.TypeFor[T]()` 产生槽和对应的 cell，读取时对同一槽取值，因此内部断言有封闭不变量。生产实现对无效视图、零值 key、空名字与同名不同类型报错；限定键只在版本化公开 API 中定义，建议以返回键的函数避免可被重赋值的全局变量。提供接口值时还校验其底层 typed nil。声明中的名字、版本、签名与提供函数生成结果不一致时在启动前失败。多实现需在发行选择处指定，替换普通实现通过换选 profile 提供者完成。写入同一个槽永远报重复。集合贡献单列及排序。所有视图共享一个封存标志，即使复制了 Writer，封存后调用也报错；随后断开存储引用。启动热路径不含反射查找。

域内注入使用普通 Go：例如 `NewProfiles(store ProfileStore, sessions SessionVerifier, cookies CookieWriter)`；store 和 sessions 在构造期固定，测试用窄接口传 fake。需要延后到 Mongo 初始化的 repository 可存只读 DB 访问器字段；此对象只能取该池就绪的句柄，对象表和写权限都不可见。在 handler/service/repo 出现 `Require`、`*bind.Reader` 或 `Runtime` 字段均应触发守卫。业务主体的认证结果在 handler 到 use case 间当显式参数传递，不在内核定义 UID/UUID。

### 传播样例

1. HTTP 宿主以实例级运行根派生 `Server.BaseContext`。网络断开和 20 秒路由截止传播到 `req.Context()`。外层 access-log 只见路径与计时，绑定的入口在进入具体处理前调用 `operation.With(ctx, Info{Owner,Name})`，按值复制。已知匹配后的处理层可以记录声明的路由名，404 不创造假 owner。
2. 启用追踪的适配器从允许的入站头提取远端 span，建立 request span，调用 `r.WithContext(child)`。下游日志使用 `InfoContext` 和在构造期注入的 logger，出站 adapter 从当前 ctx 注入允许的追踪头。日志不带 token、URL query、请求体、完整 Mongo 命令。当前只有日志，追踪属于[预留协议](../03-extension-ecosystem/extension-points.md)。
3. 业务写入使用 `type Transactor interface { Within(context.Context, func(context.Context) error) error }`。Mongo adapter 由同一 client 创建 session，在驱动返回的事务 ctx 中执行整个闭包；所有 repository 参数传 **tx**。驱动 session 透传依靠标准 ctx，不把 session 类型抬入内核。嵌套调用同一事务时使用已传入的 tx，不在内部重新启动事务。不同 client 的 repo 遇到外部 session 报绑定错误；同一次事务不得并发使用 session。保留现有 `repo.WithTransaction` 的 snapshot read concern、primary read preference、majority write concern。
4. 例如旧 `repo.Feed.Change` 一次写入的多份关系数据，或更改角色时清理关联，传同一 tx；短期跨切片的持久化端口也接 tx。事务提交前不得向内存 bus 发布“已完成”。视频现有索引同步/补偿与邮件投递的失败影响 HTTP 回复，准确时点详见[视频一致性](../01-current-state/video-consistency.md)、[身份底账](../01-current-state/identity-files.md)。驱动可能重试事务闭包，严禁把现有已设计的幂等处理改成无保护的重复外部写入。
5. 请求取消后的显式补偿只在拥有该一致性流程的域里做：新建 `WithoutCancel` 派生、加 3 秒视频或 5 秒验证码撤销上限，不保留已完成的事务 session。若原 ctx 在事务内，保留其关联信息另起干净的上下文，不复用 session。临时任务不得直接用 `Background()` 抹掉请求关联；长期订阅任务从运行根开始，用关联 ID/trace link 衔接两个操作。
