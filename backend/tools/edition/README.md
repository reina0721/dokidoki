# 构建存储发行

在 backend 工作区运行以下命令。OUT 使用尚不存在的目录。staging 会从五份正式选集及空选集生成具名绑定，并倒序检查生成结果。

```sh
go run ./tools/edition -edition sqlite -out "$OUT"
(cd "$OUT" && GOWORK="$PWD/.cache/go.work" CGO_ENABLED=0 go build ./cmd/...)
```

`-edition mongo` 使用已部署选集。SQLite 的五个命令分别使用同目录的 `relational.profile.json`。编制多平台发行时在 staging 目录中执行 `GOWORK="$PWD/.cache/go.work" go run ./tools/localrelease -target all`。每种目标的 dist 清单包含发行名称、选集、生成绑定、可执行文件散列及编译所用版本。

可用 `-replace image|video|search|secret|mail` 单独更换一项上游。生成器在每个已选用原提供者的负载上应用同一替换，例如搜索替换同时作用于 HTTP 和索引 worker。选项来自[发行替换清单](../../extensions/catalog/serverfull/provider-replacements.json)。正常启动、配置、验证和退出可沿用原来的五个 cmd。

`-operation verify-upload` 选择专用的 data-maintenance 操作。使用同一存储发行的数据库配置、视频网关地址及授权配置，向该进程传入 `ASSET_COMPLETION_RECEIPT`。它向签发服务核实回执，事务写入相符的预约后退出。重复提交同一回执可核对既有结果。[Mongo 操作选集](../../extensions/catalog/datamaintain/verify-upload.mongo.profile.json) · [SQLite 操作选集](../../extensions/catalog/datamaintain/verify-upload.sqlite.profile.json)
