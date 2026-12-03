# 批 7 的发行实物与同库回切

冻结源码 `a81e1ad399b9f5a5e62cbd07c48d27b6411c36b0` 来自独立干净 checkout。六个选集逐个 generate、check 完成且源码没有生成差异。五个发行命令分别为 Linux amd64、Linux arm64、Windows amd64 构建。每件验证真实 ELF／PE 架构、文件字节数、SHA-256 和目标构建选中的 profile 与绑定源。实物及三张收据归档在 `backend/dist/community-evolution/07/`。[批次全景](../panorama.md) · [发布与指纹](../../../../backend/tools/localrelease/README.md)

| 平台 | 命令数 | 二进制总字节 | 归档收据 SHA-256 |
| --- | ---: | ---: | --- |
| linux-amd64 | 5 | 81,093,023 | `0336b4ef496f012da96dfdff540f9257f3eaeebd734f8c89ef08658cb3793203` |
| linux-arm64 | 5 | 75,296,013 | `12aaa4759e27728d4043a33f4897561e90c26c9bd40d5b6ff045ef111cdde0c0` |
| windows-amd64 | 5 | 82,581,504 | `1b37d2c2cd618f1886902870542f0744016f1422e1eab92b0d20cec747c15537` |

上批冻结源码 `0a219704514d71846b9415d4fdcc6193db16fa64` 与本批 Windows 归档在同一随机专用 Mongo 数据库按 06 → 07 → 06 → 07 启动。四轮站点、索引 worker 和三条运维命令共 20 个进程，全部退出 0。问候、存活、就绪和登录视频详情的原始响应联合摘要四轮相同，为 `2bead529817b56943839e129e2ab919e9e3baa0f5013b4e69f63e0f00059a626`。四轮依次观察到 27, 27, 27, 27 个集合，均保留一条观看、一条历史、一次索引写和历史进度 `00:45`。完整进程回切用时 16.33 秒。[五种进程](../../../../backend/cmd/README.md)

归档前后独立重读上批的 15 个二进制和 3 个收据，文件长度及 SHA-256 均一致。逐件哈希、门禁退出和专项记录在[原始实物记录](07-release.txt)。Linux verify 和 race 由整批统一门禁记录。
