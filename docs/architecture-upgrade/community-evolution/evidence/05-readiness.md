# 批次 5 的可替换写库就绪检查

从已签收的 `a5c97e2` 起，serverfull 选择 `domains.probes.require-writer`，由该单元索取 `storage.write-readiness@1` 并贡献 `storage.write` 探针。所选 Mongo 提供者只绑定检查函数。第一次实际检查才读取当前主库句柄，连接的取得和关闭仍归池的 host 单元。独立探针提供者只需接受请求 context 并返回错误。站点域已清退 `mongo.primary-probe`、旧清单单元及旧探针名；原生 Go 嵌入入口保留其调用者观察到的历史探针 ID。[写库接收方](../../../../backend/extensions/domains/site/probes/extension.go) · [原生提供方](../../../../backend/extensions/system/mongo/extension.go)

实际发布选集缺少写库提供者时，在读取第一次配置、初始化池或打开监听前返回缺能力的具体所有者。真实副本集测试核对启动前失败、启动后可写、宿主关闭后失败。另一项试验先对完整命令确认 Mongo 叶及驱动确实参与编译，再在隔离检出中物理移走整个 `system/mongo`。缺项选集无法启动；改选独立写库检查后重生成、check、从空 Go 缓存编译。依赖清单与可执行文件两者均无原生叶或驱动。新命令中的真实 HTTP 顺序为 GET /healthz 返回 200、第一次 /readyz 返回 200、第二次 /readyz 返回 503，正文逐字节检查。提供者只允许第一次被查时成功，提前在注册或 liveness 时调用会使断言失败。[替换试验](../../../../backend/tests/arch/storage_readiness_replacement_test.go)

生产候选六发行 generate/check 共 12 项通过。完整选集、探针与原生 Mongo 包测试通过；源端口、六选集图、完整发行缺写方及物理删叶试验合计 34.544 秒，物理试验占 22.82 秒。两个已退役存储位置同时从限期表删除，余 472 个具名位置，未备案问题为 0。原始输出位于 `backend/.cache/architecture-evidence/community-evolution/05/prod-readiness-{six,consumers,gates}.txt`。隔离预演的第一版测试提供者将入口误命名为 writer.go，发现器在生成阶段报缺 extension.go；修正后从空缓存复验通过。
