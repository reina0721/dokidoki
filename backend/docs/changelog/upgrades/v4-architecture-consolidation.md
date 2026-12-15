# 进程收敛、提权隔离与存储治理升级

## 变更

后端交付进程由 11 个收口为 6 个：`server-lite` 退役并统一至内置三引擎驱动的 `server`；`video-index-worker` 并入 `async-worker`；离线命令 `account-ops`、`data-maintenance`、`mail-delivery-ops` 与 `video-index-ops` 合并为带标准子命令（`account`、`maintenance`、`mail-delivery`、`search-index`）的 `dokidoki-ops`。头像上传会话路由 `POST /api/v1/avatars/upload-sessions` 收拢至 `domains.profiles.http`，请求与响应格式保持不变。

二次提权会话在 `user_sessions` 中显式标记 `sessionKind: "elevated"`，所有 `RequireBearerOnly` 管理接口（含存储拓扑绑定、存储池与端点写操作、在线迁移、敏感动态配置写入/回滚、密钥环轮换、RBAC 角色权限变更及商单/征稿结算）仅接受短期提权 Bearer 令牌，拒绝普通交互式登录会话伪装 Bearer；新增通行密钥二次提权端点 `POST /api/v1/auth/passkeys/elevate/{begin,finish}`。实时网关连接票据升级为 HMAC-SHA256 无状态短效签名令牌，单机未指定 `REALTIME_LISTEN_PORT` 时默认在主监听端口挂载 `/api/v1/realtime/{ws,sse}`。存储治理移除未落地的 `walStreamEnabled`/`walStreamTargetStore` 与 `blobAutoTierDays`/`blobAutoTierTarget` 配置项，接通定时自动备份周期调度与存储池软配额告警。

## 迁移

1. 升级部署编排与进程监控清单：将原 `server-lite` 切换为 `dokidoki`（`cmd/server`），移除独立 `video-index-worker` 服务单元并由 `async-worker` 统一承载，离线巡检与破冰脚本统一改为调用 `dokidoki-ops <subcommand>`。
2. 多副本或独立网关部署中，确保各节点共享同一 `CONFIG_MASTER_KEY`（或显式配置一致的 `REALTIME_TICKET_SECRET`），以便 `server` 与 `realtime-gateway` 跨进程无状态验票互通。
3. 管理控制台与自动化运维调用高危管理端点前，须先调用 `POST /api/v1/auth/elevate` 或 `POST /api/v1/auth/passkeys/elevate/{begin,finish}` 获取 `elevated` 短期令牌并通过 `Authorization: Bearer` 传递。
4. 若控制面动态配置曾写入已移除的流式 WAL 或冷归档占位字段，更新配置策略时按新版 Schema 保存即可自动清理冗余键。

## 回切与双向兼容

回切前先停止在线写入与迁移任务，确认 `control.db`、业务库与本地审计补投卷无未决跨引擎迁移租约。旧版进程不识别 `sessionKind: "elevated"` 过滤语义及 `rt1.` 前缀无状态实时票据，回切期间需使在线客户端重新建立实时连接并在回切完成后吊销活动提权令牌。若回切至拆分运维二进制的旧版本，需将运维脚本命令从 `dokidoki-ops` 还原为对应旧可执行文件名。
