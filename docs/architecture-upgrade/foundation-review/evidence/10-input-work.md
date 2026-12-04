# 批次 10　输入工作量与 Mongo 查询

完整发行在现有校验和查询处采集 `input.work`。计数器按操作和结果分组，直方图按操作汇总实际耗时。一次请求可以触发多个不同操作，例如标签搜索先解析表达式，再读取 Mongo 游标。各项耗时分别解释，不能直接相加推算服务端 CPU。绑定使用可选的 `telemetry.observe@1`，未选择观察者的发行沿用原注册入口、校验和查询。[工作量记录](../../../../backend/contracts/infra/telemetry/work.go) · [指标字典](../../../../backend/extensions/system/observability/internal/metrics/labels.go) · [指标定义](../../../../backend/extensions/system/observability/internal/metrics/registry.go)

## 如何读取指标

| `operation` | 采样位置、预算与结果含义 |
|---|---|
| `regexp` | `patterncheck.classifier@1` 每次调用执行一次分类。超过 120 **字节**，或现有重复量检查判定语法有效但不安全，记 `over`。其他无效语法记 `unknown`，其余记 `within`。120 来自屏蔽写入口已有的字节快速检查，域内另有精确的 30 UTF-16 码元上限。标签搜索一向只消费语法有效性，仍接受原本合法的长表达式。没有操作符的有效 UTF-8 原文走字面量快速路径，其余继续走已锁定的 ECMAScript 解析器和原重复检查。[分类器](../../../../backend/extensions/platform/patterncheck/internal/pattern/syntax.go) · [写入规则](../../../../backend/extensions/domains/community/blocking/internal/rules/input.go) · [标签搜索](../../../../backend/extensions/domains/video/tags/internal/httpapi/search.go) |
| `dto` | 记录一次实际 `ValidDTO` 验证所用的时间，包括按字段验证。配置 `VALIDATION_DTO_OBSERVE_BUDGET` 后，耗时超过预算记 `over`，其余记 `within`。未填时仍测量时间，类别为 `unknown`。采样复用验证结果，不额外遍历嵌套输入或再次调用自定义规则。[验证绑定](../../../../backend/extensions/platform/validation/extension.go) · [验证次数与配置测试](../../../../backend/extensions/platform/validation/work_test.go) |
| `stored_regex` | 内置提供者确认浏览者身份后，读取并构造首页、评论或弹幕过滤管线。替代提供者在评论二次校验中的矛盾裁决另见[二次校验裁决](10-comment-visibility-decision.md)。每次报告一次。旧写契约允许已有 3 条时再插入 1 条，因此 5 条起记 `over`。最多检查 4 个已读取的表达式，每条超过 30 UTF-16 码元记 `over`。缺失值、游标或解码故障记 `unknown`，没有超界或未知项记 `within`。观察只量化所保存输入的规模，继续将旧表达式交给原 Mongo 管线；关键词仍按原逻辑转义。[游标与范围](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/community/blocking/internal/visibility/viewer.go) · [大小检查](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/community/blocking/internal/visibility/rules.go) · [原 Mongo 条件](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/community/blocking/internal/visibility/pipeline.go) |
| `page` | 黑名单、视频评论和 RBAC 路径／角色列表在查询所有者处计时。按历史单页窗口 100 行观察请求想读到的末行。合法分页用除法判断 `page × pageSize > 100`，免去整数溢出；超窗口记 `over`，未分页记 `unknown`。原所有者决定缺参、零值、溢出和空集合响应。RBAC 在进入存储前已拒绝的参数不会产生数据库工作样本。100 行是观察分界，不能据此推断实际扫描行数或更改截断位置。[黑名单](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/internal/store/list.go) · [评论](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/list.go) · [RBAC 参数](../../../../backend/extensions/domains/identity/rbac/internal/http/list.go) |
| `mongo_regex` | 视频标签、浏览历史、带非空正则筛选的 RBAC 列表记录实际逻辑读取，涵盖该调用的计数、游标读取及已有投影。对照调用时有效的上下文截止时间，完成于预算内记 `within`，到期记 `over`。缺截止时间或提前发生技术错误记 `unknown`。RBAC 计数成功为零沿用原公开失败响应，已完成的计数按查询完成记录。耗时包含客户端等待，不能单独归因于一次匹配。[标签读取](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags/internal/persistence/find.go) · [浏览历史聚合](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/internal/store/filter.go) · [RBAC 查询](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/rbac/internal/store/list.go) |

所有生产标签取自固定字典。表达式、正文、页码、UID、关键词、Mongo 命令和配置值均不作为指标标签。默认 DTO 与分类器能力的 v1 调用没有请求上下文，这两处提供实例级聚合。查询所有者保留实际请求上下文。未通过认证的浏览者不会触发历史规则游标观察。验证错误、查询数据故障和分页结果继续经各自原公开边界返回。[协议](../../../../backend/contracts/infra/telemetry/telemetry.go) · [公开契约](../../../distill-spec.md)

## 配置、驱动与部署边界

| 选中单元与键 | 部署效果与回切 |
|---|---|
| `platform.validation.dto` · `VALIDATION_DTO_OBSERVE_BUDGET` | 可选正 Go duration。只调整该实例的阈值分类。删除配置重启后重新按 `unknown` 汇总，同时持续采样耗时。[加载器](../../../../backend/extensions/platform/validation/extension.go) |
| `domains.tags.http` · `TAG_SEARCH_QUERY_TIMEOUT` | 可选正 Go duration。标签语法校验通过后，在原请求上为 Mongo `Find` 与 `Cursor.All` 设置该实例的子预算。父请求更早到期时以父请求为准。到期复用原数据查询失败文案，省略 `result`。按 ID 获取标签不进入这项预算。删除配置重启后继续沿用原调用方截止时间。两项配置的非法值均只按键名报错。[标签加载器](../../../../backend/extensions/domains/video/tags/extension.go) · [原错误投影](../../../../backend/extensions/domains/video/tags/internal/httpapi/reply.go) |

本仓锁定 `regexp2/v2 v2.14.0` 及 `mongo-driver/v2 v2.10.1`。应用在本机解析标签表达式，匹配数据发生在 Mongo。驱动对返回调用方游标的 `Find` 和 `Aggregate` 特意省略自动 `maxTimeMS`。定向测试给真实标签搜索设置 10 秒的子预算，仅检查发出的 `find` 命令是否包含该字段，结果为 1 次 `find`、0 次携带 `maxTimeMS`。此项实测仅覆盖 `find` 发包，`aggregate` 的省略依据锁定版本源码。客户端退出等待与服务端执行终止应分别验收。[锁定依赖](../../../../backend/go.mod) · [真实游标测试](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags/internal/catalog/store_test.go)

生产环境的服务端硬上限、允许拒绝哪些历史输入、合法流量的耗时分布须由各部署确认。本次使用专用副本集上的临时库，未修改集群参数。部署者可先抽样核对 `stored_regex/over` 和 `page/unknown` 所对应业务的旧数据，修复前用原 Mongo 筛选比较可见结果。启用更短的标签查询预算前须用该部署负载核定阈值，确认新增超时失败可接受。深分页解释计划、联合索引和系统级容量归批次 12，由实际读路径复核。[分批实施计划](../implementation.md)

## 定向测试

2026-12-02，专用副本集上执行 `-count=1 -p 1`。41 个包、71 个顶层测试均通过，无跳过。证据索引只保留包名、测试名和结果。该组记录为阶段验证。[本机去值记录](../../storage-provider-neutrality/00-index.md#文档验收与历史证据)

- 屏蔽测试确认新写按既有规则处理有效性和安全性，31 码元的历史表达式仍能筛掉原应屏蔽的视频。已验证会话后来源拒绝，事务回滚，账户临时锁还原，生效表和归档表均无新增记录。评论投票和自删拒绝发生于原身份证明之后，未调用写入端口。[历史过滤](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/community/blocking/internal/visibility/pipeline_test.go) · [原子回滚](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/internal/store/mutations_test.go) · [评论写入次序](../../../../backend/extensions/domains/video/comments/internal/discussion/origin_test.go)
- 评论实库列表覆盖正常页、未分页、空结果、偏移溢出和前置过滤失败。RBAC 保留缺失页码、超界页与零匹配的既有结果。语法／安全两种裁决、合法长标签、零分配字面量及无命中成功返回空数组均有定向检验。1 纳秒子预算仅用于确定性演练，到期后同库按 ID 读取及下一次正常搜索仍可用。[评论列表](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/list_test.go) · [RBAC 边界](../../../../backend/extensions/domains/identity/rbac/internal/http/contracts_test.go) · [标签搜索](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags/internal/httpapi/routes_test.go) · [分类器](../../../../backend/extensions/platform/patterncheck/internal/pattern/work_test.go)
- 复跑原解码用例，空请求体按原规则进入处理，语法错误和尾部内容返回 400，超过 1 MiB 的既有分支返回 413。浏览历史标题仍按 200 UTF-16 码元检查，超过时提前结束计数，之后的会话校验和 Mongo 调用顺序保持原契约。[解码](../../../../backend/extensions/platform/webpolicy/internal/codec/decode_test.go) · [浏览历史输入](../../../../backend/extensions/domains/library/history/internal/history/filter.go)
