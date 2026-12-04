# surfacecheck — 对外契约、配置键与持久化 BSON 表面锁

`surfacecheck` 静态扫描全部扩展叶的 HTTP 路由贡献、`openapi.yaml` 摘要、环境变量配置键、`database.setup` 单元及 MongoDB `bson` 结构体字段标签，维护确定性快照锁 `backend/docs/specs/surface-lock.json`。

## 用法

在 `backend/` 下运行：

```powershell
# 校验当前代码树与已提交表面锁完全一致（零漂移）
.\tools\go.ps1 --task surface-check

# 兼容增量（如新增路由、新叶或新增可选 BSON 字段）后刷新表面锁
.\tools\go.ps1 -Fast run ./tools/surfacecheck record

# 破坏性删改（删改路由、删改配置键、删改或重命名已有 BSON 字段）必须附带升级与回切说明
.\tools\go.ps1 -Fast run ./tools/surfacecheck record -upgrade-guide docs/changelog/upgrades/v1-example.md
```

关联的升级说明文件须控制在 500 词（2500 字符）以内，并依次包含 `## 变更`、`## 迁移` 与 `## 回切与双向兼容` 三节。
