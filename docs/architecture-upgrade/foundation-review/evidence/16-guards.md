# 批次 16 · 文档和架构守卫

## 常驻入口

从仓库根用 `node --test backend/tools/doccheck/check.test.mjs` 跑正反夹具，再用 `node backend/tools/doccheck/check.mjs` 跑全树。Make 的 `doccheck`、PowerShell 的 `--task doccheck` 和 CI 使用同一实现。Node 从锁文件在 `backend/.cache/` 安装 Markdown 解析器和标题 slug 生成器。它解析链接、图片、相对路径和标题，校验路径大小写、仓内边界、Markdown 片段与源码行号，外部网址只统计。报告逐文档记录计数并对路径和正文计算 SHA-256。[检查器](../../../../backend/tools/doccheck/check.mjs) · [隔离夹具](../../../../backend/tools/doccheck/check.test.mjs) · [任务入口](../../../../backend/Taskfile.yml)

开发机上的三个参考树只读。每个被链接的文件先在固定 Git 提交中解析对象，再核对本地路径和片段。无参考树的 CI 读取已核过的对象与锚点清单。新增参考链接需在三棵固定树齐全的开发机运行 `node backend/tools/doccheck/check.mjs --record-reference-paths`，检查清单差异后再运行普通校验。独立 Git 夹具实际验证了重复的中文标题、固定参考文件、错误锚、大小写、非目录父项、越界和未登记参考文件。[参考对象清单](../../../../backend/tools/doccheck/references.json)

## 架构门禁所保护的行为

| 守卫 | 运行时或构建时观察 |
|---|---|
| 物理移除与外部消费 | 邮件核查发行在删除整个视频域、HTTP、SMTP、ES 和数据库维护叶后重新生成、构建，受限查询仍可用。已有收藏夹、语言资源、观测及 HTTP 删叶矩阵继续验证其余真实消费者。[邮件发行实验](../../../../backend/tests/arch/recovery_release_test.go) · [收藏夹两向实验](../../../../backend/tests/arch/favorites_removal_test.go) · [SDK 外部消费](../../../../backend/tests/arch/archive_consumer_test.go) |
| 错配发行与脱敏 | 原全量 profile 缺失收藏夹时，严格生成检查与真实站点程序均拒绝运行。早期总测发现后者漏了静态所有者。现在从编译选集与声明差集提取 `missing_units`，不格式化扩展返回的错误。回归测覆盖被选且存在、被选但缺失、含非法字符的 ID、原始诊断不外露，以及诊断切片不能改写。RBAC 缺失与版本不兼容的精确消费方、能力键和候选由严格目录检查与直接装配分别核对。真实程序拒绝启动并只写一条受限 JSON，资源调用计数为零。[RBAC 启动前守卫](../../../../backend/tests/arch/permission_provider_test.go)。[装配诊断](../../../../backend/extensions/assemble/start.go) · [回归](../../../../backend/extensions/assemble/diagnostics_test.go) |
| 外部 HTTP 贡献 | 独立发行反转清单及选中单元顺序，实际 HTTP 处理函数验证 owner、操作、128 位关联 ID、父截止时间与数据库事务中同一关联值。修正了夹具把新增关联字段预设为空的旧假设。[贡献者](../../../../backend/tests/compat/testdata/composition/contextfixture/extension.go) · [整站特征](../../../../backend/tests/compat/reverse_http_test.go) |
| 依赖方向与生命周期 | Go 导入、生产调用、类型与 AST 正反例能定位越界所有者和符号。替代出站实验核对共享连接池与索引发现两个真实资源各释放一次，无 HTTP 的 Mongo 发行复核池与探针可拆分。[导入边界](../../../../backend/tests/arch/imports_test.go) · [运行调用与负例](../../../../backend/tests/arch/thin_entry_test.go) · [Mongo 独立发行](04-readiness.md) |
| 空包与终态 | Go 对没有用例的包也会发出 skip。四个命令现在各自在干净子进程触发本 owner 的字段校验，验单条脱敏诊断及退出码。时钟、取消、熵失败、依赖通道与表达资源分别验证其实际行为。全量检查继续按真实测试和包的终态判定。产品包的整包运行预算为 30 分钟，覆盖顺序执行的多个独立冷构建。[命令夹具](../../../../backend/tests/support/testcheckout/command.go) · [终态门禁](../../../../backend/tools/testgate/main.go) |

架构蓝图、交付指南、发行入口和专题索引已改用五个命令、六个 profile 的实际边界。审计快照与早期批次保留当时数字和失败证据。新增根文档链接通过同一检查器。可通过每个 profile 的 `selected`、叶声明与冻结路由表复核入口，现有全量选集有 40 个叶、94 个单元和 111 条显式路由，路由集合摘要仍为 `66883e9669f27c55378770d746fc27f552d66074ba2f97284e65cee1b00de293`。[漂移台账](../drift-ledger.md) · [全景预览](../panorama.md) · [发行目录](../../../../backend/extensions/catalog) · [路由冻结表](../../../../backend/tests/compat/route_inventory_test.go)
