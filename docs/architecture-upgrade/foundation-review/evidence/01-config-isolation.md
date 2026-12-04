# 批次 01 配置与测试隔离

**阶段实测。** 本页保留首次真实消费者、兼容边界及定向检查入口，最终候选的完整结果见[集中验收](16-final.md)。[实施计划](../implementation.md) · [共同门禁](../gates.md)

| 变更 | 消费及核对 |
|---|---|
| 发件地址历史输入 | 只有 `integrations.smtp.delivery` 声明后缀输入。选定后，配置源只把所有匹配非空值一致时的一项送入私有 Section。SMTP 优先选非空标准键，再使用该后缀输入。保留源文件与进程的覆盖关系，Windows 环境键沿原规则处理。[SMTP 清单](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/extension.json) · [选中键的投影](../../../../backend/extensions/system/config/internal/section/select.go) · [SMTP 读取](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/settings.go) |
| 现行选集与配置演进 | `extcatalog config -profile serverfull` 在批次 01 的选集上从已验证的声明/函数签名列出 12 个配置 owner、49 个不同字面键及一个后缀输入。minimal 输出空数组。跨 owner 同名键在各自条目可见；工具只读取源码和声明，不读部署值，配置读取、校验或领域策略仍归各叶。[工具与回归](../../../../backend/tools/extcatalog/main_test.go) · [配置字段和缺省](../../../distill-spec.md#外部服务与运行配置) |
| 环境兼容 | HTTP TLS 和 webpolicy 对缺失或显式空 SERVER_ENV 使用 dev。AWS 客户端和 stagingsecrets 仅在键缺失时选择 dev；显式空值不启用机密读取。[TLS](../../../../backend/extensions/system/http/internal/tls/validate_test.go) · [CORS](../../../../backend/extensions/platform/webpolicy/legacy_settings_test.go) · [AWS](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/awssecrets/extension_test.go) · [站点](../../../../backend/extensions/domains/site/stagingsecrets/extension_test.go) |
| 验证码和 TOTP | 普通邮件与 2FA 邮件的秒/毫秒换算分别校验溢出。75 ms / 125 ms 两项在各自到期边界可用，之后 1 ms 失效。TOTP 单次运算沿实际请求 ctx 退出；显式正整数 `TOTP_MAX_ADDITIONAL_WINDOWS` 才启用配置上限，缺失、空和零保持原窗口。自建无期限上下文沿原行为。[配置边界](../../../../backend/extensions/domains/identity/verification/internal/limits_test.go) · [过期语义](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/verification/internal/email/expiry_test.go) · [取消测试](../../../../backend/extensions/domains/identity/verification/internal/proof/rfc6238_test.go) |
| Mongo 启动输入 | 配置读取从原始错误提取声明字段名。超时在乘以三倍初始化预算前检查容量；完整 URI 与分项、显式凭据及 TLS 仍由原池消费。可复用旧部署，不改已有集合和索引。[池配置](../../../../backend/extensions/system/mongo/internal/pool/config.go) · [配置回归](../../../../backend/extensions/system/mongo/api/legacy_settings_test.go) |

测试副本已改为按 Go 源、声明、嵌入资源及实际夹具复制，按编译/运行用途筛选子进程环境。普通编译和无数据库探针不继承专用 URI，实际 Mongo 场景由调用者显式传入。植入合成哨兵后验证副本、已编译程序、子进程与架构证据；反向 HTTP、出站替代与 RBAC matching 分支已回归。[源码与进程环境](../../../../backend/tests/support/testcheckout) · [隔离回归](../../../../backend/tests/compat/checkout_isolation_test.go) · [架构实验](../../../../backend/tests/arch/archive_consumer_test.go)

发件地址的 360 组新旧规则对照和两种实际装配（选入/不选 SMTP）均通过。发行层相加 15 秒和各 owner 预算遇到上溢时使用可表示的最大期限，避免合法的单个预算组合后变成负数。[启动窗口回归](../../../../backend/extensions/catalog/serverfull/run_test.go)

两个 profile 的生成与只读 check 均已执行。verification、Mongo 两个叶在专用可写副本集上通过 17 个包的定向回归。开发证据在 `backend/.cache/architecture-evidence/foundation-review/01/`。回切时恢复同一批的声明、绑定、配置源和消费代码；旧版仍读取原发件地址配置，独立的 TOTP 预算键可留空。部署持久数据无需转换。
