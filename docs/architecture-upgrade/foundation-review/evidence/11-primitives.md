# 批次 11 · 时间、随机与持久键

本批新增 `system.primitives.clock`、`system.primitives.random` 两个可独立选择的单元。五类取号与两种自然键写入复用已有 `system.mongo.adapters`。系统提供取值能力，消费叶持有业务日、字段、输入顺序、重试和事务边界。所有调用均在实例装配时注入。[提供者清单](../../../../backend/extensions/system/primitives/extension.json) · [Mongo 窄适配](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/system/mongo/api/sequence.go) · [生成图的消费断言](../../../../backend/extensions/catalog/serverfull/catalog_test.go)

| 消费方 | 可核对的行为 |
|---|---|
| 验证、账户、资料、邀请、RBAC | 只有 verification 的邮件单元选择可取消等待；证明、额度和 TOTP 使用各自的原时间窗口。生成失败沿所属用例返回；hint 全量轮换在第 201 次失败时连第一批 200 次修改一起回滚。[身份与随机](11-identity.md) |
| Cookie、媒体签发、关系、观看和互动写入 | 时钟回拨时图片的 660 秒签发期限和会话到期按原规则计算；观看记录按本地自然日处理 23 或 25 小时的夏令时切换日；图片名在固定毫秒仍使用安全随机字节区分。三个签发消费者遇到短读，HTTP 上游调用为零。[消费域与实测](11-time.md) |
| Mongo 取号、历史和分组审核 | 五个域各自在事务内挑选键、起点、上限与补号规则。稳定 ObjectID 的序列化、截取顺序以及旧数据对照见[序列与自然键](11-mongo.md)。 |
| 审计与入站治理 | 审计动作发生和持久确认分别取 UTC 时间，TTL 从确认日计算。预算仅在令牌桶判断时取实例时间。宿主关停、网络和数据库截止、审计写入预算及耗时测量继续使用真实时间。[确认与保留时间](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/auditstore/internal/ledger/confirmation_time_test.go) · [预算及租约](../../../../backend/extensions/platform/webpolicy/internal/ingress/budget.go) |

选中同一随机提供者的并行请求与不同叶会共享提供者。替代提供者须支持并发调用并提供适用于安全用途的熵。默认字节来自 `crypto/rand.Reader`，字符串沿用仓库锁定的 go-nanoid；UUID 和 Mongo ObjectID 的既有位布局保留。注入的短读或错误有用例级回归。Go 运行时在底层系统安全随机源不可恢复失败时可终止进程。[随机端口](../../../../backend/contracts/infra/entropy/entropy.go) · [真实系统源测试](../../../../backend/extensions/system/primitives/extension_test.go)

## 发行、隔离与回切

完整发行实测选中 40 个叶、91 个单元。业务钟由 22 个选中单元消费，等待由 1 个消费，随机串由 5 个消费，随机字节由 4 个消费；Mongo 序列和稳定键分别由 5、3 个单元消费。minimal 选 0 个。完整发行仍有 23 个配置 owner、86 个字面键、1 个 SMTP 选择器、5 层 HTTP 管线和 111 条路由。与冻结表双向差集及重复数均为零。排序后逐行加 LF 的 SHA-256 为 `66883e9669f27c55378770d746fc27f552d66074ba2f97284e65cee1b00de293`。[full 选集](../../../../backend/extensions/catalog/serverfull/profile.json) · [独立冻结表](../../../../backend/tests/compat/route_inventory_test.go)

隔离 checkout 中取走整个 primitives 叶目录，去选两个系统单元、加入测试提供者，重新生成完整发行。用共享一个专用 Mongo 库的两个 HTTPS 实例先后写同一条历史，业务时间回拨，既有主键保持，修改时间跟随各自实例。两组导航 Cookie 的到期分别来自对应实例。对其中一个实例的退出请求注入熵错误，返回原失败响应，Cookie 写入数为零，账户原始 BSON 逐字节相同。[替换和构建](../../../../backend/tests/arch/primitives_replacement_test.go) · [跨实例调用](../../../../backend/tests/arch/testdata/primitives/tests/primitivewire/primitive_test.go)

本地重跑使用仓库根的 `backend/tools/go.ps1`，将 `DOKIDOKI_TEST_MONGODB_URI` 设为专用可写副本集。归档目录为 `backend/.cache/architecture-evidence/foundation-review/11/`。两个 profile 各运行 extcatalog generate/check。构建 Windows/amd64 候选使用 `build -trimpath -o .cache/architecture-evidence/foundation-review/11/server-rollback.exe ./cmd/server`。同库演练顺序为 11 → 10 → 11；每次检查就绪、认证读写、旧 BSON 主键、稳定主键及取号连续性，并给每个进程单独发送正常退出信号。三次进程依次创建收藏夹 1、2、3，均可读取此前的全部收藏夹。两个历史主键在三次更新后仍各有一行，三个进程均以 0 退出。11 候选为 40,196,096 字节，SHA-256 为 `8cba820078a947511f9489029d0502a7f3f8022b021b0aa962c9af3d651e9e4b`；10 候选为 `12d249890888e1189bcca291572d9b7e62a4ec56ed64b3b0020f6b7253fb2d90`。具体命令和结果在同目录的 `catalog-check.txt`、`generated-primitives.txt`、`assembly.txt`、`rollback-run.txt` 与 `rollback-sha.txt`。[上一版候选](10-ingress-security.md)

`vet` 复核发现 SMTP 的定时器取消函数经外层 defer 持有，分析器未能证明客户端构造出错时也会释放。现把创建时得到的取消函数显式交给同一外层清理，观察回调先看投递结果，再按原次序取消、结清通道。产品扩展与架构/兼容测试的 vet 复跑通过；取消、预算超时、STARTTLS 投递、DATA 确认后的 QUIT 失败均已复验。修正后重新构建并重跑了上述同库回切。[发送时序](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/delivery/send.go) · [取消和超时](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/acceptance/cancellation_test.go) · [投递确认](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/acceptance/starttls_test.go)

旧的 HTTP 观测夹具曾直接装配七个产品扩展。两套从 manifest 生成的隔离发行已替代该路径，原 10 个测试组及阻止手写跨叶装配的守卫均通过。[夹具迁移与复验](11-fixture.md)

[全景预览](../panorama.md) · [实施批次](../implementation.md) · [统一门禁](../gates.md)
