# 批 9 的发行实物与同库回切

冻结源码 `77af2fc8892fa70efe147dad704227c91d067a5f` 来自独立干净 checkout。六个选集逐个 generate、check 完成且源码没有生成差异。五个发行命令分别为 Linux amd64、Linux arm64、Windows amd64 构建。每件验证真实 ELF／PE 架构、文件字节数、SHA-256 和目标构建选中的 profile 与绑定源。实物及三张收据归档在 `backend/dist/community-evolution/09/`。[批次全景](../panorama.md) · [发布与指纹](../../../../backend/tools/localrelease/README.md)

| 平台 | 命令数 | 二进制总字节 | 归档收据 SHA-256 |
| --- | ---: | ---: | --- |
| linux-amd64 | 5 | 81,412,071 | `92eeac739e854c6f926c9a03df703509fbaf0c6ce7d0c9ab454f3ba19bc8944f` |
| linux-arm64 | 5 | 75,668,309 | `a5ad496d8a0e5f9f78f72fef81a2e2b5fc7d2bfe128a4c52346a8275977b5144` |
| windows-amd64 | 5 | 82,906,112 | `c231a0168eb08aea0da8e7713e25f2dcf90dd10d49e79ba25023e8f0dbed2f5d` |

上批冻结源码 `d67e9336af083cc6aab1d839d5a32fda510e38ac` 与本批 Windows 归档在同一随机专用 Mongo 数据库按 08 → 09 → 08 → 09 启动。四轮站点、索引 worker 和三条运维命令共 20 个进程，全部退出 0。问候、存活、就绪和登录视频详情的原始响应联合摘要四轮相同，为 `2bead529817b56943839e129e2ab919e9e3baa0f5013b4e69f63e0f00059a626`。四轮依次观察到 27, 27, 27, 27 个集合，均保留一条观看、一条历史、一次索引写和历史进度 `00:45`。完整进程回切用时 15.43 秒，并再次连库验证随机库已清除。[五种进程](../../../../backend/cmd/README.md)

同库复验将 DOKIDOKI_TEST_PRE_ASSET_SERVER 明确绑定批 8 的 Windows 归档。旧站点经 POST /user/update/info 修改自己的头像，批 9 的维护命令取得这笔缺少新事件的历史引用。测试同时验证重复引用、跨所有者引用、默认头像及不确定签发。报告中的结果与源文档对账。[旧写者进程](../../../../backend/tests/compat/asset_rollback_test.go) · [维护盘点](../../../../backend/tests/compat/asset_lifecycle_test.go)

初次冻结 `19177671ea02c1e9862a17ce0b958f00ff5d79f8` 的三平台发行和同库回切已通过，但独立社交仓储替换选集缺少 assets.group-cover，整批签收退回。保留原 15 件二进制和 3 张收据，再以本页的新冻结重跑。两次冻结有 15 / 15 个二进制 SHA-256 相同。新收据绑定本次源码提交。

前次冻结 `9299d19bedaf85e246d7aeda444f02c443339f2b` 的 15 件及三张原收据已独立原样保全。新冻结重新构建及回切后，15 件同 SHA-256 载荷经核验共享 NTFS 文件标识，三张新收据分别记录新提交。

本次及前次冻结的 16 个定向守卫均通过，涵盖源码导入、资源和配置所有权、命名绑定及依赖图。前版继承了批 8 的两个显式跳过入口，普通运行时 TestWatchCommandDistribution 和 TestWatchProcessChild 会报告 SKIP。批 9 的 TestMediaControlPlaneProcess 在缺少子进程环境时直接返回，Go 会报告通过，实际没有执行媒体业务断言。本次修订由父测试启动并核验子进程，随后在同一源码上重新发行并回切。

归档前后独立重读上批的 15 个二进制和 3 张收据，文件长度及 SHA-256 均一致。逐件哈希、门禁退出和专项记录在[原始实物记录](09-release.txt)。Linux verify 和 race 由整批统一门禁记录。
