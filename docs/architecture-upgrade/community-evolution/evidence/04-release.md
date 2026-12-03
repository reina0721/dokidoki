# 批次 4 的站点、运维与索引实物回切

冻结生产提交 `29f75dd9ba9700dd3e24ff9b066e7609635a8ac5`。在干净的独立检出中依次重生成和检查六个发行，编译全部 catalog 包后，Git 工作树干净。用 localrelease 构建本机 Windows amd64 的五个命令，分别核对文件长度、SHA-256、所属 profile 和绑定文件的 SHA-256。六组选集、实物及收据保存在 `backend/dist/community-evolution/04/`。[发布入口](../../../../backend/tools/localrelease/README.md) · [批次 3 对照实物](03-release.md)

| 命令 | 字节 | SHA-256 |
|---|---:|---|
| server | 31,898,112 | `b3cf84955239812e1733f86a4a8ba2a540e35e41f02dba9b560f403b62d57437` |
| data-maintenance | 12,858,880 | `574ea3e44990b5862e779827ad76e7a7a35a4422c0646c60007e74c6fb2211a3` |
| mail-delivery-ops | 12,062,208 | `97b04cf9156a6fe016ff9b752db64a88024ebb693f1c2ec65ecad30ce51048da` |
| video-index-ops | 12,016,128 | `91c1a5994e419cd7d2808640de01fa88429c601d429b9b1d718ae9a3cc218bfc` |
| video-index-worker | 12,737,024 | `13aaaf4e3dba5246650da7a4d0e82121ca603910bcd84f3718fbe9afcc77165f` |

在同一个随机专用副本集数据库上，按 03 → 04 → 03 → 04 各运行五个命令，共 20 个进程，用时 16.77 秒。每轮服务器实际接收 HTTP 请求，问候、存活、就绪和已登录视频详情的状态、选定响应头与原始正文联合 SHA-256 四次都是 `2bead529817b56943839e129e2ab919e9e3baa0f5013b4e69f63e0f00059a626`。上版留存的观看、历史记录和 `00:45` 进度均正确回读，每轮只有一次工作进程确认的索引写。邮件、数据维护与索引运维命令均返回 0。四次站点排空耗时 7、11、7、8 毫秒，索引工作进程为 28、8、5、5 毫秒；实测旧监听已释放，随后核销测试库。

完整兼容套件在同一生产源码上耗时 79.910 秒，37 个顶层测试，含子测试共 319 条开始、319 条通过、零跳过和零失败。编译模块边界、六发行、源码、退役与位置接线守卫另用 6.002 秒通过。私有日志的 mTLS 调用、身份与机密替换、旧面板指标、实际删去三个媒体厂商和索引未决恢复，各有独立实测。[身份和日志](04-controls.md) · [预算、机密和指标](04-vendor.md) · [上传和索引](04-media-ports.md)

原始记录在 `backend/.cache/architecture-evidence/community-evolution/04/`，包括 `signed-six.txt`、`release-host.txt`、`release-rollback-smoke.txt`、`release-rollback.json`、`compat-all.jsonl` 与 `aggregate-source-gates.txt`。本机重跑入口在上一批同级目录的 `03/host-rollback.ps1`，参数为 `-Batch 04 -Previous 03 -Revision 29f75dd9ba9700dd3e24ff9b066e7609635a8ac5`。
