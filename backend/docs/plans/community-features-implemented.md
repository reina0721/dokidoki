# 全形态综合社区网站 · 已实现功能清单

[← 文档中心](../README.md) · [⇄ 切换至：未实现功能清单（待建勾选池）](community-features-unimplemented.md) · [五大业务域目录](../specs/domain-catalog.md)

本文档清点并归档当前仓库 `HEAD` 源码已真实落地的全部社区产品与平台底座能力，与同目录的 [未实现功能清单（待建勾选池）](community-features-unimplemented.md) 保持 **16 大一级能力域 1:1 章节对齐**。

---

## 归档准则与现状说明

1. **只认真实落盘源码**：仅收录已在 [`backend/extensions/`](../../extensions)、[`backend/cmd/`](../../cmd)、[`backend/contracts/`](../../contracts) 与 [`backend/tools/`](../../tools) 落盘实现的能力；每条记录均标注具体模块路径与当前实现边界。
2. **前后端分离盘点**：当前仓库仅落地后端服务与工具链，配套 `web/` 用户端与 `console/` 管理台前端尚未建仓（对应前端页面已单列在 [未实现功能清单 §16.1](community-features-unimplemented.md#161-全端客户端形态与现有后端接口配套页面) 供按需勾选）。
3. **联动流转规则**：当 [未实现功能清单](community-features-unimplemented.md) 中被勾选派单的新能力研发验收合入后，将该条目从待建池移入本文件对应章节并补充真实源码路径与边界说明。

---

## 已实现能力统计总览

| 序号 | 一级能力域 | 已实现 `[x]` | 当前已落地核心模块 |
|---:|---|---:|---|
| 一 | 账号体系、身份认证与账户安全 | 11 | `identity/{accounts,verification,invitations}`、`integrations/maildelivery`、`cmd/mail-delivery-ops` |
| 二 | 个人主页、身份形象与用户偏好设置 | 5 | `identity/{profiles,avatars}`、`library/assets` |
| 三 | 多元内容载体（视频/图文/专栏/圈子/问答/条目/音频/共创） | 3 | `video/videos` |
| 四 | 媒体上传、云端处理与多体裁消费体验 | 3 | `integrations/{videoupload,imageupload}`、`library/assets`、`video/videos` |
| 五 | 内容互动、情感表态与弹幕共鸣 | 8 | `video/{comments,votes,danmaku}` |
| 六 | 直播、语聊派对与实时同屏互动 | 0 | — |
| 七 | 个人资料库、收藏夹与消费历史沉淀 | 4 | `library/{favorites,history}` |
| 八 | 社交关系链、内容屏蔽与即时通讯（IM） | 6 | `community/{relationships,feedgroups,blocking}`、`platform/patterncheck` |
| 九 | 全渠道消息通知与订阅触达中心 | 0 | — |
| 十 | 信息流分发、个性化推荐与榜单发现 | 2 | `community/feed`、`video/videos` |
| 十一 | 全站综合搜索、多语言标签与话题广场 | 2 | `integrations/videosearch`、`video/tags`、`cmd/video-index-{worker,ops}` |
| 十二 | 创作者工作台（Creator Studio）与数据洞察 | 1 | `video/videos` |
| 十三 | 社区文化、成长激励与荣誉装扮体系 | 1 | `identity/accounts`、`video/videos`（跳跃发号底座） |
| 十四 | 商业化生态与创作者多元变现 | 0 | — |
| 十五 | 社区治理、信任安全（Trust & Safety）与反作弊风控 | 6 | `video/*`、`identity/*`、`platform/{sessionguard,webpolicy}`、`integrations/releasefeed` |
| 十六 | 多端客户端、国际化无障碍、运营活动、开放生态与运维底座 | 12 | `expression`、`rbac`、`audit*`、`secrets`、`hotcache`、`systemupdate`、`localrelease` |
| **合计** | **16 大全景能力域** | **64** | **四象限 45 个扩展叶 + 6 个可执行进程** |

---

## 一、账号体系、身份认证与账户安全

### 1.1 注册准入与邀请机制
- [x] **邮箱验证码 + 密码注册与邮箱可用性实时预检**（后端 API 已实现，前端未建：[`identity/accounts`](../../extensions/domains/identity/accounts) 提供 `POST /api/v1/auth/register` 与 `GET /api/v1/accounts/availability`，邮箱大小写不敏感唯一、密码上限 1024 字节，注册成功直接建立初始会话）
- [x] **邀请码生成、冷却配额限制、注册原子认领与管理端反查吊销**（后端 API 已实现，前端未建：[`identity/invitations`](../../extensions/domains/identity/invitations) 当前强制注册必填 `ABCD-1234-EFGH` 格式邀请码并在注册事务内原子核销；注册满 7 天用户每 7 天可签发 1 枚邀请码，支持公开可用性查询及管理端反查使用者与禁用）

### 1.2 登录方式与无密码认证
- [x] **邮箱 + 密码登录与 Argon2id 抗暴力哈希校验**（后端 API 已实现，前端未建：[`identity/accounts`](../../extensions/domains/identity/accounts) 默认 `m=64MiB, t=3, p=2` 常量时间比对并受并发信号量保护，签发默认 30 天 `HttpOnly` 单会话 Cookie `dokidoki_session` 且兼容 `Authorization: Bearer` 令牌）

### 1.3 多因素认证（2FA）与验证投递
- [x] **TOTP 动态口令验证器应用两步绑定、登录挑战校验与安全解绑**（后端 API 已实现，前端未建：[`identity/verification`](../../extensions/domains/identity/verification) 标准 RFC 6238 `otpauth://` 签发确认、登录挑战与每日错误锁定）
- [x] **2FA 一次性备用验证码与主恢复码签发及单次核销**（后端 API 已实现，前端未建：[`identity/verification`](../../extensions/domains/identity/verification) 启用 TOTP 时一次性返回 5 枚 6 位单次备用码与 1 枚 24 位重置主恢复码，主恢复码登录自动重置损坏的 TOTP 设备）
- [x] **邮箱二次验证（Email 2FA）开启、登录二次校验与解绑**（后端 API 已实现，前端未建：[`identity/verification`](../../extensions/domains/identity/verification) 支持与 TOTP 互斥启用）
- [x] **多场景邮件验证码限频预留与持久投递收据对账**（后端 API 与运维 CLI 已实现，前端未建：[`identity/verification`](../../extensions/domains/identity/verification) + [`integrations/maildelivery`](../../extensions/integrations/maildelivery) + [`cmd/mail-delivery-ops`](../../cmd/mail-delivery-ops) 覆盖注册、登录、改密、找回密码、换绑邮箱、关闭 2FA 场景，55 秒冷却与每日配额门控，SMTP 强制 STARTTLS）

### 1.4 会话管理、凭据变更与账户生命周期
- [x] **内外用户主键彻底解耦（内部不可变 UUIDv7 `accountId` + 公开正整数 `uid`）**（后端已实现：[`identity/accounts`](../../extensions/domains/identity/accounts) 全站跨模块持久化外键绑定 `accountId`）
- [x] **多设备活跃会话列表查询、单端远程踢下线与全端一键登出**（后端 API 已实现，前端未建：[`identity/accounts`](../../extensions/domains/identity/accounts) 记录 `userAgent`、创建/最近活跃/过期时间及当前会话标识，支持 `DELETE /api/v1/me/sessions/{sessionId}` 与 `POST /api/v1/auth/logout-all?keepCurrent=`）
- [x] **已登录修改密码与未登录找回重置密码（自动吊销关联活跃会话）**（后端 API 已实现，前端未建：[`identity/accounts`](../../extensions/domains/identity/accounts) 在线改密保留当前端并踢出其他端，忘记密码重置强制吊销全端会话）
- [x] **双重验证码校验安全换绑邮箱**（后端 API 已实现，前端未建：[`identity/accounts`](../../extensions/domains/identity/accounts) `PATCH /api/v1/me/email` 同时核验登录密码、原账号 2FA/邮箱码与新邮箱验证码）

---

## 二、个人主页、身份形象与用户偏好设置

### 2.1 个人资料与空间主页展示
- [x] **公开个人资料维护与多语种用户名规范化唯一查重**（后端 API 已实现，前端未建：[`identity/profiles`](../../extensions/domains/identity/profiles) 支持 1–20 字符拉丁/中日韩 `username` NFC 归一查重、`nickname` 昵称、`avatar` 头像、`bannerImage` 头图字段、`signature` 个性签名、`gender` 性别与 `birthday` 生日）
- [x] **个人头像受控直传预签名会话与资产原子挂载**（后端 API 已实现，前端未建：[`identity/avatars`](../../extensions/domains/identity/avatars) `POST /api/v1/avatars/upload-sessions` + [`library/assets`](../../extensions/domains/library/assets)）
- [x] **个人资料修改待审标记与管理端审核、代改及违规一键清空**（后端 API 已实现，管理台前端未建：[`identity/profiles`](../../extensions/domains/identity/profiles) `/api/v1/admin/users*`）

### 2.3 隐私权限与浏览外观偏好
- [x] **关注列表、粉丝列表与公开收藏夹三级可见性隐私控制**（后端已实现并强制拦截，前端未建：[`identity/profiles`](../../extensions/domains/identity/profiles) `privacy.{favorites,following,followers}` 支持所有人 `public`、仅关注者 `followers`、仅自己 `private`；另有 `history`、`linkedAccounts`、`website` 隐私枚举字段落库）
- [x] **跨端个人语言、时区、单位制、主题外观与防打扰浏览偏好持久化**（后端持久化 API 已实现，前端渲染未建：[`identity/profiles`](../../extensions/domains/identity/profiles) `GET/PATCH /api/v1/me/settings` 存储 `locale`、`timezone`、`unitSystem`、`reducedMotion`、深浅色与自定义主题色 `themeType`/`themeColor`/`wallpaper`、省流模式 `dataSaverMode`、关闭搜索推荐 `noSearchRecommendations`、关闭相关视频 `noRelatedVideos`、关闭最近搜索 `noRecentSearch`、暂停观看历史 `noViewHistory`、新窗口打开 `openInNewWindow` 等）

---

## 三、多元内容载体（视频、图文、专栏、圈子、问答、条目、音频与共创）

### 3.1 长中短视频与剧集创作
- [x] **单 P 与多 P 分集视频（1–100 P）投稿发布、元数据编辑与归档删除**（后端 API 已实现，前端未建：[`video/videos`](../../extensions/domains/video/videos) 支持标题、5000 字简介、封面、分类字段、版权声明及原作者/原链接、最多 20 个标签、多 P 列表与时长）
- [x] **视频先审后发状态流转（待审 `pending` → 批准分配 `videoId` 上架 `published` / 附理由驳回 `rejected` → 修改重审）**（后端 API 已实现，前端未建：[`video/videos`](../../extensions/domains/video/videos)）
- [x] **视频双轨公开寻址（单调正整数 `videoId` 与无状态可逆 12 位 `DK1...` 短码数学双射互转，兼容草稿 `videoUuid`）**（后端已实现：[`video/videos`](../../extensions/domains/video/videos)）

---

## 四、媒体上传、云端处理与多体裁消费体验

### 4.1 媒体上传与云端转码处理管线
- [x] **基于标准 TUS 1.0.0 协议的大体积视频分片断点续传直传会话签发**（后端 API 已实现，前端未建：[`video/videos`](../../extensions/domains/video/videos) `POST /api/v1/videos/upload-sessions` + [`integrations/videoupload`](../../extensions/integrations/videoupload) 签发带 `Location` 的直传会话）
- [x] **头像、视频封面与关注分组封面受控直传预签名授权及两阶段资产预约对账**（后端已实现：[`library/assets`](../../extensions/domains/library/assets) + [`integrations/imageupload`](../../extensions/integrations/imageupload) 660 秒短期上传令牌与业务事务所有权强校验）

### 4.2 现代视频播放器与观影体验
- [x] **视频有效播放量去重上报与内存攒批异步落库**（后端 API 已实现，播放器前端未建：[`video/videos`](../../extensions/domains/video/videos) `POST /api/v1/videos/{videoRef}/views` 按登录账号或匿名 `IP+UA` 哈希 6 小时窗口去重，每 3 秒或满 32 部作品批量刷盘）

---

## 五、内容互动、情感表态与弹幕共鸣

### 5.1 评论发布、楼中楼与富媒体表达
- [x] **视频单层纯文本评论发布与单调递增不可篡改楼层号（`1L, 2L...`）原子分配**（后端 API 已实现，前端未建：[`video/comments`](../../extensions/domains/video/comments) 1–2000 字符纯文本评论及离线楼层对账修复）
- [x] **视频评论按楼层号或发布时间正序 / 倒序分页加载**（后端 API 已实现，前端未建：[`video/comments`](../../extensions/domains/video/comments)）
- [x] **评论发送者自删、视频作者（UP 主）控评删除与管理员删除归档**（后端 API 已实现，前端未建：[`video/comments`](../../extensions/domains/video/comments) 事务归档至 `removed-video-comments` 并清理关联赞踩）

### 5.2 点赞、投币与多元情感表态
- [x] **视频幂等点赞 / 点踩状态设定与撤销、预聚合计数及 5 秒热点缓存**（后端 API 已实现，前端未建：[`video/votes`](../../extensions/domains/video/votes)）
- [x] **视频评论幂等点赞 / 点踩与事务差量计数维护**（后端 API 已实现，前端未建：[`video/comments`](../../extensions/domains/video/comments)）

### 5.3 视频弹幕与跨体裁弹幕系统
- [x] **视频时间点弹幕发射（支持滚动 / 顶部 / 底部三种位置、十六进制颜色、小中大字号与彩虹弹幕标记）**（后端 API 已实现，播放器前端未建：[`video/danmaku`](../../extensions/domains/video/danmaku) 1–200 字符）
- [x] **视频弹幕按播放时间窗口（`fromSeconds`–`toSeconds`）有界拉取与观看者屏蔽规则实时过滤**（后端 API 已实现，前端未建：[`video/danmaku`](../../extensions/domains/video/danmaku)）
- [x] **弹幕发送者撤回、视频作者删除与管理员审核清理归档**（后端 API 已实现，前端未建：[`video/danmaku`](../../extensions/domains/video/danmaku)）

---

## 六、直播、语聊派对与实时同屏互动

> 当前仓库暂无已落地条目，待建项见 [未实现功能清单 §六](community-features-unimplemented.md#六直播语聊派对与实时同屏互动)。

---

## 七、个人资料库、收藏夹与消费历史沉淀

### 7.1 收藏夹与跨用户订阅
- [x] **多收藏夹创建、编辑、删除与公开 / 私密可见性设置**（后端 API 已实现，前端未建：[`library/favorites`](../../extensions/domains/library/favorites) 支持标题、500 字简介、封面字段及按创建/更新时间排序）
- [x] **视频幂等加入 / 移出收藏夹与跨用户公开收藏夹浏览**（后端 API 已实现，前端未建：[`library/favorites`](../../extensions/domains/library/favorites) 联动用户隐私开关与双向拉黑保护）

### 7.2 稍后再看、历史记录与个人笔记
- [x] **浏览与观看历史自动/主动记录、字符串进度锚点（`anchor`）保存及按日分片合并缓冲**（后端 API 已实现，前端未建：[`library/history`](../../extensions/domains/library/history) 支持 `video`/`photo` 目标类型，上报播放量时联动 `noViewHistory` 免记录偏好自动跳过）
- [x] **个人历史记录关键词安全搜索、单条删除与一键清空**（后端 API 已实现，前端未建：[`library/history`](../../extensions/domains/library/history)）

---

## 八、社交关系链、内容屏蔽与即时通讯（IM）

### 8.1 关注关系链与分组管理
- [x] **幂等关注 / 取消关注（默认上限 2000）、预聚合关注粉丝计数及主客态互关状态查询**（后端 API 已实现，前端未建：[`community/relationships`](../../extensions/domains/community/relationships) 返回 `isFollowing` 与 `isFollowedBy`）
- [x] **关注列表与粉丝列表分页查询（执行目标用户三级隐私开关与双向拉黑拦截）**（后端 API 已实现，前端未建：[`community/relationships`](../../extensions/domains/community/relationships)）
- [x] **自定义关注分组 CRUD、成员增删（上限 500）、分组封面直传及管理端待审分组审核**（后端 API 已实现，前端未建：[`community/feedgroups`](../../extensions/domains/community/feedgroups)）

### 8.2 多维拉黑与全站内容屏蔽过滤
- [x] **双向用户拉黑（自动解除双方互相关注，双向阻断主页/收藏查看及关注/评论/弹幕/投票全部交互）**（后端 API 已实现，前端未建：[`community/blocking`](../../extensions/domains/community/blocking) `user` 规则，单账号上限 500）
- [x] **单向用户隐藏 / 静音（不解除关注、不惊动对方，仅从自身视频列表、关注流、评论与弹幕视图中静默过滤）**（后端 API 已实现，前端未建：[`community/blocking`](../../extensions/domains/community/blocking) `hide_user` 规则，单账号上限 500）
- [x] **按标签、关键词与防 ReDoS 安全正则表达式（5ms 超时熔断）全站内容与弹幕评论屏蔽过滤**（后端 API 已实现，前端未建：[`community/blocking`](../../extensions/domains/community/blocking) + [`platform/patterncheck`](../../extensions/platform/patterncheck)，支持最多 100 标签、200 关键词、3 条正则及过滤后自动回补分页）

---

## 九、全渠道消息通知与订阅触达中心

> 当前仓库暂无已落地条目，待建项见 [未实现功能清单 §九](community-features-unimplemented.md#九全渠道消息通知与订阅触达中心)。

---

## 十、信息流分发、个性化推荐与榜单发现

### 10.1 关注时间线与频道分区流
- [x] **关注创作者与指定关注分组的视频时间倒序信息流（支持游标分页与页码分页双模式，自动应用拉黑/标签/正则屏蔽过滤）**（后端 API 已实现，前端未建：[`community/feed`](../../extensions/domains/community/feed) `GET /api/v1/feed`）
- [x] **全站已发布视频按最新上传或历史累计播放量分页列表，支持按作者 UID 与多标签交集筛选**（后端 API 已实现，前端未建：[`video/videos`](../../extensions/domains/video/videos) `GET /api/v1/videos`）

---

## 十一、全站综合搜索、多语言标签与话题广场

### 11.1 跨体裁综合搜索与高级筛选
- [x] **基于 Elasticsearch 的视频关键词全文检索（标题 `^3`、标签 `^2`、简介加权匹配与相关性排序）及持久意向后台索引对账守护进程**（后端 API、守护进程与修复 CLI 已实现，前端未建：[`integrations/videosearch`](../../extensions/integrations/videosearch) + [`cmd/video-index-worker`](../../cmd/video-index-worker) + [`cmd/video-index-ops`](../../cmd/video-index-ops)，ES 故障时安全返回 `503`）

### 11.2 多语言标签体系与热点话题广场
- [x] **多语言 UGC 视频标签创建、多语种主名与别名维护、按请求语言动态协商展示名、关键词检索及管理端清理**（后端 API 已实现，前端未建：[`video/tags`](../../extensions/domains/video/tags) 单标签支持最多 32 种语言译名与别名）

---

## 十二、创作者工作台（Creator Studio）与数据洞察

### 12.1 跨体裁创作管理与排期工具
- [x] **创作者个人视频稿件列表查询（查看待审 `pending`、已发布 `published`、已驳回 `rejected` 状态及具体驳回原因）**（后端 API 已实现，前端未建：[`video/videos`](../../extensions/domains/video/videos) `GET /api/v1/me/videos`）

---

## 十三、社区文化、成长激励与荣誉装扮体系

### 13.2 勋章博物馆、靓号与节庆彩蛋文化
- [x] **用户 `uid` 与视频 `videoId` 的 O(1) 区间跳跃发号器底座及管理员过审指定 `videoId` 能力**（后端底层已实现，靓号规则配置与兑换前端未建：[`identity/accounts`](../../extensions/domains/identity/accounts)、[`video/videos`](../../extensions/domains/video/videos)）

---

## 十四、商业化生态与创作者多元变现

> 当前仓库暂无已落地条目，待建项见 [未实现功能清单 §十四](community-features-unimplemented.md#十四商业化生态与创作者多元变现)。

---

## 十五、社区治理、信任安全（Trust & Safety）与反作弊风控

### 15.1 内容审核工作流与多模态安全检测
- [x] **视频先审后发人工审核队列（待审列表查询、审核批准发布、附原因驳回、违规作品下架归档）**（后端 API 已实现，管理台前端未建：[`video/videos`](../../extensions/domains/video/videos) `/api/v1/admin/videos*`）
- [x] **用户公开资料与关注分组名称/封面修改后待审标记及管理端审批/重置**（后端 API 已实现，管理台前端未建：[`identity/profiles`](../../extensions/domains/identity/profiles)、[`community/feedgroups`](../../extensions/domains/community/feedgroups)）
- [x] **管理员对违规评论、弹幕与标签的强制删除归档**（后端 API 已实现，管理台前端未建：[`video/comments`](../../extensions/domains/video/comments)、[`video/danmaku`](../../extensions/domains/video/danmaku)、[`video/tags`](../../extensions/domains/video/tags)）

### 15.2 用户举报、阶梯处罚与申诉众裁
- [x] **账号阶梯封控机制（支持定时自动到期或永久「禁言 `muted`」与「封禁 `banned`」：禁言保留只读浏览与安全自服务但阻断全部 UGC 写入；封禁立即吊销全端会话并降级匿名；支持封控列表查询与解封）**（后端 API 已实现，管理台前端未建：[`identity/accounts`](../../extensions/domains/identity/accounts) + [`platform/sessionguard`](../../extensions/platform/sessionguard)）

### 15.3 接口限流、反作弊与网络安全防护
- [x] **分业务等级（登录、注册、发信、上传签发、凭据变更、写操作、高频交互、公开查询 8 类）的 IP + 账号双维度令牌桶限流与在途并发门控**（后端已实现：[`platform/webpolicy`](../../extensions/platform/webpolicy) 超限返回 `429` 与 `Retry-After`）
- [x] **Cookie 写请求同源 Origin / CSRF 强制拦截、严格凭证化 CORS 白名单、1 MiB 请求体上限、未知 JSON 字段强拒绝与外部源双层防 SSRF 拨号拦截**（后端已实现：[`platform/sessionguard`](../../extensions/platform/sessionguard)、[`platform/webpolicy`](../../extensions/platform/webpolicy)、[`integrations/releasefeed`](../../extensions/integrations/releasefeed)）

---

## 十六、多端客户端、国际化无障碍、运营活动、开放生态与运维底座

### 16.2 国际化多语言（i18n）与无障碍体验（a11y）
- [x] **无状态 BCP-47 多语言请求协商与去中心化单叶词条/富模板引擎**（后端已实现：[`platform/expression`](../../extensions/platform/expression) + [`contracts/expression`](../../contracts/expression) 支持 `?locale=` 与 `Accept-Language` 协商、简繁脚本自动归一及 `Content-Language` 响应头；19 个业务叶与 3 个平台叶内置 `en`、`zh-Hans` 双语词条，验证邮件内置 `en`、`zh-Hans`、`zh-Hant`、`yue`、`ja`、`ko`、`vi`、`id`、`fr` 共 9 语种 HTML/纯文本双格式模板）
- [x] **减弱动态效果（`reducedMotion`）、公英制单位（`unitSystem`）与 IANA 时区用户偏好存储契约**（后端 API 已实现，前端视觉适配未建：[`identity/profiles`](../../extensions/domains/identity/profiles)）

### 16.4 开放平台、API / Webhook / Bot 与内容协议生态
- [x] **全站 HTTP 路由 1:1 自动化静态拼装标准 OpenAPI 3.1.0 规范文档与契约表面防破坏锁**（后端工具链已实现：[`tools/extcatalog`](../../tools/extcatalog) `openapi` 命令与 [`tools/surfacecheck`](../../tools/surfacecheck) 表面锁）

### 16.5 管理控制台权限（RBAC）、安全审计与密钥管控
- [x] **基于点分逻辑权限码的动态角色权限管理（权限与角色 CRUD、用户角色指派、撤权时自动强制吊销被降权用户全端会话）**（后端 API 已实现，管理台前端未建：[`identity/rbac`](../../extensions/domains/identity/rbac) `/api/v1/admin/rbac*`）
- [x] **独立审计数据库 + 本地 `bbolt` 预写重试日志（WAL）管理动作与高敏安全事件不可丢失持久审计**（后端已实现：[`platform/audit`](../../extensions/platform/audit) + [`system/auditstore`](../../extensions/system/auditstore)）
- [x] **强制仅限 `Bearer` 令牌且绕过缓存直查主库的白名单逻辑密钥只读受控查询**（后端 API 已实现：[`site/secrets`](../../extensions/domains/site/secrets) + [`integrations/secretreader`](../../extensions/integrations/secretreader) 对接 AWS Secrets Manager）

### 16.6 高可用缓存、数据维护、可观测性与平滑自更新底座
- [x] **单实例有界内存热点缓存（`otter/v2` + `singleflight` 合并回源 + 代际围栏防并发写脏回填）**（后端已实现：[`system/hotcache`](../../extensions/system/hotcache)）
- [x] **外部依赖调用超时控制、最大在途并发信号量与 `gobreaker` 熔断器隔离门控**（后端已实现：[`system/dependency`](../../extensions/system/dependency) + [`system/outboundhttp`](../../extensions/system/outboundhttp)）
- [x] **离线数据库索引漂移巡检、发号序列与预聚合计数断点续跑对账修复、数据留存统计与跨叶孤儿媒体资产盘点 CLI**（后端已实现：[`cmd/data-maintenance`](../../cmd/data-maintenance) 及副本集备份恢复演练 [`tools/recoverydrill`](../../tools/recoverydrill)）
- [x] **进程存活（`/healthz`）与数据库写主节点就绪探针（`/readyz`）、Prometheus 低基数指标、W3C 分布式追踪（Zipkin v2 导出）及 mTLS 审计租约动态日志调级**（后端已实现：[`site/probes`](../../extensions/domains/site/probes)、[`system/observability`](../../extensions/system/observability)、[`system/telemetry`](../../extensions/system/telemetry)、[`system/http`](../../extensions/system/http)）
- [x] **基于离线 Ed25519 多签验签的宿主机多代际二进制平滑自更新、`/readyz` 健康门禁自动回退守护进程与管理端升级控制面**（后端 API、守护进程与签名打包工具已实现，管理台前端未建：[`site/systemupdate`](../../extensions/domains/site/systemupdate) + [`system/releasehost`](../../extensions/system/releasehost) + [`cmd/system-updater`](../../cmd/system-updater) + [`tools/localrelease`](../../tools/localrelease)）
- [x] **双架构（`linux/amd64`、`linux/arm64`）确定性零 CGO 构建、离线 `govulncheck` 源码与二进制符号漏洞扫描、CycloneDX SBOM 生成及宽松开源许可证门禁**（后端工具链已实现：[`tools/localrelease`](../../tools/localrelease)）

---

[← 文档中心](../README.md) · [⇄ 切换至：未实现功能清单（待建勾选池）](community-features-unimplemented.md) · [五大业务域目录](../specs/domain-catalog.md)
