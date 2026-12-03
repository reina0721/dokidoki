# 批次 6 的发行实物与同库回切

以干净提交 `0a219704514d71846b9415d4fdcc6193db16fa64` 从仓库根运行 `.\backend\tools\go.ps1 --task release`，五个命令一次生成三个目标的实物。每件逐一核对文件长度、SHA-256、实际 ELF 或 PE 机器类型、选集 JSON 和目标平台真正编译的生成文件。实物及三份收据在 `backend/dist/community-evolution/06/`。[构建与指纹](../../../../backend/tools/localrelease/README.md) · [上一批归档](05-release.md)

| 目标 | 命令数 | 总字节 | 发行收据 SHA-256 |
|---|---:|---:|---|
| Linux amd64 | 5 | 80,929,596 | `15569e73d57118ff9662ea743606e46aed5f8dc9c2e272601aa6085e9036652f` |
| Linux arm64 | 5 | 75,144,874 | `f9ab0757e8db22c679384c075238a634af0391e0d3228f34489f8aaddd1e9330` |
| Windows amd64 | 5 | 82,427,904 | `77f2486d567215c0960161f21c23a6f7140f3b9ebd6d1e09164e9de2b487314a` |

使用批次 5 的干净提交 `b3386854fde21a002decbde3e085218410e93d9a` 和上表的 Windows 实物，在同一随机专用数据库按 05 → 06 → 05 → 06 启动。每轮运行站点、索引工作进程和三个运维命令，共 20 次退出码 0。四轮问候、存活、就绪和登录后视频详情的状态、响应头和原始正文联合摘要均为 `2bead529817b56943839e129e2ab919e9e3baa0f5013b4e69f63e0f00059a626`。四轮各观察到 27 个集合、一条观看、一条历史和一次成功的索引写。实物演练耗时 15.71 秒，结束后验证随机数据库已经清除。[站点选集](../../../../backend/extensions/catalog/serverfull/profile.json) · [五种进程](../../../../backend/cmd/README.md)

逐件清单、选中输入和四轮记录分别在 `backend/.cache/architecture-evidence/community-evolution/06/release-targets.json` 与 `release-rollback.json`。三模块 verify、race 和整批物理删叶在批次状态中单独核销。[全景状态](../panorama.md) · [旧投影清退](06-projection-retirement.md)
