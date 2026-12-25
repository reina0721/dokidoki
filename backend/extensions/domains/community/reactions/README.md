# 多态表情回应、投币与一键三连（`domains.reactions`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

为十四类内容体裁（`video`、`moment`、`article`、`comment`、`illustration`、`post`、`answer`、`podcast`、`entry`、`manga`、`photo`、`question`、`poll`、`debate`）提供统一的 `16` 键表情回应（含点赞 `like`）、原子硬币打赏、一键三连（点赞 + 投币 + 默认收藏夹）、每日登录领币及受隐私保护的点赞/投币历史查询，并与成长体系硬币账本（`growth.coins@1`）及默认收藏夹（`favorites.default-video@1`）协同记账。

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/reactions/{targetType}/{targetRef}` | `Optional`（已登录时回填 `viewer*` 状态并设 `no-store`） | 只读 | 获取目标内容的预聚合点赞数、各表情计数、总硬币数及当前用户互动状态 |
| `PUT /api/v1/reactions/{targetType}/{targetRef}/{reactionKey}` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 幂等 · `admission.Interaction` 限流 | 为多态目标添加指定表情回应（含 `like`），返回是否新增及最新汇总 |
| `DELETE /api/v1/reactions/{targetType}/{targetRef}/{reactionKey}` | `RequireSession`（Cookie 写校验 `Origin`） | 幂等 · `admission.Interaction` 限流 | 移除当前用户对多态目标的指定表情回应 |
| `POST /api/v1/reactions/{targetType}/{targetRef}/coins` | `RequireActiveSession`（非禁言；不可投给本人作品） | 非幂等扣账 · `admission.Guarded` 限流 | 向目标作品原子投递 `1` 或 `2` 枚硬币（单用户对单作品累计上限 `2` 枚） |
| `POST /api/v1/reactions/{targetType}/{targetRef}/triple` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 幂等协调 · `admission.Guarded` 限流 | 执行一键三连（点赞 + 投币 + 视频默认收藏夹），重复触发零重复扣费 |
| `GET /api/v1/me/likes` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前账号最近点赞的作品列表（支持按 `targetType` 过滤） |
| `GET /api/v1/me/coins/wallet` | `RequireSession` | 只读 · `Cache-Control: no-store` | 查询当前账号硬币余额、今日签到领币状态及创作者获币经验/收益权重 |
| `POST /api/v1/me/coins/daily-grant` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 按 UTC 自然日幂等 · `admission.Guarded` 限流 | 领取每日登录赠送的 `+1` 枚硬币 |
| `GET /api/v1/me/coins/history` | `RequireSession` | 只读 · `Cache-Control: no-store` | 分页查询当前账号最近投币的作品记录（支持按 `targetType` 过滤） |
| `GET /api/v1/users/{uid}/likes` | `Optional`（受目标用户点赞列表隐私与双向拉黑约束） | 只读 | 分页查询指定 `uid` 用户的公开点赞作品列表 |
| `GET /api/v1/users/{uid}/coins` | `Optional`（受目标用户投币列表隐私与双向拉黑约束） | 只读 | 分页查询指定 `uid` 用户的公开最近投币作品列表 |
| `GET /api/v1/admin/users/{uid}/coins/wallet` | `RequirePermission`（`admin.users.read`） | 只读 · `Cache-Control: no-store` | 管理端查看目标用户的虚拟硬币钱包余额、今日签到状态与创作者获币权重 |
| `POST /api/v1/admin/users/{uid}/coins/grant` | `RequirePermission`（`admin.users.write`） | 非幂等 · `admission.Guarded` 限流 · 审计 `reactions.admin.coin_grant` | 管理端向目标用户发放 `1–10000` 枚硬币并写入流水账本 |

## 能力详解与调用示例

### 16 键多态表情回应与目标寻址约定

- **多态寻址（`{targetType}/{targetRef}`）**：
  - `{targetType}` 限定为 `video`、`moment`、`article`、`comment`、`illustration`、`post`、`answer`、`podcast`、`entry`、`manga`、`photo`、`question`、`poll`、`debate` 十四种枚举；
  - `{targetRef}` 为 `1–128` 字符且不含空白/控制符的目标标识：当 `targetType="video"` 时，同时兼容数字 `videoId`、`DK1...` 公开短号或视频内部 `UUID`，服务端通过 `videos.resolver@1` 统一归一为标准 `targetId` 后落库，因此使用任一形式访问均指向同一份计数。
- **16 个标准 `reactionKey` 枚举**：
  `like`、`love`、`haha`、`wow`、`sad`、`angry`、`fire`、`clap`、`star`、`rocket`、`heart`、`cry`、`party`、`thinking`、`100`、`sparkles`。同一账号可在同一目标上同时点亮多个不同的 `reactionKey`；其中 `like` 同步维护独立的 `likeCount`、`viewerLiked` 与个人点赞作品历史列表。

### 硬币投递账本与幂等一键三连编排

- **单次投币（`POST .../coins`）与创作者激励联动**：
  - 请求体必填 `{"amount": 1}` 或 `{"amount": 2}`；禁止给本人自己的作品投币（返回 `422 reactions.cannot_coin_own_work`）。
  - 同一用户对同一目标累计最多投 `2` 枚硬币（例如先投 `1` 枚后可再补投 `1` 枚；若已投满 `2` 枚或本次叠加后超过 `2` 枚，返回 `409 reactions.coin_limit_reached`）。
  - 扣款在 MongoDB 事务内原子校验 `balance >= amount`（不足返回 `409 reactions.insufficient_coins`），生成 `UUIDv7` 流水号 `ledgerEntryId`，并为目标创作者累加每币 `+10` 点 `creatorExp` 与 `+1` 点 `creatorRevenueWeight`。
- **一键三连（`POST .../triple`）的幂等补偿特征**：
  - 请求体可选 `{"coins": 1}`（默认 `1`，可选 `1` 或 `2`；注意字段名为 `coins` 而非投币接口的 `amount`）。
  - 三步在同一协调流程中幂等收敛：
    1. **点赞**：若未赞则新增 `like`（`likeAdded: true`），已赞则跳过；
    2. **投币**：若此前从未对该目标投过币且非本人作品，则扣除 `coins` 枚硬币（`coinsAdded: coins`）；若此前已投过任意数量硬币，则**不再重复扣币**（返回 `coined: true, coinsAdded: 0`）；若系作者本人对自己作品长按三连，自动跳过投币步骤（`coined: false, coinsAdded: 0`）且不报错，继续完成点赞与收藏；
    3. **默认收藏**：当 `targetType="video"` 且选集装配了收藏扩展时，幂等加入当前用户的默认收藏夹并返回 `favorited: true` 与 `favoriteId`。
- **每日签到领币（`POST /api/v1/me/coins/daily-grant`）**：按 UTC 日历日（`YYYY-MM-DD`）判重，当日首次调用发放 `+1` 枚硬币（`granted: true, amount: 1`），同日重复调用幂等返回 `200 OK`（`granted: false, amount: 0`）。

请求示例（对视频执行长按一键三连）：

```http
POST /api/v1/reactions/video/DK1a2B3c4D5e/triple HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example
Cookie: dokidoki_session=<opaque-session>

{
  "coins": 2
}
```

响应示例（`200 OK`）：

```json
{
  "data": {
    "liked": true,
    "likeAdded": true,
    "coined": true,
    "coinsAdded": 2,
    "totalCoinsGiven": 2,
    "balance": 18,
    "favorited": true,
    "favoriteId": 4021,
    "favoriteAdded": true,
    "summary": {
      "targetType": "video",
      "targetId": "104208",
      "likeCount": 129,
      "totalReactions": 145,
      "counts": {
        "like": 129,
        "fire": 16
      },
      "coinCount": 86,
      "viewerReactions": ["like"],
      "viewerLiked": true,
      "viewerCoins": 2
    }
  }
}
```

## 错误示范与排障

### 混淆单次投币（`amount`）与一键三连（`coins`）的请求体字段名，或向本人作品调用单次投币

- **错误写法**：
  1. 调用 `POST /api/v1/reactions/video/104208/triple` 时发送 `{"amount": 2}`；
  2. 作者本人对自己的作品直接调用 `POST /api/v1/reactions/video/104208/coins`。
- **错误响应（`400 Bad Request` / `422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "reactions.cannot_coin_own_work",
      "message": "You cannot tip coins to your own work.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：严格 JSON 解码器拒绝未知字段，`/coins` 使用 `amount`，`/triple` 使用 `coins`；前端播放器在检测到当前登录者 `uid` 与作者 `uid` 一致时应禁用单次投币入口。

### 未检查 `viewerCoins` 重复调用 `/coins` 触发单作品上限冲突或余额不足

- **错误写法**：用户已向某作品投过 `1` 枚硬币（`summary.viewerCoins == 1`），前端仍默认提交 `{"amount": 2}`，或钱包 `balance == 0` 时直接发起投币。
- **错误响应（`409 Conflict`）**：
  ```json
  {
    "error": {
      "code": "reactions.coin_limit_reached",
      "message": "You have reached the maximum coin limit for this work.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：投币面板打开时应根据 `2 - summary.viewerCoins` 计算剩余可投额度（当 `viewerCoins == 1` 时仅允许选 `1` 枚，`viewerCoins == 2` 时展示“已投满”）；遇到 `409 reactions.insufficient_coins` 时引导用户前往领取每日登录硬币。

### 传入直接的 Unicode Emoji 字符作为路径 `{reactionKey}`

- **错误写法**：发送 `PUT /api/v1/reactions/moment/0194.../🔥`（直接拼接 Emoji 符号而非受控 ASCII 键名）。
- **错误响应（`422 Unprocessable Entity`）**：
  ```json
  {
    "error": {
      "code": "reactions.invalid_reaction_key",
      "message": "Unsupported reaction key.",
      "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
    }
  }
  ```
- **原因与正确写法**：`{reactionKey}` 仅接受 `16` 个预定义标识符（例如火焰对应 `fire`、满分对应 `100`、闪光对应 `sparkles`），前端表情面板负责完成图标到标识符的双向映射。

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `reactions.invalid_target_type` | `422` | 路径或查询参数 `targetType` 不属于受支持的十四类内容体裁 | 检查目标体裁枚举拼写 |
| `reactions.invalid_target_ref` | `422` | `{targetRef}` 为空、超过 `128` 字符、包含空白/控制字符，或格式无法被对应体裁解析器识别 | 传入合法的 `videoId`、`DK1` 短码或 `UUID` |
| `reactions.invalid_reaction_key` | `422` | `{reactionKey}` 不属于 `16` 个受控表情键名之一 | 使用受控英文/数字表情键名 |
| `reactions.invalid_coin_amount` | `422` | 投币/三连币数不在 `[1, 2]` 内，或管理端发币数量不在 `[1, 10000]` 内 | 限制投币选择器为 `1` 或 `2` |
| `reactions.invalid_uid` | `422` | 用户路径参数 `{uid}` 不是正整数 | 校验路由参数为正整数公开 `uid` |
| `reactions.invalid_pagination` | `422` | `page < 1`、`pageSize` 超出 `[1, 100]` 或排序字段不受支持 | 重置为默认分页 `page=1&pageSize=20` |
| `reactions.invalid_input` | `422` | 管理端发币 `reason` 超过 `200` 个 Unicode 字符 | 将发币备注裁剪至 `200` 字符以内 |
| `reactions.cannot_coin_own_work` | `422` | 当前登录用户尝试通过 `/coins` 给自己的作品投币 | 对本人作品禁用投币按钮 |
| `reactions.blocked` | `403` | 当前用户与目标作者（或被查看主页的用户）之间存在双向拉黑关系 | 提示因拉黑设置无法执行该互动 |
| `reactions.privacy_restricted` | `403` | 目标用户的隐私设置隐藏了其公开点赞列表或公开投币记录 | 展示“该用户已隐藏点赞/投币列表”空状态 |
| `reactions.target_not_found` | `404` | `{targetType}/{targetRef}` 指向的作品不存在、未发布或已删除 | 提示目标内容不存在或已下架 |
| `reactions.user_not_found` | `404` | `{uid}` 对应的目标用户不存在 | 提示用户不存在 |
| `reactions.coin_limit_reached` | `409` | 本次投币数加上已投币数超过单作品 `2` 枚硬币上限 | 刷新互动栏 `viewerCoins` 并提示已达单稿件投币上限 |
| `reactions.insufficient_coins` | `409` | 当前账号硬币钱包余额不足以支付本次投币或首次三连扣币 | 提示硬币余额不足，可引导领取每日签到硬币 |
| `reactions.rate_limited` | `429` | 触发互动通道或账本写通道频控（附 `Retry-After` 头） | 按 `Retry-After` 秒数退避冷却 |
| `reactions.service_unavailable` | `503` | 账本事务、目标解析器或缓存存储暂时不可用 | 提示服务繁忙并回滚前端乐观更新状态 |
