# 批次 16 · 旧 HTTP 接流期间的积压与授权操作

视频回切到 13、验证码回切到 14 后，旧 HTTP 都能受理原有业务。四次演练分别在全新的本机认证 Mongo 副本集进行。每次故障、旧 HTTP 请求、运维命令与重新上线都使用该次同一份数据库。保留的历史发行与最终交付物分别运行，进程启动前逐项核对 SHA-256。[回切门禁](../gates.md) · [原 14 故障和回切](14-video-index.md) · [原 15 故障和回切](15-rollback.md)

| 实际运行顺序 | 旧 HTTP 接流时读到的积压 | 权限与业务结果 |
|---|---|---|
| Windows 14 → Windows 13 → Windows 14 | 崩溃产生 1 条 waiting，另有 1 条隔离夹具植入的历史 manual。14、16 版视频运维程序都能读到两类积压 | 只读账号 replay 被拒，限定到修复集合的账号 replay 成功，再次调用返回 false。14 worker 收敛 3 条，耗时 2.500 秒 |
| Windows 16 → Windows 13 → Windows 16 | 同一工作量，最终 16 版 status/manual 与历史 14 版结果一致 | 16 运维程序执行授权重放。16 worker 运行时 13 HTTP 继续接流，2.102 秒后 waiting/running/manual 均为 0，clean 为 3 |
| Linux 15 → Windows 14 → Windows 15 | 14 版已响应旧冷却契约时，15、16 版邮件运维程序均列出 1 条 general/reserved/pending | 只读账号确认失败，单集合确认账号成功一次，重复使用旧修订失败。两代程序双向核销验证码，全程 SMTP DATA 共 1 次 |
| Linux 16 → Windows 14 → Windows 16 | 14 版已就绪并处理同一挑战的冷却请求。最终 16 版与保留的 15 版报表读到同一代、同一修订 | 16 运维程序执行授权确认。挑战 BSON 在人工操作前后逐字节相同，旧版仍能核销新版生成的码，16 版仍能核销旧版生成的码，SMTP DATA 共 1 次 |

**视频。** 本机 ES 对端收到 KVID 7 的写入后暂不确认，随后终止当前 HTTP；Mongo 主事务还未提交，独立 waiting 已可见。13 版凭原会话读取身份并授权审核另一条 KVID 8，业务记录已提交且没有新式台账。先读取积压，再对独立的 KVID 9 演练人工重放：只读账号的失败保留原始 manual/代 3；限定 `video-index-repairs` 的 `find,update` 账号仅使其进入 waiting/代 4。人工处置期间 KVID 7 保持 waiting，原身份请求仍能成功。随后 worker 按主库移除 KVID 7 的错误可见性，从库存恢复 KVID 8 的公开索引，完成 KVID 9 的缺主记录处置。业务审核在此期间没有被代办。重新启动新 HTTP 后，原会话才正式批准 KVID 7，回环 ES 对端记录的可见集合恰好包含两个应公开的视频。[领取与世代规则](14-ledger.md) · [worker 与人工处置](14-worker.md)

**验证码。** Linux 真实二进制通过 STARTTLS 与 AUTH 送出完整 DATA，对端尚未回 250 时关闭该次虚拟机。14 版就绪后对同一邮箱返回原冷却响应，此时台账仍 open。仅有台账 `find` 的账号可列出该代，尝试 acknowledge 返回 `operation_failed`；持有台账 `find,update` 的另一个账号按代和修订确认，旧修订再次确认返回 `changed_or_closed`。open 从 1 变为 0，因果上的结果仍是未获 SMTP 确认，没有触发补发。14 版随后核销新版挑战；它又写下一条没有 deliveryGeneration 的旧格式挑战，在 SMTP greeting 前退出，新版对其核销。两代成功响应字节相同，两个账户均完成真实密码和会话变更。[投递事实与确认语义](15-ledger.md) · [SMTP 确认边界](15-smtp.md)

## 本地证据与复跑

原始运行输出、完整夹具和复跑入口位于 `backend/.cache/architecture-evidence/foundation-review/16/rollback-live/`。四组原始输出分别为 `video-run.txt`、`final-video-run.txt`、`mail-run.txt`、`final-mail-run.txt`。向该目录的 `run.ps1` 传入 `-MongoExecutable` 和本机专用 mongod 的绝对路径，将逐一重跑并生成独立结果目录；需要本机保留经核验的 13–15 归档及原 15 演练的 QEMU/WHPX、Linux 启动材料。临时测试账号、证书、OTP、原始邮件与 Mongo URI 均不进入归档输出。最终候选的实际文件如下。

| `backend/dist/` 本机文件 | SHA-256 |
|---|---|
| `dokidoki-windows-amd64.exe` | `6a8ebcd584077dbbe861c45bf90efa53936c9a8a2c8e503ffe2749523fe0141f` |
| `dokidoki-linux-amd64` | `67df33439500c5d50f20d3ce52b125f9c83381fbf681e45b218f8429c1213774` |
| `video-index-worker-windows-amd64.exe` | `65dee310a7caf4e4ead82d231b71ca4ac592f0be5a57794bcd2ef3345c87796a` |
| `video-index-ops-windows-amd64.exe` | `ea225fac0d072c2df3fd817d20698e978534fac57d6746fb2ae6dd0ecb8e6cd6` |
| `mail-delivery-ops-windows-amd64.exe` | `846633521b9854fd1732ccef22e346da15e08dec6ff4005f65e7fd1aaa44bf28` |

E4 另在本机独立的源、目标副本集进行备份恢复实验，核对 28 个集合、20 条记录、78 个索引以及恢复后仍待处置的邮件事实。此处记录业务回切期间的操作顺序；视频两项耗时仅是指定故障与少量积压下的本机实测。[最终候选的数据治理、Windows 实物和恢复结果](16-data-governance.md) · [运维入口与处置流程](16-operations.md)
