# 批次 10 合流提交终验

本地 `main` 先后合入批次 9 与 10，合流点分别为 `0afa771fb517c5df008e5b51bdf695cb8f3da535`、`b8012d8b2df691af41be63a08b7dfcfb730fcaa6`。下表报告第二个合流提交上的一次完整终验。它包含批次 8 的观看确认、批次 9 的媒体账本和批次 10 的兼容入口清退。其 `backend` 树为 `6f054fa193f23cffc31ece3167b143ebb306508c`，与批次 10 冻结提交 `17fc6a3b` 相同。[实施全景](../panorama.md) · [接线与清退](10-bindings.md)

| 门禁 | 合流提交实测结果 |
|---|---|
| 六个发行的 `extcatalog generate/check` | 12 项通过，生成后源码无差异。六发行日志 SHA-256 为 `97f66e0b9000e6f9a19f2e736a4104a1d26dd73428d21236d03690a6de34b9cf`。 |
| 三模块 `make verify` | 285 个包、1,865 个测试事件通过。失败和跳过均为 0。21 个域逐个物理移出后完成空缓存构建并请求幸存路由，保存 65 份架构检查记录。[Linux 门禁记录](linux-final-head.md) |
| 三模块 `make race` | 263 个包、1,584 个测试事件通过。失败和跳过均为 0。两套门禁结束后均复核专用 MongoDB 副本集的多数写入与读取。[分模块计数与原始摘要](linux-final-head.md) |
| 三目标发行 | 五个命令分别产出 Linux amd64、Linux arm64 和 Windows amd64 实物，共 15 件。逐件核对 ELF 或 PE 架构、长度、SHA-256、profile 和实际编译的接线源。三张发行收据均指向同一个合流提交。[实物收据](10-release.md) |
| 四轮进程回切 | 同库按批次 9 → 合流版 → 批次 9 → 合流版启动，20 个进程全部退出 0，用时 15.64 秒。四轮 HTTP 响应摘要一致，每轮各有一条观看、一条历史、一次索引写，历史进度均为 `00:45`。[逐轮原始记录](10-release.txt) |
| `doccheck` | 合流提交的文档测试通过，155 份 Markdown、3,344 个本地链接、58 个带片段链接，问题数为 0。文档集合 SHA-256 为 `cecd5558491692ffdec50cd767efdd22f4c413dd4de78205613f6edf8979911d`。补入终验记录后复检 159 份 Markdown、3,385 个本地链接，问题数为 0。 |

## 合流时的定向检查

批次 9 在 `0afa771f` 执行 8 项资产登记、真实上传与盘点测试，通过 `serverfull` 和 `datamaintain` 的生成结果检查。107,374,182 与 1,073,741,824 字节两次实传均正确续传，API 与供应商控制请求的文件正文均为 0 字节。批次 10 在 `b8012d8b` 执行 12 项核心测试和 7 个子例，通过 `serverfull` 的生成结果检查。具名接线、旧归档的可读与拒绝分支、图片预留语义均通过。这两组合流检查各自零跳过。[资产账本](09-media.md) · [旧入口清退](10-retirements.md)

定向命令、首末输出、退出状态和原始文件摘要保存在 `backend/.cache/architecture-evidence/community-evolution/10/final-merge-focused/`。结果清单 `b9-b10-results.json` 的 SHA-256 为 `f526c0a0de56a163d7357b8b152d955f6aaf7ad4f28b8ebd7f4f5f70bb72439b`。
