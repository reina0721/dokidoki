# 批次 5 的发行回切与中断恢复

生产源码冻结于 `b3386854fde21a002decbde3e085218410e93d9a`。独立干净检出重生成并检查六个发行，构建全部 catalog 包后仍然干净。用 localrelease 编译五个本机命令，逐件核对长度、SHA-256、选集与生成绑定摘要。五件实物、六份选集和收据归档于 `backend/dist/community-evolution/05/`。[上一批实物](04-release.md) · [发布工具](../../../../backend/tools/localrelease/README.md)

| 命令 | 字节 | SHA-256 |
|---|---:|---|
| server | 31,862,784 | `9879222730f664783ee8f2513cfadf540b32261a78a1d4a0894c1981091bc836` |
| data-maintenance | 12,979,712 | `4fb941185b5cf4a01936fe8ae639220f50821eda41c96e80bad5ee74c7b3f29e` |
| mail-delivery-ops | 12,065,280 | `9d3c7c2c8b039afacbb495787cdf333477e8d20407505aa591736248cc7d0224` |
| video-index-ops | 12,018,688 | `487b064faad900c1e2e1ecc2c92fe3dceee5b3bb2ce410964ebf6f42e4b99e3c` |
| video-index-worker | 12,728,320 | `1c483047c31a2613a4e3e822257c1780cd158fffb6223f0c69d69f1fe1253b78` |

## 四轮同库回切

按 04 → 05 → 04 → 05 启停五个命令，20 个进程均以 0 退出，实测 23.94 秒。每轮问候、存活、就绪和已登录视频详情的状态、响应头及原始正文联合 SHA-256 均为 `2bead529817b56943839e129e2ab919e9e3baa0f5013b4e69f63e0f00059a626`。四次看到相同的 27 个集合、一条观看和一条历史、进度 `00:45`，各有一次确认的索引写。四轮数据维护报告的 SHA-256 一致。四次站点排空分别为 9、9、19、25 毫秒，工作进程为 13、18、8、9 毫秒。

## 正在修复时交接

从 04/05 的归档直接启动 data-maintenance。两条独立测试库各有 90 组楼层，奇偶组分别来自活动与归档评论。两次均在台账确认第一组后强杀命令。接手进程在有效租约内被拒，过期后由另一 owner 按原 cursor 继续，栅栏从 1 增至 2。04 → 05 用时 87.95 秒，05 → 04 用时 68.15 秒。每个方向都用两个版本运行 verify，并直接从 Mongo 逐一核对全部 90 个 int64 数值。[双向中断实测入口](../../../../backend/tests/arch/testdata/maintenance-rollback/repair_test.go) · [修复动作、权限与替代账本](05-repair.md)

## 回归与原始记录

完整兼容套件 37 个顶层测试、含子测试共 319 项，150.011 秒，全部通过。九项源码、编译闭包、选集、旧实现退役与接线守卫共 76.239 秒。限期清单剩 448 处，全部属于批次 6，无批次 5 条目或未登记位置。写库就绪、索引与保留报告、取号与有序摘要分别留有逐入口证据。[写库就绪](05-readiness.md) · [报告动作](05-maintenance-actions.md) · [取号与摘要](05-native-storage.md)

原始收据位于 `backend/.cache/architecture-evidence/community-evolution/05/` 的 `signed-six.txt`、`release-host.txt`、`release-rollback.json`、`release-rollback-smoke.txt`、`repair-crash-release.txt`、`compat-all.jsonl`、`aggregate-source-gates.txt`。中断试验从仓库根设置专用副本集，并将 `MAINTENANCE_ROLLBACK_OLD`、`MAINTENANCE_ROLLBACK_NEW` 指向相邻批次的归档命令，运行 `.\backend\tools\go.ps1 test -timeout 8m -count=1 -v ./tests/arch/testdata/maintenance-rollback`。
