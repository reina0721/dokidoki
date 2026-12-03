# 批 8 的发行实物与同库回切

冻结源码 `85e0c8db98c16bf7d3d33049cbf0ff081be453e5` 来自独立干净 checkout。六个选集逐个 generate、check 完成且源码没有生成差异。五个发行命令分别为 Linux amd64、Linux arm64、Windows amd64 构建。每件验证真实 ELF／PE 架构、文件字节数、SHA-256 和目标构建选中的 profile 与绑定源。实物及三张收据归档在 `backend/dist/community-evolution/08/`。[批次全景](../panorama.md) · [发布与指纹](../../../../backend/tools/localrelease/README.md)

| 平台 | 命令数 | 二进制总字节 | 归档收据 SHA-256 |
| --- | ---: | ---: | --- |
| linux-amd64 | 5 | 81,143,892 | `6f33d9bb03e8c2768dd6a9727d48fc7db051a0bd634b5caf5be1dd91f4338d36` |
| linux-arm64 | 5 | 75,367,362 | `160242155cdec8eca78e545adc84fdb5892f24bcca076c466311834929e90ac6` |
| windows-amd64 | 5 | 82,632,704 | `7b46cbae1b2e59b638ab165a86a4f2901e65e639bb8f1c33a4fed04c65449fd9` |

上批冻结源码 `a81e1ad399b9f5a5e62cbd07c48d27b6411c36b0` 与本批 Windows 归档在同一随机专用 Mongo 数据库按 07 → 08 → 07 → 08 启动。四轮站点、索引 worker 和三条运维命令共 20 个进程，全部退出 0。问候、存活、就绪和登录视频详情的原始响应联合摘要四轮相同，为 `2bead529817b56943839e129e2ab919e9e3baa0f5013b4e69f63e0f00059a626`。四轮依次观察到 27, 27, 27, 27 个集合，均保留一条观看、一条历史、一次索引写和历史进度 `00:45`。完整进程回切用时 16.45 秒，并再次连库验证随机库已清除。[五种进程](../../../../backend/cmd/README.md)

在上批同步、本批合并、本批同步、上批同步四次启动中，测试依次提交显式进度 18 → 4 → 2 → 1，每次经 HTTP 确认后强杀服务，再直接检查原始观看文档、时间和历史 anchor。重启后同一自然日只留原观看。通用进程回切另核对详情的 watchedCount 仍是 9。冻结源码中的实物用例为 `TestConfirmedWatchAcrossServerArtifacts`，可用 `git show 85e0c8d:backend/tests/arch/testdata/watch-rollback/watch_test.go` 查看。

归档前后独立重读上批的 15 个二进制和 3 个收据，文件长度及 SHA-256 均一致。逐件哈希、门禁退出和专项记录在[原始实物记录](08-release.txt)。Linux verify 和 race 由整批统一门禁记录。
