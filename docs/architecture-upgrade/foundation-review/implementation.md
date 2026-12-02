# 分批实施计划

**执行顺序为 00 → 16。** 批次名的 “未实现” 表示本批仍有待交付内容。实现接入真实消费方且本批共同门禁与独立验收均通过后，在同一变更中从专题、[全景预览](panorama.md)和批次行摘除已核销标记。部分交付须保留其余缺口的标记。现有设施与已完成的静态审计不计入待交付范围。 每一行是一项可单独构建、验收、回切的交付；表内前置说明技术依赖，先依序完成各批实际接线、迁移和定向开发检查，全部阶段实现后统一验收。修改能力签名或声明时，把 provider、至少一个真实消费点、受影响的 profile、生成结果、兼容夹具和 owner 文档放在同一变更。单独发布半套端口，或用空适配器使 full 变绿，均不算完成。表中的新职责是提案，正式名字在首个消费方落地时依 SPI 命名审定。

每批保留独立构建、复核和回退边界，记录对应文件与定向回归。所有阶段实现后，集中执行[共同门禁和回滚规程](gates.md)及表中每批独立验收项。00–16 的集中核销与复跑结果见[最终验收](evidence/16-final.md)。路径相对 `backend/`，根目录的 `docs/`、`.github/` 另标。观察模式使用真实流量时不得附加一次业务写、签发、发信或 ES 变更。

## 第一阶段　冻结行为、校正事实、建立观察

| 批次／前置 | 变更范围、迁移与旧代码退出 | 独立验收 | 回退方式 |
|---|---|---|---|
| 00 事实基线／审阅通过 · [基线与特征](evidence/00-baseline.md) | 根 docs 与三份入门指南按漂移台账修订；`tests/compat` 和叶 acceptance 补分支金样。先锁定旧程序的 wire、内部状态与上游调用次数。保留冻结路由表的独立来源；删除现状文字中的 Fx、生成 overlay、旧 handler 链接，有历史价值的标注年代。 | 对固定 TS router、111 条 Go 声明和冻结表做差集；逐条连到可执行断言。72 组邮件默认输出固定，记录 HEAD/CORS/Cookie/鉴权顺序、空 body、业务失败、DB/ES/SMTP 顺序。收集成本与容量基线。 | 仅测试和文档，可逐条撤回误判证据并记录原因。 |
| 01 配置与测试隔离／00 · [已验收](evidence/01-config-isolation.md) | `system/config/internal/{source,section}`、SMTP 配置、`assemble/start.go` 若涉及选中输入、verification 限额、Mongo Load、`.env.example`、compat/arch 的 checkout。把别名限定为 SMTP 选择的私有输入；若扩配置读协议，保留原 v1 Source/Section 形状及旧夹具，编译期将选中声明译为受限输入，严禁运行期再读 env。补字段级安全错误、溢出和 TOTP 计算预算，退掉源层 SMTP 专名和测试副本的宽复制。 | C1–C3、E5 的空值/极值/多 owner、早失败、恶意超大窗口有界、不同用途中 TTL 的测试。已有合法配置不变；超越安全边界的既有部署先报告，兼容窗口内调整。给测试根 .env/进程植假凭据，子进程、构建及证据中均找不到。 | 旧配置键和优先级保留；重部署原二进制读同一部署配置。测试目录仅使用 .cache。 |
| 02 日志和关联／00 · [已验收](evidence/02-logging.md) | `system/telemetry/internal/logging`、HTTP router/listener、webpolicy 的 access/recover、videos 的 reconcile、serverfull/run 和 cmd/server 的早期失败出口。按实例、owner、操作派生，入口建立关联，路由合并元信息，access 完成记录与 panic 故障分责。将默认 server error logger、启动/退出和任意 error/URL 输出迁到同一安全写出规则。清退未受控输出及手拼关联字段。 | 多实例并发、嵌套/分组属性、异常 error/LogValuer、URL/路径/未知路由、日志级别和 panic 测试；命中路由、超期、panic 及承接请求的补偿可溯同一关联；独立 host 任务自行建立关联，有上游任务时显式保留来源关联。一次完成记录、至多一条必要故障；敏感哨兵零出现。保持 HTTP 行为和 operation owner/name。 | 保持安全输出适配层作为新的最低回切版本；格式、采样和派生策略可回退。先将安全写出层单独构建为可用版本，验证启动和运行期所有出口后再切关联；遇故障用该版本或受控屏蔽出口，避免重新启用输出 raw error/path 的旧实现。 |
| 03 运行度量、追踪和数据库观测／02 · [已验收](evidence/03-sdk-isolation.md) | telemetry、webpolicy、outboundhttp、Mongo pool 与集成边界，扩现有 contracts/infra/telemetry 的独立窄 facet（需要分布时可另加端口）。实例级 provider/采样/导出器计入 host 资源；HTTP、出站及 Mongo 使用安全摘要。交付至少一种可配置、可观测投递结果的生产导出路径，以本地 collector 验其真实协议，清退同义重复计时。 | 有父 span 的请求经 HTTP → 用例 → 出站，同一 trace 可核；业务失败与基础设施失败可区分，健康探针不淹没有效信号。固定维度下唯一请求数上升不导致时序数线性增长；collector 断连、满队列、不同启动级别和关停有界。无需观测的发行无 SDK/凭据。 | 禁用导出、降低采样或恢复旧 profile；本地安全日志继续。队列由 owner 按预算排空并计数丢弃。 |
| 04 实例就绪、池与 HTTP 探针解耦／00、03 · [已验收](evidence/04-readiness.md) | `system/mongo/{extension.go,extension.json}`、site/probes、发行 run、tests/arch 与 compat。保留 pool/transaction 能力，把贡献 `mongo.primary` 的职责放到可独立选择的小单元，full 选桥。full 的组合验收独立断言桥已选、登记项为 mongo.primary；运行预检需要拒绝缺桥时，由仅在该发行选择的实际 readiness 单元显式 require 桥提供的检查，不依赖空 receiver 报错。允许无 Mongo 的发行选择只检查自己的依赖。把 host.New 后可得的窄只读状态在 Start 前交到探针，禁止装配时偷偷获取 App。保留逆序释放；清退池本体对 HTTP probe sink 的必需贡献。 | 编译运行有 Mongo、无 HTTP 的独立 fixture；full 缺必需桥诊断先于监听。/healthz、/readyz 成功/失败正文、header、2 秒预算逐一比对；另验部分初始化、排空、非致命降级、致命任务、迟到回调和依赖故障隔离。如更严格的 ready 时机会影响线上摘流，先双读状态、部署选择后启用。 | 一次恢复原 manifest、profile 与 binding。启动新实例、探针成功后摘旧实例，不重建数据库。 |
| 05 出站与依赖故障控制／02、03 · [已验收](evidence/05-redirect-policy.md) | `system/outboundhttp/internal/pool`、cfimages、cfstream、elasticvideo、awssecrets、smtp。按实际 client 注入点迁 owner 预算、安全目的地、重定向/凭据传递、关闭、并发隔离与失败恢复；ES 节点切换保留一层重试，SMTP 复用相同治理语义但走自己的协议。显式配置可启用熔断/半开；四个 HTTP 集成逐个切，退出重复且相互叠加的策略。 | `TestPlatformSubstituteOutbound` 和本地 TLS/HTTP/SMTP 替身，逐种断言次数、凭据只达目标、耗时、Location、已有失败正文；搜索切换节点、AWS 读取与 CF POST 分别验证。SMTP DATA 已确认后的 QUIT 异常不重复投递。共用池只关闭一次，出站慢不拖垮探针。 | 按集成回退策略和限额，保留已认可目的地策略；关闭熔断或切回同一底层 client。不能回放真实 POST 或发信。 |

## 第二阶段　表达、入口保护、审计与可测性

| 批次／前置 | 变更范围、迁移与旧代码退出 | 独立验收 | 回退方式 |
|---|---|---|---|
| 06 资源贡献与渲染／00 · [已验收](evidence/06-expression.md) | verification 的 `internal/mailcopy`、`internal/email/send.go`、模板/邮件单元、新平台接收者及双方清单。只贡献资源的单元 → 接收并预编译的渲染单元 → 邮件消费者。资源、品牌、译文随域删除；业务资源单元不反向 require renderer。移除 Sender 对旧具体 Catalog 的依赖；若保留原 provider，作为同一实现的兼容视图。 | 九语×八场景对比主题和 HTML、转义和前导零；首个请求前发现资源损坏；并行渲染、两个实例、两个 owner 同名和删资源叶冷构建。SMTP 仍只收到完成的邮件，发送次数不变。 | 整批还原模板绑定及 profile，业务资源仍在自身叶，无数据迁移。 |
| 07 请求语言与文案策略／06、01 · [已验收](evidence/07-mail-locale.md) | 发码 HTTP 输入、邮件用例、渲染器的 owner 选项。入口规范化一次，随本次调用值传递，保留原 body 优先、兼容别名和 unknown 场景错误。区分模板语言、profiles 的 UI 设置、业务用途；清退重复规范化。检查两类验证码 TTL 与 9 份文案的偏差。 | 旧别名含 ii、异常大小写、缺失与显式空、头与 body 冲突、跨请求竞争；默认 30 分钟文案逐字比对。非默认部署先给出不含值的诊断及可选版本化资源。 | 恢复旧资源版本、解析策略。修改公开邮件正文单列批准，禁止借重构静默改词。 |
| 08 技术失败与 wire 投影／00、02 · [已验收](evidence/08-wire-failures.md) | `platform/webpolicy/internal/codec`、sessionguard、accounts/verification、stagingsecrets、feedgroups、视频等叶的响应边界。将可替换依赖的 err.Error() 拼接改为分类后展示，逐叶处理写出失败；内部分型与公开 DTO 分离。硬编码的合法业务文案由原 owner 保留。先切账户/机密，再切其余同类点，同一叶独立通过即可合入。 | 已知安全文案、事务错误标签、200 failure、403/500 纯文本、400/413、204、TUS/Location 和 Cookie 顺序不变；未知 SDK 错误加载秘密哨兵，响应/日志中无值。编码失败与连接已提交的响应不二次写；必要内部故障仅记录一次。 | 每叶回滚投影和签名，通用 safe-error 出口可留；保留 v1 wire 断言，无全站 envelope 切换。 |
| 09 高风险动作审计与受控调级／01–03、08 · [已验收](evidence/09-audit-policy.md) | 以 sessionguard 拒绝、rbac 授权修改、stagingsecrets 读取、账户/2FA 变更、profiles/feedgroups/videos 管理结果为首批。平台负责事件口径，持久 sink 随选中部署注入。需要事务原子约束的强审计发行使用相同 tx/唯一动作键；默认兼容发行的审计失败不能反过来撤销原本成功的业务事务。非事务读取区分已获准的尝试和读取终态。对 sink 故障先在独立受控持久入口记账并确认，再按唯一键补投；测重启、容量告警和无法持久确认时的明确告警，不能将内存队列说成零丢失。强制审计在无法持久记账时的拒绝策略另行批准。为 telemetry 增有审计的、可过期的实例调级通道。清退将 access/status 当审计事实和全局改级入口。 | 合成主体已验证/未知、一次成功提交/回滚重放、业务写成但 success:false、读允许后上游失败、审计落点不可用/补投/重复、RBAC 检索权限、保留期；审计不记录 envs、token、验证码。运维能从受限存储查询到事实，级别过期恢复。 | 审计记录只追加保留；回退 producer/sink 前先排空或保存补投游标。业务响应兼容策略与强制记账部署分开验证。调级立即复位。 |
| 10 流量、来源、凭据和输入防卫／01、03、08、09 · [已验收](evidence/10-ingress-security.md) · [评论二次校验](evidence/10-comment-visibility-decision.md) | webpolicy/validation/patterncheck、sessionguard、accounts、verification、Mongo 查询与实际签发入口。先观察再执行登录/bcrypt 并发上限、发码入口预算、异常体/正则/分页的工作量边界；分开身份维度和可信代理来源，给 Cookie 写操作（含旧 GET logout）验证来源。账号内统一 bcrypt cost、兼容旧摘要；各集成轮换凭据及最小权限。保持验证码领域事务配额。 | 小负载旧契约差集为空；突发/慢客户端/共享代理/假转发头、无 Origin SSR 与控制台、租约/桶的内存上限与释放、授权故障拒绝；现有 2FA 冷却/限额字段仍由领域给出。支持旧 hash/72 字节语义；取消不会遗留工作。 | 按路由退回观察/旧预算，旧部署维持同一 wire；不增加全局强制 429。先行收集数据，任何新拒绝、Origin 规则或密码成本变动须通过独立部署策略批准；密钥轮换留旧/新交接窗口。 |
| 11 时间、随机标识与确定性键／00、01 · [已验收](evidence/11-primitives.md) | 先从 verification 已有 Now、accounts/invitations 的随机串、CF 签发时间、图片文件名、Cookie 时间迁移实际调用；在消费方构造器接最小函数/端口，保留不同用途算法。`history/internal/store/insert_id.go` 与 `feedgroups/internal/store/review.go` 的相同 BSON ObjectID 推导合并到已有 Mongo 适配边界；序列机械 IO 按首个实际重复抽取。删除已替换的本地重复实现。 | 新旧相同输入的字节/格式/有效期、时区及跨自然日、时间回拨、超安全整数、旧 BSON 主键、同毫秒并发与跨实例随机唯一性；密码/OTP 用安全随机，熵失败可控。真实期限由实际 context/单调时间负责。 | 切回旧工厂、时钟与 helper；持久 ID、计数器名、原有唯一索引和 API 返回均可被旧版读取。 |
| 12 缓存协调与读路径容量／03、05 · [已验收](evidence/12-capacity.md) | `integrations/elasticvideo/internal/index/resolver.go` 合并并发元数据发现，保留实例缓存、显式配置索引及失败可重试。为 Mongo 聚合、深分页、全量 rotate hints 和读写放大建立预算；测得的瓶颈在各 owner 收敛，保持排序与空集合语义。清退空缓存竞争时的重复探测。 | 并发冷启仅一次在途查询，等待者可取消且不会污染下次查询，unknown/multiple index 和别名规则不变。专用库对分页、屏蔽及 hint 轮换测解释计划、耗时与权限；同负载新旧对照。 | 按实例恢复旧 resolver/读取路径，清内存缓存，不能回写缓存值到权威业务集合。 |

## 第三阶段　持久恢复、独立交付与收尾

| 批次／前置 | 变更范围、迁移与旧代码退出 | 独立验收 | 回退方式 |
|---|---|---|---|
| 13 索引诊断、数据演进与恢复预演／00、04 · 已验收 · [维护操作与隔离演练](evidence/13-maintenance.md) | `system/mongo/internal/{indexes,setup}` 和各域 setup/集合 owner。先做只读诊断及隔离库恢复；新维护命令和独立 profile 仅选实际需要的诊断/迁移单元。对需长期执行的修复保存版本、检查点、拥有者和重入条件。启动保留既有 setup 注册与次序；把适合离线执行的长操作分段迁移，达到等价覆盖后再退旧长路径。 | 12 项准备顺序、既有自定义名/方向的唯一索引兼容。对 sparse/partial/hidden、已存在重复、旧 BSON 报正确分类，无自动 drop。受限账号 dry-run 不写；运行中断、两实例并行领取、停机/继续与重跑无重复破坏。按 E4 完成隔离恢复。 | 停维护任务并保留检查点；附加集合、索引和数据兼容留存。旧服务可读旧/新并存记录。重建或删除数据是另一个带备份与恢复演练的变更。 |
| 14 视频索引可靠恢复／04、05、11、13 · 已验收 · [交付、故障与回切](evidence/14-video-index.md) | videos 的 publication、persistence.ChangeIndex、elasticvideo；在外部副作用前持久记录修复意图，意图必须跨主事务回滚存活。同步路径继续鉴权、锁视频、处理 Mongo 事务与 ES 后才返回；提交结果已知才清相应代际。给已有 reconcile 接可重入的持久工作，崩溃后重读 Mongo 当前态。恢复 owner 自己持检查点/租约、重试预算、人工处置；按交付形态指南单列可启动的维护/任务发行或在已有宿主选择相应单元。退掉只能靠下一次人工 HTTP 重试才能修复的窗口。 | 故障注入在标记后、ES 成功/主事务未决、Mongo 回滚、响应丢失、重试及修复期间再次审核/删除；双 worker 租约接管、迟到旧 worker、旧代完成不得清新代。禁止最终错误 ES 可见性；DB/ES 恢复后积压归零，正常请求原响应、文档 ID、refresh、上游成功/失败顺序保持。仅测试能发起破坏性故障注入。 | 停领取、新部署先排空；已持久未确认工作保留并可用该版本维护程序重放。旧 HTTP 二进制可回切，滚动期间对旧进程未记账的时间窗要运行对账，不可删意图表重置。 |
| 15 验证邮件不确定投递／09、11、13 · 已验收 · [单次投递与人工核查](evidence/15-delivery.md) | verification 的 challenge.reserve/restore、email.SendCode 与 SMTP 适配。区分发送前失败、明确拒绝、确认接收和结果未知，按代际保存足以核查的投递状态；对旧 SendVerification 会返回 err 的所有当场失败仍走原 restore 分支，即使供应商结果不明。进程退出而没留下最终结果则只记未决；保持先提交配额、再发送一次，失败恢复匹配原 CAS。运维按受限清单处理滞留不确定状态。删除无区分的重复诊断；不把 SMTP 变成收到队列回执即业务成功。 | 确认后 QUIT 失败、超时、断线、重启、同时发新码、补偿重试均覆盖；旧状态可读，不确定不自动重发、不复活新码或失效旧安全边界；审计不含 code/正文。逐代比对当前和下一次校验/发码、可用旧码和冷却次数；保持原调用结果及冷却标志。 | 停附加状态处理；保留未决记录和原代际 CAS。仅在明确可判定时恢复，同一邮件不可因回退再发一次。 |
| 16 发布、保留治理与最终守卫／各相关批次完成 · [集中验收](evidence/16-final.md) | 根 .github/workflows、Dockerfile、Make/Task/go.ps1、tools/testgate/workspace、tests/{arch,compat,support}、各叶文档、根 README/本机 AGENTS。落实 C6 与 E2–E7：版本可追溯的产物、凭据和归档保留矩阵、受控恢复/演练、CI 链接与所有权、运行手册。补 type/AST 正反样例、独立删叶和 Mongo-only 变体；清退临时开关、旧注册符号、测试豁免和可达旧链接。 | 按 gates 的全量矩阵，本地编译各后端二进制及 Linux 双架构目标，标明本机原生或本地模拟器的实际启动证据；旧版回切演练，副本集/ES/SMTP 故障预案，查到观测与审计，证据含 profile、模块、产物摘要、命令、退出状态。对未启用的预留项检查仓库里没有空 provider。 | 保留上一通过门禁的本地二进制、SHA-256、配置与可读 schema；回切后验证 readiness、一次授权访问和持久修复积压。涉及数据清退的最终动作在观察窗口后独立审批。 |

## 从专题追到批次

| 专题判定 | 交付或维持的位置 |
|---|---|
| 运行专题的日志、关联、分责、指标、追踪、Mongo 观察 | 02、03；受控在线调级和独立审计在 09。入口日志的原有测试消费也随 02 迁。 |
| 运行专题的生命周期、健康、依赖降级、限流、输入、来源和凭据 | 04（探针桥、宿主状态）、05（通道限额和恢复）、09–10（审计、来源、登录/发码防刷和密码成本）。 |
| L1–L4、W1–W4 | 06–07 交付模板/语言/期限，08 交付错误投影；00、09–10 和 16 维持原权限和公开契约。L5–L6、W5–W7 仅保留触发条件。 |
| D1–D7、D8–D12 | 04、11、12、13、16。D3/D4/D5 分别验索引诊断、迁移与恢复；D6 的容量和 D7 的保留对应 E6/E3。D13–D14 未出现统一协议的实际消费者。 |
| D15–D18 | 现有监督机制通过 04 的测试；14 交付到期调度、可靠修复及实际消费；15 处理同步邮件的独立恢复窗口。D19–D20 等具名消费者出现再立项。 |
| C1–C7、E1–E8 | 01、09、10、13、16。C6 的实例灰度贯穿策略批次；E5 在 01 先收口，E6 从 00 建基线。C5、C7 和 E8 保留接口边界与触发条件。 |

批次 14 的维护形态首个用户是视频索引恢复。13 的数据诊断具有不同权限及主动写入边界。能共用现有工作单元时复用其构造及 runner，不给普通 HTTP 服务附加离线迁移权限。通用 broker、任意 cron、全站实体缓存、远端配置、租户实验等项只按专题列出的触发条件接入，本轮无空命令、空 worker 或空事件总线。

[回到审阅入口](README.md)
