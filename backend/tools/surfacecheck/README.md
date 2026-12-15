# surfacecheck

`surfacecheck` 静态扫描全部扩展叶的 HTTP 路由贡献、`openapi.yaml` 摘要、环境变量配置键、`runtimecfg.schemas` 命名空间与 `datastore.schemas` 持久化集合定义，维护外部契约确定性快照锁 `backend/docs/specs/surface-lock.json`（扩展叶内部私有 `store` 结构体字段实现不纳入外部表面锁）。

## 命令

```sh
# 校验当前代码树与已提交表面锁一致（在 backend/ 下执行）
make surface-check

# 兼容增量（如新增路由、动态配置命名空间或可选持久化字段）后刷新表面锁
./tools/go --fast run ./tools/surfacecheck record

# 破坏性删改（删改路由、配置键、模式命名空间或已有持久化字段）须附带升级与回切说明
./tools/go --fast run ./tools/surfacecheck record -upgrade-guide docs/changelog/upgrades/v2-engine-agnostic-datastore.md
```

关联的升级说明文件须控制在 500 词（2500 字符）以内，并依次包含 `## 变更`、`## 迁移` 与 `## 回切与双向兼容` 三节。
