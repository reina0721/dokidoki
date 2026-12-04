# DokiDoki 接口与数据契约

原服务按 13 个 API 模块提供 107 个业务接口（38 GET、51 POST、18 DELETE）。下表保留请求、响应与固定客户端行为，每行末列给出会执行该接口或其处理器的 Go 测试函数。两个显式 HEAD、两个运维探针和独立冻结表的运行时检查见[111 项断言与贡献单元](architecture-upgrade/01-current-state/routes-and-setups.md)。参考版本为 backend `5eb7371d`、web `f837adbf`、console `41dbf679`，均仅作源码对照。旧控制器、DTO 及 Mongoose 模型名称标记历史来源，当前所有者和边界由 Go 代码确定。

| 模块 | 接口数 | 模块 | 接口数 |
|---|---:|---|---:|
| [User / 2FA](#user--2fa) | 36 | [Video](#video) | 12 |
| [VideoVote](#videovote) | 4 | [VideoTag](#videotag) | 3 |
| [VideoComment](#videocomment) | 8 | [Danmaku](#danmaku) | 2 |
| [Feed](#feed) | 15 | [Block](#block) | 11 |
| [BrowsingHistory](#browsinghistory) | 2 | [Favorites](#favorites) | 2 |
| [RBAC](#rbac) | 9 | [ConsoleSecret](#consolesecret) | 1 |
| [HelloWorld](#helloworld) | 2 | **合计** | **107** |

跨模块规则见[会话与权限](#会话与权限)、[MongoDB 数据契约](#mongodb-数据契约)、[外部服务与运行配置](#外部服务与运行配置)和[兼容性处置与待确认项](#兼容性处置与待确认项)。

### 如何读接口表

- **输入**按传输位置书写。`query` 为 URL 查询串，`body` 或 `JSON` 为 JSON 对象，DELETE 也可带 JSON body。字段名区分大小写，`?` 表示可缺省。缺字段、`null`、空数组和零值分别注明。时间戳一般为 Unix 毫秒。
- **基本响应**为 `{success:boolean,message?:string}`。表内“加”表示同层附加字段。如无单独标记，业务失败返回 `success:false` 的 HTTP 200 JSON。附加布尔值、计数、空对象和空数组遵循各行说明。RBAC 提前拒绝、纯文本和空正文按表中特例处理。对没有排除 `_id` 的 MongoDB 投影，可见序列化后的 `_id` 字符串。回传完整文档时还可能有 `__v`。
- **分页**按接口传入平级的 `page`、`pageSize`。凡使用 `limitPageSize`，大小会截断为整数并限制在 1–100，缺失或无法解析为 100，空字符串为 1。`parseInteger` 接受带符号的十进制前缀，缺省无 fallback 时为 `NaN`。因此各接口的页码默认值分别列出。
- **方法与跨域。** Go 发行由 webpolicy 顺序提交访问记录、panic 恢复、CORS、HEAD 回退、20 秒请求超时，system/http 挂载路由并处理方法协商。普通 OPTIONS 返回 Allow，合法跨域预检走 204，405/501 取决于请求方法。提前拒绝的 RBAC 分支清除允许来源与凭据头。原 Koa 的 allowedMethods 与中间件注册顺序属于固定 TS 行为。反向代理实际可见头仍需在部署验证。[层顺序](../backend/extensions/platform/webpolicy/extension.go) · [方法协商](../backend/extensions/system/http/internal/negotiation/methods.go)

## 会话与权限

| Cookie | 写入值 | SameSite | 服务端用途 |
|---|---|---|---|
| `uid` | 十进制用户编号字符串 | Lax | 与 token 校验数字身份，或与 hint 读取初始化资料。 |
| `uuid` | 认证文档的 `UUID` | Strict | 与 token 校验账户。用于按主体匹配 RBAC。 |
| `token` | 当前账户令牌 | Strict | 必须与同一认证文档匹配。数字 UID 和 UUID 两种校验都从主节点读，恰好一条匹配才成功。 |
| `email` | 注册请求、登录返回或更新后的邮箱 | Strict | 控制器写入和清理。没有控制器将其用于身份校验。 |
| `user-data-bootstrap-hint` | 认证文档的 `userDataBootstrapHint` | Lax | 与 uid 配对，读取初始化资料，也用于首页和弹幕列表的个性化屏蔽过滤。 |

- 五项均设 `HttpOnly, Secure`，有效期 365 天，默认路径 `/`。当 `SERVER_ENV=dev` 或缺少根域时使用主机 Cookie，其他情况使用 `SERVER_ROOT_URL`。浏览器跨域请求携带凭据。Web 服务端渲染也转发 Cookie。注册、登录成功才写五项。注册服务确实生成并保存 hint，但响应省略此字段，Go 注册入口为兼容既有客户端将 hint Cookie 写成字面量 `undefined`。登录和有效的本人资料响应可刷新此值。注册后的首次本人资料查询可据此刷新。
- 本人资料与设置按字段取非空 Cookie，缺失项才回退到 body 的 `uuid/token`。初始化同样优先取 Cookie `uid/user-data-bootstrap-hint`，回退到 body 的 `uid/userDataBootstrapHint`。Go 对 body 数值 0 保留原初始化缺省值 -1。初始化标识可用于启动资料及有限的个性化读取，不能代替 token 授权写操作。修改邮箱成功仅更新 email。改密或找回成功轮换数据库凭据，响应不设置新 Cookie。
- 本人资料失败或缺少 result 时，清空五项，`uid` 同时按 Lax、Strict 两种设置清理。成功且 result 含非空 hint 时，只重写 Lax 的 uid、hint。登出在认证文档以 `UUID + token` 条件原子轮换 token 和 hint。缺凭据或已失效按成功处理，新凭据不会被旧请求二次撤销。仅成功时发清理头，数据库异常返回失败并保留客户端 Cookie。删除用空值、`expires` 为 Unix 纪元、`maxAge=0` 和原域。普通接口的业务鉴权失败不触发全局清理。
- 路径守卫将来源为 UUID 或 UID 的主体及 URL.Path 传给 `AllowedPath`。RBAC 经账户角色来源关联 `roles[] → rbac-roles.roleName`，要求实际权限包含完全匹配的路径，不带 query、HTTP 方法，也不依赖固定管理员角色名。缺少 UUID/UID、查询抛错等分支为 500 纯文本，权限不足为 403 纯文本，UID 解析失败按 NaN 拒绝。需要准备输入的受保护路由在路径检查通过后执行 prepare，再证明 token，失效 token 走该操作的旧业务响应。旧服务调用名为 `isPassRbacCheck`。[守卫](../backend/extensions/platform/sessionguard/internal/guard/permit.go) · [路径匹配](../backend/extensions/domains/identity/rbac/internal/store/mongo/path_permission.go)
- 固定后端共有 37 个路由使用控制器路径检查，共 38 处。以路由清单逐项配置。许多普通写入也有权限门槛。`/feed/following` 同时检查发起者 uuid 和目标 `followingUid` 对该路径的权限。统一鉴权时保留目标用户规则、各路由标识来源、SSR 的 body 回退以及公开读取的可选会话。

RBAC 拒绝正文为纯文本。HTTP 403 使用 `用户 {身份} 在访问 {路径} 的权限不足，或者用户不存在`，身份形如 `UUID: {uuid}` 或 `UID: {uid}`。HTTP 500 对应三种正文：`用户执行 RBAC 鉴权时失败，未提供 UUID 或 UID`、`用户执行 RBAC 鉴权时出现错误，未知错误`、`在 Controller 层执行 RBAC 鉴权时出现错误，未知错误`。

## User / 2FA

本节中 `U` 表示 Cookie `uuid + token`，`I` 表示 Cookie `uid + token`。各行输出均含 `success:boolean`、`message:string`。“基本响应”只有这两项。“失败基本”表示业务失败时仅返回这两项。下列 `?` 表示可缺省，未标类型的输入标量是字符串。UID 是数值，query 中按字符串传输。请求体均为 JSON 对象，包含 DELETE 的请求体。

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 调用端及验收用例 |
|---|---|---|---|---|---|
| POST | `/user/registering` | 公开，邮箱验证码、邀请码 | body `email,verificationCode,passwordHash,username,invitationCode,passwordHint?,userNickname?` | 成功加 `UUID,uid,token` 并写 Cookie。邀请码虽在 DTO 标可选，实际须可用。失败基本。 | ✓ 网页 · [TestAccountHTTPMongo](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/account_http_test.go) |
| POST | `/user/login` | 公开，按账户状态二次验证 | body `email,passwordHash,clientOtp?,verificationCode?`。TOTP 用前者，邮箱用后者 | 成功加 `email,uid,token,userDataBootstrapHint,UUID,authenticatorType` 并写 Cookie。类型为 `none/email/totp`。失败可只含基本响应，也可加 `email,passwordHint?` 或 `authenticatorType`。 | ✓ 网页、控制台 · [TestAccountHTTPMongo](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/account_http_test.go) |
| POST | `/user/createTotpAuthenticator` | U | 无 | `isExists:boolean,result?:{otpAuth:string},existsAuthenticatorType?:email/totp`。已启用任一方式时失败且 `isExists:true`，其他失败为 false。 | ✓ 网页 · [TestFactorHTTPFailureShapes](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/http/failure_shapes_test.go)（失败字段） |
| POST | `/user/confirmUserTotpAuthenticator` | U | body `clientOtp,otpAuth` | 成功加 `result:{backupCode:string[],recoveryCode:string}`（5 个 6 位备份码、1 个 24 位恢复码）。失败基本。 | ✓ 网页 · [TestFactorHTTPFailureShapes](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/http/failure_shapes_test.go)（失败字段） |
| DELETE | `/user/deleteTotpAuthenticatorByTotpVerificationCodeController` | U | body `clientOtp,passwordHash` | 基本响应。客户端声明的可选 `isCoolingDown` 在此服务无赋值。 | ✓ 网页 · [TestFactorHTTPFailureShapes](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/http/failure_shapes_test.go)（失败字段） |
| POST | `/user/createEmailAuthenticator` | U | 无 | `isExists:boolean,result?:{email:string,emailLowerCase:string},existsAuthenticatorType?:email/totp`。已启用时失败且返回已有类型。 | ✓ 网页 · [TestFactorHTTPFailureShapes](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/http/failure_shapes_test.go)（失败字段） |
| DELETE | `/user/deleteUserEmailAuthenticator` | U | body `passwordHash,verificationCode` | 基本响应。 | ✓ 网页 · [TestFactorHTTPFailureShapes](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/http/failure_shapes_test.go)（失败字段） |
| GET | `/user/checkUserHave2FAByEmail` | 公开 | query `email` | 见下方“二次验证状态”。找不到用户也可返回失败。 | ✓ 网页 · [TestFactorHTTPFailureShapes](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/http/failure_shapes_test.go)（失败字段） |
| GET | `/user/checkUserHave2FAByUUID` | U | 无 | 二次验证状态。 | ✓ 网页 · [TestFactorHTTPFailureShapes](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/http/failure_shapes_test.go)（失败字段） |
| GET | `/user/existsCheck` | 公开 | query `email` | `exists:boolean`。未注册返回成功和 false，非法参数或数据库错误返回失败和 false。 | ✓ 网页 · [TestAccountHTTPMongo](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/account_http_test.go) |
| POST | `/user/update/email` | U | body `oldEmail,newEmail,passwordHash,changeEmailVerificationCode,changeEmailNewEmailVerificationCode` | 基本响应。成功更新 `email` Cookie。 | ✓ 网页 · [TestAccountHTTPMongo](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/account_http_test.go) |
| POST | `/user/update/info` | U + RBAC | body 为“个人资料”，实际须提供字符串 `username` 以完成标准化 | 成功加 `result`（更新后的资料文档，含 `uid,UUID,isUpdatedAfterReview,editOperatorUUID,editDateTime,createDateTime` 和已存资料字段）。失败基本。 | ✓ 网页 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| POST | `/user/self` | U，可回退 body | body `uuid?,token?` | 成功加 `result:本人资料`，失败基本。触发续写或清理 Cookie。 | ✓ 网页、控制台 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| POST | `/user/getUserBootstrapDataByHintController` | uid + hint，可回退 body | body `uid?:number,userDataBootstrapHint?` | 成功加 `result:初始化资料`。失败基本。 | ✓ 网页 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| GET | `/user/info` | 公开，可选 U | query `uid` | 顶层 `isBlockedByOther,isBlocked,isHidden` 均为布尔。一般成功加 `result:{username?,userNickname?,avatar?,userBannerImage?,signature?,gender?,label?,userCreateDateTime?,roles?:string[],isFollowing:boolean,isSelf:boolean}`。调用方已屏蔽目标时可成功且省略 result。失败也带三个状态。 | ✓ 网页 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| GET | `/user/exists` | 公开 | query `uid` | `exists:boolean`。失败时 false。 | ✓ 网页 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| GET | `/user/check` | I | 无 | `userTokenOk:boolean` 与 success 同为 true 或同为 false。 | ✓ 网页、控制台 · [TestAccountHTTPMongo](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/account_http_test.go) |
| GET | `/user/logout` | U，缺失或失效时幂等成功 | 无 | 基本响应。成功清 Cookie。 | ✓ 网页、控制台 · [TestAccountHTTPMongo](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/account_http_test.go) |
| GET | `/user/avatar/preUpload` | I | 无 | 成功加 `userAvatarUploadSignedUrl,userAvatarFilename`。Go 入口的鉴权失败及签发失败均为基本 JSON 响应。图片服务收到有效期参数 660 秒。 | ✓ 网页 · [TestAvatarImagesContract](../backend/tests/compat/identity_avatar_test.go) |
| POST | `/user/settings` | U，可回退 body | body `uuid?,token?` | 成功加 `userSettings:{uid:number,editDateTime:number,...个人设置}`。失败基本。 | ✓ 网页 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| POST | `/user/settings/update` | I | body 为“个人设置”，至少一项 | 成功响应的 `userSettings` 包含通过字段检查的更新项及 `editDateTime:number`。Go 返回持久化成功的补丁，响应不保证含 `uid`。失败基本。 | ✓ 网页 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| POST | `/user/sendGeneral2FAEmailVerificationCode` | U | body `exclusiveBusinessName,clientLanguage?,mailTemplate?` | “发码状态”另加 `isUsingOtherVerificationMethodOtherThanEmail:boolean`。成功与失败均有状态字段。默认模板 `SendGeneral2FAEmailVerificationCode`。 | ✓ 网页 · [TestFactorHTTPFailureShapes](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/http/failure_shapes_test.go)（失败字段） |
| POST | `/user/sendGeneralEmailVerificationCode` | 公开，可选 U。提供完整凭据时会校验 | body `email,exclusiveBusinessName,clientLanguage?,mailTemplate?` | 发码状态。默认模板 `SendGeneralEmailVerificationCode`。 | ✓ 网页 · [TestFactorHTTPFailureShapes](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/http/failure_shapes_test.go)（失败字段） |
| POST | `/user/createInvitationCode` | I | 无 | `isCoolingDown:boolean,invitationCodeResult?:{creatorUUID,creatorUid:number,isPending:boolean,disabled:boolean,invitationCode,generationDateTime:number,editDateTime:number,createDateTime:number}`。正常冷却时 `success:true,isCoolingDown:true` 且无对象。业务错误时 success 为 false。 | ✓ 网页 · [TestInvitationHTTPMongo](../backend/extensions/domains/identity/invitations/internal/store/mongo/acceptance/invite_http_test.go) |
| GET | `/user/myInvitationCode` | I | 无 | `invitationCodeResult:[{creatorUid:number,invitationCode,generationDateTime:number,isPending:boolean,assignee?:number,usedDateTime?:number}]`，空列表及失败均返回数组。 | ✓ 网页 · [TestInvitationHTTPMongo](../backend/extensions/domains/identity/invitations/internal/store/mongo/acceptance/invite_http_test.go) |
| POST | `/user/checkInvitationCode` | 公开 | body `invitationCode` | `isAvailableInvitationCode:boolean`。已用或无匹配可成功且为 false，查询失败为 false。 | ✓ 网页 · [TestAccountHTTPMongo](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/account_http_test.go) |
| GET | `/user/getUserByInvitationCode` | U + RBAC | query `invitationCode` | 已用邀请码成功加 `userInfoResult:{uid?:number,uuid?:string}`。仍可使用的邀请码或查询失败返回 `userInfoResult:{}`。 | ✓ 无客户端封装 · [TestInvitationHTTPMongo](../backend/extensions/domains/identity/invitations/internal/store/mongo/acceptance/invite_http_test.go) |
| POST | `/user/update/password` | U | body `oldPasswordHash,newPasswordHash,verificationCode`（验证码长 6） | 基本响应。成功轮换 token、hint，之后须重新登录。 | ✓ 网页 · [TestAccountHTTPMongo](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/account_http_test.go) |
| POST | `/user/forgot/password` | 公开，邮箱验证码 | body `email,newPasswordHash,verificationCode`（验证码长 6） | 基本响应。成功轮换 token、hint。 | ✓ 网页 · [TestAccountHTTPMongo](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/account_http_test.go) |
| GET | `/user/checkUsername` | 公开 | query `username` | `isAvailableUsername:boolean`。重名时成功且 false。格式验证有 `success:false,isAvailableUsername:true` 分支，调用方须同时读两项。 | ✓ 网页 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| GET | `/user/blocked/info` | U + RBAC | query `sortBy?,sortOrder?,uid?,page?,pageSize?` | 成功 `result:封禁用户[],totalCount:number`。失败只加 `totalCount:0`。服务接收 uid，但查询未使用该过滤值。 | ✓ 网页、控制台 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| GET | `/user/adminGetUserInfo` | U + RBAC | query `isOnlyShowUserInfoUpdatedAfterReview?,sortBy?,sortOrder?,uid?,page?,pageSize?` | 成功 `result:审核资料[],totalCount:number`。失败只加 `totalCount:0`。仅小写字符串 `true` 启用待审过滤。 | ✓ 网页、控制台 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| POST | `/user/adminEditUserInfo` | U + RBAC | body `uid:number,userInfo:{username,userNickname?,avatar?,userBannerImage?,signature?,userBirthday?,gender?,isUpdatedAfterReview?:boolean}` | 基本响应。固定 TS 控制器调用 `userInfo.username.trim()`，Go 保留缺少用户名时的业务失败。原 DTO 含 `userProfileMarkdown`，此入口不转发。 | ✓ 控制台 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| POST | `/user/approveUserInfo` | U + RBAC | body `UUID`（大写） | 基本响应，成功清除待审标志。 | ✓ 网页 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| POST | `/user/adminClearUserInfo` | U + RBAC | body `uid:number`（正数） | 基本响应。清除公开资料，更新操作员和审核状态。 | ✓ 网页、控制台 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |
| POST | `/user/adminRotationAllUserDataBootstrapHintController` | U + RBAC | 无 | 基本响应。轮换的账户数写入 `message`，没有独立数字字段。 | ✓ 无客户端封装 · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go) |

**字段字典**

- 个人资料的字符串字段为 `username,userNickname,avatar,userBannerImage,signature,gender,userBirthday,userProfileMarkdown`。嵌套字段为 `label:[{id:number,labelName:string}]`、`userLinkedAccounts:[{platformId:string,accountUniqueId:string}]`、`userWebsite:{websiteName:string,websiteUrl:string}`。DTO 中均可缺省。读取按每个接口的实际投影。
- 本人资料可含 `uid:number,uuid,email,userCreateDateTime:number,passwordUpdateDateTime:number,roles:string[],authenticatorType,invitationCode,userDataBootstrapHint,username,userNickname,avatar,userBannerImage,signature,gender,label,userBirthday`。初始化资料可含 `uid:number,uuid,userCreateDateTime:number,passwordUpdateDateTime:number,roles:string[],authenticatorType,userDataBootstrapHint,username,userNickname,avatar,userBannerImage,signature`，另含下列个人设置中的主题、界面、搜索、历史、地区和开发选项，排除 `showCssDoodle` 和三项隐私设置。Web 的初始化调用会读取 `authenticatorType`。
- 个人设置均可缺省。布尔字段为 `enableCookie,coloredSideBar,noSearchRecommendations,noRelatedVideos,noRecentSearch,noViewHistory,openInNewWindow,devMode,showCssDoodle,sharpAppearanceMode,flatAppearanceMode`。字符串字段为 `themeColor,themeColorCustom,wallpaper,currentLocale,timezone,unitSystemType`。`themeType` 为 `light/dark/system`，`dataSaverMode` 为 `standard/limit/preview`。三项隐私设置为 `userWebsitePrivacySetting:string`、`userPrivaryVisibilitiesSetting:[{privaryId,visibilitiesType}]` 和 `userLinkedAccountsVisibilitiesSetting:[{platformId,visibilitiesType}]`。可见性值为 `public/following/private`。保留 `Privary`、`privaryId` 和 `privary.birthday/age/follow/fans/favorites` 的拼写（即 `privary.birthday`、`privary.age`、`privary.follow`、`privary.fans`、`privary.favorites`）。Web 隐私设置页按此读写。
- 封禁用户可含 `uid:number,UUID,email,userCreateDateTime:number,roles:string[],username,userNickname`。审核资料在此基础上可含 `avatar,userBannerImage,signature,gender,userBirthday,invitationCode,isUpdatedAfterReview:boolean,editOperatorUUID,editDateTime:number`，标识为大写 `UUID`。聚合还投影了 `totalCount`，记录中缺失时不产生此键。总数另在顶层。Mongo 投影保留的 `_id` 会随对象发送，完整资料文档还可能含 `__v`，子文档也可能有 `_id`。
- 控制台上述两个列表都传扁平 query。`sortBy` 取 `uid/createDateTime/editDateTime/username/userNickname`，`sortOrder` 取 `ascend/descend`，默认 `uid,ascend,page=1`。审核列表 `pageSize` 限 1–100，缺省 100，`uid=-1` 表示全部。封禁列表缺省 `pageSize=9007199254740991`。审核列表的记录查询先分页再匹配 uid/待审标志，计数按全部匹配文档计算，可出现有总数但本页为空。
- 二次验证状态均含 `have2FA:boolean`，启用时另有 `type:email/totp`，TOTP 分支还可有 `totpCreationDateTime:number`。失败为 `have2FA:false`。发码状态均含布尔 `isCoolingDown,isMaxDailyCreateAttempts,isMaxDailyVerifierAttempts`。业务名必填且不能为 `unknown`，语言缺省为 `zh-Hans-CN`。Web 两个发码 URL 字符串末尾有空格，服务注册路径以表内拼写为准。

证明提供者返回错误时，登录、注册、改密、换邮箱和找回密码沿用各自的失败前缀及固定验证码文案。登录的 `authenticatorType` 继续随相应分支返回。服务端将被拒绝的证明、存储故障和调用超时分别计入请求结果。替换提供者返回的未知错误沿同一公开语义处理。[完整发行替换测试](../backend/tests/arch/testdata/identity-replacement/tests/identityreplacement/failure_test.go)

**账号与验证码的写入边界**

- 注册在同一事务中分配 UID、占用邀请码、写入账号、资料和设置。同一张邀请码并发注册最多产生一个账号。改密、找回和登出会轮换令牌与初始化标识。[TestAccountRegistrationAtomicMongo](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/registration/atomicity_test.go) · [TestUserBrowserLifecycle](../backend/extensions/domains/identity/accounts/internal/store/mongo/acceptance/browser_lifecycle_test.go)
- 确认或移除 TOTP 设备需要有效凭证。确认时验证本次登记的 `otpAuth`，恢复码与备份码一次有效。遇到多条已启用设备记录时拒绝验证。管理员清空资料时为目标生成内部用户名，并在唯一键冲突时有限重试。[TestFactorAuthenticatorLifecycle](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/devices/lifecycle_test.go) · [TestUserProfileMongoRoutes](../backend/extensions/domains/identity/profiles/internal/store/mongo/acceptance/profile_http_test.go)
- 发码先在数据库保留本次验证码，再提交 SMTP 投递。投递失败时按这次预留记录恢复状态。重复请求受冷却和次数限制。成功核销设置 `used=true` 并重置计数，保留用于唯一索引的签发时间。[TestFactorEmailClaimsAndDelivery](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/email/delivery_test.go) · [TestCancelledDeliveryRestoresOnlyItsOwnGeneration](../backend/extensions/domains/identity/verification/internal/store/mongo/acceptance/email/compensation_test.go)

## Video

本节用 `M` 表示 JSON 对象 `{success:boolean,message?:string}`。表内 `M +` 的字段与 `success` 同层。类型后的 `[]` 是数组，字段名后的 `?` 表示可能省略。Cookie 以实际名字列出。

- **分 P 和标签**。请求的 `Part` 为 `{id:number,videoPartTitle:string,link:string}`。`Tag` 为 `{tagId:number,tagNameList:TagLang[]}`，`TagLang` 为 `{lang:string,tagName:[{name:string,isDefault:boolean,isOriginalTagName?:boolean}]}`。`isOriginalTagName` 在 DTO 中必填，存储允许省略。视频中读取的分 P 和标签还可带 `editDateTime:number`，Mongo 子文档可带 `_id:string`。
- **视频列表**。`视频行` 为 `{videoId:number,title:string,image?:string,uploadDate?:number,watchedCount?:number,uploaderId?:number,duration?:number,description?:string}`。`列表` 为 `M + {videosCount:number,videos:视频行[]}`。下表逐行列附加字段。时间戳为 Unix 毫秒，时长为秒。直接返回 Mongo 投影的行还可带 `_id:string`，启用虚拟属性的查询还可带 `id:string`。关键字搜索手工组装行，不返回这两个字段。
- **视频详情**。`屏蔽状态` 为三个顶层布尔值 `isBlocked,isBlockedByOther,isHidden`。`详情` 包含视频行、`_id?,videoPart:Part[],uploaderUUID:string,editDateTime:number,videoCategory:string,copyright:string,videoTagList:Tag[],ensureOriginal:boolean,pushToFeed:boolean,uploaderInfo:{uid:number,username?:string,userNickname?:string,avatar?:string,userBannerImage?:string,signature?:string,isFollowing:boolean,isSelf:boolean}`。有效会话补 `videoUpvoteCount:number,videoDownvoteCount:number,userHasUpvoted:boolean,userHasDownvoted:boolean`。游客响应省略四个投票字段。
- **作者资料投影**。`/video/search/tag` 和 `/video/pending` 使用关联查询，匹配时可输出完整的 `uploaderInfo`。字段为 `UUID,uid,username?,userNickname?,avatar?,userBannerImage?,signature?,gender?,label?[{id,labelName}],userBirthday?,userProfileMarkdown?,userLinkedAccounts?[{platformId,accountUniqueId}],userWebsite?{websiteName,websiteUrl},isUpdatedAfterReview,editOperatorUUID?,editDateTime,createDateTime`，以及数据库生成的 `_id,id?,__v?`。关联缺失时该字段可缺省或为 null。标签搜索组装结果时原始关联对象会覆盖六字段的简化对象，需验收客户端实际依赖的输出范围。

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| POST | `/video/upload` | RBAC 取 uid，uid、token 会话 | JSON `{title:string,videoPart:Part[],image:string,uploaderId:number,duration:number,description?:string,videoCategory:string,copyright:string,originalAuthor?:string,originalLink?:string,pushToFeed:boolean,ensureOriginal:boolean,videoTagList?:Tag[]}`。分 P 非空，分类取 anime、music、otomad、tech、design、game、misc，标签缺省为 []。 | M + `videoId?:number`。新视频待审。提交者与 uploaderId 不同、参数或写入失败时无 videoId。 | [TestVideoManagementMongo](../backend/extensions/domains/video/videos/adapters/mongo/http_moderation_test.go) |
| GET | `/video/home` | 公开，可选 uid、uuid、user-data-bootstrap-hint | 无 | 列表，行另含 `editDateTime,uploader?,uploaderNickname?,isBlockedByOther?`，已审视频经屏蔽过滤，管道先限 100 条再按 uploadDate 降序。失败 0、[]。 | [TestVideoReadHTTPMongo](../backend/extensions/domains/video/videos/adapters/mongo/http_read_test.go) |
| GET | `/video/exists` | 公开 | query `videoId:number` | M + `exist:boolean`。仅已审且匹配一条为 true，不存在、待审、错误均返回 success=false、exist=false。 | [TestVideoReadHTTPMongo](../backend/extensions/domains/video/videos/adapters/mongo/http_read_test.go) |
| GET | `/video` | 公开，可选 uuid、token | query `videoId:number` | M + 屏蔽状态 + `video?:详情`。仅已审视频，主动屏蔽作者时 success=true 且无 video。不存在时 success=false。登录且通过屏蔽检查后记录浏览历史并尝试按日累计播放。 | [TestVideoReadHTTPMongo](../backend/extensions/domains/video/videos/adapters/mongo/http_read_test.go) |
| GET | `/video/user` | 公开，可选 uuid、token | query `uid:number`（作者） | 列表 + 顶层屏蔽状态，行另含 `videoPart,editDateTime`。无作品或主动屏蔽均可成功返回 0、[]，失败也有 0、[] 和屏蔽状态。 | [TestVideoReadHTTPMongo](../backend/extensions/domains/video/videos/adapters/mongo/http_read_test.go) |
| GET | `/video/search` | 公开 | query `keyword:string`，非空 | 列表，行另含 `uploader?:string`。搜索索引按 kvid 去重，再从 Mongo 确认已审，无匹配成功返回 0、[]，搜索失败亦返回 0、[] 但 success=false。 | [TestVideoReadHTTPMongo](../backend/extensions/domains/video/videos/adapters/mongo/http_read_test.go) |
| POST | `/video/search/tag` | 公开 | JSON `{tagId:number[]}`，至少一项 | 列表，行另含 `videoPart,editDateTime,videoCategory,copyright,videoTagList,uploaderInfo?`。须同时含所有指定标签且已审，无结果为成功空列表，非法输入或查询失败为失败空列表。 | [TestVideoReadHTTPMongo](../backend/extensions/domains/video/videos/adapters/mongo/http_read_test.go) |
| POST | `/video/tus` | RBAC 取 uid，uid、token 会话 | 头 `Upload-Length`（字节数）、`Upload-Metadata`（TUS 元数据，缺省空串），无 JSON 请求体 | 成功为 HTTP 200、纯文本 `true`、`Location` 上传地址，控制器设置 `Access-Control-Expose-Headers: Location`。通过 RBAC 后，令牌无效、上游失败或缺少 Location 均返回 HTTP 500、纯文本 `Internal Server Error`。 | [TestVideoTransfers](../backend/extensions/domains/video/videos/adapters/mongo/http_transfer_test.go) |
| GET | `/video/cover/preUpload` | uid、token 会话 | 无 | M + `result?:{signedUrl:string,fileName:string}`。Images 签名有效期为 660 秒。身份校验返回错误或拒绝时，返回原身份校验失败 M，签发器调用零次。签发错误（含上游无有效 URL）返回 204 空正文。 | [TestVideoTransfers](../backend/extensions/domains/video/videos/adapters/mongo/http_transfer_test.go) |
| DELETE | `/video/delete` | RBAC 取 uid，uid、token 会话 | JSON `{videoId:number}`，正数 | M。将视频归档后删除并清理索引，仅删除已公开视频，以 Mongo 事务内锁定的完整 BSON 文档归档。 | [TestVideoManagementMongo](../backend/extensions/domains/video/videos/adapters/mongo/http_moderation_test.go) |
| GET | `/video/pending` | RBAC 取 uid，uid、token 会话 | 无 | 列表，行另含 `videoPart,editDateTime,uploaderInfo?,uploader?:string`（昵称优先）。待审数据按 editDateTime 降序，无待审记录为 success=false、0、[]。 | [TestVideoManagementMongo](../backend/extensions/domains/video/videos/adapters/mongo/http_moderation_test.go) |
| POST | `/video/pending/approved` | RBAC 取 uid，uid、token 会话 | JSON `{videoId:number}`，正数 | M。以视频 ID 作索引文档 ID。先持久预留审核，再同步更新索引，最后在短事务复核会话与修订并设 pendingReview=false。索引不可用、视频不存在或更新失败走业务失败。 | [TestVideoManagementMongo](../backend/extensions/domains/video/videos/adapters/mongo/http_moderation_test.go) |

网页端在请求 TUS 入口时发送会话 Cookie，TUS 元数据含 `name,maxDurationSeconds,expiry`，分片直传后从上传服务的后续响应读 `stream-media-id`。封面文件另发到 `signedUrl`，客户端 60 秒上传超时与签名有效期不同。同一账户同日重复打开视频写一条观看记录，并刷新浏览时间、保留播放锚点。`watchedCount` 保持原值。`duration` 原值读写，DTO 注释标作毫秒，网页历史页按秒展示。

## VideoVote

请求体含正数 videoId。成功计数对应当前方向有效票数。Go 在同一 Mongo 事务内确认会话并更新本方向和反向记录、统计票数，失败保留原业务响应。已生效的本方向、已失效的旧记录和旧 UID 票分别处理。[投票事务](../backend/extensions/domains/video/votes/internal/ballot/change.go)

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| POST | `/video/upvote` | RBAC 取 uuid，uuid、token 会话 | JSON `{videoId:number}` | M + `videoUpvoteCount?:number`，重复有效点赞失败。 | [TestVideoVoteRoutesMongo](../backend/extensions/domains/video/votes/internal/store/mongo/acceptance/routes_test.go) |
| POST | `/video/downvote` | RBAC 取 uuid，uuid、token 会话 | JSON `{videoId:number}` | M + `videoDownvoteCount?:number`，重复有效点踩失败。 | [TestVideoVoteRoutesMongo](../backend/extensions/domains/video/votes/internal/store/mongo/acceptance/routes_test.go) |
| DELETE | `/video/upvote/cancel` | RBAC 取 uuid，uuid、token 会话 | JSON `{videoId:number}` | M + `videoUpvoteCount?:number`，无有效点赞失败。 | [TestVideoVoteRoutesMongo](../backend/extensions/domains/video/votes/internal/store/mongo/acceptance/routes_test.go) |
| DELETE | `/video/downvote/cancel` | RBAC 取 uuid，uuid、token 会话 | JSON `{videoId:number}` | M + `videoDownvoteCount?:number`，无有效点踩失败。 | [TestVideoVoteRoutesMongo](../backend/extensions/domains/video/votes/internal/store/mongo/acceptance/routes_test.go) |

## VideoTag

标签名、语言和列表均须非空。创建接口回显请求中的名字，检索接口直接返回 Mongo 投影，标签和嵌套名字上可能有 `_id`。网页端以 `tagName` 作为搜索查询键，以数组 `tagId` 调用 POST 查询。

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| POST | `/video/tag/create` | RBAC 取 uid，uid、token 会话 | JSON `{tagNameList:TagLang[]}` | M + `result?:Tag`。编号由服务生成，输入、认证、取号或写入失败时省略 result。 | [TestVideoTagRoutesMongo](../backend/extensions/domains/video/tags/internal/store/mongo/acceptance/routes_test.go) |
| GET | `/video/tag/search` | 公开 | query `tagName:string`，非空 | M + `result?:Tag[]`。对各语言名称作忽略大小写的正则匹配，无命中成功返回 []，出错省略 result。 | [TestVideoTagRoutesMongo](../backend/extensions/domains/video/tags/internal/store/mongo/acceptance/routes_test.go) |
| POST | `/video/tag/get` | 公开 | JSON `{tagId:number[]}`，非空 | M + `result?:Tag[]`。匹配任一 ID，无命中为 []，非法输入或错误省略 result。 | [TestVideoTagRoutesMongo](../backend/extensions/domains/video/tags/internal/store/mongo/acceptance/routes_test.go) |

## VideoComment

- `评论` 共用 `{_id:string,commentRoute:string,videoId:number,UUID:string,uid:number,emitTime:number,text:string,isUpvote:boolean,isDownvote:boolean,upvoteCount:number,downvoteCount:number,commentIndex:number,subCommentsCount:number,editDateTime:number,userInfo?:{username?:string,userNickname?:string,avatar?:string,signature?:string,gender?:string}}`。发布回包的 `userInfo` 可另含 `userBannerImage`。
- 发布回包另有 `subComments:[{commentRoute:string,upvoteCount:string,commentIndex:number}]`，新评论为 []。列表的投影省略该数组和用户横幅，另有 `isBlockedByOther?:boolean`，以及仅当存量文档有值时才出现的 `content?`。正文键为 `text`。
- 评论投票请求中的 `id` 是评论的 24 位十六进制 Mongo `_id` 字符串，`videoId` 是正的 JSON 安全整数。删除使用 `commentRoute`（例如 `13.10`）。网页端将这两类参数分别放在相应 DELETE 的 JSON 请求体。

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| POST | `/video/comment/emit` | RBAC 取 uuid，uuid、token 会话 | JSON `{videoId:number,text:string}`，非空且长度小于 20000（JS UTF-16 码元） | M + `videoComment?:评论`。与作者存在任一方向屏蔽、取楼层或写入失败均省略 videoComment。 | [TestVideoDiscussionHTTPMongo](../backend/extensions/domains/video/comments/internal/store/mongo/acceptance/discussion_test.go) |
| GET | `/video/comment` | 公开，可选 uid、uuid、token，同时给出 uuid 和非空 token 时验证失败即返回失败 | query `videoId:number,page?:number,pageSize?:number`，page 默认 1，仅在两者均为正时分页 | M + `{videoCommentCount?:number,videoCommentList:评论[]}`。按 commentIndex 升序，总数经相同屏蔽过滤。成功且无结果时列表为 []，聚合无计数行会省略 videoCommentCount，失败明确返回 0、[]。 | [TestVideoDiscussionHTTPMongo](../backend/extensions/domains/video/comments/internal/store/mongo/acceptance/discussion_test.go) |
| POST | `/video/comment/upvote` | uid、token 会话 | JSON `{videoId:number,id:string}` | M。点赞，撤销反向票，已有有效点赞时 success=false。 | [TestVideoDiscussionHTTPMongo](../backend/extensions/domains/video/comments/internal/store/mongo/acceptance/discussion_test.go) |
| POST | `/video/comment/downvote` | uid、token 会话 | JSON `{videoId:number,id:string}` | M。点踩，撤销反向票，已有有效点踩时 success=false。 | [TestVideoDiscussionHTTPMongo](../backend/extensions/domains/video/comments/internal/store/mongo/acceptance/discussion_test.go) |
| DELETE | `/video/comment/upvote/cancel` | uid、token 会话 | JSON `{videoId:number,id:string}` | M。无有效点赞、参数或认证错误返回 success=false。 | [TestVideoDiscussionHTTPMongo](../backend/extensions/domains/video/comments/internal/store/mongo/acceptance/discussion_test.go) |
| DELETE | `/video/comment/downvote/cancel` | uid、token 会话 | JSON `{videoId:number,id:string}` | M。无有效点踩、参数或认证错误返回 success=false。 | [TestVideoDiscussionHTTPMongo](../backend/extensions/domains/video/comments/internal/store/mongo/acceptance/discussion_test.go) |
| DELETE | `/video/comment/deleteSelfComment` | uid、token 会话，校验评论作者 | JSON `{videoId:number,commentRoute:string}` | M。匹配失败、非本人或归档/删除失败返回 success=false。 | [TestVideoDiscussionHTTPMongo](../backend/extensions/domains/video/comments/internal/store/mongo/acceptance/discussion_test.go) |
| DELETE | `/video/comment/adminDeleteComment` | RBAC 取 uid，uid、token 会话 | JSON `{videoId:number,commentRoute:string}` | M。匹配失败或归档/删除失败返回 success=false。 | [TestVideoDiscussionHTTPMongo](../backend/extensions/domains/video/comments/internal/store/mongo/acceptance/discussion_test.go) |

## Danmaku

`弹幕` 为 `{videoId:number,time:number,text:string,color:string,fontSize:string,mode:string,enableRainbow:boolean}`。time 是可含小数的播放秒数，允许 0，color 为不带井号的 3、4、6 或 8 位十六进制，fontSize 取 small、medium、large，mode 取 ltr、rtl、top、bottom。字段名为 `fontSize`。发布要求显式给出 enableRainbow，可传 false。

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| POST | `/video/danmaku/emit` | RBAC 取 uuid，uuid、token 会话 | JSON 弹幕，全部字段必填 | M + `danmaku?:弹幕`，成功回显输入。参数、会话、屏蔽或存储错误可返回失败。Go 将插入错误映射为业务失败；旧 Koa 服务有落空返回路径。 | [TestDanmakuHTTPMongo](../backend/extensions/domains/video/danmaku/internal/store/mongo/acceptance/danmaku_test.go) |
| GET | `/video/danmaku` | 公开，可选 uid、uuid、user-data-bootstrap-hint | query `videoId:number` | M + `danmaku?:弹幕[]`，每条另含 `_id:string,uid:number,UUID:string,uuid:string,editDateTime:number,isBlockedByOther?:boolean`。按 editDateTime 升序，未知字号映射到 medium。无数据成功返回 []，查询失败无 danmaku。 | [TestDanmakuHTTPMongo](../backend/extensions/domains/video/danmaku/internal/store/mongo/acceptance/danmaku_test.go) |

## Feed

`会话` 表示 Cookie 中的 `uuid + token`。分组的 `uidList` 输入使用正整数 UID，服务查询后在 MongoDB 保存 UUID。接口输出 `uuidList` 为字符串数组。

- **分组**：`{feedGroupUuid,feedGroupName,feedGroupCreatorUuid,uuidList:string[],customCover?,editDateTime,createDateTime}`。名称、UUID、封面是字符串，两个时间为毫秒数。列表来自投影。写入回传完整文档时还可含 `isUpdatedAfterReview:boolean` 和 MongoDB 元数据。
- **动态视频**：`{videoId,title,image,uploadDate,watchedCount,uploaderId,duration,description?,editDateTime,uploader?,uploaderNickname?}`，计数、ID、时长和时间为数字。只取 `pendingReview:false`。当前先分页、再在当页按 `uploadDate` 降序排列。
- **关注列表项**：`{uid?,username?,userNickname?,avatar?,followingCreateTime}`。前四项来自用户资料左连接。两种列表都返回毫秒时间 `followingCreateTime`，粉丝列表的投影未生成 DTO 声明的 `isFollowing`。两种列表按关注时间倒序。

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| POST | `/feed/following` | RBAC 发起者与目标，且发起者会话 | body `followingUid:number` | 基本响应。禁止关注自己。目标不存在或已关注时失败。 | [TestFeedRelationsAndPrivacyMongo](../backend/extensions/domains/community/relationships/internal/store/mongo/acceptance/relations_privacy_test.go) |
| POST | `/feed/unfollowing` | 会话 | body `unfollowingUid:number` | 基本响应。查到唯一关注关系后写取消记录、删除原关系，否则失败。 | [TestFeedRelationsAndPrivacyMongo](../backend/extensions/domains/community/relationships/internal/store/mongo/acceptance/relations_privacy_test.go) |
| POST | `/feed/createFeedGroup` | RBAC + 会话 | body `feedGroupName:string, withUidList?:number[]=[], withCustomCoverUrl?:string=""` | 基本响应 + `tooManyUidInOnce:boolean`。单次超过 50 为 true。成功不返回分组 ID。 | [TestFeedGroupRoutesMongo](../backend/extensions/domains/community/feedgroups/internal/store/mongo/acceptance/routes_test.go) |
| POST | `/feed/addNewUid2FeedGroup` | RBAC + 会话，分组创建者 | body `feedGroupUuid:string, uidList?:number[]=[]` | 基本响应 + `tooManyUidInOnce,isOverload` 两个布尔值，成功附 `feedGroupResult:分组`。一次超过 50、去重后超过 10000 分别置对应标志。 | [TestFeedGroupRoutesMongo](../backend/extensions/domains/community/feedgroups/internal/store/mongo/acceptance/routes_test.go) |
| POST | `/feed/removeUidFromFeedGroup` | 会话，分组创建者 | body `feedGroupUuid:string, uidList?:number[]=[]` | 基本响应 + `tooManyUidInOnce:boolean`，成功附 `feedGroupResult:分组`。一次超过 50 或 UID 无效会失败。 | [TestFeedGroupRoutesMongo](../backend/extensions/domains/community/feedgroups/internal/store/mongo/acceptance/routes_test.go) |
| DELETE | `/feed/deleteFeedGroup` | 会话，按创建者匹配 | body `feedGroupUuid:string` | 基本响应。数据库删除命令成功即可返回成功，未检查删除数量。 | [TestFeedGroupRoutesMongo](../backend/extensions/domains/community/feedgroups/internal/store/mongo/acceptance/routes_test.go) |
| GET | `/feed/getFeedGroupCoverUploadSignedUrl` | 会话 | 无 | 基本响应，成功附 `result:{fileName:string,signedUrl:string}`。签发时限 660 秒。签发器返回空值时可为 204 空正文。 | [TestFeedGroupRoutesMongo](../backend/extensions/domains/community/feedgroups/internal/store/mongo/acceptance/routes_test.go) |
| POST | `/feed/createOrEditFeedGroupInfo` | RBAC + 会话，按创建者匹配 | body `feedGroupUuid:string, feedGroupName?:string="", feedGroupCustomCoverUrl?:string=""` | 基本响应，成功附 `feedGroupResult:分组`。缺省的名称及封面也会参与更新，成功后 `isUpdatedAfterReview=true`。 | [TestFeedGroupRoutesMongo](../backend/extensions/domains/community/feedgroups/internal/store/mongo/acceptance/routes_test.go) |
| POST | `/feed/administratorApproveFeedGroupInfoChange` | RBAC + 会话 | body `feedGroupUuid:string` | 基本响应。审核写入 `isUpdatedAfterReview=false` 后，成功路径也返回 `success:false` 和审核成功消息。 | [TestFeedGroupRoutesMongo](../backend/extensions/domains/community/feedgroups/internal/store/mongo/acceptance/routes_test.go) |
| DELETE | `/feed/administratorDeleteFeedGroup` | RBAC + 会话 | body `feedGroupUuid:string` | 基本响应。删除命令成功的分支同样返回 `success:false` 和审核成功消息。 | [TestFeedGroupRoutesMongo](../backend/extensions/domains/community/feedgroups/internal/store/mongo/acceptance/routes_test.go) |
| GET | `/feed/getFeedGroupList` | 会话 | 无 | 基本响应，成功附 `result:分组[]`，仅含本人创建的分组，可为空数组。 | [TestFeedGroupRoutesMongo](../backend/extensions/domains/community/feedgroups/internal/store/mongo/acceptance/routes_test.go) |
| GET | `/feed/getFeedContent` | 会话，指定分组按创建者匹配 | query `feedGroupUuid?:string, page?=1,pageSize?` | 基本响应 + `isLonely`。有数据时为 `false` 并附 `result:{count:number,content:动态视频[]}`。空关注或空分组分别为 `{noFollowing:true}` 或 `{noUserInFeedGroup:true}`，成功附 `{count:0,content:[]}`。查询失败也可能带对应原因，省略 `result`。 | [TestFeedContentAndAuthorProjection](../backend/extensions/domains/community/feed/internal/store/mongo/acceptance/content_test.go) |
| GET | `/feed/stats` | 公开 | query `targetUid:正整数` | 基本响应，成功附 `followingCount:number,followerCount:number`，无关系计 0。目标不存在时失败。 | [TestFeedRelationsAndPrivacyMongo](../backend/extensions/domains/community/relationships/internal/store/mongo/acceptance/relations_privacy_test.go) |
| GET | `/feed/following/list` | 按目标 `privacy.follow` 和查看者身份判定 | query `targetUid:正整数,page:正整数,pageSize?` | 基本响应，成功附 `totalCount:number,result:关注列表项[]`。目标不存在、无查看权限或页码无效时失败。 | [TestFeedRelationsAndPrivacyMongo](../backend/extensions/domains/community/relationships/internal/store/mongo/acceptance/relations_privacy_test.go) |
| GET | `/feed/follower/list` | 按目标 `privacy.fans` 和查看者身份判定 | query `targetUid:正整数,page:正整数,pageSize?` | 基本响应，成功附 `totalCount:number,result:关注列表项[]`。目标不存在、无查看权限或页码无效时失败。 | [TestFeedRelationsAndPrivacyMongo](../backend/extensions/domains/community/relationships/internal/store/mongo/acceptance/relations_privacy_test.go) |

关注与粉丝列表分别读取 `userPrivaryVisibilitiesSetting` 中的 `privacy.follow`、`privacy.fans`。本人可见，缺设置或 `public` 时公开，`private` 限本人，`following` 限已关注目标的查看者。查看者须通过 Cookie 会话验证才能取得本人或已关注身份。识别同一设置的 `privary.*` 和 `privacy.*` 两种存量拼写，两者冲突时取限制较严的一项。两种列表均要求正页码，客户端应显式传 `page=1`。动态内容的 `page=0` 通过用例前置校验，有作者可查时由存储入口的 `feedOffset` 拒绝并返回业务失败。

## Block

以下写操作都校验 `uuid + token`。`block` 表示屏蔽，`hide` 表示仅隐藏。列表中两类记录的 `value` 为目标 UUID，`tag` 的 `value` 是标签 ID 的十进制字符串，`keyword` 和 `regex` 为原文本。移除操作先读取当前记录，再归档并删除。未找到当前记录时返回失败。

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 调用端及验收用例 |
|---|---|---|---|---|---|
| POST | `/block/user` | 会话 | body `blockUid:number` | 基本响应。不能屏蔽自己。目标、重复记录或容量校验失败返回失败。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |
| POST | `/block/hideuser` | 会话 | body `hideUid:number` | 基本响应。不能隐藏自己。重复隐藏失败。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |
| POST | `/block/tag` | 会话 | body `tagId:number` | 基本响应。重复和超量失败。新增时仅校验 ID 并转为字符串。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |
| POST | `/block/keyword` | 会话 | body `blockKeyword:string` | 基本响应。空白、字符校验、长度超过 30、表达式安全检查或重复等条件导致失败。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |
| POST | `/block/regex` | 会话 | body `blockRegex:string` | 基本响应 + `unsafeRegex:boolean`。语法错误、空白、超过 30 等为 false。安全性检查拒绝时为 true。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |
| DELETE | `/block/delete/user` | 会话 | body `blockUid:number` | 基本响应。只移除本人的屏蔽记录。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |
| DELETE | `/block/delete/hideuser` | 会话 | body `hideUid:number` | 基本响应。只移除本人的隐藏记录。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |
| DELETE | `/block/delete/tag` | 会话 | body `tagId:number` | 基本响应。按字符串形式的标签 ID 匹配。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |
| DELETE | `/block/delete/keyword` | 会话 | body `blockKeyword:string` | 基本响应。按关键词原值匹配。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |
| DELETE | `/block/delete/regex` | 会话 | body `blockRegex:string` | 基本响应。按表达式原值匹配，无单独的 `flag` 参数或 `unsafeRegex` 响应键。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |
| GET | `/block/list` | 会话 | query `type:string, page?=1,pageSize?`。类型为 `hide,block,keyword,tag,regex` 之一 | 基本响应，成功附 `result:屏蔽项[]`、可省略的 `blocklistCount:number`。空集合计数字段可能缺失。缺登录信息、令牌无效或前置校验失败可返回 `blocklistCount:-1`，类型或查询错误可省略计数。 | ✓ 网页 · [TestBlockSettingsRoutesMongo](../backend/extensions/domains/community/blocking/internal/store/mongo/acceptance/settings_routes_test.go) |

屏蔽项为 `{type:string,value:string,createDateTime:number}`。`block/hide` 左连接补充 `uid?:number,username?,userNickname?,avatar?`。`tag` 左连接补充 `tag?:{tagId:number,tagNameList:[{lang,tagName:[{name,isDefault:boolean,isOriginalTagName?:boolean}]}],editDateTime:number}`。关联未命中仍保留记录。列表按创建时间倒序。显式非正页码会跳过限制，不等价于省略页码。新增前判断已有数量是否**大于**阈值，`block/hide` 各 500、`keyword` 200、`tag` 100、`regex` 3，等于阈值时仍可新增一项。

## BrowsingHistory

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| POST | `/history/merge` | Cookie `uuid + token`，且 body.uuid 必须等于 Cookie uuid | body `uuid:string,category:string,id:string,anchor?:string`，省略 anchor 写 `null`。category 取 `video,photo,comment` | 基本响应，成功附更新后文档 `result:{UUID,uid,category,id,anchor,lastUpdateDateTime,editDateTime,…}`。按 `UUID + uid + category + id` 合并。所有者不符、令牌无效或 UID 无法解析时失败。 | [TestHistoryAnchorAndFilter](../backend/extensions/domains/library/history/internal/store/mongo/acceptance/history_test.go) |
| GET | `/history/filter` | Cookie `uid + token` | query `videoTitle?:string`，最多 200 字符 | 基本响应，成功附 `result:[{uid,category,id,anchor?,videoId,title,image,uploadDate,watchedCount,uploader,uploaderId,duration,description?,lastUpdateDateTime}]`，无记录为 `[]`。只查视频，标题忽略大小写，关联不到视频或作者的行被排除。 | [TestHistoryAnchorAndFilter](../backend/extensions/domains/library/history/internal/store/mongo/acceptance/history_test.go) |

写接口的请求键为小写 `uuid`，返回文档保留大写 `UUID`，`id` 是字符串。读接口输出 `id` 为数字，`uploader` 为作者名，结果依 `lastUpdateDateTime` 降序排列。记录中的 `anchor` 可为字符串或 `null`。网页端在 SSR 转发请求的 Cookie，并将 `videoTitle` 置于查询串。

## Favorites

收藏夹投影为 `{favoritesId:number,creator:number,editor?:number[],favoritesTitle:string,favoritesBio?:string,favoritesCover?:string,favoritesVisibility:number,favoritesCreateDateTime:number}`。可见性约定为 1 公开、0 仅关注者、−1 私有。创建时的显式业务校验只检查标题。

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| POST | `/favorites/create` | Cookie `uid + token` | body `favoritesTitle:string,favoritesBio?:string,favoritesCover?:string,favoritesVisibility?:number=-1` | 基本响应，成功附 `result:收藏夹`，含 `editor:[]` 及完整文档的 `createDateTime,editDateTime`。标题非空且长度小于 200。认证、校验或写库失败时省略结果。 | [TestFavoritesOwnershipAndSequence](../backend/extensions/domains/library/favorites/internal/store/mongo/acceptance/folders_test.go) |
| GET | `/favorites` | Cookie `uid + token` | 无 | 基本响应，成功附 `result:收藏夹[]`，按 `creator=uid` 查询，空列表为 `[]`。 | [TestFavoritesOwnershipAndSequence](../backend/extensions/domains/library/favorites/internal/store/mongo/acceptance/folders_test.go) |

## RBAC

路径记录为 `{apiPathUuid,apiPath,apiPathType?,apiPathColor?,apiPathDescription?,creatorUuid,lastEditorUuid,createDateTime,editDateTime}`。角色为 `{roleUuid,roleName,roleType?,roleColor?,roleDescription?,apiPathPermissions:string[],creatorUuid,lastEditorUuid,createDateTime,editDateTime}`。时间为毫秒数，标识、颜色和描述为字符串。`isAssignedOnce` 是某路径已分配给至少一个角色的布尔标志。

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| POST | `/rbac/createRbacApiPath` | RBAC + 会话 | body `apiPath:string,apiPathType?:string,apiPathColor?:string,apiPathDescription?:string` | 基本响应，成功附 `result:路径记录` 及其 `isAssignedOnce:false`。颜色格式为 `#RRGGBBAA`，路径唯一。 | [TestRBACRoutesAndContracts](../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) |
| DELETE | `/rbac/deleteRbacApiPath` | RBAC + 会话 | body `apiPath:string` | 基本响应 + `isAssigned:boolean`。仍有角色引用时拒绝并返回 true，其他业务失败及成功时 false。 | [TestRBACRoutesAndContracts](../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) |
| GET | `/rbac/getRbacApiPath` | RBAC + 会话 | query `page:正整数,pageSize?,apiPath?,apiPathType?,apiPathColor?,apiPathDescription?` | 基本响应，成功附 `count:number,result:[路径记录含 isAssignedOnce]`。查询失败省略结果。零匹配的实际边界见下。 | [TestRBACRoutesAndContracts](../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) |
| POST | `/rbac/createRbacRole` | RBAC + 会话 | body `roleName:string,roleType?:string,roleColor?:string,roleDescription?:string` | 基本响应，成功附 `result:角色`，初始路径列表为空。角色名唯一。 | [TestRBACRoutesAndContracts](../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) |
| DELETE | `/rbac/deleteRbacRole` | RBAC + 会话 | body `roleName:string` | 基本响应。按角色名删除，未检查删除数量，未联动清理用户角色数组。 | [TestRBACRoutesAndContracts](../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) |
| GET | `/rbac/getRbacRole` | RBAC + 会话 | query `page:正整数,pageSize?,roleName?,roleType?,roleColor?,roleDescription?` | 基本响应，成功附 `count:number,result:[角色含 apiPathList:路径记录[]]`。联表中的路径记录未经 `isAssignedOnce` 计算。 | [TestRBACRoutesAndContracts](../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) |
| POST | `/rbac/updateApiPathPermissionsForRole` | RBAC + 会话 | body `roleName:string,apiPathPermissions?:string[]=[]` | 基本响应，成功附 `result:角色`。按字符串去重，任何路径不存在即失败。空数组清空权限。 | [TestRBACRoutesAndContracts](../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) |
| POST | `/rbac/adminUpdateUserRole` | RBAC + 会话 | body `uuid:string` 或 `uid:number`，另有 `newRoles?:string[]=[]`。两者都有时优先非空 uuid | 基本响应。按角色名去重并替换整个列表，角色不存在时失败。 | [TestRBACRoutesAndContracts](../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) |
| GET | `/rbac/adminGetUserRolesByUid` | RBAC + 会话 | query `uid:number` | 基本响应，成功附 `result:{uid:number,uuid:string,username?,userNickname?,avatar?,roles:角色[]}`。查不到用户资料时失败。 | [TestRBACRoutesAndContracts](../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) |

控制台将查询条件和分页展开为平级 query，DELETE 发送 JSON body。两个分页查询以各筛选条件作忽略大小写的 AND 匹配。缺 `page` 时 Go 的 `listResult` 在访问存储前返回业务失败。`listRBAC` 先执行 `CountDocuments`，零匹配返回 `mongo.ErrNoDocuments`，接口同样返回业务失败。

## ConsoleSecret

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| GET | `/secret/getStgEnvBackEndSecret` | RBAC + 会话。运行环境限 dev/prod | 无 | 成功 `{success:true,message,result:{envs:对象}}`，DTO 约定 `envs` 为字符串键值映射。环境、凭据、读取或解析失败为 `{success:false,message,result:{}}`。权限拦截另走文本响应。 | [TestSecretProviderPort](../backend/extensions/domains/site/stagingsecrets/internal/http/read_test.go) |

## HelloWorld

| 方法 | 路径 | 鉴权 | 输入 | 输出及失败 | 验收用例 |
|---|---|---|---|---|---|
| GET | `/` | 公开 | query `something?:string` | `text/plain`。严格等于 `Beautiful` 时为 `Hello Beautiful World`，其他值以及省略时为 `Hello World`。 | [TestGreeting](../backend/extensions/domains/site/greeting/internal/http_test.go) |
| GET | `/02/koa/hello` | 公开 | query `something?:string` | 与根路径相同的纯文本响应，HTTP 200。 | [TestGreeting](../backend/extensions/domains/site/greeting/internal/http_test.go) |

## 客户端调用核对

| 已注册的方法与路径 | Web 封装 | 控制台封装 | 两者共有 | 至少一方引用 | 两端均未见引用 |
|---|---:|---:|---:|---:|---:|
| 107 | 73 | 18 | 8 | 83 | 24 |

按客户端 API 封装静态展开基址和查询串，合并相同的 HTTP 方法与路径。计入 `GET /video`、`GET /video/comment`、`GET /video/danmaku` 等直接使用模块基址的调用、显式指定方法的 `$fetch`，以及 TUS 创建上传的 `POST /video/tus`。上传目的地的后续请求属于云服务。两个发码封装的 URL 末尾有空格，按浏览器解析后的路径计数。这些数量表示源码引用，线上流量及各入口执行频次未经测量。

- 两端共有的 8 项为 User 的登录、本人资料、令牌校验、登出、审核资料列表、封禁用户列表、清空资料，以及 RBAC 的用户角色更新。
- 两端均未见引用的 24 项为 HelloWorld 两条、按邀请码查用户与全量轮换初始化标识两条、VideoVote 全部四条、`POST /history/merge`、Favorites 全部两条，以及 Feed 除关注和取关外的 13 条（分组管理、列表、动态及关注统计）。这 24 项全部计入后端验收基数。
- Web 的屏蔽列表封装把响应断言成视频评论列表，但设置页实际读取 `blocklistCount` 和 `result`。按屏蔽清单序列化，否则分页会消失。
- 控制台审核页调用 `POST /user/adminEditUserInfo` 时实际只传 `{uid,userInfo:{isUpdatedAfterReview:false}}`，符合其可选字段声明。原控制器调用 `username.trim()`，Go 的对应分支保留缺 username 时的业务失败。仅提交审核标志时保持业务失败响应，资料和审核状态均保持原值。

## MongoDB 数据契约

固定 TS 服务的 14 个 Mongoose Schema 文件定义 30 个集合。左列为模型名，箭头右侧为 Go 驱动应使用的物理集合名，按 Mongoose 8.17.1 复数规则核对。索引栏列出历史模型声明。当前 Go 启动的 12 个准备项另见[准备顺序](architecture-upgrade/01-current-state/routes-and-setups.md#mongo-启动准备)，例如历史 logs 集合并非当前 slog 日志输出。线上实际索引需要通过部署库核对。除序列表外，顶层 `_id` 是默认 ObjectId，文档可能带版本键 `__v`，嵌套数组文档也可能带 `_id`。

字段名后 `?` 表示模型允许缺省，`=值` 表示模型显式默认。数值对应 Mongoose Number，读现存 BSON 时应接受实际数值类型，业务时间戳通常为 Unix 毫秒。数组由 `[]` 标记，Mongoose 数组默认可为空。BSON 必填性与某个 HTTP 响应投影是否包含该字段分别约定。

| 模型 → 物理集合 | BSON 字段（按类型） | 声明的索引（另有主键） |
|---|---|---|
| `user-auth` → `user-auths` | 字符串 `UUID, email, emailLowerCase, passwordHashHash, token, userDataBootstrapHint, passwordHint?, authenticatorType`<br>数值 `uid, passwordUpdateDateTime, userCreateDateTime, editDateTime`<br>字符串[] `roles` | 唯一 `UUID`, `uid`, `email`, `emailLowerCase`, `token` |
| `user-info` → `user-infos` | 字符串 `UUID, username?, userNickname?, avatar?, userBannerImage?, signature?, gender?, userBirthday?, userProfileMarkdown?, editOperatorUUID?`<br>数值 `uid, editDateTime, createDateTime`<br>用户标签[] `label?`<br>外链账号[] `userLinkedAccounts?`<br>用户网站 `userWebsite?`<br>布尔 `isUpdatedAfterReview` | 唯一 `UUID`, `uid`, `username` |
| `user-setting` → `user-settings` | 字符串 `UUID, themeType?, themeColor?, themeColorCustom?, wallpaper?, dataSaverMode?, currentLocale?, timezone?, unitSystemType?, userWebsitePrivacySetting?`<br>数值 `uid, editDateTime, createDateTime`<br>布尔 `enableCookie?, coloredSideBar?, noSearchRecommendations?, noRelatedVideos?, noRecentSearch?, noViewHistory?, openInNewWindow?, devMode?, showCssDoodle?, sharpAppearanceMode?, flatAppearanceMode?`<br>资料可见性[] `userPrivaryVisibilitiesSetting?`<br>外链可见性[] `userLinkedAccountsVisibilitiesSetting?` | 唯一 `UUID`, `uid` |
| `user-invitation-code` → `user-invitation-codes` | 字符串 `creatorUUID, invitationCode, assigneeUUID?`<br>数值 `creatorUid, generationDateTime, assignee?, usedDateTime?, editDateTime, createDateTime`<br>布尔 `isPending, disabled` | 唯一 `invitationCode` |
| `user-totp-authenticator` → `user-totp-authenticators` | 字符串 `UUID, secret?, recoveryCodeHash?, otpAuth?`<br>布尔 `enabled=false`<br>字符串[] `backupCodeHash?`<br>数值 `attempts?, lastAttemptTime?, createDateTime, editDateTime` | 唯一 `otpAuth`<br>复合唯一 `(UUID, secret)` |
| `general-2fa-email-verification-code` → `general-2fa-email-verification-codes` | 字符串 `uuid, exclusive, verificationCode, createdBy, editedBy`<br>数值 `verificationCreatedDate, totalCreateTimesToday, totalVerifierTimesToday, lastVerifierAttemptDate?, createdDateTime, editedDateTime`<br>布尔 `used` | 唯一 `uuid`, `verificationCreatedDate` |
| `general-email-verification-code` → `general-email-verification-codes` | 字符串 `email, emailLowerCase, exclusive, verificationCode, createdBy, editedBy`<br>数值 `verificationCreatedDate, totalCreateTimesToday, totalVerifierTimesToday, lastVerifierAttemptDate?, createdDateTime, editedDateTime`<br>布尔 `used` | 唯一 `email`, `emailLowerCase`, `verificationCreatedDate` |
| `blocklist` → `blocklists` | 字符串 `type, value, operatorUUID`<br>数值 `operatorUid, createDateTime` | 普通 `createDateTime`。Go 服务还为按用户取规则和反向屏蔽查询建立非唯一索引 `(operatorUUID, type, value)`。 |
| `unblocklist` → `unblocklists` | 继承 `blocklists` 字段<br>字符串 `_operatorUUID_`<br>数值 `_operatorUid_, createDateTime` | — |
| `video` → `videos` | 数值 `videoId, uploadDate, watchedCount, uploaderId, duration, editDateTime`<br>字符串 `title, image, uploaderUUID, description?, videoCategory, copyright, originalAuthor?, originalLink?`<br>分P[] `videoPart`<br>布尔 `pushToFeed, ensureOriginal, pendingReview`<br>视频标签[] `videoTagList` | 唯一 `videoId` |
| `removed-video` → `removed-videos` | 继承 `videos` 字段<br>字符串 `_operatorUUID_`<br>数值 `_operatorUid_` | 唯一 `videoId` |
| `video-watch-record` → `video-watch-records` | 字符串 `UUID, createBy, editBy`<br>数值 `uid, videoId, watchDateTime, createDateTime, editDateTime` | 普通 `UUID`, `uid`, `videoId`, `watchDateTime`<br>复合唯一 `(UUID, videoId, watchDate)` |
| `video-tag` → `video-tags` | 数值 `tagId, editDateTime`<br>语言标签名[] `tagNameList` | 唯一 `tagId`<br>嵌套唯一 `tagNameList.tagName.name` |
| `video-upvote` → `video-upvotes` | 数值 `videoId, uid, upvoteTime, editDateTime`<br>字符串 `UUID`<br>布尔 `invalidFlag=false` | 普通 `videoId`, `UUID`<br>复合唯一 `(videoId, UUID)` |
| `video-downvote` → `video-downvotes` | 数值 `videoId, uid, downvoteTime, editDateTime`<br>字符串 `UUID`<br>布尔 `invalidFlag=false` | 普通 `videoId`, `UUID`<br>复合唯一 `(videoId, UUID)` |
| `video-comment` → `video-comments` | 字符串 `commentRoute, UUID, text`<br>数值 `videoId, uid, emitTime, upvoteCount=0, downvoteCount=0, voteRevision?, commentIndex, subCommentsCount, editDateTime`<br>子评论引用[] `subComments?` | 唯一 `commentRoute` |
| `removed-video-comment` → `removed-video-comments` | 继承 `video-comments` 字段<br>字符串 `_operatorUUID_`<br>数值 `_operatorUid_` | 唯一 `commentRoute` |
| `video-comment-upvote` → `video-comment-upvotes` | 数值 `videoId, uid, editDateTime`<br>字符串 `commentId, UUID`<br>布尔 `invalidFlag, deleteFlag` | — |
| `video-comment-downvote` → `video-comment-downvotes` | 数值 `videoId, uid, editDateTime`<br>字符串 `commentId, UUID`<br>布尔 `invalidFlag, deleteFlag` | — |
| `danmaku` → `danmakus` | 数值 `videoId, uid, time, editDateTime`<br>字符串 `UUID, text, color, fontSize=medium, mode=rtl`<br>布尔 `enableRainbow?=false` | — |
| `following` → `followings` | 字符串 `followerUuid, followingUuid, followingType`<br>布尔 `isFavorite`<br>数值 `followingEditDateTime, followingCreateTime` | — |
| `unfollowing` → `unfollowings` | 继承 `followings` 字段<br>字符串 `unfollowingReasonType?`<br>数值 `unfollowingDateTime, unfollowingEditDateTime, unfollowingCreateTime` | — |
| `feed-group` → `feed-groups` | 字符串 `feedGroupUuid, feedGroupName, feedGroupCreatorUuid, customCover?`<br>字符串[] `uuidList`<br>布尔 `isUpdatedAfterReview`<br>数值 `editDateTime, createDateTime` | — |
| `browsing-history` → `browsing-histories` | 字符串 `UUID, category, id, anchor?`<br>数值 `uid, lastUpdateDateTime, editDateTime` | — |
| `favorites` → `favorites` | 数值 `favoritesId, creator, favoritesVisibility, favoritesCreateDateTime, createDateTime, editDateTime`<br>数值[] `editor?`<br>字符串 `favoritesTitle, favoritesBio?, favoritesCover?` | 唯一 `favoritesId` |
| `favorites-detail` → `favorites-details` | 数值 `favoritesListId, operator, addedDateTime, editDateTime`<br>字符串 `category, id` | — |
| `rbac-api-list` → `rbac-api-lists` | 字符串 `apiPathUuid, apiPath, apiPathType?, apiPathColor?, apiPathDescription?, creatorUuid, lastEditorUuid`<br>数值 `createDateTime, editDateTime` | 唯一 `apiPathUuid`, `apiPath` |
| `rbac-role` → `rbac-roles` | 字符串 `roleUuid, roleName, roleType?, roleColor?, roleDescription?, creatorUuid, lastEditorUuid`<br>字符串[] `apiPathPermissions`<br>数值 `createDateTime, editDateTime` | 唯一 `roleUuid`, `roleName` |
| `sequence-value` → `sequence-values` | 字符串 `_id`<br>数值 `sequenceValue` | 唯一 `_id` |
| `log` → `logs` | 字符串 `logLevel, message, errorStackString?, logRecordDateISOString`<br>任意 BSON `meta?={}`<br>数值 `createDateTime, editDateTime` | 普通 `logLevel`, `logRecordDateISOString`, `createDateTime`, `editDateTime` |

嵌套对象沿用对应集合的字段类型。

| 对象 | 字段 |
|---|---|
| 分P | 数值 `id, editDateTime`<br>字符串 `videoPartTitle, link` |
| 标签名称 | 字符串 `name`<br>布尔 `isDefault, isOriginalTagName?` |
| 语言标签名 | 字符串 `lang`<br>标签名称[] `tagName` |
| 视频标签 | 数值 `tagId, editDateTime`<br>语言标签名[] `tagNameList` |
| 子评论引用 | 字符串 `commentRoute, upvoteCount=0`<br>数值 `commentIndex` |
| 用户标签 | 数值 `id`<br>字符串 `labelName` |
| 外链账号 | 字符串 `platformId, accountUniqueId` |
| 用户网站 | 字符串 `websiteName, websiteUrl` |
| 外链可见性 | 字符串 `platformId, visibilitiesType` |
| 资料可见性 | 字符串 `privaryId, visibilitiesType` |

- `fontSize` 取 `small / medium / large`，`mode` 取 `ltr / rtl / top / bottom`，`followingType` 取 `normal / auto / event / eventAutoBatch`。
- 保留 `UUID`、`uuid`、`operatorUUID`、`_operatorUUID_`、`creatorUuid` 各自所在的字段。收藏明细与历史的 `id` 为字符串，`videoId` 与 `tagId` 为数值，屏蔽表中的标签 ID 存为字符串。资料可见性的 `privaryId` 与 `userPrivaryVisibilitiesSetting` 保留原拼写。
- 顶层评论的 `upvoteCount` 是数值，嵌入的子评论引用中同名字段是字符串，模型给出的默认值为 0。评论投票记录的 `commentId` 存 24 位十六进制字符串，查询兼容大小写，新写入用小写。旧评论可缺少 `voteRevision`，首次投票通过 `$inc` 初始化。
- 观看记录按服务器本地自然日检索 `watchDateTime`，模型却把复合唯一键声明在未定义的 `watchDate` 上。实库测试分别覆盖同日重复观看及已有 `watchDate` 唯一索引时的跨日写入。后者可触发重复键，详情仍成功，浏览历史仍刷新。启动时补齐四个普通索引，已部署的复合索引保持原定义。取消关注原因的 Schema 选项写作 `request`，读取时允许缺失。两个验证码集合都在毫秒字段 `verificationCreatedDate` 上声明唯一索引，同毫秒写入可能冲突。

### MongoDB 连接与事务

- system/mongo 拥有共享连接。分项凭据使用 admin 认证库，传完整 URI 时使用 URI 凭据。普通读取缺省 secondaryPreferred，账户证明指定 primary。TLS CA、客户端证书、私钥按三项组合验证。Go 直接选择 BSON 查询字段及投影；strictQuery 属于旧 Mongoose 设置。[连接参数](../backend/extensions/system/mongo/internal/pool/config.go) · [驱动选项](../backend/extensions/system/mongo/internal/pool/client.go)
- `transaction.Transactor.Within` 用同一 client 的 Mongo session，在活跃事务中复用传入 ctx，跨客户端 session 拒绝。新事务用 snapshot/primary/majority 和驱动 WithTransaction 重试语义。调用者传递请求截止时间；引用 TS 的 MongoDBSessionTool 或固定 60 秒不能描述该 Go 接口。[事务边界](../backend/extensions/system/mongo/internal/session/transaction.go)
- 注册之前验证邮箱证明；`registration.Accounts.Persist` 将 UID 序列、邀请码条件占用、账户、资料和设置写入同一事务，任一写入失败即回滚。旧 TS 存在邀请码处理与账号事务分离的路径；Go 的兼容验收以原子注册为准。邮件投递发生在预留提交之后。审核/删除视频在权威写事务之外同步调用索引，再提交权威状态，进程中断可留下暂时的跨系统不一致。视频域在 ES 调用前独立持久确认修复意图，独立工作进程读取所选存储当前已提交状态，按代修复并定期复核旧进程留下的业务键。[视频索引恢复与回切](architecture-upgrade/foundation-review/evidence/14-video-index.md) · [注册写入](../backend/extensions/domains/identity/accounts/internal/registration/transaction.go) · [视频索引写入边界](../backend/extensions/domains/video/videos/internal/publication/review.go)
- 评论赞踩以评论修订作为写冲突点，归并旧票及反向票后计数。视频赞踩在正反向集合上也使用同一个事务。收藏夹取号与插入、RBAC 的引用验证及写入均沿相应事务传递 ctx。
- 序列键为 user、video、video-tag、favorites 和评论楼层 KVID-{videoId}。视频取号跳过 9、42、233、404、2233、10388、10492、114514；启动取 videos 与 removed-videos 的最大号修复视频序列。其余分别由实际要写入的用例及 setup 管理。[视频取号](../backend/extensions/domains/video/videos/internal/store/mongo/video/sequence.go) · [各集合的启动行为](architecture-upgrade/01-current-state/routes-and-setups.md#mongo-启动准备)

### 屏蔽列表与内容聚合

旧 TS 的 `buildBlockListMongooseFilter` 将条件和投影交给查询方。Go 的 blocking 可见性端口按首页、弹幕或评论选主体来源。评论以 UUID/token 核验，首页/弹幕以 uid/hint 解析 UUID，读取到的规则由各查询仓储编成原生聚合，筛选和附加标记仍在旧分页位置执行。无法验证或查询出错时保留各入口原有的匿名/失败响应，不将依赖故障当成空屏蔽表放行。[主体与读取](../backend/extensions/domains/community/blocking/internal/visibility/viewer.go) · [首页聚合](../backend/extensions/domains/video/videos/internal/store/mongo/video/joins.go) · [三类消费者](../backend/tests/compat/testdata/filterconsumers/policy_test.go)

| 规则 | 对每个目标字段生成的阶段 |
|---|---|
| `block` | 该字段不在本人屏蔽 UUID 列表（`$nin`）。再从 `blocklists` 反查内容作者作为 `operatorUUID`、`type=block` 的记录，用 `$addFields` 标出当前 UUID 是否在作者的 `value` 集合中，投影 `isBlockedByOther`。本人列表为空也执行反查，作者屏蔽访问者只产生标记。 |
| `hide` | 字段不在本人隐藏 UUID 列表（`$nin`）。 |
| `keyword` | 对关键字逐个转义正则元字符，用“或”连接。通过 `$not + $regex` 排除不区分大小写的命中。 |
| `tag` | 把字符串值解析为整数，以 `$nin` 排除匹配标签的内容。 |
| `regex` | 各表达式独立做不区分大小写的匹配，以 `$nor` 排除任一命中。 |

- 首页 `GET /video/home` 使用 BootstrapHint，在 `uploaderUUID` 上做屏蔽/隐藏、`videoTagList.tagId` 上做标签过滤、`title` 上做关键字及正则过滤。筛选已公开视频后，源码先取至多 100 条，再按上传时间降序排列，不能据此承诺全库最新 100 条。
- `GET /video/danmaku` 使用 BootstrapHint，在弹幕 `UUID` 和 `text` 上应用用户与文本规则。`GET /video/comment` 使用会话凭证，在评论 `UUID` 和 `text` 上应用同类规则，列表与总数共用过滤条件。视频首页、评论和弹幕各自的私有读取适配组合筛选及分页条件，匿名读取使用空管道，有效凭证和空屏蔽表仍可返回反向屏蔽标记。评论列表在 UUID 与 token 齐全时先行校验，无效则返回失败及空列表。详情、发言等服务另行检查屏蔽方向。
- 列表按 `operatorUUID + type` 查询，按创建时间降序，分页前另行计数。用户型关联 `user-infos.UUID`，标签型将 `value` 转数值后关联 `video-tags.tagId`。删除规则时写入 `unblocklists` 并删除原记录。新增的长度检查为关键字、正则各不超过 30 个 JS 字符单元，另做正则安全检查。新增前拒绝条件为已有数量 **大于** 500（屏蔽/隐藏各自）、200（关键字）、100（标签）、3（正则）。阈值当次仍可新增，对外设限调整须单独确认。

## 外部服务与运行配置

### 视频、图片和搜索

| 外部服务 | 请求及返回行为 |
|---|---|
| Cloudflare Stream | 站点经资产签发用例向 media.resumable-upload 创建上传。原 POST /video/tus 沿用十进制长度前缀、文本 NaN、原 Upload-Metadata、成功 Location 和 true、失败 500 文本及原 RBAC 分支。客户端向目的地续传，供应商完成上传时返回的 stream-media-id 由网页接收。业务预约保留服务端签发结果与尚未关联的媒体标识。 |
| Cloudflare Images | media.image-upload 按旧规则先分配 avatar-{uid}、video-cover-{uid} 或 feed-group-cover-{uuid} 的随机名称与 660 秒有效期。资产用例持久化预约后，适配器通过 Bearer 和 multipart id、expiry 为同一名称签发。头像继续返回 userAvatarUploadSignedUrl / userAvatarFilename，封面继续返回 result.signedUrl / fileName。签发结果与实际上传、可播状态分别记录。 |
| Elasticsearch | 节点缺省 HTTPS，可配置多个节点并绑定既有索引/别名。审核先持久登记意图并读取视频修订，事务外同步写索引，再于短事务中复核作者、会话与修订后更新权威状态。删除在同步撤回后复核并归档。使用 videoId 对应文档标识。关键词搜索先从索引读取候选、去重，再用所选权威仓核验公开可见性。按标签搜索直接查询视频仓储。 |
| R2 | 固定 TS 源码中有 S3 兼容的 PUT 预签名帮助函数（1–604800 秒，默认 3600）。当前 Go 发行没有对应适配或路由，网页头像与封面通过 Images 上传。 |
| AWS Secrets Manager | 站点按会话与运行环境读取逻辑资源 console.staging-backend。选中的 AWS 适配器在 dev/prod 创建客户端，将该逻辑资源映射到部署指定的物理 SecretId 并调用 GetSecretValue。HTTP 继续把合法 JSON 对象放入 result.envs，旧失败形状与文案按情形保留。 |

serverfull 将头像、分组封面、视频封面与流创建交给 [资产叶](../backend/extensions/domains/library/assets/extension.json)。资料写入、分组编辑和投稿在原生业务事务中更新引用。历史外链、默认封面及无法关联的流继续沿用原路由。运维运行 data-maintenance 的显式 assets 报告，核对未决签发、过期、已追踪引用与存量写者。[命令与权限](../backend/cmd/README.md) · [资产请求、写入与盘点](../backend/tests/compat/asset_lifecycle_test.go)

固定 TS 源码里可见跳过搜索 TLS 证书验证和 Cloudflare 的“两项同时为空”判断。Go 的 HTTPS 节点使用可信根验证，Cloudflare 的 endpoint、token 缺任一项即失败；测试仅走本地上游。Mongo 删除从锁定的完整文档归档，保留原字段。生产 CA、节点权限、索引映射与云服务可用性需按实际部署核对。[ES 传输](../backend/extensions/integrations/videosearch/internal/transport/nodes.go) · [图片签发](../backend/extensions/integrations/imageupload/internal/cloudflare/direct_upload.go) · [完整文档锁定](../backend/extensions/domains/video/videos/internal/store/mongo/video/moderation.go)

### 邮件与语言

完整发行的原生邮件提供方通过 SMTP STARTTLS 发送，带配置的发件地址、收件地址、编码后的主题和 HTML 正文。服务生成六位数字验证码，按验证用途和收件人记录使用状态与尝试次数。主题长度上限为 1000 字符。所选数据库保留验证码时一同记入逐代投递收据，提交后向所选提供方同步发送一次；明确拒绝或结果未知时，活进程按原条件尝试还原。过期、冷却及可用旧码仍由挑战规则决定。[独立投递核查](architecture-upgrade/foundation-review/evidence/15-delivery.md) 投递失败后的处理见[账号与验证码的写入边界](#user--2fa)。

| 客户端输入（去首尾空白、下划线换为连字符） | 模板语言 |
|---|---|
| `en, en-US, en-GB, en-AU, en-CA` | `en` |
| `zh, cn, ch, chs, zh-CN, zh-SG, zh-Hans, zh-Hans-CN, zh-Hans-SG` | `zh-Hans-CN` |
| `tw, cht, zh-TW, zh-HK, zh-MO, zh-Hant, zh-Hant-TW, zh-Hant-HK, zh-Hant-MO` | `zh-Hant-TW` |
| `ja, ja-JP`、`ko, ko-KR`、`vi, vi-VN` | 分别为 `ja`、`ko`、`vi` |
| `id, id-ID, in, in-ID`、`fr, fr-FR, fr-CA` | 分别为 `id`、`fr` |
| `yue, yue-HK, zh-YUE, zh-yue` | `yue` |
| `ii` | `en`。彝语资源文件未注册。 |
| 空值或其他输入 | `zh-Hans-CN` |

每种启用语言均提供八个模板键。注册、换邮箱、改密码、重置密码分别用 `SendRegistrationVerificationCode`、`SendChangeEmailVerificationCode`、`SendChangePasswordVerificationCode`、`SendResetPasswordVerificationCode`。登录、关闭邮箱 2FA、通用 2FA、通用邮箱分别用 `SendLoginVerificationCode`、`SendDisableUserEmail2FAVerificationCode`、`SendGeneral2FAEmailVerificationCode`、`SendGeneralEmailVerificationCode`。

固定 TS 后端使用 mailTitle、mailHeading、mailText，并对缺失场景再次查找英文。当前 Go 按上表匹配去除首尾空白、将下划线换为连字符后的大小写别名，例如 `EN-us` 落到简中。客户端传入未知场景时，发码在预留或 SMTP 之前失败。默认邮件中的有效期为 30 分钟，其文字与部署配置的有效期应分别核对。[语言别名](../backend/extensions/domains/identity/verification/internal/mailcopy/locale.go) · [发码用例](../backend/extensions/domains/identity/verification/internal/email/send.go) · [历史模板查找](../.references/backend/src/common/i18n.ts)

完整发行把 verification 叶的译文、布局、主题前缀作为 `verification.mail` 资源提交到实例渲染器。启动时逐项校验九种语言、八个场景，预先生成每项静态主题并编译 HTML。主题为 `DokiDoki · ` 加译文，HTML 在渲染时转义正文和动态验证码，保留前置零。资源缺少合法场景会导致启动失败。旧发行使用同一编译器加载 verification 自身的资源，两种发行均由同一邮件端口完成投递。[资源定义](../backend/extensions/domains/identity/verification/internal/mailcopy/embed.go) · [九语八场景金样](../backend/extensions/domains/identity/verification/internal/mailcopy/render_test.go) · [两种发行的实际发码](../backend/tests/arch/expression_removal_test.go)

邮件模板名决定文案，`exclusiveBusinessName` 决定验证码能用于哪项操作。注册使用 `registration`，邮箱二次登录使用 `login`，换绑邮箱使用 `update-email`，改密、找回密码和关闭邮箱二次验证分别使用 `update-password`、`forgot-password`、`delete-email-2fa`。未启用 2FA 的严格校验分支将用途固定为 `update-email`，改密场景须单列兼容性核对。

### 配置键与有效默认值

| 功能 | 配置键 | 有效行为 |
|---|---|---|
| 服务、日志与跨域 | `SERVER_PORT`、`SERVER_HOST`、`SERVER_ENV`、`SERVER_TLS_MODE`、`SSL_CERT`、`SSL_KEY`、`LOG_LEVEL`、`SERVER_ROOT_URL`、`CORS_ALLOWED_ORIGINS` | 端口缺省 30000。TLS 缺省 direct，开发模式缺 PEM 可生成回环开发证书，direct 非开发环境必须有有效 PEM；proxy 可在外部 TLS 终止后监听 HTTP。日志空值为 info，接受 debug/info/warn/error，其他值装配失败。来源白名单及根域、环境决定凭据跨域与 Cookie 域。 |
| MongoDB | `MONGODB_URI`、`MONGODB_NAME`、`MONGODB_PROTOCOL`、`MONGODB_CLUSTER_HOST`、`MONGODB_USERNAME`、`MONGODB_PASSWORD`、`MONGODB_TLS_CA_BASE64`、`MONGODB_TLS_CERT_BASE64`、`MONGODB_TLS_KEY_BASE64`、`MONGODB_MAX_POOL_SIZE`、`MONGODB_TIMEOUT` | 库名必填，完整 URI 与分项主机/凭据两种来源。分项协议缺省 mongodb，只接受 mongodb 与 mongodb+srv。池上限缺省 100，超时 8s。 |
| 站点就绪 | `PROBES_REQUIRE_HOST_READY` | `domains.probes.http` 私有输入，未设置时沿用依赖检查。显式启用会在启动或排空期间返回原有的 503/unavailable。`/healthz` 保持独立。 |
| 入口治理 | `ADMISSION_LOGIN_POLICY`、`ADMISSION_REGISTER_POLICY`、`ADMISSION_MAIL_POLICY`、`ADMISSION_SIGNING_POLICY`、`ADMISSION_TRUSTED_PROXIES`、`ADMISSION_ALLOWED_ORIGINS`、`ADMISSION_ENFORCE_ORIGIN` | 各类别独立配置。默认观察，按部署的显式策略启用。真实缺失 Origin 的 SSR 请求保留原调用方式。[配置与入口顺序](architecture-upgrade/foundation-review/evidence/10-admission.md) |
| 账户和输入工作量 | `ACCOUNTS_BCRYPT_COST`、`ACCOUNTS_BCRYPT_MAX_IN_FLIGHT`、`VALIDATION_DTO_OBSERVE_BUDGET`、`TAG_SEARCH_QUERY_TIMEOUT` | 新写入的密码成本默认 8。DTO 可设置耗时观察阈值，标签查询可设置调用方等待期限。[密码成本](architecture-upgrade/foundation-review/evidence/10-identity.md) · [输入工作量](architecture-upgrade/foundation-review/evidence/10-input-work.md) |
| 运行观测 | `TELEMETRY_ZIPKIN_URL`、`TELEMETRY_TRACE_SAMPLE_RATIO`、`TELEMETRY_TRUSTED_PEERS`、`TELEMETRY_TRACE_ORIGINS`、`TELEMETRY_METRICS_LISTEN` | 前四项归实例观测单元。导出默认关闭，启用时默认采样比为 0.1。入站按可信直连 CIDR、出站按显式 origin 决定 W3C 传播。最后一项归独立指标监听，默认关闭，启用须指定数字环回地址及端口。 |
| Elasticsearch | `ELASTICSEARCH_CLUSTER_HOST`、`ELASTICSEARCH_ADMIN_USERNAME`、`ELASTICSEARCH_ADMIN_PASSWORD`、`ELASTICSEARCH_VIDEO_INDEX` | 视频审核、删除、关键词搜索消费。分权部署成套配置 `ELASTICSEARCH_READ_USERNAME`、`ELASTICSEARCH_READ_PASSWORD`、`ELASTICSEARCH_WRITE_USERNAME` 和 `ELASTICSEARCH_WRITE_PASSWORD`。可指定唯一物理索引或别名；未指定时解析已有命名模式，多目标须显式选择，空集群使用 search-dokidoki-video-elasticsearch。旧 TS 模板的 Kibana 键不属于当前 Go 配置。 |
| 依赖通道 | `IMAGE_SIGNING_DEPENDENCY_POLICY`、`VIDEO_UPLOAD_DEPENDENCY_POLICY`、`VIDEO_INDEX_DEPENDENCY_POLICY`、`SECRET_READ_DEPENDENCY_POLICY`、`EMAIL_DELIVERY_DEPENDENCY_POLICY` | 五个适配器各自在私有配置段读取自己的策略，由共享门控按操作隔离。JSON 可提供 timeout、maxInFlight 或成对的 failures/openFor。兼容期旧部署依次使用 DEPENDENCY_CFIMAGES_POLICY、DEPENDENCY_CFSTREAM_POLICY、DEPENDENCY_ELASTICVIDEO_POLICY、DEPENDENCY_AWSSECRETS_POLICY、DEPENDENCY_SMTP_POLICY。同一策略的旧新键按解析后的时长、并发和熔断值比较，显式空字符串表示零策略。 |
| Stream / Images | `CF_STREAM_TUS_ENDPOINT_URL`、`CF_STREAM_TOKEN`、`CF_IMAGES_ENDPOINT_URL`、`CF_IMAGES_TOKEN` | 各通道使用各自的 endpoint/token。服务端创建上传只在配置端点的同源范围内携带凭据跳转，跨源按该端点原有失败格式返回；成功创建的上传 URL 与 Location 仍可指向供应商的独立上传域。R2 的 endpoint 和密钥仅属旧参考工程。 |
| SMTP | `SMTP_ENDPOINT`、`SMTP_PORT`、`SMTP_USER_NAME`、`SMTP_PASSWORD`、`DOKIDOKI_EMAIL_SENDER_ADDRESS` | 发件地址独立于登录名。SMTP 在私有输入中选择非空标准键，再回退到已选中的 `*_EMAIL_SENDER_ADDRESS`。配置源只向该后缀输入返回一致的非空值，发生冲突时不选取任一旧地址。未配置完整时邮件投递失败；模板示例给出端口 587。 |
| AWS | `AWS_SECRET_REGION`、`AWS_SECRET_ACCESS_KEY`、`AWS_SECRET_ACCESS_SECRET`、`AWS_STAGING_BACKEND_SECRET_ID` | 区域、凭据及物理资源名全部归 AWS 适配。旧 AWS_SECRET_NAME 是资源名别名，新旧同时存在须相等。stagingsecrets 只读取 SERVER_ENV 并请求逻辑资源。 |
| 持久安全审计 | `AUDIT_DATABASE`、`AUDIT_RETENTION_DAYS`、`AUDIT_READER_USER`、`AUDIT_READER_ROLE`、`AUDIT_JOURNAL_PATH`、`AUDIT_JOURNAL_CAPACITY` | 前五项用于显式启用。容量缺省 10000 条。只读主体和角色由部署预配；确认记录按本部署的天数到期，待补投记录存于实例独占的持久目录。全部留空时沿用原发行行为。 |
| 私有调级 | `LOG_CONTROL_LISTEN`、`LOG_CONTROL_SERVER_CERT`、`LOG_CONTROL_SERVER_KEY`、`LOG_CONTROL_CLIENT_CA` | 仅显式配置后监听环回地址，客户端以专用 CA 签发的证书证明身份。每次变更均需取得审计确认，到期恢复启动级别。证书材料与其他监听独立。 |
| 普通邮箱验证码 | `GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_CREATE_ATTEMPTS`, `GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS`, `GENERAL_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS`, `GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS` | 默认连续发送 3 次、连续验证 5 次、发送冷却 55 秒、有效期 1800000 毫秒。 |
| 2FA 邮箱验证码 | `GENERAL_2FA_EMAIL_VERIFICATION_CODE_DAILY_MAX_CREATE_ATTEMPTS`, `GENERAL_2FA_EMAIL_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS`, `GENERAL_2FA_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS`, `GENERAL_2FA_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS` | 默认连续发送 5 次、连续验证 5 次、冷却 55 秒、有效期 1800000 毫秒。 |
| 验证邮件有效期文案 | `VERIFICATION_MAIL_EXPIRY_COPY` | 缺省、空或 `v1` 使用原九语文案。普通或 2FA 的实际时限偏离 30 分钟时，完整发行在启动时按用途记录一次固定告警。`v2` 供获准的部署选择，用本次用途的时限生成正文；恢复 `v1` 并滚动重启即可回切。两种选择共用验证码数据库的有效期判定。非法版本在启动前报告 owner 和字段名。 |
| TOTP | `GENERAL_2FA_TOTP_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS`, `GENERAL_2FA_TOTP_VERIFICATION_CODE_MAX_VERIFIER_COOLINGDOWN_MILLISECONDS`, `TOTP_ADDITIONAL_WINDOWS`，可选 `TOTP_MAX_ADDITIONAL_WINDOWS` | 默认 5 次、额外窗口 1。固定 TS 模板曾给 3600000 毫秒；Go 缺省采用 1800000 毫秒。 最大窗口缺失、为空或 0 时沿用原配置；显式正数限制生效后，超界在启动前仅报窗口字段名。HOTP 循环服从调用方取消或现有请求期限。 |

## 兼容性处置与待确认项

| 处置 | 具体约束或验收方法 |
|---|---|
| 保留契约 · HTTP | 按表中 107 组方法与路径注册，保留 DELETE 的 JSON 请求体、扁平 query、纯文本响应及各域不同的空值语义。对 `success:false` 的 200、RBAC 的 403/500 文本、204 空正文分别断言。 |
| 保留契约 · 身份 | 用同名五个 Cookie 及逐字段回退规则。普通登录、SSR 初始化、失效 `self`、重复登出、本人资料续期和双主体关注各设独立样例。网页登录及控制台使用 UTF-8 密码的 SHA-256 十六进制字符串作为 `passwordHash`。存量 `passwordHashHash` 按 bcrypt 比较；默认新写入成本为 8。显式配置 `ACCOUNTS_BCRYPT_COST` 仅影响之后的密码写入，登录校验不改写摘要。沿用已有 TOTP secret、URI、备份码与恢复码哈希以及一次性使用语义。 |
| 保留契约 · 数据 | 保留物理集合、已有序列、嵌套字段、`UUID/uuid` 的不同位置，以及 `id` 在历史读写两侧的不同类型。分别用带与不带 `voteRevision`、`lastVerifierAttemptDate` 的存量文档核对结果。邮箱验证码按服务本地自然日重置尝试次数，旧记录用 `verificationCreatedDate` 兜底。TOTP 使用独立的冷却窗口。两种尝试计数都应原子领取。 |
| Go 验证边界 | sessionguard 集中处理路径许可与会话证明，具体路由保留原输入校验顺序和失败字段。嵌套形状、大小写及投影由各叶负责。弹幕字段为 fontSize。 |
| Go 事务边界 | 旧 TS 在收藏夹与角色写入中有过 session 传递缺口。Go 的收藏夹创建、角色权限和用户角色写入按各自事务实现，回归依据为本页的收藏夹与 RBAC 测试。 |
| Go 出站边界 | 搜索、SMTP、云端签发均有独立适配。问候不需连接搜索集群。审核及删除维持跨库副作用次序，TUS 与 Images 分别验收，R2 的历史帮助函数未新增业务接口。 |
| 保留契约 · 已验证的响应分歧 | 注册成功时 hint Cookie 为字面值 `undefined`，本人资料和登录可刷新。控制台仅更新审核标志时缺少 `username`，按确认的契约返回失败。分组审核和管理员删除实际写入后均返回 `success:false` 和成功消息。 |
| 已验证 · 隐私设置 | 网页保存 `privary.follow / privary.fans`，Feed 可见性查找使用 `privacy.follow / privacy.fans`。两种拼写均覆盖公开、仅关注者和私有设置。读取限制取较严值，本人和关注者身份均绑定已验证的会话。 |
| 待确认 · 部署与存量数据 | 核对部署库实际索引，尤其是观看记录集合是否已部署 `watchDate` 复合唯一索引。检查角色已绑定路径、搜索索引映射/别名及邮件发件地址配置。部署侧代理的 Cookie 域、跨域响应头及上传失败正文需用对应环境验证。 |

### 运行边界

- 屏蔽数据无法读取时，首页、评论和弹幕返回读取失败。用户专属投票状态仅随有效会话返回。
- 分组成员按 `user-auths.uid → UUID` 解析。编辑其他创建者的同 ID 分组会失败。管理员审核缺失的分组时返回约定的业务正文，数据库不会生成无创建者的空分组。
- MongoDB 提交与搜索索引变更分属两个系统。请求期间的上游错误会触发状态核对和补偿，若进程恰好在两次写入之间退出，可重试同一次审核或删除。归档保留存量视频的来源作者和链接。
- 搜索、Stream 和 Images 使用本地 HTTP 服务测试，SMTP 使用本地 STARTTLS 服务，Secrets Manager 使用 SDK 接口替身。生产索引映射和权限、证书信任、云端签发、邮件投递及跨域代理行为须在目标环境核对。

### 验收记录

固定版本 TS router 中的 107 个业务方法/路径与本文逐行一致，另加两个显式 HEAD 和两个探针构成完整 Go 发行的 111 条路由。装配选集、实际提交的 operation、HTTP 协商和叶内 wire 断言分别验证。早期记录的「142 个测试及子测试、MongoDB 8.0.38 单节点副本集、双架构 ELF」是当时的运行记录；本轮结果按本次 testgate、具体环境及产物记录。云端、目标反向代理和两端浏览器不因本地夹具通过而视为已验收。[完整断言与固定客户端](architecture-upgrade/01-current-state/routes-and-setups.md) · [构建与验收](../README.md#构建与验收)
