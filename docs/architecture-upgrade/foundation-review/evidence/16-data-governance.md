# 批次 16 · 数据保留、受限读取、撤权与恢复

现有 `data-maintenance` 命令增加只读 `retention` 模式。普通邮箱、绑定邮箱、TOTP、账号凭据、已删除视频和已删除评论共用六个数据库视图，各自的定义归明确的数据所有者。命令只输出固定的 owner、视图、分类、计数和取样时刻。独立认证副本集已验证只获视图权限的账号无法取得原集合数据。[四个选中贡献](../../../../backend/extensions/catalog/datamaintain/profile.json) · [数据库视图定义](../../../../backend/tools/retentionviews/views.json) · [真命令与权限回归](../../../../backend/tools/retentionviews/roles_test.go)

## 在获准的环境运行报告

1. DBA 核对定义清单，用发布身份逐项执行所需 owner 的 `create` 文档，并把定义版本纳入部署记录。账号对应一个视图，verification 对应三个，videos 和 comments 各一个。已存在时复核 `viewOn`、投影和完整的有效权限后再交付。检查程序只接受实际类型为 view 的命名空间；它不创建或改写任何视图。未安装或无权读取会返回非零及固定失败分类，已获得的其他组计数也不会作为完整结果输出。[服务端统计](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/maintenance/retention.go)
2. 为报告账号仅授所在库指定视图的 `find`。不要同时继承数据库级 `read` 或集合通配角色。范围限定时同时选一个 owner；确需全局汇总时才授六个视图的读取权限。账号无须原集合读写、建索引、修复检查点、读取审计库、收件或发件权限。程序用 `nameOnly` 加 `authorizedCollections` 核对自己可见的视图。对报告账号执行的直接视图读取仍会看见下文列出的去值字段，尤其是两类挑战的必要时间元数据。[受限视图与账号轮换实测](../../../../backend/tools/retentionviews/roles_test.go)
3. 在与业务实例相同的服务器本地时区运行维护命令。verification 读取现有的普通与绑定邮箱 TTL 两项，来自已选配置快照，并沿用业务解析器及其缺省值。其他 owner 不读取 TTL。每次运行同一 `asOf`，各视图依次统计；在写入持续变化的库上，各集合间不构成同一事务快照。报告每视图做一次聚合，聚合内存只持固定类别的和、不允许磁盘溢写，大库扫描仍需由运维安排时间与运行预算。[时间判断](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/retention.go) · [原验证设置](../../../../backend/extensions/domains/identity/verification/internal/limits.go)
4. 在已获准保密通道注入现有 `MONGODB_URI`、`MONGODB_NAME`，下例仅列非密参数。在库身份或命令之外管理审计日志访问权。由部署侧将成功/拒绝、访问主体、owner、命令版本和时间送入受限运维审计，审计系统不需要复制命令输入、原记录或聚合游标。报告自身提供一次运行的结果，不替代数据库管理员与备份管理员访问原库的独立授权记录。

```powershell
$env:MONGO_MAINTENANCE_MODE = 'retention'
$env:MONGO_MAINTENANCE_REPORT = 'verification'
.\backend\tools\go.ps1 run ./cmd/data-maintenance
```

`MONGO_MAINTENANCE_REPORT` 可选 `accounts`、`verification`、`videos`、`comments`，未指定时运行本发行所选的全部贡献。原 `inspect`、`plan`、`apply`、`verify` 继续使用原角色及输入；`retention` 不执行任一修复。六个视图均排除 `_id`，业务标识、邮件、原文、密钥、token 及摘要内容不进入视图。本次未批准生产保留天数和清理权限，运行报告不宣告某一行可删除。[配置与命令分派](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/maintenance/run.go) · [视图实际投影](../../../../backend/tools/retentionviews/views.json)

## 按数据域核对保留与撤销

| 所有者与持有材料 | 业务、运维可见面与到期依据 | 恢复、撤销及清理条件 |
|---|---|---|
| accounts · `user-auths` 持有会话 token、bcrypt 密码摘要、密码提示、bootstrap hint、2FA 类型。 | 登录会取回已有 token，按 UUID/token 匹配会话；账号视图只给出各材料非空存在位。读取摘要和口令提示属于账号工作流。 | 改密、找回和登出沿现行接口轮换或撤销 token；旧会话不能登出新会话。授权身份轮换、密码摘要与会话凭据使用不同撤销流程，不能统一改成不可逆 token 仍假定登录可回传。原库/备份的读者及密码策略由部署方独立审批。[账号存储](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/account.go) · [真实登录与撤销](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/acceptance/account_http_test.go) |
| verification · 两类邮件挑战含六位码、持有者、签发毫秒、使用标记与计数。 | 两个视图只公开用于分类的时间、状态和存在/计数标记。报告分别统计已用、已用仍存码、未用且过期、已过期仍存码、TTL 内、当日本地配额及无法判定的旧字段。等于 `now-TTL` 的有效边界保留；仅用 int32/int64 签发毫秒作保留判断，非预期旧类型单列。quota 使用本地午夜，旧文档的验证时间为空时按签发时间计算。 | 证明查询先在数据库匹配未使用和未到期，再返回原有 DTO 的七个字段；完整历史字段与邮箱不会进入该回复。留存判断须保留签发毫秒唯一键、原 CAS、当日额度和未确认恢复窗口。即使已用或过期，本报告也不会重置额度、清空签发字段或物理删除。部署方需另行批准保留窗口、混部/回滚和备份处理。[最小证明读取](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/claim.go) · [响应游标实测](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/challenge/exposure_test.go) · [自然日](../../../../backend/extensions/domains/identity/verification/internal/email/limits.go) |
| verification · `user-totp-authenticators` 持有共享 secret、含 secret 的 otpAuth、备份码和恢复码哈希。 | 区分 pending、enabled、未知旧状态，只计各类材料是否存在。服务确认和验证需要读取真正的秘密；开启和移除操作有独立的会话及证明条件。 | 成功确认才清理同用户其他 pending；活跃设备保留到获准移除。已使用备份证明/恢复证明按原逻辑撤销，重复或陈旧凭据拒绝。未配置 pending 保留时长，也未给统计身份删除 active/pending 的权限。[启用与旧索引](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/devices/enrollment.go) · [凭据轮换后和单次证明](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/devices/lifecycle_test.go) |
| verification · `verification-delivery-statements` 的每代收据。 | 只记录固定投递、还原、人工处理事实；少数有权人员通过独立命令按代查看和确认，不需要邮箱、验证码与原始邮件。 | 未决无 TTL，人工确认不推断供应商实际投递，不能补发或回写挑战。当前演练已从备份恢复一条未决收据并确认它保持原版本。未来获得批准后，已确认与未确认、主库与备份分别定义处置。[逐代状态与补偿](15-ledger.md) · [真实两向回切](15-rollback.md) |
| videos · `removed-videos` 持有归档时的原 BSON、操作人及审核资料。comments · `removed-video-comments` 持有正文、路由、楼层、子评论与操作人。 | 视图仅给出是否具有数值序号、追溯字段、正文/标题等存在位。统计账号不读视频/评论 ID、用户或内容。numeric 分类只描述 BSON 数值类型；具体旧值能否用于取号应交给既有 `plan` / `verify`。应用读取视频与删除后的归档维护权限分设，运维查看原始详情须另走主库或备份受控流程。 | 视频取号以上线与归档两集合共同恢复，评论按视频在两个集合取楼层上界。归档本身保留来源和操作人，不能为缩减体积删除高水位。恢复演练确认归档上界 88，重复修复保持 88；评论回归验证归档楼层和回滚。清理任一物理行需先单列取号和追溯的替代数据、回滚及备份保留证明。[视频归档](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/archive.go) · [评论归档](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/archive.go) · [楼层恢复](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/floor.go) |
| 审计、视频修复、平台凭据与运行日志 | 审计读者仅有专用集合的 find，确认后的留存天数显式配置，尚待补投的 bbolt 记录不按此清理。视频修复持有代际、重试及人工处置事实。二者不通过保留报告获取访问权。应用审计已经记录获准的调级、机密读取、审核或恢复；底层 DB 管理员对归档的直接查询与日志平台读者应由部署控制面补录访问审计。 | 已演练主审计库与补投、受限角色、TLS 上游凭据交接后三阶段撤销；重新上线应使用仍有效的受限身份。云账户后台、TLS/磁盘/快照实际加密状态、归档/日志人员访问与删除批准均须依据实际部署，不能从 Go 代码推断。[审计权限与期限](09-audit-operations.md) · [上游凭据轮换](10-credential-rotation.md) · [视频修复与人工处置](14-worker.md) |
| 备份介质与取钥者 | 隔离演练使用专用 read 备份身份、独立目标恢复身份、同进程短寿命 AES-256-GCM 密钥、受限本地文件和官方 Database Tools。介质可复原原始凭据、正文和索引，应按它覆盖的最高敏感级别控制访问。 | 正式环境需指定介质保留、密钥托管/双人取钥、换钥后的旧介质可读期限、旧钥销毁、访问审计和跨故障域恢复。新主库清理或换钥不会清理旧备份。此次复核在独立授权、空库恢复和进程范围内完成；离线托管密钥恢复、持续写入下的 PITR 与生产加密证明仍归相应部署。[备份演练手册](13-recovery.md) · [介质实现](../../../../backend/tools/recoverydrill/media_test.go) |

## 本次受限角色与旧库观察

- 本地新建认证副本集，用单独 DBA 安装六个去值视图。verification-only 身份可统计两个挑战集合与 TOTP，跨 owner 查询失败；六视图身份能读所有分类，直接读取六个原集合均被拒。两类账号均无删除挑战或写视图的授权。真实维护二进制先用第一代凭据正常报告，给同权限的新凭据交接，再撤旧角色；旧连接与新建旧身份连接均被拒，新身份继续成功。直接遍历每个视图检查所有返回 BSON，无原始哨兵或文档 ID。[复跑测试](../../../../backend/tools/retentionviews/roles_test.go)
- 两类挑战各 4 条，每组含已用、当日尝试、旧签发回退及错误类型。实际业务 TTL 分别设 60 秒和 24 小时，普通邮件有 2 条过期仍存码，绑定邮件有 1 条；2 小时前签发的未用码只落入绑定用例的 TTL 内分类。两个集合的已用且存码各 1 条、当天仍需携带的尝试各 1 条。活跃及 pending TOTP 各 1 条。账号、视频归档、评论归档存在位均命中。[测试与合成数据](../../../../backend/tools/retentionviews/roles_test.go)
- 真实驱动监视两类邮件共 6 次证明领取。已用及过期均返回空，边界有效的两条保留前导零、尝试次数与原 DTO，回复里没有附带地址、签发方、收据 ID 或额外历史字段。另以真实数据库通过本地午夜、改密/旧 token、活跃 2FA、归档取号与事务回滚专项。[最小暴露](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/challenge/exposure_test.go) · [回拨和午夜](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/email/delivery_test.go) · [原归档事务](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/write_test.go)

## 当前候选的隔离恢复

| 独立输入或结果 | 本次实测 |
|---|---|
| 范围与周期 | 新建两个独立、启用认证的回环副本集。RPO 目标 15 分钟，RTO 目标 30 分钟，备份周期 4 秒；三项来自显式隔离配置。两次实际开备间隔 4.0077575 秒，第二次晚 7.7575 毫秒，均在各自周期内完成。 |
| 备份与故障 | 2026-12-02 21:06:08.168 UTC 的 majority+journal 水位进入介质。21:06:11.169 再确认一个标记，21:06:11.1808939 发起源停机，21:06:11.4293317 确认源已离线。目标缺失最后的一个已确认标记，实测 **RPO 3.0128939 秒**。 |
| 恢复与可用 | 21:06:14.7488741 官方工具完成空库恢复，逐项对比 **28 个集合、20 条记录、78 个索引**。随后验证原角色、历史 BSON、归档上界、两次修复、HTTP 就绪、匿名拒绝和 ES 搜索可见性；在 21:06:16.3375701 完成，实测 **RTO 5.1566762 秒**。新增合成样本含已用和过期挑战、active TOTP 及一条投递未决记录，后者经服务启动仍维持 `reserved/pending`。 |
| 实物 | 最终交付实物 `backend/dist/data-maintenance-windows-amd64.exe` 的 SHA-256 为 `84d2faa34f6d75d488f064fd0a704d218a8c3106f4f3a680f3433372c7fb6877`。3787 字节加密介质 SHA-256 为 `db4470423ec3535431d173e29ba04ded827d57270fb6c50380de8f9499cfbb14`。测试按所有权清理临时数据与加密介质，仓库缓存只留去值结果。 |

通过仓库发布入口 `.\backend\tools\go.ps1 release` 生成上述交付实物。角色专项可运行 `test -v ./tools/retentionviews -args -retention-cli <当前维护命令的绝对路径>`，并显式指定本机测试用 `DOKIDOKI_TEST_MONGOD_EXE`。恢复按 13 的实体演练入口，将 `-MaintenanceExecutable` 指向同一个候选。本次结果位于 `backend/.cache/architecture-evidence/foundation-review/16/` 的 `data-roles.txt`、`data-contracts.txt` 与 `recovery-final.txt`。两目标独立判断；这组同机、小数据量测量用于当前候选复核，不反推生产 RPO、RTO 或实际备份周期。[隔离参数](../../../../backend/tools/recoverydrill/isolated.example.json) · [源端故障及目标验收](../../../../backend/tools/recoverydrill/drill_test.go) · [旧库与敏感样本](../../../../backend/tools/recoverydrill/inventory_test.go) · [运行脚本](../../../../backend/tools/recoverydrill/run.ps1)


## Windows 原生运维交付实物

三项分别从 `backend/dist/` 读取，与本地 `release-windows-amd64.json` 相应条目的 SHA-256 逐一比对后才启动。演练在新的本地认证副本集进行，ES 对端仅监听回环地址。两个查询命令分别取得自己所需集合的 find，子进程只接收该身份与本次参数。[worker 选集](../../../../backend/extensions/catalog/videoindexworker/profile.json) · [视频运维选集](../../../../backend/extensions/catalog/videoindexops/profile.json) · [邮件运维选集](../../../../backend/extensions/catalog/maildeliveryops/profile.json)

| Windows/amd64 文件及 SHA-256 | 真实操作与退出 |
|---|---|
| `video-index-worker-windows-amd64.exe` · `65dee310a7caf4e4ead82d231b71ca4ac592f0be5a57794bcd2ef3345c87796a` | 领取一条真实 Mongo waiting 意图。对应视频在主库缺失，回环 ES 接到一次授权的 `_delete_by_query`，核对 KVID、`refresh=true` 及响应，再查同代状态为 clean。向本次创建的独立隐藏控制台发送中断，worker 优雅退出 0。 |
| `video-index-ops-windows-amd64.exe` · `ea225fac0d072c2df3fd817d20698e978534fac57d6746fb2ae6dd0ecb8e6cd6` | 默认 status 输出可解析 JSON。已清理 1 条，等待、运行、人工三项均为 0，退出 0。 |
| `mail-delivery-ops-windows-amd64.exe` · `846633521b9854fd1732ccef22e346da15e08dec6ff4005f65e7fd1aaa44bf28` | 默认 list 输出可解析 JSON，唯一一条是事先写入的未决 `general/reserved/pending`。查询前后仍为 open、revision=1，退出 0。 |

去值输出与本地复跑夹具保存在 `backend/.cache/architecture-evidence/foundation-review/16/windows-native.txt`、`windows_native_test.go`、`windows_harness_test.go`。运行时设置 `DOKI_NATIVE_DIST` 和 `DOKIDOKI_TEST_MONGOD_EXE` 为本机发布目录及专用 mongod 的绝对路径，使用仓库 Go 入口，向 `go test -count=1 -v -run ^TestFinalNativeWorkerAndOperators$` 传入两份测试文件。这里的 ES 回环服务校验真实 HTTP 请求和签发身份，生产 ES 恢复依然使用其部署批准的演练。[视频处置协议](14-worker.md) · [邮件人工确认](15-ledger.md)
