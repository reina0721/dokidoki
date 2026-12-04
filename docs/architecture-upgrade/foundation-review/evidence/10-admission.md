# 批次 10 · 入口预算与 Cookie 来源

完整发行选择 `platform.webpolicy.admission`。缺省没有速率、并发阈值、受信代理或强制来源类别。超限与来源观测使用该发行的 `telemetry.observe@1`。业务账户、验证码用途配额和上游依赖预算仍由它们各自的所有者裁决。[实施顺序](../implementation.md) · [运行专题](../runtime-security.md) · [配置样例](../../../../backend/.env.example)

## 入口与依赖

| 边界 | 输入、消费与兼容 |
| --- | --- |
| HTTP 采集 | `platform.webpolicy` 从同一实例的可选 `webpolicy.request-source@1` 取分类器。原第 5 层 `request-timeout` 在既有超时上下文中绑定来源。访问、恢复、CORS、HEAD 与超时五层的顺序和协议均未改变，预检仍先由 CORS 处理。[五层注册](../../../../backend/extensions/platform/webpolicy/extension.go) |
| 能力 | 业务单元按需获取 `admission.policy@1`，只在实际准入点消费 `Begin` 或 `AllowOrigin`。旧构造函数和未选择该能力的发行使用原逻辑。实例私有的 `SourceScope` 将 IP 地址值与有限的来源分类传入请求，不能从上下文检索策略、凭据、原始头或另一实例的来源证明。[契约](../../../../backend/contracts/infra/admission/admission.go) · [来源作用域](../../../../backend/contracts/infra/admission/source.go) |
| 保护写操作 | 叶按实际处理函数声明 `transport.CookieMutation`。选中 Guard 时依次做实际路径授权、输入准备、token 证明、该操作的来源判定、执行。未声明的读取按原顺序继续，包括使用 POST 的查询。自带会话或事务的叶在同等证明位置自行消费 `AllowOrigin`。[声明](../../../../backend/contracts/transport/route.go) · [守卫](../../../../backend/extensions/platform/sessionguard/internal/guard/prepare.go) |
| 成本准入 | 分类为 `login`、`register`、`mail`、`signing`。先完成该操作已有的输入或身份短路，再申请预算，并在实际工作返回时释放。登录、注册的初始身份匿名；邮件按其用途和真实会话证明选用身份。邮箱、用户输入的 UUID 和 Cookie token 不作为已验证主体。bcrypt 自身的 CPU 并发位于账户 owner；持久发码次数与冷却由 verification 继续维护。[预算实现](../../../../backend/extensions/platform/webpolicy/internal/ingress/budget.go) · [账号](../../../../backend/extensions/domains/identity/accounts/extension.json) · [验证码](../../../../backend/extensions/domains/identity/verification/extension.json) |

## 实际消费点

| 入口 | 成本、来源与拒绝顺序 |
| --- | --- |
| 注册、登录、修改/找回凭据和旧 `GET /user/logout` | 注册、登录分别使用 `register`、`login` 的来源和成本策略。凭据写使用 `credentials`，保留各自原有解码、输入、会话/证明和业务返回。旧 logout 对确实会执行的凭据撤销及 Cookie 清理受来源约束。[账户 HTTP](../../../../backend/extensions/domains/identity/accounts/internal/http) |
| 普通与 2FA 邮件、2FA 配置写 | 两种真实发码入口使用 `mail`，身份未证实时仅按来源计，已证明会话可同时计主体；拒绝在预留和发送前生效。添加、确认、删除认证器由凭据类别保护。[验证码叶](../../../../backend/extensions/domains/identity/verification) |
| 头像、视频封面、动态分组封面、TUS | 前三者先执行各自会话证明，TUS 先走 RBAC、prepare 与 token，再到 `signing` 的来源判定、预算、签发客户端。头像和两个视频入口只以已证明 UID 计主体，分组封面只以已证明 UUID 计；同一主体更换 peer 仍会碰到主体桶。同一来源和签发类别并发在四条路由间共享。拒绝分别保留头像失败 JSON、视频/分组封面 204 空体、TUS 500 纯文本，无新签发或重复签发。视频封面单独保留已批准的身份判据。[头像](../../../../backend/extensions/domains/identity/avatars/internal/http/preupload.go) · [视频](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/transfer.go) · [动态分组](../../../../backend/extensions/domains/community/feedgroups/internal/http/cover.go) · [封面授权决策](10-cover-authorization.md) |
| 分组写 | 创建、加入、编辑、管理员批准、管理员删除在贡献路由上标记受保护写。移除成员和创建者删除走该叶自己的输入与会话验证，在业务变更前检查 `guarded`。分组列表维持读取语义。[路由](../../../../backend/extensions/domains/community/feedgroups/internal/http/members.go) · [会话](../../../../backend/extensions/domains/community/feedgroups/internal/http/moderation.go) |
| 视频管理、标签、投票、弹幕 | 上传、删除、审核批准、创建标签、四种视频投票变更、发送弹幕标记 `guarded`。待审核列表、标签搜索/按 ID 查询、弹幕读取等走原查询逻辑。[管理](../../../../backend/extensions/domains/video/videos/internal/httpapi/moderation.go) · [标签](../../../../backend/extensions/domains/video/tags/internal/httpapi/reply.go) · [投票](../../../../backend/extensions/domains/video/votes/internal/httpapi/routes.go) · [弹幕](../../../../backend/extensions/domains/video/danmaku/internal/httpapi/routes.go) |
| `GET /video` 的观看副作用 | 先读视频、验证可选会话、检查可见性。已获准观看且 uid 有效时，用一次 `guarded` 来源判定共同保护 `RecordWatch` 和 `RecordHistory`。拒绝这两笔写时，已获准的视频与原投票、关注读取仍正常返回。[详情实现](../../../../backend/extensions/domains/video/videos/internal/read/detail.go) |
| RBAC 管理与机密读取 | 六个写命令通过 `rbacBody` 明确标记 `guarded`，角色、路径、授权列表的读保持原行为。staging secrets 单独使用 `secrets`。原路径、可用性、会话通过后，拒绝外站来源会留下已验证主体的 denied 审计，不会发起机密读取或记录 allowed；无 Origin 的正常 SSR 仍能到达实际 reader。[RBAC 变更](../../../../backend/extensions/domains/identity/rbac/internal/http/body.go) · [机密读取](../../../../backend/extensions/domains/site/stagingsecrets/internal/http/read.go) |
| 其他 Cookie 写 | profiles 的本人资料/配置与管理操作、invitations 创建、relationships 的关注与取关、history 合并、收藏夹创建、blocking 规则变化、评论发布/投票/删除同样在各自 owner 的变更分支裁决。查询伴随的刷新动作只保护对应副作用。关注中发起者与目标已有的双重资格检查仍需先通过。[身份域](../../../../backend/extensions/domains/identity) · [社区域](../../../../backend/extensions/domains/community) · [观看历史与收藏](../../../../backend/extensions/domains/library) · [视频评论](../../../../backend/extensions/domains/video/comments) |

## 配置与来源信任

| 输入 | 约束 |
| --- | --- |
| `ADMISSION_LOGIN_POLICY`、`ADMISSION_REGISTER_POLICY`、`ADMISSION_MAIL_POLICY`、`ADMISSION_SIGNING_POLICY` | 每个键只配置一个实例本地类别。JSON 可指定 `mode`（`observe` 或 `enforce`）、`ratePerSecond` 与 `burst`（同时为正才启用）、`maxInFlight`（正数才启用）、`maxKeys`、`idleTTL`。空值保持原行为。只配置阈值且未指定 mode 时进入观察，超限业务照常执行。非法配置按 owner 字段名退出。 |
| `ADMISSION_TRUSTED_PROXIES` | 逗号分隔 CIDR。直接 TCP peer 未列入时忽略全部 X-Forwarded-For。受信 peer 才允许从右向左剥离已知代理，取第一个未受信 hop。转发头最多解析 16 跳、2048 字节，任一地址不合法或超限则使用直接 peer；不能解析真实 peer 时同一类别共用未知来源桶。 |
| `ADMISSION_ALLOWED_ORIGINS` | 逗号分隔完整 HTTP(S) origin，按 scheme、host、有效 port 精确比较。默认端口等价。拒绝通配、用户信息、路径、查询、片段、空/无效端口。不会从 Host、X-Forwarded-Host、CORS 响应或声称的主体推断受信来源。 |
| `ADMISSION_ENFORCE_ORIGIN` | 逗号分隔 `login,register,mail,signing,credentials,guarded,secrets` 中部署明确选择的类别。其余类别只观察。提供 Origin 时必须为单个受信来源。真实采集到缺少 Origin 的 SSR/控制台允许继续；浏览器明确跨站、同站不同 origin 或畸形的 Fetch Metadata 不能冒充 SSR。无 Origin 且明确 same-origin 或用户直接导航（none）可以继续。缺少整个采集绑定、跨实例复用 ctx 和无 HTTP 证明都属于未证实来源，显式强制的类别保守拒绝。 |

一份预算示例为 `{"mode":"observe","ratePerSecond":2,"burst":4,"maxInFlight":8,"maxKeys":1024,"idleTTL":"10m"}`。这些数字仅用于说明数据形状。每个启用速率的类别有独立令牌桶表，默认容量 1024，可配置至 65536；空闲清理默认 10 分钟，只清理已重新充满的过期桶，避免借淘汰提前复位。每次查找最多清除八个旧桶，每笔准入至多查找两次，已满表的新增身份进入共用溢出桶。来源和已验证主体分别计费；同笔请求两种身份都映入同一溢出桶时只扣一次。并发许可按整个类别计算，不建立等待队列，调用方在工作实际返回时释放，同一释放函数重复调用安全。每个应用实例单独计数，跨副本强配额仍属于持久化领域规则。[加载器](../../../../backend/extensions/platform/webpolicy/internal/ingress/settings.go) · [来源计算](../../../../backend/extensions/platform/webpolicy/internal/ingress/source.go) · [实例预算](../../../../backend/extensions/platform/webpolicy/internal/ingress/budget.go)

## 验收与回切

- `TestServerfullAdmissionProtectsVerifiedIssuers` 使用真实生成图、HTTPS、专用 Mongo 副本集与本地 HTTP 签发端。四条路由均验证失效会话、跨来源阻断、允许名单/无 Origin 首次成功及换来源后的主体限额，核对真实供应商调用数。另核对 RBAC 写的实际行数、跨来源的普通 POST 查询和 SSR 机密读取的历史错误分支。[完整联测](../../../../backend/tests/compat/admission_signing_test.go)
- 定向单测覆盖虚构转发链、重复或无效 Origin、双实例来源证明、无绑定、容量溢出与回收、观察/执行、并发取消与释放、已阻止的观看副作用。观测只上报 `admission.rate` 和 `admission.origin` 的固定操作与结果，不含 IP、邮箱、证书、原始头、token 或主体散列。[入口专项](../../../../backend/extensions/platform/webpolicy/internal/ingress/ingress_test.go) · [验证顺序](../../../../backend/extensions/platform/sessionguard/internal/guard/origin_test.go) · [副作用隔离](../../../../backend/extensions/domains/video/videos/internal/read/detail_test.go)
- 回切时将对应预算的 mode 改为 observe 或清空该键，并从 `ADMISSION_ENFORCE_ORIGIN` 移除该类别，再正常重启发行。清空受信代理配置会恢复按直接 peer 归组。已接受或拒绝的业务动作不重放。脱敏实测位于 `backend/.cache/architecture-evidence/foundation-review/10/` 的 `admission-policy.txt`、`origin-guard-and-watch.txt`、`signing-wire.txt` 与 `admission-owner-wire.txt`。
