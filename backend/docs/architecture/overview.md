# 模块与发行架构

[← 文档中心](../README.md) · [下一篇：微内核原语与生命周期 →](kernel-and-lifecycle.md)

DokiDoki 后端采用 **“微内核三模块 + 四象限自治扩展 + 静态多发行选集”** 架构。底层微内核对 HTTP、MongoDB、云存储或具体业务一无所知；所有业务能力、基础设施适配与传输策略均作为独立扩展叶（Leaf）组织，在编译前按目标发行配置（Profile）生成强类型静态装配代码。

---

## 一、三个本地 Go 模块与严格单向依赖

本地开发通过 [`tools/devgo`](../../tools/devgo/main.go) 自动生成 `backend/.cache/go.work` 串联三个独立 Go 模块；在独立消费与架构门禁验收中，模块边界由 [`tests/arch/imports_test.go`](../../tests/arch/imports_test.go) 与 [`tests/archcold/standalone_kernel_test.go`](../../tests/archcold/standalone_kernel_test.go) 在 `GOWORK=off` 条件下强制核验。

```mermaid
flowchart LR
    B["github.com/reina0721/dokidoki/backend (cmd / extensions / tests / tools)"] --> C["github.com/reina0721/dokidoki/backend/contracts (SPI / 窄协议 / 轻量词条)"]
    B --> K["github.com/reina0721/dokidoki/backend/kernel (DAG / 绑定槽 / 宿主 / 总线)"]
    C --> K
```

| Go 模块路径 | 源码目录 | 公开职责边界 | 允许的外部依赖 |
|---|---|---|---|
| `.../backend/kernel` | [`backend/kernel/`](../../kernel/go.mod) | 有向无环图（DAG）拓扑排序与环诊断、按所有者隔离的短寿命绑定槽、单元与宿主状态机、资源逆序回收账本、受监督任务、不可变操作标识、实例级有界事件总线。 | **仅 Go 标准库**（且静态守卫显式禁止微内核引入 `net/http` 等传输类型）。 |
| `.../backend/contracts` | [`backend/contracts/`](../../contracts/go.mod) | 扩展清单与版本协议（`spi`）、HTTP 路由/层/信封/语言槽协议（`transport`）、轻量纯标准库词条目录与富模板编译器（`expression`）、配置/时钟/熵/UUIDv7/事务/审计/维护/故障等窄协议（`infra`）。 | **仅 Go 标准库 + `kernel` 公开包**。共享协议包含内容摘要（`WorkSummary`）、播放权益（`PlaybackPolicy`）及计费意图（`PaymentIntent`）等跨域数据类型。 |
| `.../backend` | [`backend/`](../../go.mod) | 十一个可执行入口（`cmd/`）、装配引擎（`extensions/assemble/`）、十二份发行选集（`extensions/catalog/`）、四象限扩展实现、自动化守卫与工程工具。 | 按需引入 `contracts`、`kernel` 及封装于叶内 `internal/` 或 `tools/` 的纯 Go 成熟开源库与驱动 SDK（生产二进制由 [`localrelease`](../../tools/localrelease/licenses.go) 锁死纯宽松 SPDX 许可证白名单）；**每个可执行文件仅链接自身选集闭包的依赖**。 |

---

## 二、四象限扩展矩阵（111 个自治叶）

所有扩展叶位于 `backend/extensions/` 下，按职责划分为四个正交象限。**任何两个扩展叶之间严禁手写 `import`（包括禁止导入他叶的 `api/` 包）**，跨叶协作一律通过本叶声明窄接口并由 `extensions/catalog/<profile>/catalog_gen.go` 在静态生成层完成编译期类型赋值校验。

```text
backend/extensions/
├── catalog/             # 12 个独立发行包（含零 Mongo 的 serverlite），各含 profile.json 与 catalog_gen.go
├── assemble/            # 将选集声明翻译为 kernel 执行计划，执行图预检、作用域派发与错误归属诊断
├── system/              # 【象限 1：系统宿主层 · 16 叶】进程配置、多库存储路由、引擎无关存储池、事件总线、动态控制面、监听、缓存与遥测底座
│   ├── config/          #   环境变量、.env 与结构化引导文件（CONFIG_FILE：TOML/YAML/JSON）读取及按扩展切片隔离
│   ├── primitives/      #   可控业务时钟、可取消等待与密码学安全随机源
│   ├── telemetry/       #   结构化安全日志输出、多监听所有者操作白名单与操作上下文关联
│   ├── observability/   #   实例级中立 Prometheus 指标注册表与 W3C/Zipkin 追踪导出
│   ├── hotcache/        #   实例内有界 W-TinyLFU L1 缓存与 Singleflight 并发回源合并工厂
│   ├── outboundhttp/    #   共享出站 HTTP 连接池、传输超时边界与防 SSRF 安全获取客户端
│   ├── dependency/      #   所选外部集成通道的调用超时预算、并发上限与半开熔断器
│   ├── http/            #   短连接 HTTP/TLS 监听器（system.http.accept）、流式长连接监听器（system.http.stream · 0 超时与反向 Quiesce）与 mTLS 动态调级监听
│   ├── storage/         #   零驱动动态存储拓扑路由与管理器（storage.topology@1 / storage.manager@1 / storage.write-readiness@1）及零配置隔离默认生成
│   ├── datastore/       #   零驱动引擎无关结构化存储协调器（EpochPool 无锁热切换、在线跨引擎 DataMigrator、datastore.store@1 / datastore.schemas@1）
│   ├── eventbus/        #   基于本地事务发件箱（_outbox_events）与消费者幂等表（_inbox_processed）的跨域最终一致事件中继器
│   ├── controlconfig/   #   象限 0 独立动态配置与特性开关控制面（默认 SQLite WAL + 自动主密钥，集群支持 PG LISTEN/NOTIFY 或 MongoDB ChangeStream + 无锁 Snapshot[T]）
│   ├── jobs/            #   基于 datastore.store@1 的多引擎原子租约与心跳续期持久异步任务队列（general / media / heavy 三队列与周期调度）
│   ├── auditstore/      #   基于 datastore.store@1 的安全审计专库持久化、只读检索端口（audit.reader@1）与本机独占卷故障补投
│   ├── maintenance/     #   离线维护发行的索引检查、受控序列修复与数据保留报表执行器
│   └── releasehost/     #   本机不可变版本代际目录暂存、切换意图与 /readyz 健康门禁自动回退守护
├── platform/            # 【象限 2：横切平台层 · 9 叶】跨业务共享的无业务语义协议策略
│   ├── webpolicy/       #   访问观测、9 类双键/分布式准入限流、安全响应头层、客户端脱敏 Peer、Panic 恢复、CORS、无状态 BCP-47 协商、统一 JSON Responder
│   ├── sessionguard/    #   dokidoki_session 单 Cookie / Bearer / dk_pat_ PAT 抽取、CSRF/Origin、合规/能力/人机验证/等级四槽守卫管线
│   ├── validation/      #   请求 DTO 校验引擎与结构化 422 字段错误转码
│   ├── patterncheck/    #   用户自定义正则表达式复杂度与 ReDoS 安全分类器
│   ├── expression/      #   跨叶富布局模板（HTML/纯文本邮件等）按实例收集与预编译
│   ├── audit/           #   高风险安全与管理动作审计记录策略
│   ├── realtimehub/     #   64 分片无全局锁动态房间中心、有界发送缓冲、慢消费者熔断踢出与跨节点背板桥接
│   ├── cachecoord/      #   L1 + 可选远端 L2 缓存协调与跨节点失效广播器
│   └── contentfilter/   #   Aho-Corasick + 简繁与 NFKC 归一化四级分级敏感词热更新引擎
├── domains/             # 【象限 3：核心业务域层 · 7 大类 64 叶】全部业务状态机、路由、词条与仓储（100% 引擎无关）
│   ├── identity/        #   accounts / verification / profiles / rbac / invitations / avatars / compliance / dataexport / badges / decorations / pats / passkeys（12 叶）
│   ├── community/       #   blocking / relationships / feedgroups / feed / space / moments / articles / reactions / circles / notifications / discovery / search / topics / studio / growth / vanity / playgrounds / moderation / riskcontrol / translation / openplatform / federation / visualworks / qa / wiki / cocreate（26 叶）
│   ├── library/         #   assets / favorites / history / mediaedge / bookmarks（5 叶）
│   ├── video/           #   videos / tags / votes / comments / danmaku / interactive / collections / transcode / subtitles（9 叶）
│   ├── site/            #   probes / secrets / systemupdate / runtimeconfig / oembed / operations / auditquery / analytics（8 叶）
│   ├── realtime/        #   gateway（1 叶：WebSocket / SSE 票据签发、鉴权与房间路由）
│   └── commerce/        #   monetization / storefront / promotions（3 叶：结算账本、权益守卫、VIP/课程/商城/橱窗与商单/原生推广）
└── integrations/        # 【象限 4：外部集成与存储驱动层 · 22 叶】封装上游供应商协议、数据库驱动 SDK 与凭据边界
    ├── datastore_sqlite/    # 纯 Go SQLite（modernc.org/sqlite，WAL，零外部依赖）数据存储驱动与连通性探针
    ├── datastore_postgres/  # 纯 Go PostgreSQL（pgx/v5，JSONB + GIN/表达式索引）数据存储驱动与连通性探针
    ├── datastore_mongo/     # 原生 MongoDB 数据存储驱动、连通性探针与集群控制面后端插件
    ├── imageupload/         # 图片直传 URL 签发适配
    ├── videoupload/         # 视频 TUS 可续传会话创建适配
    ├── objectstorage/       # 标准 S3/R2/MinIO 分片预签名与本机私有磁盘存储多驱动适配（支持运行期热切换）
    ├── mediaproc/           # FFmpeg/FFprobe 多码率 CMAF 转码、HDR/响度均衡、抽帧/雪碧图与多档衍生图处理适配
    ├── speechasr/           # 本地 CLI / HTTP 语音识别（ASR）字幕转写适配
    ├── geoip/               # 离线 MMDB 省/国家地区级 IP 属地查询适配
    ├── realname/            # 实名核验上游提供商（含本地沙盒）适配
    ├── videosearch/         # 视频搜索引擎候选检索与投影写入适配（支持内置零配置回退与运行期热切换）
    ├── maildelivery/        # STARTTLS 多段（HTML+纯文本）邮件投递适配
    ├── secretreader/        # 受控外部密钥管理系统只读适配
    ├── releasefeed/         # 万能更新源（Universal Update Schema v2）双步 URI 解析、防 SSRF、跨域凭据剥离与 Ed25519 验签适配
    ├── pubsub/              # 跨节点实时消息背板（单机内存 / Redis PubSub / NATS Core，支持运行期热切换）
    ├── cachestore/          # 跨节点远端 L2 缓存（Redis，支持运行期热切换）
    ├── ratestore/           # 跨节点分布式滑动窗口限流（Redis Lua，支持运行期热切换）
    ├── webpush/             # 浏览器 Web Push（VAPID）与移动端 APNs / FCM 推送适配
    ├── translate/           # 按需机器翻译上游网关适配
    ├── captcha/             # 自适应人机验证（Turnstile / hCaptcha / 内置挑战）适配
    ├── embedding/           # 文本向量语义嵌入（本地确定性 / 远端 HTTP）适配
    └── searchindex/         # 跨体裁联邦检索索引与 CJK/拼音分词适配（支持内置零配置索引与运行期热切换）
```

> `extensions/domains/<大类>/<叶名>/` 中的业务大类目录仅用于组织源码，不构成共享代码层；每个叶目录独立持有 `extension.json`、`extension.go` 与私有 `internal/`。各业务叶的详细职责与对外端口见[七大业务域 64 叶全景目录](../specs/domain-catalog.md)。

---

## 三、十二份静态发行选集与十一个进程入口

111 份扩展清单共声明 523 个单元。`serverfull` 选入 449 个，`serverlite` 选入 447 个。扩展树按依赖闭包组装出 **12 份静态发行选集（Profile）**，对应 `cmd/` 下的 **11 个独立可执行命令** 与 1 个空选集基准（`minimal`）：

| 发行选集（`extensions/catalog/`） | 对应进程入口（`cmd/`） | 部署角色与最小闭包特征 |
|---|---|---|
| [`serverfull`](../../extensions/catalog/serverfull/profile.json) | [`cmd/server`](../../cmd/server/main.go) | 完整在线 API 服务：零外部依赖启动（默认 4 份隔离 SQLite + 本地文件 + 内存缓存/背板 + 内置检索），同时内置 SQLite / PostgreSQL / MongoDB 三路可插拔驱动、`system/eventbus`、Console 动态基础设施编排、全量 64 业务域与全部在线集成（零离线维护扫描器）。 |
| [`serverlite`](../../extensions/catalog/serverlite/profile.json) | [`cmd/server-lite`](../../cmd/server-lite/main.go) | 零 MongoDB 全功能在线选集：装配全部 64 个业务域、Console 控制面与 SQLite + PostgreSQL 驱动，完全不选入 `datastore_mongo`，二进制依赖闭包内零字节 `mongo-driver` 即可运行全站全部业务。 |
| [`realtimegateway`](../../extensions/catalog/realtimegateway/profile.json) | [`cmd/realtime-gateway`](../../cmd/realtime-gateway/main.go) | 独立实时长连接网关：仅装载 `system.http.stream`、`platform/realtimehub`、`domains/realtime/gateway`、独立 `controlconfig`、轻量会话校验与 `integrations/pubsub`，可按在线人数独立水平扩缩容。 |
| [`asyncworker`](../../extensions/catalog/asyncworker/profile.json) | [`cmd/async-worker`](../../cmd/async-worker/main.go) | 独立异步重任务守护进程：仅装载 `system.jobs.heavy-worker`、`controlconfig`、`system/datastore` 及三路驱动与全站后台聚合工作单元，**零 HTTP 监听代码进入二进制**。 |
| [`mediaworker`](../../extensions/catalog/mediaworker/profile.json) | [`cmd/media-worker`](../../cmd/media-worker/main.go) | 独立重型媒体处理守护进程：仅装载 `system.jobs.media-worker`、`system/datastore`、`objectstorage`、`mediaproc`、`speechasr` 及媒体转码/派生/ASR 工作单元，**零 HTTP 监听代码进入二进制**。 |
| [`datamaintain`](../../extensions/catalog/datamaintain/profile.json) | [`cmd/data-maintenance`](../../cmd/data-maintenance/main.go) | 一次性离线维护工具从 `system.controlconfig.store` 读取持久化拓扑，经 `system.storage.sync` 同步绑定，装载 `system/storage`、`system/datastore`（含引擎无关 `repair-runner`）与各域贡献的索引诊断、受控序列与预聚合计数对账、保留期与跨叶资产盘点动作，**零 HTTP 监听代码进入二进制**。 |
| [`videoindexworker`](../../extensions/catalog/videoindexworker/profile.json) | [`cmd/video-index-worker`](../../cmd/video-index-worker/main.go) | 后台视频索引对账守护进程：仅装载 `system/datastore`、标签词典、`videosearch` 写端口与视频域持久索引意图恢复器，收到信号优雅排空。 |
| [`videoindexops`](../../extensions/catalog/videoindexops/profile.json) | [`cmd/video-index-ops`](../../cmd/video-index-ops/main.go) | 视频索引单次运维命令：查询积压状态、登记库存或人工触发重放后立即退出。 |
| [`maildeliveryops`](../../extensions/catalog/maildeliveryops/profile.json) | [`cmd/mail-delivery-ops`](../../cmd/mail-delivery-ops/main.go) | 邮件投递账本核查命令：分页核对未决投递收据并按版本人工确认，**不链接 SMTP 发送器与 HTTP 服务**。 |
| [`accountops`](../../extensions/catalog/accountops/profile.json) | [`cmd/account-ops`](../../cmd/account-ops/main.go) | 账号离线应急破冰命令：自动读取 `controlconfig` 拓扑，核查活跃 `super_admin` 水位或直接调用通用存储机制解除误纪念化/封禁/2FA 锁死并落盘持久审计，**零 HTTP 监听代码进入二进制**。 |
| [`systemupdater`](../../extensions/catalog/systemupdater/profile.json) | [`cmd/system-updater`](../../cmd/system-updater/main.go) | 宿主机多代际切换与自愈守护进程：仅装载配置、时钟与本地代际监督器，独立验签、排空切换并轮询 `/readyz` 实现启动失败秒级自动回退，**零数据库驱动与零公网监听**。 |
| [`minimal`](../../extensions/catalog/minimal/profile.json) | *（无独立进程，用于测试与门禁）* | 空选集基准：证明移除全部业务域、HTTP 与数据库后，微内核与装配骨架依然零依赖自足编译与启停。 |

---

## 四、六条核心架构不变量

1. **微内核零产品耦合**：拿走所有业务叶、数据库驱动和 HTTP 后，外部独立 Go 模块仅导入 `kernel` 即可驱动内存任务完成拓扑启动、故障监督与优雅停机（由 [`tests/archcold/standalone_kernel_test.go`](../../tests/archcold/standalone_kernel_test.go) 持续验证）。
2. **契约按所有者最小化分布**：`contracts/` 只放跨象限通用协议；领域能力、载荷与版本归属提供该能力的叶内 `api/`；数据库原生准备仅存在于存储适配边界与各叶私有 `internal/store/`。
3. **运行顺序 100% 由显式边推导**：严禁依赖包级 `init()`、目录扫描顺序或隐式层级假定；所有初始化与启动次序均由 `requires`、`afterContributors`、`after`、`afterIfSelected` 经确定性拓扑排序得出。
4. **资源归属与排空**。宿主逆序关闭准入，取消并等待受监督任务，随后按逆拓扑和节点内 LIFO 顺序释放已登记资源。仍有在途任务或排空超时时，受阻的前置依赖保留资源并上报错误。保障范围限于宿主记录的任务、依赖和资源句柄。
5. **薄入口与语言无关核心**：`extension.go` 仅做参数传递、构造委派与贡献提交，构造期零网络/磁盘 I/O；业务用例（`internal/<domain>`）100% 语言无关且零内部技术错误外泄，多语言渲染全部收口于传输与模板边缘。
6. **发行裁剪与必选依赖**。删除提供方时，所有保留的必选消费者仍需匹配唯一的兼容实现。例如 `domains.feed` 依赖 `relationships.feed-authors`。移除唯一提供方 `domains.relationships` 时，选集需要一并移除消费者或补入替代实现，再重新生成绑定并验证依赖闭包。

---

[← 文档中心](../README.md) · [下一篇：微内核原语与生命周期 →](kernel-and-lifecycle.md)
