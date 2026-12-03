# 合流 main 的 Linux 终验

终验提交为 `b8012d8b2df691af41be63a08b7dfcfb730fcaa6`，Git 树为 `9fca25b79d19147465ea75aa7f5fa2451c4e73bf`。普通检查与竞态检查分别从该提交的完整源代码独立启动一次。宿主按 Git 对象核对 1,705 个文件的内容和权限。文件清单的 SHA-256 为 `434341c380e6c9082fee5109ef371d7575ecef3eb2cc2b02135d9e9b2c541dbd`，压缩源码的 SHA-256 为 `1630333d0298b89fc7e132fdc65bb8ee9f333daf5c53e757f80b2e690851b5af`。客体在每次检查前后均核对全树文件清单。

六套发行选集及生成文件来自同一提交，CI 工作流 SHA-256 为 `038cd25ca50e4347f06522b2b19ac03d3525c58c2b7e4473761713aefec82305`。Linux amd64 客体使用 Go 1.27.4、Task 3.54.0 和各次独有的可写 MongoDB 副本集。普通检查运行三个模块的 vet 与测试。竞态检查按仓库任务覆盖 kernel、contracts、产品扩展及兼容测试。[任务定义](../../../../backend/Taskfile.yml)

| 命令 | kernel 包 / 测试 | contracts 包 / 测试 | product 包 / 测试 | 失败 / 跳过 | P6 JSON | 原归档 SHA-256 |
| --- | --- | --- | --- | --- | --- | --- |
| `make verify` | 5 / 81 | 19 / 59 | 261 / 1725 | 0 / 0 | 65 | `304261d6d8d685d57cc46cbba614c20d555c505ac363e7198ed69280559e18ef` |
| `make race` | 5 / 81 | 19 / 59 | 239 / 1444 | 0 / 0 | 0 | `a146fff0a35ee8cacb3f671d648d53c36e7f7354267066d7c99b1ce9771a0b23` |

普通检查产生 65 份 P6 JSON，其中 21 份逐域物理删除记录均显示使用冷构建。每个被删域均出现在删除前的依赖中，删除后的依赖闭包已清除该域，生成实物的 SHA-256 随之改变。20 个幸存 HTTP 路由实际返回 `Hello Beautiful World`，删除 greeting 后的幸存路由 `/healthz` 返回 `{"status":"ok"}`。65 份原件的哈希索引 `b8012d8b2-verify-verified.json` 的 SHA-256 为 `005be983e3aad295fd3155669ce81ae6f94f2eca6d9a5fca71cf139a6a92e6ed`。

宿主将每分钟接收的增量流按字节还原并与最终原包核对。下列摘要均由原包重新计算。普通检查记录了带认证的独立 MongoDB 副本集恢复、事务回滚与重试，以及只读账号的修复读取用例。每次结束后均完成 MongoDB 多数写入、读取、删除与正常关库，并卸载当次工作区。

| 原始文件 | 普通检查 SHA-256 | 竞态检查 SHA-256 |
| --- | --- | --- |
| `kernel.jsonl` | `a12feebdbad3a3c5ecd523c2acccb87b3f684554b299d8738e719ca1461e06a5` | `8c93a6ae20b85dc8470af7886de92e41e52829ca76db2ef67916e65290061cc0` |
| `contracts.jsonl` | `c4b9273dc7697b778a26b0ae0f385205fe332c0ee9000d5655a35fe118a141c9` | `40790dba2eefbaac7377f951c3327cd547b110785e7d132388e5b212b099732c` |
| `product.jsonl` | `bfce27dd25cab39b417526d8f72d540f6aec644d57eeb1ba580b632a440f0557` | `6c4362d222fccc2157324c8d163886b62c669c5a08f8bbaa196ba51f652873d1` |
| `gate.log` | `619d6134e250d060b89c613497e109817f0b6fa8beb5688273537af3e771d50f` | `248c890437e40e3dfc44fe286829ab99cd0a8a7d526733b3845024d8b9612837` |

原始归档保存在 `backend/.cache/architecture-evidence/community-evolution/06/linux-gates/whpx-suites` 的 `result-b8012d8b2-verify.tgz` 和 `result-b8012d8b2-race.tgz`。同目录另存完整的逐分钟分片、源清单与签收索引。合流前 `17fc6a3b` 自然结束的普通检查单独保存在 `result-17fc6a3ba-verify.tgz`，SHA-256 为 `fbb0404fac4b7b59632c9bec74caf3bebf26b99716514a94954f1474d6bc5f8a`。
