---
name: dokidoki-perf-and-postmortem
description: Use when profiling or optimizing Go latency, throughput, allocations, or datastore query costs in dokidoki, or when writing a postmortem and permanent guard after a subtle systemic bug escapes existing tests.
---

# DokiDoki 证据驱动性能优化与逃逸缺陷复盘工作流

防止凭直觉“盲目加缓存”引入生命周期隐患，并将每一次深水区故障转化为永久自动化门禁。测量卡字段见 [measurement-card.md](references/measurement-card.md)，复盘骨架见 [plan-and-adr-skeletons.md](../dokidoki-contract-and-adr/templates/plan-and-adr-skeletons.md)。

## 1. 性能优化：未立「测量卡」不动生产代码

面对任何性能优化诉求，严格按以下四步推进：

1. **建立可复现基线与测量卡**：
   - 先填写 7 要素测量卡（目标操作终点、固定种子合成负载、真实装配入口、冷热计时边界、`b.ReportAllocs()` 稳态留存与瞬时分配、判定阈值、功能不变性用例）；
   - **严禁将真实用户数据、线上凭据或本机私有路径拷入基准测试夹具**；
   - 在改动任何生产代码前先跑未优化基线，保存命令、硬件环境、`ns/op`、`B/op` 与 `allocs/op`。
2. **单因变量假设与改造**：
   - 每次只改变一个因果因子（如消除热路径重复反射/JSON 编解码、收窄 datastore 投影字段、用有界对象复用替代逐请求切片扩容）；
   - 若引入缓存或 `singleflight`，必须同时具备**显式失效条件、容量硬上限、调用方独立 `ctx` 取消隔离与宿主停机释放归属**。
3. **端到端验证与一票否决权**：
   - 同时重跑局部 `go test -bench` 与端到端接口/装配路径，并补跑 `-race` 及完整功能单测；
   - 若端到端收益消失、稳态内存上涨、破坏了 `ctx` 取消/事务隔离/排空确定性，或代码复杂度远超微弱收益，**直接否决回退**。

## 2. 系统性逃逸缺陷：经「反过度约束三检」沉淀为精准防线

当某个 bug 满足 **隐蔽性强、现有多层测试与守卫均未拦住、下次重踩排查代价高** 时，不止步于局部修补，但同样**严禁不加甄别地把每次偶发故障焊死成限制未来演进的“伤疤守卫”**：

1. **追问防线盲区**：为什么单测、契约测试与 `tests/arch` 全部放行了它？（例如：单测用了手写假构造绕过了真实 `extcatalog` 装配；或测试忽略了超时信号与退出码正交关系）。
2. **执行新守卫「反过度约束三检（Anti-Overconstraint Gate）」**：
   - ① 该问题是否触及**跨模块/跨层真不变量**？（若仅属模块内部局部逻辑疏漏，只补行为回归单测，禁止塞进全局 `tests/arch`）；
   - ② 守卫断言的是**公开契约与依赖边界**，还是在锁死内部私有文件名、特定函数名或粗糙文本正则？（严禁锁死深模块内部自由重构空间）；
   - ③ 是否同时通过了**红灯负向对照**（违规必拦）与**正向自由度对照**（合法语法扩展、无障碍适配与内部替换不被误伤）？
3. **归档极简复盘**：确属系统性机制盲区时，在 `backend/docs/changelog/postmortem/NNNN-<topic>.md` 写入 30 秒可读的执行摘要、根因与逃逸路径及精准守卫链接，运行 `make doccheck` 验收。
