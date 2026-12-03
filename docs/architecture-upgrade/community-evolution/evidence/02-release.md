# 批次 2 · 发行实物与同库回切

2026-12-03，候选提交 `f3f0be91fadb36d0023b71ec40f93b07e1a32b7c` 在独立、干净的检出目录构建了三个目标共 15 件命令实物。Windows amd64 上用批次 0 的五件保留实物与候选五件实物，在同一随机 Mongo 数据库完成四轮进程切换。两次候选上线和中间回切均通过。批次 0 清单记录的提交为 `142908c623abd573bf72ae14a5c212aea559058c`、`Source.Dirty=true`，旧实物按保留清单的字节摘要识别。候选三份清单均为 `Source.Dirty=false`。[旧版回切基线](00-rollback.md) · [具名接线兼容性](02-binding.md) · [验收规程](../gates.md)

## 归档与校验

从候选检出目录依次运行 `.\backend\tools\go.ps1 run ./tools/localrelease -target host`、`-target amd64`、`-target arm64`。每件实物核对长度、SHA-256 以及源文件指纹所在的发布条目，另将 `profile.json`、`catalog_gen.go` 与清单内 ProfileSHA256、BindingSHA256 比对。复制到主工作区的 `backend/dist/community-evolution/02/` 后，再逐件重算可执行文件摘要。该目录包含三份平台清单、15 件命令实物、六组 profile/生成文件以及配套的主机 extcatalog。原版实物保存在相邻的 `00/`。候选使用 Go 1.27.4、CGO_ENABLED=0。[构建命令与清单格式](../../../../backend/tools/localrelease/README.md)

| 目标 | 命令 | 文件字节 | SHA-256 |
|---|---|---:|---|
| linux/amd64 | data-maintenance | 12609347 | `c96cd9512cdff89373709d196d924acb101a620e21a836945e592ef0d5b9edd3` |
| linux/amd64 | mail-delivery-ops | 11828114 | `952c7d5b1d6090ba810f5b35008abf7d63d51d1b85f401e74220862d2404add5` |
| linux/amd64 | server | 31182255 | `078012a23247b4f5775d4c243549a0c2be8f5683c65b1e42e4c4798fe0b598b2` |
| linux/amd64 | video-index-ops | 11784122 | `fc383bd64b511ab09e3877293963532694225d28d8db2850148f07052af305e7` |
| linux/amd64 | video-index-worker | 12482013 | `c95b0070b9ec23150a661af76d1ce47604be480979f6b953f3b3c3430e9dc96f` |
| linux/arm64 | data-maintenance | 11701193 | `a682ccc69111b1583fda828d9a2acef17a6cb2e616e62d65ddd231d2592f32cf` |
| linux/arm64 | mail-delivery-ops | 10965159 | `47e495202521cfd52348dcf3ccf85dab0c7d0ff3a83c44d6713038114fc0d8fe` |
| linux/arm64 | server | 29165110 | `e9a72f3e0613bbb606d38eff73a7c83de71a357fc3f0612e4163c38794633a84` |
| linux/arm64 | video-index-ops | 10896512 | `97373a6bdb4f742253a935a1f8971a849390b66c253d26550dca31beb543b66a` |
| linux/arm64 | video-index-worker | 11500131 | `81733ae856f3ccae6490c48a49845a0118142c9dd3dea7fa15f539338307ce9c` |
| windows/amd64 | data-maintenance | 12851200 | `b4cc1a28037e4c1d6ff800aa9d7d1ce457490a5f46ba07c1c78264443c2b78f5` |
| windows/amd64 | mail-delivery-ops | 12053504 | `fc8dc60ca690808132b3a86e1650a755042c4617ddd1d2d9e3a62f6a7ca29b0c` |
| windows/amd64 | server | 31745024 | `927d5600b992b1c6d5e978f203c08efc483f4ffb0191d63f4bcfcb7c99cfe29a` |
| windows/amd64 | video-index-ops | 12007424 | `65f7056170b9ec0948a38ce62ff4a983adea4fbaaef55da1b01f59c6ff661dd3` |
| windows/amd64 | video-index-worker | 12713984 | `1f444f4da602703a8decf5e621dc28e9b1c08bda3beb0655a36c1ad751475e26` |

候选 extcatalog.exe 的 SHA-256 为 `77cd1126ac1d216375024f35575ef0331ae38ad7b04a4ffe5068b4436e7db239`。用它在候选与原版各自完整的源码上对六个 profile 执行 check，12 次退出码均为 0。旧工具 SHA-256 为 `11a1a224fa1b561a2553e0f1dfa18f30d923c6e96292629c848545fd342ec419`，用它对保留源码做六次 v1 check，也全部通过。各代六组归档文件均逐文件与对应源码比对。匹配读者、配套源码和实物可以一起回切。[生成工具入口](../../../../backend/tools/extcatalog/main.go) · [生成物字节与语义复核](02-compaction.md)

三目标实物分别占 81,371,136、79,885,851、74,228,105 字节，按 Windows amd64、Linux amd64、Linux arm64 顺序串行构建。每个目标启动前主盘可用空间分别为 6,142,595,072、4,994,924,544、3,799,932,928 字节。arm64 归档后的可用空间为 2,835,169,280 字节，清理独立检出目录的 Go 编译缓存后记录为 5,057,695,744 字节。发布清单、命令实物和测试证据均已保留。

## 三个目标的依赖闭包

在同一检出目录运行 `.\backend\tools\go.ps1 -C tests/arch test -count=1 -run '^TestFinalProductBuildClosures$' .`，三个目标全部通过。下表为 24 份闭包内的非标准库条目数。kernel 和 contracts 包含测试依赖。其余六列按各发行的真实入口运行 go list，minimal 直接检查 catalog 包。守卫验证所选叶可达，并拒绝未选叶、淘汰的依赖和 minimal 的外部依赖。[闭包守卫与命令映射](../../../../backend/tests/arch/closure_test.go)

| 目标 | kernel | contracts | minimal | serverfull | datamaintain | maildeliveryops | videoindexops | videoindexworker |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Windows amd64 | 15 | 53 | 8 | 467 | 207 | 127 | 110 | 140 |
| Linux amd64 | 15 | 53 | 8 | 470 | 207 | 127 | 110 | 140 |
| Linux arm64 | 15 | 53 | 8 | 469 | 206 | 126 | 109 | 139 |

Linux 两目标的数据来自交叉编译、实物校验与目标 Go 闭包。下节的进程启动、HTTP、副作用和停机计时均在 Windows amd64 实测。

## 从旧版上线、回切、再次上线

先单独运行保留版的五件命令，检查随机库 `dokidoki_test_6b119aabf545591bcaa467d0` 中的行为与有界退出，测试耗时 4.62 秒。再在另一专用随机库 `dokidoki_test_6b119bc31c2c61462c4f43d7` 上实施下表的四轮切换。四轮沿用同一副本集、数据库名、站点与 worker 配置、模拟 Elasticsearch 端点和合成登录者，仅站点监听端口每轮单独分配。每个子进程均从测试临时目录启动。每轮执行前将五件 Windows 实物的实际摘要与选中版本的发布清单核对。四轮用时 25.62 秒，20 个进程均以 0 退出，两个随机库分别在清理后查询确认消失。[观看历史与视频接口回归](../../../../backend/tests/compat/content_wire_test.go) · [修复进程副作用回归](../../../../backend/tests/compat/video_repair_release_test.go)

| 次序 | 版本 | 站点端口 | 站点 CTRL+C 至退出 | worker CTRL+C 至退出 | 成功索引 PUT | 观看行 / 历史行 |
|---:|---|---:|---:|---:|---:|---:|
| 1 | 保留版 00 | 56674 | 44 ms | 10 ms | 1 | 1 / 1 |
| 2 | 候选 02 | 51033 | 13 ms | 26 ms | 1 | 1 / 1 |
| 3 | 回切 00 | 61659 | 18 ms | 39 ms | 1 | 1 / 1 |
| 4 | 再上线 02 | 59105 | 16 ms | 20 ms | 1 | 1 / 1 |

- **站点线路。** 每轮请求 `GET /`、`GET /healthz`、`GET /readyz` 和合成登录者的 `GET /video?videoId=41`，均返回 200。四个状态码、Content-Type、Cache-Control 和原始正文组成的 JSON 映射逐字节相同，统一 SHA-256 为 `2bead529817b56943839e129e2ab919e9e3baa0f5013b4e69f63e0f00059a626`。停机只向该子进程的控制台发送 CTRL+C，30 秒上限内有序退出，之后逐轮确认旧监听端口已关闭。
- **持久状态。** 第一轮视频请求创建观看行和历史行，测试把历史 anchor 写为 `00:45`。后续每次切换先读回旧值，再用当前站点处理同一视频，检查 anchor 和两行唯一性。四次读回均为 `00:45`，四轮库内集合数均为 27。
- **索引与运维。** 每轮 worker 均向本地模拟 ES 发送 `PUT /fixture/_doc/41?refresh=true`。测试校验文档 ID 与标题，并等待 Mongo 的 `video-index-repairs` 行到达 clean 再停机。video-index-ops 的 status 每次均为 clean 1、waiting 0、running 0。mail-delivery-ops 的 list 在固定截止时间得到空列表，data-maintenance 的 inspect 每次均给出非空检查结果。三个单次命令均从实物执行并检查 JSON 输出。

原始结果位于 `backend/.cache/architecture-evidence/community-evolution/02/`。其中 `release-old.json` 和 `release-rollback.json` 记录实测返回值、运维输出摘要、进程状态和停机时间；相应的 `*-smoke.txt` 保存测试退出与删库核对结果。目标包列表在 `release-closure/`，磁盘采样在 `release-storage.json`，读者核对在 `release-old-six.txt` 与 `release-readers.txt`。同目录 `freeze-release.ps1` 与 `release-smoke/release_test.go` 保存本地构建、切换驱动。回切操作顺序与后续批次的验收要求见[分批实施计划](../rollout.md)。
