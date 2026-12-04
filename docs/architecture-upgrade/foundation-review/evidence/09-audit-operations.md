# 持久审计与实例日志调级

## 部署输入和启用顺序

| 所有者 | 输入及核对 |
|---|---|
| 数据所有者 | 为本部署指定 `AUDIT_RETENTION_DAYS`。起算点是事实首次存入主审计库时写入的 `confirmedAt`。到期时间以 BSON 日期保存；MongoDB 的 TTL monitor 异步清理。30 天只用于隔离副本集演练。 |
| MongoDB 管理员 | 在与业务库同集群的独立 `AUDIT_DATABASE` 中，预建 `AUDIT_READER_ROLE` 和 `AUDIT_READER_USER`。该用户在审计库中仅绑定该角色，角色的有效权限仅为 `audit-facts` 集合的 `find`。业务应用连接针对该集合需要追加、按主键查重和建 TTL 索引的权限，并能核验指定用户和角色的有效权限。启动预检还验证该连接读取审计库其他集合确实被拒绝。集群管理员承担部署侧授权复核，包括其他特权账号和备份的读取权限。 |
| 实例所有者 | 为每个实例准备可以跨重启挂回的专用私有目录，并显式填写绝对文件路径 `AUDIT_JOURNAL_PATH`。卷需同时限制操作系统身份的读写权限。容量 `AUDIT_JOURNAL_CAPACITY` 按待投记录条数计算，缺省 10000。多实例分别持有自己的日志文件和文件锁。 |
| 运维控制面 | 需要在线调级时显式设置数值环回地址 `LOG_CONTROL_LISTEN`、独立监听端的 PEM 证书和私钥 `LOG_CONTROL_SERVER_CERT`、`LOG_CONTROL_SERVER_KEY`，以及只签发给获准操作员的 `LOG_CONTROL_CLIENT_CA`。证书、专用 CA 的授权及私钥托管由部署管理。未配置这四项时不创建调级监听。 |

应用在 Init 中校验读取角色和 TTL 索引，并打开补投文件。启用审计的实例无法完成这些初始化时会报告启动失败。已有业务实例可继续承载请求，待新实例就绪后再滚动切换。审计的六个配置项全空时，该实例不会创建持久审计资源。[配置解析](../../../../backend/extensions/system/auditstore/config.go) · [权限核验](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/auditstore/internal/ledger/permissions.go) · [配置样例](../../../../backend/.env.example)

## 谁产生事实，谁看得见

| 决策边界 | 检索时应看到的事实 |
|---|---|
| sessionguard、机密读取 | 路径或会话拒绝时，未证明的主体为空。机密读取取得许可后先有 `allowed`，随后同一关联 ID 下有一次读取终态。认证之前的可用性检查不会产生“获准读取”。 |
| 账户、验证和 RBAC | 注册记录新建对象，成功验证身份才记操作者。凭据变更、恢复或备用码消费、角色及路径管理由业务操作的实际结果决定。无匹配删除和提交回执丢失分别以 `unchanged`、`unconfirmed` 表达。 |
| 资料、分组和视频管理 | 受保护的管理读只记动作和裁决。成功写入的旧 `success:false` 分支仍是审计成功。视频等事务的默认事实在重试回调结束后产生，同一 HTTP 请求不为写审计重新执行任何业务操作。 |
| 操作员调级 | 在私有端点通过双向 TLS 验证的客户端证书才形成操作者引用。修改先持久记录许可，再记录操作终态。到期恢复也有事实，并沿用原操作的服务端关联 ID。 |

使用只读主体连到审计库，以 `correlationId` 或动作、时间范围检索 `audit-facts`。可核对的字段有 `action`、`outcome`、`occurredAt`、`confirmedAt`、`expiresAt`，以及存在时的 `actor` 和 `object`。引用采用类型和标识共同派生的 SHA-256 摘要，可由持有原标识的获准读者重复计算。它属于可关联数据，遵循相同的访问和保留规则。Cookie、邮箱验证码、密钥、机密正文、原始 URL 和供应商错误均不进入事实结构。动作及引用类型只能在所属叶代码中用静态字面量声明。[事实协议](../../../../backend/contracts/infra/audit/event.go) · [动作声明守卫](../../../../backend/tests/arch/audit_declarations_test.go)

## 补投、容量与回切

主库确认的记录以唯一事实 ID 只追加。出现可补投的主库故障时，持久适配器把同一事实同步记入本实例的 bbolt 文件；主库或本地提交确认后才返回持久回执。使用 bbolt 可在同一文件事务内更新记录与计数，并在重启后继续读取。完整发行复用现有 Mongo 驱动，补投文件独立于 Mongo 网络。已采用的 bbolt 版本为 v1.5.0。[落库与唯一键](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/auditstore/internal/ledger/mongo.go) · [补投文件](../../../../backend/extensions/system/auditstore/internal/ledger/journal.go) · [bbolt 事务说明](https://pkg.go.dev/go.etcd.io/bbolt@v1.5.0)

容量耗尽或两处均不能持久确认时，兼容发行保留原业务结果并产生固定故障告警。此时存在实际审计缺口。查看 `audit.delivery` 的 `queued`、`capacity`、`unconfirmed` 与 `audit.replay` 的结果，核对卷空间、文件权限和主库写权限。重放只在主库确认同 ID 同事实后删除本地项。补投路径限制同时准入的调用数，并由一个宿主写任务等候磁盘确认。已经开始的系统刷盘可能晚于调用预算完成；超期调用按未确认返回，迟到的事实仍可按原 ID 恢复。卷完全失去响应时，运维需处置挂起的系统 I/O 并保留原卷。给同一 ID 发送不同事实会显式失败。强事务适配测试检查同一 Mongo 客户端和同一会话内的原子提交及回滚，`staged` 只表示会话内已写。生产默认采用提交后记录。[重放循环](../../../../backend/extensions/system/auditstore/internal/ledger/replay.go) · [主库事务与独立补投](../../../../backend/extensions/system/auditstore/internal/ledger/store.go)

回切前先停止调级，停接业务后让在途操作返回。主库可用时完成积压补投；无法排空时保留各实例原卷、权限、审计数据库和已验证的 09 程序。旧实例可以承载原业务，新恢复进程须在前一持有者停止并释放文件锁后，按原库配置接管对应文件。清空审计配置会停止接收和补投；删除文件会丢失尚未确认的事实。已落库的事实继续按其原有到期日期管理。每条默认业务裁决在事务结束后发出，重新发起的业务命令有独立标识。需要强原子提交的发行应在事务重试前确定动作键，并在同一会话中写入同一事实。当前默认发行没有启用强制记账拒绝。

## 运维调级

通过部署的私有端口，使用由专用客户端 CA 验证的运维证书发起 `PUT /level/debug?seconds=60`。支持 `debug`、`info`、`warn`、`error`，有效期为 1 到 3600 秒。主动复位使用 `PUT /level/reset`。成功返回 204，未取得持久审计回执返回 503。每次变更只作用于接到请求的实例，超时或宿主关闭恢复该实例启动时的级别。正式上线前由部署方核对 CA 签发范围，证书轮换通过启动新实例完成。[私有入口](../../../../backend/extensions/system/http/log_control.go) · [租期、复位和审计](../../../../backend/extensions/system/telemetry/control.go) · [批准的部署策略](09-audit-policy.md)
