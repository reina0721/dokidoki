# 批次 02　日志与请求关联

**阶段实测。** 此页记录开发期实测和本批独立回切点。最终候选的完整结果见[集中验收](16-final.md)。[实施计划](../implementation.md) · [共同门禁](../gates.md)

| 边界 | 实际接线与已取得的证据 |
|---|---|
| 配置、启动和运行退出 | `cmd/server` 通过发行的诊断入口写 stderr。配置失败只公开经声明核对的 owner 和字段名，其他失败只公开 profile 和阶段。安全回切版和关联版分别用隔离环境从真实 exe 启动，两次均返回退出码 1、stdout 为空、stderr 只有一条 JSON，未写入假凭据。[命令](../../../../backend/cmd/server/main.go) · [发行](../../../../backend/extensions/catalog/serverfull/run.go) · [专项用例](../../../../backend/extensions/catalog/serverfull/run_test.go) |
| 写出与调级 | `telemetry.logger@1` 继续提供本实例的 `*slog.Logger`。最终 handler 才决定可输出的事件、字段和值，任意错误、动态消息和自定义 LogValuer 不求值。路由绑定阶段复制合法 owner/operation，Init 封存。同步借用 stdout，端口不持有后台日志队列，操作系统仍可能阻塞写入。实例级调级已具备，受审计的运维入口归 09。[字段策略](../../../../backend/extensions/system/telemetry/internal/logging/fields.go) · [并发、脱敏和冻结测试](../../../../backend/extensions/system/telemetry/internal/logging/handler_test.go) |
| HTTP 和进程诊断 | 入口在服务端生成 32 位十六进制关联，分派保留 owner、静态 operation 和 trace link。完成记录和 panic 故障分别归 access/recover；net/http 的错误输出只留固定摘要。GET、HEAD、CORS 短路、未命中、超时及 panic 核对原有响应和事件计数。监听端点仅输出数值地址，供现有进程内订阅方读取。[HTTP 跨层试验](../../../../backend/tests/compat/testdata/httpobservation/tests/observationwire/http_observation_test.go) · [两种发行的生成与复跑](../../../../backend/tests/compat/http_observation_test.go) · [监听器](../../../../backend/extensions/system/http/internal/listener/server.go) |
| 事务补偿、host 和 bus | 真实客户端断开后，视频审批保持待审，ES 原 PUT 一次、补偿 POST 一次。访问完成和修复失败各一条，操作身份和关联 ID 一致，Cookie、供应商错误哨兵均未出现。host 的 Go/Once 任务拥有独立关联，bus 保留发布者因果字段。[断线试验](../../../../backend/tests/compat/video_reconciliation_test.go) · [任务测试](../../../../backend/kernel/host/supervisor_test.go) |

本地开发证据位于 `backend/.cache/architecture-evidence/foundation-review/02/`。其中 `safe-output/overlay.json` 取审计提交的路由分派、方法协商、HTTP 注册、access/recover 和 host 任务实现，保留新的底层安全 handler、监听器诊断和受限启动出口。用该组合独立编译了 Windows 回切二进制，并在专用副本集通过 `cmd/server.TestRunServesProbesAndStopsOnCancel`。两份 `entry.json` 分别保存各二进制 SHA-256 和实际退出结果。此回切仅替换程序，配置和 Mongo 文档无需转换；Linux 发行、回切和全量门禁随各阶段完成后一并验证。
