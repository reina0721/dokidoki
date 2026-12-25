# 角色与权限控制（`domains.rbac`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理全站逻辑权限码字典、角色定义、角色权限绑定与用户角色授予，所有权限、角色与用户角色写操作均强制经由 `RequireBearerOnly`（`Bearer-Only` 高敏二次提权隔离通道）执行，并向 `sessionguard` 注入常规 L1 缓存权限核验（`sessionguard.permission-check`）与高敏直查主库权限核验（`sessionguard.direct-permission-check`）。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/me/permissions` | `RequireSession`（交互式会话 Cookie 或会话 Bearer，拒收 `dk_pat_` PAT） | 只读 · `Cache-Control: no-store` | 查询当前登录账号生效角色名及展开、去重并排序后的逻辑权限码全集，供控制台按权限渲染导航与操作按钮 |
| `GET /api/v1/admin/rbac/permissions` | `RequirePermission` + `admin.rbac.permissions.read` | 只读 · `Cache-Control: no-store` | 按关键字与分类筛选并分页查询逻辑权限码字典，实时聚合计算 `assigned` 是否已被角色引用 |
| `POST /api/v1/admin/rbac/permissions` | `RequireBearerOnly` + `admin.rbac.permissions.write`（`Bearer-Only` 提权会话直查主库） | 非幂等 · 写审计 `rbac.permission.create` | 注册新的点分逻辑权限码 |
| `DELETE /api/v1/admin/rbac/permissions/{permissionId}` | `RequireBearerOnly` + `admin.rbac.permissions.write`（`Bearer-Only` 提权会话直查主库） | 非幂等（重复删除返回 `404`）· 写审计 `rbac.permission.delete` | 按 `UUIDv7` 删除未被任何角色绑定的逻辑权限码 |
| `GET /api/v1/admin/rbac/roles` | `RequirePermission` + `admin.rbac.roles.read` | 只读 · `Cache-Control: no-store` | 按关键字与分类筛选并分页查询角色及其绑定的权限码列表与持有账号数（`holderCount`） |
| `POST /api/v1/admin/rbac/roles` | `RequireBearerOnly` + `admin.rbac.roles.write`（`Bearer-Only` 提权会话直查主库） | 非幂等 · 写审计 `rbac.role.create` | 创建新角色（初始 `permissions` 为空数组） |
| `PATCH /api/v1/admin/rbac/roles/{roleId}` | `RequireBearerOnly` + `admin.rbac.roles.write`（`Bearer-Only` 提权会话直查主库） | 幂等 · 写审计 `rbac.role.update` | 按 `UUIDv7` 更新角色的分类、徽标颜色与描述元数据 |
| `DELETE /api/v1/admin/rbac/roles/{roleId}` | `RequireBearerOnly` + `admin.rbac.roles.write`（`Bearer-Only` 提权会话直查主库） | 非幂等（重复删除返回 `404`）· 写审计 `rbac.role.delete` | 按 `UUIDv7` 删除指定角色并清空全站权限缓存 |
| `GET /api/v1/admin/rbac/roles/{roleId}/users` | `RequirePermission` + `admin.rbac.users.read` | 只读 · `Cache-Control: no-store` | 分页查询当前持有指定 RBAC 角色的用户账号清单 |
| `PUT /api/v1/admin/rbac/roles/{roleId}/permissions` | `RequireBearerOnly` + `admin.rbac.roles.write`（`Bearer-Only` 提权会话直查主库） | 幂等全量替换 · 写审计 `rbac.role.permissions.set` | 在单事务内锁定校验权限码存在性并全量替换角色的权限集合 |
| `GET /api/v1/admin/users/{uid}/roles` | `RequirePermission` + `admin.rbac.users.read` | 只读 · `Cache-Control: no-store` | 按公开正整数 `uid` 查询账号当前角色名列表与完整角色详情 |
| `PUT /api/v1/admin/users/{uid}/roles` | `RequireBearerOnly` + `admin.rbac.users.write`（`Bearer-Only` 提权会话直查主库） | 幂等全量替换 · 写审计 `rbac.user.roles.set` | 校验目标角色存在性后调用 `accounts.roles` 原子替换用户角色，发生角色撤权时即时吊销该账号全部活跃会话 |

## 能力详解与调用示例

### 控制台自查生效权限（`GET /api/v1/me/permissions`）

- 普通审核员或受限运营账号不具备 `admin.rbac.users.read` 权限，无法调用 `/api/v1/admin/users/{uid}/roles`；登录后直接调用 `GET /api/v1/me/permissions` 即可获取自身全部生效角色名与去重排序后的 `permissions` 数组。
- 响应强制携带 `Cache-Control: no-store`；携带 `dk_pat_` 个人访问令牌调用会被 `sessionguard` 拦截并返回 `403 auth.scope_forbidden`。

### 权限码、角色与绑定生命周期

- **零配置幂等目录自举**：生产组装路径启用自动自举；当空库首次查询权限/角色或分配用户角色时，幂等写入全站 63 项 `admin.*` 权限码与 4 个系统基础角色（`super_admin`、`admin`、`moderator`、`user`），仅在文档缺失时通过 `SetOnInsert` 写入，不覆盖后续运维自定义变更。
- **调用时序与寻址约定**：
  0. 所有 6 条 RBAC 写接口均受 `RequireBearerOnly` 保护，调用前须先经 `POST /api/v1/auth/elevate` 或 `POST /api/v1/auth/passkeys/elevate/{begin,finish}` 获取 `15` 分钟短期提权 `bearerToken`（不接受浏览器 Cookie 或常规 `30` 天登录会话令牌）；
  1. 先调用 `POST /api/v1/admin/rbac/permissions` 注册逻辑权限码，`code` 须匹配 `^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$`（全小写字母、数字或下划线组成的至少两段点分标识符，如 `admin.badges.write`）；可选 `color` 须匹配 6 位十六进制颜色 `#RRGGBB`；
  2. 调用 `POST /api/v1/admin/rbac/roles` 创建角色，记录响应中的 `roleId`（`UUIDv7`）与唯一 `name`；
  3. 调用 `PUT /api/v1/admin/rbac/roles/{roleId}/permissions` 传入目标权限码全集（服务端自动裁剪首尾空白并按出现顺序去重，传空数组 `[]` 表示清空该角色的全部权限）；
  4. 删除权限码前须确保没有任何角色引用该 `code`（列表项 `assigned: false`），否则 `DELETE /api/v1/admin/rbac/permissions/{permissionId}` 在事务内回滚并返回 `409 rbac.permission_assigned`。
- **关键主键区分**：
  - 权限与角色的单条删除、角色权限绑定路径参数（`{permissionId}`、`{roleId}`）均使用内部 `UUIDv7`；
  - 角色绑定权限的请求体 `permissions` 传逻辑权限 `code` 字符串数组；用户绑定角色的请求体 `roles` 传角色 `name` 字符串数组，而非 `UUIDv7`。

请求示例（全量设置角色权限）：

```http
PUT /api/v1/admin/rbac/roles/0194a1b0-7c42-7000-8a10-3d2e1f004b12/permissions HTTP/1.1
Content-Type: application/json
Authorization: Bearer <admin-session-token>

{
  "permissions": [
    "admin.badges.write",
    "admin.decorations.write"
  ]
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "roleId": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "name": "identity_operator",
    "category": "operations",
    "color": "#3B82F6",
    "description": "Manage user verification badges and decorations",
    "permissions": [
      "admin.badges.write",
      "admin.decorations.write"
    ],
    "createdAt": "2026-12-07T10:00:00Z",
    "updatedAt": "2026-12-07T10:05:00Z"
  }
}
```

### 用户角色授予、降权踢线与缓存可见性

- **单叶边界核验与降权会话吊销**：
  - `PUT /api/v1/admin/users/{uid}/roles` 先在 `domains.rbac` 所属库内核验目标角色集合全部存在，随后在零跨叶共享事务边界下调用 `accounts.roles`（由 `domains.accounts` 在其所属库独立事务内原子落库角色替换）；
  - **角色新增或不变**：仅失效目标账号的会话缓存与 `rbac-permissions` L1 权限缓存，用户无需重新登录即可获得新权限；
  - **角色移除（降权/撤权）**：只要新 `roles` 相比原角色列表缺少任一已授予角色，`domains.accounts` 在其自有事务内同步触发 `RevokeAllSessions` 强制吊销该账号名下所有活跃会话，阻断被撤权管理员利用存量凭据继续操作。
- **双轨权限核验缓存窗口**：
  - 常规 `RequirePermission` 路由走 `rbac-permissions` 进程内热缓存（最大 `4096` 条，默认 TTL `15s`）；角色创建、删除与权限变更会立即清空本节点 `rbac-permissions` 缓存，多副本部署下其他实例至多在 `15s` 内收敛；
  - 全站声明为 `RequireBearerOnly` 的高敏路由走 `LookupPermissionDirect` 直查 `domains.rbac` 所属存储主节点（`Primary`），完全绕过 L1 缓存，任意节点上的角色或权限变更立即全局生效。

请求示例（替换用户角色并触发降权撤权）：

```http
PUT /api/v1/admin/users/10086/roles HTTP/1.1
Content-Type: application/json
Authorization: Bearer <admin-session-token>

{
  "roles": ["community_moderator"]
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "uid": 10086,
    "roles": ["community_moderator"]
  }
}
```

## 错误示范与排障

### 未解绑角色直接删除权限码

- **错误写法**：某权限 `assigned` 仍为 `true` 时直接调用 `DELETE /api/v1/admin/rbac/permissions/{permissionId}`。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "rbac.permission_assigned",
      "message": "The permission is currently assigned to one or more roles and cannot be deleted.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：服务端在事务内检查 `rbacRoles.apiPathPermissions` 是否仍包含该权限 `code`。须先对所有引用该权限的角色调用 `PUT /api/v1/admin/rbac/roles/{roleId}/permissions` 移除该权限码，再执行删除。

### 绑定用户角色时误传 `roleId`（`UUIDv7`）替代角色 `name`

- **错误写法**：
  ```http
  PUT /api/v1/admin/users/10086/roles HTTP/1.1
  Content-Type: application/json

  {
    "roles": ["0194a1b0-7c42-7000-8a10-3d2e1f004b12"]
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "rbac.reference_not_found",
      "message": "One or more referenced permissions or roles do not exist.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`PUT /api/v1/admin/users/{uid}/roles` 按角色唯一名称（`roleName`）匹配引用，`PUT /api/v1/admin/rbac/roles/{roleId}/permissions` 按权限码（`code`）匹配引用。提交前应从角色列表读取 `name` 字段、从权限列表读取 `code` 字段。

### 权限码格式不合规范或数组中混入空白字符串

- **错误写法**：注册单段无点号权限码 `{"code": "admin"}`、大写权限码 `{"code": "Admin.Read"}`，或在设置角色时传入 `{"roles": [""]}`。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "rbac.invalid_input",
      "message": "The RBAC request parameters are invalid.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`code` 必须全小写且包含至少一个 `.` 分隔符（`^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$`）；清空角色或权限时必须传空数组 `[]`，不可传含空字符串的 `[" "]`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `rbac.invalid_input` | `422` | 权限 `code` 不符合点分小写规范、角色 `name` 为空、`color` 非 `#RRGGBB`、路径 ID 为空或 `permissions`/`roles` 数组含空字符串元素 | 校验表单输入格式；清空绑定时传空数组 `[]` |
| `rbac.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或分页偏移越界 | 重置为默认分页 `page=1&pageSize=20` |
| `rbac.invalid_uid` | `422` | `{uid}` 不是大于 `0` 的十进制 64 位整数 | 传入目标用户的正整数公开 `uid`（勿传账号 `accountId`） |
| `rbac.permission_exists` | `409` | 待创建的权限 `code` 已存在 | 直接复用已有权限码或更换命名空间后缀 |
| `rbac.permission_not_found` | `404` | `{permissionId}` 对应的逻辑权限不存在 | 刷新权限列表以同步最新状态 |
| `rbac.permission_assigned` | `409` | 待删除的权限仍被至少一个角色引用 | 先从相关角色中移除该权限码后再删除 |
| `rbac.role_exists` | `409` | 待创建的角色 `name` 已存在 | 更换角色名称或直接编辑既有角色的权限集合 |
| `rbac.role_not_found` | `404` | `{roleId}` 对应的角色不存在 | 刷新角色列表后重试 |
| `rbac.reference_not_found` | `422` | 批量绑定的 `permissions` 中含未注册权限码，或 `roles` 中含不存在的角色名 | 刷新权限/角色字典，剔除失效项后重新提交 |
| `rbac.user_not_found` | `404` | `{uid}` 对应的用户账号不存在 | 核对目标用户 `uid` 是否正确 |
| `rbac.system_role_protected` | `409` | `accounts.protectSystemRoles` 开启时尝试删除内置系统角色（`super_admin`、`admin`、`user`） | 禁用内置角色删除操作 |
| `rbac.self_role_revoke_forbidden` | `409` | `accounts.preventSelfLockout` 开启时操作员移除当前登录本人的管理角色 | 禁用本人管理角色移除并提示由其他超管操作 |
| `rbac.last_super_admin_protected` | `409` | 移除目标 `super_admin` 角色后活跃超管数低于 `accounts.minActiveSuperAdmins` | 先为另一名活跃账号授予 `super_admin` 后再调整 |
| `rbac.privilege_hierarchy_denied` | `403` | `accounts.enforcePrivilegeHierarchy` 开启时，非 `super_admin` 尝试授予或移除 `super_admin` 角色 | 提示仅活跃超级管理员可执行该角色变更 |
| `rbac.service_unavailable` | `503` | 数据库、事务锁或随机数源暂时不可用 | 提示稍后重试并保留当前编辑内容 |
