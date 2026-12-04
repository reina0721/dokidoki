# 批 7 · 完整发行与上游替换

[专题索引](../00-index.md) · [运行测试入口](../../../../backend/tools/testgate/README.md) · [发行 staging](../../../../backend/tools/edition/README.md)

Mongo 和文件型 SQLite 分别用同一组 cmd 构建五个进程，空选集独立编译。两个 serverfull 在组装期与冻结的 111 条路由逐项比对。两套维护选集的巡检、修复和保留报告贡献也逐项比对。五份正式 SQLite 选集、五种可单独应用的供应商替换均已入库；搜索替换同时应用于 server 和 worker。SQLite 五个实际制品通过结构化 go list 驱动、宿主和适配包依赖检查，编译元数据均为 CGO_ENABLED=0。

- 真实进程按同一场景运行身份、邮件、审核与恢复、媒体上传及引用、社区、个人库、维护与审计。两端的四处 SIGKILL、worker 接管、两个并行维护者均有实际运行记录。[六链入口](../../../../backend/tests/editions/full_release_test.go)
- 图片和视频替代上游持久保存照片和续传内容。回执绑定 owner、用途、字节数、版本及播放地址；重复验收和业务回滚不会消耗可重试的凭据。视频分段已由 ffmpeg 实际解码。搜索替代对端使用独立的 FTS5 服务，覆盖等分排名、标点、部分可见、回执、失联后补偿。独立 HTTPS 密钥和邮件对端覆盖多个别名、拒绝、未知结果与重启后的 ops 查询。[媒体](../../../../backend/tests/editions/media_gateway_test.go) · [搜索](../../../../backend/tests/editions/search_protocol_test.go) · [密钥和邮件](../../../../backend/tests/editions/protocol_test.go)
- 已部署配置的错误 owner、字段及无值泄漏由实际命令验证，Mongo 与原生上游保留 v1 序列。新能力使用单独 v2 指标族，旧名绑定在真实选中提供者上。SQL 报告复合索引时使用合法的固定标识，按顺序实际检查索引列。[错误输出](../../../../backend/tests/compat/storage_config_wire_test.go) · [观测兼容](../../../../backend/extensions/system/observability/internal/metrics/compatibility.go)
- 回滚使用本批之前的完整制品和对应旧键。未过期签名、逻辑密钥映射、索引代际、未决邮件和审计目标继续由各自原提供者处理，直到可以确认已排空。历史部署键的双读期限按已批准窗口执行。

## L2 实测

按包和完整测试名称去重。首次运行发现 SQLITE 巡检复合列名无法通过报表校验、旧 tracing 夹具绕过来源选择器，以及旧监控断言误匹配新增 v2 序列，修复后只复验受影响项。六份选集均通过 extcatalog check -reverse，搜索替换完整关系发行也通过本机编译。

| 范围 | 顶层通过 | 子测试通过 |
|---|---:|---:|
| 提供者、宿主、编译和验证工具 | 169 | 129 |
| 定向架构 | 9 | 6 |
| 六份生产选集 | 16 | 8 |
| 站点、指标与 CLI 配置 | 7 | 11 |
| 完整双发行及独立上游 | 5 | 24 |

| 发行 | 进程 | 依赖包数 | 本机 SHA-256 |
|---|---|---:|---|
| mongo | data-maintenance | 435 | `777dd1f056d80e01116fb1b6c1b4af8dd1f94761752071a3f1bd93819eaf677b` |
| mongo | mail-delivery-ops | 355 | `7da8e720e37e33b07888fa1b5a17bda38817137fdc2708809aea392597b7f1e3` |
| mongo | server | 764 | `40853cca5609a00817a7b11d55678e1e526fdbf77d7b8dba5f2bde667ae8b43d` |
| mongo | video-index-ops | 335 | `742a557e24a2ecc5792e8f8c04b173446a8f8de5b4db97e7380cf09f63b8511f` |
| mongo | video-index-worker | 362 | `51b26a265ee8034e05d85bcaa78ce872f477e006b86756d862a5de3819e3601a` |
| sqlite | data-maintenance | 363 | `840d6bdd173f5d877252a7c09e6f527bfda6e792f06b660e1dda6720748e9e52` |
| sqlite | mail-delivery-ops | 284 | `ff3ddde3a4cdcae37d2b7b09ba3078f815bd53fe72c6b30ce8823c75150c5178` |
| sqlite | server | 692 | `220a75117aafb6bd563009bac7ec65f052f74e9ec7303c348d00c990591bf9d5` |
| sqlite | video-index-ops | 271 | `78f45d185effa56781ee990e535c260202ca772fe3aeeb3c819a3120a6930122` |
| sqlite | video-index-worker | 298 | `81e50a42443236f630706a9e9684f85bef965d0785cb8ff7dedead7a2500ddc5` |
