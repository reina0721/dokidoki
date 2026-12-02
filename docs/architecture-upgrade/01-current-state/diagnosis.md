# 迁移前的启动与请求链路

**上一轮迁移前基线。** 文中“当前”、旧目录和 P0–P6 均以当时快照为准，供回查迁移责任与行为。现行实现见 [发行入口](../../../backend/extensions/catalog/serverfull/run.go) · [请求绑定](../../../backend/extensions/system/http/internal/router/build.go)。

[总览](../README.md) · [隐藏行为](hidden-behaviors.md) · [文件总账](file-inventory-map.md) · [权威接口表](../../distill-spec.md)

## 入口到端口

1. `cmd/server/main.go` 接 Interrupt/SIGTERM。`config.Load` 读工作目录的 .env 和进程环境、一次性解析所有集成与产品字段。run 构建输出到 stdout 的 JSON slogger，调用 `host.Compose(app.Extensions(cfg, log)...)`。现有仓库已给每次 Compose 独立 runtime 和 Mongo 池。
2. `app.Extensions` 返回整份产品装配，混合 TLS、CORS、Cookie、AWS、SMTP、Images、Stream、Search、Mongo 和全部领域；`internal/features` 把 constructor、route build closure 和索引 setup 适配到 Fx 软件包。`httpapi.Feature` 的 Build 在 Fx 私有模块，Source 才放进 `http.routes`。另有 `http.middleware/http.readiness/mongo.setups/host.hooks/host.checks` 几个 string tag 通道。
3. `host.Compose` 拒绝重复 owner，用 `fx.ValidateApp` 以及 `fx.New` 加 `Invoke` 驱动组装；check 按 ID 执行。hooks 先按 Phase/Order/ID 排好，再检查 `After` 是否已排在前面。因此合法依赖不能主动调整顺序。full 合同由 `app.inventory` 钉死二十组路由、十个 setup、一个 primary 探针及五层管线；这里只检查必须存在的项，允许新增项。
4. 启动的模板检查、共享 transport、Mongo 准备和 HTTP 开放有明确时序。`Store.Start` 在候选 db 跑完所有 setup 才向原子指针发布。`features.onDB/Deferred`、BindIdentity、BindVerification、延迟 Build 使 route 构造拿到就绪 DB。HTTP 组装检查 owner、method/path、chi 规范化后的冲突，然后开始监听。若只移动目录仍保留闭包与 Fx tag，每个域仍依赖原全局层。
5. `Wait` 收到致命故障或信号后，入口用独立关闭期限调用 `Stop`。旧 host 对 hook panic 作脱敏捕获，Fx 只回滚完成的 hook，所以 Mongo 失败时有自己的补偿。新内核要求每个 owner 在取得资源当下就登记，因此部分成功的扩展也可对称清理。

## 请求到数据

`Server.BaseContext → 外层管线 → chi 路由 → Route.Bound(operation.Info) → 局部校验/权限 → handler → service → repo 或外部 client`。大多数调用将 `r.Context()` 传到底部；txn 中换用 driver 回调给出的 ctx。request-local 已有操作标识，无全局请求 map。logger 的注入以及 route 执行前后对 owner 的可见性并不一致，现有 access log 记录 method/path/status/duration。准备阶段不应为追求统一而改变公开错误的先后次序。

| 实际跨界 | 现状风险与例子 | 迁移时保留的工作单元 |
|---|---|---|
| 账户与资料、邀请、验证 | 注册会写多份文档，身份查询分别给按 UUID、UID 和 profile 的调用方。所有实现散在三四个包。 | 将注册编排留在 accounts，把协作者变成显式窄端口；原子事务同源同 session，保留重复、冷却和回滚语义。 |
| 动态、分组、历史、收藏 | `LibraryStore` 同时供应两个域；`Feed` 同时修改关系、查询隐私、取关注者与视频。 | 从同一旧文件按方法拆，写者、读投影和授权各有 owner，保留排序分页和聚合快照。 |
| 视频及外部系统 | 审核/删除有事务及同步索引结果，图片/流/检索三条通道共享 transport 的不同视图。 | 审核编排归 videos，供应商协议归独立集成。读取、水位、重复记录、错误信息与补偿以一致性页逐项冻结。 |
| 路由和资源建表 | `handler.routes`、`features.*`、`app.inventory` 三处更新才能加一个 owner。 | 叶子提交方法路径和 setup，catalog 指定发行。完整行为基线移入产品兼容测试，通用运行时检查冲突与依赖。 |

## 参考工作树与证据优先级

Go 版本的当前可观察行为是本次迁移基准。固定提交的 TS 服务端说明历史语义，Web 与控制台说明哪些状态、字段或 Cookie 确实被消费。出现差异时记录复现输入、Go 当前响应和两边消费者的预期，按兼容处置表评审；不把重构当作改接口的机会。客户端未调用的接口同样保留。已有[接口规范](../../distill-spec.md)按 13 个模块标明输入来源、返回、兼容处置、参考文件与用例。

- Web 的本人资料/启动资料在 SSR 可从 Cookie 获取也可回退到 body，页面读取 hint 与实际返回字段；GET 和响应 header 也影响客户端。看 [Web UserController](../../../.references/web/composables/api/User/UserController.ts)。
- 控制台的 staging secret 页面通过包装器消费结果，角色页按 UID 查询。公开路由、权限错误、环境条件与大小写字段均需保留。看[密钥调用](../../../.references/console/src/api/Secret/ConsoleSecretController.ts)、[角色调用](../../../.references/console/src/api/Rbac/RbacController.ts)。
- 固定版服务端的事务、投票或并发案例可对照 Go repository 和集成测试；不可在参考工作树执行构建。看[评论事务案例](../../../.references/backend/tests/video-comment-transactions.test.cjs)、[引用基线](../../../.references/AGENTS.md)。
