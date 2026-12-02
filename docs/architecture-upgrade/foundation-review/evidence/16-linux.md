# 批次 16 · Linux 验收与双架构命令启动

## 两种架构各运行五个命令

本机为 amd64 和 arm64 分别启动独立 Linux 客体，逐个核对发行清单中的 SHA-256，再执行实际发行二进制。amd64 使用 QEMU/WHPX，arm64 使用 QEMU/TCG 的 Cortex-A57。两组使用各自新建的带认证 MongoDB 副本集和一次性凭据，客体没有默认路由。ES 交互由同机协议端接收。[命令与 profile](../../../../backend/cmd/README.md) · [发布构建入口](../../../../backend/tools/localrelease/main.go)

| 真实命令 | 进程验收 | amd64 SHA-256 | arm64 SHA-256 |
| --- | --- | --- | --- |
| `server` | `/readyz`、`/healthz` 均为 200，正文分别为 `{"status":"ready"}`、`{"status":"ok"}`。发送 SIGTERM 后退出 0。 | `67df33439500c5d50f20d3ce52b125f9c83381fbf681e45b218f8429c1213774` | `cec2bcc8dc8a79afbc54a8ff1024c7d12563246f83e299716fdc40c9826cb291` |
| `video-index-worker` | 真实领取一个目标已删除的视频工单，回环协议端核对删除请求，Mongo 工单变为 clean。SIGTERM 后退出 0。 | `b4d0bb03f0399c448301a21fabec33b6f47ce8840f2b1c6603f760643b15ac97` | `5cedd2c15ee2196925475eeb725ae1d4fc70e34c298d63036b5e3920e045f9e5` |
| `video-index-ops` | `status` 返回 clean=1，waiting/running/manual 均为 0，退出 0。 | `0040d22bf2905e64f9bad8806e3fb72e07bbcbf3ff463607ee98d22efb06ec12` | `a89d1f92eaa351a8906e0f9d7ae581db8b14b17e467922c0667f34ded0c52382` |
| `mail-delivery-ops` | `list` 返回空的未结声明数组，退出 0。 | `41c73d25870e2f4a11682b445d5d2f051ab3d73fba4afb0570ef69f90db822eb` | `f53b2331a9dd172e8d8fa7da2109a991803c5328c9ce201a4af5dd86a96ca135` |
| `data-maintenance` | `inspect` 返回非空数据对账结果，退出 0。 | `4e8ee2018e10c848637e654fc93129c16c3d8276221b868bc1869e505594244e` | `1f30ae6815e64f5c26511c26df071ba86d968889bb8ce7af92db405ab3acc3ad` |

上述十次启动使用最终保留 Go 符号的本地发行清单 `backend/dist/release-linux-{amd64,arm64}.json`。宿主测试读每个文件的摘要，客体在执行前再次核对。amd64 子测试 8.61 秒，arm64 子测试 21.95 秒，整个 Go 测试入口 30.968 秒。原始摘要与终态输出保存在本机 `backend/.cache/architecture-evidence/foundation-review/16/linux-startup.txt`，同目录保留 `linux_smoke_test.go` 与 `smoke.sh`。复跑需将 `DOKI_SMOKE_EVIDENCE` 设为该目录的绝对路径、`DOKIDOKI_TEST_MONGOD_EXE` 设为本机测试用 `mongod` 的绝对路径，并备妥 `backend/.cache/elf-smoke` 下对应架构的 QEMU、内核和根文件系统夹具。结果适用于本地执行与退出行为。[修复工单协议](14-worker.md) · [操作员与未决投递](15-rollback.md)

```powershell
.\backend\tools\go.ps1 -C .cache/architecture-evidence/foundation-review/16 test -run '^TestAllLinuxCommandReleases$' -count=1 -timeout=190s -v linux_smoke_test.go
```

## Linux 三模块测试环境

一次性 WSL2 Linux amd64 实例使用 Debian Bookworm、Go 1.27.4、GCC 12.2.0 和 MongoDB 8.0.38。工作树由宿主逐文件计算 SHA-256 并送入私有内存卷，运行前在客体重算。Go 模块从本机已下载的文件代理读取。单独的网络命名空间仅启用 loopback，为套件创建可写单节点副本集；需要独立认证与最小权限的测试可以再启动各自的本机 `mongod`。客体的 `localhost` 通过其专属 `/etc/hosts` 指向回环。MongoDB Debian 包 SHA-256 为 `0b2479b1486f62be005dd857c424aeaa7918ffb0d6a6a766567014b8f4fb2007`。

在 `backend` 目录使用当次隔离副本集地址设置 `DOKIDOKI_TEST_MONGODB_URI`、使用本机 MongoDB 路径设置 `DOKIDOKI_TEST_MONGOD_EXE`，然后运行 `make verify` 和 `make race`。前者逐模块 vet、逐包执行 `-count=1` 测试，后者开启 CGO race，覆盖 kernel、contracts、extensions 和 compat。两条命令分别保存 kernel、contracts、product 的终态事件，未完成、失败及跳过都会令门禁失败。[验收入口](../../../../backend/Taskfile.yml) · [终态事件检查](../../../../backend/tools/testgate/main.go)

`make race` 最终退出 0。kernel 5 个包、81 个测试，contracts 16 个包、34 个测试，扩展及兼容测试 209 个包、1,004 个测试，共 230 个包、1,119 个测试终态全部通过，跳过数为 0。客体复核的 1,231 个文件摘要清单 SHA-256 为 `27070df16c3bfa1cab9567943bdb6484163d5525abe405e29e85da125ccb18aa`。本机 `16/candidate3-{kernel,contracts,product}.jsonl` 保存逐项终态，`16/candidate3-race-counts.json` 为按模块汇总，均位于 `backend/.cache/architecture-evidence/foundation-review` 下。

首次完整 verify 找出了两个仍沿用旧诊断形状的架构夹具。修订后的冷构建从物理移除目录的原始 manifest 与夹具当前选集求交，逐项核对真实 `server` 退出 1 时唯一 JSON 事件中的 `missing_units`。删除全部业务叶涉及 65 个已选声明，删除原生 HTTP 叶涉及 3 个。若删除或改变的只是所需 RBAC 提供方，严格目录检查和独立的真实组装探针都要指出消费单元、`rbac.path@1`、候选情况，真实产品仍须返回相同 profile、失败阶段、固定终止消息及安全字段。预检失败时配置、连接池、SMTP 和监听器的启动次数均为零。[物理移除断言](../../../../backend/tests/arch/p2_platform_test.go) · [权限预检的双入口与资源计数](../../../../backend/tests/arch/permission_provider_test.go)

修订后从头运行的 `make verify` 退出 0。kernel 5 个包、81 个测试，contracts 16 个包、34 个测试，product 230 个包、1,112 个测试，共 251 个包、1,227 个测试全部通过，跳过数为 0。`tests/arch` 包耗时 307.066 秒，包括真实删叶、替换、缺少权限提供方和不兼容提供方的冷构建。该轮 1,232 个文件的清单 SHA-256 为 `35ab91ba0ac284fd424989147d8d4ce4185e92c5a6919dd6e95b75492ae0eb6b`。它包含普通产品测试包的 30 分钟超时及修订后的架构断言。上述 race 所覆盖的业务测试与最终运行的发行实物均沿用已通过的版本。

`16/candidate2-{kernel,contracts,product}.jsonl` 保存普通测试的逐项终态，`16/linux-gates.json` 保存两轮的文件清单摘要、各模块包数、测试数、退出码和六份终态文件的 SHA-256。两个套件在各自的网络命名空间和独立 MongoDB 数据目录运行。归档后，两边的本地 `mongod` 都已退出，经注册表核对本轮专属发行名称和安装绝对路径后已注销该 WSL2 发行；Windows 工作区保留脱敏结果与复测脚本。
