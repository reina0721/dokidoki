# 条件编译文件与诊断分支

[总览](00-index.md) · [根因与裁决](01-storage-inventory.md) · [契约与拓扑](02-storage-contracts.md)

逐个读取受版本管理的 Go 文件首行。正负条件分别计数；测试字符串内的反例不算源文件标签。后两列给出逐文件迁移去向，具体回归方法见根因页。

| 目录 | 源文件及行号 | 条件 | 裁决与动作 |
|---|---|---|---|
| `catalog/datamaintain` | [catalog_c615d0c3f78980e5_gen.go](../../../backend/extensions/catalog/datamaintain/catalog_c615d0c3f78980e5_gen.go#L1) | 正 | 局部重构，分拆单元后无标签重生选集，移除诊断分支 |
| `catalog/datamaintain` | [catalog_gen.go](../../../backend/extensions/catalog/datamaintain/catalog_gen.go#L1) | 负 | 局部重构，分拆单元后无标签重生选集，移除诊断分支 |
| `catalog/maildeliveryops` | [catalog_c615d0c3f78980e5_gen.go](../../../backend/extensions/catalog/maildeliveryops/catalog_c615d0c3f78980e5_gen.go#L1) | 正 | 局部重构，分拆单元后无标签重生选集，移除诊断分支 |
| `catalog/maildeliveryops` | [catalog_gen.go](../../../backend/extensions/catalog/maildeliveryops/catalog_gen.go#L1) | 负 | 局部重构，分拆单元后无标签重生选集，移除诊断分支 |
| `catalog/serverfull` | [catalog_c615d0c3f78980e5_gen.go](../../../backend/extensions/catalog/serverfull/catalog_c615d0c3f78980e5_gen.go#L1) | 正 | 局部重构，分拆单元后无标签重生选集，移除诊断分支 |
| `catalog/serverfull` | [catalog_gen.go](../../../backend/extensions/catalog/serverfull/catalog_gen.go#L1) | 负 | 局部重构，分拆单元后无标签重生选集，移除诊断分支 |
| `catalog/videoindexops` | [catalog_c615d0c3f78980e5_gen.go](../../../backend/extensions/catalog/videoindexops/catalog_c615d0c3f78980e5_gen.go#L1) | 正 | 局部重构，分拆单元后无标签重生选集，移除诊断分支 |
| `catalog/videoindexops` | [catalog_gen.go](../../../backend/extensions/catalog/videoindexops/catalog_gen.go#L1) | 负 | 局部重构，分拆单元后无标签重生选集，移除诊断分支 |
| `catalog/videoindexworker` | [catalog_c615d0c3f78980e5_gen.go](../../../backend/extensions/catalog/videoindexworker/catalog_c615d0c3f78980e5_gen.go#L1) | 正 | 局部重构，分拆单元后无标签重生选集，移除诊断分支 |
| `catalog/videoindexworker` | [catalog_gen.go](../../../backend/extensions/catalog/videoindexworker/catalog_gen.go#L1) | 负 | 局部重构，分拆单元后无标签重生选集，移除诊断分支 |
| `domains/community/blocking` | [extension.go](../../../backend/extensions/domains/community/blocking/extension.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/community/blocking` | [extension_test.go](../../../backend/extensions/domains/community/blocking/extension_test.go#L1) | 负 | 局部重构，挪到具名适配测试或转为中立契约测试 |
| `domains/community/blocking` | [index_maintenance.go](../../../backend/extensions/domains/community/blocking/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/community/blocking` | [native_register.go](../../../backend/extensions/domains/community/blocking/native_register.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/community/feedgroups` | [asset_uses.go](../../../backend/extensions/domains/community/feedgroups/asset_uses.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/community/feedgroups` | [mongo.go](../../../backend/extensions/domains/community/feedgroups/mongo.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/community/relationships` | [mongo.go](../../../backend/extensions/domains/community/relationships/mongo.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/community/relationships` | [mongo_test.go](../../../backend/extensions/domains/community/relationships/mongo_test.go#L1) | 负 | 局部重构，挪到具名适配测试或转为中立契约测试 |
| `domains/identity/accounts` | [index_maintenance.go](../../../backend/extensions/domains/identity/accounts/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/accounts` | [persistence.go](../../../backend/extensions/domains/identity/accounts/persistence.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/accounts` | [repair_maintenance.go](../../../backend/extensions/domains/identity/accounts/repair_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/accounts` | [retention.go](../../../backend/extensions/domains/identity/accounts/retention.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/invitations` | [extension.go](../../../backend/extensions/domains/identity/invitations/extension.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/invitations` | [index_maintenance.go](../../../backend/extensions/domains/identity/invitations/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/invitations` | [native_embedding.go](../../../backend/extensions/domains/identity/invitations/native_embedding.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/profiles` | [asset_uses.go](../../../backend/extensions/domains/identity/profiles/asset_uses.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/profiles` | [extension.go](../../../backend/extensions/domains/identity/profiles/extension.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/profiles` | [extension_test.go](../../../backend/extensions/domains/identity/profiles/extension_test.go#L1) | 负 | 局部重构，挪到具名适配测试或转为中立契约测试 |
| `domains/identity/profiles` | [index_maintenance.go](../../../backend/extensions/domains/identity/profiles/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/profiles` | [native_register.go](../../../backend/extensions/domains/identity/profiles/native_register.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/rbac` | [index_maintenance.go](../../../backend/extensions/domains/identity/rbac/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/rbac` | [mongo.go](../../../backend/extensions/domains/identity/rbac/mongo.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/rbac` | [path.go](../../../backend/extensions/domains/identity/rbac/path.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/verification` | [delivery_statements.go](../../../backend/extensions/domains/identity/verification/delivery_statements.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/verification` | [embedded_mail.go](../../../backend/extensions/domains/identity/verification/embedded_mail.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/verification` | [index_maintenance.go](../../../backend/extensions/domains/identity/verification/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/verification` | [mongo.go](../../../backend/extensions/domains/identity/verification/mongo.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/identity/verification` | [retention.go](../../../backend/extensions/domains/identity/verification/retention.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/library/assets` | [store.go](../../../backend/extensions/domains/library/assets/store.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/library/favorites` | [index_maintenance.go](../../../backend/extensions/domains/library/favorites/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/library/favorites` | [mongo.go](../../../backend/extensions/domains/library/favorites/mongo.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/library/history` | [extension_test.go](../../../backend/extensions/domains/library/history/extension_test.go#L1) | 负 | 局部重构，挪到具名适配测试或转为中立契约测试 |
| `domains/library/history` | [index_maintenance.go](../../../backend/extensions/domains/library/history/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/library/history` | [mongo.go](../../../backend/extensions/domains/library/history/mongo.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/comments/api` | [read.go](../../../backend/extensions/domains/video/comments/api/read.go#L1) | 负 | 局部重构，恢复无条件跨叶语义类型，兼容载荷在边缘转换 |
| `domains/video/comments` | [http.go](../../../backend/extensions/domains/video/comments/http.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/comments` | [index_maintenance.go](../../../backend/extensions/domains/video/comments/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/comments` | [mongo.go](../../../backend/extensions/domains/video/comments/mongo.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/comments` | [repair_maintenance.go](../../../backend/extensions/domains/video/comments/repair_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/comments` | [retention.go](../../../backend/extensions/domains/video/comments/retention.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/comments` | [setup.go](../../../backend/extensions/domains/video/comments/setup.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/danmaku/api` | [read.go](../../../backend/extensions/domains/video/danmaku/api/read.go#L1) | 负 | 局部重构，恢复无条件跨叶语义类型，兼容载荷在边缘转换 |
| `domains/video/danmaku` | [http.go](../../../backend/extensions/domains/video/danmaku/http.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/danmaku` | [mongo.go](../../../backend/extensions/domains/video/danmaku/mongo.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/tags` | [index_maintenance.go](../../../backend/extensions/domains/video/tags/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/tags` | [mongo.go](../../../backend/extensions/domains/video/tags/mongo.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/videos` | [asset_uses.go](../../../backend/extensions/domains/video/videos/asset_uses.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/videos` | [extension.go](../../../backend/extensions/domains/video/videos/extension.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/videos` | [extension_test.go](../../../backend/extensions/domains/video/videos/extension_test.go#L1) | 负 | 局部重构，挪到具名适配测试或转为中立契约测试 |
| `domains/video/videos` | [index_maintenance.go](../../../backend/extensions/domains/video/videos/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/videos/internal/indexstate` | [facts_test.go](../../../backend/extensions/domains/video/videos/internal/indexstate/facts_test.go#L1) | 负 | 局部重构，挪到具名适配测试或转为中立契约测试 |
| `domains/video/videos` | [native_index_worker.go](../../../backend/extensions/domains/video/videos/native_index_worker.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/videos` | [repair_intents.go](../../../backend/extensions/domains/video/videos/repair_intents.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/videos` | [repair_intents_test.go](../../../backend/extensions/domains/video/videos/repair_intents_test.go#L1) | 负 | 局部重构，挪到具名适配测试或转为中立契约测试 |
| `domains/video/videos` | [repair_maintenance.go](../../../backend/extensions/domains/video/videos/repair_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/videos` | [retention.go](../../../backend/extensions/domains/video/videos/retention.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/votes` | [http.go](../../../backend/extensions/domains/video/votes/http.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/votes` | [index_maintenance.go](../../../backend/extensions/domains/video/votes/index_maintenance.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/votes` | [mongo.go](../../../backend/extensions/domains/video/votes/mongo.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |
| `domains/video/votes` | [setup.go](../../../backend/extensions/domains/video/votes/setup.go#L1) | 负 | 局部重构，分离中立具名绑定、底层持久化注册与兼容包装 |

移除标签的收益是无标签即可证明真实依赖闭包，代价是逐叶新建或搬迁已被消费的适配入口并改写夹具；任何现场 HTTP/CLI 字节都不能靠标签分叉。
