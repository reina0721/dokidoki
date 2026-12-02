# 后端架构重构方案（待审阅）

## 一、目标目录树

```text
backend/
├── foundation/                         可独立引用的 Go 模块
│   ├── go.mod、go.sum
│   ├── host/                           资源生命周期、故障监督、逆序排空
│   └── operation/                      标准 context 上的不可变操作标识
├── extensions/                         整个应用唯一的扩展接入点
│   ├── assemble.go、catalog.go         通用装配入口及静态目录占位文件
│   ├── sdk/                            可独立引用的扩展协议模块
│   │   ├── go.mod、go.sum
│   │   ├── register.go                 声明构造器、能力、依赖和生命周期贡献
│   │   ├── http/                       路由、HTTP 中间件、就绪检查的贡献类型
│   │   └── cmd/extcatalog/             构建时发现扩展并生成静态绑定
│   ├── system/
│   │   ├── httpserver/                 chi、监听、TLS、请求跟踪和排空
│   │   ├── mongodb/                    驱动、连接池、事务和有序的数据库准备
│   │   ├── outboundhttp/               应用内共享的出站 HTTP 连接池
│   │   ├── patterncheck/               正则语法与重复量词检查
│   │   └── logging/                    结构化日志输出
│   ├── integrations/
│   │   ├── smtp/                       SMTP 与 STARTTLS 投递协议
│   │   ├── cfimages/                   Cloudflare Images 签发协议
│   │   └── cfstream/                   Cloudflare Stream 创建上传协议
│   ├── site/
│   │   ├── webpolicy/                  本站部署默认值、CORS、方法协商和 HTTP 策略
│   │   ├── greeting/                   两个问候入口及显式 HEAD
│   │   ├── probes/                     健康与就绪路径、响应和探测策略
│   │   └── stagingsecrets/             控制台机密用例、环境门槛与 AWS 适配器
│   ├── identity/
│   │   ├── accounts/                   账号凭据、登录注册、会话与 Cookie
│   │   ├── invitations/                邀请码、发放与占用条件
│   │   ├── verification/               二次验证、验证码、模板与九种语言资源
│   │   ├── profiles/                   资料、设置、引导与资料审核
│   │   ├── avatars/                    头像上传授权
│   │   └── rbac/                       路径许可、角色和角色分配
│   ├── community/
│   │   ├── blocking/                   屏蔽、隐藏和可见性
│   │   ├── relationships/              关注、取关、统计与两种关系列表
│   │   ├── feed/                       动态内容列表
│   │   └── feedgroups/                 动态分组、成员、封面与审核
│   ├── video/
│   │   ├── videos/                     视频实体、读取、投稿、审核、归档与上传入口
│   │   ├── searchindex/                视频搜索及该产品的 Elasticsearch 映射
│   │   ├── tags/                       视频标签
│   │   ├── votes/                      视频赞踩
│   │   ├── comments/                   视频评论及评论修订、评论赞踩
│   │   └── danmaku/                    弹幕
│   └── library/
│       ├── history/                    观看记录、浏览历史与进度合并
│       └── favorites/                  收藏夹
├── cmd/server/main.go                  进程信号与 extensions 装配入口
├── tools/、Taskfile.yml、Makefile、Dockerfile
├── go.mod、go.sum                      可执行程序的模块
├── .cache/                             生成目录、Go 工作区、构建及测试缓存
└── dist/                               发布产物
```

分类目录如 `video/` 只用来找扩展，该层没有 Go 包、初始化函数或同类扩展总表。每个叶扩展自带 `extension.json`、`go.mod`、`go.sum` 和注册入口。实现很小的 `greeting/` 可以只有 `register.go` 与协议测试。`identity/verification/` 可在自己的 `internal/` 下设 `totp/`、`email/`，用 `go:embed` 在邮件实现旁打包模板和九种语言资源。DTO、集合映射、私有配置、测试数据、迁移和本域文档都随所属目录交付。各叶子自行决定文件布局。

**采用两个可验证的边界。** 把 `foundation` 单独交给另一个 Go 项目，对方应能用自己的配置、进程入口和内存资源启动、报告故障并关闭。把一个业务目录从本站源码取走，正常构建应自动撤掉它的注册、路由、资源钩子、依赖绑定和测试夹具。其他目录中允许留下它们自己真正需要的能力契约，例如投票需要账号会话复核。移除提供者时，该契约仍准确解释哪些入口受影响。

## 二、当前边界具体漏在哪里

| 当前源码证据 | 迁移决定 |
|---|---|
| `app.Extensions` 同时选择业务、解释部署配置、构造 Mongo 和监听器。HTTP 钩子点名依赖 `mongo` 和 `mail-templates`。`inventory.go` 固定所有路由和十个准备项。删收藏夹还会在该清单报缺失。 [产品装配](../backend/internal/app/app.go) · [库存校验](../backend/internal/app/inventory.go) | 路由、准备项和依赖由叶扩展声明。监听器只等待本次装配中需要先完成的资源。全站旧清单退到迁移验收输入。 |
| `features/users.go` 同时绑定会话、资料、认证和路由，`handler/routes.go` 集中定义 20 个 owner。`model` 把账号、视频、RBAC 等数据放在一处。历史和收藏甚至共用资料类型。`handler/fixtures_test.go` 在测试里再装一次全站。 [用户装配](../backend/internal/features/users.go) · [路由所有者](../backend/internal/handler/routes.go) · [历史与收藏](../backend/internal/service/library.go) · [全站夹具](../backend/internal/handler/fixtures_test.go) | 按数据所有权、事务和用例拆到叶子。跨域只发布小能力。黑盒场景使用真实扩展装配，测试中也消除集中构造器。 |
| 当前 `platform` 也夹有产品决定。开发证书的 CN 为 `DokiDoki localhost`，Mongo 配置含环境键和默认读偏好，进程入口按 `3 × Mongo.Timeout + 15s` 计算启动预算。测试库读取 `DOKIDOKI_TEST_MONGODB_URI`。 [证书](../backend/internal/platform/httpserver/localhost.go) · [连接](../backend/internal/platform/mongostore/client.go) · [进程](../backend/cmd/server/main.go) · [测试库](../backend/internal/testutil/mongo.go) | 保留无业务语义的宿主和操作标识。证书生成、Mongo 驱动各归技术扩展，品牌、本站的默认读策略和部署预算由本站配置贡献。通用测试设施接收显式 URI，产品选择测试库的逻辑随相应验收夹具迁移。 |
| `config` 聚合 SMTP、验证码配额、云服务及站点设置。`i18n` 实际是验证邮件。`middleware` 同时处理通用访问日志、本站跨域规则、Cookie 和 RBAC。`model/validation.go` 的 uid 校验带账号范围。 [配置](../backend/internal/config/config.go) · [验证配置](../backend/internal/config/user.go) · [邮件资源](../backend/internal/i18n/email.go) · [身份](../backend/internal/middleware/auth.go) · [校验](../backend/internal/model/validation.go) | 按字段、行为和测试逐项归属。账号负责 Cookie 与 UID 范围，RBAC 负责拒绝路径，路由所有者负责 token 无效时的业务回包。配置进入消费它的叶子，根级示例配置可由各扩展的公开配置说明汇出。 |

`internal/app、config、features、handler、i18n、middleware、model、platform、repo、service、testutil` 全部纳入迁移。目录名没有豁免作用。随后新增的公共文件也按“无关项目能否直接使用”逐项审查。例如通用 JSON 限长解码可随 HTTP 协议复用，本站的 1 MiB 限额、容许空体的条件、失败 JSON 及中文消息归对应策略和路由。`repo/mongo.go` 中通用事务执行和索引比对归 Mongo 扩展，物理集合、字段、唯一性和业务聚合各归数据所有者。 [请求解码](../backend/internal/handler/json.go) · [Mongo 辅助代码](../backend/internal/repo/mongo.go)

## 三、扩展如何注册、提供能力和挂载入口

### 构建时发现，运行时注入

1. **登记所有权。** 一个叶目录的一份 `extension.json` 声明稳定 ID、模块路径和挂载单元。每个单元列出注册函数，以及提供、必需、可选的能力键、主版本和本包导出的 Go 端口名。通常一个扩展只有一个单元。账号基础能力、受保护的账号路由等有不同依赖时可分开登记。路由方法、路径和索引定义各自只在本域的 Go 声明出现一次。
2. **从实际目录产生静态导入。** 复用 Go 工作区、标准库目录遍历和 `go/format`。生成工具从文件系统读清单，校验模块路径、ID 与目标条件，排序后生成普通 Go import、注册调用和接口绑定。先发现再由编译器校验注册符号与参数类型，因而删除业务目录后可直接从冷缓存重建。无包级 `init` 自注册，进程启动无需扫描磁盘。 [Go 工作区](https://go.dev/doc/tutorial/workspaces) · [Go 命令与代码生成](https://pkg.go.dev/cmd/go#hdr-Generate_Go_files_by_processing_source)
3. **让正常工程入口自动完成发现。** 生成的 `go.work` 包含进程模块、foundation、SDK 及选定的叶模块。叶模块自行持有新增第三方依赖及校验和。生成的目录源码通过 `go -overlay` 替换预留的 `extensions/catalog.go`，工作区、overlay 和目录源码全部放在 `backend/.cache/`。按清单内容、生成器版本及目标平台/构建标签分目录，完整生成后原子发布。源码占位文件在脱离生成流程时明确报“目录未生成”，避免旧版或空目录启动。真正的空扩展集由生成器显式产生。 [Go 构建参数](https://pkg.go.dev/cmd/go#hdr-Compile_packages_and_dependencies)
4. **接入现有工具链。** Make、Task、PowerShell 的 run/test/vet/build/release，以及 Docker 构建阶段调用同一准备步骤，生成工具自身用标准库，在原有 `GOWORK=off` 环境引导。产品命令显式设置本次 `GOWORK`、overlay 和原有缓存路径。各模块分别纳入测试枚举，跨模块不能只在根运行一次 `./...`。工作区级校验和也保留在缓存中。生成器在构建机运行，发布构建按目标架构选目录。Docker 需复制新模块与扩展资源。裸 `go build` 和 `go test` 不隐式执行 `go generate`，直接使用 Go CLI 时须采用准备步骤给出的工作区和参数。当前 `GOWORK=off`、Windows 透传及 Docker 的 `COPY internal/` 都是迁移对象。 [项目构建任务](../backend/Taskfile.yml) · [Windows 入口](../backend/tools/go.ps1) · [当前环境](../backend/tools/go.env) · [Dockerfile](../backend/Dockerfile)
5. **提交构造和贡献。** 每个单元的注册函数只描述构造器、能力绑定、路由组、配置、就绪检查或资源钩子。SDK 把它们提交给同一 Fx 宿主。注册器给每项贡献附上所属单元，HTTP 扩展汇总已启用的端点。组装时检查重复 ID、缺能力、版本冲突、Fx 构造环和无效的钩子顺序。数据库准备后、监听前再检查实际挂载集合、方法路径冲突及 chi 判为等价的参数路径。宿主按资源、工作任务、对外入口启动，失败回滚已成功的钩子，停止时逆序排空。 [已有宿主](../backend/internal/platform/host/host.go) · [路由冲突校验](../backend/internal/platform/httpapi/router.go)

**装配和托管各有一个调用点。** `extensions.Open` 调用编入二进制的注册函数，把选定单元交给 SDK。SDK 负责 Fx 的 Provide、类型绑定、强贡献组和校验，建立唯一的 `fx.App`。foundation 的 host 只接收通用的资源钩子、生命周期执行器和预算，按阶段登记启动/停止动作，监督运行 ctx 并驱动 Start/Wait/Stop。实际执行与逆序回滚复用这一份 Fx Lifecycle。空应用也可只给 host 一个内存执行器。现有 `host.Compose` 中懂扩展描述和 Fx Module 的部分随 SDK 迁出，底座无需知道谁贡献了角色、路由或索引。

**以收藏夹为例。** `extensions/library/favorites/extension.json` 登记本域模块、注册单元及所需的账号能力。该包的 `Register` 提交收藏夹用例的构造器，通过 SDK 的 HTTP 贡献类型发布两条路由，同时向 Mongo 的准备组提交顺位 100 的索引工作。数据库准备的贡献是带 ID、顺位和 `Ensure(ctx, db)` 的类型化值，可用按句柄类型参数化的准备协议传递。具体 `*mongo.Database` 只出现在 Mongo 适配代码。重复安装会报告 owner，删掉目录后两种贡献一并消失。完整发布的外部兼容基线仍能发现此次删减。

### 两个独立业务包怎样交换类型

跨扩展的手写代码只引用自身、SDK/底座、标准库及选定的第三方协议库。**能力键标识语义与主版本，Go 编译器验证方法签名。** 提供者导出窄接口及其构造，消费者在本域声明自己需要的接口。生成文件是唯一同时导入双方的地方。例如账号提供 `accounts.session-lock@1`，投票声明 `SessionLock`。生成的绑定等价于下面的普通 Go 函数。例中类型均为目标设计。

```go
func voteSessionLock(p accounts.SessionLockPort) votes.SessionLock { return p }
```

这个绑定由 Fx 在装配时使用。投票的 Go 包没有账号包的 import；请求期间直接调用注入好的 `SessionLock`。对须等 Mongo 准备完毕的端口，生成层显式将提供方的延迟工厂包装成消费方的延迟工厂，底层实例按应用只构造一次，路由挂载时即完成解析。宿主无需认识“投票”或“会话”。 [Go 接口与类型同一性](https://go.dev/ref/spec#Type_identity) · [Fx 类型绑定](https://pkg.go.dev/go.uber.org/fx@v1.24.0#As)

跨域签名优先使用标准类型和有清楚语义的标量。两包各自定义的具名 DTO 即使字段相同，也不能直接互换。少量固定字段可使用双方对同一匿名结构的类型别名并做编译检查。复杂合作优先缩小为动作或查询，例如“按 UID 读取公开作者投影”“在当前事务复核会话”，由所有者翻译为本域模型。仅在 Mongo 适配器之间确有联合聚合需求时，允许用驱动公开类型传递有版本和投影约定的管道片段。签名一致仍须通过行为契约测试。同键多实现只选一个，显式集合贡献除外。跨主版本的兼容适配留在提供者目录，迁完消费者后随旧端口撤下。SDK 内不建全域 `Subject`、`Video`、`Result`、模型总库或字符串取服务的运行时容器。

### 加入、移除和故障处理

| 操作 | 构建和运行的预期结果 |
|---|---|
| 在新分类下加入一个无业务依赖的扩展 | 只新增该叶目录，公开能力或 HTTP 入口由目录生成器接入。分类名不进宿主的枚举。重复模块、路径或同键多提供者会在监听前指出双方。 |
| 删除 `library/favorites/` | 冷构建与复用旧缓存两种情形都移除 `POST /favorites/create`、`GET /favorites` 和收藏夹索引准备。观看记录、历史和账号继续工作。剩余源码没有对旧包的导入。数据库已有收藏和索引原样保留，重新安装时幂等检查。 |
| 删除一个有消费者的提供者 | 生成器按已安装目录和挂载单元计算可用能力。裁剪运行时撤下缺**必需**能力的单元，递推到其消费者，给出“哪个入口缺哪个版本”的清单。其余单元照常编译运行。例如移除 RBAC，可以保留基础会话能力，所有依赖路径授权的端点均不能挂载。要求完整站点的发布检查应直接失败。只有所有者声明并测试了回退行为的**可选**能力可以降级。 |
| 能力已注册、部署未配置或运行中发生故障 | “目录未安装”和“已安装但凭据缺失”分别验收。完整产品继续挂载发码、搜索、签发与 Secrets 的业务路由，沿用各自当前的配置缺失回包。Mongo、必需索引或模板准备失败则整次启动失败。请求中读取屏蔽或权限出错，按原路径拒绝或返回业务失败。 |
| 升级或替换端口 | 部署选择同一能力键的一个提供者，替换在启动前生效。依赖按最小挂载单元处理，真实环或接口签名不符均报错。优先拆出无反向依赖的原始读写能力，例如先提供账号会话，再挂需要 RBAC 的账号路由。测试可以只装替身提供者。 |

能力和入口的目录随构建冻结，安装/卸载通过重新构建和进程排空生效。启动诊断列出选定单元、提供者、依赖、挂载/撤下原因及钩子顺序。不得输出配置值、Cookie、token、邮件正文或 Secrets 内容。

## 四、架构上下文如何穿过真正的业务链路

| 阶段 | 生命周期和可传递数据 |
|---|---|
| 构造与启动 | 启动器一次取得环境来源，扩展只解析自己的键。Mongo 参数、验证码配额、SMTP 凭据、ES 索引名分别注入对应所有者。HTTP 得到监听配置及挂载贡献。宿主只知道通用启动期限、阶段、顺位和取消原因。本站预算由部署策略传入。Mongo 用自身预算连主节点，将待准备的 DB 传给各域的 `Ensure(ctx, db)`，当前组合的准备项全部成功后才向业务适配器发布句柄。 |
| 请求 | HTTP 监听器从独立的运行根派生 `BaseContext`。请求先走 access log → recovery → CORS → HEAD → 20 秒 timeout。匹配后把“扩展 ID、操作名”写入标准 `context.Context`，再进入路由专属保护和预检。handler 显式把已验证主体、输入及必要的复核凭据传给用例。ctx 里没有服务容器、全局配置、原始 token 或业务 DTO。 [操作标识](../backend/internal/platform/operation/context.go) · [当前保护顺序](../backend/internal/middleware/auth.go) |
| 跨域与事务 | 调用注入能力时使用原 ctx。一个事务有一个发起者，所有参与操作使用 Mongo 驱动交付的同一 `tx` 和所属连接池。需要锁定账号并在提交前恢复原像的操作，由账号扩展提供事务内能力。拆分不增加事务边界。公开读取、hint 个性化、有效会话、路径许可各自保留原有权限。 [事务实现](../backend/internal/repo/mongo.go) · [账号条件写](../backend/internal/repo/account_lock.go) |
| 外部副作用与停止 | 用例决定提交点和补偿。SMTP 在验证码预留提交后投递一次，失败在请求 ctx 上派生 `WithoutCancel` 和 5 秒预算，按本代验证码条件恢复。视频审核沿用可重试事务内的幂等索引写，失败在 3 秒内按主库现状对账。SIGTERM 先停接收，HTTP 最多 10 秒排空，强停后最多再等 6 秒让处理器完成补偿，再逆序关闭资源。 [邮件恢复](../backend/internal/service/user_factor_email.go) · [审核补偿](../backend/internal/service/video_management.go) · [排空](../backend/internal/platform/httpserver/server.go) |

**共享配置键也有唯一所有者。** `site/webpolicy` 在构造阶段解析 `SERVER_ENV` 和 `SERVER_ROOT_URL`，向 Cookie 策略、CORS、Secrets 等消费者分别提供所需的部署环境或域名。SMTP 发件地址兼容键由 SMTP 扩展解释，验证码配额由 verification 解释。Mongo 的准备预算只向装配层贡献时长，本站启动策略在调用 `Start` 前加上其他资源与监听余量，并提供总停止预算。无站点策略的应用使用自身传入的预算。这样多个扩展可以共享同一设置，底座也无需解析本站环境键。

**以关注为例。** `relationships` 拥有 `POST /feed/following`。它先通过 RBAC 检查发起者对实际路径的权限，再解码目标 UID、核验目标的路径权限并排除自己，随后校验发起者 token。在 Mongo 写事务内，账号扩展依 UUID/token 条件写 `user-auths` 并持有原像，关系扩展写 `followings` 并在同一事务按旧逻辑恢复账号锁。双方的接口保留“用户不存在”和“会话失效”的区分。即便另一实例同时轮换凭据，也不能用事务前的一次读取替代该复核。 [关注路由](../backend/internal/handler/feed.go) · [关系写入](../backend/internal/repo/feed.go) · [网页调用](../.references/web/components/Business/FollowButton.vue)

## 五、把现有业务整包迁回其所有者

以下归属以现行 Go 服务、107 项业务契约和三棵固定参考源码为依据。每一行都迁移对应处理器、用例、模型、持久化、私有配置、资源和测试。原文件混合多个业务时按函数或类型拆分。旧路由所有者数反映上轮装配粒度，目标目录以业务边界和数据一致性划分。 [接口与集合规格](distill-spec.md) · [当前路由所有权](../backend/internal/app/inventory.go) · [参考提交](../.references/AGENTS.md)

| 目标扩展 | 当前来源与迁入的责任 |
|---|---|
| `identity/accounts` · 8，`identity/invitations` · 4 | 从原 accounts 的 12 个入口中拆出邀请码发放、本人邀请码、可用性检查、按码查用户四项。accounts 拥有 `user-auths`、用户序列、凭据、会话及 Cookie 策略。invitations 拥有 `user-invitation-codes`、冷却和条件占用。注册由 accounts 发起，在同一 `tx` 内先取用户序号，再调用 invitations 条件占码、写入认证，最后由 profiles 初始化资料和设置后提交。缺邀请或资料初始化能力时撤下注册入口，不产生半个账号。 [注册事务](../backend/internal/repo/user_account.go) · [邀请码用例](../backend/internal/service/user_account_invites.go) |
| `identity/verification` · 9，`identity/profiles` · 14，`identity/avatars` · 1 | verification 收入 `user_factor*`、验证码限额、设备、备份码、模板与语言资源。启停验证方式时，通过 accounts 的条件更新能力在原事务或原单文档操作中改认证状态。登录所需证明与基础会话查询分开，移除 verification 时，依赖证明的操作不得退化为仅验密码。profiles 拥有 `user-infos`、`user-settings`、引导及资料审核，提供可在注册事务中执行的初始化和公开作者投影。avatars 独享签发路由、资源前缀及响应，删除它不影响登录和资料读取。 [验证器存储](../backend/internal/repo/user_factor.go) · [设备变更](../backend/internal/repo/user_factor_devices.go) · [资料](../backend/internal/repo/user_profile.go) · [头像](../backend/internal/handler/user_avatar.go) |
| `identity/rbac` · 9，`site/stagingsecrets` · 1 | 从 `repo/identity.go` 分离路径许可和 token 复核。RBAC 拥有角色、API 路径、许可查询和拒绝策略。角色分配需在同一事务锁角色并经账号能力更新认证记录中的 `roles`，成员资料通过 profiles 的受约束投影取得。Secrets 自带 AWS 客户端、配置、环境限制及 wire 错误。 [许可查询](../backend/internal/repo/identity.go) · [角色写入](../backend/internal/repo/rbac.go) · [Secrets](../backend/internal/service/secrets.go) |
| `community/blocking` · 11 | 收入 block 读写、正反向屏蔽、隐藏、文本规则、过滤管道、`blocklists/unblocklists`。用户和标签清单的左连接仍保留缺目标的行。现有标签查询与屏蔽写入共用正则分类，将语法和量词检查作为 `system/patterncheck` 的无状态能力。标签查询只用语法有效性，屏蔽写入同时使用安全性结果，本域各自决定长度与数量限制。所在文件 `repo/block_indexes.go` 的观看索引交给 history。 [可见性管道](../backend/internal/repo/block_filter.go) · [混合索引](../backend/internal/repo/block_indexes.go) · [规则分类](../backend/internal/service/block_pattern.go) |
| `community/relationships` · 5，`community/feed` · 1，`community/feedgroups` · 9 | 将 `feed*` 中的关注、取关、统计和关系列表连同 `followings/unfollowings` 归 relationships。`GET /feed/getFeedContent` 归 feed，消费关系或分组作者及视频和公开作者投影。分组、成员、封面签发、审核、`feed-groups` 归 feedgroups。保留旧隐私字段、分页顺序，以及部分分组操作落库成功仍返回 `success:false` 的契约。 [动态列表](../backend/internal/repo/feed.go) · [分组](../backend/internal/service/feed_groups.go) |
| `video/videos` · 12，`video/searchindex` | 六个视频读、四个管理、两个传输入口围绕同一视频生命周期组织。videos 拥有 `videos`、`removed-videos`、视频序列、详情响应、审核、归档、TUS 写回与视频封面命名。searchindex 持有 ES 索引发现、kvid 映射、读写端口及同一客户端。`cfimages`、`cfstream` 各自只实现上游协议。头像、视频、分组各自定义资源名和有效期，保留当前 660 秒规则。 [详情](../backend/internal/service/video_read.go) · [管理](../backend/internal/repo/video_management.go) · [搜索](../backend/internal/service/video_search.go) · [上传](../backend/internal/handler/video_transfer.go) |
| `video/tags` · 3，`video/votes` · 4 | tags 拥有标签文档、查询和供投稿使用的标签快照能力。votes 拥有视频正反票、同一事务内切换与计数读取。视频详情通过能力读票，投稿通过 tags 取得快照。标签快照及投票 DTO 不再归公用 model。 [标签仓储](../backend/internal/repo/video_tag.go) · [票据变更](../backend/internal/repo/video_vote.go) |
| `video/comments` · 8，`video/danmaku` · 2 | 分拆 `video_discussion*` 的评论和弹幕。`video_comment_vote.go` 随评论及修订号迁入 comments。两者各持自己的 wire DTO、校验和数据映射，通过能力取得视频与可见性。保留评论的会话校验与弹幕的 hint 读取差异。 [讨论用例](../backend/internal/service/video_discussion.go) · [评论票及事务](../backend/internal/repo/video_comment_vote.go) |
| `library/history` · 2，`library/favorites` · 2 | 按方法拆 `handler/library.go`、`service/library.go`、`repo/library.go`。从 `repo/video_read.go` 连同 `RecordWatch`、`RecordHistory`、进度合并及 `video-watch-records` 的已有索引迁入 history。favorites 独占收藏夹与明细映射、创建事务及自己的取号键。两者各用自己的投影和测试。 [视频读中的写入](../backend/internal/repo/video_read.go) · [历史和收藏仓储](../backend/internal/repo/library.go) |
| `site/greeting` · 2，`site/probes` · 2 个运维端点 | 从 `handler/server.go` 分离问候、其两条显式 HEAD 和探针。probes 保留响应体、Cache-Control、2 秒就绪预算，完整部署含 Mongo 主节点检查。`webpolicy` 接走 Allow/OPTIONS/405/501 和 CORS 规则，`system/httpserver` 只消费安装的路由、中间件和策略。 [现行入口](../backend/internal/handler/server.go) · [HTTP 策略](../backend/internal/middleware/http.go) |

**以现行十项准备工作核验新的分散登记。** 当前顺位依次为 RBAC 10、账号 20、验证器 30、屏蔽 40、视频管理 50、标签 60、视频票 70、观看 80、评论 90、收藏夹 100。旧 `EnsureUserAccountIndexes` 横跨四个集合。目标中 accounts 登记 `user-auths`（20），profiles 登记 `user-infos/user-settings`（21），invitations 登记 `user-invitation-codes`（22）。验证器仍在 30。验收比较展开后的集合、字段、先后及执行次数，允许原来的十个函数拆为十二项贡献。Mongo 扩展只消费有序贡献，有重复或歧义即拒绝。`sequence-values` 按序列键归业务所有。集合级辅助机制可复用。删除扩展只撤回今后启动时的准备操作，卸载没有删除集合、索引、序列或云资源的权限。参考服务有而当前 Go 服务没有现役调用的能力（如 R2 预签名）不生成空扩展。 [准备项清单](../backend/internal/app/inventory.go) · [Mongo 数据契约](distill-spec.md#mongodb-数据契约)

**测试和配置也随业务走。** 单域测试、凭据替身、本域旧 BSON 夹具、响应样例和 embed 资源放在叶目录。跨域黑盒场景归发起用例，例如关注测试属于 relationships，它通过能力要求启用账号与 RBAC，并从真实 HTTP 入口断言响应及数据终态。可裁剪构建按已启用单元选择场景，完整发布跑全部场景。通用测试工具只提供创建临时库、监听和断言等机制。根 `.env.example` 中的业务字段说明迁回各所有者，完整部署示例可汇出。实际运行继续接受当前环境变量和 `.env` 优先级。

## 六、用容易拆错的链路验证自治

| 链路 | 迁移后的责任与验收条件 |
|---|---|
| `GET /video` | videos 读取视频和公开作者投影，按会话判断可见性，条件满足才调用 history 记录当日观看和浏览历史，再读取关注与投票状态。保留匿名省略字段、写观看失败后仍可返回详情，以及隐式刷新历史保留现有 anchor、显式 `/history/merge` 按旧规则处理空 anchor 的差别。对完整清单断言数据库终态。仅在裁剪配置中可将经确认的非关键记录能力列为可选。可见性属于硬依赖。 [视频用例](../backend/internal/service/video_read.go) · [历史兼容测试](../backend/internal/repo/video_watch_test.go) |
| 动态与屏蔽列表的关联查询 | 公开作者投影由 profiles 的存储适配器提供，标签投影由 tags 提供，过滤片段由 blocking 提供。消费方决定片段在自己的 `$facet`、分页、`$unwind`、排序中的位置。动态列表现有总数可包含缺作者的文档，记录先分页再展开和页内排序。屏蔽列表的左连接保留缺目标的项。用缺作者、反向屏蔽、旧 `privary/privacy` 字段和跨页样例比对，保持一次聚合的查询形态。 [动态聚合](../backend/internal/repo/feed.go) · [屏蔽列表](../backend/internal/repo/block_read.go) |
| 注册、验证码与审核 | 注册的多文档事务保持原子性，验证码预留只产生一次外部投递。视频审核/删除在同视频写冲突点内使用幂等 ES 写入并处理提交失败。用临时副本集和协议替身验证并发、超时、恢复条件，尤其检查 SMTP 已接受 DATA 后断连不会重复发送，以及 ES 中最终可见的视频。 [并发码与投递](../backend/internal/service/user_factor_test.go) · [视频审核集成](../backend/internal/handler/video_management_test.go) |
| 网页与控制台 | 网页 SSR 的 `cookieBaker` 向账号引导接口提交 uid 和 hint，控制台登录判断 UUID，视频上传先向本站申请 TUS Location 再直传。保留五个 Cookie、原有优先级、跨域暴露头、204 空体、TUS 文本错误，以及控制台仅提交审核标记时的既有响应。对照固定版本的调用页面，覆盖客户端未封装的 24 条接口。 [SSR 调用](../.references/web/modules/theme/composables.ts) · [控制台登录](../.references/console/src/pages/index.vue) · [上传客户端](../.references/web/composables/api/Video/VideoController.ts) · [参考服务端路由](../.references/backend/src/route/router.ts) |

对 `profiles → blocking → profiles` 这类表面双向关系，先画到**能力**级。例如 profiles 可独立提供公开作者投影，blocking 的屏蔽清单消费投影，profiles 的公开主页再消费屏蔽判定。类似地，账号的注册用例依赖资料初始化，资料的受保护路由依赖基础会话，资料初始化本身只依赖存储。构造边因此有明确方向。若两个单元在拆到最小行为后仍需相互初始化，重新划定同一业务的一致性边界。业务协作不通过全局事件总线、任意 map 或进程级单例逃开依赖校验。

## 七、迁移注册顺序与回退

| 批次 | 变更单位 | 通过条件 |
|---|---|---|
| 0　固定当前实现 | 以本次审阅时的 Go 服务为旧版，冻结路由方法/路径、旧 owner、十项准备的顺序、五层中间件和真实客户端契约。为当前源码中所有生产及测试文件按符号登记目标所有者。规格与三棵参考源码只读。 | 从现有完整发布导出的独立契约能发现整域误删。基线为 107 个业务入口（GET 38、POST 51、DELETE 18），另有 2 个探针、2 条显式 HEAD。上轮 209 项通过是既有记录，新结构须重新实测。 |
| 1　先验证可移植、可增删 | 提取 foundation 与 SDK，打通各构建入口。先用无关的内存应用、临时新增的独立扩展及本站 greeting 验证发现、绑定和停止。此批只允许一个迁移桥登记尚未搬走的原入口。 | 不改宿主或清单源码即可新增、删除一个扩展。无关应用可独立编译启动。双架构、冷缓存、复用旧缓存均生成正确目录。 |
| 2　拆走配置、公共策略和资源 | 把 HTTP、Mongo、出站连接池、邮件协议、日志、站点策略和探针各归其主。逐个移动强组与配置键，先让新老消费者共用同一实例。 | 启动无重复连接池，索引失败不能监听，HTTP 运行故障可触发逆序关闭。匿名、CORS 预检、HEAD/405/501、停机排空与旧版对照。 |
| 3　整体迁移账号与授权 | 按账号、邀请、资料、验证、头像五个叶目录移交。先建立可复用同一事务的原始端口，再迁注册和验证方式变更，用基础会话能力接回仍在迁移的业务。随后迁 RBAC 与控制台机密。 | 事务内复核、邀请与账号原子提交、五个 Cookie、hint、二次验证、SMTP 和角色分配与旧版一致。移除 RBAC 的裁剪试验不能保留任何裸露的受保护路由。 |
| 4　按数据所有者移交内容业务 | 先提取账号投影、可见性、关系、视频和标签的基础读写能力，再依第五节逐个移交各域路由。拆分观看/收藏、投票、讨论、Feed 聚合及搜索协作。迁走一个用例时同时迁走其索引贡献、夹具和所需的上游测试。 | 每个旧方法/路径有且只有一个活跃所有者。逐域以两份隔离数据比对 JSON、数据库、外部调用次数与顺序。视频审核/删除及修复作为一个交付单位。 |
| 5　删除桥与横向目录 | 删除旧装配清单、技术角色总包、全域模型和测试版整站构造器。按源码符号、导入图、集合读写、env 键、embed 资源与测试依赖清账。 | `cmd/server` 只依赖公开装配入口。完整站点通过全量兼容验收。删收藏夹、删授权提供者、换验证码/搜索实现的试验各自通过。源码树只剩目标结构。 |

每批同时切换某个入口的旧注册与新注册。先验证路由所有权无重叠再开监听。差分使用隔离数据库和外部替身，避免双发邮件、重复投票或增加观看次数。回退使用上一份完整二进制及其扩展目录快照，沿用原集合、字段、Cookie、序列和 ES 索引。已提交的写入和已投递邮件按业务现状核对。

## 八、签收标准

- **底座迁出。** 在临时独立 Go 模块中只引入 foundation，运行一个与本站无关的内存工作任务并完成 Start/Wait/Stop。第二个用例再引入 SDK 并装入自己的扩展。两者都无须本站环境变量、参考仓、Mongo、chi 或 AWS。检查 `go list -deps`、模块依赖与测试引用，确认 foundation 的闭包只含标准库和 Fx 的依赖。
- **目录自治。** 自动检查所有叶子的生产及测试 import，拒绝手写跨叶引用、全局注册、业务类型倒流，以及从测试或脚本偷偷维护总表。缓存中的生成文件可从空目录完整重建。以一个带新第三方依赖的扩展做加/删试验，除了该叶目录，版本控制下的源文件、模块清单和校验和均不需手改。对已有其他扩展的版本兼容性由 Go 模块选择和全量测试验证。
- **装配可靠。** 验证缺失/重复/不兼容能力、重复路由、chi 等价路径、构造环、同顺位冲突、部分启动失败和逆序清理。打乱目录枚举顺序得到相同清单。两应用实例的连接、延迟构造和替身互不串用。验证完整发布严格校验与裁剪运行的差异，确保安全能力缺失时不开放入口。
- **完整站点兼容。** 用上一可执行版本及独立规格核验 107 + 2 + 2 个方法/路径、鉴权顺序、响应形状、运行时协商和探针。真实 Mongo 副本集执行全部集成项，要求零跳过。STARTTLS、搜索、签发和 Secrets 在协议边界分别验收。另核对代理环境下真实网页登录/SSR、控制台和上传流程。 [接口与数据契约](distill-spec.md)
- **交付与代价。** 沿用 Go 1.27.4、Fx v1.24.0、chi/v5 和现用驱动。自写部分限于目录发现、静态绑定输出和所有权校验，依赖解析、生命周期、HTTP 路由、事务重试继续交给对应库。基于相同夹具重新测构图、启动、内存、延迟与产物体积，构建并运行关闭 CGO 的 Linux AMD64/ARM64 产物，检查 SIGTERM 排空。 [当前依赖锁定](../backend/go.mod) · [工程缓存约定](../backend/tools/go.env)

本次交付是待确认的目标设计。目录树、接入协议、迁移步骤与验收用例均在确认后实施。

