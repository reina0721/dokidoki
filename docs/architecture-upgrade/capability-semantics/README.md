# 数据库与外部服务的能力边界

**实施版。** 清查基线为 `origin/main@b5b21ea320bffaa4575b11cf595c19c86957f74f`，旧方向封存在英文分支 `archive/database-development-wrong-direction`。底账的数量及缺陷指该版本。以下四项决定约束实施与放行。审计底账的源码链接固定在取证时的提交。当前运行说明、命令和选集由项目指南维护。[当前目录与所有者](../README.md) · [扩展接线](../../../backend/extensions/README.md) · [五个进程](../../../backend/cmd/README.md)

[终验简报及逐批提交](12-acceptance.md)记录候选源码、四项裁决、六个静态选集与全量门禁结果。

## 建议审阅顺序

| 文档 | 可在这页作出的判断 |
|---|---|
| [01 系统与共享契约底账](01-system-contracts.md) | 逐包识别真实驱动边、已有中立契约、维护动作、准备顺序、审计与遥测。 |
| [02 五个集成与六个平台叶](02-integrations-platform.md) | 查看每项线协议、业务命名/物理地址的实际主人及现有具名消费者。 |
| [03 五个域的所有权](03-domain-ledger.md) | 查 22 个基线业务叶的逐叶裁决与收敛后的 21 叶；绑定明细按[社区](03a-community.md)、[身份](03b-identity.md)、[资料库](03c-library.md)、[站点](03d-site.md)、[视频](03e-video.md)分册。 |
| [04 数据库能力设计](04-database-design.md) | 用收藏夹、投影、审计和维护推导实际 Go 类型、单池可见性、资源顺序和只读/写入边界。 |
| [05 六个发行与架构红线](05-catalog-architecture.md) | 复核 60 个有条件的域文件、五个坏变体、八份依赖标签的架构测试、旧豁免与应替代的证明。 |
| [06 HTTP 逐路由对照](06-http-compat.md) | 逐条查看 111 个方法/路径、两种 owner、匿名线结果、已有会员/业务结果及覆盖缺口。 |
| [07 命令与存量部署](07-process-config.md) | 按命令查启动、退出、输出与取消；按 121 个生产配置选择器查旧键、拟定标准键、空值、冲突和回切。 |
| [08 批次、回退与分层验收](08-rollout-gates.md) | 确定每批可编译的最小切面、需要运行的定向测试，以及一次全量放行的边界。 |
| [09 数据库清单连边索引](09-binding-ledger.md) | 反查 83 个相关单元的注册、槽/端口方向、具名字段和发行；与 03 的完整域清单分别按旧边、按 owner 查找。 |
| [10 外部 Go 嵌入](10-go-consumers.md) | 复核 38 个显式函数签名断言及额外调用夹具，决定源码兼容版本窗口。 |
| [11 跨进程业务链与存储等价条件](11-workflows.md) | 按业务链核验 HTTP、提交、外呼、恢复及维护的共同结果；查明将来换库必须证明的行为。 |

## 核心判断

1. **产品确实只用一套 MongoDB。真正泄漏的是对它的访问权。** 43 个生产清单均已使用 v2，156 个声明都进入过六发行之一。四个原生能力合计有 95 个 requires，其中 91 个来自业务域，4 个来自系统。12 个单元向一个接收方提交带原生参数的 setup。把 `mongo.database` 改写成 `database.handle` 会让同一裸句柄换个名字继续穿过装配。建议取消这条公共通道，落实到现有查询、事务或维护动作的最小有类型操作。[真实公开类型](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongo/api/setup.go) · [全部边与计数](09-binding-ledger.md)
2. **公共协议已有可复用部分。** `transaction.within`、`storage.write-readiness`、三个维护槽、`audit.sink` 都有真实中立消费者。污染藏在方法体、注释和导出壳里，如审计通过 `HasErrorLabel("UnknownTransactionCommitResult")` 判断未确认，历史摘要的字节算法与 BSON 的解释写在一起。建议在数据库私有层解释原生错误，在公共层表达“提交未确认”；历史键字节、检查点和落盘形状继续回读。[审计分类](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/contracts/infra/audit/event.go#L40) · [摘要](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/contracts/infra/naturalkey/digest.go) · [逐包底账](01-system-contracts.md)
3. **集成目录正好五个，五个服务已提供六个有业务意义的输出能力。** 图片适配器替资产域决定头像/封面对象名，机密适配器认识站点的 `console.staging-backend`，共用依赖描述符和遥测出口还携带历史厂商标签。精简的是公开词汇和反向知识；请求、鉴权、确认、排序和错误顺序保留。HTTP 的 TUS 头、历史客户端字段及线上指标在各自边缘做明确兼容。[图片规划](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/internal/naming/prefix.go) · [机密选择](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/awssecrets/extension.go) · [协议与策略](02-integrations-platform.md)
4. **feed 的特殊之处在联合查询与物理所有权。** 现状是 22 个叶；feed 负责请求，feedmongo 单独提供读模型。它先过滤，计数分支保留缺失作者的候选，页分支在展开缺失资料前取页，然后做页内排序。合并公共读注册后保留这条查询的语义和独立选择能力，并把“整个叶只有一个单元”才能获准跨集合只读的旧规则换成逐操作证明。[物理投影](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/internal/store/page.go#L44) · [旧规则](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/arch/projection_ownership_test.go) · [域裁决](03-domain-ledger.md)
5. **默认选集完整，标签构建才断链。** serverfull、datamaintain、maildeliveryops、videoindexops、videoindexworker、minimal 的正常选中数分别为 124、28、5、5、11、0。五个非空选集在另一 build region 只剩声明和错误诊断，Build 在读配置前返回。须修注册来源、物理闭包和依赖标签的测试，再重生成；保留有效的平台约束与通用生成器对非法外部输入的诊断。[六份逐项核查](05-catalog-architecture.md)
6. **111 条路由的覆盖深度不同。** 匿名快照、冻结路由表和正式选集三者键集一致。会员快照另有 59 条，25 个具名结果用例只覆盖部分分支。稳定 header/body、动态 Date、五枚注册 Cookie 与对应数据行需分别验证。5 个命令也有不同输出、权限和退出语义，仅启动 server 不足以验收维护、收据和索引工作负载。[HTTP](06-http-compat.md) · [命令与配置](07-process-config.md)

## 关键命名

| 当前 | 建议（目录相对 backend/extensions） | 边界 |
|---|---|---|
| system/mongo、system.mongo.pool、system.mongo.readiness | system/database、system.database.pool、system.database.readiness | 保留 transaction.within 和 storage.write-readiness。连接、方言、候选句柄与发布操作仅在实现内。 |
| mongo.database、mongo.adapters | database.connection；通用适配器能力退役 | 根注册将不透明连接传给自治仓储；原生访问仅在私有存储边界。 |
| mongo.setup、mongo.maintenance-reader、mongo.repair-step；system/mongomaintenance | database.setup、各领域既有维护检查/报告/修复槽；system/maintenance | 每叶拥有准备及维护动作，宿主调度并验证旧 12 项顺序、权限及检查点。 |
| integrations/cfimages、cfstream、elasticvideo、awssecrets、smtp | 同一象限内原位更名为 imageupload、videoupload、videosearch、secretreader、maildelivery | 单元依次为 integrations.imageupload.sign、integrations.videoupload.create、integrations.videosearch.index、integrations.secretreader.read、integrations.maildelivery.delivery。仅在实际公共签名/语义有不兼容变化时提升能力 major。 |
| domains/community/feedmongo 的 domains.feedmongo.read；domains.blocking.mongo-list | domains.feed.read / BindPage；domains.blocking.list / BindList | 保留 feed.content-page、blocking.list-page 及各自独立的 HTTP 单元。 |
| MONGODB_URI、MONGO_MAINTENANCE_MODE、CF_IMAGES_ENDPOINT_URL 等 | DATABASE_URI、MAINTENANCE_MODE、IMAGE_UPLOAD_ENDPOINT 等 | 私有旧键翻译只为选中 owner 生效；声明、错误位置及存量脚本如何衔接以逐键表为准。[逐键对照](07-process-config.md) |

## 四项实施决定

| 决定 | 工程依据与验收 |
|---|---|
| **源代码 ABI** | 直接退役旧驱动参数、旧路径和存储条件标签。保留原夹具的可观察业务断言，对照 HTTP、五命令、老数据和旧部署。[调用底账](10-go-consumers.md) |
| **业务叶自治** | 数据库宿主只管池、事务、写就绪与准备调度。业务查询、写入、索引与维护动作留在本叶，审计落盘留在 auditstore。沿用叶根具名注册。物理删叶后验证剩余选集及其编译闭包。[设计](04-database-design.md) |
| **配置与可观察输出** | 用现有选集和一次快照，各叶 loader 局部双读。等值接受、冲突脱敏失败；旧指标和 CLI 字段在出口投影。原生连接专属设置保留其真实语义。[配置](07-process-config.md) |
| **固定历史档案** | 按已核对的归档目录及 Git 版本验证，活文档跟随源码。源码搬迁后不留旧目录。[规程](05-catalog-architecture.md) |

五种裁决的口径是：**保持现状**用于已有边界与行为；**增量补齐**用于证据、语义或约束尚缺一环；**局部重构**用于保留操作而移动归属或翻译；**重新设计**用于现有公共接口本身泄漏；**全景预留**只记录目前没有消费者的设想。实施不改变三模块与四象限，不新增数据库引擎、平行集成或 ORM。执行次序见[分批实施](08-rollout-gates.md)。
