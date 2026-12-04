# 批九独立产品的资产签发接线

冻结提交 `77af2fc8892fa70efe147dad704227c91d067a5f` 的分组 HTTP 从 `assets.group-cover@1` 取得签发器。社交替代选集物理移出六个域的原生仓储目录以及整个系统 Mongo 叶，使用独立提供端的同一 `ports.Images.GroupCover`。该场景在前次候选 `9299d19b` 实际使用 Linux amd64 和 `dokidoki_independent_store` 标签执行 `generate` 与严格 `check`，两者均成功。最终冻结已核对其全部输入。[替代存储实验](../../../../backend/tests/arch/social_repository_replacement_test.go) · [测试提供端](../../../../backend/tests/arch/testdata/social-repositories/extensions/platform/socialfixture/extension.json)

旧候选 `19177671` 的夹具仍提供 `images.group-cover@1`。复现时 `generate` 返回 0，写入带诊断的选集，`check` 返回 1，具体指出 `domains.feedgroups.http` 缺 `assets.group-cover@1`。在该旧候选内只替换这一处提供键，生成和检查均返回 0。最终批九相较 `19177671` 还继承了两项修复。架构守卫识别经类型证明的只读集合投影，跨域列表预算改由真实站点夹具访问收藏、历史路由。这两项从 `1c0a3455` 到 `9299d19b` 共涉及四个测试文件。[集合归属证明](../../../../backend/tests/arch/projection_ownership_test.go) · [列表预算读者](../../../../backend/tests/compat/list_budget_routes_test.go)

继承批八 `d67e9336` 后，观看崩溃测试用父测试名启动真实子进程，普通模式执行确认负载，命令分析器继续按环境启用。批九媒体容量同样由父测试名启动子进程。两组修正共涉及四个测试文件。媒体修正前后都实测了 107374182 和 1073741824 字节，控制面入体均为 0，修正后测试列表只含一个有负载的入口。原始容量日志在 `09/media-parent-trial/{before,after}.log`。[观看恢复](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/internal/store/confirmed_watch_test.go) · [媒体父入口](../../../../backend/tests/compat/asset_transfer_capacity_test.go)

| 场景数 | 在 9299d19b 实跑且已核对最终输入的独立选集 |
|---:|---|
| 4 | 正式 HTTP 客户端、独立可观测客户端分别接协议探针及完整站点。[传输替换](../../../../backend/tests/arch/p2_outbound_test.go) |
| 2 | 移出三个原厂适配器，以独立图片及视频服务接管站点和索引工作进程。[厂商移除](../../../../backend/tests/arch/media_replacement_test.go) |
| 3 | 独立投递端、移出模板呈现器、移出验证码域后运行的公告选集。[表达消费者](../../../../backend/tests/arch/expression_removal_test.go) |
| 3 | 有收藏和无收藏的两个产品，以及移出整个资产叶后仅服务问候路由的产品。[收藏移除](../../../../backend/tests/arch/favorites_removal_test.go) · [逐域冷构建](../../../../backend/tests/arch/domain_copy_removal_test.go) |

上述试验在 Windows 主机运行已编译的 `extcatalog`，逐项指定 Linux amd64 目标。替代图像提供方的 `images.planned@1` 已服务资产账本，当批出站协议探针仍使用原厂头像签发键。因此批九可以同时验证这两条路径，三个旧图片键按计划在批十随最后一位测试消费者退役。本次直接从最终 Git 树对六个内置发行运行 `describe`，425 条已接通的输入逐条匹配既有消费表。109 个提供端点中有 3 个没有内置读者，即上述三个旧图像键。原生进程及冷编译的终态以该版本的完整门禁记录为准。[图像接线](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/extension.go) · [验收规程](../gates.md)

原始 13 项选集试验位于 `backend/.cache/architecture-evidence/community-evolution/06/linux-gates/removal-inventory/final-53165cf7/`。相邻的 `final-17fc6a3b/identity-audit.json` 记录了两个批次各 29 项 Git 对象对照。包括工具、契约、内核、六个选集、完整架构夹具树与宿主测试。整棵 `extensions` 因观看测试变更而换了树对象，排除 Go 测试后的全部 708 个文件在各自新旧候选间逐项同名同 blob。该目录还保留从两个最终提交重新取得的 12 份发行描述。
