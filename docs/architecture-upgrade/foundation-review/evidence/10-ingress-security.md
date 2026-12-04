# 批次 10　入口、密码成本、输入工作量与凭据

完整发行沿用现有五层 HTTP。会话、领域配额、上传端口和 Mongo 事务继续由原有所有者处理。本批新增可独立选择的入口策略单元及账户密码工作单元。生产默认沿用原成本与流量行为，视频封面校验返回错误时按已批准的方案拒绝签发。

| 复核主题 | 可复查的变化 |
|---|---|
| [封面签发裁决](10-cover-authorization.md) | 同一替代会话提供者返回通过和错误的冻结场景，修正前签发一次，修正后签发零次，仍返回既有校验失败 JSON。 |
| [入口、四处签发和 Cookie 来源](10-admission.md) | 请求在原超时层取得本实例的来源证明；入口在真实身份、路径权限、输入短路及相应写操作之间作裁决。四处签发跨业务共用实例配额。真实 HTTPS 与副本集另外覆盖收藏创建、历史合并、个人设置写入、资料查询刷新与清除 Cookie。[直接认证的写用例](../../../../backend/tests/compat/cookie_write_origin_test.go) |
| [账户、验证与副作用顺序](10-identity.md) | 数据库存有成本 8 的 bcrypt 摘要。隔离实例配置 9 时登录仍只读，显式改密才产生新成本；回到 8 后仍能登录。拒绝昂贵工作时不提前消费证明或发送邮件。 |
| [输入与 Mongo 查询工作量](10-input-work.md) | 在实际解析、验证、历史正则、游标与分页处观察成本。标签搜索可单独设置等待预算。已验证调用端等待期限与 MongoDB 服务端执行时限的区别。 |
| [出站账号与轮换](10-credential-rotation.md) | 五个在用集成逐个验证了凭据交接。Elasticsearch 检索和写入可分权；首次操作即使为写入，也使用检索端的发现结果及写入端自身的凭据，保证两端指向同一目标。 |

清单实测为 39 个叶、89 个选中单元、23 个有配置输入的单元、86 个不同的字面键及 1 个 SMTP 选择器。111 条路由与独立冻结表的双向差集为空，重复数为零。按 00 的排序和换行计算，路由集合 SHA-256 为 `66883e9669f27c55378770d746fc27f552d66074ba2f97284e65cee1b00de293`。minimal 保持空选集。[完整选集](../../../../backend/extensions/catalog/serverfull/profile.json) · [依赖映射](../../../../backend/extensions/catalog/serverfull/catalog_test.go) · [兼容冻结表](../../../../backend/tests/compat/route_inventory_test.go)

专项记录保存在 `backend/.cache/architecture-evidence/foundation-review/10/`。其中 `owner-tests.txt` 保留并发测试遇到 MongoDB 创建索引所需 500 MiB 磁盘余量的失败；`cookie-owner-wire.txt` 包含清理可重建 Go 缓存后，在同一专用副本集上串行重跑的结果。缓存中的演练使用合成凭据。本批未对生产部署改动来源名单、密码成本、上游身份或限额。

## 同库回切与二次校验

10 → 09 → 10 候选分别真实启动、通过就绪和受权角色检索，正常排空退出。旧成本 8 的摘要在 10 的成本 9 隔离配置下可只读登录；改密后，09 能读成本 9 并写回成本 8。再次启动 10 时，登录前后的账户 BSON 完全相同。两次旧会话均失效，角色插入仅一次。初次演练工具将创建结果按列表解码，修正断言后用同一二进制重跑通过。执行评论严格校验后，重新构建的 Windows/amd64 候选 SHA-256 为 `12d249890888e1189bcca291572d9b7e62a4ec56ed64b3b0020f6b7253fb2d90`。该候选再次通过上述 10 → 09 → 10 演练。上一候选的演练记录保存在本批缓存的 `prior-80da3108/`。

评论二次会话复核已执行严格裁决。在实际评论读取端的专项中，匿名、正常、首次拒绝及两种二次校验错误均通过。错误短路时对屏蔽规则及评论聚合的数据库访问为零。框架守卫、身份替换、配置归属和路由完整性均已有定向记录。批次 10 已接入并完成[集中验收](16-final.md)。[评论个性化过滤裁决](10-comment-visibility-decision.md) · [消费端回归](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/visibility_session_test.go)

[全景预览](../panorama.md) · [分批实施](../implementation.md) · [共同门禁](../gates.md)
