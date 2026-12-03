# Linux 完整门禁与实物证据

各批次在同一台隔离 Linux 客体上串行运行仓库的 `make verify` 和 `make race`。每次从确切提交的 Git 对象还原到新目录，启动新的专用可写 MongoDB 副本集。运行前后核对源码、CI 配置和六个 profile。普通门执行三模块 vet 与普通测试，竞态门对整个 kernel、contracts 和产品扩展、兼容测试执行竞态检测。测试都使用 `-count=1`。[Task 定义](../../../../backend/Taskfile.yml) · [终态校验](../../../../backend/tools/testgate/main.go) · [仓库 CI](../../../../.github/workflows/backend.yml)

Go 1.27.4、GCC 12.2、Task 3.54.0 在 WHPX 客体中原生执行。客体未暴露 AVX，独立用户态指令模拟器只运行 MongoDB 8.0.38。原数据库 ELF 的 SHA-256 为 `586da88c21c4273a541588f5db90ba9e43da7cd9591265c5bc778585ab6779c5`。实测确认本地专用副本多数写入、读取和清库成功，受限账号查找成功、写入返回错误 13。原 Linux 子进程测试 `TestIsolatedMongoReaderJournalAndTTL` 在相同文件上完成鉴权、事务恢复、TTL 及进程终止。客体使用内存文件系统，Go 模块和编译缓存均经本轮工作目录下的 `backend/.cache` 访问。[原生鉴权进程夹具](../../../../backend/tests/support/mongotest/auth_replica.go)

原始文件保存在 `backend/.cache/architecture-evidence/community-evolution/06/linux-gates`。下列整包与增量位于其中的 `whpx-suites`。每分钟回传 gate.log 与仓库写出的原始三模块终态流，按连续字节偏移和分片 SHA-256 复原，再与最终压缩包逐字节比较。每个验收收据另核对门退出码、主库完成后的多数写读与删除、关库退出和客体卸载。P6 JSON 由仓库已有的物理矩阵自行写入当次独立目录。

## 批次 6

正式提交 `b5a1a612c85186847ef389317e73b183ad7f5515`，Git 树 `a24fed4a47d229344b3b870c28b8da32fc2b442f`。逐文件核对 1,631 个对象，清单 SHA-256 为 `056147d0c0812465051877ce707707f18980fdd4443c84ed702d6bb9f1d3da80`。

| 门 | kernel 包 / 测试 | contracts 包 / 测试 | product 包 / 测试 | 失败 / 跳过 | P6 JSON | 整包 SHA-256 |
| --- | --- | --- | --- | --- | --- | --- |
| verify | 5 / 81 | 18 / 57 | 255 / 1651 | 0 / 0 | 64 | `1a16e4f30cedbb452c69adcfb720abdb14166e6c665d32429309d05af778de6d` |
| race | 5 / 81 | 18 / 57 | 233 / 1373 | 0 / 0 | 0 | `14120e02d69f6d5a7d8b517e43e44a792875a4ba9442967824dca1b4b2cb7b69` |

整包位于 `result-b5a1a612c-{verify,race}.tgz`。包内四条原始流的 SHA-256 如下。

| 原始文件 | verify | race |
| --- | --- | --- |
| `kernel.jsonl` | `73feab1f8babf17b99c791a9eec744208ec4d9fb8be4f465dfab4b8f919f5f8a` | `f56dddfae43d6b36266fa7314a87e72407caa53709c4ce32ab978a5af3d7a0c0` |
| `contracts.jsonl` | `a6900dbdc011505c81e06e41d4592905e8993a98454526dfd1a6216e92be522d` | `c85cd79238199b892951abdd8f18c3a8ec9c6eac86ca8b4a7feda416c7b6f1bc` |
| `product.jsonl` | `99d3bf987affbd3375148c7950cb1f32a34b6b5da2e3de3136a59c2b5da983fe` | `d69cfda6e8ac7d342f2fbc912eda3a01fad3151c352c4259907e88f0fd230d5a` |
| `gate.log` | `c5f0912a56e13fe6d0d789062c97bc6f345a61f1725e7bd3f37699208b32452a` | `57b30469a45a108fb76a62d236e8d33ef3149631a01cde23de33e2652291b8db` |

P6 含 20 个域物理删除记录、16 个平台闭包及所有者、替换、回切等专项 JSON。每份原始 JSON 的 SHA-256 均列在 `b5a1a612c-verify-verified.json` 中，该索引 SHA-256 为 `9a1f79cc8de8f63220785a2f1c97320bee7183ade202d1f613871e2c6c0e76a9`。

初次对照树 `0a219704514d71846b9415d4fdcc6193db16fa64` 的全系统模拟运行进入 product 后出现失败。受管退出前保存了 23 条真实末事件采样，串口 SHA-256 为 `ef9904b0b1739d6018f8d8c7f3fb8f850b0991edaea4522dfbf78fbddaac7429`。该次完整原始 JSONL 未回传。

同树首次 WHPX 运行中，初始进程描述符软限额为 1,024。WiredTiger 为以 index-1073 开头的索引文件同步目录时收到 errno 24，数据库进程 SIGABRT。原服务器日志 `result-rs-crash.tgz` 的 SHA-256 为 `fe6c7f454b41b8212e292b86bdf4ba82d831d7e8307e24af554faf2d942c6107`。将测试用 MongoDB 子进程限额调整为 65,536，原树六个受影响包逐包通过，每次 hello 都确认可写主，最终正常关库。原始日志 `result-diagnose-two.tgz` 的 SHA-256 为 `0d64c836d12b0e70870543afa9ccddf8d86706122cf896c792bc70f4663e221f`。

该树重新从头运行完整普通门，实际退出 2。三个模块分别通过 5 包 / 81 项、18 包 / 57 项、254 包 / 1,614 项。product 唯一失败用例为 `TestSelectedResourceOwnership`，旧守卫将 feedmongo 的只读聚合与 videos 的写入计为两个集合所有者。Windows 和 Linux 各四次定向复现，均只涉及 videos 集合。完整失败归档 `result-0a2197045-verify-r2.tgz` 的 SHA-256 为 `59faaf834659fdffe05e92f9c45ed7695ee9da6a1a0f51681c7d1934899164e1`。

## 批次 7

正式提交 `f8571398177f2463089221878ba0811ef6b64635`，Git 树 `db6b89a57cee622999f4e650555065e3650c080b`。逐文件核对 1,650 个对象，清单 SHA-256 为 `d794065a74a5f4e0b3d87a8609081e0cddfe7913ff62904c7ae9e3801bead32b`。

| 门 | kernel 包 / 测试 | contracts 包 / 测试 | product 包 / 测试 | 失败 / 跳过 | P6 JSON | 整包 SHA-256 |
| --- | --- | --- | --- | --- | --- | --- |
| verify | 5 / 81 | 18 / 58 | 256 / 1688 | 0 / 0 | 64 | `0a396c62f2b8abcd5d0f4009e1b974842e5e25f0f6881ac667e12e7dfe1fc5f0` |
| race | 5 / 81 | 18 / 58 | 234 / 1410 | 0 / 0 | 0 | `5cd34deedb36c3047fef7eaabbbcf98200f09f257562dbe298300bec16fe0af1` |

整包位于 `result-f85713981-{verify,race}.tgz`。包内四条原始流的 SHA-256 如下。

| 原始文件 | verify | race |
| --- | --- | --- |
| `kernel.jsonl` | `3b9361d54bd96c84e9150263302eb4c56140b62a77549a4d9bbb9f9cd6856ddb` | `b792e279c75bf0cdf00546ee2e184ee99cc64443c9d385255082d048fdda7fcd` |
| `contracts.jsonl` | `68b7e64847b2bc82fc0133b4ad9c7ecccc872ef757d1175e95a5a5c937144281` | `69636bc8ded871d13c75d0d6809f47a27020270d065d5abbedc72e77560a4c71` |
| `product.jsonl` | `3e49bf3dbf261aad42675d2be1beb205f14caf67344842990770728b7e180e2e` | `7c7d578638d627a4a466f48539598cb464536e421ac64a4a994d952202015482` |
| `gate.log` | `61974d57a3a50ea415be17fe981e1a6b53fcfadd454bb13cc8e639be128c438f` | `fe7c14c6bd0a811705ed2fd43e636062ef39d5c4fa726ec88baa752dbe5cce40` |

P6 含 20 个域物理删除记录、16 个平台闭包及所有者、替换、回切等专项 JSON。每份原始 JSON 的 SHA-256 均列在 `f85713981-verify-verified.json` 中，该索引 SHA-256 为 `4db648ef12896cb262ea3d8b91186028717a3cc4bd5d3d54b5576b4d18a25eb6`。

额外定向运行基于 `a81e1ad399b9f5a5e62cbd07c48d27b6411c36b0`。热读取消、撤回和乱序、慢速影子读取、配额隔离，5 项原生 Linux 竞态用例通过。同步检查 19 个变更包的 vet。 原始文件 `result-short-b7.tgz` 的 SHA-256 为 `c742e49f2cf9a6fad36157ea8045c9a0cededa8e45c6eb75247b8c64cb5bfd49`。

## 批次 8

正式提交 `d67e9336af083cc6aab1d839d5a32fda510e38ac`，Git 树 `066eb81b73000f6a9ebb836569befad8b4d7a5ad`。逐文件核对 1,657 个对象，清单 SHA-256 为 `3feb9f163cbd8e3e1de5cc27fc65141b6703fcab3c7a3968c29499a8e4a76ef8`。

| 门 | kernel 包 / 测试 | contracts 包 / 测试 | product 包 / 测试 | 失败 / 跳过 | P6 JSON | 整包 SHA-256 |
| --- | --- | --- | --- | --- | --- | --- |
| verify | 5 / 81 | 18 / 58 | 257 / 1712 | 0 / 0 | 64 | `ba8ce6f3a4032bf6fefdcf5f53d941ea294e34a224e8e21382df62f55a836066` |
| race | 5 / 81 | 18 / 58 | 235 / 1434 | 0 / 0 | 0 | `42015392de4200ec13b483a27fe21f828ed26094f60f2b7ca51ef4af42a355f3` |

整包位于 `result-d67e9336a-{verify,race}.tgz`。包内四条原始流的 SHA-256 如下。

| 原始文件 | verify | race |
| --- | --- | --- |
| `kernel.jsonl` | `7c002fd242d1be7dc572f0f5666ef11c12265690a6b2d2865bede34fa2819786` | `2397028481772e5d0170878efaaa6ffbd6351d3c313ebe8a7f66c5d2d6e4fb7c` |
| `contracts.jsonl` | `0852c5bda544da4bd65f7f6699e7e781c435a6db7e3c2cf36d6570b99e5e904c` | `4a997a6a79a357bcf31daf7f759afba775d0d14e8159e16a9d1792ef5d830b83` |
| `product.jsonl` | `b19602da99ec949eddf1a3102557dda8b8d7a3bbd18a0b9ace6e7526872cfefa` | `42bd7d323b694d60197203c2ea73c8696da17bb24895adb92ca93c5b8881c0d4` |
| `gate.log` | `a684b5d3cf248574e76ea9c12509de291afa89132b7c4664a5af7069e8909501` | `4dd02511eb3aecdddb559508aa5390208a95cb830f9a5a27d6663fb8bac5652a` |

P6 含 20 个域物理删除记录、16 个平台闭包及所有者、替换、回切等专项 JSON。每份原始 JSON 的 SHA-256 均列在 `d67e9336a-verify-verified.json` 中，该索引 SHA-256 为 `f1fd148fc996c18b6bae7035f44d3baa7b2ccc9eb6e64071fa18348bcd7a13f1`。

早期冻结树 `e7c5bc7d6c6f62755f0e841096fd63a2183a5f03` 的完整普通门退出 2。product 的 257 个包通过，1,709 项通过，另有两项跳过。原测试将强杀子进程入口注册为可跳过的测试，命令分布检查则要求额外输入。强杀夹具随后从同一父测试进入受控子进程，原来三个杀进程时点及持久事实断言全部保留。普通命令分布用例已在临时库上用实际 HTTP 请求检查同步、合并及独立历史，操作采样可单独开启。此前的完整原始归档见 `result-e7c5bc7d6-verify.tgz`，SHA-256 为 `15a3c75bd9ec100df53fb6717733e7c2b6005ef83db5ceba9f47acd9c1fbabd8`。

额外定向运行基于 `85e0c8db98c16bf7d3d33049cbf0ff081be453e5`。6 个变更包通过 vet，观看排空与取消、持久化之前不得确认、双实例、三个杀进程窗口、凭据轮换与同步回切均在原生竞态检测下执行。 原始文件 `result-short-b8.tgz` 的 SHA-256 为 `c4fdc0e63def143316ca0923420e105e696542437486cfb197513cccd0e14c9c`。

## 批次 9

正式提交 `77af2fc8892fa70efe147dad704227c91d067a5f`，Git 树 `afd890e6e7ab622c11d6f5753da4c6e79cffc1ac`。逐文件核对 1,684 个对象，清单 SHA-256 为 `78d6a49d60f44c49165cfd3ee5459f76b679278343f0acd3246544c0f5b4235a`。

| 门 | kernel 包 / 测试 | contracts 包 / 测试 | product 包 / 测试 | 失败 / 跳过 | P6 JSON | 整包 SHA-256 |
| --- | --- | --- | --- | --- | --- | --- |
| verify | 5 / 81 | 19 / 59 | 261 / 1724 | 0 / 0 | 65 | `bf06e1755ed081d6a4c78fd852257d6b2851f0422de944cead60f2ff7482a2cb` |
| race | 5 / 81 | 19 / 59 | 239 / 1443 | 0 / 0 | 0 | `c298c04f16ff02f0073356688f8415c4551eb013ca9c04ef718757e8f73cd3cb` |

整包位于 `result-77af2fc88-{verify,race}.tgz`。包内四条原始流的 SHA-256 如下。

| 原始文件 | verify | race |
| --- | --- | --- |
| `kernel.jsonl` | `3f33866a43a5c1fed80c22348f687edf6a5a41bf79af93a453196ad0175bf551` | `af11f6e9ab6f089fc31f23366a69de73cede746098c98a1f25185d6bd27496d6` |
| `contracts.jsonl` | `e8026b31f9f82da2084b6826e2e413fe7667684d06592b4616f1bf23b4636d9f` | `878f5a47ee99559c67c3d1af7184c6c17abddaad46c4f86d52f20dea0619568c` |
| `product.jsonl` | `616451a467cd496a9824cd5b82307b8fd78e5f62ba8623b614418b31ad0d2303` | `602f48a8807948f207a0e50372e90a3b6ed4fe8104ce0e99cfe77d732703251e` |
| `gate.log` | `66ce19865b28b1ed0d92bc8196909dfcfc2f1ff5d029a0965cf47e2497dab859` | `9eab59c04e10d4001913949cc2a957be8d76e4e28d5af36bcd97c992dcb1e908` |

P6 含 21 个域物理删除记录、16 个平台闭包及所有者、替换、回切等专项 JSON。每份原始 JSON 的 SHA-256 均列在 `77af2fc88-verify-verified.json` 中，该索引 SHA-256 为 `a36055d699ec0e2d7b084e1f1afdcab3ced8e67dac21fbc18e84093a8b6b4309`。

额外定向运行基于 `1c0a3455e172618fda0cd576c7e1914e26d3a3d1`。24 个变更包通过 vet，包含真实资产控制子进程的两项普通测试通过。向隔离对端传送 107,374,182 和 1,073,741,824 字节时，API 和供应商控制请求的负载都为 0，观测到的 API 进程 RSS 峰值分别为 37,834,752 和 37,531,648 字节。 原始文件 `result-short-b9.tgz` 的 SHA-256 为 `56d1ad9c906f59aa0e89cfbea3f8e103c14fe60fbe8ae6c6a4cabc936b20cd4e`。

## 批次 10

额外定向运行基于 `8e1c4c045b9661b7095bfb9ae99143d46b6b20d9`。4 个变更包通过 vet，凭据轮换、三个公开视图的命名、预留名与失效时间等 5 项提供方契约通过。 原始文件 `result-short-b10.tgz` 的 SHA-256 为 `56d1504c319215bf3181514f59a86e70353ab0fea81ec033c7940127532baa40`。
