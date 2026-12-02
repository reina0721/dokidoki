# 隐式初始化与行为底线

**上一轮迁移前基线。** 文中“当前”、旧目录和 P0–P6 均以当时快照为准，供回查迁移责任与行为。现行实现见 [绑定阶段](../../../backend/extensions/assemble/start.go) · [HTTP 管线](../../../backend/extensions/platform/webpolicy/extension.go) · [准备顺序测试](../../../backend/tests/compat/setup_order_test.go)。

[总览](../README.md) · [路由清单](routes-and-setups.md) · [身份](identity-files.md) · [社区](community-files.md) · [视频](video-consistency.md)

## 绑定前后各发生什么

全量 Go 源码没有显式 `func init()`。包变量表达式、嵌入资源、Once 闭包和 driver 默认值仍能产生初始化语义。以下为生产包级变量声明盘点；表中常量/枚举和各方法的具体归属由逐文件表补足。sentinel 要和映射错误的调用者一起迁移，保留 errors.Is 比对，避免用文案作控制流。

| 现有文件（相对 backend/internal） | 包级符号 |
|---|---|
| `app/inventory.go` | `requiredRoutes`、`setupIDs` |
| `i18n/email.go` | `assets`、`locales`、`scenarios`、`load` |
| `middleware/auth.go` | `decimalPrefix` |
| `model/feed_groups.go` | `groupActionText` |
| `model/validation.go` | `dtoValidator` |
| `repo/account_lock.go` | `ErrAccountLockUser`、`ErrAccountLockSession` |
| `repo/block_filter.go` | `tagPrefix` |
| `repo/block_write.go` | `ErrBlockUserMissing`、`ErrBlockSelf`、`ErrBlockSession`、`ErrBlockQuota`、`ErrBlockExists`、`ErrBlockMissing` |
| `repo/feed_groups.go` | `ErrGroupMembers`、`ErrGroupCapacity` |
| `repo/feed.go` | `ErrFollowTarget`、`ErrFollowSelf`、`ErrFollowExists`、`ErrFollowMissing`、`ErrFollowArchive`、`ErrFollowPrivate` |
| `repo/mongo.go` | `documentMaps`、`simpleCollation` |
| `repo/rbac.go` | `ErrRBACAssigned`、`ErrRBACReference` |
| `repo/user_account.go` | `ErrInvitationUnavailable`、`ErrNewAccountCooldown`、`ErrInvitationCooldown` |
| `repo/video_discussion.go` | `ErrCommentOwner`、`ErrCommentSender`、`errSequenceContended` |
| `repo/video_management.go` | `ErrVideoActor`、`ErrVideoID`、`ErrVideoMissing`、`ErrVideoArchive` |
| `repo/video_vote.go` | `ErrVideoVoteExists`、`ErrVideoVoteAbsent` |
| `service/block_pattern.go` | `blockToken` |
| `service/block_write.go` | `blockActions` |
| `service/user_account.go` | `accountEmail`、`invitationFormat` |
| `service/user_factor_proof.go` | `invalidFactor` |
| `service/user_profile.go` | `profileStrings`、`reviewStrings`、`settingsStrings`、`settingsBools`、`platforms`、`privacyKeys` |

- `dtoValidator` 创建并注册自定义 uid 规则，要求正整数且在 JS 安全整数范围内；保留 required-struct、StructPartial 与 hexcolor 等各字段原有适用面。`groupActionText`、封禁的词法与动作、账户邮件/邀请码格式、资料允许字段和外部平台名均属领域。`privacyKeys` 与 wire 中的历史拼写按原样保留。只把不带产品语义的校验/正则执行引擎交平台。
- Mongo 的 `documentMaps` 在包加载时注册 EmbeddedDocument→bson.M，维持嵌套文档的 JSON object 形状；聚合 `simpleCollation` 逐字节匹配。Map/slice 复制与 nil/空数组形态要做 golden。域仓储的 sentinel 与适配器保持领域语义。Elastic 解析后端的原子指针按 client 缓存，Mongo.ready、互斥锁、HTTP 的 active/done 都按实例所有。
- `go:embed locales/*.json verification.html`、九个语言包和八种业务场景在第一次 `sync.OnceValues` 调用校验，错误也会被缓存；现有模板 hook 启动即触发。保留语言别名（含 ii、tw、in、yue）、未知语言返回简中、验证码前导零、HTML 转义及标题。模板与私有资源跟随 verification。`BindIdentity/BindVerification` 和 `onDB` 当前按 app 延迟取值；替换实现不能使同 app 创建多个验证器或跨 app 串资源。
- `config.Load` 读工作目录 .env，缺文件可继续，已导出变量优先，Windows 对环境键的大写另作处理，不反写进程。当前一次性校验所有段；full 保持默认值、优先级和错误脱敏。最小发行仅读取所选扩展声明的键。Mongo URI 优先并清掉单列凭据，否则校验 protocol、主机和 admin 凭据；TLS 的 CA/cert/key 三项成套 base64，连接池/超时有界。direct/proxy、非 dev 直连配对证书、开发临时 P-256 localhost、CORS 列表规范化分别归所属扩展。SMTP sender 支持部署前缀的唯一非空后缀回退。验证设置冷却秒、TTL 毫秒不能混用。

## 一次 HTTP 请求的严格次序

1. AccessLog(10) → Recover(20) → CORS(30) → GetHead(40) → Timeout(50，20 秒)。随后 `Route.Bound` 写声明操作标识，再进入路由局部 guard。关闭 info 日志有快速路径；恢复只记 method/path，500 返回通用文本。外层 CORS 会短路预检，允许时 204，拒绝时 403。透传凭据、Vary 头、通配请求头处理及 origin 判定都需对照。RBAC 提前拒绝会主动删除两项跨域头。
2. 方法协商中先列 GET/POST/DELETE，额外方法排序。GET 补 HEAD，显式 HEAD 两条仍注册。路径未知 404，已知路径 OPTIONS 200，常规不匹配 405，未知方法 501。保留 Allow 顺序与 Content-Type。Hello 仅在单一 `something=Beautiful` 时切换文本。探针写固定 JSON，ready 加 no-store、2 秒检查，失败 503。不能用重定向或框架默认 404 文本替换。
3. JSON 上限 1 MiB。空 body 允许 SSR/Cookie；语法、多值尾部、超限分别走 400/413。个别域允许先区分语法合法和 DTO 类型错误：后者仍进旧业务错误 JSON。`writeJSON` 才设置 no-store，部分拒绝只 encode。RBAC 的 httpin 查询绑定在注册时建立，只取 query；读取 GET body 会改变判定次序。
4. 37 条控制器保护路由、38 次路径判断，关注动作另检查被关注者。先按 actor 检查 path，按路由要求解析/校验准备输入及目标，再核验 token，成功后执行。缺 UUID、非法 UID、路径拒绝、无效会话分别有不同状态/文本/JSON。UID 可接受带符号的十进制前缀；身份对 primary 精确读取。不能全局一律前置 401。Cookie 首个同名值胜出。token/email/uuid Strict，uid 和 hint Lax，五项 Secure、HttpOnly、Path=/、365 天，domain 取决于 dev/root。注册成功的 hint Cookie 字面值 undefined，本人资料刷新 uid/hint，清理额外带 Strict uid。SSR 按字段回退。
5. socket 超时 read-header 5s、read 15s、write 25s、idle 75s，头限制 64 KiB，强制 TLS 至少 1.2。启动总窗 `3×Mongo.Timeout+15s`，默认 39s，Mongo 自身 `3×Timeout`，disconnect ≤5s。Stop 的 25s 独立于信号，HTTP 先 10s Shutdown，必要时 Close，再有限等 6s（请求补偿/Serve 退出共享该期）。未退尽要报错。`http.DefaultTransport` 只有 clone 的部分归 app 关闭，外借对象不能误关。

## 事务边界不能仅看 URL

底层 `UseSession` → `WithTransaction`（snapshot read concern、primary、majority write concern）→ 回调 tx → 各 collection。账户注册、账户验证设备、权限角色、关系更改、分组修改、屏蔽归档、收藏创建、评论/评论投票、视频管理/标签/投票和资料部分写路径各有自己的原子边界。历史写入等接口不能一律加事务。`repo.ensureIndexes` 忽略命名差别，按键序、unique、sparse、partial、collation 等判定能否接受；不存在集合的 code 26 与索引冲突、不兼容历史数据分别处理，不自动删除已有索引。副本集特征、原多集合读取视角、事务重试与针对外部副作用的补偿需随 use case 迁移。细项与原文件一一对应于[文件表](file-inventory-map.md)。
