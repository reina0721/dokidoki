# 批次 3 · 问候、就绪与控制台机密

站点三叶以批次 2 的 `6816fb5` 为基线。完整发行仍通过站点拥有的 GET/HEAD、就绪探针和带 Cookie 的控制台入口运行。问候没有需要迁移的业务状态。探针与机密读取在各自的业务包内用标准 context 执行，两包的实际编译依赖都不含 net/http 或 contracts/transport。[逐域底账](../wire-inventory.md) · [固定控制台调用](../../../../.references/console/src/api/Secret/ConsoleSecretController.ts)

| 叶与生产版本 | 直接行为 | 完整发行与持久副作用 |
|---|---|---|
| greeting，`3b210cf` | 静态问候由叶内的处理函数生成；两个路径都显式注册 GET 和 HEAD。 | `TestExplicitGreetingHEAD` 的四种请求通过，整个 compat 包的这次运行用时 1.645 秒。[路由](../../../../backend/extensions/domains/site/greeting/extension.go) |
| probes，`1227449` | 业务状态持有每实例的两秒时限、在途检查和等待者计数。测试在依赖读取尚未返回时令 host 进入排空，确认旧检查即使成功也不能报告可就绪。宿主依旧监督并终止实际运行的工作者。 | 六发行逐项生成和校验。真正访问网络的完整发行匿名矩阵及外部构建反查通过，分别用时 0.84、19.43 秒。两条探针保留原状态码、正文与缓存头。[状态](../../../../backend/extensions/domains/site/probes/internal/readiness/state.go) · [宿主接线](../../../../backend/extensions/domains/site/probes/internal/readiness.go) |
| stagingsecrets，`7c8e485` | 操作区分环境、读者、缺名、读取失败、无效对象及授权拒绝。来源准入、已验证身份、审计允许、原始读取、审计终态仍按原顺序执行。替代读者发生错误时，用例丢弃半份对象。取消和超时保留成因。 | 六发行逐项生成和校验。生成站点的准入、HTTPS 审计、请求观测和 111 路由匿名矩阵通过，合计 13.056 秒。审计核实八个关联号内的十一条事实，读者与写者分别使用数据库权限。[用例](../../../../backend/extensions/domains/site/stagingsecrets/internal/read/authorized.go) · [旧协议输出](../../../../backend/extensions/domains/site/stagingsecrets/internal/http/response.go) |

## 机密读取的旧版对照与反例

旧版与候选运行同一个独立 HTTPS 夹具。夹具使用实际站点处理器、JSON codec、合成 Cookie 和可计数读者。禁用环境、缺读者、凭据无效及缺物理名各调用读者零次。上游失败、返回数组、空对象及含 null/false 的对象各调用一次。逐分支比对状态、正文原始字节与末尾换行、Content-Type、Cache-Control 及 Set-Cookie 缺席。旧实现 2.117 秒、隔离候选 1.660 秒，随后同一夹具在生产叶重跑通过。[八种原始响应](../../../../backend/extensions/domains/site/stagingsecrets/internal/http/wire_test.go)

独立副本把“解析 JSON 失败”两个空格去掉，服务仍返回 200 并调用一次读者；原始字节断言在 invalid 分支报错。恢复后八种请求全部通过。另以会在 Error/Is/As 上 panic 的替代错误，以及带局部私有值的失败读取检查内容隐藏、审计和结果分类。HTTP 适配器独占旧文案，业务代码只返回分类。[替代错误](../../../../backend/extensions/domains/site/stagingsecrets/internal/http/read_test.go) · [直接业务断言](../../../../backend/extensions/domains/site/stagingsecrets/internal/read/authorized_test.go)

本机日志保存在 `backend/.cache/architecture-evidence/community-evolution/03/`。每叶的 `site-<叶>-production-leaf.txt`、`production-consumer.txt` 和 `site-<叶>.commit` 对应真实生产检出；探针和机密另留 `production-closure.txt` 与六发行 generate/check。旧/新投影对照为 `site-console-content-trial-wire-baseline.txt`、`site-console-site-trial.txt`，故意破坏空格的独立结果为 `site-wire-negative.txt`。
