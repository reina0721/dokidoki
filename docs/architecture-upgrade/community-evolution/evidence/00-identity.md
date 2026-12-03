# 批次 0 · 身份、RBAC 与站点 wire 基线

[批次顺序](../rollout.md) · [全域 wire 底账](../wire-inventory.md) · [验收门禁](../gates.md)

在本机专用 Mongo 副本集上，测试为各场景创建随机隔离库，经 `serverfull` 启动实际 HTTPS listener，不依赖外部供应商。四项新增测试固定原始响应实体与 HTTP 头。按独立列出的 method/path 与身份和站点的九个叶清单比对，覆盖 52/52 个入口。多个分支共享路由时另给输入场景。[新增金样](../../../../backend/tests/compat/identity_wire_test.go)

| 实测链路 | 已比较的证据 |
|---|---|
| 注册、登录、邮箱、改密、找回及登出 | 注册成功后从已提交账户取得生成的 UUID/token，再独立拼出旧 JSON 字节。核对初次 UID、资料/设置和邀请码认领各一条。Cookie 数组固定 token、email、uid、uuid、hint 顺序与原始属性，注册 hint 为 undefined，持久 hint 为真实值。登录未注册与错密 hint、失效会话、登出及登出后原 token 被拒分开验。 |
| 本人资料和公开资料 | Cookie 优先于冲突的 body，成功 self 有两个 Lax 刷新头；失败 self 与登出各有六条清理头，双 uid 的顺序和 Unix 纪元冻结。公开查询失败仍有三个 false 状态。用户名格式错误、缺 hint、无效 UID、设置失败和控制台仅提交审核标志各有正文。实际预期是“管理员编辑用户信息时出错，未知错误”。 |
| 验证器与邀请码 | 两类查询的空输入、找不到、未启用、Email、TOTP 已声明但缺设备及已启用 TOTP（含确定创建毫秒）固定；设备创建、确认、删除与两种发码保留每个 false 字段和字段顺序。邀请码首次冷却以 success=true 返回；无记录和查询不可用分别固定 []、{}、缺省结果与可用标志。 |
| 路径守卫与机密 | 使用配置信任 Origin 的请求。普通业务回应精确比较允许来源、凭据头；无主体 500、无权限 403 的纯文本无换行、无两类 CORS 头，protected 路由拒绝发生在各自参数校验前。授权但 RBAC 列表为空返回 200 JSON，Cache-Control 缺省。配置无机密适配的 admin 请求仍有 result:{}。 |
| RBAC 成功写、列表与两类撤权 | 从独立 Mongo 记录读取路径和角色的 ObjectID、UUID、创建及修改毫秒。路径创建结果省略 `_id` 和 `__v`，路径列表有两者并计算 `isAssignedOnce`。角色创建有 `__v:0` 与空权限数组。角色列表沿用“查询 RBAC API 路径成功”，并展开按原顺序序列化的路径。超出页窗口仍返回 `result:[],count:1`。已绑定的删除以 `isAssigned:true` 返回且行仍存在。给成员指派/清空角色、重新指派后清空角色权限，均验证同一会话下一次请求是否能到达业务校验或收到纯文本 403。最后确认路径、角色的删除成功实体与库中零行。 |
| 资料审核成功与持久状态 | 两账户、一条邀请码验证审核页先分页再按 UID 筛选，第一页为空但总数一，第二页返回目标；被封禁列表仍按角色返回另一个 UID。只提交审核标志失败后，待审行和编辑时间均保持原值。通过审核后复查待审页为空，普通列表返回 Mongo 确认的修改毫秒。管理员改名、清空时分别核对真实操作人、空字符串、空数组、嵌套网站字段及随机用户名，列表固定哪些字段被公开。 |
| 站点入口 | 默认问候、重复 Beautiful query、显式 HEAD 空体；healthz/readyz 成功按无换行 JSON 比对，分别检查 Content-Type 和 Cache-Control。两条 HEAD 的全部方法注册与 Beautiful 单值成功另由既有 tests/compat 的实测覆盖。 |

注册/登录/self 正常 Cookie 的 Expires 用 HTTP Date 与一年有效期交叉验证，允许各自读时钟之间相差 3 秒。同一次响应的所有正常 Cookie 必须共享相同 Expires，每条头的完整字符串固定其余字符。测试中的标识和口令均为合成输入。[现行 Cookie 所有者](../../../../backend/extensions/platform/sessionguard/internal/cookie/policy.go)

## 执行结果

以下命令在仓库根运行，环境变量 `DOKIDOKI_TEST_MONGODB_URI` 指向专用可写副本集。七个包共十四项顶层测试 PASS，零 FAIL、零 SKIP。原始本机记录在 `backend/.cache/architecture-evidence/community-evolution/batch-0-identity/pass.jsonl`。

```powershell
.\backend\tools\go.ps1 test ./tests/compat ./extensions/domains/identity/accounts/internal/acceptance ./extensions/domains/identity/invitations/internal/acceptance ./extensions/domains/identity/profiles/internal/acceptance ./extensions/domains/identity/verification/internal/http ./extensions/domains/identity/rbac/internal/http ./extensions/domains/site/stagingsecrets/internal/http -count=1 -json -run '^(TestIdentityWireEntitiesAndCookies|TestRegistrationWireCredentialsMatchStoredAccount|TestRBACWireGrantsAndRevocation|TestProfileWireReviewAndPersistence|TestBatchHTTPMongo|TestAccountHTTPMongo|TestInvitationHTTPMongo|TestUserProfileMongoRoutes|TestFactorHTTPFailureShapes|TestRBACRoutesAndContracts|TestSecretProviderPort|TestExplicitGreetingHEAD|TestLoginRejectsMalformedBytesBeforeAccountAccess|TestFullSiteTOTPRemovalIsSingleUse)$'
```

**坏样本实测。** 在 `.cache` 中建立 Go test overlay，仅交换创建 TOTP 无身份回包预期里的 success 与 message 两个键。两个 JSON 反解后的键值集合相同。专用 subtest 以退出码 1 报出 `got 200 ... want 200 ...` 以及不同的完整 body；移除 overlay 后原测试 PASS。未改工作树生产代码。本机保存 `mutant.txt`、`overlay.json` 与变异金样。

另一次 overlay 同时把已绑定路径删除时的 `isAssigned:true` 改成 false，把资料筛选空页的 `result:[]` 改成 null。两条实测均在相应的响应实体断言失败，原始输出保存在同目录的 `mutant-admin.txt`。

52 个入口按 method/path 统计。SMTP 不确定投递、供应商取消、随机恢复码、写入未知提交、多条同角色列表的数据库默认顺序与异常依赖组合，仍须在触及相应行为的批次补充分支证据。现有取消与防重放实验按各自原验收入口复用。[邮件收据与验证码原规程](../../foundation-review/gates.md) · [兼容门禁](../gates.md)
