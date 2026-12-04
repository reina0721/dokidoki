# 批次 0 · 具名接线前的独立消费基线

2026-12-03 在 Windows 工作树从仓库根运行下列两组测试，均以退出码 0 完成。此处签收 v1 风险复现和真实 feed 消费行为。v2 读者、具名生成和生产叶迁移分别在后续批次验收。[分批实施](../rollout.md) · [装配风险](../assembly.md) · [具名规格](../binding-design.md)

## 同型值在编译成功后实际到了哪里

独立 Go 模块声明两个同型提供值 A/B，普通或聚合输入均是同一窄 Reader 接口；两个贡献器共享同一个 Add 方法和合法 item ID。两个接收器各自记录工厂标签及实际提交内容。每种排列都调用当前工具 generate/check、编译并运行生成的 Catalog。消费者独立指定 first 必须收到 primary-A、second 必须收到 replica-B，错误时主动报告 `register unit system.collector: semantic wiring mismatch` 并退出非零。外围测试校验实际去向和具体失败原因。[可执行金样](../../../../backend/tools/extcatalog/wiring_test.go)

| 独立变更 | 实际 first/second 观测 | 消费者语义断言 |
|---|---|---|
| 聚合输入原序、普通输入原序 | first=primary-A，second=replica-B | 两例均通过 |
| 普通 requires 反序、聚合 requires 反序、Go 聚合字段反序、provides 反序 | first=primary-B，second=replica-A | 四例均拒绝 |
| contributes 反序 | first=replica-B，second=primary-A | 拒绝 |
| accepts 反序 | 注册参数先收到 second=replica-B，再收到 first=primary-A | 拒绝 |

六个错线变体的生成检查和 Go 编译均允许接线，消费语义断言逐一使子进程失败。未修改已签入生产清单或生成器。现有的注册接口类型错误、集合隔离与构建条件检查也通过。[原工具测试](../../../../backend/tools/extcatalog/main_test.go)

```powershell
.\backend\tools\go.ps1 test -count=1 -v ./tools/extcatalog -run 'TestV1SameTypeBindingOrder|TestPortableTypedBindingsAndCollectionLifetime|TestDiscoveryOrderStalenessAndBuildConditions'
```

## feed 聚合端口的真实消费金样

专用可写副本集上以 mongotest 随机库启动原 serverfull，实际 GET 使用同一登录主体、不同作者来源。用户 one 只关注 two，分组 group-only 只含 three。分别得到 following 分页的 KVID 2、1 和 3（Ntwo），分组只得到 KVID 6（Nthree）。已有缺资料分组仍计 4 条并只返回 3 个可渲染项；非组主请求保持失败。消费者预期来自独立写入的业务样本与固定断言。请求真正通过选集、账号判断、Cookie、关系和分组读取、视频/资料投影、数据库与 HTTP 编码。[feed 验收](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feed/internal/acceptance/content_test.go) · [完整发行启动夹具](../../../../backend/tests/compat/fixtures/server.go)

```powershell
.\backend\tools\go.ps1 test -count=1 -v ./extensions/domains/community/feed/...
```

运行前已指定专用副本集的 `DOKIDOKI_TEST_MONGODB_URI`。feed、acceptance、content、http、store 五个包的五项测试全部通过且无跳过。此证据限于上述定向测试，最终三模块、race、删叶和回切仍按[总门禁](../gates.md)执行。
