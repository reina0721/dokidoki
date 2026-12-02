# 新增扩展

每个叶目录持有自己的 `extension.json` 和 `extension.go`。从[问候路由声明](domains/site/greeting/extension.json)、[注册函数](domains/site/greeting/extension.go)和[实际处理函数](domains/site/greeting/internal/http.go)开始。声明写明稳定 ID、端口版本、必需能力和贡献槽。跨扩展契约由提供者的 `api/` 持有，私有实现放在叶内的 `internal/`。

| 新增内容 | 落位和活模板 |
|---|---|
| 宿主资源、传输或配置源 | `system/<名称>/`，参照 [HTTP](system/http/extension.go)、[配置源](system/config/extension.go) |
| 跨业务策略 | `platform/<名称>/`，参照[会话守卫](platform/sessionguard/extension.go) |
| 业务用例与路由 | `domains/<identity、community、library、video 或 site>/<名称>/`，参照[轻量问候](domains/site/greeting/extension.go)或[视频](domains/video/videos/extension.go) |
| 外部服务适配 | `integrations/<名称>/`，参照[图片签名](integrations/cfimages/extension.go) |

将所需单元加入目标发行的 [profile.json](catalog/serverfull/profile.json)。从仓库根运行下列命令，对其他发行替换 profile 名。全量验证使用 `DOKIDOKI_TEST_MONGODB_URI` 指定的专用可写副本集。

```powershell
.\backend\tools\go.ps1 run ./tools/extcatalog generate -profile serverfull
.\backend\tools\go.ps1 run ./tools/extcatalog check -profile serverfull
.\backend\tools\go.ps1 --task verify
```

预留能力在出现真实消费者时按[扩展位矩阵](../../docs/architecture-upgrade/03-extension-ecosystem/extension-points.md)接入。配置订阅、指标与追踪分别归配置和遥测所有者，驱动观察归 Mongo，出站传输策略归 outboundhttp。新增任务入口见[交付形态指南](../cmd/README.md)。
