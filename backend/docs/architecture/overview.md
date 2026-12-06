# 模块、四象限与发行全景

[← 文档中心](../README.md) · [下一篇：微内核原语与生命周期 →](kernel-and-lifecycle.md)

DokiDoki 后端采用 **“微内核三模块 + 四象限自治扩展 + 静态多发行选集”** 架构。底层微内核对 HTTP、MongoDB、云存储或具体业务一无所知；所有业务能力、基础设施适配与传输策略均作为独立扩展叶（Leaf）组织，在编译前按目标发行配置（Profile）生成强类型静态装配代码。

---

## 一、三个本地 Go 模块与严格单向依赖

本地开发通过 [`tools/workspace`](../../tools/workspace/main.go) 自动生成 `backend/.cache/go.work` 串联三个独立 Go 模块；在独立消费与架构门禁验收中，模块边界由 [`tests/arch/imports_test.go`](../../tests/arch/imports_test.go) 与 [`tests/arch/consumer_test.go`](../../tests/arch/consumer_test.go) 在 `GOWORK=off` 条件下强制核验。

```mermaid
flowchart LR
    B["github.com/reina0721/dokidoki/backend (cmd / extensions / tests / tools)"] --> C["github.com/reina0721/dokidoki/backend/contracts (SPI / 窄协议 / 轻量词条)"]
    B --> K["github.com/reina0721/dokidoki/backend/kernel (DAG / 绑定槽 / 宿主 / 总线)"]
    C --> K
```

| Go 模块路径 | 源码目录 | 公开职责边界 | 允许的外部依赖 |
|---|---|---|---|
| `.../backend/kernel` | [`backend/kernel/`](../../kernel/go.mod) | 有向无环图（DAG）拓扑排序与环诊断、按所有者隔离的短寿命绑定槽、单元与宿主状态机、资源逆序回收账本、受监督任务、不可变操作标识、实例级有界事件总线。 | **仅 Go 标准库**（且静态守卫显式禁止微内核引入 `net/http` 等传输类型）。 |
| `.../backend/contracts` | [`backend/contracts/`](../../contracts/go.mod) | 扩展清单与版本协议（`spi`）、HTTP 路由/层/信封/语言槽协议（`transport`）、轻量纯标准库词条目录与富模板编译器（`expression`）、配置/时钟/熵/UUIDv7/事务/审计/维护/故障等窄协议（`infra`）。 | **仅 Go 标准库 + `kernel` 公开包**（零第三方依赖、零业务错误码、零业务 DTO）。 |
| `.../backend` | [`backend/`](../../go.mod) | 七个可执行入口（`cmd/`）、装配引擎（`extensions/assemble/`）、八份发行选集（`extensions/catalog/`）、四象限扩展实现、自动化守卫与工程工具。 | 按需引入 `contracts`、`kernel` 及封装于叶内 `internal/` 或 `tools/` 的纯 Go 成熟开源库与驱动 SDK（生产二进制由 [`localrelease`](../../tools/localrelease/licenses.go) 锁死纯宽松 SPDX 许可证白名单）；**每个可执行文件仅链接自身选集闭包的依赖**。 |

---

## 二、四象限扩展矩阵（64 个自治叶）

所有扩展叶位于 `backend/extensions/` 下，按职责划分为四个正交象限。**任何两个扩展叶之间严禁手写 `import`（包括禁止导入他叶的 `api/` 包）**，跨叶协作一律通过本叶声明窄接口并由 `extensions/catalog/<profile>/catalog_gen.go` 在静态生成层完成编译期类型赋值校验。

```text
backend/extensions/
├── catalog/             # 8 个独立发行包，各含 profile.json（选集声明）与 catalog_gen.go（生成绑定）
├── assemble/            # 将选集声明翻译为 kernel 执行计划，执行图预检与错误归属诊断
├── internal/dbconn/     # 产品内不透明数据库连接句柄、索引准备与维护诊断辅助
├── system/              # 【象限 1：系统宿主层 · 13 叶】进程配置、连接池、监听、缓存、异步任务、代际守护与遥测底座
│   ├── config/          #   环境变量与 .env 读取、按扩展声明切片隔离只读配置段
│   ├── primitives/      #   可控业务时钟、可取消等待与密码学安全随机源
│   ├── telemetry/       #   结构化安全日志输出与操作上下文关联
│   ├── observability/   #   实例级中立 Prometheus 指标注册表与 W3C/Zipkin 追踪导出
│   ├── hotcache/        #   实例内有界 W-TinyLFU L1 缓存与 Singleflight 并发回源合并工厂
│   ├── outboundhttp/    #   共享出站 HTTP 连接池、传输超时边界与防 SSRF 安全获取客户端
│   ├── dependency/      #   所选外部集成通道的调用超时预算、并发上限与半开熔断器
│   ├── http/            #   HTTP/TLS 监听器、路由树挂载（含流式长连接层跳过）、方法协商与可选动态日志调级监听
│   ├── database/        #   MongoDB 主从连接池、被动索引准备调度、快照事务与写就绪探针
│   ├── jobs/            #   基于 MongoDB 原子租约与心跳续期的持久异步任务队列（general / media 双队列与周期调度）
│   ├── auditstore/      #   独立安全审计专库持久化与本机独占卷故障补投
│   ├── maintenance/     #   离线维护发行的索引检查、受控序列修复与数据保留报表执行器
│   └── releasehost/     #   本机不可变版本代际目录暂存、切换意图与 /readyz 健康门禁自动回退守护
├── platform/            # 【象限 2：横切平台层 · 6 叶】跨业务共享的无业务语义协议策略
│   ├── webpolicy/       #   访问观测、双键准入限流、客户端脱敏 Peer 解析、Panic 恢复、CORS、无状态 BCP-47 语言协商、统一 JSON Responder
│   ├── sessionguard/    #   dokidoki_session 单 Cookie 与 Bearer 抽取、CSRF/Origin、账号生命周期/青少年合规与逻辑权限码守卫管线
│   ├── validation/      #   请求 DTO 校验引擎与结构化 422 字段错误转码
│   ├── patterncheck/    #   用户自定义正则表达式复杂度与 ReDoS 安全分类器
│   ├── expression/      #   跨叶富布局模板（HTML/纯文本邮件等）按实例收集与预编译
│   └── audit/           #   高风险安全与管理动作审计记录策略
├── domains/             # 【象限 3：核心业务域层 · 5 大类 34 叶】全部业务状态机、路由、词条与仓储
│   ├── identity/        #   accounts / verification / profiles / rbac / invitations / avatars / compliance / dataexport / badges / decorations（10 叶）
│   ├── community/       #   blocking / relationships / feedgroups / feed / space / moments / articles / reactions（8 叶）
│   ├── library/         #   assets / favorites / history / mediaedge（4 叶）
│   ├── video/           #   videos / tags / votes / comments / danmaku / interactive / collections / transcode / subtitles（9 叶）
│   └── site/            #   probes / secrets / systemupdate（3 叶）
└── integrations/        # 【象限 4：外部集成层 · 11 叶】封装上游供应商协议与凭据边界
    ├── imageupload/     #   图片直传 URL 签发适配
    ├── videoupload/     #   视频 TUS 可续传会话创建适配
    ├── objectstorage/   #   标准 S3/R2/MinIO 分片预签名与本机私有磁盘存储多驱动适配
    ├── mediaproc/       #   FFmpeg/FFprobe 多码率 CMAF 转码、HDR/响度均衡、抽帧/雪碧图与多档衍生图处理适配
    ├── speechasr/       #   本地 CLI / HTTP 语音识别（ASR）字幕转写适配
    ├── geoip/           #   离线 MMDB 省/国家地区级 IP 属地查询适配
    ├── realname/        #   实名核验上游提供商（含本地沙盒）适配
    ├── videosearch/     #   搜索引擎候选检索与投影写入适配
    ├── maildelivery/    #   STARTTLS 多段（HTML+纯文本）邮件投递适配
    ├── secretreader/    #   受控外部密钥管理系统只读适配
    └── releasefeed/     #   通用静态契约更新源（Update Feed v1）拉取、防 SSRF 与 Ed25519 验签适配
```

> `extensions/domains/<大类>/<叶名>/` 中的业务大类目录仅用于组织源码，不构成共享代码层；每个叶目录独立持有 `extension.json`、`extension.go` 与私有 `internal/`。各业务叶的详细职责与对外端口见[五大业务域 34 叶全景目录](../specs/domain-catalog.md)。

---

## 三、八份静态发行选集与七个进程入口

系统通过同一套扩展树按需裁剪组装出 **8 份静态发行选集（Profile）**，对应 `cmd/` 下的 **7 个独立可执行命令** 与 1 个零依赖基准校验选集：

| 发行选集（`extensions/catalog/`） | 选中单元数 | 对应进程入口（`cmd/`） | 部署角色与最小闭包特征 |
|---|---:|---|---|
| [`serverfull`](../../extensions/catalog/serverfull/profile.json) | 202 | [`cmd/server`](../../cmd/server/main.go) | 完整在线 API 服务：装配 HTTP 监听、平台守卫、L1 热读缓存、`general` 轻量异步任务工作器、全部 34 个业务叶、数据库池、审计与在线外部集成。 |
| [`mediaworker`](../../extensions/catalog/mediaworker/profile.json) | 20 | [`cmd/media-worker`](../../cmd/media-worker/main.go) | 独立重型媒体处理守护进程：仅装载 `system.jobs.media-worker`、`objectstorage`、`mediaproc`、`speechasr` 及图片衍生/视频转码/ASR 字幕工作单元，**零 HTTP 监听代码进入二进制**。 |
| [`datamaintain`](../../extensions/catalog/datamaintain/profile.json) | 41 | [`cmd/data-maintenance`](../../cmd/data-maintenance/main.go) | 一次性离线维护工具：仅装载数据库池与各域贡献的索引诊断、受控序列与预聚合计数对账、保留期与跨叶资产盘点动作，**零 HTTP 监听代码进入二进制**。 |
| [`videoindexworker`](../../extensions/catalog/videoindexworker/profile.json) | 11 | [`cmd/video-index-worker`](../../cmd/video-index-worker/main.go) | 后台视频索引对账守护进程：仅装载数据库池、标签词典、`videosearch` 写端口与视频域持久索引意图恢复器，收到信号优雅排空。 |
| [`videoindexops`](../../extensions/catalog/videoindexops/profile.json) | 5 | [`cmd/video-index-ops`](../../cmd/video-index-ops/main.go) | 视频索引单次运维命令：查询积压状态、登记库存或人工触发重放后立即退出。 |
| [`maildeliveryops`](../../extensions/catalog/maildeliveryops/profile.json) | 5 | [`cmd/mail-delivery-ops`](../../cmd/mail-delivery-ops/main.go) | 邮件投递账本核查命令：分页核对未决投递收据并按版本人工确认，**不链接 SMTP 发送器与 HTTP 服务**。 |
| [`systemupdater`](../../extensions/catalog/systemupdater/profile.json) | 3 | [`cmd/system-updater`](../../cmd/system-updater/main.go) | 宿主机多代际切换与自愈守护进程：仅装载配置、时钟与本地代际监督器，独立验签、排空切换并轮询 `/readyz` 实现启动失败秒级自动回退，**零数据库驱动与零公网监听**。 |
| [`minimal`](../../extensions/catalog/minimal/profile.json) | 0 | *（无独立进程，用于测试与门禁）* | 空选集基准：证明移除全部业务域、HTTP 与数据库后，微内核与装配骨架依然零依赖自足编译与启停。 |

---

## 四、六条核心架构不变量

1. **微内核零产品耦合**：拿走所有业务叶、MongoDB 和 HTTP 后，外部独立 Go 模块仅导入 `kernel` 即可驱动内存任务完成拓扑启动、故障监督与优雅停机（由 [`tests/arch/consumer_test.go`](../../tests/arch/consumer_test.go) 持续验证）。
2. **契约按所有者最小化分布**：`contracts/` 只放跨象限通用协议；领域能力、载荷与版本归属提供该能力的叶内 `api/`；数据库原生准备仅存在于存储适配边界与各叶私有 `internal/store/`。
3. **运行顺序 100% 由显式边推导**：严禁依赖包级 `init()`、目录扫描顺序或隐式层级假定；所有初始化与启动次序均由 `requires`、`afterContributors`、`after`、`afterIfSelected` 经确定性拓扑排序得出。
4. **单资源单关闭者与逆序回滚**：每个底层资源（连接池、监听器、后台协程、文件句柄）在获取瞬间通过 `ResourceScope.Defer` 登记唯一关闭者；即便在初始化中途失败，已获取的部分资源也严格按逆拓扑 + 同节点 LIFO 顺序回收。
5. **薄入口与语言无关核心**：`extension.go` 仅做参数传递、构造委派与贡献提交，构造期零网络/磁盘 I/O；业务用例（`internal/<domain>`）100% 语言无关且零内部技术错误外泄，多语言渲染全部收口于传输与模板边缘。
6. **编译期可证伪的物理可拔除性**：取消选中某单元仅改变运行期选集；而物理删除任意业务叶目录后重新生成选集，剩余系统仍能干净通过编译与冷构建检查，被删叶的路由、错误码与词条在产物中 **0 字节残留**。

---

[← 文档中心](../README.md) · [下一篇：微内核原语与生命周期 →](kernel-and-lifecycle.md)
