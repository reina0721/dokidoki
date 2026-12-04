# 批次 2　生产具名接线

首迁以读者提交 `ee98b00bedcd0b90b11739fadc397d26c7f6bf00` 为起点。每次只替换一个叶及其直接调用夹具，随后分别运行六个 profile 的 generate/check，在专用副本集运行该叶全包测试、六个 catalog 的测试和完整发行的指定 HTTP 用例。每叶原始输出位于 `backend/.cache/architecture-evidence/community-evolution/02/<叶 ID>.txt`。后续文件体积单独对比。[实施顺序](../rollout.md) · [冻结金样](00-route-branches.md)

| 已签收叶 | 变更、真实消费者和清退 |
|---|---|
| domains.greeting | 四条问候路由直接提交到 `RegisterHTTP(out)` 的具名槽。逐字节并发前基线、显式 HEAD 和选集启动通过。[清单](../../../../backend/extensions/domains/site/greeting/extension.json) |
| system.primitives | 时间和等待共用同一时钟，字符串和字节随机源独立发布。两组 provides 均按与此前返回位置相反的顺序声明。旧位置注册函数的两个直接测试已迁移，重跑时钟取消、双实例随机源及完整站点注册后持久身份与 Cookie 核对。[绑定实现](../../../../backend/extensions/system/primitives/extension.go) · [使用方测试](../../../../backend/extensions/catalog/serverfull/catalog_test.go) |
| domains.feed | 分组和关注作者由独立能力键分别赋给 Groups 和 Following，八个依赖和路由槽都归入具名 Inputs。清单首两项是分组和关注。删除旧 Ports 聚合和双形参入口，同步更新测试。完整站点的真实分组、关注内容、缺作者计数和 111 条路由的原始实体均通过。[清单](../../../../backend/extensions/domains/community/feed/extension.json) · [真实作者与分页](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feed/internal/acceptance/content_test.go) |
