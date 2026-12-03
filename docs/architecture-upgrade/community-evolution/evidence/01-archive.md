# 批次 1 · 外部 archive 的新旧读者与整套回切

2026-12-03 在 Windows amd64、Go 1.27.4 上运行独立模块 `example.test/independent`。archive 选中 `system.files`、`domains.digest`、`integrations.report` 和 `platform.driver`。每次从干净目录安装工具内嵌的 assemble 模板。外部工程的模块图只有主模块与本地的 kernel、contracts，实物及 `go list -deps -test` 均排除了 HTTP、内存任务和站点发行。[外部工程](../../../../backend/tests/compat/testdata/archive) · [矩阵入口](../../../../backend/tests/arch/archive_consumer_test.go) · [批次 1](../rollout.md)

## 两代输入、输出与实际消费者

批次 0 的归档工具为 `backend/dist/community-evolution/00/extcatalog.exe`，SHA-256 为 `11a1a224fa1b561a2553e0f1dfa18f30d923c6e96292629c848545fd342ec419`。先用基线源码和该实物分别跑既有 `matrix6-archive`。二者从同样 24 个外部输入组装，三个 profile 的生成文件与 adapter 各文件摘要一致。两次冷编译都运行有效和损坏的内容，退出码依次为 0、1，各观察到 13 个事件。两次测试分别耗时 15.788 秒、14.507 秒。[基线](00-baseline.md) · [旧站点回切](00-rollback.md)

批次 1 的新读者先原样生成 v1，再将独立工程中两个叶替换为 v2。文件资源依然从 v1 向具名的 `in.Input` 供给，报告输出通过 `out` 连到 `in.Report`，摘要校验结果从 `check` 交给 v1 任务。v2 清单先声明 Report、后声明 Input，Go 输入记录的字段顺序相反。任务消费实际文件，重新计算 SHA-256 并核对报告的摘要、布尔值、operation owner 与资源释放次数。两代生成物均由外部测试重算文件尾的 SHA-256；给 v2 产物追加一个空格使 check 退出 1 并指出 `catalog_gen.go`。[v2 声明](../../../../backend/tests/arch/testdata/archive-bindings/domains/archive/digest/extension.json) · [具名入口](../../../../backend/tests/arch/testdata/archive-bindings/domains/archive/digest/bindings.go) · [独立断言](../../../../backend/tests/arch/archive_reader_test.go)

| 发生的操作 | CLI 与运行结果 |
|---|---|
| 旧工具 generate/check 读取 v2 | 二者退出 1，在 `domains/archive/digest/extension.json` 指出 requires.range 需要对象。仅将旧清单的 format 数字从 1 改成 2，再次 generate 退出 1，诊断包含 `invalid manifest format` 与 `domains.digest`。原有三个生成文件的 SHA-256 均未变化。|
| 新工具将目标字段改为 `in.Reports` | generate/check 均退出 1。定位到 `bindings.go:8`，列出 `archive.report@1` 与候选字段 Input、Report。拼错清单键为 `destination` 时定位到 `extension.json:10:62`。两个反例均保留之前所有生成物。|
| 正常 v2 校验任务 | 使用初始为空的 Go 编译缓存。好文件退出 0，内容损坏退出 1，均有 14 个事件，各进入配置源一次、打开文件一次。|
| 取消选择 report、重复选择 digest、当前目标缺 Bind | 三次 generate 均产生可构建的诊断选集，check 均退出 1。三个实际命令均退出 2，各只发出一个 preflight 事件。配置源、配置加载器、构造器、打开文件、监听、池和 SMTP 均为零。|
| 把 `Bind` 限在 `!windows` | Windows 诊断包含 digest 的清单、缺失的注册符号和 windows region。同一轮生成的 Linux amd64 变体通过 check。反例还发现 Go 格式化曾把双重取反写为无效的 `!!windows`，已修复并验证格式化后两个区间仍互斥。[区间验证](../../../../backend/tools/extcatalog/internal/scan/platform_test.go) |
| 恢复整套 v1 | 恢复清单、Go 入口和归档生成文件，移除当前临时模板，再用冻结的旧工具重装模板并 generate/check 三份选集。恢复后外部源码、三个生成物摘要均与初始 v1 一致。重新编译的命令实读两个文件，分别退出 0、1，各有 13 个事件。|

外部 v1 三个完整文件的 SHA-256 如下。新的 v1 分支也需满足 archive 的固定摘要。

| profile | catalog_gen.go SHA-256 |
|---|---|
| archive | `aff6401186b4f398af9e2e5211bbada0ded24e0ff88a332a4eeedcd44993b0ff` |
| minimal | `b6ab8535602aecea0f880a91996e12a8b41f24d00aac65f630e90ac59f2a60c9` |
| serverfull | `bf2e56c904f5c5206c7b8c3d65c1bb8c9b2bf6081e1d6fb54f92c66b6049e3d4` |

## 复跑

从仓库根执行。常规测试通过独立 v1 协议消费者校验历史输入顺序、拒绝 v2。设置 `DOKIDOKI_V1_EXTCATALOG` 后，矩阵还会执行实际旧工具。

```powershell
.\backend\tools\go.ps1 test -count=1 -v -run '^TestExternalArchiveConsumption$/^(matrix6-archive|external-named-readers)$' ./tests/arch
$env:DOKIDOKI_V1_EXTCATALOG = (Get-Item backend/dist/community-evolution/00/extcatalog.exe).FullName
$env:DOKI_P6_ARCH_EVIDENCE = Join-Path (Get-Location) ('backend/.cache/architecture-evidence/P6/archive-' + [Guid]::NewGuid().ToString('N'))
.\backend\tools\go.ps1 test -count=1 -v -run '^TestExternalArchiveConsumption$/^external-named-readers$' ./tests/arch
```

本次旧工具实物的八次进程观测依次退出 0、0、1、2、2、2、0、1。逐命令输出、三模块闭包、前后文件指纹与进程事件保存在本机缓存 `backend/.cache/architecture-evidence/P6/ce01-archive-readers/external-named-readers.json`，其 SHA-256 为 `07cf1482328dc8baa080cecd4dc9a5c02f865887114592a989eaf167032243d8`。每次复跑使用新的证据目录，避免混入上轮结果。[批次 1 读者记录](01-readers.md) · [总览](../README.md)
