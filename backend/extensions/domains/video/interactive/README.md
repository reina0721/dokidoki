# 互动视频剧情图与多结局（`domains.interactive`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

管理 DokiDoki 多分 P 互动视频的分支剧情图定义、分 P 引用与结局可达性静态校验、观众多结局幂等解锁打卡以及全站结局达成率分布统计，通过 `videos.access@1` 与 `relationships.following@1` 继承宿主视频的可见性、密码解锁与青少年合规策略。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/videos/{videoRef}/interactive-graph` | `Optional`（继承稿件可见性、合规分级与 `X-Video-Access-Token`） | 只读 | 获取视频的分支剧情节点图、入口节点与选项条件 |
| `PUT /api/v1/videos/{videoRef}/interactive-graph` | `RequireActiveSession`（主创作者或已接受联合创作者） | 幂等全量替换 · `admission.Guarded` 限流 | 校验并保存或覆盖视频的互动剧情图（草稿期与已发布期均可配置） |
| `DELETE /api/v1/videos/{videoRef}/interactive-graph` | `RequireActiveSession`（主创作者或已接受联合创作者） | 非幂等（重复删除返回 `404`）· `admission.Guarded` 限流 | 删除视频挂载的互动剧情图 |
| `POST /api/v1/videos/{videoRef}/interactive-graph/endings/{endingCode}/reach` | `RequireActiveSession`（须具备视频观看权限；密码稿件校验 `X-Video-Access-Token`） | 账号级幂等 · `admission.Interaction` 限流 | 记录当前登录观众达成指定结局（首次达成使全局计数 `+1`） |
| `GET /api/v1/videos/{videoRef}/interactive-graph/stats` | `Optional`（继承稿件可见性与 `X-Video-Access-Token`） | 只读 | 读取各结局全局达成人数、百分比占比及当前登录观众已解锁的 `endingCode` 列表 |

## 能力详解与调用示例

### 分支剧情图编排与静态图拓扑校验

- **前置条件与寻址规则**：
  - `{videoRef}` 同时支持正整数 `videoId`、`DK1` 短码与 `videoUuid`。草稿或待审阶段尚未分配公开号时，主创与已接受联合创作者可直接通过 `{videoUuid}` 调用 `PUT /api/v1/videos/{videoRef}/interactive-graph` 预装配剧情图。
  - 当宿主视频的分 P 列表非空时，每个剧情节点的 `partId` 字符串（如 `"1"`、`"2"`）必须精确存在于宿主视频当前的分 P 编号集合中。
- **结构配额与 BFS 结局可达性不变量**：
  服务端保存前对整张有向图执行确定性静态校验，任一违规均拒绝落库并返回 `422 interactive.invalid_graph`：
  - **节点与出边配额**：单图 `1–200` 个节点（`nodeId` 唯一，长度 `1–64` 字符），单节点 `0–8` 个分支选项（同节点内 `choiceId` 唯一，`label` 长度 `1–120` 字符，`conditionExpr` 长度 `<= 256` 字符）；
  - **时间窗与引用完整性**：`triggerAtSeconds >= 0`、`durationSeconds > 0`；`entryNodeId` 与所有 `targetNodeId` 必须指向 `nodes` 中已声明的 `nodeId`；
  - **结局编码与可达性**：`isEnding: true` 的节点必须声明全图唯一的 `endingCode`（仅限 ASCII 字母、数字、`_`、`-`，长度 `1–64`）；对于 `isEnding: false` 的节点，服务端自动清空多余的 `endingCode` 与 `endingTitle`。同时从 `entryNodeId` 出发做广度优先搜索（允许图内包含回环重选分支，但不可全图陷入无出口死循环），至少须有 1 个 `isEnding: true` 节点可达。

请求示例（保存含二选一分支与双结局的剧情图）：

```http
PUT /api/v1/videos/DK1x9Km3pQ7v/interactive-graph HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "entryNodeId": "intro",
  "nodes": [
    {
      "nodeId": "intro",
      "partId": "1",
      "title": "序章：分岔路口",
      "isEnding": false,
      "choices": [
        {
          "choiceId": "go_left",
          "label": "推开旧图书馆大门",
          "triggerAtSeconds": 42.0,
          "durationSeconds": 10.0,
          "targetNodeId": "ending_truth"
        },
        {
          "choiceId": "go_right",
          "label": "转身返回车站",
          "triggerAtSeconds": 42.0,
          "durationSeconds": 10.0,
          "targetNodeId": "ending_normal",
          "conditionExpr": "visited_station == false"
        }
      ]
    },
    {
      "nodeId": "ending_truth",
      "partId": "2",
      "title": "终章 A",
      "isEnding": true,
      "endingCode": "TRUE_END",
      "endingTitle": "尘封的真相",
      "choices": []
    },
    {
      "nodeId": "ending_normal",
      "partId": "3",
      "title": "终章 B",
      "isEnding": true,
      "endingCode": "NORMAL_END",
      "endingTitle": "日常归途",
      "choices": []
    }
  ]
}
```

### 多结局解锁打卡与达成率统计

- **幂等解锁语义**：
  播放器播放至 `isEnding: true` 的结局节点时，登录观众调用 `POST /api/v1/videos/{videoRef}/interactive-graph/endings/{endingCode}/reach`（无请求体）。同一账号首次达成该 `endingCode` 时返回 `"newlyReached": true` 并递增该结局的全局 `reachCount`；重复重刷同一结局同样返回 `200 OK`，但 `"newlyReached": false` 且不重复累加计数。
- **全局与个人进度聚合**：
  `GET /api/v1/videos/{videoRef}/interactive-graph/stats` 对匿名访客返回各结局的 `reachCount` 与 `percentage`（`"viewerReachedEndings": []`）；对登录观众额外返回本人已解锁的 `endingCode` 数组，便于前端渲染结局收集图鉴。

响应示例（`POST .../endings/TRUE_END/reach`，`200 OK`）：

```json
{
  "data": {
    "videoUuid": "0194a1b0-7c42-7000-8a10-3d2e1f004b12",
    "endingCode": "TRUE_END",
    "newlyReached": true,
    "reachCount": 128,
    "reachedAt": "2026-12-07T12:30:00Z"
  }
}
```

## 错误示范与排障

### 节点绑定不存在的分 P 或从入口无法到达任何结局节点

- **错误写法**：
  1. 视频仅有 P1、P2 两个分 P，却在节点中填写 `"partId": "3"`；
  2. 所有节点互相跳转形成闭环，没有任何可达节点的 `isEnding` 为 `true`（或在 `endingCode` 中使用了空格/中文字符）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "interactive.invalid_graph",
      "message": "Interactive video graph is invalid or has no reachable ending.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：先上传并保存全部关联分 P，确保节点 `partId` 与视频 `parts[].partId` 一一对应；`endingCode` 仅使用 `[A-Za-z0-9_-]{1,64}`，并在编辑器前端预览时校验从 `entryNodeId` 至少存在一条通往 `isEnding: true` 节点的有向路径。

### 混淆宿主视频不存在（`interactive.video_not_found`）与未配置互动图（`interactive.not_found`）

- **错误写法**：普通视频播放页加载时无差别请求 `GET /api/v1/videos/{videoRef}/interactive-graph`，收到 `404` 后把整个视频播放页渲染成“视频已删除”错误态。
- **错误响应（`404 Not Found`）**：
  ```json
  {
    "error": {
      "code": "interactive.not_found",
      "message": "Interactive video graph not found.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：服务端通过语义错误码严格区分两类 `404`：宿主视频不存在或未发布时返回 `interactive.video_not_found`，宿主视频正常可看但并非互动视频时返回 `interactive.not_found`。播放器收到 `interactive.not_found` 应静默回退为常规线性分 P 播放器。

### 访问密码保护的互动视频时漏传 `X-Video-Access-Token`

- **错误写法**：已在视频详情接口完成密码解锁，但请求 `GET .../interactive-graph` 或 `POST .../endings/{endingCode}/reach` 时未附带 `X-Video-Access-Token` 请求头。
- **错误响应（`403 Forbidden`）**：
  ```json
  {
    "error": {
      "code": "interactive.password_required",
      "message": "A valid video unlock token is required to view this interactive video.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：互动扩展通过宿主访问端口实时校验同一把解锁令牌，同一播放会话内的剧情图拉取、结局打卡与统计查询均须携带 `X-Video-Access-Token`。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `interactive.invalid_ref` | `422` | 路径参数 `videoRef` 为空 | 校验路由参数非空后再发起请求 |
| `interactive.invalid_input` | `422` | 路径参数 `endingCode` 为空或超过 64 字节 | 检查结局编码路径参数拼写与长度 |
| `interactive.invalid_graph` | `422` | 节点数超出 `1–200`、单节点选项超出 `8`、存在重复 ID 或悬空 `targetNodeId`、`partId` 不属于该视频、`endingCode` 格式非法，或从 `entryNodeId` 无法到达任何结局节点 | 在剧情图编辑器中定位悬空连线、无效分 P 引用或不可达结局后重试 |
| `interactive.video_not_found` | `404` | `{videoRef}` 对应的视频不存在，或视频尚未发布且调用方非创作者 | 展示视频不存在提示 |
| `interactive.not_found` | `404` | 目标视频尚未创建互动剧情图（或剧情图已被删除） | 按普通线性视频播放，或在创作端引导新建剧情图 |
| `interactive.ending_not_found` | `404` | 打卡的 `endingCode` 不存在于当前生效的互动剧情图中 | 重新拉取最新 `interactive-graph` 同步本地剧情快照 |
| `interactive.forbidden` | `403` | 非视频主创且非已接受联合创作者尝试调用 `PUT` 或 `DELETE` 修改剧情图 | 隐藏互动图编辑入口并提示无权限 |
| `interactive.password_required` | `403` | 宿主视频为 `password` 可见性且未传有效 `X-Video-Access-Token` | 引导观众先调用 `/api/v1/videos/{videoRef}/unlock` 解锁 |
| `interactive.followers_only` | `403` | 宿主视频为 `followers_only` 可见性且当前访客未关注作者 | 引导登录并关注作者后重试 |
| `interactive.private_video` | `403` | 宿主视频为 `private` 可见性（或已过期快拍）且调用方非创作者 | 提示视频仅创作者本人可见 |
| `interactive.rate_limited` | `429` | 剧情图写入或结局打卡触发 `Guarded` / `Interaction` 频控（含 `Retry-After` 头） | 按 `Retry-After` 秒数延迟退避重试 |
| `interactive.service_unavailable` | `503` | 数据库或视频访问校验服务暂时不可用 | 展示稍后重试提示，保留编辑器本地草稿 |
