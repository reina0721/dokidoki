# 动态运行时配置与特性开关（`domains.runtimeconfig`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

面向管理控制台（Console）的无直连数据库 HTTP 门面。消费第 0 象限配置控制面 [`system/controlconfig`](../../../system/controlconfig/extension.go) 提供的 `runtimecfg.admin@1` 与引擎中立拓扑编排层 [`system/storage`](../../../system/storage/extension.go) 提供的 `storage.topology@1` / `storage.manager@1`，对外暴露动态配置命名空间读写、乐观锁并发保护、`local-keys` 锁定校验、不可变历史修订回滚、确定性特性开关管理、脱敏多库拓扑巡检与实时槽位观测、在线端点探活、动态存储端点与槽位绑定编排、受控跨引擎在线数据迁移以及全集群热重载触发，并基于无锁快照贡献 `webpolicy.security-headers@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/admin/runtime-config/schemas` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 列出所有已通过 `runtimecfg.schemas@1` 注册的动态配置命名空间 Schema（含 `group`、`reloadMode`、`lockedLocal` 及内置 `security.headers`） |
| `GET /api/v1/admin/runtime-config/topology` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 巡检脱敏后的多库存储拓扑（`version`、`clusterMode`、`stores`、`bindings`、实时 `slots` 代际与排空状态）及控制面集群同步水位（`appliedSeq`、`restartRequired`、`storeId`、`driver`）；当 `storage.manager@1` 未启用时自动回退至 `storage.topology@1` |
| `POST /api/v1/admin/runtime-config/stores/probe` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 只读探活 · `admission.Guarded` 限流 | 在落库前对候选物理存储端点发起在线连通性与延迟探活，返回脱敏后的 `ProbeResult`（不落库且绝不回显凭据） |
| `PUT /api/v1/admin/runtime-config/stores/{storeId}` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 支持 `expectedVersion` 乐观锁 · `admission.Guarded` 限流 | 新增或更新命名物理存储端点，写入高敏审计 `admin.infrastructure.store.upsert`（仅记录脱敏目标）并返回最新脱敏拓扑 |
| `DELETE /api/v1/admin/runtime-config/stores/{storeId}` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 不读取请求体 · 可选查询参数 `expectedVersion` / `changeNote` · `admission.Guarded` 限流 | 删除未被任何绑定引用的非引导物理存储端点，写入高敏审计 `admin.infrastructure.store.delete` 并返回最新脱敏拓扑 |
| `POST /api/v1/admin/runtime-config/stores/{storeId}/cordon` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 幂等状态切换 · `admission.Guarded` 限流 | 手动隔离（Cordon）或恢复单物理节点读流量，从库隔离后自动无损回退至主库 |
| `PUT /api/v1/admin/runtime-config/pools/{poolId}` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 支持 `expectedVersion` 乐观锁 · `admission.Guarded` 限流 | 创建或更新虚拟自治存储池（主库 + 只读从库 + 备库 + 冷归档桶 + 双读回源桶） |
| `DELETE /api/v1/admin/runtime-config/pools/{poolId}` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 支持 `expectedVersion` 乐观锁 · `admission.Guarded` 限流 | 删除未被拓扑绑定引用的虚拟存储池 |
| `PUT /api/v1/admin/runtime-config/bindings` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 支持 `expectedVersion` 乐观锁 · `admission.Guarded` 限流 | 更新逻辑角色（含 `ratelimit`）、业务域组及扩展叶的物理存储或存储池绑定并触发热切换 |
| `POST /api/v1/admin/runtime-config/control-store/migrate` | `RequireBearerOnly` + `admin.runtimeconfig.write` | 高危直查鉴权 · `admission.Guarded` 限流 | 在线将控制面配置库迁移至远程 PostgreSQL / MongoDB 并原子更新 `<DATA_DIR>/bootstrap.json` 跨进程引导信标 |
| `GET /api/v1/admin/runtime-config/keyring` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 查看控制面主密钥环当前活跃密钥 ID、历史解密密钥列表与上次轮换时间 |
| `POST /api/v1/admin/runtime-config/keyring/rotate` | `RequireBearerOnly` + `admin.runtimeconfig.write` | 高危直查鉴权 · `admission.Guarded` 限流 | 在线零停机轮换主密钥环并重加密控制面全部敏感凭据字段 |
| `POST /api/v1/admin/runtime-config/migrations` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 作用域互斥（`stateless_ha` 自动申请控制面分布式租约锁）· `admission.Guarded` 限流 | 按扩展叶、域组或角色在线迁移数据（支持 `shadowVerify` 影子读比对与 `throttleBytesPerSec` 带宽限速） |
| `GET /api/v1/admin/runtime-config/migrations` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `?limit=50`（范围 `1..100`）· `Cache-Control: no-store` | 查询近期存储在线迁移任务列表与进度状态 |
| `GET /api/v1/admin/runtime-config/migrations/{migrationId}` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 查询单个存储迁移任务的实时状态机阶段、已复制文档数、增量追平数与校验摘要 |
| `POST /api/v1/admin/runtime-config/migrations/{migrationId}/control` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 状态机指令 · `admission.Guarded` 限流 | 对在线迁移执行暂停（`pause`）、继续（`resume`）、动态调速、取消（`cancel`）或窗口期一键回切（`rollback`） |
| `GET /api/v1/admin/runtime-config/backups/policy` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 读取全景定时快照、保留份数与系统升级前自动备份策略 |
| `PUT /api/v1/admin/runtime-config/backups/policy` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 幂等覆盖 · `admission.Guarded` 限流 | 更新全景定时备份、保留策略与升级前置快照开关 |
| `POST /api/v1/admin/runtime-config/backups` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 | 创建跨控制库、业务库与内容寻址增量对象附件的全景一致性备份快照（可选恢复演练校验） |
| `GET /api/v1/admin/runtime-config/backups` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 列出已持久化的全景备份快照清单与 SHA-256 校验摘要 |
| `POST /api/v1/admin/runtime-config/backups/{backupId}/restore` | `RequireBearerOnly` + `admin.runtimeconfig.write` | 高危直查鉴权 · `admission.Guarded` 限流 | 校验 SHA-256 完整性后恢复指定全景备份快照 |
| `POST /api/v1/admin/runtime-config/clones` | `RequireBearerOnly` + `admin.runtimeconfig.write` | 高危直查鉴权 · `admission.Guarded` 限流 | 向隔离目标库执行骨架（`skeleton`）、时间切片（`sliced`）或全量（`full`）脱敏克隆与外发通道沙箱隔离 |
| `GET /api/v1/admin/runtime-config/clones` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 查询近期环境脱敏克隆执行记录 |
| `GET /api/v1/admin/runtime-config/explorer/collections` | `RequireBearerOnly` + `admin.runtimeconfig.read` | 高危只读 · `Cache-Control: no-store` | 列出活跃持久化集合、实时文档计数与索引摘要 |
| `POST /api/v1/admin/runtime-config/explorer/query` | `RequireBearerOnly` + `admin.runtimeconfig.read` | 高危只读 · 强制敏感字段掩码 `[REDACTED]` | 在线只读检索集合记录（自动递归脱敏密码哈希、密钥、令牌与证件字段） |
| `POST /api/v1/admin/runtime-config/reload` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 幂等同步触发 · `admission.Guarded` 限流 | 强制本节点立即追平 `change_seq` 水位并向无状态集群广播唤醒信号 |
| `GET /api/v1/admin/runtime-config/{namespace}` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 读取指定命名空间的当前生效值、默认值、版本号及 Schema（敏感字段掩码为 `"********"`） |
| `PUT /api/v1/admin/runtime-config/{namespace}` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 支持 `expectedVersion` 乐观锁 · `admission.Guarded` 限流 | 按 Schema 与 `local-keys` 策略校验并更新命名空间配置，追加不可变历史修订并推送集群增量同步 |
| `GET /api/v1/admin/runtime-config/{namespace}/revisions` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 分页查询命名空间的不可变修订流水（含 `update` 与 `rollback` 动作） |
| `POST /api/v1/admin/runtime-config/{namespace}/rollback` | `RequirePermission` + `admin.runtimeconfig.write`（Cookie 写校验 `Origin`） | 非幂等追加回滚修订 · `admission.Guarded` 限流 | 将指定命名空间恢复到历史修订 `targetVersion`，生成带 `restoredFrom` 的新版本号 |
| `GET /api/v1/admin/feature-flags` | `RequirePermission` + `admin.featureflags.read` | 只读 · `Cache-Control: no-store` | 分页查询全站特性开关定义与定向灰度规则 |
| `POST /api/v1/admin/feature-flags` | `RequirePermission` + `admin.featureflags.write`（Cookie 写校验 `Origin`） | 非幂等 · `admission.Guarded` 限流 | 创建新的特性开关并初始化版本 `1` |
| `PATCH /api/v1/admin/feature-flags/{key}` | `RequirePermission` + `admin.featureflags.write`（Cookie 写校验 `Origin`） | 局部幂等更新 · `admission.Guarded` 限流 | 按需修改开关总闸、比例灰度、白名单/黑名单 `uid`、角色列表或实验 `variant` |
| `DELETE /api/v1/admin/feature-flags/{key}` | `RequirePermission` + `admin.featureflags.write`（Cookie 写校验 `Origin`） | 非幂等（重复删除返回 `404`）· `admission.Guarded` 限流 | 删除指定特性开关并写入不可变删除审计与修订 |
| `POST /api/v1/admin/feature-flags/{key}/kill-switch` | `RequirePermission` + `admin.featureflags.write`（Cookie 写校验 `Origin`） | 幂等状态切换 · `admission.Guarded` 限流 | 紧急开启或解除单开关熔断总闸（`killSwitch`），不破坏原灰度配置参数 |
| `GET /api/v1/feature-flags/evaluate` | `Optional`（支持匿名访客、Cookie、Bearer） | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 为当前调用主体批量评估至多 `50` 个特性开关的最终命中状态与原因码 |
| `GET /api/v1/setup/topology` | 仅未初始化期放行（`accounts.setup-state@1`） | 只读 · 初始化完成后永久返回 `409` | 首次启动向导读取默认 4 库 SQLite 隔离拓扑快照（脱敏） |
| `POST /api/v1/setup/probe` | 仅未初始化期放行（校验 `Origin`） | 只读探活 · `admission.Register` 限流 · 初始化完成后永久返回 `409` | 首次启动向导在线探测候选 SQLite/PostgreSQL/MongoDB/Redis/S3/NATS 连通性 |
| `POST /api/v1/setup/topology` | 仅未初始化期放行（校验 `Origin`） | 幂等热切 · `admission.Register` 限流 · 初始化完成后永久返回 `409` | 首次启动向导登记自定义存储端点并触发 `EpochPool` 无停机热切换 |

## 能力详解与调用示例

### 动态配置命名空间读写、敏感掩码保留与历史回滚

- **标识符与 Schema 强类型校验**：
  - `{namespace}` 必须为以小写字母开头的点分小写标识符（`1–64` 字符，无连续点号或尾随点号，如 `security.headers`、`oembed`、`auditquery`、`analytics`）；
  - `PUT /api/v1/admin/runtime-config/{namespace}` 提交的 `values` 仅接受该命名空间 Schema 已声明的字段键，且严格校验 `bool`、`int`、`float`、`string`（含 `enum`）、`duration`（Go `time.ParseDuration` 语法，如 `"30s"`、`"5m"`）、`string_list` 与 `json` 类型及 `[min, max]` 边界；`changeNote` 上限为 `300` 个 Unicode 字符。
- **敏感字段哨兵保留语义**：
  - Schema 中标记 `sensitive: true` 的非空字段在 `GET` 与 `revisions` 响应中一律脱敏为 `"********"`；
  - 管理台表单局部编辑其他字段重新执行 `PUT` 时，若某敏感字段原样回传 `"********"`，服务端自动保留数据库中已持久化的真实旧值，不会将字面星号覆写入库。
- **乐观锁并发控制与 `local-keys` 写入拦截**：
  - `PUT /api/v1/admin/runtime-config/{namespace}` 支持可选字段 `expectedVersion`；当持久化版本与预期不一致时返回 `409 Conflict`（`runtimeconfig.version_conflict`），防止多管理员并发编辑互相静默覆盖；
  - 若某配置键在 Tier 0 启动配置（`CONFIG_FILE` 的 `config.local-keys` 或 `CONFIG_LOCAL_KEYS`）中被声明为本地锁定，该字段在 Schema 中显示 `lockedLocal: true`，且控制台尝试修改时返回 `409 Conflict`（`runtimeconfig.field_locked_local`）。
- **不可变追加式回滚与集群水位同步**：
  - `POST /api/v1/admin/runtime-config/{namespace}/rollback` 不会抹除历史版本，而是读取 `targetVersion` 的快照作为新版本（`version = current + 1`、`action = "rollback"`、`restoredFrom = targetVersion`）写入控制面并推进单调 `change_seq`；
  - `GET /api/v1/admin/runtime-config/topology` 返回脱敏后的物理库与槽位绑定视图以及当前节点 `appliedSeq`；`POST /api/v1/admin/runtime-config/reload` 清空本机配置及开关缓存并重读全部已订阅命名空间，即便没有新事件也会刷新。成功后广播唤醒其他节点。订阅应用失败时返回 `503`，失败批次不推进 `appliedSeq`，后续同步会重试。

请求示例（更新内置响应安全头策略）：

```http
PUT /api/v1/admin/runtime-config/security.headers HTTP/1.1
Authorization: Bearer <admin-token>
Content-Type: application/json

{
  "values": {
    "enabled": true,
    "frameOptions": "DENY",
    "referrerPolicy": "strict-origin-when-cross-origin"
  },
  "changeNote": "收紧全站 iframe 嵌入防护"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "namespace": "security.headers",
    "version": 3,
    "values": {
      "enabled": true,
      "frameOptions": "DENY",
      "hsts": "max-age=31536000; includeSubDomains",
      "permissionsPolicy": "camera=(), microphone=(), geolocation=()",
      "referrerPolicy": "strict-origin-when-cross-origin"
    },
    "defaults": {
      "enabled": true,
      "frameOptions": "SAMEORIGIN",
      "hsts": "max-age=31536000; includeSubDomains",
      "permissionsPolicy": "camera=(), microphone=(), geolocation=()",
      "referrerPolicy": "strict-origin-when-cross-origin"
    },
    "schema": {
      "namespace": "security.headers",
      "owner": "domains.runtimeconfig",
      "fields": [
        {"key": "enabled", "type": "bool", "default": true, "hotReload": true, "descriptionKey": "security.headers.enabled"}
      ]
    },
    "updatedBy": "01940010-1a2b-7000-8000-000000000001",
    "changeNote": "收紧全站 iframe 嵌入防护",
    "updatedAt": "2026-12-07T14:20:00Z"
  }
}
```

### 特性开关确定性求值优先级与紧急熔断

- **六级确定性判定序（`EvaluateFlag`）**：
  客户端或业务域评估单个开关 `{key}`（小写字母开头，仅含 `a-z0-9._-` 且不以 `.` 结尾，最长 `64` 字符）时，严格按以下短路优先级顺序求值并返回对应 `reason`：
  1. **紧急熔断（`killSwitch == true`）**：无条件返回 `enabled: false, killSwitched: true, reason: "kill_switch"`（优先级高于一切白名单）；
  2. **主开关关闭（`enabled == false`）**：返回 `enabled: false, reason: "disabled"`（即使调用者在 `allowUids` 中也不会放行）；
  3. **显式黑名单（`denyUids`）**：已登录用户的公开 `uid` 命中 `denyUids` → `enabled: false, reason: "deny_uid"`；
  4. **显式白名单（`allowUids`）**：公开 `uid` 命中 `allowUids` → `enabled: true, reason: "allow_uid"`（携带 `variant`）；
  5. **角色定向（`allowRoles`）**：当前主体任一角色命中 `allowRoles` → `enabled: true, reason: "allow_role"`；
  6. **百分比分桶（`rolloutPercent`）**：`<= 0` 返回 `"rollout_zero"`；`>= 100` 返回 `"rollout_full"`（匿名访客亦可命中 `100%` 全量开关）；`1..99` 区间对已登录主体按 `FNV-1a 64-bit("<flagKey>:acc:<accountId>") mod 100 < rolloutPercent` 计算确定性哈希分桶（`"rollout_hit"` / `"rollout_miss"`），而无身份的匿名请求在 `1..99` 部分灰度下固定返回 `enabled: false, reason: "anonymous_excluded"`。
- **`PATCH` 局部更新与一键熔断**：
  - `PATCH /api/v1/admin/feature-flags/{key}` 中未携带的字段保持原值；若需清空 `allowUids` / `denyUids` / `allowRoles`，显式传空数组 `[]`；
  - 线上故障应急止血直接调用 `POST /api/v1/admin/feature-flags/{key}/kill-switch` 传 `{"active": true, "reason": "..."}`，无需把 `rolloutPercent` 改写为 `0`，故障排除后传 `{"active": false}` 即可按原灰度比例恢复。

请求示例（前端批量评估特性开关）：

```http
GET /api/v1/feature-flags/evaluate?keys=web.player_av1,community.danmaku_v2 HTTP/1.1
Cookie: dokidoki_session=<opaque-session>
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "flags": {
      "web.player_av1": {
        "key": "web.player_av1",
        "enabled": true,
        "reason": "rollout_hit",
        "variant": "hw-decode"
      },
      "community.danmaku_v2": {
        "key": "community.danmaku_v2",
        "enabled": false,
        "reason": "kill_switch",
        "killSwitched": true
      }
    }
  }
}
```

### 动态存储基础设施编排与在线跨引擎迁移

当发行选集提供可选能力 `storage.manager@1` 时，控制台可执行多库端点的在线探活、热注册、槽位绑定切换与受控跨引擎迁移；未装配 `storage.manager@1` 时，写/探活/迁移端点统一返回 `503 Service Unavailable`（`runtimeconfig.infrastructure_manager_unavailable`），`GET /api/v1/admin/runtime-config/topology` 自动降级读取只读 `storage.topology@1`。

- **标准编排时序**：
  1. **拉取拓扑基线**：调用 `GET /api/v1/admin/runtime-config/topology` 读取当前 `topology.version`、`stores`（含 `hasSecret`、`usedBy` 与脱敏 `target`）、`bindings` 以及各动态槽位实时 `slots`（`activeGeneration`、`drainingGenerations`）；
  2. **在线探活验证**：调用 `POST /api/v1/admin/runtime-config/stores/probe` 测试新存储端点的可达性与延迟；响应会对 `error` 与 `details` 执行二次凭据脱敏，不回显口令、私钥或 URI 认证段；
  3. **登记或更新物理端点**：调用 `PUT /api/v1/admin/runtime-config/stores/{storeId}`（`storeId` 须匹配 `^[a-z][a-z0-9_-]{1,47}$`）并携带 `expectedVersion` 乐观锁；Tier-0 引导配置库不可经由控制台修改或删除（返回 `403 runtimeconfig.bootstrap_store_locked`）；
  4. **受控迁移与绑定切换**：
     - 对空槽位或无需保留历史数据的绑定变更，调用 `PUT /api/v1/admin/runtime-config/bindings` 直接生效；若源存储已存在持久化数据且未声明 `forceNonEmpty: true`，服务端返回 `409 Conflict`（`runtimeconfig.migration_required`）；
     - 单进程部署保留历史数据时，调用 `POST /api/v1/admin/runtime-config/migrations` 按 `scopeKind`（`extension` / `group` / `role`）执行在线复制、冻结写入、增量同步、校验和切流，随后查询 `GET /api/v1/admin/runtime-config/migrations/{migrationId}` 或 `GET /api/v1/admin/runtime-config/migrations?limit=50` 观测进度；
  5. **下线旧端点**：确认目标端点在 `topology.stores[].usedBy` 中不再被任何绑定引用后，调用 `DELETE /api/v1/admin/runtime-config/stores/{storeId}?expectedVersion=<v>&changeNote=<note>` 删除（`DELETE` 不读取请求体）。
- `copyOnly: true` 复制记录并恢复序列下限，保留目标独有的记录。同键内容可能被覆盖。此模式不冻结写入、不清理差异、不切换绑定，不能作为已完成全量校验的凭据。
- 绑定变更先打开或复用目标连接，验证可用性并准备集合、索引与初始化数据。任一数据槽位预热失败时返回 `503 runtimeconfig.service_unavailable`，保留原绑定和连接池。写入控制库后若本机同步报错，已提交版本仍生效。重试前可读取 `GET .../topology` 核对版本和 `slots`。
- `system.topology` 由存储专用接口管理。通用配置写入与版本回滚均返回 `409 runtimeconfig.topology_managed`。
- **无状态集群安全护栏**：在 `clusterMode: "stateless_ha"` 下，任何尝试将 `embedded_local` 存储端点登记或绑定到共享槽位的操作均返回 `422 Unprocessable Entity`（`runtimeconfig.cluster_local_store_forbidden`）。集群缺少跨进程写冻结，所有在线迁移请求（含 `copyOnly`）均返回 `409 runtimeconfig.migration_cluster_unsafe`。
- **高敏操作审计**：端点写入（`admin.infrastructure.store.upsert`，目标经脱敏摘要处理）、端点删除（`admin.infrastructure.store.delete`）、绑定更新（`admin.infrastructure.bindings.update`）与迁移启动（`admin.infrastructure.migration.start`）均在成功、拒绝与故障路径写入不可变审计事件。

请求示例（在线探活并登记新的 PostgreSQL 物理端点）：

```http
POST /api/v1/admin/runtime-config/stores/probe HTTP/1.1
Authorization: Bearer <admin-token>
Content-Type: application/json

{
  "driver": "postgresql",
  "uri": "postgres://dokidoki:<secret>@pg-primary.internal:5432/dokidoki?sslmode=require",
  "timeout": "5s"
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "driver": "postgresql",
    "kind": "relational",
    "reachable": true,
    "latencyMs": 6,
    "details": {
      "serverVersion": "16.4"
    }
  }
}
```

请求示例（启动单业务域在线迁移）：

```http
POST /api/v1/admin/runtime-config/migrations HTTP/1.1
Authorization: Bearer <admin-token>
Content-Type: application/json

{
  "scopeKind": "extension",
  "target": "domains.accounts",
  "targetStoreId": "pg_primary",
  "copyOnly": false
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "id": "mig_01940010a2b3",
    "scopeKind": "extension",
    "target": "domains.accounts",
    "sourceStoreId": "default_doc",
    "targetStoreId": "pg_primary",
    "state": "completed",
    "totalCollections": 4,
    "completedCollections": 4,
    "copiedDocuments": 1280,
    "verifiedChecksum": "sha256:9a4f2c...",
    "actorAccountId": "01940010-1a2b-7000-8000-000000000001",
    "startedAt": 1765160400000,
    "updatedAt": 1765160412000,
    "completedAt": 1765160412000
  }
}
```

## 错误示范与排障

### 在 `enabled: false` 状态下配置 `allowUids` 期望内部测试人员命中白名单

- **错误写法**：创建开关时设置 `{"key": "new.checkout", "enabled": false, "allowUids": [10001]}`，导致 `UID 10001` 调用 `/api/v1/feature-flags/evaluate?keys=new.checkout` 始终得到 `enabled: false, reason: "disabled"`。
- **原因与正确写法**：`enabled` 是位于白名单之前的总开关。仅面向内部白名单灰度测试时，应设置 `"enabled": true`、`"rolloutPercent": 0`、`"allowUids": [10001]`，此时外部用户落入 `rollout_zero` 关闭，而白名单 `UID 10001` 正常命中 `allow_uid`。

### 向 `PUT /api/v1/admin/runtime-config/{namespace}` 提交未在 Schema 注册的键或类型不匹配

- **错误写法**：
  ```json
  {
    "values": {
      "enabled": "true",
      "unknownToggle": 1
    }
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "runtimeconfig.invalid_values",
      "message": "One or more configuration values violate the namespace schema.",
      "details": [
        {"field": "values.enabled", "code": "validation.invalid_type", "message": "validation.invalid_type"},
        {"field": "values.unknownToggle", "code": "validation.unknown_field", "message": "validation.unknown_field"}
      ],
      "requestId": "8b12a0f49c314e00b2114f920d1a6c44"
    }
  }
  ```
- **原因与正确写法**：服务端拒绝任何未在 `GET /api/v1/admin/runtime-config/schemas` 声明的动态键以及字符串化的布尔/数值。提交前应以该命名空间返回的 `schema.fields` 驱动表单序列化。

### 单次 `evaluate` 传入超过 50 个特性开关 Key

- **错误写法**：客户端将全站上百个历史开关拼接到单次 `GET /api/v1/feature-flags/evaluate?keys=k1,k2,...,k60`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "runtimeconfig.too_many_keys",
      "message": "At most 50 feature flag keys may be evaluated per request.",
      "params": {
        "max": 50
      },
      "requestId": "8b12a0f49c314e00b2114f920d1a6c44"
    }
  }
  ```
- **原因与正确写法**：单次去重后的开关数量上限为 `50` 个；前端按当前路由视图实际依赖的活跃开关列表按需请求，并定期清理已全量固化下线的旧开关。

### 并发修改携带过期 `expectedVersion` 或修改本地锁定字段

- **错误写法**：两名管理员先后打开同一命名空间（均为 `version: 3`），第二名管理员提交 `{"expectedVersion": 3, "values": {...}}`；或尝试在 Console 中修改被 `local-keys` 锁定的字段。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "runtimeconfig.version_conflict",
      "message": "Configuration version conflict; reload the latest version and retry.",
      "requestId": "8b12a0f49c314e00b2114f920d1a6c44"
    }
  }
  ```
  当触碰本地锁定字段时，错误码为 `runtimeconfig.field_locked_local`（`409 Conflict`）。
- **原因与正确写法**：遇到 `runtimeconfig.version_conflict` 时重新拉取 `GET /api/v1/admin/runtime-config/{namespace}` 合并最新值后再提交；被 `local-keys` 锁定的字段应仅通过节点本地启动配置（TOML / 环境变量）变更，Console 端根据 `schema.fields[].lockedLocal` 渲染为只读态。

### 修改或删除 Tier-0 引导配置库、删除仍在使用的端点或跳过非空库迁移

- **错误写法 1（修改或删除引导配置库）**：调用 `PUT /api/v1/admin/runtime-config/stores/control_local` 或 `DELETE /api/v1/admin/runtime-config/stores/control_local`。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "runtimeconfig.bootstrap_store_locked",
      "message": "The Tier-0 bootstrap configuration store cannot be modified, replaced, or deleted from the runtime console.",
      "requestId": "8b12a0f49c314e00b2114f920d1a6c44"
    }
  }
  ```
- **错误写法 2（直接切换非空源库的绑定）**：在未执行迁移的情况下提交 `PUT /api/v1/admin/runtime-config/bindings` 切换已存有业务数据的槽位，且未设置 `forceNonEmpty: true`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "runtimeconfig.migration_required",
      "message": "Target binding change requires a controlled live migration because the current source store contains persisted data.",
      "requestId": "8b12a0f49c314e00b2114f920d1a6c44"
    }
  }
  ```
- **错误写法 3（在 `stateless_ha` 集群绑定本地文件库，或删除仍被引用的端点）**：在 `stateless_ha` 模式下提交 `locality: "embedded_local"` 端点返回 `422 runtimeconfig.cluster_local_store_forbidden`；对仍在 `usedBy` 中的端点调用 `DELETE` 返回 `409 runtimeconfig.store_in_use`。
- **原因与正确写法**：Tier-0 `config` 存储库仅能通过本地启动配置调整；切换含存量数据的槽位应先经 `POST /api/v1/admin/runtime-config/migrations` 完成复制校验切流（或在明确允许清空指向时传 `forceNonEmpty: true`）；删除端点前先更新绑定解除全部引用。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `runtimeconfig.bootstrap_store_locked` | `403` | 尝试修改、替换或删除 Tier-0 引导配置存储库 | 在控制台将引导配置库标记为受保护只读项 |
| `runtimeconfig.origin_denied` | `403` | 首次初始化探活或拓扑写请求未通过同源 `Origin` 校验 | 确保浏览器端携带受信任站点 `Origin` 请求头 |
| `runtimeconfig.namespace_not_found` | `404` | `{namespace}` 未被任何启用中的扩展叶注册 | 先调用 `GET .../schemas` 获取当前选集已注册的命名空间列表 |
| `runtimeconfig.revision_not_found` | `404` | 回滚指定的 `targetVersion` 在该命名空间历史中不存在 | 刷新 `GET .../{namespace}/revisions` 列表后重新选择目标版本 |
| `runtimeconfig.flag_not_found` | `404` | `PATCH`、`DELETE` 或 `kill-switch` 指定的特性开关 `{key}` 不存在 | 刷新开关列表，确认该开关未被其他管理员删除 |
| `runtimeconfig.store_not_found` | `404` / `422` | `DELETE .../stores/{storeId}` 目标不存在（`404`），或 `PUT .../bindings` / `POST .../migrations` 引用未登记的存储端点（`422`） | 刷新 `GET .../topology` 核对已登记的 `storeId` |
| `runtimeconfig.migration_not_found` | `404` | `GET .../migrations/{migrationId}` 指定的迁移任务不存在 | 刷新 `GET .../migrations` 任务列表 |
| `runtimeconfig.backup_not_found` | `404` | `POST .../backups/{backupId}/restore` 指定的全景备份快照不存在 | 刷新 `GET .../backups` 快照列表核对 `backupId` |
| `runtimeconfig.field_locked_local` | `409` | `PUT /api/v1/admin/runtime-config/{namespace}` 试图修改被 Tier 0 `local-keys` 锁定的配置键 | 将 `lockedLocal: true` 字段展示为只读，提示运维修改本地启动配置 |
| `runtimeconfig.version_conflict` | `409` | `PUT` 命名空间、端点/绑定更新或 `DELETE` 端点传入的 `expectedVersion` 与控制面当前版本不匹配 | 重新拉取最新配置或拓扑版本号，解决差异后重试 |
| `runtimeconfig.flag_already_exists` | `409` | `POST /api/v1/admin/feature-flags` 提交的 `key` 已存在 | 改用 `PATCH /api/v1/admin/feature-flags/{key}` 更新既有开关 |
| `runtimeconfig.store_in_use` | `409` | `DELETE .../stores/{storeId}` 目标端点仍被当前拓扑绑定引用 | 先经 `PUT .../bindings` 或在线迁移解绑全部槽位后再删除 |
| `runtimeconfig.migration_required` | `409` | `PUT .../bindings` 试图在未迁移的情况下切换非空源库的绑定且未传 `forceNonEmpty: true` | 引导管理员先调用 `POST .../migrations` 执行在线迁移，或二次确认后显式传 `forceNonEmpty: true` |
| `runtimeconfig.migration_conflict` | `409` | 存储变更正在执行 | 待变更完成后刷新拓扑并重试 |
| `runtimeconfig.migration_cluster_unsafe` | `409` | 在 `stateless_ha` 集群发起在线迁移或仅复制任务 | 停止其他写入进程，在单进程维护窗口迁移 |
| `runtimeconfig.topology_managed` | `409` | 通用接口写入或回滚 `system.topology` | 改用端点、绑定或迁移接口 |
| `runtimeconfig.setup_already_initialized` | `409` | 站点已完成首个超级管理员初始化后继续调用 `/api/v1/setup/*` 首次配置接口 | 改用登录后高危提权的 `/api/v1/admin/runtime-config/*` 接口维护拓扑 |
| `runtimeconfig.cluster_local_store_forbidden` | `422` | `stateless_ha` 集群模式下尝试登记或绑定嵌入式本地存储端点 | 改为配置网络共享型存储（如 PostgreSQL、MongoDB、S3、Redis） |
| `runtimeconfig.invalid_topology` | `422` | `storeId` 格式非法、端点驱动/连接地址/超时参数不合法、拓扑不变量违例或引擎类型不兼容（见 `error.details`） | 按 `error.details` 逐字段修正端点或绑定输入 |
| `runtimeconfig.invalid_migration` | `422` | 迁移 `scopeKind`、`target`、`targetStoreId`、`migrationId` 格式非法或 `limit` 超出 `[1, 100]` | 修正迁移目标参数与查询上限后重试 |
| `runtimeconfig.invalid_clone` | `422` | 脱敏克隆目标端点配置、`mode`（`skeleton`/`sliced`/`full`）或采样参数非法 | 按返回错误修正克隆模式、采样比例与目标库连接信息 |
| `runtimeconfig.invalid_explorer` | `422` | 在线数据浏览器集合名称缺失、过滤条件非法或单页条数超出受控上限 | 从集合列表选择有效集合并收敛过滤与分页参数 |
| `runtimeconfig.invalid_namespace` | `422` | `{namespace}` 为空、超 64 字符、含大写字母或连续/首尾非法点号 | 使用合法的小写点分命名空间标识符 |
| `runtimeconfig.invalid_values` | `422` | `values` 缺失、包含未知字段、违反字段类型/枚举/上下界，或 `changeNote` 超过 300 字符（见 `error.details`） | 按 `error.details` 逐字段高亮提示管理员修正输入 |
| `runtimeconfig.invalid_rollback` | `422` | `targetVersion < 1` | 传入大于等于 `1` 的有效历史修订号 |
| `runtimeconfig.invalid_flag` | `422` | 开关 `key` 格式非法、`rolloutPercent` 超出 `[0, 100]`、`description` 超 500 字符或 `variant` 超 64 字符 | 按字段校验约束修正表单内容 |
| `runtimeconfig.invalid_pagination` | `422` | `page < 1` 或 `pageSize` 超出 `[1, 100]` | 重置为默认分页 `page=1&pageSize=20` |
| `runtimeconfig.too_many_keys` | `422` | `/api/v1/feature-flags/evaluate` 去重后的 `keys` 超过 `50` 个（`params.max` 回传上限） | 拆分为不超过 `50` 个 Key 的批次按需查询 |
| `runtimeconfig.rate_limited` | `429` | 触发管理写 `Guarded` 或公开评估 `Lookup` 速率限制（附 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `runtimeconfig.infrastructure_manager_unavailable` | `503` | 当前部署未装配可选能力 `storage.manager@1` | 将控制台基础设施写操作切换为只读展示态 |
| `runtimeconfig.governance_unavailable` | `503` | 当前部署未装配可选存储治理能力 `storage.governance@1` | 将存储池、全景备份、脱敏克隆与数据浏览切换为只读态 |
| `runtimeconfig.service_unavailable` | `503` | 配置控制面或存储编排底层暂不可用 | 保留本地表单编辑态并提示稍后重试 |
