# 批次 11　身份扩展的业务时钟与安全随机源

本批保留身份数据的 Mongo 集合、字段、索引、请求正文和 Cookie 形态。下表记录实际读取四个可选能力的单元。每个单元只持有本实例的来源，缺省时继续使用系统时间、加密随机源及可取消的定时等待。[时钟契约](../../../../backend/contracts/infra/clock/clock.go) · [熵源契约](../../../../backend/contracts/infra/entropy/entropy.go) · [默认提供者](../../../../backend/extensions/system/primitives/extension.go)

| 消费者 | 接入点与可复验行为 |
| --- | --- |
| `domains.accounts.registration`、`domains.accounts.http` | 账户 UUID 为 24 位，token、bootstrap hint 均为 64 位，继续使用大小写英文字母和数字。注册沿原顺序先验证证明、计算 bcrypt，再生成凭据并开始事务；重试共用已生成的凭据和时间。换邮箱、改密、找回、登出写入业务时钟。密码轮换所需的两个随机值全部到齐后才更新账户。真实 bcrypt 运算的耗时仍取单调经过时间。[组装](../../../../backend/extensions/domains/identity/accounts/actions.go) · [注册与事务重试](../../../../backend/extensions/domains/identity/accounts/internal/registration/audit_test.go) · [找回失败回归](../../../../backend/extensions/domains/identity/accounts/internal/credentials/audit_test.go) |
| `domains.profiles.http` | 编辑资料、审核、保存设置与插入时间使用实例时钟；清空资料的随机用户名后缀仍为 6 位并沿用原唯一键冲突重试。全员轮换对真实 accounts 提供者调用能返回错误的窄方法；每 200 条批量写入，全部批次在同一 Mongo 事务提交。测试在第 201 次生成时出错，201 行的原 hint、原时间均保留，回传计数为零。后续成功经同一入口写入 201 行并保留回拨后的业务时间。[资料接线](../../../../backend/extensions/domains/identity/profiles/extension.go) · [轮换事务](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/rotate_hints.go) · [Mongo 回归](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/rotate_hints_test.go) |
| `domains.invitations.http` | 邀请码保留 `KIRA-XXXX-XXXX` 格式，两个四位段独立取大写字母和数字。第二段失败时，事务尚未锁定签发人。正常生成时身份锁、七天冷却查询与插入继续处于原事务内。测试固定七天边界和回拨 1 毫秒后的冷却结果。[签发](../../../../backend/extensions/domains/identity/invitations/internal/issue/create.go) · [回归](../../../../backend/extensions/domains/identity/invitations/internal/issue/create_test.go) |
| `domains.verification.runtime`、`domains.verification.mail`、`domains.verification.http` | runtime 的业务时钟驱动验证码年龄、按当地午夜重置的额度和 TOTP 校验。mail 的可取消等待只用于验证码预留碰到数据库唯一键冲突后的既有 1 毫秒间隔，仍用原库和原事务生成恢复函数。HTTP 发码生成 6 位十进制验证码，保留前导零。TOTP 建立需读满 20 字节，恢复码 24 位，五个互异备份码各 6 位，仍用原 bcrypt 格式。熵不足时，邮件不预留也不投递，未完成的恢复码集合不返回且不启用设备。合法的证明尝试保留原计数语义。SMTP 补偿的实际期限由请求取消机制管理。[组装](../../../../backend/extensions/domains/identity/verification/extension.go) · [邮件重试绑定](../../../../backend/extensions/domains/identity/verification/mail_binding.go) · [取消测试](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/challenge/reserve_failure_test.go) · [跨时区午夜与回拨](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/email/delivery_test.go) · [TOTP 与熵不足](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/devices/lifecycle_test.go) |
| `domains.rbac.http` | 创建路径、角色仍写入 RFC 4122 版本 4 UUID。UUID 库读取实例的字节源，读不满时按现有创建失败格式返回，存储方法未执行。创建、角色权限修改和账户角色指派写入业务时钟；列表查询耗时继续使用实际经过时间。[组装](../../../../backend/extensions/domains/identity/rbac/extension.go) · [路由级回归](../../../../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) |

## 兼容与回切

原公开注册函数与 `accounts.bootstrap@1` 的 `RotateHints(ctx, func() string)` 接口继续可用。第三方仅实现旧同步回调时，适配器会在生成失败处中断该回调并向调用方返回错误，其他 panic 交回调用者。第三方提供者先前执行的写入是否回滚取决于它自身的事务边界。本仓库提供者的跨批回滚有真实副本集断言。[旧提供者回归](../../../../backend/extensions/domains/identity/profiles/internal/review/commands_test.go)

切回旧发行或移除可选来源时，账户标识、已发行的 token 和 hint、TOTP 密钥、bcrypt 摘要及已用状态可继续读取。部署无需调整 bcrypt 成本、验证码额度、时间窗口或集合索引。外部浏览器继续使用已有接口字段与 Cookie。[接口清单](../../../distill-spec.md)

## 复验

在仓库根设置 `DOKIDOKI_TEST_MONGODB_URI` 为专用可写副本集后，运行以下命令。最终生成的 profile 已用同一专用副本集运行，五个叶共 46 个 Go 包通过，退出码为 0。用例包含旧接口、全发行 HTTP/Mongo 和本批的故障注入。运行摘要在本地 `backend/.cache/architecture-evidence/foundation-review/11/identity-leaves-final.txt`。

```powershell
.\backend\tools\go.ps1 test -p 2 -count=1 ./extensions/domains/identity/accounts/... ./extensions/domains/identity/invitations/... ./extensions/domains/identity/verification/... ./extensions/domains/identity/profiles/... ./extensions/domains/identity/rbac/...
```
