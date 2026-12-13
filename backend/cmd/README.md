# 可交付命令入口（`cmd/`）

[← 后端总入口](../README.md) · [进程运维与发布手册](../docs/guides/operations-and-release.md) · [模块与发行架构](../docs/architecture/overview.md)

`backend/cmd/` 下的每个子目录对应一个独立构建、独立部署的可执行程序。每个 `main.go` 仅负责绑定唯一的目标发行选集（`extensions/catalog/<profile>`）、监听进程终止信号（`SIGINT` / `SIGTERM`）并将退出状态码交还操作系统，不包含任何业务逻辑或直接资源初始化。

## 现有命令与发行选集映射

| 命令目录 | 二进制前缀 | 绑定发行选集 | 入口与装配运行实现 |
|---|---|---|---|
| [`cmd/server/`](server/main.go) | `dokidoki` | [`serverfull`](../extensions/catalog/serverfull/profile.json) | 在线 HTTP API 服务入口（零配置 SQLite 起步，同时内置 SQLite / PostgreSQL / MongoDB 三路可插拔驱动） · [运行与排空](../extensions/catalog/serverfull/run.go) |
| [`cmd/server-lite/`](server-lite/main.go) | `server-lite` | [`serverlite`](../extensions/catalog/serverlite/profile.json) | 零 MongoDB 依赖在线 HTTP API 服务入口（装配全部 64 个业务域与 SQLite + PostgreSQL 驱动，二进制不含 `mongo-driver`） · [运行与排空](../extensions/catalog/serverlite/run.go) |
| [`cmd/realtime-gateway/`](realtime-gateway/main.go) | `realtime-gateway` | [`realtimegateway`](../extensions/catalog/realtimegateway/profile.json) | 独立实时长连接网关（WebSocket / SSE、分片房间中心、反向 `Quiesce` 优雅排空与跨节点 Pub/Sub 背板） · [运行实现](../extensions/catalog/realtimegateway/run.go) |
| [`cmd/async-worker/`](async-worker/main.go) | `async-worker` | [`asyncworker`](../extensions/catalog/asyncworker/profile.json) | 独立异步重任务守护进程（两轮零误判孤儿媒体回收、榜单衰减、邮件摘要、热搜防刷、报表导出、年度报告、反刷清洗与 BI 留存聚合） · [运行实现](../extensions/catalog/asyncworker/run.go) |
| [`cmd/media-worker/`](media-worker/main.go) | `media-worker` | [`mediaworker`](../extensions/catalog/mediaworker/profile.json) | 重型媒体后台守护进程（FFmpeg 自适应转码、雪碧图/衍生图与 ASR 字幕转写） · [运行实现](../extensions/catalog/mediaworker/run.go) |
| [`cmd/data-maintenance/`](data-maintenance/main.go) | `data-maintenance` | [`datamaintain`](../extensions/catalog/datamaintain/profile.json) | 离线索引诊断、受控序列修复与数据保留/资产盘点单次任务 · [运行实现](../extensions/catalog/datamaintain/run.go) |
| [`cmd/video-index-worker/`](video-index-worker/main.go) | `video-index-worker` | [`videoindexworker`](../extensions/catalog/videoindexworker/profile.json) | 后台视频搜索索引持久意图对账与恢复守护进程 · [运行实现](../extensions/catalog/videoindexworker/run.go) |
| [`cmd/video-index-ops/`](video-index-ops/main.go) | `video-index-ops` | [`videoindexops`](../extensions/catalog/videoindexops/profile.json) | 视频索引积压状态读取、库存登记与人工重放单次命令 · [运行实现](../extensions/catalog/videoindexops/run.go) |
| [`cmd/mail-delivery-ops/`](mail-delivery-ops/main.go) | `mail-delivery-ops` | [`maildeliveryops`](../extensions/catalog/maildeliveryops/profile.json) | 验证邮件未决投递收据分页核查与人工版本确认单次命令 · [运行实现](../extensions/catalog/maildeliveryops/run.go) |
| [`cmd/account-ops/`](account-ops/main.go) | `account-ops` | [`accountops`](../extensions/catalog/accountops/profile.json) | 账号超管水位离线核查与误纪念化/封禁锁死应急恢复单次命令 · [运行实现](../extensions/catalog/accountops/run.go) |
| [`cmd/system-updater/`](system-updater/main.go) | `system-updater` | [`systemupdater`](../extensions/catalog/systemupdater/profile.json) | 宿主机不可变版本代际切换与 `/readyz` 就绪门禁自动回退守护进程 · [运行实现](../extensions/catalog/systemupdater/run.go) |

> 各进程的运行环境变量、最小权限角色、在线灰度模式及故障恢复规程，统一见[运行维护与发布](../docs/guides/operations-and-release.md)。

## 新增可执行进程

1. **定义发行选集**：在 `extensions/catalog/<profile>/` 下创建 `profile.json`，显式列出该进程所需的最小单元 ID 集合（若仅需微内核调度与资源监督而无需扩展树，可直接构造 `host.Plan`，参考[独立内核样例](../tests/archcold/testdata/kernel-only/main.go)；外部模块接入参考[具名扩展归档模板](../tests/archcold/testdata/archive-bindings/README.md)）。
2. **编写薄命令入口**：在 `cmd/<command-name>/main.go` 中仅导入对应的 `extensions/catalog/<profile>` 包，将信号上下文传入宿主运行入口（构建工具 `localrelease` 会静态扫描 `cmd/*` 的直接 `import` 验证每个命令绑定唯一 profile）。
3. **生成并校验静态绑定**（在 `backend/` 下执行）：
   ```sh
   ./tools/go run ./tools/extcatalog generate -profile <profile>
   ./tools/go run ./tools/extcatalog check -profile <profile>
   ./tools/go build -o .cache/<command-name> ./cmd/<command-name>
   ```
