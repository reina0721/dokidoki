# 四象限的主动依赖与公共契约

[六选集邻接表](dependency-inventory.md)给出每条声明边，[域与仓储](domain-storage.md)追到 20 个叶的消费点，[替换实验](storage-migration.md)定义多存储主持者的原子性与回退条件。[回专题总览](README.md)

## 按谁有权改变行为划分四象限

连接、超时、信号量、监听与释放归 system。外部服务的 SDK、认证和线协议归 integrations。会话准入、敏感操作审计与表达等可复用策略归 platform。谁能看、谁能改、何时算成功及持久状态归 domains。跨叶输入由本地消费者声明，选集生成调用做类型赋值。相邻业务也遵循这条规则。[声明所有权](../../../backend/extensions/README.md) · [现有导入守卫](../../../backend/tests/arch/imports_test.go)

- **主动索取**按消费者 → 提供者判断。system 只取 system。integrations 可取 system 或确有需要的同类协议能力。platform 可取 system、面向能力的 integrations 或其他 platform。domains 可取以上能力和其他域的语义结果。每一条同象限依赖也须通过单元无环及物理移除检验。允许域直接取时钟等底层能力。
- **被动贡献**按贡献者 → 接收槽登记。system 的 HTTP 宿主接受路由，Mongo 池接受原生准备回调，平台接受规则与表达资源。接收者按版本、身份与基数冻结，需要等待贡献者时才加拓扑边。mongo.setup 在注册期收集、池 Init 期执行，当前没有 afterContributors。[拓扑求解](../../../backend/extensions/assemble/plan.go) · [Mongo 声明](../../../backend/extensions/system/mongo/extension.json)
- **驱动原生能力**只能由真正使用方言的私有适配与宿主借用。用例拿本地业务仓储，跨域拿授权结论、分页结果或领域状态。Mongo Database、driver options、SQL 连接与 DDL 都可保留真实类型。改成通用名称或包装进 any/map 会掩盖差异。

| 现场 / 判定 | 归位与验收 | 收益和代价 |
|---|---|---|
| **局部重构**。platform.sessionguard 主动 requires accounts.subject、rbac.path，自身只需要 ValidSession、AllowedPath。 | 两个领域分别向平台的具名证明槽贡献本地窄接口，自己绑定已有 subjects/path。接收者在首次 I/O 前验证各恰一项，缺、重、错版本报 owner/slot。保留拒绝审计、Cookie 与授权顺序。 | 去掉两条平台 → 产品边，代价是两次装配期提交。请求捕获冻结的强类型函数。[清单](../../../backend/extensions/platform/sessionguard/extension.json) · [签名](../../../backend/extensions/platform/sessionguard/api/subject.go) · [已有替换](../../../backend/tests/arch/permission_provider_test.go) |
| **局部重构**。system.telemetry.control 可选索取 platform.audit.recorder，full 已注入，其命令锁、前后审计、TTL 和恢复组成敏感操作策略。 | system.telemetry 留实例限界的执行句柄，platform.audit 的具名单元接入审计与 TTL。平台向 system.http 私有 mTLS 监听器贡献绑定好的命令；TLS、私有 mux 和监听仍在系统。启用配置而命令/审计缺失时失败。先停监听、排空请求和计时器，再还原日志级别、记审计，最后关 sink 和日志。 | 单独搬调级器会使 system.http 转而向平台主动索取，同批移动入口接线才能消除折返。增加一个有基数约束的槽。[调级策略](../../../backend/extensions/system/telemetry/control.go) · [控制入口](../../../backend/extensions/system/http/log_control.go) |
| **保持现状**。accounts 注册需要 profiles.seed，profiles.http 需要账号读；两个叶看似互指，单元有向图可排序。 | 按选集验证实际单元、必选前序及环证据，验证摘走 HTTP 后所需注册、运维能力仍可选择。 | 避免因同象限的名字关系强行合并状态。跨域仍限语义接口。[所有边](dependency-inventory.md) |
| **局部重构**。13 个单元有至少 10 个 requires。videos.management-http 17、profiles.http 16、comments.http 15；14 个路由贡献单元直接取 mongo.*。 | 先把原生 DB、错误翻译、行锁和读模型归入同域适配，应用服务收窄仓储，HTTP 只收 action、codec 和必要守卫。仅为可单选的进程/提供者、贡献或独立生命周期保留单元。普通 DTO 和策略函数在叶内组装。 | 少改用例且不会给每个函数发一张清单；代价是逐个调整 14 个绑定及受影响选集。只把 17 项装进 struct 没有消掉任何边。[清单底账](dependency-inventory.md) · [视频清单](../../../backend/extensions/domains/video/videos/extension.json) |

## contracts 与全部能力、槽名

公共模块的生产 Go 文件覆盖 events/{health,lifecycle}、expression、spi、transport 及 infra 的 admission、audit、clock、config、dependency、entropy、fault、maintenance、naturalkey、telemetry、transaction。Go 导入白名单能挡第三方包，挡不住字符串、嵌套 map 与函数传递方言。所有提供和索取键、9 个接收槽见[邻接表](dependency-inventory.md)。[公共模块](../../../backend/contracts/go.mod)

| 判定及证据 | 真实消费与改造成本 |
|---|---|
| **保持现状**。events、SPI 标识、HTTP transport、clock、config、entropy、fault、audit 的协议与驱动无关，expression 与存储边界独立。 | 保留事务 Within(ctx, func(tx context.Context) error)，仓储始终使用同一回调 ctx。跨库切换遵循[迁移设计](storage-migration.md)。表达改动见[表达专题](expression.md)，准入的跨节点语义见[并发设计](concurrency.md)。 |
| **重新设计**。maintenance.Index 带 Collection、Keys、Sort，Finding 有 BSON 类型。Repair.Sources 指定集合、字段。RetentionView.Counts 返回 Mongo 表达式，Flags 直接产生 $field。verification 的 retention 单元还读 MONGO_MAINTENANCE_MODE/REPORT。 | 面向运维执行器贡献三种具名工作，例如 maintenance.inspect、maintenance.repair、maintenance.retention，公开 ID、版本及 Inspect(ctx)、Step(ctx, checkpoint, limit)、Count(ctx, asOf) 的受限结果。checkpoint 按 owner/版本校验，限长且不能包含任意可执行谓词。域私有 adapter 运行具体检查计划、修复和 DBA 脱敏视图；选择对应只读/修复权限，运维执行器只管批限、账本与 CLI 输出。旧报告字段与 BSON 类型名称在 Mongo 出口兼容。代价是更换该发行 19 处贡献接线并兼容已有恢复点。[索引](../../../backend/contracts/infra/maintenance/index.go) · [修复](../../../backend/contracts/infra/maintenance/repair.go) · [保留](../../../backend/contracts/infra/maintenance/retention.go) · [验证码表达式](../../../backend/extensions/domains/identity/verification/retention.go) |
| **保持现状**。mongo.database、mongo.adapters、mongo.setup 传真实 driver 句柄或 Ensure(ctx,*mongo.Database)。 | 隔离至私有 Mongo adapter、启动准备与宿主。full 的 database 与 adapters 分别有 36、24 个引用（含系统自身）。消除 HTTP 和用例中的原生引用后才摘掉无消费者的导出。[原生 API](../../../backend/extensions/system/mongo/api/adapters.go) · [Setup](../../../backend/extensions/system/mongo/api/setup.go) |
| **局部重构**。mongo.sequence 五个消费者，输入包含数据库、update any 与 upsert，同形 fallback 在多叶重复。 | 用例只需 NextUID、AllocateVideoID、NextFloor 等本地仓储动作。Mongo adapter 内复用相同的原生操作，保留各自的键、上界、缺记录规则与恢复。标签的无 upsert、评论跨归档恢复、视频跳号不能用单个 Next(name) 表述。若删除单独能力，连同复制 fallback 同批清退，分别覆盖直接嵌入者及不同历史数据。代价是五套取号策略都要重放。[账号](../../../backend/extensions/domains/identity/accounts/internal/store/account.go) · [标签](../../../backend/extensions/domains/video/tags/internal/persistence/create_sequence.go) · [楼层](../../../backend/extensions/domains/video/comments/internal/persistence/floor.go) · [视频](../../../backend/extensions/domains/video/videos/internal/persistence/sequence.go) |
| **局部重构**。naturalkey.Digest12 已是纯算法，Provider 泛型的 StableDocumentID 和 mongo.stable-key（full 三处索取）仍围绕原生输出建模。 | 保留历史有序字符串 JSON → SHA256 前 12 字节与 golden，原生转换在 adapter 内。默认复用纯函数、清退同值 provider；确有独立替代消费时只给出 12 字节。先核对旧嵌入及冲突时的原始键，不能改变已写 ID。[算法](../../../backend/contracts/infra/naturalkey/digest.go) · [域内历史键转换](../../../backend/extensions/domains/library/history/internal/store/upsert.go) |
| **局部重构**。mongo.primary-probe 返回通用 transport.Probe，域内校验 ID 等于 mongo.primary。 | 选择逻辑写库可用检查，例如 storage.write-readiness。约束角色、唯一性和检查函数，Mongo 仍真实 primary ping。必要的旧观测标识在出口保留。代价是一起调整 full、缺项、替代及 mongo-only 实验。[硬编码](../../../backend/extensions/domains/site/probes/extension.go) · [隔离实验](../../../backend/tests/arch/mongo_only_test.go) |
| **局部重构**。telemetry.RecordQueryWork 固定使用 mongo_regex；tags、RBAC 和 history 查询调用它。 | 公共层报告逻辑 query_pattern，旧指标/告警在观测 adapter 限期兼容。原生 command/pool 信号仍由 Mongo 报送，保持有限标签。同步指标订阅有过渡成本。[公共方法](../../../backend/contracts/infra/telemetry/work.go) · [指标词表](../../../backend/extensions/system/observability/internal/metrics/labels.go) |

## 厂商名称怎样穿过边界

| 判定及证据 | 改造与验证 |
|---|---|
| **局部重构**。cfstream.create 与 elasticvideo.search/write 被视频入口、准备与 worker 索取。Create 的两个 string 无字段语义；Search 只返候选 ID 已窄，Put 的 map 由 publication 拼 ES 文档字段 kvid。 | 保留厂商叶、单元 ID 与原生配置。提供中立的可恢复视频上传、视频搜索候选和索引投影能力，例如 media.resumable-upload、video-search.candidates、video-search.projection。采用具名输入/输出，保留 title/description/category/tags 的原值与缺失差异；ES 内映射 kvid、DSL、别名。TUS 是旧客户端的协议，保留长度十进制前缀、“NaN”、原 metadata 和 Location。候选仍去重、主库重验。以真请求和索引恢复 worker 替换验证。[TUS](../../../backend/extensions/domains/video/videos/internal/transfers/stream.go) · [写投影](../../../backend/extensions/domains/video/videos/internal/publication/index_document.go) · [搜索](../../../backend/extensions/integrations/elasticvideo/internal/index/search.go) |
| **保持现状**。images.avatar、images.video-cover、images.group-cover 和 mail.delivery 已中立。 | 继续服务现有三个上传入口及验证码；引入资产账本时再让签发输出有字段名的 ticket。SMTP 确认、拒绝与未决保留原分支。收益是保住现有替换点，复杂性只在真实工作增长时增加。[图片端口](../../../backend/extensions/integrations/cfimages/api/sign.go) · [邮件端口](../../../backend/extensions/domains/identity/verification/api/mailer.go) · [媒体闭环](media.md) 批次 9 接通资产账本后，站点通过 assets 取得授权。批次 10 清退此处三个旧图片选集键，原 Go 嵌入签名继续供外部调用。[终态及读者](evidence/10-retirements.md) |
| **局部重构**。awssecrets.read、stagingsecrets 的 AWS_SECRET_NAME、旧文案“未连接 AWS Secret Manage”分别污染装配、部署、表达。 | 业务用 secrets.read，读逻辑资源，物理名称交适配器；区分未配置、缺名字、上游失败、不可解析。保留旧键兼容，同时设置冲突时只报字段名；HTTP 资源仍逐字保留旧响应。代价是运维配置和旧错误投影同时验证。[加载](../../../backend/extensions/domains/site/stagingsecrets/extension.go) · [旧错误](../../../backend/extensions/domains/site/stagingsecrets/internal/read/failure.go) · [AWS 适配](../../../backend/extensions/integrations/awssecrets/internal/client/get_value.go) |
| **局部重构**。system.dependency 把五个通道固化为 [5]，指标白名单重复同一组厂商/协议。 | 让选定集成在装配时按有界逻辑用途与预算创建并持有 Gate，网络调用只调用 Begin(ctx)；业务代码不查字典。配置归相应集成，支持旧 DEPENDENCY_*_POLICY。检索与投影仍共用原配置所指的预算实例。保留旧指标的受限出口映射；检验未知操作、重复配置、删掉某集成、并行两个实例。代价是移动配置归属，收益是换云不再改两个底层叶。[固定五项](../../../backend/extensions/system/dependency/extension.go) · [配置](../../../backend/extensions/system/dependency/extension.json) · [指标](../../../backend/extensions/system/observability/internal/metrics/labels.go) |

固定网页 `pages/welcome.vue`（web 提交 `f837adbfc75b0575f3b504acfe2a306b4ab973ea`）从头像回包取顶层 userAvatarUploadSignedUrl/userAvatarFilename，视频封面取 result.fileName/signedUrl，固定控制台带 Cookie 请求机密。替换服务端厂商必须通过原客户端分支与当前 Go 金样两套检查。[网页头像 API](../../../.references/web/composables/api/User/UserController.ts) · [网页封面](../../../.references/web/components/UploadEditor.vue) · [控制台](../../../.references/console/src/api/Secret/ConsoleSecretController.ts) · [参考服务端](../../../.references/backend/src/route/router.ts) · [固定提交](../../../.references/AGENTS.md)

## tests/arch 增量检查

1. 在已有所有者识别与 import 检查上，用 go/types 递归展开导出别名、嵌套 struct、嵌入接口、函数、泛型实例的真实包路径。检查 contracts、业务 api、用例、注册字段及 HTTP 请求 DTO。原生句柄只准系统驱动、域私有适配及该适配的薄接线。针对标准库 map 绕过类型检查，使用语法检查与仓储 fixture 核验公共返回值中无方言。负例分别植入 alias、cursor、嵌套 BSON operator、动态 map 中的 driver 值；正例含原生建索引、历史 HTTP 字段和驱动内部诊断。
2. 遍历所有 manifest/profile，按真实选择与版本求上述矩阵，另扫休眠声明。分别检查 requires、contributes/accepts、after；可选声明不能绕过方向规则。负例为底层主动取上层、HTTP 单元要原生句柄、缺证明的 full、泛称仓储透传 BSON；正例为被动提交与合法原生 setup。诊断含 profile/consumer、实际键/类型、provider/slot、文件、应落位置。依赖数只用于审阅，不设通用数字上限。
3. 业务输出守卫检查自然语言、动态拼接和 HTTP Reply 别名，保留用户数据、协议常量与技术诊断。用英文用户提示、中文技术日志、经 helper/错误别名绕过等正反例测误报。[表达设计](expression.md)
4. 每个临时例外绑定旧文件、符号、真实消费者、退出批次与负例。逐批只许收缩。最后做物理摘除、重生成、编译闭包、一次真实请求、缺项零 I/O 实验。[现有导入检查](../../../backend/tests/arch/imports_test.go) · [身份替换实验](../../../backend/tests/arch/identity_replacement_test.go) · [本轮门禁](gates.md)
