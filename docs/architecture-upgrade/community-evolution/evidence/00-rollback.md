# 批次 0 · 保留的旧站点实物可启动、就绪与排空

2026-12-03 在 Windows amd64 上，直接运行已保存的 `backend/dist/community-evolution/00/dokidoki-windows-amd64.exe`。先逐字节计算 SHA-256，比对同目录的 `release-windows-amd64.json` 中 serverfull 条目。该清单的 Source.Revision 为 `142908c623abd573bf72ae14a5c212aea559058c`，Source.Dirty 为 true。实际程序摘要为 `6a8ebcd584077dbbe861c45bf90efa53936c9a8a2c8e503ffe2749523fe0141f`。发布清单与测试记录用于识别这一份实物。[本地实物格式](../../../../backend/tools/localrelease/README.md) · [批次计划](../rollout.md)

用独立空工作目录、显式 loopback 地址、proxy HTTP 模式和专用可写副本集启动旧进程。此次地址为 `127.0.0.1:50540`、PID 为 19312；测试随机库 `ce00_smoke_yldfzqdguakkce5mgp3aqwbvs3` 在开始前查证不存在。启动后可见 24 个集合。

| 实际请求 | 状态 | 响应头 | 原始正文 |
|---|---:|---|---|
| GET / | 200 | Content-Type 为 `text/plain; charset=utf-8` | `Hello World`，无结尾换行 |
| GET /readyz | 200 | Content-Type 为 `application/json`，Cache-Control 为 `no-store` | `{"status":"ready"}`，无结尾换行 |

测试控制器只向该进程的独立 Windows 控制台发送 CTRL_C_EVENT，旧站点通过信号入口执行宿主停机。以 30 秒为测试等待上限，本次从发送信号到进程退出的实测耗时为 8 ms，退出码为 0，未触发强杀。随后复查端口拒绝新连接，删除本轮唯一随机库并复查库名已不存在。机器可读结果保存在本机缓存 `backend/.cache/architecture-evidence/community-evolution/00-rollback.json`。[信号入口](../../../../backend/cmd/server/main.go) · [宿主停机路径](../../../../backend/extensions/catalog/serverfull/run.go)

这是旧实物本身的启动、读探针与有界排空基线。后续写入新状态的批次还须用这份实物读回相应状态、核对外部副作用与账本，并验证候选版重新上线。[回切验收](../gates.md)
