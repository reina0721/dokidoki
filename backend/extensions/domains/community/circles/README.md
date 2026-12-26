# 兴趣圈子与贴吧社区（`domains.circles`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理 DokiDoki 兴趣圈子、四模式入圈准入、子板块结构化发帖模板、双模贴吧流、四级社区自治审核与公开审计日志、每日连签头衔阶梯及精华知识库，通过 `circles.venue@1` 向 [`domains.articles`](../articles/README.md) 提供圈子准入、子板块 Flair 模板校验与版务审计能力，并在装配 `articles.circle-board@1` 时将圈内带标题主题帖统一落库为挂载于本圈的富文档文章（无缝向后兼容既有 `/circles/{circleId}/posts*` 与 `/circle-posts/{postId}*` 路径及历史独立 `circle-posts` 记录）。圈子域内的 `{circleId}` 路径参数同时兼容圈子 `UUIDv7` 与小写 URL `slug`，成员治理路径 `{uid}` 统一使用公开正整数 `uid`。

[圈子 Webhook](../openplatform/README.md) 按不可变圈子 ID 查询 `circles.store@1` 的管理权限。只有活跃圈子内未被禁言或封禁的圈主与管理员有权管理订阅。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `POST /api/v1/circles/media-upload-sessions` | `RequireActiveSession`（校验上传签名 `Origin`） | 非幂等 · `BeginSigningWithRetry` | 签发圈子图标、横幅或帖子配图直传授权 |
| `POST /api/v1/circles` | `RequireActiveSession`（受 `maxCirclesPerUser` 配额约束） | 非幂等 · `admission.Guarded` | 创建圈子（按 `creationApprovalMode` 自动激活或进入待审） |
| `GET /api/v1/circles` | `Optional` | 只读 · `admission.Lookup` | 分页浏览已激活公开圈子目录，支持分类、搜索与热度/最新排序 |
| `GET /api/v1/me/circles` | `RequireSession` | 只读 | 分页查询当前账号已加入的圈子及圈内角色、经验值与头衔 |
| `GET /api/v1/circles/{circleId}` | `Optional`（`admin` 及以上成员额外可见答题 `correctIndex`） | 只读 | 获取圈子主页、版规、准入配置、生效头衔阶梯与当前访客成员态 |
| `PATCH /api/v1/circles/{circleId}` | `RequireActiveSession` + 圈内 `admin` / `owner` | 幂等 | 局部更新圈子资料、版规与入圈准入配置 |
| `POST /api/v1/circles/{circleId}/join` | `RequireActiveSession`（校验圈子激活态与封禁记录） | 非幂等（已入圈返回 `409`） | 按圈子 `joinMode` 执行直入、答题判分、提交申请（`201`）或核销邀请码 |
| `DELETE /api/v1/circles/{circleId}/join` | `RequireSession`（圈主不可直接退圈） | 非幂等 | 退出已加入的圈子 |
| `GET /api/v1/circles/{circleId}/join-requests` | `RequireSession` + 圈内 `moderator` 及以上 | 只读 | 分页查看申请制圈子的入圈申请单 |
| `POST /api/v1/circles/{circleId}/join-requests/{requestId}/approve` | `RequireActiveSession` + 圈内 `moderator` 及以上 | 非幂等（已审返回 `409`） | 批准待处理入圈申请并授予成员身份，记录公开版务日志 |
| `POST /api/v1/circles/{circleId}/join-requests/{requestId}/reject` | `RequireActiveSession` + 圈内 `moderator` 及以上 | 非幂等（已审返回 `409`） | 驳回待处理入圈申请并记录公开版务日志 |
| `POST /api/v1/circles/{circleId}/invites` | `RequireActiveSession` + 圈内 `admin` / `owner` | 非幂等 | 生成限定次数与有效期的私密入圈邀请码 |
| `GET /api/v1/circles/{circleId}/flairs` | `Optional`（`invite_private` 圈子要求成员身份） | 只读 | 列出圈子子板块及结构化发帖字段模板定义 |
| `POST /api/v1/circles/{circleId}/flairs` | `RequireActiveSession` + 圈内 `admin` / `owner` | 非幂等 | 创建子板块并校验 `templateFields` 与安全正则模式 |
| `PATCH /api/v1/circles/{circleId}/flairs/{flairId}` | `RequireActiveSession` + 圈内 `admin` / `owner` | 幂等 | 更新子板块信息或替换 `templateFields` 模板结构 |
| `DELETE /api/v1/circles/{circleId}/flairs/{flairId}` | `RequireActiveSession` + 圈内 `admin` / `owner` | 非幂等 | 删除指定子板块 |
| `POST /api/v1/circles/{circleId}/posts` | `RequireActiveSession` + 圈内未禁言/未封禁成员 | 非幂等 · `admission.Guarded` | 发布圈内帖子，执行子板块结构化字段校验与内容风控过滤 |
| `GET /api/v1/circles/{circleId}/posts` | `Optional`（`invite_private` 圈子要求成员身份） | 只读 | 分页查询圈内帖子，支持 `last_replied`、`latest`、`hot` 三种排序 |
| `GET /api/v1/circle-posts/{postId}` | `Optional`（继承所属圈子可见性） | 只读 | 获取单篇圈内帖子详情、结构化键值与作者卡片 |
| `PATCH /api/v1/circle-posts/{postId}` | `RequireActiveSession`（仅作者本人且帖子未锁定） | 幂等 | 编辑圈内帖子并重新校验子板块模板字段与资产归属 |
| `DELETE /api/v1/circle-posts/{postId}` | `RequireSession`（仅作者本人） | 非幂等 | 作者自行删除名下圈内帖子 |
| `POST /api/v1/circle-posts/{postId}/bump` | `RequireActiveSession` + 圈内未禁言/未封禁成员（帖子未锁定） | 非幂等 | 记录回帖顶帖，推进 `lastRepliedAt` 并按 `hotGravity` 重算热度分 |
| `PUT /api/v1/circles/{circleId}/members/{uid}/role` | `RequireActiveSession` + 圈内 `admin` / `owner`（严格下级约束） | 幂等 | 任免成员圈内角色并追加不可变公开版务日志 |
| `PUT /api/v1/circle-posts/{postId}/pin` | `RequireActiveSession` + 圈内 `moderator` 及以上 | 幂等 | 置顶圈内帖子并写入公开版务日志 |
| `DELETE /api/v1/circle-posts/{postId}/pin` | `RequireActiveSession` + 圈内 `moderator` 及以上 | 幂等 | 取消置顶圈内帖子并写入公开版务日志 |
| `PUT /api/v1/circle-posts/{postId}/essence` | `RequireActiveSession` + 圈内 `moderator` 及以上 | 幂等 | 将帖子设为精华（可选归入精华分类 `category`）并写入公开版务日志 |
| `DELETE /api/v1/circle-posts/{postId}/essence` | `RequireActiveSession` + 圈内 `moderator` 及以上 | 幂等 | 移出精华知识库并写入公开版务日志 |
| `PUT /api/v1/circle-posts/{postId}/lock` | `RequireActiveSession` + 圈内 `moderator` 及以上 | 幂等 | 锁定帖子（禁止编辑、顶帖与新增评论）并写入公开版务日志 |
| `DELETE /api/v1/circle-posts/{postId}/lock` | `RequireActiveSession` + 圈内 `moderator` 及以上 | 幂等 | 解锁已锁定的帖子并写入公开版务日志 |
| `POST /api/v1/circle-posts/{postId}/remove` | `RequireActiveSession` + 圈内 `moderator` 及以上 | 非幂等 | 版务移出违规圈帖并追加不可变公开版务日志（对统一文章底座帖子执行非破坏性解绑移出本圈，不删作者原稿） |
| `POST /api/v1/circles/{circleId}/bans` | `RequireActiveSession` + 圈内 `moderator` 及以上（严格下级约束） | 幂等（按账号覆盖更新） | 对低职级用户执行圈内局部禁言（`mute`）或封禁（`ban`） |
| `DELETE /api/v1/circles/{circleId}/bans/{uid}` | `RequireActiveSession` + 圈内 `moderator` 及以上 | 非幂等 | 解除指定 `uid` 在本圈的活跃禁言或封禁 |
| `GET /api/v1/circles/{circleId}/bans` | `RequireSession` + 圈内 `moderator` 及以上 | 只读 | 分页查询本圈当前生效中的禁言与封禁记录 |
| `GET /api/v1/circles/{circleId}/mod-logs` | `Optional`（`invite_private` 圈子要求成员身份） | 只读 | 分页查阅本圈不可变公开版务审计日志 |
| `POST /api/v1/circles/{circleId}/check-in` | `RequireActiveSession` + 圈内未封禁成员 | 按 UTC 自然日幂等 | 执行每日签到，计算连签奖励经验值并触发头衔自动晋升 |
| `GET /api/v1/circles/{circleId}/ranks` | `Optional`（`invite_private` 圈子要求成员身份） | 只读 | 获取本圈生效中的经验值等级头衔阶梯（自定义或全站默认） |
| `PUT /api/v1/circles/{circleId}/ranks` | `RequireActiveSession` + 圈内 `admin` / `owner` | 幂等 | 自定义本圈 `1–20` 级经验值头衔阶梯 |
| `GET /api/v1/circles/{circleId}/essence` | `Optional`（`invite_private` 圈子要求成员身份） | 只读 | 检索圈子精华知识库，同时返回可用精华分类与子板块筛选项 |
| `GET /api/v1/admin/circles` | `RequirePermission` + `admin.circles.moderate` | 只读 | 全站后台按状态（含 `frozen`）、分类与关键词分页检索全量圈子 |
| `GET /api/v1/admin/circles/pending` | `RequirePermission` + `admin.circles.moderate` | 只读 | 全站后台分页查询待审新建圈子 |
| `PATCH /api/v1/admin/circles/{circleId}` | `RequirePermission` + `admin.circles.moderate` | 幂等 · 写审计 | 全站后台冻结/解冻违规圈子或执行圈主转让，写入圈内版务日志与系统审计事件 |
| `POST /api/v1/admin/circles/{circleId}/approve` | `RequirePermission` + `admin.circles.moderate` | 非幂等（已审返回 `409`） | 全站后台批准并激活待审或已驳回圈子，写入系统审计事件 |
| `POST /api/v1/admin/circles/{circleId}/reject` | `RequirePermission` + `admin.circles.moderate` | 非幂等（已审返回 `409`） | 全站后台驳回待审圈子创建申请，写入系统审计事件 |

## 能力详解与调用示例

### 四模式入圈准入与创建审批流

- **动态建圈审批与配额**：
  `POST /api/v1/circles` 读取 `runtimecfg` 命名空间 `circles`：默认 `creationApprovalMode: "manual"` 时新建圈子处于 `pending` 状态（仅创建者本人与拥有 `admin.circles.moderate` 权限的全站审核员可见，未激活前禁止入圈、发帖与签到），`auto` 模式下立即激活为 `active`；单用户拥有的 `pending` + `active` 圈子总数不超过 `maxCirclesPerUser`（默认 `5`）。`slug` 为 `2–48` 位小写字母、数字与连字符（首尾不可为 `-`），省略时由 `name` 自动派生。
- **四种 `joinMode` 的调用载荷与状态码差异**：
  调用 `POST /api/v1/circles/{circleId}/join` 前，客户端先读取 `GET /api/v1/circles/{circleId}` 的 `joinMode` 决定表单与预期响应码：

  | `joinMode` | 圈子配置前提 | 入圈请求必填字段 | 成功状态码与响应行为 | 内容可见性 |
  |---|---|---|---|---|
  | `open` | 无额外必填 | 空请求体 `{}` 即可 | `200 OK`（`joined: true`，直接返回 `membership`） | 公开可读 |
  | `quiz` | `1–20` 道单选题（每题 `2–6` 个选项），`quizPassScore` 默认满分 | `answers`（与题目等长的选项下标数组） | 达标返回 `200 OK`；未达标返回 `422 circles.quiz_failed`（`details[0].params` 含 `score` 与 `required`） | 公开可读；普通访客读取圈子详情时自动脱敏隐藏 `correctIndex` |
  | `application` | 可选配置 `applicationPrompt`（`<= 500` 字符） | `message`（`1–500` 字符申请理由） | `201 Created`（`joined: false, status: "pending"`，生成 `joinRequest` 待版务审批） | 公开可读 |
  | `invite_private` | `admin` / `owner` 先通过 `POST /api/v1/circles/{circleId}/invites` 签发邀请码 | `inviteCode`（大小写不敏感，核销时自动转大写） | 核销成功返回 `200 OK`；无效/过期/次数耗尽返回 `422 circles.invalid_invite` | 仅已入圈成员可读帖子、子板块、精华库与版务日志，非成员访问返回 `403 circles.private_circle` |

### 子板块结构化发帖模板与双模论坛排序

- **子板块（Flair）结构化 Schema 定义**：
  圈内 `admin` / `owner` 可在每个圈子下创建最多 `maxFlairsPerCircle`（默认 `20`）个子板块，每个子板块最多定义 `20` 个 `templateFields`：
  - `key`：以英文字母开头，仅含字母、数字、`_`、`-`，长度 `1–40` 且板块内唯一；
  - `type`：支持 `text`、`number`（有限浮点数）、`select`（须同时配置 `1–50` 个 `options`）、`url`（仅接受含合法主机的 `http`/`https` URL）；
  - `pattern`：可选的正则校验式（`<= 160` 字符），创建与更新时通过 `patterncheck.classifier` 拦截语法错误与 ReDoS 回溯风险模式（违规返回 `422 circles.invalid_template`）。
- **发帖模板强校验与多级内容风控**：
  1. 若帖子配图不为空，先调用 `POST /api/v1/circles/media-upload-sessions`（`purpose` 支持 `icon`、`banner`、`post-image`）完成直传，再把最多 `16` 个本人名下 `assetKey` 传入 `mediaKeys`。
  2. `POST /api/v1/circles/{circleId}/posts` 指定 `flairId` 时，服务端按该子板块的 `templateFields` 逐项校验 `templateValues`（单值 `<= 500` 字符，禁止夹带未声明的未知键；未传 `flairId` 时禁止传非空 `templateValues`）。
  3. 标题、正文与所有结构化字段值统一经过 `contentfilter`：命中拦截直接返回 `422 circles.content_blocked`；命中静默先审则落库为 `status: "pending"`（仅作者本人可见）；命中先发后审则正常公开并标记 `flagged: true`。
  4. 发帖与改帖均支持传入最多 `20` 个正整数结构化标签 `tagIds`（写入时经可选 `tags.resolve@1` 归一到规范标签 ID）及 `circleOnly`（设为 `true` 时帖子仅在本圈信息流展示，不进入作者公开个人空间与粉丝关注流）；装配 `articles.circle-board@1` 时，`PostDTO` 同步返回 `articleId`、`articleNo`（`cv...`）、`shortCode`（`DA1...`）与 `circleOnly`，且主楼评论默认推进 `lastRepliedAt` 顶帖（勾选 `sage: true` 免顶帖回复或页边 `blockId` 段评则不触发顶帖）。公开圈子内活跃帖子通过 `tags.content-sources@1` 供全站标签聚合页检索（私密 `invite_private` 圈子不暴露）。
- **双模贴吧排序与内容屏蔽过滤**：
  `GET /api/v1/circles/{circleId}/posts` 与 `GET /api/v1/circles/{circleId}/essence` 在登录态下自动按可选 `blocking.content-policy@1` 过滤已屏蔽作者与标签（含同义词展开）。帖子流始终优先置顶 `pinned: true` 帖，其下支持三种排序：传统贴吧顶帖流 `sort=last_replied`（默认，配合 `POST /api/v1/circle-posts/{postId}/bump` 推进最新回复时间）、发布时间流 `sort=latest`、以及结合回复/点赞对数权重与 `hotGravity` 时间衰减的社区热度流 `sort=hot`。

请求示例（在硬件交易子板块下按结构化模板发帖）：

```http
POST /api/v1/circles/mechanical-keyboards/posts HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "flairId": "0194a1d0-1111-7000-8a10-223344556677",
  "title": "65% 配列铝坨坨组装记录与轴体顺滑度对比",
  "body": "整理了三款线性轴在厂润与手润状态下的弹簧音表现与触发压力曲线。",
  "templateValues": {
    "layout": "65%",
    "switch_count": "68",
    "build_log_url": "https://dokidoki.example/notes/mk65"
  },
  "mediaKeys": [
    "uploads/moment-image/2026/12/0194a1cf.webp"
  ]
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "postId": "0194a1d5-8899-7000-8a10-aabbccddeeff",
    "circleId": "0194a1c8-0001-7000-8a10-1234567890ab",
    "flairId": "0194a1d0-1111-7000-8a10-223344556677",
    "authorUid": 10042,
    "author": {
      "uid": 10042,
      "username": "reina",
      "nickname": "Reina"
    },
    "title": "65% 配列铝坨坨组装记录与轴体顺滑度对比",
    "body": "整理了三款线性轴在厂润与手润状态下的弹簧音表现与触发压力曲线。",
    "templateValues": {
      "layout": "65%",
      "switch_count": "68",
      "build_log_url": "https://dokidoki.example/notes/mk65"
    },
    "mediaKeys": [
      "uploads/moment-image/2026/12/0194a1cf.webp"
    ],
    "status": "active",
    "pinned": false,
    "essence": false,
    "locked": false,
    "replyCount": 0,
    "likeCount": 0,
    "viewCount": 0,
    "hotScore": 688.75,
    "lastRepliedAt": "2026-12-07T12:00:00Z",
    "createdAt": "2026-12-07T12:00:00Z",
    "updatedAt": "2026-12-07T12:00:00Z"
  }
}
```

### 社区四级自治、局部处分与公开版务日志

- **严格职级偏序**：
  圈内角色按 `owner(4) > admin(3) > moderator(2) > member(1)` 严格分级：
  - 任免角色（`PUT /api/v1/circles/{circleId}/members/{uid}/role`）要求操作者至少为 `admin`，不可修改自身角色，操作者职级必须严格高于目标当前职级，且非 `owner` 不可授予与自身平级或更高的角色（即 `admin` 仅可在 `moderator` 与 `member` 之间任免）。
  - 局部处分（`POST /api/v1/circles/{circleId}/bans`）支持 `kind: "mute"`（保留入圈态与浏览权，禁止发帖/改帖/顶帖/评论）与 `kind: "ban"`（彻底禁止入圈、签到与发言），`durationHours: 0` 表示永久生效，`1–87600` 表示定时自动解封；版务仅可处分职级严格低于自身的用户，不可处分自己或圈主。
- **不可变公开版务日志**：
  角色变更、入圈审批、置顶/取消置顶、加精/移出精华、锁帖/解锁、版务删帖及禁言/封禁/解封均在同一流程内写入不可变 `ModLog`，圈内成员可通过 `GET /api/v1/circles/{circleId}/mod-logs` 公开监督治理动作。

### 每日签到经验值与自定义头衔阶梯

- `POST /api/v1/circles/{circleId}/check-in` 按 UTC 日历日 `YYYY-MM-DD` 幂等结算：当日首次签到发放 `dailyCheckinBaseExp + min(streakDays - 1, maxStreakBonusDays) * streakBonusExp` 经验值，并根据生效头衔阶梯自动重算 `rankLevel` 与 `rankTitle`（升级时 `promoted: true`）；同日重复调用仍返回 `200 OK`，其中 `alreadyCheckedIn: true, expAwarded: 0`。
- `PUT /api/v1/circles/{circleId}/ranks` 允许 `admin` / `owner` 自定义 `1–20` 级头衔阶梯：数组须从 `level: 1` 且 `minExp: 0` 开始连续递增，每级 `minExp` 严格单调递增，头衔名称 `1–32` 字符且通过内容过滤。

## 错误示范与排障

### 未携带 `flairId` 却提交 `templateValues` 或违反子板块字段约束

- **错误写法**：
  1. 发帖时未指定 `flairId`，却在请求体中附带了 `"templateValues": {"price": "500"}`；
  2. 指定了子板块，但漏传 `required: true` 的模板键，或向 `type: "select"` 字段传入不在 `options` 内的值。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "circles.template_validation_failed",
      "message": "Post fields failed validation against the flair template.",
      "details": [
        {
          "field": "templateValues.layout",
          "code": "required",
          "message": "required"
        }
      ],
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：客户端渲染发帖表单前应先调用 `GET /api/v1/circles/{circleId}/flairs` 动态生成表单控件；用户未选择子板块或切换为空子板块（`PATCH` 传 `"flairId": ""`）时，必须同步清空 `templateValues`。

### 自定义头衔阶梯未从 `0 EXP` 起步或经验阈值非严格递增

- **错误写法**：
  ```json
  {
    "ranks": [
      { "level": 1, "title": "萌新", "minExp": 10 },
      { "level": 2, "title": "熟手", "minExp": 10 }
    ]
  }
  ```
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "circles.invalid_input",
      "message": "Request contains invalid or out-of-range fields.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`ValidateRankLadder` 强制要求第 1 级必须为 `{"level": 1, "minExp": 0}`，以保证新入圈 `0` 经验成员始终拥有合法初始头衔，且后续每一级 `level` 必须等于 `i + 1`、`minExp` 严格大于上一级。

### 越级任免同级管理员或圈主直接调用退圈接口

- **错误写法**：
  1. 圈内 `admin` 调用 `PUT /api/v1/circles/{circleId}/members/{uid}/role` 尝试任命另一位 `admin` 或罢免同级 `admin`；
  2. 圈主直接调用 `DELETE /api/v1/circles/{circleId}/join` 尝试退圈。
- **错误响应（`403 Forbidden` / `409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "circles.owner_cannot_leave",
      "message": "The circle owner cannot leave without transferring ownership.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：非 `owner` 不可操作同级或赋予不低于自身的职级（违反返回 `403 circles.forbidden`）；圈主退圈前必须先由 `owner` 调用成员角色接口将另一名成员任命为 `owner` 完成所有权移交，再执行退圈。

### 对已锁定帖子执行编辑或顶帖

- **错误写法**：帖子已被版务执行 `PUT /api/v1/circle-posts/{postId}/lock`，作者仍调用 `PATCH /api/v1/circle-posts/{postId}` 改稿，或成员调用 `POST /api/v1/circle-posts/{postId}/bump` 顶帖。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "circles.post_locked",
      "message": "This post is locked and cannot be edited or bumped.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：客户端读取到 `PostDTO.locked == true` 时应置灰编辑、回复与顶帖入口，仅向 `moderator` 及以上角色展示解锁操作。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `circles.already_member` | `409` | 当前账号已是该圈子成员，重复调用入圈接口 | 刷新圈子主页成员态，切换为已加入视图 |
| `circles.already_reviewed` | `409` | 后台对已审核处理的圈子重复执行 `approve` 或 `reject` | 刷新待审圈子队列 |
| `circles.asset_ownership_mismatch` | `403` | 圈子 `icon`、`banner` 或帖子 `mediaKeys` 引用了非本人上传的 `assetKey` | 使用当前会话通过 `media-upload-sessions` 重新上传图片 |
| `circles.ban_not_found` | `404` | 调用解封接口时目标 `uid` 在本圈无活跃禁言或封禁记录 | 刷新封禁列表状态 |
| `circles.conflict` | `409` | 建圈或入圈遇到并发状态冲突 | 刷新当前圈子详情后重试 |
| `circles.content_blocked` | `422` | 圈子资料、申请留言、头衔名称、帖子标题/正文或模板字段命中敏感词拒绝策略 | 提示用户修改违规措辞后重新提交 |
| `circles.flair_limit_reached` | `403` | 圈子子板块数量已达 `maxFlairsPerCircle` 上限 | 删除或合并闲置子板块后再新增 |
| `circles.flair_not_found` | `404` | 指定 `flairId` 在当前圈子下不存在 | 刷新子板块列表重新选择 |
| `circles.forbidden` | `403` | 圈内职级不足，或尝试修改/处分同级、上级、圈主及自身角色 | 按 `viewerMembership.role` 与目标职级控制版务按钮显隐 |
| `circles.invalid_input` | `400` / `422` | 自定义局部更新请求体 JSON 非法/含未知字段（`400`），或字段长度、枚举、题库、头衔阶梯越界（`422`） | 核对请求字段拼写、字符上限与阶梯连续性约束 |
| `circles.invalid_invite` | `422` | `invite_private` 圈子入圈时邀请码为空、不存在、已过期、已撤销或可用次数耗尽 | 提示用户联系圈子管理员获取有效新邀请码 |
| `circles.invalid_pagination` | `422` | `page`、`pageSize` 或 `sort` 参数超出允许枚举与范围 | 重置为默认分页与合法 `sort` 值 |
| `circles.invalid_purpose` | `422` | 媒体上传会话 `purpose` 不属于 `icon`、`banner`、`post-image`（及其 `circle-*` 别名） | 按上传槽位传入受支持的 `purpose` 枚举 |
| `circles.invalid_template` | `422` | 子板块 `templateFields` 键名非法/重复、超过 20 项、`select` 缺选项或 `pattern` 存在语法/ReDoS 风险 | 根据响应 `details` 定位异常字段定义并简化正则 |
| `circles.invalid_uid` | `422` | 成员角色任免或处分目标 `uid` 不是正整数 | 传入大于 `0` 的公开用户 `uid` |
| `circles.join_request_not_found` | `404` | 指定入圈申请 `requestId` 在当前圈子下不存在 | 刷新入圈申请审批列表 |
| `circles.join_request_pending` | `409` | 用户在该 `application` 圈子已有待审批申请，重复提交 | 提示申请正在审核中，请勿重复提交 |
| `circles.join_request_reviewed` | `409` | 版务对已审批过的入圈申请重复执行 `approve` 或 `reject` | 刷新申请列表展示处理结果 |
| `circles.limit_reached` | `403` | 当前用户创建的待审与已激活圈子数已达 `maxCirclesPerUser` 上限 | 提示建圈配额已满 |
| `circles.member_banned` | `403` | 当前账号处于本圈封禁（`ban`）期内，尝试入圈、签到、发帖或顶帖 | 提示用户已被该圈子封禁 |
| `circles.member_muted` | `403` | 当前账号处于本圈禁言（`mute`）期内，尝试发帖、改帖或顶帖 | 展示圈内禁言状态及剩余解封时间提示 |
| `circles.membership_required` | `403` | 非本圈成员尝试在圈内发帖、顶帖或执行每日签到 | 引导用户先调用入圈流程加入圈子 |
| `circles.not_active` | `409` | 目标圈子尚处 `pending` 待审、`rejected` 或 `archived` 状态，尝试入圈、发帖或签到 | 提示圈子尚未开放或已归档 |
| `circles.not_found` | `404` | `{circleId}` / `slug` 不存在，或非圈主访问未激活圈子 | 展示圈子不存在或暂未公开页 |
| `circles.not_member` | `404` | 退圈时当前用户非成员，或角色任免/处分的目标 `uid` 不存在/不在圈内 | 刷新成员状态后再操作 |
| `circles.origin_denied` | `403` | 媒体直传签名请求的 `Origin` 未通过站点上传源校验 | 从受信任前端同源发起上传授权请求 |
| `circles.owner_cannot_leave` | `409` | 圈主在未移交 `owner` 职级前直接调用退圈接口 | 引导圈主先将 `owner` 角色转让给其他成员 |
| `circles.post_locked` | `409` | 尝试编辑或顶起已被版务锁定的帖子 | 提示帖子已锁定，禁止编辑与顶帖 |
| `circles.post_not_found` | `404` | `{postId}` 不存在、已被移除归档，或非作者访问 `pending` 待审帖 | 提示帖子不存在或已被移除 |
| `circles.private_circle` | `403` | 非圈内成员访问 `joinMode: "invite_private"` 私密圈子的帖子、子板块、阶梯、精华库或版务日志 | 展示私密圈子邀请码入圈落地页 |
| `circles.quiz_failed` | `422` | `quiz` 模式入圈答题数量不匹配或得分低于 `quizPassScore`（见 `details[0].params`） | 展示得分与及格线提示用户重答 |
| `circles.rate_limited` | `429` | 触发浏览、建圈、发帖或上传签名频控（附 `Retry-After` 响应头） | 按 `Retry-After` 秒数退避重试 |
| `circles.service_unavailable` | `503` | 圈子存储或账号目录依赖暂时不可用 | 保留表单输入并提示稍后重试 |
| `circles.slug_taken` | `409` | 新建圈子的 `slug` 已被其他圈子占用 | 提示更换自定义 `slug` 标识 |
| `circles.template_validation_failed` | `422` | 发帖或改帖提交的 `templateValues` 未通过子板块字段必填、类型、枚举或正则校验（见 `details`） | 按 `details[].field` 高亮对应模板输入框并展示修正提示 |
| `circles.upload_unavailable` | `503` | 圈子媒体直传签名服务未就绪或暂时不可用 | 提示图片上传服务暂不可用，稍后重试 |
