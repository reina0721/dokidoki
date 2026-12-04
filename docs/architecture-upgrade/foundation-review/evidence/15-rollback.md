# 批次 15 · SMTP 结果未明窗口的实物回切

真实 SMTP 接收端已通过 STARTTLS 与 AUTH 验证并读完一封验证码邮件，尚未发送 DATA 最终 250 时，演练强制关闭正在提供 HTTPS 的 Linux 客体。客户端未收到成功响应。新建的认证副本集中，挑战内容与同一代际的 `reserved/pending` 声明均已提交。随后在同一库使用冻结的 Windows 14、15 两版服务校验两个方向的挑战兼容，并用第 15 批独立运维命令处理未结声明。最终只有一次完整 DATA。[投递事实分类](15-smtp.md) · [持久声明](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/mongo/statement/ledger.go)

| 本地实物 | SHA-256 | 实际操作 |
| --- | --- | --- |
| 15，Linux amd64 HTTP | `0e28f2c344661ebafc2cbcc52300c153ca03ff6a8f1034697c98762ee4a49d27` | 用专属 guest 信任的短期服务器证书发送 STARTTLS 邮件。收到完整 MIME 后模拟掉电。 |
| 14，Windows amd64 HTTP | `ec7adcc47bcc4e80e22a966331592097d460a9af7db230a78b74f3c1de519459` | HTTPS 就绪，读取 15 的挑战，实际消费已在 SMTP 端收到的验证码。另为第二个隔离账户提交原格式预留，在 SMTP 问候前中断自身进程。 |
| 15，Windows amd64 HTTP | `f20656d33b8c6cecba750faf1fb6cb5409047e31a85fc6d6f0f074cf562f1a90` | HTTPS 就绪，读取及核销 14 遗留的原格式挑战，轮换密码与会话。 |
| 15，Windows amd64 mail-delivery-ops | `45e9b9f6e1aec72d0b27f7162e74d08f654149b7766955375b0a59a069c91633` | 使用仅对声明集合拥有 find 或 find/update 权限的两个角色执行 list、acknowledge 和旧修订号复核。 |

1. 固定 SHA-256 后启动本次独占、带认证的 MongoDB 副本集，另生成回环证书及各角色临时凭据。Linux 产品运行于本地 QEMU/WHPX 客体，内核没有默认路由，只连接本机测试端。只有 Linux 子进程通过 `SSL_CERT_FILE` 信任演练证书。Windows 生产实物使用其原有 SMTP 信任策略，本次完整 STARTTLS 成功窗口在 Linux 实物上实测。
2. 在 SMTP 接收端读完并解码验证码后暂缓最终应答，先核对 Mongo 已提交的预留与声明，再中断该客体。保留的声明如实报告 `reserved/pending`。无法从此记录判明远端是否实际收件，它正是要交给人工的未决窗口。
3. 通过运维命令列出这一个未结项，沿同一截止时刻、同一 ID 和修订号执行确认。重复使用旧修订号返回非零。确认后待处理数从 1 变为 0，挑战 BSON 完整字节相同，SMTP 接收数仍为 1。演练以实际声明的数据库毫秒时间确定截止并等待操作机到达该时刻，避免两台虚拟时钟的微小偏差让测试偶发读取空页。[人工动作的 CAS](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/statement/ops.go) · [命令](../../../../backend/cmd/mail-delivery-ops/main.go)
4. 回切 14 的 HTTPS 服务以原发码端点验证冷却，并以真实邮件中的六位码调用 `/user/forgot/password`。再让 14 为另一个隔离账户真实预留，在本机服务端发送 SMTP 问候前终止该进程。此码没有经 SMTP 投递，演练从专属库取得原格式码，专门验证 15 的读取与核销。15 启动后同样命中冷却，并成功核销这条没有 `deliveryGeneration` 的旧记录。两版冷却响应、找回密码成功响应逐字相同，两版都将挑战标记已使用、更新真实密码哈希并轮换会话令牌。最终重启的 14 与 15 两个 Windows 服务均收到正常中断信号后退出 0。[挑战预留](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/identity/verification/internal/challenge/reserve.go) · [账号核销与变更](../../../../backend/extensions/domains/identity/accounts/internal/credentials/change.go)

同一组冻结实物连续三轮通过。原始退出与脱敏计数在 `backend/.cache/architecture-evidence/foundation-review/15/crash-rollback.txt`。演练使用同目录的 `windows_harness_test.go`、`guest_test.go`、`peer_test.go`、`crash_rollback_test.go`，以及 `14/server-rollback.exe`、15 的三个候选实物和本机专属测试工具；临时 TLS 私钥和 Mongo 凭据仅进入受限临时目录或进程环境。复跑时将 `DOKI_ROLLBACK_EVIDENCE` 和 `DOKIDOKI_TEST_MONGOD_EXE` 设为各自绝对路径，从仓库根运行下列命令。

```powershell
.\backend\tools\go.ps1 -C .cache/architecture-evidence/foundation-review/15 test -count=3 -timeout=150s -v -run '^TestMailDataCrashRollbackAndOperator$' windows_harness_test.go guest_test.go peer_test.go crash_rollback_test.go
```
