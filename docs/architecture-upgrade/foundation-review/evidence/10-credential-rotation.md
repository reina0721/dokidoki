# 批次 10　出站凭据的作用域与轮换

生产凭据由部署负责人创建和撤销。以下实测使用测试生成的两代凭据、回环 TLS 服务和正常客户端。每个阶段都从原有业务端口发起调用。应用启动时读取自己的配置快照，等待中的请求继续使用已绑定的实例。测试证据能说明请求使用了哪个身份、抵达了哪个操作、何时被拒绝。云账号和生产邮件服务的实际授权需在对应管理端核对。

| 输入的所有者与消费端 | 权限按什么划分 | 隔离验证 |
|---|---|---|
| `integrations.cfimages.sign` 为头像、动态分组封面及视频封面签发 | Images 令牌只交给所配置账号的 Direct Upload 创建端点。浏览器收到的上传 URL 可以指向独立上传域。视频业务的 Stream 令牌只交给 `integrations.cfstream.create` 的 TUS 创建端点。沿用 05 批准的凭据同源限制。 | 两种真实适配各执行 6 次 TLS 请求。上游仅在令牌有效且操作正确时签发，分别完成 4 次。拒绝均出现在签发之前。[Images](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/rotation_test.go) · [Stream](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfstream/rotation_test.go) |
| `integrations.elasticvideo.index` 提供检索和写入两个现有端口 | 显式分权时配置 `ELASTICSEARCH_READ_USERNAME/PASSWORD` 与 `ELASTICSEARCH_WRITE_USERNAME/PASSWORD` 两对字段。四项都空时继续接受原部署的 `ELASTICSEARCH_ADMIN_*`。任一分权字段有值就要求配齐，只报告缺失的键。显式指定目标索引可省去发现权限；自动发现只使用检索身份，产生的单一目标名供两个端口共用。写入身份无需额外的元数据发现权限。部署预建目标索引或别名，并分别核对两种身份对该目标的权限。 | HTTPS 上的检索、同步 PUT 和按 kvid 删除分别走过轮换三阶段。18 次请求，12 次完成；读端口只暴露 Reader 的方法，写端口只暴露 Writer 的方法。删除 API 内部还需要目标索引的读取与删除权限。自动发现涉及 `view_index_metadata`。[装配](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/access.go) · [用例](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/elasticvideo/rotation_test.go) · [删除操作权限](https://www.elastic.co/docs/api/elasticsearch/operation/operation-delete-by-query) · [元数据权限](https://www.elastic.co/docs/api/elasticsearch/operation/operation-indices-resolve-index) |
| `integrations.awssecrets.read` 为 stagingsecrets 提供读取 | 部署将 `secretsmanager:GetSecretValue` 限定在该部署配置的机密上。客户管理的 KMS 密钥还需要对该键的 `kms:Decrypt`。业务入口仍执行自身的路径和会话判定。 | SDK 发出签名请求，回环接收器核对动作、目标及 SigV4。8 个请求中 4 次取得结果，撤销、错误签名及范围外读取均无交付。[AWS 回归](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/awssecrets/rotation_test.go) · [AWS 权限说明](https://docs.aws.amazon.com/secretsmanager/latest/apireference/API_GetSecretValue.html) |
| `integrations.smtp.delivery` 为验证邮件提供投递 | 由供应商限制专用 SMTP 账号的发件身份与投递范围。SMTP 登录名与信封发件地址可以不同。凭据验证在 STARTTLS 成功后进行。 | 6 次 AUTH，4 次完成 DATA；两次不获准的调用在信封前结束。已确认投递的 QUIT 语义仍由已有 SMTP 验收覆盖。[SMTP 回归](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/acceptance/rotation_test.go) |
| Mongo 连接、审计读者和调级控制面 | Mongo 客户端由 `system.mongo.pool` 取得，审计读者是独立数据库中的独立账号。mTLS 客户端 CA 与业务入口分开。运维分别轮换、滚动连接池及证书。应用不替运维修改数据库用户、角色或云授权。 | 实际认证副本集、限权读写、独立读者与控制面验收沿用 09 的证据。断开已有连接与拒绝新连接属于两个可单独验证的操作。[审计部署及权限](09-audit-operations.md) |

## 部署窗口

1. 盘点每个正在运行的发行和任务所消费的通道，记录凭据版本号及目标账号、资源、期限。旧版服务仍读取旧配置名称的，先保留可用的旧配置。
2. 供应商启用第二个最小权限身份，启一台绑定新版本配置的候选实例。两种实例在交接窗内都能完成各自批准的操作。用隔离账户或预先约定的一次操作核对，不重复回放生产签发、发信和索引变更。
3. 转移流量，排空旧客户端和在途请求。在上游撤销旧身份后，以独立的新连接确认旧身份已被拒绝。若仍有存续会话，按供应商提供的会话撤销机制处理。
4. 交接窗内可切回旧实例；撤销后重新部署旧二进制时须给它已生效的受限身份及其能读取的字段。原 ES 单身份版本若必须恢复，单独配置有必要读写权限的恢复实例。记录从授权方得到的操作结果和时间，只存版本引用。

入口、域与日志均不读取集成密码。对新用途的授权由对应集成和部署负责人复核。[示例配置](../../../../backend/.env.example) · [凭据验证辅助](../../../../backend/tests/support/credentialtest/rotation.go) · [批次实施门禁](../implementation.md)
