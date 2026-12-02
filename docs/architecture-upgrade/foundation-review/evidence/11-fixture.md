# 批次 11 前置门禁修复　HTTP 观测测试装配

`TestPositiveFixtureBoundaries` 的原始失败来自一份手写夹具同时装配七个所有者：`accounts`、`probes`、`stagingsecrets`、`sessionguard`、`webpolicy`、`system/http` 和 `system/telemetry`。它还被探针工作者的 panic 回归间接引用。批次 11 在复跑开发门禁前清退了这条测试装配路径。[边界规则与反例](../../../../backend/tests/arch/composition_test.go)

`TestGeneratedHTTPObservation` 在临时工作区复制当前产品源码和依赖锁定文件，将测试适配器放入各自所有者的目录。它用仓库的 `extcatalog` 为两个测试 profile 分别执行 `generate` 和 `check -reverse`，再编译并运行所有行为断言。`httpbasic` 验证 HTTP 分派、日志和故障恢复；`httpobserved` 另选账户、机密读取、会话守卫及真实 JSON 中间件。HTTP 贡献槽和探针路由 ID 取自临时副本中当前产品所有者的 manifest。每次构建独立注入 Logger、Observer、存储和探针替身，并从 HTTP 所有者取回可直接调用的 handler 与可启动的 listener unit。[可执行入口](../../../../backend/tests/compat/http_observation_test.go) · [基础 profile](../../../../backend/tests/compat/testdata/httpobservation/extensions/catalog/httpbasic/profile.json) · [含观察者的 profile](../../../../backend/tests/compat/testdata/httpobservation/extensions/catalog/httpobserved/profile.json) · [实例输入](../../../../backend/tests/compat/testdata/httpobservation/tests/observationfixture/fixture.go)

| 复验面 | 实际断言 |
| --- | --- |
| 路由、日志与真实监听 | 请求关联、HEAD、协商、CORS、404、超时和 panic；日志 schema 登记失败不发布监听器；已经提交的 202 保留原状态；安全日志仅记录已登记的操作且不泄露请求内容。 |
| HTTP 观察与 v1 JSON | 区分真实账户、守卫、机密和探针的业务结果、依赖错误及传输完成。验证编码失败、短写、真实 TCP 断连、可选 writer 接口、诊断去敏及单次计时。 |
| 探针工作者 | 已贡献的检查首次 panic，经真实恢复层返回 500；第二次请求返回 200 和原就绪正文。检查工作者继续服务且只产生一条脱敏故障记录。 |

原来的九组 HTTP 断言和一组探针工作者断言均已运行。两个夹具边界测试同时通过，包括检测伪造生成文件、间接拼装、跨私有包等的九组控制用例。此次修改只涉及测试及证据，两个生产 profile 和架构守卫沿用当前实现。[九组 HTTP 断言](../../../../backend/tests/compat/testdata/httpobservation/tests/observationwire/http_observation_test.go) · [探针断言](../../../../backend/tests/compat/testdata/httpobservation/tests/observationwire/probe_panic_test.go)

从仓库根运行下列命令；脱敏输出保存在本地 `backend/.cache/architecture-evidence/foundation-review/11/fixture-guard.txt`。这些用例使用进程内替身和回环 HTTP/TCP，不需要 MongoDB。

```powershell
.\backend\tools\go.ps1 test -count=1 -v -run '^(TestPositiveFixtureBoundaries|TestPositiveFixtureRejectsHiddenComposition|TestGeneratedHTTPObservation)$' ./tests/arch ./tests/compat
```
