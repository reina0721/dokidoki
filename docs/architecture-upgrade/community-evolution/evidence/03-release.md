# 批次 3 · 旧库回读与原生实物

在冻结提交 `7c8e4855db00798e4ed022874c1166770168b05f` 的干净独立检出中，用 localrelease 构建了五个 Windows amd64 命令。归档前后逐件核对字节数、SHA-256、选集与生成文件摘要。保存在 `backend/dist/community-evolution/03/` 的六组选集和五个命令可与[批次 2 的整套实物](02-release.md)一并复验。[发布入口](../../../../backend/tools/localrelease/README.md)

| 命令 | 字节 | SHA-256 |
|---|---:|---|
| server | 31,816,704 | `c605afd0b810ad06102c9a4ac97c79637c8bbf6b1faf418a4313b7d04ae3f924` |
| data-maintenance | 12,851,200 | `abf83addcdfbfd7795a0b79e5484e736b92c69d1147d7d4d2a4683b2d4dbaffe` |
| mail-delivery-ops | 12,054,528 | `a1ceee889508e1a973526b37de0b1df128e9e13da8ec2212464133f19bdfa9c4` |
| video-index-ops | 12,008,448 | `eff746af0471dcb4f679b3080e39dbd05d14616a41c321619aece425abd8e990` |
| video-index-worker | 12,717,056 | `5d4189a6fb6638654a193195072cf96207c84548eea8c7f95c2152ecfdbd5223` |

同一随机专用副本集数据库按 02 → 03 → 02 → 03 运行 20 个进程，实物测试用时 19.56 秒。每一轮新起端口，访问问候、存活、就绪与已登录视频详情。四轮状态、指定公开响应头与原始 body 的合并摘要都是 `2bead529817b56943839e129e2ab919e9e3baa0f5013b4e69f63e0f00059a626`。每轮恰有一行观看、一行历史及一次已确认的视频索引写；后三轮均从上一版读回 `00:45` 进度。索引管理查询返回 clean，邮件和维护单次命令输出均从实物读取并检查。按 CTRL+C 排空后原监听无连接，四轮站点停机 23、21、10、7 毫秒，worker 为 6、13、5、5 毫秒。测试结束后确认隔离数据库已删除。

加入当前检出、独立冷编译和发布编译缓存后，本机磁盘一度耗尽。首次发布和完整兼容测试的原始失败输出分别保存在 `release-host-enospc.txt` 和 `release-full-compat-enospc.jsonl`。用 Go 自带的缓存清理命令释放空间后，保留冻结源码与已有实物，按同一提交重新运行。完整 `./tests/compat` 用时 118.724 秒，36 个顶层测试、含子测试共 318 个开始和 318 个测试通过，零跳过、零失败；另有一个包通过事件。本批次的原生实物、运行结果及持久终态可以用 `backend/.cache/architecture-evidence/community-evolution/03/host-rollback.ps1`、`release-full-compat.jsonl`、`release-rollback.json` 和 `release-rollback-smoke.txt` 复核。

## 冻结后的测试读者修复

扩大检查时发现，Mongo 配置测试与依赖预算测试仍直接将源清单解码成展开的 SPI 结构，两个测试都不能读取批次 2 的紧凑版本范围。改为使用 extcatalog 的同一个版本化清单读者；对物理摘除 HTTP 的检验也复用该读者。前两个系统叶全量测试分别用时 0.898、0.932 秒，原生 HTTP 摘除试验用时 57.919 秒，均通过。原失败及修复日志在同目录的 `full-manifest-reader-{red,green}.txt` 和 `removed-native-http-reader.txt`。[版本化读者](../../../../backend/tools/extcatalog/manifestfile/read.go)

全仓源导入守卫还定位到八分支机密测试直接引用另一个叶的 HTTP codec。改用现有 `wiretest.JSON(t)` 取得同一真实注册提供方，八个 HTTPS 分支 2.181 秒通过。源导入、具名生产绑定和业务表达守卫一起复验通过，用时 6.817 秒。以上改动均只涉及测试，五件生产实物的编译输入仍对应冻结提交。[共享测试提供方](../../../../backend/tests/compat/testdata/wiretest/fixture.go)
