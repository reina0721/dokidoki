# 批 4 架构守卫实测

批 3 的生产源码 `7c8e4855` 有三条从低象限主动请求高象限的边。新守卫在已声明单元和实际 serverfull 两处均报出 `platform.sessionguard → accounts.subject`、`platform.sessionguard → rbac.path`、`system.telemetry.control → audit.recorder`。在批 4 候选 `29f75dd9ba97` 上，六个产品与全部已声明单元的方向违规均为零。原生存储迁移还有 474 个具名位置，见下表。[边界设计](../boundaries.md) · [验收规程](../gates.md)

## 四象限与选集

守卫从真实物理叶路径得到象限。清单经发行工具的读取器展开简写，再从每个 profile 的 `extcatalog describe` 输出调用 `assemble.Resolve`，检查版本、供应者、生命周期边及插槽接收者。未选单元仍要满足方向约束。被动发布贡献与主动获取能力有独立判据。设置 `AfterContributors` 才要求贡献先于接收者。

| profile | 单元 | 主动 requires | 被动贡献 | 无供应者可选项 | 显式 after |
| --- | ---: | ---: | ---: | ---: | ---: |
| datamaintain | 22 | 2 | 19 | 1 | 0 |
| maildeliveryops | 5 | 3 | 0 | 1 | 0 |
| minimal | 0 | 0 | 0 | 0 | 0 |
| serverfull | 96 | 333 | 41 | 0 | 1 |
| videoindexops | 4 | 3 | 0 | 1 | 0 |
| videoindexworker | 9 | 9 | 0 | 3 | 0 |

反例将名为 `system.lookalike` 的供应者放在 domains 实体目录。即使空选集未激活任何边，声明中的低层可选依赖仍报错。在同时选中两个单元的 profile 中同一依赖仍报错，反向的被动贡献和有条件的排序各自通过。

## 中立端口、动态数据与驱动

`go list -export -deps` 提供当前目标真实参与编译的包和文件。Go 类型信息跟踪类型别名、泛型参数、嵌套容器、导出方法和接口嵌入。源码检查比对能力、需求、收集器、贡献与普通业务中的供应商名称，还检查 HTTP 单元直接请求原生存储、公共维修结构的存储细节、具体 SDK 使用和查询操作符。驱动实现依据物理所有者与私有适配角色识别。

跨文件试件在第二个 Go 文件中声明原生类型别名和操作名查找表。公共类型通过泛型包装返回游标时仍被定位。操作符经表索引、字符串拼接、函数返回、实参传递或局部别名成为 map 键时，诊断指向实际消费符号。用户提交的字符串键、技术审计动作、原有 HTTP 字段标签与私有原生适配均有通过样例。静态检查覆盖可解析的 Go 类型与这些明确的数据流，真实动态值另由领域投影验证。

标签仓储试验在专用副本集的随机库写入三层 BSON ObjectID、显式 false 及用户文本 `$match`。调用真实 `Store.ByIDs` 后，返回三个十六进制字符串、原始文本与布尔值。递归检查没有找到原生值，同时能找出对照组藏在 `map → []any → map` 的 ObjectID。原生持久化投影用例耗时 0.387 秒。

| 退出批次 | 当前具名位置 | 强制收缩范围 |
| --- | ---: | --- |
| 5 | 17 | maintenance 公共存储形状、历史键身份入口与三组待迁原生能力 |
| 6 | 457 | 指定符号上的原生类型和使用、操作符与 HTTP 原生需求 |

474 行共 1,099 项具体符号、类型、键或操作符。记录键由源文件、所有者、声明及规则构成。已消失或更名的细项留在表中会失败，在原位置增加其他细项也会失败。供应商业务词、SQL 语句与图红线无法加入延期表。批 5、6 各在相应出口清零。[存储迁移](../storage-migration.md) · [实施顺序](../rollout.md)

## 复验

在仓库根运行以下命令。第二个命令要求 `DOKIDOKI_TEST_MONGODB_URI` 指向可写测试副本集。六选集与端口共五个守卫通过，用时 7.420 秒。原始过程记录位于本机 `backend/.cache/architecture-evidence/community-evolution/04/` 的 `guard-graph-before.txt`、`guard-final.txt`、`guard-projection.txt`。

```powershell
.\backend\tools\go.ps1 -C tests/arch test -count=1 -v -run '^(TestQuadrantRequirementsAndContributions|TestQuadrantGraphExamples|TestNeutralPortExamples|TestNeutralPortsAndProviderNames|TestVendorCapabilitiesAndHTTPNativeNeeds)$' .
.\backend\tools\go.ps1 test -count=1 -v -run '^TestRepositoryReturnsNeutralTagProjection$' ./extensions/domains/video/tags/internal/persistence
```
