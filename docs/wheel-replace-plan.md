# DokiDoki 自研轮子清退清单

**历史选型与测量记录。** 以下版本判断、代码行数、路径及验收结果属于当时的 Go 实现。核对当前依赖、文件和新一轮变更范围时，请从[产品模块](../backend/go.mod)、[架构总览](architecture-upgrade/README.md)与[底座审阅](architecture-upgrade/foundation-review/README.md)进入。

[查看实施结果、构建产物与前后实测](#实施结果与验收)

选型核验于 2026-12-01。建议沿用 chi 和 MongoDB 官方驱动，优先替换 SMTP/MIME、重复的请求绑定与 BSON 解码、自写 TOTP 和随机标识生成。常规项目合计预计净删 **315–550 行生产 Go 代码**。屏蔽正则解析器若通过兼容性和体积验证，另计 30–48 行。

扫描范围为 `backend/` 下的 85 个生产 Go 文件（9,526 行）、38 个测试文件、构建入口、模块声明和嵌入资源。表内路径相对于 `backend/`，同一格内的短文件名沿用其所属目录。行数按现有重复实现扣除预计保留的适配代码估算，测试和构建脚本单列。0 行表示该项已复用库或承担明确业务规则。

契约基线覆盖 13 个模块、107 组方法与路径（GET 38、POST 51、DELETE 18）、两个独立健康探针和 30 个 MongoDB 集合。方法协商、Cookie、错误正文、JSON 与 BSON 字段均纳入逐批验收。版本按 Go 稳定发布、模块代理和上游源码核对。标准库项均以 Go 1.27.4 为准，未打标签的模块列出完整伪版本。候选库在本项目中的编译、体积和性能留到实施时验证。[接口与数据契约](distill-spec.md) · [Go 稳定发布](https://go.dev/dl/?mode=json) · [模块版本查询规则](https://go.dev/ref/mod#version-queries)

## 底座、配置与数据访问

| 现有文件路径与功能 | 替换选型与核验版本 | 预计净删行数 | 改动风险与验收条件 |
|---|---|---:|---|
| `go.mod`、`Dockerfile:1`、`cmd/server/main.go`。模块最低版本是 `go 1.25.0`，本机与构建镜像已用 `1.27.4`。 | 统一到 **Go 1.27.4**。模块声明、构建镜像和本地工具链对齐。HTTP 服务继续用 `net/http.Server`，关闭流程用 `signal.NotifyContext` 和 `Server.Shutdown`。[Go 稳定版](https://go.dev/dl/?mode=json) | 0 | 仅提高源码编译所需 Go 版本。保留 direct/proxy TLS、各项超时、优雅关闭和两个探针。 |
| `internal/handler/server.go:22–70` 与各域 `register*`。chi 已分发全部路由，自写部分是方法协商与 `Allow`。 | 沿用 `github.com/go-chi/chi/v5 v5.5.0`，已是最新。复用 `GetHead`、`Timeout`、`Walk` 或 `Match`，只保留固定方法顺序和状态映射。[chi 路由树](https://github.com/go-chi/chi/blob/v5.5.0/tree.go) | 0–6 | 107 组方法与路径、GET 对应 HEAD、普通 OPTIONS 和跨域预检分开核对。已知路径的方法不匹配为 405，特定未实现方法为 501，未知路径为 404。保留 `Allow` 和正文。 |
| `internal/middleware/http.go:15–42`。自算访问耗时和状态码，手写 recover。`cmd/server/main.go` 已用结构化日志。 | 访问度量用 `github.com/felixge/httpsnoop v1.1.0` 的 `CaptureMetrics`，输出用 `log/slog`。恢复用 `github.com/unrolled/recovery v0.0.0-20201216141505-359eb4ae5e4b`，其默认错误处理调用 `http.Error`。通过 `SetPanicHandler` 保留现有日志策略。[度量实现](https://github.com/felixge/httpsnoop/blob/v1.1.0/capture_metrics.go) · [恢复实现](https://github.com/unrolled/recovery/blob/359eb4ae5e4b/recovery.go) | 8–16 | 外层日志看得到 500。未显式写头时记录 200。记录 method、path、status、duration，避免把 query、Cookie、正文或 panic 值引入日志。关闭库默认的栈输出。500 的 `text/plain` 正文及换行逐字验收。 `Options.Out=io.Discard` 可关掉库的输出，库仍会在 panic 时生成栈。自定义 handler 须同时写回 `Internal Server Error\n`。 |
| `internal/middleware/http.go:44–99`。自写 Origin 解析、跨域头与预检分支。 | `github.com/rs/cors v1.11.1` 接管 CORS 头与预检，`AllowOriginRequestFunc` 调用部署域名策略，`OriginAllowed` 供薄适配层处理拒绝。[选项与预检实现](https://github.com/rs/cors/blob/v1.11.1/cors.go) | 12–24 | 白名单优先，同源或根域、HTTPS、开发回环和凭据规则逐项保留。库默认的拒绝预检状态和允许方法回显不同，补齐已有的 403 文本、204、完整方法列表、请求头回显与 `Vary`。RBAC 提前拒绝和 TUS 的 `Location` 单测。 |
| `internal/config/config.go:39–167`、`internal/config/user.go:22–77`、`internal/service/user_factor_proof.go` 的构造默认值。`.env` 已有解析器，重复部分是环境变量映射、转型和校验。 | 保留 `github.com/joho/godotenv v1.5.1` 的 `Read`。`github.com/caarlos0/env/v11 v11.4.2` 用 `ParseAsWithOptions`、结构体标签和 `Options.Environment` 绑定配置。用 `maps.Copy` 合并文件与进程值。统一验证码默认值。[env](https://github.com/caarlos0/env/blob/v11.4.2/env.go) · [godotenv](https://github.com/joho/godotenv/tree/v1.5.1) | 30–55 | 显式空进程变量仍覆盖 `.env`，各键随后按本键规则取默认。保留数字 0 的业务回退、秒与毫秒、SMTP 发件地址后缀与冲突处理、Mongo URI 与分项优先级、TLS 三项成组、端口与索引名校验。错误避免包含密钥。 |
| `internal/repo/mongo.go:20–47`。连接、Ping、关闭与超时，`cmd/server/main.go` 负责生命周期。 | 继续直接用 `go.mongodb.org/mongo-driver/v2 v2.10.1`，已是最新。连接池和 Context 超时已由 `mongo.Connect`、`options.Client`、`Ping`、`Disconnect` 实现。[官方驱动](https://pkg.go.dev/go.mongodb.org/mongo-driver/v2@v2.10.1/mongo) | 0 | 保留单客户端、池上限、主节点就绪检查、普通读取偏好及鉴权走主节点。保持原 URI、认证库和双向 TLS。 |
| `internal/repo/user_profile.go:59–91`、`video_read.go:21–36`、`video_discussion.go:58–73`、`block_read.go`。多处重复将 raw BSON 解码为 map、读游标、关游标和累加整列表。 | 用同版驱动 `options.BSONOptions{DefaultDocumentM:true}`、`SingleResult.Decode` 和 `Cursor.All`。只替换原本就完整返回的列表。优先在对应集合或读路径生效，全客户端启用须先检查其余 map 解码调用。[BSONOptions](https://pkg.go.dev/go.mongodb.org/mongo-driver/v2@v2.10.1/mongo/options#BSONOptions) · [Cursor.All](https://pkg.go.dev/go.mongodb.org/mongo-driver/v2@v2.10.1/mongo#Cursor.All) | 34–48 | 嵌套文档须输出 JSON 对象，顺序敏感的管道继续用 `bson.D`。保留空数组与 null、ObjectID、数值类型、simple collation。大批量轮换和逐行关系读取继续流式处理，测试自行创建的 client 也须覆盖。 |
| `internal/repo/mongo.go:49–113`、`block_indexes.go` 及各 `Ensure*Indexes`。重复枚举索引、比较键与构造创建参数。 | 同版 driver 的 `IndexView.List`、`IndexModel`、`CreateOne/CreateMany` 接管枚举与创建。集中复用比较逻辑，每个集合继续声明业务所需的索引。[IndexView](https://pkg.go.dev/go.mongodb.org/mongo-driver/v2@v2.10.1/mongo#IndexView) | 15–30 | 接受同定义的自定义索引名。`ListSpecifications` 的简化结果缺少比较所需的部分选项，唯一索引仍从 `List` 读 `partialFilterExpression`、`sparse` 和 collation。不得自动删除、重建冲突索引或修正存量 `watchDate` 拼写。 |
| `internal/repo/mongo.go:117`、`video_management.go` 的 `ManageVideoIndex`。两处建立 session、设置同一事务选项并结束 session。 | 共用 driver `UseSession` / `Session.WithTransaction`，保留一处 Snapshot、Primary、Majority 策略。区分纯 Mongo 回调与会发起外部写入的回调。[事务 API](https://pkg.go.dev/go.mongodb.org/mongo-driver/v2@v2.10.1/mongo#Session.WithTransaction) | 5–10 | 事务回调会重试，所有读写使用事务 Context。视频索引写入须幂等，保留提交失败后的补偿、归档字段和跨系统崩溃窗口。 |
| `internal/middleware/auth.go`、`auth_cookies.go`、`internal/middleware/feed_groups.go`、`internal/middleware/tus.go`、`internal/repo/identity.go`。通用拦截链、Cookie 取值/写头以及各路由的权限策略。 | `chi/v5 v5.5.0` 的 `With`、`Group` 与中间件链承载共用步骤。Cookie 用 `net/http.Request.Cookie`、`http.Cookie`、`http.SetCookie`。写头本已使用标准库，收敛重复读取和写入表。保留同一份 Mongo 身份判定和失败映射。[Cookie](https://pkg.go.dev/net/http#Request.Cookie) · [chi](https://pkg.go.dev/github.com/go-chi/chi/v5@v5.5.0) | 10–24 | 同名 Cookie 取请求头中的第一个值。保留 `uid`、`uuid`、`token`、`email`、`user-data-bootstrap-hint`、365 天、Secure/HttpOnly、Domain、Lax/Strict、注册 hint 字面量 `undefined`、清除 uid 时的两种 SameSite。37 条 RBAC 路由合计 38 次路径检查。`/feed/following` 校验发起者与目标。角色权限与请求路径精确匹配，保留大小写。按路由保留“权限 → 输入 → 会话”的顺序、SSR 回退、403/500 文本与 200 业务失败。 |
| `internal/repo/user_factor.go`、`internal/service/user_factor_{proof,email,devices}.go`。验证码尝试、冷却及单次消费。 | 保留同版 Mongo 驱动的原子更新和事务。路由栈中没有全站请求限流器。 | 0 | 邮件与 TOTP 的期限、自然日、按账号或邮箱计数及一次性验证跨进程生效。新增全局 429 或内存令牌桶都会改变对外行为。 |

## 能力件与业务接入

| 现有文件路径与功能 | 替换选型与核验版本 | 预计净删行数 | 改动风险与验收条件 |
|---|---|---:|---|
| `internal/handler/user_json.go`、`rbac.go:44–89`、`user_{account,avatar,factor,profile}.go`、`video_{management,discussion,read,tag,vote}.go`、`feed_groups.go`。多个响应 writer、重复解码和 preflight 传参。 | 统一用 `encoding/json` 的 `Decoder` / `Encoder`、`net/http.MaxBytesReader` 和 `http.Error`。同一阶段的 body 只读一次。需要按动作选字段时使用 `json.RawMessage`。只保留传输错误与各域业务回复之间的薄适配。[JSON](https://pkg.go.dev/encoding/json) · [MaxBytesReader](https://pkg.go.dev/net/http#MaxBytesReader) | 40–75 | 保留 1 MiB 上限、空 body、尾随第二个 JSON 值、未知键、类型错误分流。错误可能是 400、413 或 HTTP 200 的中文 JSON。204、纯文本、`Content-Type`、各路由不同的 `Cache-Control`、空数组、缺失与 false 分别核对。 |
| `internal/handler/rbac.go:90–124`、`internal/middleware/auth.go` 的 `parseCookieUID` 以及 `feed.go`、`video_read.go` 等的 query/头字段绑定。 | 平级参数首选 `net/url.Values`、`http.Header`，对结构化且多字段的查询用 `github.com/ggicci/httpin v0.21.0` 的 `core.New` / `DecodeTo`，每种 DTO 的绑定器只建一次。带符号十进制前缀用 `regexp` 和 `strconv.ParseInt` 共用一个转换器。[httpin](https://github.com/ggicci/httpin/blob/v0.21.0/core/core.go) | 12–20 | 保留 `+007abc`、安全整数上限以及分页缺失 100、空串 1、截断后限制在 1–100 的差别。保留原字段来源和重复值语义，不让绑定器自动从其他来源替代 Cookie 或自行输出错误。 |
| `internal/service/video_{management,discussion}.go`、`rbac.go`、`user_profile.go`、`library.go`、`block_write.go`、`internal/handler/video_tag.go`、`internal/model/feed_groups.go`。必填、枚举、数组和长度检查散在多层。 `internal/service/user_factor_devices.go` 的 `factorBool` 可直接用 `new(表达式)`。 | `github.com/go-playground/validator/v10 v10.30.6` 单例缓存结构元数据，用 `oneof`、`dive`、界限标签和必要的结构级校验。用 `unicode/utf16.RuneLen` 逐 rune 累计 UTF-16 码元，取消仅为计数而创建的切片。通用邮箱正则只存一份。保留域校验失败到原回复的映射。[validator](https://pkg.go.dev/github.com/go-playground/validator/v10@v10.30.6) | 20–45 | `false`、0、null 和缺省须分开，`required` 不能覆盖有效零值。保留 UTF-16 码元限制、历史邮箱接受范围、仅检查当前动作的字段、`privaryId` 和管理员仅提交审核标志时的固定失败。 |
| `internal/service/user_factor_proof.go:194–222` 的 TOTP/HOTP 算法、`user_factor_devices.go` 的设备密钥生成。 | 用 `github.com/pquerna/otp v1.5.0` 的 `totp.Generate`、`ValidateCustom` 或逐个时间步的库校验，移除自写 HMAC、动态截断与取模。保留设备 URI 的契约编码。[TOTP](https://github.com/pquerna/otp/blob/v1.5.0/totp/totp.go) · [HOTP](https://github.com/pquerna/otp/blob/v1.5.0/hotp/hotp.go) | 20–29 | 20 字节密钥、Base32、SHA-1、6 位、30 秒和配置窗口均保留。已有 secret 的大小写与 padding、空密钥及输入码长按原规则处理。库生成的 URI 会增添查询参数，须保留旧 URI 的精确回显。大窗口避免一次分配全部候选。 |
| `internal/service/user_account.go:36–52`、`user_factor_proof.go:224` 的两套随机字符生成，覆盖邮箱码、备份/恢复码、邀请、token 和 hint。 | `github.com/matoous/go-nanoid/v2 v2.1.0` 的 `Generate(alphabet, size)` 提供密码学随机与无偏采样。[字符生成实现](https://github.com/matoous/go-nanoid/blob/v2.1.0/gonanoid.go) | 22–29 | 账户 `UUID` 是 24 位 base62。token/hint 为 64 位。保留邀请码的前缀和两段 4 位字符、邮箱码的前导 0、五个 6 位备份码和 24 位恢复码。处理随机源错误，不降级为伪随机。 |
| `internal/service/rbac.go:34–40` 的 UUID v4 拼装，`feed_groups.go` 等复用。 | `github.com/google/uuid v1.6.0` 的 `uuid.NewString()`。[UUID](https://pkg.go.dev/github.com/google/uuid@v1.6.0#NewString) | 7–9 | 只替换 RFC 4122 v4 标识生成，保留小写和连字符。账户的 24 位身份、MongoDB ObjectID 和由业务键派生的幂等 ID 各用原格式。 |
| `internal/service/user_account.go`、`user_factor_{proof,devices}.go` 的口令和恢复码散列。`user_profile.go` 的 Unicode 归一化。 | bcrypt 已使用 `golang.org/x/crypto/bcrypt`，将模块 `golang.org/x/crypto v0.54.0 → v0.59.0`。NFC 已使用 `golang.org/x/text/unicode/norm`，模块 `golang.org/x/text v0.41.0 → v0.44.0`。[bcrypt](https://pkg.go.dev/golang.org/x/crypto@v0.59.0/bcrypt) · [norm](https://pkg.go.dev/golang.org/x/text@v0.44.0/unicode/norm) | 0 | 沿用前端 SHA-256 hex 输入、现存 bcrypt 格式、cost 8 和各入口对 72 字节边界的处理。旧账号、设备备份散列和用户名的归一化结果做对照，不重算库中数据。 |
| `internal/service/smtp.go:30–102` 手动拨号、STARTTLS、AUTH、MAIL/RCPT/DATA、MIME、主题编码及 quoted-printable。 | `github.com/wneessen/go-mail v0.8.2`。`Msg` 构建 HTML 邮件，client 配置强制 STARTTLS 和 PLAIN。分开建连接、发信和关闭，沿用现有业务 mailer 接口。[SMTP 客户端](https://github.com/wneessen/go-mail/blob/v0.8.2/client.go) · [MIME](https://github.com/wneessen/go-mail/blob/v0.8.2/msg.go) | 45–60 | TLS ≥1.2、证书校验、15 秒总期限、请求取消、CRLF 拒绝、独立发件地址及非 ASCII 主题。DATA 已获接受后 QUIT 失败不能回滚验证码或重发。用现有 STARTTLS 测试服务核对实际邮件。 |
| `internal/service/images.go:34–80` 的 multipart 和 HTTP 客户端逻辑。`video_stream.go:14–37` 的空体 POST、三个上传头及返回头。 | 两个入口共用 `github.com/cloudflare/cloudflare-go/v7 v7.15.0`。复用 `images.V2DirectUploadNewParams.MarshalMultipart`。标准账户路径可用 `stream.StreamService.New`。SDK 的 `Client.Post` 可直接访问配置的完整 URL，并取原始 `*http.Response`，供自定义端点及沿用请求头里的非整数字符串使用。只留字段映射，不保留第二套 HTTP 客户端。[Images](https://github.com/cloudflare/cloudflare-go/blob/v7.15.0/images/v2directupload.go) · [Stream](https://github.com/cloudflare/cloudflare-go/blob/v7.15.0/stream/stream.go) · [底层调用](https://github.com/cloudflare/cloudflare-go/blob/v7.15.0/client.go) | 15–35 | 保留两个不同的配置 URL、query 和 Bearer token，用 `option.WithMaxRetries(0)` 禁用创建请求重试，隔离宿主机的其他凭据。Images 保留 `id`、660 秒 UTC expiry、1 MiB 读取上限及 `success && uploadURL`，包括 HTTP 200 但 `success:false`、JSON 被标成 `text/plain` 的响应。TUS 原样传 metadata、缺失长度的 `NaN`，成功读 `Location` 返回纯文本 `true`，无地址为原 500。封面签发失败可为 204。完整 SDK 的链接体积单列衡量。 |
| `internal/service/video_search.go:27–132` 手动节点轮询、Basic Auth、失败重试、HTTP 往返和读响应。 | 采用 Elastic 官方传输模块 `github.com/elastic/elastic-transport-go/v8 v8.11.0` 的 `elastictransport.New`、`Perform`。复用连接选择和重试机制，查询与响应仍用标准 JSON。[传输实现](https://github.com/elastic/elastic-transport-go/blob/v8.11.0/elastictransport/elastictransport.go) | 16–30 | 显式校准单节点禁重试、多节点尝试上限、502/503/504、传输失败、8 秒期限、取消、4 MiB 读取上限和无重定向。保留唯一索引/别名选择、空集群默认值、歧义报错、kvid 去重顺序、审核刷新和按 kvid 删除全部旧索引文档。 |
| `internal/service/block_pattern.go:9–80`。语法验收已调用 regexp2，随后手写扫描转义、字符类、分组与量词。 | 候选 `github.com/iceisfun/gojs v0.2.0` 的 `jsregexp.Parse` 提供源级 `Quantifier` AST，以小型业务遍历计算嵌套与数量。现用 `github.com/dlclark/regexp2/v2 v2.14.0` 的优化树可能折叠原始结构。[候选解析器](https://github.com/iceisfun/gojs/blob/v0.2.0/jsregexp/parser.go) · [节点定义](https://github.com/iceisfun/gojs/blob/v0.2.0/jsregexp/ast.go) | 30–48，条件项 | 必须保留“语法合法”和“允许作屏蔽表达式”两个结果。用旧表达式、前后查、命名反引、转义、惰性量词、25/26 边界及嵌套做差分，不执行表达式。分类和体积过关后移除字符扫描，再按实际引用决定是否移除 regexp2。 |
| `internal/i18n/email.go`、`locales/*.json`、`verification.html`。嵌入、缓存、模板执行和语言回退。 | 继续用 `embed.FS`、`html/template.ParseFS`、`sync.OnceValues`。`assets.ReadFile` 的接收者是嵌入文件系统。九个语言包和 HTML 模板已经随二进制发布。[embed](https://pkg.go.dev/embed) | 0 | 保留九语种、八类邮件文案、HTML 转义和既有别名，包括 `ii → en`、`in → id`、粤语及默认简中。脱离源码目录执行邮件测试。 |
| `internal/service/secrets.go`。控制台读取 Secrets Manager 与条件性开放。 | 已使用 `github.com/aws/aws-sdk-go-v2 v1.49.0`、`github.com/aws/aws-sdk-go-v2/credentials v1.21.7`、`github.com/aws/aws-sdk-go-v2/service/secretsmanager v1.51.3`，三者均为核验时最新。[Secrets Manager](https://pkg.go.dev/github.com/aws/aws-sdk-go-v2/service/secretsmanager@v1.51.3) | 0 | 保持启用环境、显式凭据、JSON 对象结果、错误脱敏及失败时 `result:{}`。签名和请求重试已由 SDK 处理。 |
| `internal/repo/{account_lock,block_filter,video_comment_vote,video_management,video_read,feed,library}.go` 等域仓储。原子锁、屏蔽管道、序列、归档、幂等键。 | 继续使用 `mongo-driver/v2 v2.10.1` 的 BSON、操作符、聚合与事务。保留查询条件、投影、计数和提交边界。 | 0 | 保留 30 个物理集合和 BSON 字段、两个方向的屏蔽/投票、voteRevision、旧数据缺字段、审核可见性、观看记录和收藏夹序列。进程内锁或通用 CRUD 无法表达跨实例的一致性约束。 |

## 工具链、开发 TLS 与测试设施

| 现有文件路径与功能 | 替换选型与核验版本 | 预计净删行数 | 改动风险与验收条件 |
|---|---|---:|---|
| `cmd/server/localhost.go:16–34`。开发时在内存中生成证书，手动生成 serial。 | `crypto/x509.CreateCertificate` 可在模板 serial 为 nil 时生成合规序列号。其余签名已由标准库 `crypto/ecdsa`、`crypto/tls` 完成。[x509](https://pkg.go.dev/crypto/x509#CreateCertificate) | 4–5 | 保留 P-256、localhost 及 IPv4/IPv6 回环 SAN、24 小时有效期、临时私钥和生产环境的 PEM 配置。 |
| `tools/go.ps1`、`Makefile`、`Dockerfile`、`.dockerignore`。脚本重复设置缓存及双架构参数，容器已经是多阶段构建。 | 构建任务集中到 `github.com/go-task/task/v3 v3.54.0` 的本地工具和 Taskfile，原 `make release`、PowerShell 入口转发到同一组任务。Task 只作为构建工具，可执行文件固定版本并校验发行摘要，放在 `backend/.cache/tools`。保留现有 Go 构建镜像及 distroless nonroot 运行层。[Task 发行版](https://github.com/go-task/task/releases/tag/v3.54.0) · [临时目录](https://taskfile.dev/docs/reference/environment) | 0–25 行构建脚本，单列 | Windows 的引号、路径和任意 Go 参数须能原样转发。工具启动前设置可写目录，包含 GOCACHE、GOMODCACHE、GOPATH、GOTMPDIR、TMP/TEMP、Task 临时目录及 Go 遥测目录。所有缓存和工具放 `.cache`，产物放 `dist`。保留 `CGO_ENABLED=0`、`-trimpath`、两架构与运行镜像 CA。 |
| `internal/{handler,repo,service}/*_test.go`。14 个测试文件直接处理测试 Mongo URI，存在重复建 client、临时库和清理逻辑。 | 统一使用标准库 `testing.T` 的 `Helper`、`Context`、`Cleanup` 和官方 Mongo driver。保留一个小型项目 fixture 指明隔离库命名、清理时限和副本集 URI。HTTP 与外部协议替身继续用 `net/http/httptest` 等现成工具。[testing](https://pkg.go.dev/testing#T.Cleanup) | 约 100–170 行测试代码，单列 | 保持每个用例的隔离、真事务、主节点、超时和故障注入。测试不新增 Docker 前置条件。纯路由表测试的无服务 client 与副本集集成测试区分。 |

## 选型与删除边界

- **HTTP 继续用 chi。** 现有业务已按 chi 注册，响应由 `net/http` 写出。更换整套路由框架还要重新适配 107 条路由的状态码、正文和请求 Context。保留注册函数，在绑定与响应层消除重复最直接。会话读写、权限路径匹配、双主体授权和每个接口的失败优先级仍由业务定义。路由注册与方法协商（旧 `internal/handler/server.go`） · 路由覆盖测试（旧 `internal/handler/server_test.go`）
- **Cloudflare 先验证请求语义，再决定 SDK。** 两个创建入口都必须支持完整配置 URL 和独立凭据。先用现有测试服务观察实际请求次数、multipart 字段与响应头，再记录完整 SDK 的链接体积。若接入后仍需重写协议或明显拖大产物，备选 `github.com/go-resty/resty/v2 v2.17.2` 同时服务这两个入口，使用 multipart 表单、响应读取上限及 TUS 原始响应模式。最终只引入一套客户端。上传契约测试（旧 `internal/handler/video_transfer_test.go`） · [Resty 请求 API](https://github.com/go-resty/resty/blob/v2.17.2/request.go)
- **删除以最后一个调用者迁走为界。** `factorToken`、`factorRandomCode`、`accountRandom`、`newUUID`、`writeVerificationEmail` 及重复的游标和请求解码循环可按域删除。SMTP 文件可收敛为业务 mailer 的薄适配，HTTP 中间件文件在各职责迁完后检查能否整文件删除。屏蔽表达式的字符扫描需先通过差分测试。Mongo 聚合、索引兼容判断、一次性验证码消费和搜索事务补偿均有可观察的业务效果，保留在各自域中。因子校验（旧 `internal/service/user_factor_proof.go`） · 屏蔽表达式测试（旧 `internal/service/block_pattern_test.go`）

## 实施顺序与验收

1. **底座。** 对齐 Go 版本，接入访问日志、恢复、跨域和配置绑定，再收敛 Mongo 游标、索引和事务样板。项目内编译一次，核对 107 组路由、HEAD/OPTIONS/405/501、代理与直连 TLS、Cookie 属性和拒绝顺序。HTTP 测试（旧 `internal/handler/server_test.go`） · 鉴权测试（旧 `internal/middleware/auth_test.go`）
2. **能力件。** 按域替换 DTO、随机数、UUID、TOTP、SMTP、上传、搜索和屏蔽表达式处理，每迁完一组就移除旧实现。编译后核对旧密码与 2FA 数据、九语种邮件、失败与取消、两种上传签发以及 Mongo 回滚。管理员只交审核标志时，继续返回已约定的失败响应。因子测试（旧 `internal/service/user_factor_test.go`） · 邮件协议测试（旧 `internal/service/smtp_test.go`） · 搜索测试（旧 `internal/service/video_search_test.go`）
3. **清理与构建。** 去除无调用代码，使用项目内缓存执行 `go mod tidy` 并复查依赖差异。保留 `make release` 和 Windows 构建入口，检查缓存、临时文件和产物路径。用 `CGO_ENABLED=0` 分别设置 `GOOS=linux`、`GOARCH=amd64` 或 `arm64` 构建 `./cmd/server`。检查产物架构、动态依赖和运行镜像证书。[现有构建入口](../backend/Makefile) · [容器构建](../backend/Dockerfile)
4. **最终验收。** 从 Go 模块根目录运行 `go vet ./...`、`go test -count=1 ./...`，集成测试使用隔离的 MongoDB 副本集，并核对跳过数。按契约比较注册路由集合、响应、Cookie 和数据库副作用，独立启动 Go 二进制检查两个探针。现有 Linux 产物分别为 AMD64 **17,883,296 字节**、ARM64 **16,580,768 字节**。实施前后使用相同工具链、裁剪参数、数据库和请求样本，分别记录体积、冷启动到就绪时间、并发请求下的吞吐与常驻内存，热点绑定与解码记录每次分配。当前行数估算不代表性能测试结果。[既有验收记录](distill-spec.md) · [构建参数](../backend/Makefile)

## 实施结果与验收

2026-12-01，Go 1.27.4。生产 Go 源码从 9,526 行降至 9,214 行，**净减 312 行**。同口径统计 `cmd/` 和 `internal/` 的物理行，测试与测试专用 `internal/testutil/` 单列。仓储减少 113 行、service 减少 158 行、HTTP handler 减少 77 行。配置层新增 37 行，主要是配置标签和部署兼容规则。全部测试与 fixture 合计从 4,962 行增至 4,992 行。

| 范围 | 实际采用 | 删除或合并 | 保留的业务约束 |
|---|---|---|---|
| HTTP、配置、鉴权 | chi v5.5.0、httpsnoop v1.1.0、unrolled/recovery、rs/cors v1.11.1、env/v11 v11.4.2、godotenv v1.5.1、标准库 `slog` 与 `net/http` | 访问耗时与状态码统计、panic 捕获、环境变量逐键转型、重复数值前缀解析 | 拒绝次序、CORS 预检头、Cookie 同名取首值、清除同名 uid 的两种 SameSite、精确路径授权及关注接口双主体检查。读取多个 Cookie 时一次解码整个请求头。 |
| DTO、响应 | httpin v0.21.0、validator/v10 v10.30.6、`encoding/json`、`unicode/utf16` | 原 `internal/handler/user_json.go`、`user_json_test.go` 归并为 `json.go`、`json_test.go`，删除各域重复响应和二次解码 | 按路由区分 JSON 类型错误、传输错误、业务错误、空 body 与零值。只绑定约定来源。保留 UTF-16 长度、历史字段拼写和控制台审核的失败响应。 |
| 身份与邮件 | pquerna/otp v1.5.0、go-nanoid/v2 v2.1.0、google/uuid v1.6.0、go-mail v0.8.2、x/crypto v0.59.0、x/text v0.44.0 | 删除 `factorToken`、`factorRandomCode`、`accountRandom`、`newUUID`、`factorBool` 和 `writeVerificationEmail`，移除手写 SMTP 对话与 MIME 编码 | 账户 UUID、邀请码、恢复码、TOTP URI 继续使用各自格式。保留 bcrypt 验证、一次性消费、冷却时间、SMTP 取消及 DATA 已投递后的 QUIT 语义。九语种资源继续随二进制发布。 |
| 外部传输 | Resty v2.17.2、elastic-transport-go/v8 v8.11.0、已有 AWS SDK v2 | 合并 Images 与 TUS 请求创建，移除手拼 multipart 与搜索节点轮询/重试循环 | 两个可配置完整 URL、独立 Bearer、TUS 空体及 `NaN`、Images 响应信封和搜索索引补偿。Cloudflare 生成的 Stream API 要求整型长度，Resty 备选能表达这套传输契约。 |
| 数据与屏蔽 | mongo-driver/v2 v2.10.1 的 `Cursor.All`、集合级 BSON registry、索引和事务 API，regexp2/v2 v2.14.0 和标准库 `regexp` | 删除逐行 BSON 转换、重复索引/事务样板和手写正则逐字节扫描。14 个测试文件复用隔离数据库 fixture | 30 个物理集合、嵌套对象、空数组、索引选项和事务补偿均保留。驱动聚合游标采用 client 的 BSONOptions，集合 registry 可正确把嵌套文档解为 `bson.M`。屏蔽规则保留计数和嵌套限制。 |
| 构建 | Task v3.54.0、Go 1.27.4、`crypto/x509`、多阶段 distroless nonroot 镜像定义 | Make 和 PowerShell 共用 Task 的双架构任务，Go 缓存设置集中在 `tools/go.env`。删除手动证书序列号生成 | 原生 Go 参数可透传，工具和可写状态位于 `backend/.cache/`，发布文件位于 `backend/dist/`。 |

**契约与测试。** 固定服务端路由、契约表和 chi 注册测试的清单逐项一致，107/107，无重复，另有两个探针。`go mod tidy`、逐批编译、`go vet ./...` 和 `go test -count=1 ./...` 已通过。真实 MongoDB 单节点副本集参与全量测试，160 个测试及子测试通过，零跳过。SMTP、Images、TUS、搜索和 Secrets Manager 的协议验证使用测试服务或 SDK 替身。屏蔽表达式的 43,324 条差分样本全部一致，候选 gojs AST 的分类有 287 条差异，最终依赖中已排除它。路由覆盖（旧 `internal/handler/server_test.go`） · DTO 边界（旧 `internal/handler/json_test.go`） · 上传协议（旧 `internal/service/upload_test.go`） · [模块版本](../backend/go.mod)

**发布。** Windows 上从空工具目录验证了 Task 的下载安装和 SHA-256 校验。PowerShell 发布入口和 `make release` 均已执行成功。两个 Linux 产物的 Go 构建信息均为 `CGO_ENABLED=0`，ELF 架构匹配且均无解释器和动态链接段。下表的性能数据取自 Windows AMD64 本机，两个 Linux 架构的镜像启动结果见[容器运行验收](#容器运行验收)。[构建入口](../backend/Taskfile.yml) · [镜像定义](../backend/Dockerfile)

| Linux 产物 | 改动前 | 改动后 | 改动后 SHA-256 |
|---|---:|---:|---|
| AMD64 | 17,883,296 B | 22,306,976 B | `2e3aa5520936e3cc0b2f1206377cc5d89f9de2682590c2e05f2949fcba4569fa` |
| ARM64 | 16,580,768 B | 20,775,072 B | `d6989fed78738086a1e1ea10c20023d39d5bfeaa1f21a34692c44c6c41da14c9` |

**运行开销。** 同一台 Windows AMD64 主机、同一 Go 版本和构建参数，前后各取三次中位数。服务每轮以新进程启动并连接同一已就绪副本集，日志级别为 error。16 个并发连接预热后，在回环地址混合请求健康探针与被校验拒绝的注册请求，共 2,000 次。工作集在这一轮结束后读取。该样本覆盖 HTTP 与输入校验，业务数据库读写负载须另测。

| 指标 | 改动前 | 改动后 |
|---|---:|---:|
| 启动到首次就绪 | 46 ms | 45 ms |
| 混合请求吞吐 | 20,436 次/s | 20,978 次/s |
| 负载后进程工作集 | 25,587,712 B | 27,643,904 B |
| 注册请求绑定 HTTP 微基准（单线程） | 6,758 ns、8,419 B、42 次分配/请求 | 6,783 ns、8,242 B、37 次分配/请求 |
| 100 条嵌套 BSON 投影的内存游标解码 | 882,966 ns、823,908 B、8,786 次分配/批 | 842,292 ns、838,773 B、8,720 次分配/批 |

两个架构的文件分别增大约 24.7% 和 25.3%。注册路径每请求少 5 次分配。端到端吞吐样本区间重叠，工作集增加约 2 MiB。屏蔽规则写入分类的五样例微基准从约 1.56 µs 增至 2.67–2.76 µs，每次仍约 31 次分配。首页、评论和弹幕读取走 Mongo 聚合。

## 容器运行验收

2026-12-01，在 AMD64 Windows 宿主上分别启动了 x86_64 和 AArch64 Linux 6.18.60 来宾。QEMU 11.1.0 使用 TCG，两个架构都由 runc 1.6.0 从镜像的只读根文件系统执行 `/dokidoki`。就绪请求连到同一个仅监听宿主回环的 MongoDB 测试副本集。模拟器只用于验证功能，ARM64 实机性能仍待测量。[QEMU](https://www.qemu.org/download/) · [runc 发布版本](https://github.com/opencontainers/runc/releases/tag/v1.6.0)

| 验收项 | Linux AMD64 | Linux ARM64 |
|---|---|---|
| 镜像内 ELF 与发布文件的 SHA-256 | 一致 | 一致 |
| 非 root 身份与只读根文件系统 | 65532，已启动 | 65532，已启动 |
| `GET /healthz` 与 `GET /readyz` | 200，分别为 `ok`、`ready` | 200，分别为 `ok`、`ready` |
| 问候路由带 `something=Beautiful` | `Hello Beautiful World` | `Hello Beautiful World` |
| `GET /rbac/getRbacRole` 缺少身份 / 未知 UUID | 500 / 403 | 500 / 403 |

从宿主回环端口向 AMD64 容器提交空登录对象，得到 HTTP 200、JSON `success:false`，允许来源的 CORS 预检返回 204，回显 Origin 并允许凭据。AMD64 程序收到 SIGTERM 后以 0 退出。ARM64 已发送 SIGTERM 并观察到来宾关机，服务退出码未单独采集。

**OCI 归档。** `backend/dist/dokidoki.oci.tar` 共 17,264,640 字节，归档 SHA-256 为 `f21e8762be3e5f9613710c0bad3638107e6f745da04a019205242beff8193b1b`，双架构镜像索引为 `sha256:3464bec5d261ea04bd100d0a16d5f2f7d53a476cfa0d20ea97f4b284f17747a8`。每个架构复用官方 `static-debian13:nonroot` 的 13 层，追加一层通过验收的 ELF。基础镜像索引固定为 `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`。已从导出的归档复核描述符摘要、各层未压缩内容摘要、入口、工作目录、用户、30000/tcp 和 CA 证书。此归档依据 Dockerfile 的最终阶段组装。本机没有 Docker daemon，完整多阶段 Dockerfile 构建仍未执行。[镜像定义](../backend/Dockerfile) · [distroless 基础镜像](https://github.com/GoogleContainerTools/distroless)

## AMD64 文件体积归因

按同一 Go 版本、构建参数复现了改动前的 ELF，SHA-256 与基线一致。用带符号对照文件识别函数归属，相关可加载段与同版本发布文件逐字节一致。AMD64 的 4,423,680 字节增量中，以下三项合计占 91.9%。

| ELF 段 | 内容 | 增加字节 |
|---|---|---:|
| `.gopclntab` | 函数定位、栈回溯与源码行号表 | 1,712,460 |
| `.text` | 可执行机器码 | 1,658,720 |
| `.go.type` | Go 类型元数据 | 694,672 |

可直接归属的机器码增量中，httpsnoop 占 263,046 字节、validator 占 224,165 字节、go-mail 占 170,125 字节、x/text 占 142,464 字节、mimetype 占 122,154 字节。共享的类型和运行时元数据按 ELF 段单独统计，不能由上述数字推算移除单个库的整包收益。

单独用 validator 的 `validator_novalidatefn` 构建标签重编完整程序，AMD64 从 22,306,976 减到 22,302,880 字节，仅节省 4,096 字节（0.018%）。发布配置保留了默认功能，两种镜像验收使用的都是上表所列原发布文件。[validator 构建标签说明](https://github.com/go-playground/validator/blob/v10.30.6/doc.go#L186-L192)
