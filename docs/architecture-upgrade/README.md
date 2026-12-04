# 后端架构

## 目录与所有权

以下路径相对仓库根。服务从 `backend/cmd/server` 启动。三个 Go 模块的导入路径和开发命令见[模块边界与工作区](04-discovery-and-governance/module-boundaries.md)。

```text
backend/
├── cmd/server/main.go                        HTTP 站点入口，选择 serverfull
├── cmd/{data-maintenance,video-index-worker,video-index-ops,mail-delivery-ops}/
│                                             每个命令选择独立发行并处理信号
├── kernel/                                   独立 Go 模块，只依赖标准库
│   ├── graph/{graph.go,sort.go,cycle.go}      标识、显式边、拓扑计划与环证据
│   ├── host/{app.go,state.go,resources.go,supervisor.go,drain.go}
│   ├── bind/{key.go,scope.go,seal.go}        短寿命、分所有者的装配作用域
│   ├── operation/{info.go,context.go}        context 上复制的操作元信息
│   └── bus/{topic.go,dispatch.go,drain.go}   实例级有界进程内通知
├── contracts/                                独立 Go 模块，包含公开协议
│   ├── spi/{manifest.go,extension.go,version.go}
│   ├── transport/{route.go,middleware.go,probe.go}
│   ├── infra/                                配置、准入、审计、时钟、依赖、熵、故障、维护、自然键、遥测与事务协议
│   ├── expression/                           资源与视图协议、文本和 HTML 编译
│   └── events/{lifecycle,health}/            系统事件声明与载荷
├── extensions/
│   ├── catalog/                              六个独立 Go 包，各含 profile.json 和 catalog_gen.go
│   ├── assemble/{plan.go,bind.go,start.go}   声明译为内核计划，诊断归属
│   ├── system/
│   │   ├── config/{extension.go,internal/{source,section}/}
│   │   ├── dependency/{extension.go,internal/channel/}  所选外部集成的逻辑调用预算与故障隔离
│   │   ├── auditstore/                       审计专库与本地补投
│   │   ├── primitives/                       业务时钟、等待与安全随机
│   │   ├── maintenance/                 独立维护发行的检查、修复与保留报告
│   │   ├── telemetry/{extension.go,internal/logging/}
│   │   ├── observability/{extension.go,internal/{metrics,tracing}/}
│   │   ├── http/{extension.go,internal/{listener,router,negotiation,tls}/}
│   │   ├── database/{extension.go,api/,internal/{pool,setup,session}/}
│   │   └── outboundhttp/{extension.go,internal/pool/}
│   ├── internal/dbconn/                     产品内连接引用及私有存储适配辅助
│   ├── platform/
│   │   ├── audit/                            安全事实与记录策略
│   │   ├── expression/{extension.go,internal/catalog/}  按实例收集、编译和发布资源视图
│   │   ├── webpolicy/{extension.go,internal/{access,codec,cors,recover}/}
│   │   ├── sessionguard/{extension.go,api/,internal/{cookie,guard}/}
│   │   ├── validation/{extension.go,internal/binding/}
│   │   └── patterncheck/{extension.go,internal/pattern/}
│   ├── domains/                              五个业务大类，20 个独立扩展
│   │   ├── identity/                         身份与权限
│   │   │   ├── accounts/                     账号、凭据与会话
│   │   │   ├── invitations/                  邀请码发放与认领
│   │   │   ├── verification/                 邮箱验证与二次验证
│   │   │   ├── profiles/                     用户资料、设置与审核
│   │   │   ├── avatars/                      头像上传授权
│   │   │   └── rbac/                         路径许可、角色与指派
│   │   ├── community/                        社区关系与动态
│   │   │   ├── blocking/                     屏蔽与可见性
│   │   │   ├── relationships/                关注关系、列表与统计
│   │   │   ├── feed/                         动态内容
│   │   │   └── feedgroups/                   动态分组、成员与审核
│   │   ├── library/                          个人历史与收藏
│   │   │   ├── history/                      观看记录与进度合并
│   │   │   └── favorites/                    收藏夹
│   │   ├── video/                            视频与互动
│   │   │   ├── videos/                       视频读取、上传、投稿与审核
│   │   │   ├── tags/                         视频标签
│   │   │   ├── votes/                        视频赞踩
│   │   │   ├── comments/                     视频评论、修订与评论赞踩
│   │   │   └── danmaku/                      弹幕
│   │   └── site/                             站点入口与运维
│   │       ├── probes/                       健康与就绪探针
│   │       └── secrets/                      Bearer 专享控制台机密只读
│   └── integrations/
│       ├── imageupload/    videoupload/    videosearch/
│       └── maildelivery/   secretreader/
├── tests/{arch,compat}/                     架构红线与现代 API/i18n 契约验收
├── tools/extcatalog/{main.go,openapi.go,internal/{scan,validate,emit}/}
├── .cache/                                  依赖、构建、工具与测试临时数据
└── dist/                                    发布产物
docs/architecture-upgrade/                   架构与验收专题
.references/{backend,web,console}/            保留固定提交完整工作树，静态核对
```

`extensions/domains/<业务大类>/<扩展名>/` 中的大类仅用于查找源码。每个叶目录在产品 Go 模块内独立持有 `extension.json`、`extension.go`、`openapi.yaml`、`internal/locales/{en,zh-Hans}.json` 和私有实现。完整发行当前选中 107 个单元（涵盖全部 20 个现代化业务域叶、16 项 `database.setup` 及 `extcatalog openapi` 1:1 契约拼装），按声明 ID、能力依赖和接收者的贡献顺序装配。[serverfull 选集](../../backend/extensions/catalog/serverfull/profile.json) · [拓扑核对](../../backend/extensions/catalog/serverfull/catalog_test.go) · [现代 API 与全量 i18n 演进专题（已完成 Batch 0–7）](modern-api-and-i18n/README.md)

`videos` 的入口只提交声明。读取、管理、上传传输、检索编排和持久化各有私有实现，索引客户端归 `videosearch`。`verification` 持有邮件布局、译文与语言别名，完整发行将其作为 `verification.mail` 资源交给 `platform.expression.renderer`。邮件用例通过 `verification.templates@1` 借用自己的视图。`greeting` 由薄入口、处理函数与特征测试组成。提供者可在本叶 `api/` 发布输出类型；消费叶在本地声明窄接口，由发行生成绑定校验赋值。私有实现放在本叶 `internal/`。

接入任务入口、其他传输、配置热更新、指标与追踪、驱动观察、出站策略或持久事件时，按扩展位矩阵核对接入条件、协议所有者和验收方式。[扩展位矩阵](03-extension-ecosystem/extension-points.md)

独立任务可直接用 `kernel/host` 提交执行计划。外部应用需要按发行装配扩展时，引入 `kernel` 和 `contracts`，并以应用自己的模块路径和 profile 生成绑定。`extensions/assemble` 承担应用装配，调度、类型绑定和监督由内核提供。[交付形态指南](../../backend/cmd/README.md)

## 架构约束

1. 可携带性用一项可执行实验判定：拿走产品、Mongo 和 HTTP 后，用独立任务驱动同一个微内核启动、监督并停机。内核只理解节点、边、资源、任务、事件和操作标识。
2. 契约按所有者分布。公共规范与基础协议归 `contracts`，领域能力、载荷和版本归领域公开 API。Mongo 原生 setup 仅存在于 Mongo 适配协议和选用它的域内持久化实现。
3. 四类扩展按责任归档。运行顺序由声明中的能力和显式边产生。发现、发行选择、绑定、资源初始化分别验证。外部入口、管线、索引和探针通过同一扩展协议贡献，注册完成前禁止接流量。
4. 构造器显式接依赖。绑定视图在装配结束时失效，宿主只管理状态和释放责任，请求和任务一路传标准 `context.Context`。每个资源有一个关闭者。取得一部分资源后失败也能逆序释放。
5. 入口只保留声明、构造委派与贡献提交。复杂模块按职责拆文件和私有子包，简单模块保留所需的类型与函数。
6. 用兼容测试核对完整发行的 HTTP、Cookie、数据、权限、外部错误与副作用顺序。删除扩展后重新选择和生成，完整发行仍要求的能力必须在首次应用 I/O 前报告缺失。支持独立发行与进程重启升级。

## 架构专题

| 顺序 | 专题 | 核对内容 |
|---|---|---|
| 1 | [升维前诊断与当前落点](01-current-state/diagnosis.md) → [隐藏行为](01-current-state/hidden-behaviors.md) → [路由与 setup 底账](01-current-state/routes-and-setups.md) → [逐文件总账](01-current-state/file-inventory-map.md) → [身份文件](01-current-state/identity-files.md)、[社区文件](01-current-state/community-files.md)、[视频文件](01-current-state/video-files.md)、[视频一致性](01-current-state/video-consistency.md) | 一条请求今天经过哪些对象，哪些行为需要逐字节对照？ |
| 2 | [内核原语与状态机](02-kernel-and-contexts/kernel-primitives.md) → [失败与资源](02-kernel-and-contexts/fault-and-resources.md) → [三个上下文](02-kernel-and-contexts/three-contexts.md) | 拔掉 HTTP 和产品后还剩哪些执行责任？ |
| 3 | [贡献协议](03-extension-ecosystem/contribution-protocol.md) → [所有权与交互](03-extension-ecosystem/contract-ownership.md) → [协议演进](03-extension-ecosystem/protocol-evolution.md) → [全景扩展位](03-extension-ecosystem/extension-points.md) → [两个接入演练](03-extension-ecosystem/onboarding-walkthrough.md) | 谁声明、谁消费、谁有权修改？ |
| 4 | [发现与构建](04-discovery-and-governance/discovery-and-build.md) → [模块边界](04-discovery-and-governance/module-boundaries.md) → [架构守卫](04-discovery-and-governance/arch-guard-rules.md) | 删除目录之后，哪个发行还能编译，哪个应该在预检失败？ |
| 5 | [技术选型矩阵](05-tech-stack/evaluation-matrix.md) → [最小自写范围](05-tech-stack/minimal-custom-scope.md) | 哪些实现可以直接复用，哪些取舍需要验证？ |
| 6 | [逐阶段清退](06-migration-and-acceptance/phased-roadmap.md) → [七项卸除与替换实验](06-migration-and-acceptance/removability-matrix.md) → [验收要求](06-migration-and-acceptance/review-and-gates.md) | 每阶段用什么证明可交付、何时可以回切？ |

## 通用后端底座审阅

本轮多人社区与文件传输的终态树、交付进度和逐批证据入口见[社区演进全景](community-evolution/panorama.md)。各专项设计见[社区演进索引](community-evolution/README.md)。

上一轮落地后的基础设施审计从当前工作树核对命名、协议和依赖守卫，并按实际消费者排出可回切的实施批次。[底座全景预览与交付状态](foundation-review/panorama.md) · [审阅总览](foundation-review/README.md) · [漂移对账](foundation-review/drift-ledger.md) · [分批实施](foundation-review/implementation.md)

核对接口时，先查接口与数据契约，再对照 Go 实现、网页和控制台的实际调用。[接口与数据契约](../distill-spec.md) · [完整发行路由清单](../../backend/tests/compat/route_inventory_test.go)


## 发行入口与具名能力

| 选集 | 入口及部署职责 |
|---|---|
| [serverfull](../../backend/extensions/catalog/serverfull/profile.json) | [server](../../backend/cmd/server) 启动完整站点，消费 HTTP、数据库、业务域和选中的上游。 |
| [minimal](../../backend/extensions/catalog/minimal/profile.json) | 空选集用于验证基础装配，无单独进程。 |
| [datamaintain](../../backend/extensions/catalog/datamaintain/profile.json) | [data-maintenance](../../backend/cmd/data-maintenance) 调度各所有者的检查、修复和保留动作。 |
| [videoindexworker](../../backend/extensions/catalog/videoindexworker/profile.json) | [video-index-worker](../../backend/cmd/video-index-worker) 从视频权威数据恢复应发布的投影。 |
| [videoindexops](../../backend/extensions/catalog/videoindexops/profile.json) | [video-index-ops](../../backend/cmd/video-index-ops) 读取积压和提交人工重放。 |
| [maildeliveryops](../../backend/extensions/catalog/maildeliveryops/profile.json) | [mail-delivery-ops](../../backend/cmd/mail-delivery-ops) 核查投递收据并认可指定版本。 |

持久化叶将 database.connection 传给本叶私有存储，数据库宿主按 database.setup 的顺序运行被动准备。资产所有者分配图片对象名和到期时间，由 media.image-upload 签发地址。视频续传接入 media.resumable-upload，候选搜索及投影同步分别使用 video-search.candidates 和 video-search.projection。控制台携带逻辑资源读取 secrets.read，验证域通过 mail.delivery 接收确定或未确认的投递结果。[数据库清单](../../backend/extensions/system/database/extension.json) · [五个集成所有者](../../backend/extensions/integrations) · [新增扩展](../../backend/extensions/README.md)
