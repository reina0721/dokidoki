# 批次 3 · 身份用例与旧 HTTP 投影

[分批次序](../rollout.md) · [原始响应金样](00-identity.md) · [逐域兼容底账](../wire-inventory.md)

## 注册、登录与二次验证状态

以批次 2 签收提交 `6816fb5` 为基线。账号的注册结果携带具名分支、私有原因和已提交的凭据。登录分别记录密码不符、校验依赖异常、需要证明和证明失败，只有认证通过才返回会话。邮箱查询与已认证会话查询分别调用 `StateByEmail`、`StateBySession`。设备状态保留缺失、未开启、已开启、设备数据不一致及可选创建时间。账号验码者继续依赖窄接口，两个 HTTP 适配器按操作选择兼容正文并上报观测结果。注册审计仍由注册操作在事务返回后发出。[注册](../../../../backend/extensions/domains/identity/accounts/internal/registration/register.go) · [登录](../../../../backend/extensions/domains/identity/accounts/internal/session/login.go) · [验证接口](../../../../backend/extensions/domains/identity/verification/api/proofs.go)

`accounts.registration@2` 和 `verification.proof@2` 替换本仓库发行选集中的旧约定。清单格式 2 的提供方和依赖方保留具名绑定与紧凑范围，外部清单格式 1 使用新的证明能力。外部实验分别使用系统 JSON 提供方，以及继续调用原有 `webpolicy.RegisterJSON` 的独立旧式嵌入者。两个实例都请求真实路由，检查拒绝时隐藏提供方错误、实际选择的实例一致且业务消费方源码摘要保持不变。[清单](../../../../backend/extensions/domains/identity/verification/extension.json) · [外部替代](../../../../backend/tests/arch/identity_replacement_test.go)

| 真实工作树检查 | 结果 |
|---|---|
| 六发行逐项 `extcatalog generate` 和 `check` | 12 项通过。只有 serverfull 的生成文件发生版本绑定变化 |
| `go test -count=1` 两叶、fault、transport、六个 catalog | 30 个有测试的包通过。直接用例覆盖邮箱小写、开启 TOTP 的零毫秒创建时间、设备缺失、会话取消、拒绝与依赖失败、超时、事务重试及未知提交 |
| 数据库对照注册凭据、身份实体和 Cookie、匿名全路由、并发单次消费、HTTP 结果观测、HTTPS 审计 | 6 个测试通过，39.286 秒。HTTPS 审计检查 8 个关联号内的 11 条事实 |
| `TestProductAcceptsExternalIdentityAndVerification` | 两个真实发行的 HTTP 实验通过，用例 53.64 秒 |

原始输出位于本地 `backend/.cache/architecture-evidence/community-evolution/03/first-production-{catalogs,unit,wire,external}.txt`。持久化仍使用测试专用本机副本集和各测试隔离库。后续身份操作按叶单独复验。

## 其余身份操作

六叶各自运行六发行的 generate、check、本叶完整单测，以及对应的真实 HTTP 消费。邀请与 RBAC 的数据库结构随后各增一次原始实体回归。直接业务调用只需 context、领域输入与业务依赖。HTTP 投影保留原有编码器、指针可选项、字段顺序及成功或失败时的 Cookie 操作。

| 叶 | 业务与投影的边界 | 真实复验 |
|---|---|---|
| avatars | 先验会话，再让已验证 UID 获取签发配额。签名回调及 HTTP 写出结束才释放配额。匿名与过期会话均不调用签名器 | 本叶直调用核对签发一次与释放时机，接入点以真的上游 HTTP 模拟服务验证 URL 及文件名；身份原始实体复验 |
| invitations | 生成、冷却与重复冲突耗尽分别返回业务状态。查询独立返回可用性、列表或明确的获配 UID／UUID。HTTP 决定失败时的 `[]`、`{}`、假值指针以及成功时的存储记录投影 | 创建及首次冷却、注册领码、列表、查获配人、真实账号库；原有管理员及匿名 byte tests |
| rbac | 角色、路径、授权及分页返回具名结果及实际角色／路径／用户记录。保留旧写、已确认匹配、未变更、拒绝与未知提交的审计差异。HTTP 组装角色嵌套的路径列表，保留 `nil` 与空数组 | 图中删除或错误版本权限提供方须在业务 IO 前失败；真实管理员写入与读取、清空角色和撤权后的拒绝逐字节核对 |
| accounts | 邮箱与口令变更及找回携带业务分支、错误分类与私有原因；事务结果不明确时保留 `audit.Unconfirmed`。注册及凭据变更复用已确认的错误分类。邮箱存在性、会话验证和注销返回本叶状态 | 账号 acceptance、注册落库与 Cookie 对照、私有证明错误、未知提交、HTTPS 审计 |
| verification | 准备／确认／解除因子只返回设备状态、注册材料与错误原因；验证码发送保留限额、已知未投递、状态恢复失败等分支。用例仍在事务完成后审计，只有 HTTP 负责展示及请求观测。`proof.Error()` 仅输出固定安全技术诊断 | 双入口邮件、独立语言、TOTP 绑定、取消和一次性消费、提供方异常分类、外部替代真实请求；`Error()` 不读取底层提供方信息 |
| profiles | 自身、启动与公开资料保留不同的鉴权、可见性与数据形状。用户名格式不合法时的旧式 `isAvailableUsername:true` 在投影层重建。设置补丁、审批、清空、检索、轮换保持持久化结果及分型审计；轮换传递真实数量 | 设置／提示 Cookie、审核列表、修改后 Mongo 状态与实际用户字段、匿名全路由原始实体 |

按批次 2 基线 `6816fb5` 比较这六叶的 `internal` 非测试 Go 文件，排除 HTTP 呈现、测试夹具以及 verification 邮件模板包。对旧值与新值使用相同的词法计数。反向引用本叶 HTTP 包从 12 处降至 0，`Message:` 或 `.Message =` 从 152 处降至 0，HTTP 结果上报从 6 处降至 0，含汉字的双引号字面量从 224 处降至 0。单独的兼容断言和实物回包保留旧文案。

逐叶日志位于本地 `backend/.cache/architecture-evidence/community-evolution/03/<叶>-production-*.log`，其中 `leaf` 为直接及本叶验收，`wire` 为生成发行的 HTTP 消费，`external` 为需要物理替换的叶。生产清单与资源归属由批次 2 确定。
