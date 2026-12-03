# 批次 2　六发行具名绑定与生成体积

原版为 `7e75400`，只切换具名接线的候选为 `f3e7a09`，生成器瘦身候选为 `f3f0be9`。三者都使用原有六份 profile。运行机器为 Windows amd64、Go 1.27.4，实测原始输出位于 `backend/.cache/architecture-evidence/community-evolution/02/`。全部 41 份生产清单、117 个单元使用 v2，完整站点实际选择 94 个。[逐叶验证](02-binding.md) · [物理删叶与替换](02-domain-removal.md) · [原版样本](00-baseline.md)

## 同一选集的字节与闭包

字节数按 LF 归一。最后两列是仓库包装器执行一次 generate、一次 check 的实际墙钟毫秒，含进程启动；同机另有隔离实验。

| 发行 | 原版 B | 仅迁接线 B | 精简后 B | generate ms | check ms |
|---|---:|---:|---:|---:|---:|
| serverfull | 211170 | 215289 | 161742 | 5686 | 1712 |
| minimal | 644 | 644 | 644 | 1611 | 1384 |
| datamaintain | 24549 | 27325 | 27298 | 1721 | 1343 |
| maildeliveryops | 9170 | 9803 | 9330 | 1424 | 2038 |
| videoindexops | 7936 | 8629 | 8412 | 2042 | 2559 |
| videoindexworker | 17940 | 19115 | 16802 | 1477 | 1251 |

完整站点比原版减少 49,428 B，比同一版具名接线减少 53,547 B，低于 169,000 B 预算。三个小运维发行仍比原版大，主要保留了具名端点、配置及工厂的静态信息。候选全站文件 LF SHA-256 为 `ffb827246ca5608d369e86818a2b7a3db3ef6dad951d114eb4c770584d60ba10`。每份输出包含自身校验尾；六个完整摘要见原始 `catalogs-named-final.json`。[实际完整选集](../../../../backend/extensions/catalog/serverfull/catalog_gen.go)

独立程序分别导入原版和候选的六个真实 catalog，调用 `assemble.Resolve`，导出 profile、单元及所属叶、版本、全部 required/optional/fallback、槽及 item、配置、先后边、提供者选择和拓扑结果。仅消去新增 Go 绑定端点和注册符号名，按能力键排序比较角色。两份 JSON 同为 241,302 B，SHA-256 均为 `9e1a6ed2f7e4abe54a15c2be60f9f313369be4d564a3435522b1c9831c2dbed5`。新工具对原版六份 v1 文件分别执行 check，六次均通过。候选的 describe 命令得到 94 个选中单元、完整范围和具名去向。[运行期图解析](../../../../backend/extensions/assemble/plan.go) · [检查器与打印入口](../../../../backend/tools/extcatalog/main.go)

仅改问候叶注册名并保持实现相同时，原工具使 serverfull 增减各 4 行，另外五份发行各增减 2 行。候选只有 serverfull 增减各 4 行，其余五份的字节和 SHA 均相同。对已选别名的回归中，故意把指纹改成只记类型数量，check 错误地接受旧产物，测试按预期失败。恢复追踪的类型内容后通过。另一用例将选中提供者增加到两个，校验报告 ambiguous 并生成可在 I/O 前拒绝的诊断。反序枚举和重排具名清单能力仍得到相同文件。[指纹三向验证](../../../../backend/tools/extcatalog/fingerprint_test.go) · [实现](../../../../backend/tools/extcatalog/internal/emit/fingerprint.go)

## 编译、装配与运行成本

瘦身提交另行运行五项真实架构实验，外部归档 167.08 秒、外部身份与证明替代 40.51 秒、无业务域发行 14.84 秒、权限缺件在应用 I/O 前终止 65.21 秒、时钟与随机源替代 17.34 秒，五项均通过。源码候选的三个目标归档、旧版与候选的四次同库切换见[发行与回切](02-release.md)。

六个发行从各自独立的空 Go 编译缓存构建，原版 59.08 秒、候选 39.36 秒，均退出 0。固定 100 次调用、采样五轮所得中位数如下。耗时会受同机工作影响，两种完整组装的时间变化方向不同。候选的每次分配量及分配次数均有增加。

| 基准 | 原版 ns/op → 候选 | 原版 B/op → 候选 | 原版 allocs/op → 候选 |
|---|---:|---:|---:|
| FullComposition/serverfull | 3337431 → 4950637 | 1520413 → 1588111 | 12143 → 12231 |
| FullComposition/static-preflight | 1566234 → 1056511 | 395297 → 447108 | 3459 → 3557 |
| ProductComposition | 4858700 → 3053226 | 1446635 → 1510696 | 11746 → 11839 |

生成的读取助手只在注册期使用，首次读取错误直接传回，后续能力读取和构造器均受该错误短路。可编辑的 Catalog 继续在 Build 验证传入的角色与声明。紧凑范围由同一严格读者展开，测试夹具修改生产清单时也复用该读者。旧参数位置推断独立放在 v1 签名校验与调用生成文件内。生产守卫逐叶要求 v2，扫描实际生成包并拒绝位置变量与多形参注册。手改同型映射的失败由真实 A/B 值及槽内容断言捕获。[注册生成](../../../../backend/tools/extcatalog/internal/emit/named.go) · [生产守卫](../../../../backend/tests/arch/named_production_test.go) · [混合版本消费](../../../../backend/tools/extcatalog/named_wiring_test.go)

同一候选的 assemble、extcatalog 各测试包与完整 compat 合计 370 个测试或子测试通过，完整 compat 用时 93.212 秒，工具主包 89.711 秒。新提取的磁盘清单读者另用不合法重复字段、空目标和错误目标类型验证，测试通过；严格 SPI 包也通过。程序只在具名能力实际接通后变更生成策略，回切可以使用 `f3e7a09` 的配套源与六个选集。[注册时拒绝错误角色](../../../../backend/extensions/assemble/plan_test.go) · [磁盘清单解析](../../../../backend/tools/extcatalog/manifestfile/read_test.go) · [完整站点逐字节契约](../../../../backend/tests/compat/route_wire_test.go)
