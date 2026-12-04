# 进程入口、部署键与回滚

基线为 `b5b21ea320bffaa4575b11cf595c19c86957f74f`。本页先固定五个可执行入口的运行结果，再给出逐键迁移表。表内目标名称均为待审规格；原版本按本页“现键”装配。[工作负载注册](../../../backend/extensions/catalog) · [HTTP 验收底账](06-http-compat.md)

## 五个进程

所有 main 用 `signal.NotifyContext` 监听 Interrupt 和 SIGTERM。Run 返回错误时 main 显式退出 1，正常 return 的退出码为 0。选集初始化以前的错误没有业务输出。stdout 是任务 JSON 的通道，stderr 是终止诊断通道。日志 time 等动态字段须先验证格式再归一化；上下文、超时、owner、phase 与可选 field 应按实际执行路径核验。[站点入口](../../../backend/cmd/server/main.go) · [一次性任务与监督任务共享逻辑](../../../backend/extensions/assemble/job.go) · [内核 Wait](../../../backend/kernel/host/app.go#L260)

| 命令与选集 | 正常行为和结果 | 故障、取消、已有证据及缺口 | 裁决与代价 |
| --- | --- | --- | --- |
| server / serverfull | Build、host.New、Start 后 Wait。启动预算为 15s 加各正 InitBudget，饱和到最大 duration。健康时监听并响应，信号使 Wait 返回，再用脱离已取消父链的 25s 窗口排空。 | stderr 的一条错误日志为 server stopped，含 profile、assemble/host/start/run/stop、适用时 missing_units 或 owner/field。运行关键任务失败会保留 cause，Stop 失败也加入结果。真实成功、响应探针和取消已有测试；仍需新旧配置与故障时间点的 stderr/exit 对照。[站点执行](../../../backend/extensions/catalog/serverfull/run.go) · [进程测试](../../../backend/cmd/server/main_test.go) | **保持现状**。保留 HTTP 与启动/排空长度，改名成本是重建同一选集并分别验证原拼写和目的名称。 |
| data-maintenance / datamaintain | 一次性 Start 执行 inspect、plan、apply、verify、retention。单个换行结尾的 stdout JSON 总有 mode，分支选择 inspections、repairs 或 asOf/retention。指定报告/修复须确已注册。 | job 可输出 failure=lease_busy、lease_lost、canceled、deadline_exceeded 或 database_or_definition 后失败，底层失败未必有成功形状的列表。无效 mode 在监听/执行前退出 1。当前认证库进程用只读用户执行 inspect、plan、verify，并验证只读 apply 被拒、各集合不变；可写用户修复发号并复跑。改名前后还须对照 retention、检查点换手/崩溃、空报告和输出写失败。[实进程与数据库](../../../backend/tests/compat/maintenance_command_test.go#L94) · [报告实现](../../../backend/extensions/system/mongomaintenance/internal/maintenance/run.go#L46) · [命令测试](../../../backend/cmd/data-maintenance/main_test.go) | **局部重构**维护用途名和配置别名。代价是逐一核对旧 owner 的诊断、已有检查点与进度，不更改恢复算法。 |
| video-index-worker / videoindexworker | 受监督的持续任务，不要求一个成功 stdout JSON。启动后扫描、领取、读取权威状态，调用索引并确认本代结果，收到停止信号排空。 | 非法 poll 配置在正常任务前失败。worker 沿用共享的 maintenance failed 终止日志文案与应用 Wait 的关键任务故障。已有在测试进程装载正式 worker 选集、向独立 HTTP 对端补发已公开和已删记录；仍须独立 worker 二进制信号、远端确认前中断和旧租约到期接管。[真实选集与对端](../../../backend/tests/compat/video_repair_release_test.go#L126) · [进程测试](../../../backend/cmd/video-index-worker/main_test.go) · [工作者](../../../backend/extensions/domains/video/videos/internal/indexworker) | **局部重构**索引读写能力的命名。验证同一上游的身份、读写权限、频率与租约，成本为一轮领取、发布/删除和确认的前后对照。 |
| video-index-ops / videoindexops | 一次性 status、manual、replay、inventory。stdout 按 action 给 status、manual.items/nextAfter、replayed 或 page。manual 单页最多 32 条，status 有 waiting/running/manual/clean 与可选 oldestWaiting。 | 失败有 operation_failed，写报告失败同样返回错误；replayed=false 是已完成操作可观察结果，不能统一转 500。配置所需 ID 与模式相互约束。现有二进制已验证只读 status 不建集合。改名前后还需逐页对照 manual、inventory 及重复 replay。[已执行分支](../../../backend/tests/compat/video_repair_release_test.go#L67) · [模式与输出](../../../backend/extensions/domains/video/videos/internal/indexworker/ops.go#L46) · [参数校验](../../../backend/extensions/domains/video/videos/internal/indexworker/settings.go) · [命令测试](../../../backend/cmd/video-index-ops/main_test.go) | **保持现状**。成本为用原权限重做命令报告和重复申请断言。 |
| mail-delivery-ops / maildeliveryops | 一次性 list/acknowledge。输出 action、UTC before；list 返回 items 和必要时 nextAfter，每页最多 32；acknowledge 输出 acknowledged。使用上次读到的 ID、revision、同一截止时间。 | 变动/已关闭输出 false、changed_or_closed 并失败，底层出错 operation_failed。未来 before 在动作前被拒绝。此命令不重新发送邮件。现有二进制以受限凭据实测 32+2 两页、只读确认拒绝、陈旧/重复确认和成功确认，并检查 stdout/stderr 不含机密、原挑战文档不变。改名前后的取消及随后复读仍须对照。[分权真实二进制](../../../backend/tests/compat/mail_delivery_ops_test.go#L115) · [报告字段和 CAS](../../../backend/extensions/domains/identity/verification/internal/deliveryops/ops.go#L80) · [命令测试](../../../backend/cmd/mail-delivery-ops/main_test.go) | **保持现状**。保留操作者的受限只读面与可复核确认条件，成本为准备相同的受限身份、收据版本与分页边界。 |

一次性任务把工作置于 Start，出错立即返回；正常执行完保留当时的 ctx.Err，另建 25s Stop 上下文。监督程序在正常取消时 Wait 返回宿主记录的结果，Start 中取消、关键故障或失败排空仍会退出 1。四个非站点入口共用结构化 `maintenance failed`，phase 可为 assemble、host、run、stop。改名期间旧公开诊断可由 CLI 显示层按历史调用模式投影，日志不得打印 DSN、用户名、口令、私钥、令牌、收据正文或错误对象中夹带的远端值。四个非站点 cmd 包里的进程测试专查非法配置，跨包测试另覆盖上表所列数据库正反例。server 的 cmd 包测试直接调用 Run，worker 的恢复测试直接装载选集；对同一源码的函数级取消测试与 OS 信号驱动的子进程要分开登记。[统一终止报告](../../../backend/extensions/assemble/job.go#L30) · [实进程拒绝夹具](../../../backend/tests/support/testcheckout)

## 配置装配与别名解析

1. 当前 Source 从工作目录读取 .env，文件缺失允许、解析失败只给安全错误。环境变量在 merge 中覆盖文件，Windows 键按其环境规则处理。assemble 先汇总**所选单元**声明的键交给 Source，Scope.Lookup 只能拿到当前 owner 的配置快照；存在且空串与缺失可区分。后缀选择仅在显式声明时归并非空匹配，不发布候选环境变量名和值。[采样](../../../backend/extensions/system/config/internal/source/dotenv.go) · [选择器](../../../backend/extensions/system/config/internal/section) · [收集与传值](../../../backend/extensions/assemble/start.go#L264) · [所选段](../../../backend/extensions/assemble/bind.go#L77)
2. **局部重构**配置输入声明。在 v2 的向后兼容扩展中由 owner 注册包提供一个外部可调用的、无 I/O 的私有兼容描述入口（清单只写函数名），实际旧拼写和转换器留在该 owner 的 internal。extcatalog 对被选 unit 生成静态调用，核对目的字段属于其公开 section，再由 config 源将该单元的精确别名/已有受限后缀投影给 owner 兼容归并器。它输出**仅 canonical 键**的 section 及安全的诊断字段，不把历史拼写作为新的公共能力、公开清单、跨叶 API 或全域字典。每个实例启动时只采样一份私有环境源；不为每个 unit 复制整份环境，不让适配器自行 getenv。生成器拒绝同一 owner/目标的重复描述、无声明的目的键、未经允许的通配符和未选择 owner 的访问。[当前具名装配约束](05-catalog-architecture.md)
3. **局部重构**等值判断。先对每一个已提供的新键/旧键执行该用途的解析。一个存在时保留它的存在位，另一个缺失时不能注入空串。双给时，字符串与凭据逐字比较，不 trim、不大小写折叠；数字、时间和预算按旧 loader 的有效值比较；老实现原本认定显式空无效的字段继续报错。冲突返回确定的 field 名，兼容模式允许旧脚本继续获得旧 owner/field；均不给时才沿原缺省路径。SMTP 多后缀、机密 JSON 映射、分权搜索、完整 URI/分项以及地址转换见下节专门规则。[既有预算等值解析](../../../backend/contracts/infra/dependency/policy.go) · [配置错误协议](../../../backend/contracts/infra/config/config.go)
4. 稽核或输出配置目录只公布中立字段及其读者，迁移文档保存以下私有旧别名。加载错误的审计可报告用途、owner、field、错误类别。只有选中原适配的进程可读其兼容输入。保留每个部署的旧配置版本以便回退，不能把不可逆转换描述为两个拼写等价。

**诊断由实际输入决定。** 仅使用旧键的部署沿用基线 CLI 的 owner/field 与首错顺序。实现应在归并器中留下受限来源标记（旧/新及静态允许的字段名），由命令的兼容显示层投影，不能让任意异常自报字段。仅新键非法或新旧冲突报新 owner 与 canonical 字段；旧键之间冲突仍按原有规则。先按现有来源规则合并进程环境与 .env，再按用途检查同时存在的两种拼写，不用环境枚举顺序决定赢家。例如旧 MONGO_MAINTENANCE_MODE 显式为空仍应失败；新旧均为 inspect 可启动；旧 inspect、新 apply 应在装配期失败、保留原数据且不执行修复。五个命令均应检验 stderr 中没有输入值。[安全配置错误](../../../backend/extensions/assemble/start.go#L139) · [维护配置](../../../backend/extensions/system/mongomaintenance/internal/maintenance/run.go)

**旧机密资源映射的归属。** 凭据、位置与端点的旧拼写由所选 provider 私有转换。仅两条旧站点资源别名需要产品知识：在 serverfull 的私有配置组合处，只有选中原站点/读者组合才将它们归入 SECRET_RESOURCE_BINDINGS 的 console.staging-backend 条目，送入选中读者的受限 section。域、数据库宿主、通用配置源以及 secretreader 的新根包/内部 SDK 均不用识别这个旧名与逻辑名的对应。新版 reader 只按输入映射表查找；正常的未绑定情形仍有明确返回。不能通过在公共 profile.json 或全局环境字典硬编码旧拼写来实现兼容。[现状证据与目标](02-integrations-platform.md)

## 全部配置选择器

五个正式选集的并集含 **121** 项（含一个受限后缀选择器）。S=serverfull 109、D=datamaintain 16、M=maildeliveryops 15、I=videoindexops 18、W=videoindexworker 34；minimal 为空。样例中实际赋值 56 项，另有 11 行 `# KEY=…`，其余 selector 即使未列为赋值行，也仍按清单列出。“—”仅表示没有赋值行，样例文字也可能提到该键。[部署样例](../../../backend/.env.example) · [空选集](../../../backend/extensions/catalog/minimal/profile.json)

“保持”是**保持现状**，稳定业务/协议设置的既有语义继续由原 owner 解析，成本为维持旧值域。“迁移”是**局部重构**，收益为调用者只见用途与资源，成本为上节限定别名、冲突与回滚双读。维护三键沿用同样的局部重构，动作、检查点和值域保持。DATABASE_* 指现有 Mongo 连接的部署入口，在原选集内解析相同的驱动、库、认证和 TLS。

| 现键（链接为基线清单） | 读选集 | 样例赋值 | 目标／裁决 | 缺失、空值与约束 |
| --- | --- | --- | --- | --- |
| [*_EMAIL_SENDER_ADDRESS](../../../backend/extensions/integrations/smtp/extension.json#L35) | S | — | `MAIL_FROM_ADDRESS` · 迁移 | 非空标准地址优先，缺失或空回退非空后缀值；只在这些值一致时采用。 |
| [ACCOUNTS_BCRYPT_COST](../../../backend/extensions/domains/identity/accounts/extension.json#L39) | S | [赋值空](../../../backend/.env.example#L66) | 原名 · 保持 | 缺失/空默认 8，显式须在 bcrypt 算法范围。 |
| [ACCOUNTS_BCRYPT_MAX_IN_FLIGHT](../../../backend/extensions/domains/identity/accounts/extension.json#L40) | S | [赋值空](../../../backend/.env.example#L67) | 原名 · 保持 | 缺失/空无额外上限，显式非负整数。 |
| [ADMISSION_ALLOWED_ORIGINS](../../../backend/extensions/platform/webpolicy/extension.json#L68) | S | [赋值空](../../../backend/.env.example#L62) | 原名 · 保持 | 策略空沿用原观察/限流行为；CIDR、完整 origin、执行类别各自校验。无选中执行类别时只观察。 |
| [ADMISSION_ENFORCE_ORIGIN](../../../backend/extensions/platform/webpolicy/extension.json#L68) | S | [赋值空](../../../backend/.env.example#L64) | 原名 · 保持 | 策略空沿用原观察/限流行为；CIDR、完整 origin、执行类别各自校验。无选中执行类别时只观察。 |
| [ADMISSION_LOGIN_POLICY](../../../backend/extensions/platform/webpolicy/extension.json#L68) | S | [赋值空](../../../backend/.env.example#L56) | 原名 · 保持 | 策略空沿用原观察/限流行为；CIDR、完整 origin、执行类别各自校验。无选中执行类别时只观察。 |
| [ADMISSION_MAIL_POLICY](../../../backend/extensions/platform/webpolicy/extension.json#L68) | S | [赋值空](../../../backend/.env.example#L58) | 原名 · 保持 | 策略空沿用原观察/限流行为；CIDR、完整 origin、执行类别各自校验。无选中执行类别时只观察。 |
| [ADMISSION_REGISTER_POLICY](../../../backend/extensions/platform/webpolicy/extension.json#L68) | S | [赋值空](../../../backend/.env.example#L57) | 原名 · 保持 | 策略空沿用原观察/限流行为；CIDR、完整 origin、执行类别各自校验。无选中执行类别时只观察。 |
| [ADMISSION_SIGNING_POLICY](../../../backend/extensions/platform/webpolicy/extension.json#L68) | S | [赋值空](../../../backend/.env.example#L59) | 原名 · 保持 | 策略空沿用原观察/限流行为；CIDR、完整 origin、执行类别各自校验。无选中执行类别时只观察。 |
| [ADMISSION_TRUSTED_PROXIES](../../../backend/extensions/platform/webpolicy/extension.json#L68) | S | [赋值空](../../../backend/.env.example#L61) | 原名 · 保持 | 策略空沿用原观察/限流行为；CIDR、完整 origin、执行类别各自校验。无选中执行类别时只观察。 |
| [AUDIT_DATABASE](../../../backend/extensions/system/auditstore/extension.json#L12) | S | [赋值空](../../../backend/.env.example#L13) | 原名 · 保持 | 六项全空禁用；启用则库、角色、用户、绝对 journal 路径、保留天数成组校验，容量为空用私有缺省。 |
| [AUDIT_JOURNAL_CAPACITY](../../../backend/extensions/system/auditstore/extension.json#L17) | S | [赋值空](../../../backend/.env.example#L18) | 原名 · 保持 | 六项全空禁用；启用则库、角色、用户、绝对 journal 路径、保留天数成组校验，容量为空用私有缺省。 |
| [AUDIT_JOURNAL_PATH](../../../backend/extensions/system/auditstore/extension.json#L16) | S | [赋值空](../../../backend/.env.example#L17) | 原名 · 保持 | 六项全空禁用；启用则库、角色、用户、绝对 journal 路径、保留天数成组校验，容量为空用私有缺省。 |
| [AUDIT_READER_ROLE](../../../backend/extensions/system/auditstore/extension.json#L14) | S | [赋值空](../../../backend/.env.example#L15) | 原名 · 保持 | 六项全空禁用；启用则库、角色、用户、绝对 journal 路径、保留天数成组校验，容量为空用私有缺省。 |
| [AUDIT_READER_USER](../../../backend/extensions/system/auditstore/extension.json#L13) | S | [赋值空](../../../backend/.env.example#L16) | 原名 · 保持 | 六项全空禁用；启用则库、角色、用户、绝对 journal 路径、保留天数成组校验，容量为空用私有缺省。 |
| [AUDIT_RETENTION_DAYS](../../../backend/extensions/system/auditstore/extension.json#L15) | S | [赋值空](../../../backend/.env.example#L14) | 原名 · 保持 | 六项全空禁用；启用则库、角色、用户、绝对 journal 路径、保留天数成组校验，容量为空用私有缺省。 |
| [AWS_SECRET_ACCESS_KEY](../../../backend/extensions/integrations/awssecrets/extension.json#L13) | S | — | `SECRET_ACCESS_ID` · 迁移 | 由选中的读机密适配保管；缺值沿用其未配置/不可用行为，不向 HTTP、诊断传递凭据。 |
| [AWS_SECRET_ACCESS_SECRET](../../../backend/extensions/integrations/awssecrets/extension.json#L14) | S | — | `SECRET_ACCESS_KEY` · 迁移 | 由选中的读机密适配保管；缺值沿用其未配置/不可用行为，不向 HTTP、诊断传递凭据。 |
| [AWS_SECRET_NAME](../../../backend/extensions/integrations/awssecrets/extension.json#L16) | S | — | `SECRET_RESOURCE_BINDINGS` · 迁移 | 映射表只取 console.staging-backend。两种旧资源名按存在位逐字比较，显式空也参与。 |
| [AWS_SECRET_REGION](../../../backend/extensions/integrations/awssecrets/extension.json#L12) | S | — | `SECRET_LOCATION` · 迁移 | 由选中的读机密适配保管；缺值沿用其未配置/不可用行为，不向 HTTP、诊断传递凭据。 |
| [AWS_STAGING_BACKEND_SECRET_ID](../../../backend/extensions/integrations/awssecrets/extension.json#L17) | S | [注释空](../../../backend/.env.example#L118) | `SECRET_RESOURCE_BINDINGS` · 迁移 | 映射表只取 console.staging-backend。两种旧资源名按存在位逐字比较，显式空也参与。 |
| [CF_IMAGES_ENDPOINT_URL](../../../backend/extensions/integrations/cfimages/extension.json#L18) | S | [赋值空](../../../backend/.env.example#L89) | `IMAGE_UPLOAD_ENDPOINT` · 迁移 | 完整 endpoint 或 Bearer 字符串；缺任一项签发失败。沿用上游相同 origin 约束。 |
| [CF_IMAGES_TOKEN](../../../backend/extensions/integrations/cfimages/extension.json#L19) | S | [赋值空](../../../backend/.env.example#L90) | `IMAGE_UPLOAD_BEARER_TOKEN` · 迁移 | 完整 endpoint 或 Bearer 字符串；缺任一项签发失败。沿用上游相同 origin 约束。 |
| [CF_STREAM_TOKEN](../../../backend/extensions/integrations/cfstream/extension.json#L15) | S | [赋值空](../../../backend/.env.example#L92) | `VIDEO_UPLOAD_BEARER_TOKEN` · 迁移 | 完整 endpoint 或 Bearer 字符串；缺任一项签发失败。沿用上游相同 origin 约束。 |
| [CF_STREAM_TUS_ENDPOINT_URL](../../../backend/extensions/integrations/cfstream/extension.json#L14) | S | [赋值空](../../../backend/.env.example#L91) | `VIDEO_UPLOAD_ENDPOINT` · 迁移 | 完整 endpoint 或 Bearer 字符串；缺任一项签发失败。沿用上游相同 origin 约束。 |
| [CORS_ALLOWED_ORIGINS](../../../backend/extensions/platform/webpolicy/extension.json#L20) | S | [赋值空](../../../backend/.env.example#L51) | 原名 · 保持 | 缺失/空沿用根域、同源及开发回环；显式清单逐项验证。 |
| [DEPENDENCY_AWSSECRETS_POLICY](../../../backend/extensions/integrations/awssecrets/extension.json#L19) | S | — | `SECRET_READ_DEPENDENCY_POLICY` · 迁移 | 空串相当于零策略。新旧均在时按解析后的四字段比；等价时合并，任一非法/不等时报字段。 |
| [DEPENDENCY_CFIMAGES_POLICY](../../../backend/extensions/integrations/cfimages/extension.json#L17) | S | — | `IMAGE_SIGNING_DEPENDENCY_POLICY` · 迁移 | 空串相当于零策略。新旧均在时按解析后的四字段比；等价时合并，任一非法/不等时报字段。 |
| [DEPENDENCY_CFSTREAM_POLICY](../../../backend/extensions/integrations/cfstream/extension.json#L13) | S | — | `VIDEO_UPLOAD_DEPENDENCY_POLICY` · 迁移 | 空串相当于零策略。新旧均在时按解析后的四字段比；等价时合并，任一非法/不等时报字段。 |
| [DEPENDENCY_ELASTICVIDEO_POLICY](../../../backend/extensions/integrations/elasticvideo/extension.json#L13) | SW | — | `VIDEO_INDEX_DEPENDENCY_POLICY` · 迁移 | 空串相当于零策略。新旧均在时按解析后的四字段比；等价时合并，任一非法/不等时报字段。 |
| [DEPENDENCY_SMTP_POLICY](../../../backend/extensions/integrations/smtp/extension.json#L29) | S | — | `EMAIL_DELIVERY_DEPENDENCY_POLICY` · 迁移 | 空串相当于零策略。新旧均在时按解析后的四字段比；等价时合并，任一非法/不等时报字段。 |
| [DOKIDOKI_EMAIL_SENDER_ADDRESS](../../../backend/extensions/integrations/smtp/extension.json#L34) | S | [赋值空](../../../backend/.env.example#L78) | `MAIL_FROM_ADDRESS` · 迁移 | 非空标准地址优先，缺失或空回退非空后缀值；只在这些值一致时采用。 |
| [ELASTICSEARCH_ADMIN_PASSWORD](../../../backend/extensions/integrations/elasticvideo/extension.json#L16) | SW | [赋值空](../../../backend/.env.example#L97) | `VIDEO_SEARCH_SHARED_PASSWORD` · 迁移 | 四个分权字段有任一非空，四项必须全；共享凭据仅走旧回退。节点列表保留顺序，默认 HTTPS。 |
| [ELASTICSEARCH_ADMIN_USERNAME](../../../backend/extensions/integrations/elasticvideo/extension.json#L15) | SW | [赋值空](../../../backend/.env.example#L96) | `VIDEO_SEARCH_SHARED_USER` · 迁移 | 四个分权字段有任一非空，四项必须全；共享凭据仅走旧回退。节点列表保留顺序，默认 HTTPS。 |
| [ELASTICSEARCH_CLUSTER_HOST](../../../backend/extensions/integrations/elasticvideo/extension.json#L14) | SW | [赋值空](../../../backend/.env.example#L95) | `VIDEO_SEARCH_ENDPOINTS` · 迁移 | 四个分权字段有任一非空，四项必须全；共享凭据仅走旧回退。节点列表保留顺序，默认 HTTPS。 |
| [ELASTICSEARCH_READ_PASSWORD](../../../backend/extensions/integrations/elasticvideo/extension.json#L19) | SW | [赋值空](../../../backend/.env.example#L100) | `VIDEO_SEARCH_READ_PASSWORD` · 迁移 | 四个分权字段有任一非空，四项必须全；共享凭据仅走旧回退。节点列表保留顺序，默认 HTTPS。 |
| [ELASTICSEARCH_READ_USERNAME](../../../backend/extensions/integrations/elasticvideo/extension.json#L18) | SW | [赋值空](../../../backend/.env.example#L99) | `VIDEO_SEARCH_READ_USER` · 迁移 | 四个分权字段有任一非空，四项必须全；共享凭据仅走旧回退。节点列表保留顺序，默认 HTTPS。 |
| [ELASTICSEARCH_VIDEO_INDEX](../../../backend/extensions/integrations/elasticvideo/extension.json#L17) | SW | [赋值空](../../../backend/.env.example#L114) | `VIDEO_SEARCH_TARGET` · 迁移 | 空值交给旧索引发现；显式名字拒绝通配、分隔符及非法前缀。 |
| [ELASTICSEARCH_WRITE_PASSWORD](../../../backend/extensions/integrations/elasticvideo/extension.json#L21) | SW | [赋值空](../../../backend/.env.example#L102) | `VIDEO_SEARCH_WRITE_PASSWORD` · 迁移 | 四个分权字段有任一非空，四项必须全；共享凭据仅走旧回退。节点列表保留顺序，默认 HTTPS。 |
| [ELASTICSEARCH_WRITE_USERNAME](../../../backend/extensions/integrations/elasticvideo/extension.json#L20) | SW | [赋值空](../../../backend/.env.example#L101) | `VIDEO_SEARCH_WRITE_USER` · 迁移 | 四个分权字段有任一非空，四项必须全；共享凭据仅走旧回退。节点列表保留顺序，默认 HTTPS。 |
| [EMAIL_DELIVERY_DEPENDENCY_POLICY](../../../backend/extensions/integrations/smtp/extension.json#L28) | S | [注释空](../../../backend/.env.example#L42) | 原名 · 保持 | 空串相当于零策略。新旧均在时按解析后的四字段比；等价时合并，任一非法/不等时报字段。 |
| [GENERAL_2FA_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS](../../../backend/extensions/domains/identity/verification/extension.json#L52) | S | — | 原名 · 保持 | 缺失、空或 0 取 55 秒；显式必须为非负整数，秒/毫秒字段的 duration 换算不得溢出。 |
| [GENERAL_2FA_EMAIL_VERIFICATION_CODE_DAILY_MAX_CREATE_ATTEMPTS](../../../backend/extensions/domains/identity/verification/extension.json#L50) | S | — | 原名 · 保持 | 缺失、空或 0 取 5 次；显式必须为非负整数，秒/毫秒字段的 duration 换算不得溢出。 |
| [GENERAL_2FA_EMAIL_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS](../../../backend/extensions/domains/identity/verification/extension.json#L51) | S | — | 原名 · 保持 | 缺失、空或 0 取 5 次；显式必须为非负整数，秒/毫秒字段的 duration 换算不得溢出。 |
| [GENERAL_2FA_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS](../../../backend/extensions/domains/identity/verification/extension.json#L19) | SD | — | 原名 · 保持 | 缺失、空或 0 取 30 分钟；显式必须为非负整数，秒/毫秒字段的 duration 换算不得溢出。 |
| [GENERAL_2FA_TOTP_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS](../../../backend/extensions/domains/identity/verification/extension.json#L54) | S | — | 原名 · 保持 | 缺失、空或 0 取 5 次；显式必须为非负整数，秒/毫秒字段的 duration 换算不得溢出。 |
| [GENERAL_2FA_TOTP_VERIFICATION_CODE_MAX_VERIFIER_COOLINGDOWN_MILLISECONDS](../../../backend/extensions/domains/identity/verification/extension.json#L57) | S | — | 原名 · 保持 | 缺失、空或 0 取 30 分钟；显式必须为非负整数，秒/毫秒字段的 duration 换算不得溢出。 |
| [GENERAL_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS](../../../backend/extensions/domains/identity/verification/extension.json#L48) | S | — | 原名 · 保持 | 缺失、空或 0 取 55 秒；显式必须为非负整数，秒/毫秒字段的 duration 换算不得溢出。 |
| [GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_CREATE_ATTEMPTS](../../../backend/extensions/domains/identity/verification/extension.json#L46) | S | — | 原名 · 保持 | 缺失、空或 0 取 3 次；显式必须为非负整数，秒/毫秒字段的 duration 换算不得溢出。 |
| [GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS](../../../backend/extensions/domains/identity/verification/extension.json#L47) | S | — | 原名 · 保持 | 缺失、空或 0 取 5 次；显式必须为非负整数，秒/毫秒字段的 duration 换算不得溢出。 |
| [GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS](../../../backend/extensions/domains/identity/verification/extension.json#L18) | SD | — | 原名 · 保持 | 缺失、空或 0 取 30 分钟；显式必须为非负整数，秒/毫秒字段的 duration 换算不得溢出。 |
| [HISTORY_WATCH_MODE](../../../backend/extensions/domains/library/history/extension.json#L71) | S | [注释](../../../backend/.env.example#L108) | 原名 · 保持 | 空/coalesce 归并至持久确认，sync 为逐次写入。 |
| [IMAGE_SIGNING_DEPENDENCY_POLICY](../../../backend/extensions/integrations/cfimages/extension.json#L16) | S | [注释空](../../../backend/.env.example#L38) | 原名 · 保持 | 空串相当于零策略。新旧均在时按解析后的四字段比；等价时合并，任一非法/不等时报字段。 |
| [LOG_CONTROL_CLIENT_CA](../../../backend/extensions/system/http/extension.json#L90) | S | [赋值空](../../../backend/.env.example#L24) | 原名 · 保持 | 单独启用的私有监听；核验环回地址、服务端证书/私钥与客户端 CA，材料不入诊断。 |
| [LOG_CONTROL_LISTEN](../../../backend/extensions/system/http/extension.json#L87) | S | [赋值空](../../../backend/.env.example#L21) | 原名 · 保持 | 单独启用的私有监听；核验环回地址、服务端证书/私钥与客户端 CA，材料不入诊断。 |
| [LOG_CONTROL_SERVER_CERT](../../../backend/extensions/system/http/extension.json#L88) | S | [赋值空](../../../backend/.env.example#L22) | 原名 · 保持 | 单独启用的私有监听；核验环回地址、服务端证书/私钥与客户端 CA，材料不入诊断。 |
| [LOG_CONTROL_SERVER_KEY](../../../backend/extensions/system/http/extension.json#L89) | S | [赋值空](../../../backend/.env.example#L23) | 原名 · 保持 | 单独启用的私有监听；核验环回地址、服务端证书/私钥与客户端 CA，材料不入诊断。 |
| [LOG_LEVEL](../../../backend/extensions/system/telemetry/extension.json#L12) | S | [赋值](../../../backend/.env.example#L9) | 原名 · 保持 | 缺失/空为 info；其他合法字符串为 debug、info、warn、error。 |
| [MONGODB_CLUSTER_HOST](../../../backend/extensions/system/mongo/extension.json#L61) | SDMIW | — | `DATABASE_CLUSTER_HOST` · 迁移 | 分项模式必填，拒绝 @、/、?、#。 |
| [MONGODB_MAX_POOL_SIZE](../../../backend/extensions/system/mongo/extension.json#L62) | SDMIW | [赋值](../../../backend/.env.example#L47) | `DATABASE_MAX_POOL_SIZE` · 迁移 | 缺省 100，须在 1..MaxUint32，保留原数字解析及溢出检查。 |
| [MONGODB_NAME](../../../backend/extensions/system/mongo/extension.json#L63) | SDMIW | [赋值](../../../backend/.env.example#L45) | `DATABASE_NAME` · 迁移 | 必填非空；默写示例 dokidoki 会改变目标库。 |
| [MONGODB_PASSWORD](../../../backend/extensions/system/mongo/extension.json#L64) | SDMIW | — | `DATABASE_PASSWORD` · 迁移 | 分项连接必填，诊断不写值。 |
| [MONGODB_PROTOCOL](../../../backend/extensions/system/mongo/extension.json#L65) | SDMIW | — | `DATABASE_PROTOCOL` · 迁移 | 分项连接默认 mongodb，可选 mongodb+srv。 |
| [MONGODB_TIMEOUT](../../../backend/extensions/system/mongo/extension.json#L66) | SDMIW | [赋值](../../../backend/.env.example#L48) | `DATABASE_TIMEOUT` · 迁移 | 缺省 8s，必须正，三倍初始化预算不能溢出。 |
| [MONGODB_TLS_CA_BASE64](../../../backend/extensions/system/mongo/extension.json#L67) | SDMIW | — | `DATABASE_TLS_CA_BASE64` · 迁移 | CA、证书、私钥均空关闭；启用时完整校验 Base64 与证书配对。 |
| [MONGODB_TLS_CERT_BASE64](../../../backend/extensions/system/mongo/extension.json#L68) | SDMIW | — | `DATABASE_TLS_CERT_BASE64` · 迁移 | CA、证书、私钥均空关闭；启用时完整校验 Base64 与证书配对。 |
| [MONGODB_TLS_KEY_BASE64](../../../backend/extensions/system/mongo/extension.json#L69) | SDMIW | — | `DATABASE_TLS_KEY_BASE64` · 迁移 | CA、证书、私钥均空关闭；启用时完整校验 Base64 与证书配对。 |
| [MONGODB_URI](../../../backend/extensions/system/mongo/extension.json#L70) | SDMIW | [赋值](../../../backend/.env.example#L46) | `DATABASE_URI` · 迁移 | 非空时采用完整 URI，并清除分项用户名、密码；空时按分项构造。 |
| [MONGODB_USERNAME](../../../backend/extensions/system/mongo/extension.json#L71) | SDMIW | — | `DATABASE_USERNAME` · 迁移 | 分项连接必填。 |
| [MONGO_MAINTENANCE_MODE](../../../backend/extensions/system/mongomaintenance/extension.json#L44) | D | — | `MAINTENANCE_MODE` · 迁移 | 缺失 inspect，显式空无效。 |
| [MONGO_MAINTENANCE_REPAIR](../../../backend/extensions/system/mongomaintenance/extension.json#L45) | D | — | `MAINTENANCE_REPAIR` · 迁移 | 缺失或空运行所选动作；inspect/retention 禁止指定修复，未知 ID 拒绝。 |
| [MONGO_MAINTENANCE_REPORT](../../../backend/extensions/system/mongomaintenance/extension.json#L46) | D | — | `MAINTENANCE_REPORT` · 迁移 | 缺失或空用默认报告；仅 retention 可选已登记报告 ID。 |
| [OUTBOUND_HTTP_CONNECTIONS_PER_HOST](../../../backend/extensions/system/outboundhttp/extension.json#L37) | SW | — | 原名 · 保持 | 仅缺失用缺省，显式空解析失败；时长为正，数量 1..65535，单主机空闲不得超总空闲与单主机连接。 |
| [OUTBOUND_HTTP_DIAL_TIMEOUT](../../../backend/extensions/system/outboundhttp/extension.json#L38) | SW | — | 原名 · 保持 | 仅缺失用缺省，显式空解析失败；时长为正，数量 1..65535，单主机空闲不得超总空闲与单主机连接。 |
| [OUTBOUND_HTTP_HEADER_TIMEOUT](../../../backend/extensions/system/outboundhttp/extension.json#L39) | SW | — | 原名 · 保持 | 仅缺失用缺省，显式空解析失败；时长为正，数量 1..65535，单主机空闲不得超总空闲与单主机连接。 |
| [OUTBOUND_HTTP_IDLE_CONNECTIONS](../../../backend/extensions/system/outboundhttp/extension.json#L35) | SW | — | 原名 · 保持 | 仅缺失用缺省，显式空解析失败；时长为正，数量 1..65535，单主机空闲不得超总空闲与单主机连接。 |
| [OUTBOUND_HTTP_IDLE_PER_HOST](../../../backend/extensions/system/outboundhttp/extension.json#L36) | SW | — | 原名 · 保持 | 仅缺失用缺省，显式空解析失败；时长为正，数量 1..65535，单主机空闲不得超总空闲与单主机连接。 |
| [PROBES_REQUIRE_HOST_READY](../../../backend/extensions/domains/site/probes/extension.json#L18) | S | [赋值](../../../backend/.env.example#L8) | 原名 · 保持 | 缺失只看业务依赖；显式空报字段，有值按 ParseBool，true 加验 host。 |
| [SECRET_READ_DEPENDENCY_POLICY](../../../backend/extensions/integrations/awssecrets/extension.json#L18) | S | [注释空](../../../backend/.env.example#L41) | 原名 · 保持 | 空串相当于零策略。新旧均在时按解析后的四字段比；等价时合并，任一非法/不等时报字段。 |
| [SERVER_ENV](../../../backend/extensions/domains/site/stagingsecrets/extension.json#L18) | S | [赋值](../../../backend/.env.example#L3) | 原名 · 保持 | TLS/CORS 缺失或空按 dev；旧机密适配仅缺失走 dev，应按各消费方分别保留。 |
| [SERVER_HOST](../../../backend/extensions/system/http/extension.json#L13) | S | [赋值](../../../backend/.env.example#L4) | 原名 · 保持 | 缺失或空使用空 host；示例的 127.0.0.1 明确限制监听。 |
| [SERVER_PORT](../../../backend/extensions/system/http/extension.json#L14) | S | [赋值](../../../backend/.env.example#L5) | 原名 · 保持 | 缺失或空 30000，整数 1..65535。 |
| [SERVER_ROOT_URL](../../../backend/extensions/platform/sessionguard/extension.json#L69) | S | [赋值空](../../../backend/.env.example#L52) | 原名 · 保持 | 保留 CORS 策略及会话 Cookie 的域推导。SERVER_ENV 为空或 dev 时 Cookie 为 host-only，其他环境从此键去空白、一个前导点并小写，写与删沿用同一域。[域推导](../../../backend/extensions/platform/sessionguard/internal/cookie/domain.go#L10)。 |
| [SERVER_TLS_MODE](../../../backend/extensions/system/http/extension.json#L15) | S | [赋值](../../../backend/.env.example#L6) | 原名 · 保持 | 缺失或空 direct；direct/proxy。 |
| [SMTP_ENDPOINT](../../../backend/extensions/integrations/smtp/extension.json#L30) | S | [赋值空](../../../backend/.env.example#L74) | `MAIL_DELIVERY_HOST` · 迁移 | 缺失或空在 Load 留空。发送时要求非空主机、用户名、密码、发件地址及可解析端口；587 仅为示例。 |
| [SMTP_PASSWORD](../../../backend/extensions/integrations/smtp/extension.json#L33) | S | [赋值空](../../../backend/.env.example#L77) | `MAIL_DELIVERY_PASSWORD` · 迁移 | 缺失或空在 Load 留空。发送时要求非空主机、用户名、密码、发件地址及可解析端口；587 仅为示例。 |
| [SMTP_PORT](../../../backend/extensions/integrations/smtp/extension.json#L31) | S | [赋值](../../../backend/.env.example#L75) | `MAIL_DELIVERY_PORT` · 迁移 | 缺失或空在 Load 留空。发送时要求非空主机、用户名、密码、发件地址及可解析端口；587 仅为示例。 |
| [SMTP_USER_NAME](../../../backend/extensions/integrations/smtp/extension.json#L32) | S | [赋值空](../../../backend/.env.example#L76) | `MAIL_DELIVERY_USER` · 迁移 | 缺失或空在 Load 留空。发送时要求非空主机、用户名、密码、发件地址及可解析端口；587 仅为示例。 |
| [SSL_CERT](../../../backend/extensions/system/http/extension.json#L16) | S | — | 原名 · 保持 | 与 SSL_KEY 配对；非 dev direct 必须配置。 |
| [SSL_KEY](../../../backend/extensions/system/http/extension.json#L17) | S | — | 原名 · 保持 | 与 SSL_CERT 成对，开发 direct 可生成临时证书。 |
| [TAG_SEARCH_QUERY_TIMEOUT](../../../backend/extensions/domains/video/tags/extension.json#L145) | S | [赋值空](../../../backend/.env.example#L70) | 原名 · 保持 | 缺失/空无额外预算；显式必须为正的 Go duration。 |
| [TELEMETRY_METRICS_LISTEN](../../../backend/extensions/system/http/extension.json#L64) | S | [赋值空](../../../backend/.env.example#L27) | 原名 · 保持 | 空关闭独立指标监听，启用只允许受限监听地址。 |
| [TELEMETRY_TRACE_ORIGINS](../../../backend/extensions/system/observability/extension.json#L15) | S | [赋值空](../../../backend/.env.example#L32) | 原名 · 保持 | 空不向业务端点注入链路；非空列举有效 origin。 |
| [TELEMETRY_TRACE_SAMPLE_RATIO](../../../backend/extensions/system/observability/extension.json#L13) | S | [赋值](../../../backend/.env.example#L30) | 原名 · 保持 | 空或缺失 0.1，必须有限且在 [0,1]。 |
| [TELEMETRY_TRUSTED_PEERS](../../../backend/extensions/system/observability/extension.json#L14) | S | [赋值空](../../../backend/.env.example#L31) | 原名 · 保持 | 空不信任外部父链；非空是逐项解析的 CIDR。 |
| [TELEMETRY_ZIPKIN_URL](../../../backend/extensions/system/observability/extension.json#L12) | S | [赋值空](../../../backend/.env.example#L28) | `TELEMETRY_TRACE_ENDPOINT` · 迁移 | 空停用导出，选中的适配核验允许的 HTTPS 或回环 HTTP endpoint。 |
| [TOTP_ADDITIONAL_WINDOWS](../../../backend/extensions/domains/identity/verification/extension.json#L55) | S | — | 原名 · 保持 | 缺失、空或 0 取 1 个附加窗口；非负整数，受非零部署上限约束。 |
| [TOTP_MAX_ADDITIONAL_WINDOWS](../../../backend/extensions/domains/identity/verification/extension.json#L56) | S | [注释](../../../backend/.env.example#L86) | 原名 · 保持 | 缺失、空或 0 不加部署上限；正整数限制有效 TOTP 附加窗口。 |
| [VALIDATION_DTO_OBSERVE_BUDGET](../../../backend/extensions/platform/validation/extension.json#L17) | S | [赋值空](../../../backend/.env.example#L69) | 原名 · 保持 | 缺失/空无额外阈值；显式必须为正的 Go duration。 |
| [VERIFICATION_DELIVERY_ACTION](../../../backend/extensions/domains/identity/verification/extension.json#L333) | M | — | 原名 · 保持 | 缺失 list；显式空无效；list 或 acknowledge。 |
| [VERIFICATION_DELIVERY_BEFORE](../../../backend/extensions/domains/identity/verification/extension.json#L334) | M | — | 原名 · 保持 | 显式须非零 RFC3339Nano，归 UTC，操作时拒绝未来截止时间。 |
| [VERIFICATION_DELIVERY_ID](../../../backend/extensions/domains/identity/verification/extension.json#L335) | M | — | 原名 · 保持 | 显式须 24 位小写非零 hex；有 ID 必须有 before。 |
| [VERIFICATION_DELIVERY_REVISION](../../../backend/extensions/domains/identity/verification/extension.json#L336) | M | — | 原名 · 保持 | 仅 acknowledge，须正整数；acknowledge 同时必须有 ID。 |
| [VERIFICATION_MAIL_EXPIRY_COPY](../../../backend/extensions/domains/identity/verification/extension.json#L149) | S | [赋值](../../../backend/.env.example#L82) | 原名 · 保持 | 缺失、空、v1 用旧 30 分钟文案；显式 v2 使用实际用途 TTL。 |
| [VIDEO_DETAIL_MODE](../../../backend/extensions/domains/video/videos/extension.json#L110) | S | [注释](../../../backend/.env.example#L104) | 原名 · 保持 | 缺失 direct，显式空非法；direct/shadow/flight/l1。 |
| [VIDEO_DETAIL_PERCENT](../../../backend/extensions/domains/video/videos/extension.json#L112) | S | [注释](../../../backend/.env.example#L106) | 原名 · 保持 | 有效代际下缺失 100，显式 0..100，空非法。 |
| [VIDEO_DETAIL_WRITER_EPOCH](../../../backend/extensions/domains/video/videos/extension.json#L111) | S | [注释空](../../../backend/.env.example#L105) | 原名 · 保持 | direct 不取值；其他模式代际缺省/空回 direct；显式≤96 且受字符约束。 |
| [VIDEO_INDEX_DEPENDENCY_POLICY](../../../backend/extensions/integrations/elasticvideo/extension.json#L12) | SW | [注释空](../../../backend/.env.example#L40) | 原名 · 保持 | 空串相当于零策略。新旧均在时按解析后的四字段比；等价时合并，任一非法/不等时报字段。 |
| [VIDEO_INDEX_REPAIR_ACTION](../../../backend/extensions/domains/video/videos/extension.json#L489) | I | — | 原名 · 保持 | 空或缺失 status，另有 manual、replay、inventory。 |
| [VIDEO_INDEX_REPAIR_ATTEMPT_TIMEOUT](../../../backend/extensions/domains/video/videos/extension.json#L448) | W | — | 原名 · 保持 | 空或缺失用 worker 缺省；有效 Go duration 至少 1ms，单次尝试超时须小于 lease。 |
| [VIDEO_INDEX_REPAIR_BACKOFF](../../../backend/extensions/domains/video/videos/extension.json#L384) | SIW | — | 原名 · 保持 | 缺失采用本叶默认，显式空错误。整毫秒时长至少 1ms，重试上限为正整数，退避≤最大退避。 |
| [VIDEO_INDEX_REPAIR_HOLD](../../../backend/extensions/domains/video/videos/extension.json#L382) | SIW | — | 原名 · 保持 | 缺失采用本叶默认，显式空错误。整毫秒时长至少 1ms，重试上限为正整数，退避≤最大退避。 |
| [VIDEO_INDEX_REPAIR_ID](../../../backend/extensions/domains/video/videos/extension.json#L490) | I | — | 原名 · 保持 | 空不指定；正整≤2^53−1，replay 必填，manual 可作游标，status/inventory 禁止。 |
| [VIDEO_INDEX_REPAIR_INVENTORY_INTERVAL](../../../backend/extensions/domains/video/videos/extension.json#L449) | W | — | 原名 · 保持 | 空或缺失用 worker 缺省；有效 Go duration 至少 1ms，单次尝试超时须小于 lease。 |
| [VIDEO_INDEX_REPAIR_LEASE](../../../backend/extensions/domains/video/videos/extension.json#L383) | SIW | — | 原名 · 保持 | 缺失采用本叶默认，显式空错误。整毫秒时长至少 1ms，重试上限为正整数，退避≤最大退避。 |
| [VIDEO_INDEX_REPAIR_MAX_ATTEMPTS](../../../backend/extensions/domains/video/videos/extension.json#L386) | SIW | — | 原名 · 保持 | 缺失采用本叶默认，显式空错误。整毫秒时长至少 1ms，重试上限为正整数，退避≤最大退避。 |
| [VIDEO_INDEX_REPAIR_MAX_BACKOFF](../../../backend/extensions/domains/video/videos/extension.json#L385) | SIW | — | 原名 · 保持 | 缺失采用本叶默认，显式空错误。整毫秒时长至少 1ms，重试上限为正整数，退避≤最大退避。 |
| [VIDEO_INDEX_REPAIR_POLL](../../../backend/extensions/domains/video/videos/extension.json#L447) | W | — | 原名 · 保持 | 空或缺失用 worker 缺省；有效 Go duration 至少 1ms，单次尝试超时须小于 lease。 |
| [VIDEO_UPLOAD_DEPENDENCY_POLICY](../../../backend/extensions/integrations/cfstream/extension.json#L12) | S | [注释空](../../../backend/.env.example#L39) | 原名 · 保持 | 空串相当于零策略。新旧均在时按解析后的四字段比；等价时合并，任一非法/不等时报字段。 |
| [WEBPOLICY_LIST_ACTIVE](../../../backend/extensions/platform/webpolicy/extension.json#L76) | S | — | 原名 · 保持 | 缺失为 8，显式空报字段；0..128，0 回到直读。 |
| [WEBPOLICY_LIST_WAITING](../../../backend/extensions/platform/webpolicy/extension.json#L76) | S | — | 原名 · 保持 | 缺失为 128，显式空报字段；0..2048，满队列按原失败返回。 |

具体解析见各 owner 的 loader。入口 TLS 把空和缺失归入同一默认，探针布尔值与列表并发上限的显式空会报字段。审计六项全空关闭，启用时检查数据库/角色/用户、清理后的绝对路径、1 至 365000 天保留，容量缺失或空为 10000，显式上限 1000000。[监听和 TLS](../../../backend/extensions/system/http/internal/tls/config.go) · [探针布尔值](../../../backend/extensions/domains/site/probes/extension.go#L56) · [列表预算](../../../backend/extensions/platform/webpolicy/internal/codec/lists.go#L14) · [审计](../../../backend/extensions/system/auditstore/config.go#L15)

入口限流的 rate/burst 配对、策略 JSON、代理 CIDR、来源名单与出站池的超时/连接数分别解析。验证域在自己的配置上应用验证码次数、时间单位与 TOTP 最大窗口。详情缓存、索引操作员、投递操作员分别校验代际、动作/ID 以及截止时间/修订；迁移前后必须在原 owner、原阶段出现相同的有界错误。[入口策略](../../../backend/extensions/platform/webpolicy/internal/ingress/settings.go) · [出站池](../../../backend/extensions/system/outboundhttp/internal/pool/settings.go) · [验证额度](../../../backend/extensions/domains/identity/verification/internal/limits.go#L49) · [视频详情](../../../backend/extensions/domains/video/videos/internal/publicdetail/settings.go) · [索引动作](../../../backend/extensions/domains/video/videos/internal/indexworker/settings.go#L67) · [投递动作](../../../backend/extensions/domains/identity/verification/internal/deliveryops/ops.go#L29)

## 不可互换的值及退场条件

| 边界 | 兼容读、冲突与回切 | 裁决及代价 |
| --- | --- | --- |
| 数据库目标与维护 | DATABASE_URI 与同一实例的 MONGODB_URI 均可用原完整串；为空时沿旧分项组装并验证协议、主机、用户名和密码。连接目标、认证、库名和 TLS 材料均逐项对照。维护 mode 缺失取 inspect，存在但空值失败；指定的 repair/report 仍由现有注册表验明。 | **局部重构**。同一数据库执行同一命令，成本是全串、分项、只读、过期租约的前后验证。回切恢复原二进制和旧键即可继续读取原集合、角色与检查点。[连接解析](../../../backend/extensions/system/mongo/internal/pool/config.go) · [数据库能力边界](04-database-design.md) |
| 图片与视频直传 | 两个 CF_*_ENDPOINT_URL 都是完整上游 URL；配置原样交给同源 client，同一个 Bearer 访问同一账号端点。键表没有独立 account ID；从完整 URL 裁剪账号再重组会丢失路径前缀、查询串或代理地址。双给仅逐字一致才通过。 | **局部重构**。比较调整前后的实际 method、URL、认证和签发头；回切时恢复同一原始 URL/凭据并继续接受既有 Location。成本是同时覆盖原账号端点和带路径前缀的测试端点。[图片请求](../../../backend/extensions/integrations/cfimages/internal/client/direct_upload.go) · [视频创建请求](../../../backend/extensions/integrations/cfstream/internal/client/create.go) |
| 读机密与 AWS 旧名 | 建议 SECRET_RESOURCE_BINDINGS 从逻辑资源映射到原 Secrets Manager 物理名。校验 JSON 对象、重复逻辑键、非字符串值和尾随内容。AWS_STAGING_BACKEND_SECRET_ID 与 AWS_SECRET_NAME 同时存在须逐字相等，显式空参加比较；两者都只对应 console.staging-backend。新映射若含同一资源，复核三者一致，冲突只报字段。Region、凭据及 SDK 请求保持原解析。 | **局部重构**。旧版只消费原单项物理名，回切须恢复与新映射该项等值的旧键。成本是独立覆盖缺失、显式空、空 SecretString、未返回 SecretString 与远端失败。[旧映射与状态](../../../backend/extensions/integrations/awssecrets/extension.go#L19) · [空串冲突](../../../backend/extensions/integrations/awssecrets/extension_test.go) |
| 邮件地址与投递 | 旧 SMTP 先取非空 DOKIDOKI_EMAIL_SENDER_ADDRESS，再用 *_EMAIL_SENDER_ADDRESS 的一致非空值；后缀冲突在 Source 中表现为 selector 缺失。新 MAIL_FROM_ADDRESS 缺失时回放旧算法；已给且与有效旧地址不等时报字段，包括新空旧非空。旧例 KIRAKIRA_EMAIL_SENDER_ADDRESS 通过同一受限选择器。 | **局部重构**部署拼写与投递结果命名。沿用原 SMTP 主机、端口、STARTTLS、认证、挑战/收据与重试次序。成本是比较 pre_send/rejected/accepted/unknown 在业务响应及 CLI 中的投影。回切仍按旧键加载既有地址。[后缀行为](../../../backend/extensions/system/config/internal/section) · [地址优先级](../../../backend/extensions/integrations/smtp/internal/settings_test.go) |
| 搜索凭据与发现 | 四个分权字段均空时走共享旧凭据；任一非空则四个必须配齐，再验证目标名。分权与共享并存时，沿用原选择优先级。目的键按原 cluster host 顺序、HTTPS 缺省、target 和认证信息构造同一上游请求；保留当前目标发现与索引确认顺序。 | **局部重构**。成本为用同一索引分别对照查询、写入、拒绝和超时的 HTTP 结果与 worker 确认。回切恢复原索引名及原读写配置。[分权配置](../../../backend/extensions/integrations/elasticvideo/access.go#L30) |
| 预算、观测与诊断 | 五个 DEPENDENCY_*_POLICY 收入 owner 私有的旧别名，支持空策略、时长等值、拒绝未知/重复字段。TELEMETRY_ZIPKIN_URL 的目的别名仍指向同一 Zipkin v2 端点。历史指标名和追踪协议在既有采集端逐一对照。 | **增量补齐**选集级测试。每个改名项覆盖仅旧、仅新、等价双给、冲突双给、明确空和未选叶不可见，断言启动阶段与脱敏 stderr。回切继续用原 dashboard、告警及采集地址。[现有双拼写选集验证](../../../backend/extensions/catalog/serverfull/vendor_config_test.go) · [验收次序](08-rollout-gates.md) |

滚动替换先发双读实现、保持原值，再在小范围增加等价新配置；以相同数据与客户端覆盖五命令、失权、停止和恢复。确认所有旧进程退出、已有在途票据和租约完成、已有脚本和告警迁移，再移除活跃部署的旧键。留存旧二进制、选集摘要、配置版本和还原输入；需要回切时向旧部署重新提供旧键。冲突计数只按用途记录，不记录值。只有业务确认的兼容窗口到期、观测计数归零且回切演练通过，才单独申请移除 owner 的兼容入口。

[专题索引](README.md) · [底座语义](01-system-contracts.md) · [外部能力](02-integrations-platform.md) · [HTTP 契约](06-http-compat.md) · [分批门禁](08-rollout-gates.md)
