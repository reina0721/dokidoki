# 动态运行时配置与特性开关（`domains.runtimeconfig`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

面向管理控制台（Console）的无直连数据库 HTTP 门面。消费第 0 象限配置控制面 [`system/controlconfig`](../../../system/controlconfig/extension.go) 提供的 `runtimecfg.admin@1` 与引擎中立拓扑路由 [`system/storage`](../../../system/storage/extension.go) 提供的 `storage.topology@1`，对外暴露强 Schema 约束的动态配置读写、乐观锁并发保护、`local-keys` 锁定校验、不可变历史修订回滚、确定性特性开关管理、脱敏多库拓扑巡检与全集群热重载触发，并基于无锁快照贡献 `webpolicy.security-headers@1`。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/admin/runtime-config/schemas` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 列出所有已通过 `runtimecfg.schemas@1` 注册的动态配置命名空间 Schema（含 `group`、`reloadMode`、`lockedLocal` 及内置 `security.headers`） |
| `GET /api/v1/admin/runtime-config/topology` | `RequirePermission` + `admin.runtimeconfig.read` | 只读 · `Cache-Control: no-store` | 巡检脱敏后的多库存储拓扑（`clusterMode`、`stores`、`bindings`）及控制面集群同步水位（`appliedSeq`、`restartRequired`、`storeId`、`driver`） |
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
| `GET /api/v1/feature-flags/evaluate` | `Optional`（支持匿名访客、Cookie、Bearer 或 PAT） | 只读 · `admission.Lookup` 限流 · `Cache-Control: no-store` | 为当前调用主体批量评估至多 `50` 个特性开关的最终命中状态与原因码 |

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
  - `GET /api/v1/admin/runtime-config/topology` 返回脱敏后的物理库与槽位绑定视图以及当前节点 `appliedSeq`；`POST /api/v1/admin/runtime-config/reload` 立即执行本地 `SyncNow` 并触发集群唤醒广播。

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

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `runtimeconfig.namespace_not_found` | `404` | `{namespace}` 未被任何启用中的扩展叶注册 | 先调用 `GET .../schemas` 获取当前选集已注册的命名空间列表 |
| `runtimeconfig.revision_not_found` | `404` | 回滚指定的 `targetVersion` 在该命名空间历史中不存在 | 刷新 `GET .../{namespace}/revisions` 列表后重新选择目标版本 |
| `runtimeconfig.flag_not_found` | `404` | `PATCH`、`DELETE` 或 `kill-switch` 指定的特性开关 `{key}` 不存在 | 刷新开关列表，确认该开关未被其他管理员删除 |
| `runtimeconfig.field_locked_local` | `409` | `PUT /api/v1/admin/runtime-config/{namespace}` 试图修改被 Tier 0 `local-keys` 锁定的配置键 | 将 `lockedLocal: true` 字段展示为只读，提示运维修改本地启动配置 |
| `runtimeconfig.version_conflict` | `409` | `PUT /api/v1/admin/runtime-config/{namespace}` 传入的 `expectedVersion` 与控制面当前版本不匹配 | 重新拉取最新配置与版本号，解决差异后重试 |
| `runtimeconfig.flag_already_exists` | `409` | `POST /api/v1/admin/feature-flags` 提交的 `key` 已存在 | 改用 `PATCH /api/v1/admin/feature-flags/{key}` 更新既有开关 |
| `runtimeconfig.invalid_namespace` | `422` | `{namespace}` 为空、超 64 字符、含大写字母或连续/首尾非法点号 | 使用合法的小写点分命名空间标识符 |
| `runtimeconfig.invalid_values` | `422` | `values` 缺失、包含未知字段、违反字段类型/枚举/上下界，或 `changeNote` 超过 300 字符（见 `error.details`） | 按 `error.details` 逐字段高亮提示管理员修正输入 |
| `runtimeconfig.invalid_rollback` | `422` | `targetVersion < 1` | 传入大于等于 `1` 的有效历史修订号 |
| `runtimeconfig.invalid_flag` | `422` | 开关 `key` 格式非法、`rolloutPercent` 超出 `[0, 100]`、`description` 超 500 字符或 `variant` 超 64 字符 | 按字段校验约束修正表单内容 |
| `runtimeconfig.invalid_pagination` | `422` | `page < 1` 或 `pageSize` 超出 `[1, 100]` | 重置为默认分页 `page=1&pageSize=20` |
| `runtimeconfig.too_many_keys` | `422` | `/api/v1/feature-flags/evaluate` 去重后的 `keys` 超过 `50` 个（`params.max` 回传上限） | 拆分为不超过 `50` 个 Key 的批次按需查询 |
| `runtimeconfig.rate_limited` | `429` | 触发管理写 `Guarded` 或公开评估 `Lookup` 速率限制（附 `Retry-After` 头） | 按 `Retry-After` 秒数延迟重试 |
| `runtimeconfig.service_unavailable` | `503` | 配置持久化存储暂不可用 | 保留本地表单编辑态并提示稍后重试 |
