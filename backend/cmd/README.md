# 新增交付形态

每个独立启动的程序在 `cmd/<形态>/main.go` 持有进程入口。参考 [server 的信号与退出处理](server/main.go)。发行选集在 `extensions/catalog/<形态>/profile.json`，每个 profile 独占一个 Go 包。参考 [完整服务的选集](../extensions/catalog/serverfull/profile.json)和[宿主启动、等待与排空](../extensions/catalog/serverfull/run.go)。

1. 为新发行创建 profile，列出它实际启用的单元 ID。命令只导入所选形态，把上下文传给宿主，按运行结果退出。
2. 任务型发行可参考[独立归档程序](../tests/compat/testdata/archive/cmd/archive/main.go)及其[任务选集](../tests/compat/testdata/archive/extensions/catalog/archive/profile.json)。只需调度与监督的程序可直接构造 `host.Plan`，参照[独立内核程序](../tests/arch/testdata/kernel-only/main.go)。
3. 从仓库根执行下列命令，将 `serverfull` 替换为新 profile 的目录名，将 `server` 替换为自己的命令目录名。生成的绑定由 `extcatalog` 维护。

```powershell
.\backend\tools\go.ps1 run ./tools/extcatalog generate -profile serverfull
.\backend\tools\go.ps1 run ./tools/extcatalog check -profile serverfull
.\backend\tools\go.ps1 build -o .cache/server-check.exe ./cmd/server
```

在专用可写 Mongo 副本集上设置 `DOKIDOKI_TEST_MONGODB_URI` 后，运行 `.\backend\tools\go.ps1 --task verify`。完整站点的 Linux 双架构发布入口为 `.\backend\tools\go.ps1 release`。
