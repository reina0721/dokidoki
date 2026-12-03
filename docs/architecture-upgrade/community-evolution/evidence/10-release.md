# 最终 main 的发行实物与同库回切

冻结源码 `b8012d8b2df691af41be63a08b7dfcfb730fcaa6` 来自独立干净 checkout。六个选集逐个 generate、check 完成且源码没有生成差异。五个发行命令分别为 Linux amd64、Linux arm64、Windows amd64 构建。每件验证真实 ELF／PE 架构、文件字节数、SHA-256 和目标构建选中的 profile 与绑定源。实物及三张收据归档在 `backend/dist/community-evolution/10/`。[批次全景](../panorama.md) · [发布与指纹](../../../../backend/tools/localrelease/README.md)

| 平台 | 命令数 | 二进制总字节 | 归档收据 SHA-256 |
| --- | ---: | ---: | --- |
| linux-amd64 | 5 | 81,399,874 | `c9a66dbdea1b6f1b8b357fca06d2dacb7075c1b797c23dabafc27ab6bc718acf` |
| linux-arm64 | 5 | 75,664,304 | `f58ff03221d5988d95bbab1488df9e960e01394897c3a13da1e4adec5105a34e` |
| windows-amd64 | 5 | 82,893,312 | `ff06adc42ec2c34c2aa77dee66c27c274073ba7a47361b9ecd7adde731741262` |

上批冻结源码 `77af2fc8892fa70efe147dad704227c91d067a5f` 与本批 Windows 归档在同一随机专用 Mongo 数据库按 09 → 10 → 09 → 10 启动。四轮站点、索引 worker 和三条运维命令共 20 个进程，全部退出 0。问候、存活、就绪和登录视频详情的原始响应联合摘要四轮相同，为 `2bead529817b56943839e129e2ab919e9e3baa0f5013b4e69f63e0f00059a626`。四轮依次观察到 27, 27, 27, 27 个集合，均保留一条观看、一条历史、一次索引写和历史进度 `00:45`。完整进程回切用时 15.64 秒，并再次连库验证随机库已清除。[五种进程](../../../../backend/cmd/README.md)

末次重新打开批 5 的历史 Windows 归档、批 6 至 10 当前及全部旧冻结归档，共 15 套、215 件可执行文件及 43 张收据，逐个 SHA-256 均与相应冻结记录一致。

在同一个正式提交上额外运行 Windows 外部归档读取测试，真实历史 extcatalog SHA-256 为 `11a1a224fa1b561a2553e0f1dfa18f30d923c6e96292629c848545fd342ec419`。外部读者启动和拒绝分支的每次退出、合法旧格式的回切及整组 PASS 均见原始输出。[外部归档读取测试](../../../../backend/tests/arch/archive_reader_test.go)

Windows 共用卷每四秒记录一次余量，批 7 至 10 观测最低值依次为 344,481,792、824,344,576、1,129,848,832、841,043,968 字节。批 7 冷建曾低于 500 MiB。后续对已保全的相同字节归档作跨代硬链去重，批 7 回切启动前已回升到 2,279,120,896 字节。回切夹具在启动首个进程前成功向随机专用库写入视频和账号，四轮结束后复核该库已经删除。

前次冻结 `53165cf7863d265ac0a98df8b22cc3727fd6c25d` 的 15 件及三张原收据已独立原样保全。新冻结重新构建及回切后，15 件同 SHA-256 载荷经核验共享 NTFS 文件标识，三张新收据分别记录新提交。

最终实物直接从 main 合流提交 `b8012d8b2df691af41be63a08b7dfcfb730fcaa6` 构建。三张收据和两次最终版本启动记录该提交，另两次启动使用正式批 9 归档。

前置候选 `17fc6a3baf6584d826dc890d77e7afaf1a710abe` 的 16 项定向守卫全部通过，其 backend 与 .github 的 Git 树分别与最终 main 相同。最终主干的完整 Linux 验证另有独立记录。前版继承了批 8 的两个显式跳过入口，普通运行时 TestWatchCommandDistribution 和 TestWatchProcessChild 会报告 SKIP。它还继承了批 9 媒体子进程入口的空通过，TestMediaControlPlaneProcess 缺少子进程环境时会直接返回成功。本次终版包含这两批的入口修正，随后重新发行并回切。

归档前后独立重读上批的 15 个二进制和 3 张收据，文件长度及 SHA-256 均一致。逐件哈希、门禁退出和专项记录在[原始实物记录](10-release.txt)。Linux verify 和 race 由整批统一门禁记录。
