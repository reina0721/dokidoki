# 后端服务（`backend`）· 已实现功能清单

[← 文档中心](../README.md) · [⇄ 后端待建勾选池](backend-features-unimplemented.md) · [用户前端待建池](web-features-unimplemented.md) · [管理台待建池](console-features-unimplemented.md)

本文档归档当前仓库 [`backend/`](../../../backend/README.md) 已真实落盘的全部服务端业务、接口契约、存储、检索、风控与运维底座能力，与 [后端待建勾选池](backend-features-unimplemented.md) 保持 **16 大能力域 1:1 章节对齐**。客户端页面与纯前端交互归口于独立的 `web` 与 `console` 清单，不与后端底账混排。

---

## 已实现后端能力总览

| 序号 | 一级能力域 | 已实现 `[x]` | 已落盘核心模块 |
|---:|---|---:|---|
| 一 | 账号体系、身份认证与账户安全 | 11 | `identity/{accounts,verification,invitations}`、`integrations/maildelivery`、`cmd/mail-delivery-ops` |
| 二 | 个人主页、身份形象与用户偏好设置 | 5 | `identity/{profiles,avatars}`、`library/assets` |
| 三 | 多元内容载体（视频/图文/专栏/圈子/问答/条目/音频/共创） | 3 | `video/videos` |
| 四 | 媒体上传、转码处理与播放阅读服务端支撑 | 3 | `integrations/{videoupload,imageupload}`、`library/assets`、`video/videos` |
| 五 | 内容互动、情感表态与弹幕服务端 | 8 | `video/{comments,votes,danmaku}` |
| 六 | 直播、语聊派对与实时同屏服务端 | 0 | — |
| 七 | 个人资料库、收藏夹与消费历史沉淀 | 4 | `library/{favorites,history}` |
| 八 | 社交关系链、内容屏蔽与即时通讯（IM） | 6 | `community/{relationships,feedgroups,blocking}`、`platform/patterncheck` |
| 九 | 全渠道消息通知与订阅推送服务端 | 0 | — |
| 十 | 信息流分发、个性化推荐与榜单服务 | 2 | `community/feed`、`video/videos` |
| 十一 | 全站综合搜索、多语言标签与话题服务 | 2 | `integrations/videosearch`、`video/tags`、`cmd/video-index-{worker,ops}` |
| 十二 | 创作者工作台（Creator Studio）与数据洞察服务 | 1 | `video/videos` |
| 十三 | 社区文化、成长激励与荣誉装扮服务 | 1 | `identity/accounts`、`video/videos`（区间跳跃发号底座） |
| 十四 | 商业化生态与创作者变现清结算服务 | 0 | — |
| 十五 | 社区治理、信任安全（Trust & Safety）与风控防刷 | 6 | `video/*`、`identity/*`、`platform/{sessionguard,webpolicy}`、`integrations/releasefeed` |
| 十六 | 国际化、运营配置、开放平台、管理鉴权与高可用运维底座 | 12 | `expression`、`rbac`、`audit*`、`secrets`、`hotcache`、`systemupdate`、`localrelease` |
| **合计** | **16 大后端能力域** | **64** | **四象限 45 个扩展叶 + 6 个可执行进程** |

---

## 一、账号体系、身份认证与账户安全

### 1.1 注册准入与邀请机制
- [x] **邮箱验证码 + 密码注册与邮箱唯一性预检接口**（[`identity/accounts`](../../extensions/domains/identity/accounts) `POST /api/v1/auth/register`、`GET /api/v1/accounts/availability`；邮箱大小写不敏感唯一、密码上限 1024 字节，注册成功原子签发初始会话）
- [x] **邀请码生成、冷却配额控制、注册事务原子核销与管理端反查禁用接口**（[`identity/invitations`](../../extensions/domains/identity/invitations) 当前强制注册必填 `ABCD-1234-EFGH` 邀请码；满 7 天账号每 7 天限签发 1 枚，支持公开可用性查询及管理端反查使用者与吊销）

### 1.2 登录方式与无密码认证
- [x] **邮箱 + 密码登录与 Argon2id 抗暴力哈希校验**（[`identity/accounts`](../../extensions/domains/identity/accounts) 默认 `m=64MiB, t=3, p=2` 常量时间比对与并发信号量保护，签发默认 30 天 `HttpOnly` 单会话 Cookie `dokidoki_session` 并兼容 `Authorization: Bearer` 令牌）

### 1.3 多因素认证（2FA）与验证投递
- [x] **TOTP 动态口令验证器两步绑定、登录挑战核验与解绑接口**（[`identity/verification`](../../extensions/domains/identity/verification) 标准 RFC 6238 `otpauth://` 签发确认、登录挑战与每日错误锁定）
- [x] **2FA 一次性备用验证码与主恢复码签发及单次 CAS 核销**（[`identity/verification`](../../extensions/domains/identity/verification) 启用 TOTP 时返回 5 枚 6 位单次备用码与 1 枚 24 位重置主恢复码，主恢复码登录自动重置损坏的 TOTP 设备）
- [x] **邮箱二次验证（Email 2FA）开启、登录挑战与解绑接口**（[`identity/verification`](../../extensions/domains/identity/verification) 支持与 TOTP 互斥切换）
- [x] **多场景邮件验证码限频预留与持久投递收据对账**（[`identity/verification`](../../extensions/domains/identity/verification) + [`integrations/maildelivery`](../../extensions/integrations/maildelivery) + [`cmd/mail-delivery-ops`](../../cmd/mail-delivery-ops) 覆盖注册、登录、改密、找回密码、换绑邮箱、关闭 2FA 场景，55 秒冷却与每日配额门控，SMTP 强制 STARTTLS）

### 1.4 会话管理、凭据变更与账户生命周期
- [x] **内外用户主键解耦底座（内部不可变 UUIDv7 `accountId` + 公开正整数 `uid`）**（[`identity/accounts`](../../extensions/domains/identity/accounts) 全站跨叶外键绑定 `accountId`）
- [x] **多设备活跃会话列表、单端吊销与全端登出接口**（[`identity/accounts`](../../extensions/domains/identity/accounts) 记录 `userAgent`、创建/最近活跃/过期时间，提供 `DELETE /api/v1/me/sessions/{sessionId}` 与 `POST /api/v1/auth/logout-all?keepCurrent=`）
- [x] **在线修改密码与未登录找回重置密码接口（自动吊销旧会话）**（[`identity/accounts`](../../extensions/domains/identity/accounts) 在线改密踢出其余会话，找回密码重置吊销全部会话）
- [x] **双重验证码校验安全换绑邮箱接口**（[`identity/accounts`](../../extensions/domains/identity/accounts) `PATCH /api/v1/me/email` 同时核验登录密码、原账号 2FA/邮箱码与新邮箱验证码）

---

## 二、个人主页、身份形象与用户偏好设置

### 2.1 个人资料与空间主页服务
- [x] **公开个人资料读写接口与多语种用户名规范化查重**（[`identity/profiles`](../../extensions/domains/identity/profiles) 支持 1–20 字符拉丁/中日韩 `username` NFC 唯一校验、`nickname`、`avatar`、`bannerImage` 字段、`signature`、`gender` 与 `birthday`，含 L1 资料卡缓存）
- [x] **个人头像受控直传预签名会话接口与资产原子挂载**（[`identity/avatars`](../../extensions/domains/identity/avatars) `POST /api/v1/avatars/upload-sessions` + [`library/assets`](../../extensions/domains/library/assets)）
- [x] **个人资料修改待审标记与管理端资料审批、代改及违规清空接口**（[`identity/profiles`](../../extensions/domains/identity/profiles) `/api/v1/admin/users*`）

### 2.3 隐私权限与偏好云端同步服务
- [x] **关注列表、粉丝列表与公开收藏夹三级可见性隐私策略与拦截**（[`identity/profiles`](../../extensions/domains/identity/profiles) `privacy.{favorites,following,followers}` 执行 `public` / `followers` / `private` 拦截；另有 `history`、`linkedAccounts`、`website` 偏好字段持久化）
- [x] **跨端个人语言、时区、单位制、主题外观与防打扰偏好持久化接口**（[`identity/profiles`](../../extensions/domains/identity/profiles) `GET/PATCH /api/v1/me/settings` 存储 `locale`、`timezone`、`unitSystem`、`reducedMotion`、`themeType`、`themeColor`、`wallpaper`、`dataSaverMode`、`noSearchRecommendations`、`noRelatedVideos`、`noRecentSearch`、`noViewHistory`、`openInNewWindow` 等）

---

## 三、多元内容载体（视频、图文、专栏、圈子、问答、条目、音频与共创）

### 3.1 长中短视频与剧集服务
- [x] **单 P 与多 P 分集视频（1–100 P）投稿创建、元数据更新与归档删除接口**（[`video/videos`](../../extensions/domains/video/videos) 支持标题、5000 字简介、封面、分类字段、版权与原作者/原链接、最多 20 个标签、多 P 列表与时长）
- [x] **视频先审后发状态流转与管理端审核批准/驳回接口**（[`video/videos`](../../extensions/domains/video/videos) `pending` → 过审分配 `videoId` 进入 `published` / 附原因驳回 `rejected` → 修改重审）
- [x] **视频双轨公开寻址（正整数 `videoId` 与无状态可逆 12 位 `DK1...` 短码数学双射互转，兼容草稿 `videoUuid`）**（[`video/videos`](../../extensions/domains/video/videos)）

---

## 四、媒体上传、转码处理与播放阅读服务端支撑

### 4.1 媒体上传签发与资产账本
- [x] **标准 TUS 1.0.0 视频分片断点续传直传会话签发接口**（[`video/videos`](../../extensions/domains/video/videos) `POST /api/v1/videos/upload-sessions` + [`integrations/videoupload`](../../extensions/integrations/videoupload)）
- [x] **图片（头像、视频封面、关注分组封面）受控直传预签名授权与两阶段预约对账账本**（[`library/assets`](../../extensions/domains/library/assets) + [`integrations/imageupload`](../../extensions/integrations/imageupload) 660 秒短期上传令牌与业务事务归属强校验）

### 4.2 播放与阅读服务端数据支撑
- [x] **视频有效播放量去重计数上报接口与内存攒批异步刷盘**（[`video/videos`](../../extensions/domains/video/videos) `POST /api/v1/videos/{videoRef}/views` 按账号或匿名 `IP+UA` 哈希 6 小时窗口去重，每 3 秒或满 32 部作品批量写库）

---

## 五、内容互动、情感表态与弹幕服务端

### 5.1 评论服务
- [x] **视频单层纯文本评论发布接口与单调递增楼层号（`1L, 2L...`）原子分配**（[`video/comments`](../../extensions/domains/video/comments) 1–2000 字符及离线楼层对账修复）
- [x] **视频评论按楼层号或发布时间正序 / 倒序分页查询接口**（[`video/comments`](../../extensions/domains/video/comments)）
- [x] **评论发送者自删、视频作者（UP 主）控评删除与管理员删除归档接口**（[`video/comments`](../../extensions/domains/video/comments) 事务归档至 `removed-video-comments` 并清理关联赞踩）

### 5.2 点赞与表态服务
- [x] **视频幂等点赞 / 点踩接口、预聚合计数与 5 秒热点缓存**（[`video/votes`](../../extensions/domains/video/votes)）
- [x] **视频评论幂等点赞 / 点踩接口与事务差量计数**（[`video/comments`](../../extensions/domains/video/comments)）

### 5.3 弹幕服务
- [x] **视频时间点弹幕发射接口（支持滚动 / 顶部 / 底部模式、十六进制颜色、小中大字号与彩虹弹幕标记）**（[`video/danmaku`](../../extensions/domains/video/danmaku) 1–200 字符）
- [x] **视频弹幕按播放时间窗口（`fromSeconds`–`toSeconds`）有界拉取接口与观看者屏蔽规则实时过滤**（[`video/danmaku`](../../extensions/domains/video/danmaku)）
- [x] **弹幕发送者撤回、视频作者删除与管理员清理归档接口**（[`video/danmaku`](../../extensions/domains/video/danmaku)）

---

## 六、直播、语聊派对与实时同屏服务端

> 当前暂无已落地条目，待建项见 [后端待建勾选池 §六](backend-features-unimplemented.md#六直播语聊派对与实时同屏服务端)。

---

## 七、个人资料库、收藏夹与消费历史沉淀

### 7.1 收藏夹服务
- [x] **多收藏夹 CRUD 接口与公开 / 私密可见性控制**（[`library/favorites`](../../extensions/domains/library/favorites) 支持标题、500 字简介、封面字段及按创建/更新时间排序）
- [x] **视频幂等加入 / 移出收藏夹与跨用户公开收藏夹访问接口**（[`library/favorites`](../../extensions/domains/library/favorites) 联动隐私开关与双向拉黑拦截）

### 7.2 历史记录与书签服务
- [x] **观看与浏览历史记录接口、字符串进度锚点（`anchor`）保存及按日分片合并缓冲**（[`library/history`](../../extensions/domains/library/history) 支持 `video`/`photo` 目标类型，播放上报时联动 `noViewHistory` 免记录偏好）
- [x] **个人历史记录关键词安全搜索、单条删除与一键清空接口**（[`library/history`](../../extensions/domains/library/history)）

---

## 八、社交关系链、内容屏蔽与即时通讯（IM）

### 8.1 关注关系链与分组服务
- [x] **幂等关注 / 取消关注（默认上限 2000）、预聚合关注粉丝计数与主客态互关状态接口**（[`community/relationships`](../../extensions/domains/community/relationships)）
- [x] **关注列表与粉丝列表分页查询接口（执行三级隐私开关与双向拉黑拦截）**（[`community/relationships`](../../extensions/domains/community/relationships)）
- [x] **自定义关注分组 CRUD、成员增删（上限 500）、分组封面直传与管理端分组审核接口**（[`community/feedgroups`](../../extensions/domains/community/feedgroups)）

### 8.2 多维拉黑与全站屏蔽过滤引擎
- [x] **双向用户拉黑规则与联动双向取关、全站主页/交互阻断**（[`community/blocking`](../../extensions/domains/community/blocking) `user` 规则，单账号上限 500）
- [x] **单向用户静默隐藏规则（不取关，仅过滤自身视频列表、关注流、评论与弹幕视图）**（[`community/blocking`](../../extensions/domains/community/blocking) `hide_user` 规则，单账号上限 500）
- [x] **按标签、关键词与防 ReDoS 安全正则表达式（5ms 超时熔断）全站内容屏蔽及分页自动回补**（[`community/blocking`](../../extensions/domains/community/blocking) + [`platform/patterncheck`](../../extensions/platform/patterncheck)）

---

## 九、全渠道消息通知与订阅推送服务端

> 当前暂无已落地条目，待建项见 [后端待建勾选池 §九](backend-features-unimplemented.md#九全渠道消息通知与订阅推送服务端)。

---

## 十、信息流分发、个性化推荐与榜单服务

### 10.1 关注时间线与列表分发服务
- [x] **关注创作者与指定关注分组的视频时间倒序信息流接口（兼容游标分页与页码分页，实时执行屏蔽过滤）**（[`community/feed`](../../extensions/domains/community/feed) `GET /api/v1/feed`）
- [x] **全站已发布视频按最新上传或累计播放量分页列表接口（支持按作者 UID 与多标签交集筛选）**（[`video/videos`](../../extensions/domains/video/videos) `GET /api/v1/videos`）

---

## 十一、全站综合搜索、多语言标签与话题服务

### 11.1 全文检索与索引同步服务
- [x] **基于 Elasticsearch 的视频关键词全文检索接口（标题 `^3`、标签 `^2`、简介加权相关性排序，故障安全 `503`）及持久意向后台索引对账守护进程**（[`integrations/videosearch`](../../extensions/integrations/videosearch) + [`cmd/video-index-worker`](../../cmd/video-index-worker) + [`cmd/video-index-ops`](../../cmd/video-index-ops)）

### 11.2 多语言标签与话题服务
- [x] **多语言 UGC 视频标签创建、多语种主名与别名维护、按请求语言动态协商展示名、检索及管理端删除接口**（[`video/tags`](../../extensions/domains/video/tags) 单标签支持最多 32 种语言译名与别名）

---

## 十二、创作者工作台（Creator Studio）与数据洞察服务

### 12.1 创作者稿件管理服务
- [x] **创作者个人视频稿件状态列表查询接口（返回待审 `pending`、已发布 `published`、已驳回 `rejected` 及驳回原因）**（[`video/videos`](../../extensions/domains/video/videos) `GET /api/v1/me/videos`）

---

## 十三、社区文化、成长激励与荣誉装扮服务

### 13.2 编号发号与荣誉服务
- [x] **用户 `uid` 与视频 `videoId` 的 O(1) 区间跳跃发号器底座及管理员过审指定 `videoId` 接口能力**（[`identity/accounts`](../../extensions/domains/identity/accounts)、[`video/videos`](../../extensions/domains/video/videos)）

---

## 十四、商业化生态与创作者变现清结算服务

> 当前暂无已落地条目，待建项见 [后端待建勾选池 §十四](backend-features-unimplemented.md#十四商业化生态与创作者变现清结算服务)。

---

## 十五、社区治理、信任安全（Trust & Safety）与风控防刷

### 15.1 内容审核接口与队列
- [x] **视频先审后发管理端审核接口（待审队列、批准发布、附理由驳回、违规下架归档）**（[`video/videos`](../../extensions/domains/video/videos) `/api/v1/admin/videos*`）
- [x] **用户公开资料与关注分组待审队列及管理端审批/重置接口**（[`identity/profiles`](../../extensions/domains/identity/profiles)、[`community/feedgroups`](../../extensions/domains/community/feedgroups)）
- [x] **管理员对违规评论、弹幕与标签的强制删除归档接口**（[`video/comments`](../../extensions/domains/video/comments)、[`video/danmaku`](../../extensions/domains/video/danmaku)、[`video/tags`](../../extensions/domains/video/tags)）

### 15.2 账号处罚与治理服务
- [x] **账号阶梯封控接口与会话实时拦截（支持定时到期或永久禁言 `muted` 与封禁 `banned`：禁言保留只读与安全自服务并阻断 UGC 写入；封禁吊销全端会话并降级匿名；支持封控列表与解封）**（[`identity/accounts`](../../extensions/domains/identity/accounts) + [`platform/sessionguard`](../../extensions/platform/sessionguard)）

### 15.3 限流、防刷与协议安全防护
- [x] **分业务等级（8 类准入通道）的进程内 IP + 账号双维度令牌桶限流与在途并发门控**（[`platform/webpolicy`](../../extensions/platform/webpolicy) 超限返回 `429` 与 `Retry-After`）
- [x] **Cookie 写请求同源 Origin / CSRF 强制拦截、严格凭证化 CORS 白名单、1 MiB 请求体上限、未知 JSON 字段拒绝与外部源双层防 SSRF 拨号校验**（[`platform/sessionguard`](../../extensions/platform/sessionguard)、[`platform/webpolicy`](../../extensions/platform/webpolicy)、[`integrations/releasefeed`](../../extensions/integrations/releasefeed)）

---

## 十六、国际化、运营配置、开放平台、管理鉴权与高可用运维底座

### 16.1 服务端国际化（i18n）与表达底座
- [x] **无状态 BCP-47 多语言请求协商与去中心化单叶词条/富模板引擎**（[`platform/expression`](../../extensions/platform/expression) + [`contracts/expression`](../../contracts/expression) 含 22 个扩展叶 `en`/`zh-Hans` 双语词条与验证邮件 9 语种双格式模板）
- [x] **减弱动态效果（`reducedMotion`）、公英制单位（`unitSystem`）与 IANA 时区用户偏好存储接口**（[`identity/profiles`](../../extensions/domains/identity/profiles)）

### 16.3 开放契约与生态底座
- [x] **全站 HTTP 路由 1:1 自动化静态拼装标准 OpenAPI 3.1.0 规范与契约表面防破坏锁**（[`tools/extcatalog`](../../tools/extcatalog) `openapi` 命令与 [`tools/surfacecheck`](../../tools/surfacecheck)）

### 16.4 管理权限（RBAC）、安全审计与密钥受控访问
- [x] **基于点分逻辑权限码的动态角色权限管理接口（权限与角色 CRUD、用户角色指派、降权即时吊销全端会话）**（[`identity/rbac`](../../extensions/domains/identity/rbac) `/api/v1/admin/rbac*`）
- [x] **独立审计数据库 + 本地 `bbolt` 预写重试日志（WAL）持久安全审计底座**（[`platform/audit`](../../extensions/platform/audit) + [`system/auditstore`](../../extensions/system/auditstore)）
- [x] **强制仅限 `Bearer` 令牌且绕过缓存直查主库的白名单逻辑密钥只读查询接口**（[`site/secrets`](../../extensions/domains/site/secrets) + [`integrations/secretreader`](../../extensions/integrations/secretreader)）

### 16.5 高可用缓存、数据维护、可观测性与平滑自更新底座
- [x] **单实例有界内存热点缓存（`otter/v2` + `singleflight` 防击穿 + 代际围栏防脏回填）**（[`system/hotcache`](../../extensions/system/hotcache)）
- [x] **外部依赖超时控制、最大并发信号量与 `gobreaker` 熔断器门控**（[`system/dependency`](../../extensions/system/dependency) + [`system/outboundhttp`](../../extensions/system/outboundhttp)）
- [x] **离线数据库索引漂移巡检、发号序列与预聚合计数断点续跑修复、留存统计与跨叶孤儿媒体资产盘点 CLI**（[`cmd/data-maintenance`](../../cmd/data-maintenance) 及备份恢复演练 [`tools/recoverydrill`](../../tools/recoverydrill)）
- [x] **进程存活（`/healthz`）与写主库就绪探针（`/readyz`）、Prometheus 指标、W3C 分布式追踪（Zipkin v2 导出）及 mTLS 审计租约动态日志调级**（[`site/probes`](../../extensions/domains/site/probes)、[`system/observability`](../../extensions/system/observability)、[`system/telemetry`](../../extensions/system/telemetry)、[`system/http`](../../extensions/system/http)）
- [x] **基于离线 Ed25519 多签验签的宿主机多代际二进制平滑自更新、`/readyz` 健康门禁自动回退守护进程与管理端升级控制面 API**（[`site/systemupdate`](../../extensions/domains/site/systemupdate) + [`system/releasehost`](../../extensions/system/releasehost) + [`cmd/system-updater`](../../cmd/system-updater) + [`tools/localrelease`](../../tools/localrelease)）
- [x] **双架构（`linux/amd64`、`linux/arm64`）确定性零 CGO 构建、离线 `govulncheck` 源码与二进制符号漏洞扫描、CycloneDX SBOM 及宽松开源许可证门禁**（[`tools/localrelease`](../../tools/localrelease)）

---

[← 文档中心](../README.md) · [⇄ 后端待建勾选池](backend-features-unimplemented.md) · [用户前端待建池](web-features-unimplemented.md) · [管理台待建池](console-features-unimplemented.md)
