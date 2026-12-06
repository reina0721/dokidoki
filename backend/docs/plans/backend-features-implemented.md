# 后端服务（`backend`）· 已实现功能清单

[← 文档中心](../README.md) · [⇄ 后端待建勾选池](backend-features-unimplemented.md) · [用户前端待建池](web-features-unimplemented.md) · [管理台待建池](console-features-unimplemented.md)

本文档归档当前仓库 [`backend/`](../../../backend/README.md) 已真实落盘的全部服务端业务、接口契约、存储、检索、风控与运维底座能力，与 [后端待建勾选池](backend-features-unimplemented.md) 保持 **16 大能力域 1:1 章节对齐**。客户端页面与纯前端交互归口于独立的 `web` 与 `console` 清单，不与后端底账混排。

---

## 已实现后端能力总览

| 序号 | 一级能力域 | 已实现 `[x]` | 已落盘核心模块 |
|---:|---|---:|---|
| 一 | 账号体系、身份认证与账户安全 | 20 | `identity/{accounts,verification,invitations,compliance,dataexport}`、`integrations/{maildelivery,geoip,realname}`、`system/jobs`、`cmd/mail-delivery-ops` |
| 二 | 个人主页、身份形象与用户偏好设置 | 15 | `identity/{profiles,avatars,badges,decorations}`、`community/space`、`library/assets`、`system/outboundhttp` |
| 三 | 多元内容载体（视频/图文/专栏/圈子/问答/条目/音频/共创） | 19 | `video/{videos,interactive,collections}`、`community/{moments,articles,feed}` |
| 四 | 媒体上传、转码处理与播放阅读服务端支撑 | 12 | `integrations/{objectstorage,mediaproc,speechasr,videoupload,imageupload}`、`library/{assets,mediaedge,history}`、`video/{videos,transcode,subtitles}`、`cmd/media-worker` |
| 五 | 内容互动、情感表态与弹幕服务端 | 19 | `video/{comments,votes,danmaku}`、`community/reactions` |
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
| 十六 | 国际化、运营配置、开放平台、管理鉴权与高可用运维底座 | 12 | `expression`、`rbac`、`audit*`、`secrets`、`hotcache`、`jobs`、`systemupdate`、`localrelease` |
| **合计** | **16 大后端能力域** | **119** | **四象限 64 个扩展叶 + 7 个可执行进程** |

---

## 一、账号体系、身份认证与账户安全

### 1.1 注册准入与邀请机制
- [x] **邮箱验证码 + 密码注册与邮箱唯一性预检接口**（[`identity/accounts`](../../extensions/domains/identity/accounts) `POST /api/v1/auth/register`、`GET /api/v1/accounts/availability`；邮箱大小写不敏感唯一、密码上限 1024 字节，注册成功原子签发初始会话）
- [x] **邀请码生成、冷却配额控制、注册事务原子核销与管理端反查禁用接口**（[`identity/invitations`](../../extensions/domains/identity/invitations) 遵循 `ABCD-1234-EFGH` 邀请码规范；满 7 天账号每 7 天限签发 1 枚，支持公开可用性查询及管理端反查使用者与吊销）
- [x] **注册准入模式动态配置策略**（[`identity/accounts`](../../extensions/domains/identity/accounts) 支持在强制邀请码 `invite_only`、开放注册 `open`、入站答题 `quiz_pass` 三模式间热切换，配套 `GET /api/v1/auth/registration-policy`、`GET/POST /api/v1/auth/entrance-quiz` 及管理端策略/题库接口）
- [x] **新注册用户冷启动兴趣标签与推荐关注初始化接口**（[`identity/profiles`](../../extensions/domains/identity/profiles) + [`community/relationships`](../../extensions/domains/community/relationships) `GET /api/v1/onboarding/recommendations`、`POST /api/v1/me/onboarding` 持久化兴趣标签并原子批量关注推荐创作者）

### 1.2 登录方式与无密码认证
- [x] **邮箱 + 密码登录与 Argon2id 抗暴力哈希校验**（[`identity/accounts`](../../extensions/domains/identity/accounts) 默认 `m=64MiB, t=3, p=2` 常量时间比对与并发信号量保护，签发默认 30 天 `HttpOnly` 单会话 Cookie `dokidoki_session` 并兼容 `Authorization: Bearer` 令牌）
- [x] **用户名或数字 UID + 密码多标识符统一登录解析**（[`identity/accounts`](../../extensions/domains/identity/accounts) `POST /api/v1/auth/login` 支持 `identifier` 统一解析邮箱 / 正整数 `uid` / 规范化 `username`，未知标识符走常量时间哑哈希防枚举）
- [x] **邮箱魔法链接（Magic Link）与免密一次性邮箱登录令牌签发核销**（[`identity/verification`](../../extensions/domains/identity/verification) + [`identity/accounts`](../../extensions/domains/identity/accounts) `POST /api/v1/auth/magic-link`、`POST /api/v1/auth/magic-link/verify` 15 分钟 SHA-256 哈希一次性原子核销，兼容 2FA 挑战与 9 语种邮件模板）

### 1.3 多因素认证（2FA）与验证投递
- [x] **TOTP 动态口令验证器两步绑定、登录挑战核验与解绑接口**（[`identity/verification`](../../extensions/domains/identity/verification) 标准 RFC 6238 `otpauth://` 签发确认、登录挑战与每日错误锁定）
- [x] **2FA 一次性备用验证码与主恢复码签发及单次 CAS 核销**（[`identity/verification`](../../extensions/domains/identity/verification) 启用 TOTP 时返回 5 枚 6 位单次备用码与 1 枚 24 位重置主恢复码，主恢复码登录自动重置损坏的 TOTP 设备）
- [x] **邮箱二次验证（Email 2FA）开启、登录挑战与解绑接口**（[`identity/verification`](../../extensions/domains/identity/verification) 支持与 TOTP 互斥切换）
- [x] **多场景邮件验证码限频预留与持久投递收据对账**（[`identity/verification`](../../extensions/domains/identity/verification) + [`integrations/maildelivery`](../../extensions/integrations/maildelivery) + [`cmd/mail-delivery-ops`](../../cmd/mail-delivery-ops) 覆盖注册、登录、改密、找回密码、换绑邮箱、关闭 2FA 场景，55 秒冷却与每日配额门控，SMTP 强制 STARTTLS）

### 1.4 会话管理、凭据变更与账户生命周期
- [x] **内外用户主键解耦底座（内部不可变 UUIDv7 `accountId` + 公开正整数 `uid`）**（[`identity/accounts`](../../extensions/domains/identity/accounts) 全站跨叶外键绑定 `accountId`）
- [x] **多设备活跃会话列表、单端吊销与全端登出接口**（[`identity/accounts`](../../extensions/domains/identity/accounts) 记录 `userAgent`、创建/最近活跃/过期时间，提供 `DELETE /api/v1/me/sessions/{sessionId}` 与 `POST /api/v1/auth/logout-all?keepCurrent=`）
- [x] **会话客户端脱敏 IP 与离线 GeoIP 属地记录、受信任常驻设备标记及新设备异地登录预警事件触发**（[`identity/accounts`](../../extensions/domains/identity/accounts) + [`integrations/geoip`](../../extensions/integrations/geoip) + [`platform/webpolicy`](../../extensions/platform/webpolicy) IPv4 `/24` 与 IPv6 `/48` 脱敏存储、可信设备 `PATCH /api/v1/me/sessions/{sessionId}/trust` 与新设备/异地登录邮件预警）
- [x] **在线修改密码与未登录找回重置密码接口（自动吊销旧会话）**（[`identity/accounts`](../../extensions/domains/identity/accounts) 在线改密踢出其余会话，找回密码重置吊销全部会话）
- [x] **双重验证码校验安全换绑邮箱接口**（[`identity/accounts`](../../extensions/domains/identity/accounts) `PATCH /api/v1/me/email` 同时核验登录密码、原账号 2FA/邮箱码与新邮箱验证码）
- [x] **账号自助停用冻结与冷静期（7–30 天内登录可撤销）到期自动匿名化注销清理任务**（[`identity/accounts`](../../extensions/domains/identity/accounts) + [`system/jobs`](../../extensions/system/jobs) `POST /api/v1/me/deactivation`、`DELETE /api/v1/me/deactivation`、`GET /api/v1/me/deactivation`，到期触发 `accounts.cleanup@1` 跨叶匿名化与私密数据清理）
- [x] **个人全量数据异步打包导出任务与限时加密下载签发**（[`identity/dataexport`](../../extensions/domains/identity/dataexport) + [`system/jobs`](../../extensions/system/jobs) + [`integrations/objectstorage`](../../extensions/integrations/objectstorage) 通过 `dataexport.sources@1` 汇总全站个人 JSON 数据、AES-256 加密 ZIP 归档并提供 15 分钟签名下载 `/api/v1/me/data-exports*`）
- [x] **实名认证核验集成、年龄分级内容准入守卫与青少年模式服务端时段/内容池隔离策略**（[`identity/compliance`](../../extensions/domains/identity/compliance) + [`integrations/realname`](../../extensions/integrations/realname) + [`platform/sessionguard`](../../extensions/platform/sessionguard) 提供 `/api/v1/me/real-name*`、`/api/v1/me/youth-mode*` 及 `sessionguard.compliance-evaluator@1` 宵禁/时长/年龄分级/青少年池门控）
- [x] **逝者纪念账号保护态（冻结凭据变更与登录会话签发，锁定生前公开作品与纪念留言权限）**（[`identity/accounts`](../../extensions/domains/identity/accounts) `POST/DELETE /api/v1/admin/users/{uid}/memorialize` 吊销全部会话、冻结登录与凭据修改并经 `accounts.lifecycle@1` 广播保护态）

---

## 二、个人主页、身份形象与用户偏好设置

### 2.1 个人资料与空间主页服务
- [x] **公开个人资料读写接口与多语种用户名规范化查重**（[`identity/profiles`](../../extensions/domains/identity/profiles) 支持 1–20 字符拉丁/中日韩 `username` NFC 唯一校验、`nickname`、`avatar`、`bannerImage` 字段、`signature`、`gender` 与 `birthday`，含 L1 资料卡缓存）
- [x] **个人头像受控直传预签名会话接口与资产原子挂载**（[`identity/avatars`](../../extensions/domains/identity/avatars) `POST /api/v1/avatars/upload-sessions` + [`library/assets`](../../extensions/domains/library/assets)）
- [x] **个人主页背景头图（Banner）专用直传上传会话签发与裁切焦点元数据存储**（[`identity/profiles`](../../extensions/domains/identity/profiles) `POST /api/v1/me/banner-upload-sessions`、`PATCH /api/v1/me/profile` 校验 `profile-banner` 资产所有权并存储归一化焦点坐标 `focalX`/`focalY`/`zoom`）
- [x] **个人空间代表作与置顶内容配置接口（支持置顶指定视频、图文动态或专栏文章）**（[`identity/profiles`](../../extensions/domains/identity/profiles) + [`community/space`](../../extensions/domains/community/space) `PUT /api/v1/me/pinned-works`、`GET /api/v1/users/{uid}` 校验作品归属并在读取时实时水合可见性）
- [x] **单用户空间内跨体裁已发布内容检索与分栏聚合查询接口**（[`community/space`](../../extensions/domains/community/space) `GET /api/v1/users/{uid}/works` 通过 `space.works@1` 聚合视频、图文动态与长文专栏，支持 `?kind=`、`?q=`、`?sort=` 与时间线范围裁剪）
- [x] **个人外链名片存储与外部域名/社交主页所有权自动验证（DNS TXT 记录或 `rel="me"` 异步核验绿标）**（[`identity/profiles`](../../extensions/domains/identity/profiles) + [`system/outboundhttp`](../../extensions/system/outboundhttp) `GET/POST/PATCH/DELETE /api/v1/me/external-links*` 与 `/verify`，`rel="me"` 全程经防 SSRF 客户端核验）
- [x] **用户最近活跃与内容发布时刻的省/国家地区级 IP 属地解析与存储投影**（[`identity/profiles`](../../extensions/domains/identity/profiles) + [`integrations/geoip`](../../extensions/integrations/geoip) 粗粒度国家/省区归属记录并随视频、动态、文章与评论发布快照投影）
- [x] **个人资料修改待审标记与管理端资料审批、代改及违规清空接口**（[`identity/profiles`](../../extensions/domains/identity/profiles) `/api/v1/admin/users*`）

### 2.2 身份认证标识与个性化装扮状态
- [x] **官方认证体系后端服务（创作者黄 V、机构蓝 V、领域行家申请工单、管理端审批授予与资料卡认证标识输出）**（[`identity/badges`](../../extensions/domains/identity/badges) `/api/v1/me/verification-badge*`、`/api/v1/admin/verification-badges*`、`/api/v1/users/{uid}/badge` 与 L1 缓存 `badges.summary@1`）
- [x] **用户数字装扮背包与当前佩戴状态服务（头像框、空间背景、评论气泡、昵称色、粉丝勋章及有效期核验）**（[`identity/decorations`](../../extensions/domains/identity/decorations) `/api/v1/decorations/catalog`、`/api/v1/me/decorations*`、`/api/v1/admin/decorations*`，提供 `decorations.equipped@1` 佩戴投影与 `stickers.validate@1` 表情包校验）
- [x] **自定义在线状态与限时心情签名存储（到期自动清理）**（[`identity/profiles`](../../extensions/domains/identity/profiles) `PUT/DELETE /api/v1/me/presence` 读写过期时间并由定时任务自动清理失效心情）
- [x] **个人主页最近访客记录存储、去重更新与隐身访问权限控制**（[`identity/profiles`](../../extensions/domains/identity/profiles) `GET/DELETE /api/v1/me/visitors` 按访客去重刷新时间戳，支持 `invisibleVisit` 隐身访问与访客记录可见性开关）

### 2.3 隐私权限与偏好云端同步服务
- [x] **关注列表、粉丝列表、点赞投币记录与公开收藏夹三级可见性隐私策略与拦截**（[`identity/profiles`](../../extensions/domains/identity/profiles) `privacy.{favorites,following,followers,likes,coins}` 执行 `public` / `followers` / `private` 拦截；另有 `history`、`linkedAccounts`、`website` 偏好字段持久化）
- [x] **细粒度交互与收录隐私策略强制守卫（时间线可见时间范围［三天/半年/全部］、谁可私信我、谁可 `@` 我、默认原图下载/水印授权及禁止搜索引擎/AI 抓取标记输出）**（[`identity/profiles`](../../extensions/domains/identity/profiles) + [`contracts/transport`](../../contracts/transport/robots.go) 经 `profiles.interaction-privacy@1` 供空间/视频/动态/文章/评论执行门控并输出标准 `X-Robots-Tag` 响应头）
- [x] **跨端个人语言、时区、单位制、主题外观与防打扰偏好持久化接口**（[`identity/profiles`](../../extensions/domains/identity/profiles) `GET/PATCH /api/v1/me/settings` 存储 `locale`、`timezone`、`unitSystem`、`reducedMotion`、`themeType`、`themeColor`、`wallpaper`、`dataSaverMode`、`noSearchRecommendations`、`noRelatedVideos`、`noRecentSearch`、`noViewHistory`、`openInNewWindow` 等）

---

## 三、多元内容载体（视频、图文、专栏、圈子、问答、条目、音频与共创）

### 3.1 长中短视频与剧集服务
- [x] **单 P 与多 P 分集视频（1–100 P）投稿创建、元数据更新与归档删除接口**（[`video/videos`](../../extensions/domains/video/videos) 支持标题、5000 字简介、封面、分类字段、版权与原作者/原链接、最多 20 个标签、多 P 列表与时长）
- [x] **视频先审后发状态流转与管理端审核批准/驳回接口**（[`video/videos`](../../extensions/domains/video/videos) `pending` → 过审分配 `videoId` 进入 `published` / 附原因驳回 `rejected` → 修改重审）
- [x] **视频双轨公开寻址（正整数 `videoId` 与无状态可逆 12 位 `DK1...` 短码数学双射互转，兼容草稿 `videoUuid`）**（[`video/videos`](../../extensions/domains/video/videos)）
- [x] **视频私有草稿态（保存草稿不入待审队列）与定时预约自动上架状态机**（[`video/videos`](../../extensions/domains/video/videos) + [`system/jobs`](../../extensions/system/jobs) `draft` 私有保存、`POST /api/v1/videos/{videoUuid}/submit`、`POST/DELETE /api/v1/videos/{videoUuid}/schedule` 及定时自动发布扫描）
- [x] **单部视频细粒度可见性控制（公开、仅粉丝可见、凭链接不公开列出 Unlisted、口令密码访问、仅自己可见）**（[`video/videos`](../../extensions/domains/video/videos) `visibility` 五级守卫与 `POST /api/v1/videos/{videoRef}/unlock` 口令验证解锁令牌）
- [x] **竖屏短视频与限时快拍（Story 到期自动归档转私密）领域模型与流接口**（[`video/videos`](../../extensions/domains/video/videos) `GET /api/v1/shorts`、`GET /api/v1/stories`、`GET /api/v1/users/{uid}/stories`、`GET /api/v1/me/stories/archive` 及到期定时自动转私密归档）
- [x] **互动视频 / 分支剧情树存储与播放节点图谱下发、多结局达成统计接口**（[`video/interactive`](../../extensions/domains/video/interactive) `/api/v1/videos/{videoRef}/interactive-graph`、`/endings`、`/endings/stats`，服务端校验可达性与结局节点）
- [x] **多人联合投稿服务（共创成员角色邀请、被邀人确认握手状态机、多作者主页联合作品流挂载）**（[`video/videos`](../../extensions/domains/video/videos) `/api/v1/videos/{videoUuid}/collaborators*`、`/api/v1/me/video-collaborations*` 及已接受共创成员空间与关注流挂载）
- [x] **创作者视频合集 / 连载剧集 CRUD、分季分集编排排序与合集独立订阅接口**（[`video/collections`](../../extensions/domains/video/collections) `/api/v1/video-collections*`、`/api/v1/me/video-collections*`、`/api/v1/users/{uid}/video-collections` 支持分季分集排序与独立订阅）

### 3.2 图文动态与生活笔记服务（Moments）
- [x] **纯文字短动态与长图文生活笔记发布、编辑、软删归档与管理端审核接口**（[`community/moments`](../../extensions/domains/community/moments) `/api/v1/moments*`、`/api/v1/admin/moments*` 及归档集合 `removed-moments`）
- [x] **动态多图（1–18 图宽高比与 BlurHash 元数据）及实况照片（Live Photo 图+短视频对）直传签发与原子绑定**（[`community/moments`](../../extensions/domains/community/moments) + [`library/assets`](../../extensions/domains/library/assets) `POST /api/v1/moments/media-upload-sessions` 校验 1–18 图与 Live Photo 静态图/动图双资产归属并经 `assets.uses@1` 纳管）
- [x] **图片内坐标锚点标签存储与查询（关联被 `@` 用户、商品/装备卡片或地点说明）**（[`community/moments`](../../extensions/domains/community/moments) 校验 `[0..1]` 归一化锚点坐标与关联对象类型并随详情返回）
- [x] **动态挂载站内多态附件引用解析（关联视频、长文、音频、投票、问答、圈子或地点 POI 摘要卡片）**（[`community/moments`](../../extensions/domains/community/moments) + [`community/space`](../../extensions/domains/community/space) 经 `content.embed-lookup@1` 批量水合可见性受控的内嵌摘要卡片并支持 POI 元数据）
- [x] **带评转发 / 快转引用链路存储、原贴转发计数维护与原贴删除后的占位降级处理**（[`community/moments`](../../extensions/domains/community/moments) 原子维护 `repostCount`，原贴删除或不可见时自动降级为墓碑占位卡片）
- [x] **图文动态可见范围守卫（公开、仅粉丝、仅互关好友、指定分组可见、仅自己可见）**（[`community/moments`](../../extensions/domains/community/moments) + [`community/feed`](../../extensions/domains/community/feed) 五级可见性校验，联动 `relationships.mutual@1`、`feedgroups.membership@1` 与 `GET /api/v1/feed?kind=all|videos|moments` 二路归并）

### 3.4 深度长文、专栏与连载文集服务
- [x] **结构化富文本 AST / Markdown 双格式长文存储、服务端 XSS 净化、字数与预计阅读时长计算及目录大纲（TOC）提取**（[`community/articles`](../../extensions/domains/community/articles) 基于 `goldmark` + `bluemonday` 服务端渲染净化、CJK/拉丁字数与阅读时长估算、TOC 提取与段落确定性哈希 `paragraphs`）
- [x] **长文内嵌站内富媒体资源引用核验（视频、音频、投票卡片所有权与可见性校验）**（[`community/articles`](../../extensions/domains/community/articles) + [`community/space`](../../extensions/domains/community/space) 经 `content.embed-lookup@1` 发布核验与读时可见性水合）
- [x] **专栏连载文集（Anthology）创建管理、文章顺序编排、完结标记与文集订阅接口**（[`community/articles`](../../extensions/domains/community/articles) `/api/v1/anthologies*`、`/api/v1/me/anthologies*`、`/api/v1/users/{uid}/anthologies`）
- [x] **长文历史修订快照存储、版本差异对比（Diff）接口与读者勘误建议提交审核流**（[`community/articles`](../../extensions/domains/community/articles) 不可变 `article-revisions` 快照、基于 `sergi/go-diff` 的 `/revisions/diff` 差异对比及 `/errata` 读者勘误提交、作者采纳/驳回流）

---

## 四、媒体上传、转码处理与播放阅读服务端支撑

### 4.1 媒体上传签发、对象存储与云端转码管线
- [x] **标准 TUS 1.0.0 视频分片断点续传直传会话签发接口**（[`video/videos`](../../extensions/domains/video/videos) `POST /api/v1/videos/upload-sessions` + [`integrations/videoupload`](../../extensions/integrations/videoupload)）
- [x] **图片（头像、视频封面、关注分组封面等）受控直传预签名授权与两阶段预约对账账本**（[`library/assets`](../../extensions/domains/library/assets) + [`integrations/imageupload`](../../extensions/integrations/imageupload) 660 秒短期上传令牌与业务事务归属强校验）
- [x] **S3 / Cloudflare R2 / MinIO 标准分片预签名直传与本地私有化磁盘存储多驱动可插拔适配**（[`integrations/objectstorage`](../../extensions/integrations/objectstorage) + [`library/assets`](../../extensions/domains/library/assets) + [`library/mediaedge`](../../extensions/domains/library/mediaedge) 基于 `aws-sdk-go-v2/service/s3` 与本地 HMAC 签名直传/Range 流式路由 `/api/v1/media/{multipart-uploads*,direct/*,objects/*,assets/*}`）
- [x] **异步音视频转码 Worker 管线（FFmpeg 多分辨率 360p–4K 60fps、H.264/HEVC/AV1 转码及 HLS `.m3u8` / DASH `.mpd` 自适应清单生成）**（[`integrations/mediaproc`](../../extensions/integrations/mediaproc) + [`video/transcode`](../../extensions/domains/video/transcode) + [`cmd/media-worker`](../../cmd/media-worker) `/api/v1/videos/{videoRef}/transcode*` 与 `/playback` 清单查询）
- [x] **HDR 色彩元数据保留、EBU R128 响度均衡及独立纯音频流（Audio-only 供后台省流听视频）与多音轨封装**（[`integrations/mediaproc`](../../extensions/integrations/mediaproc) + [`video/transcode`](../../extensions/domains/video/transcode) 自动探测 HDR10/HLG 色彩空间与双通/单通 `loudnorm`，产出 `audioOnlyManifestKey` 与多音轨变体）
- [x] **视频自动抽帧候选封面生成与进度条预览雪碧图（Sprite 拼图 + WebVTT 坐标清单）生成下发**（[`integrations/mediaproc`](../../extensions/integrations/mediaproc) + [`video/transcode`](../../extensions/domains/video/transcode) 输出均匀抽帧候选封面及 WebP 拼图雪碧图 + 标准 `#xywh=` WebVTT 清单）
- [x] **图片处理管线（AVIF / WebP 多尺寸衍生图转换、EXIF 方向归一、BlurHash 计算与可选动态版权水印叠加）**（[`integrations/mediaproc`](../../extensions/integrations/mediaproc) + [`library/assets`](../../extensions/domains/library/assets) 基于 `disintegration/imaging` + `go-blurhash` + 防解压炸弹校验，经 `media-worker` 异步生成多档衍生图与元数据）
- [x] **视频多语种外挂软字幕（SRT / ASS / WebVTT）上传存储、众包投稿审核挂载与语音识别（ASR）异步生成字幕任务**（[`video/subtitles`](../../extensions/domains/video/subtitles) + [`integrations/speechasr`](../../extensions/integrations/speechasr) + [`cmd/media-worker`](../../cmd/media-worker) 基于 `go-astisub` 解析清洗、众包投稿审核 `/api/v1/videos/{videoRef}/subtitles*` 与 ASR 异步转写任务）

### 4.2 播放与阅读服务端数据支撑
- [x] **视频有效播放量去重计数上报接口与内存攒批异步刷盘**（[`video/videos`](../../extensions/domains/video/videos) `POST /api/v1/videos/{videoRef}/views` 按账号或匿名 `IP+UA` 哈希 6 小时窗口去重，每 3 秒或满 32 部作品批量写库）
- [x] **视频章节分段（Chapters）与片头片尾（OP / ED 起止秒数）元数据读写接口**（[`video/videos`](../../extensions/domains/video/videos) `GET/PUT /api/v1/videos/{videoRef}/parts/{partId}/chapters` 校验单调区间与时长边界）
- [x] **全站观众重播/拖动热力分桶上报与「高能进度条」归一化波峰曲线聚合下发接口**（[`video/videos`](../../extensions/domains/video/videos) `POST/GET /api/v1/videos/{videoRef}/parts/{partId}/heatmap*` 100 桶攒批刷盘、`hotcache` 缓存与归一化波峰曲线计算）
- [x] **精确到分 P（`partId`）与浮点秒数（`positionSeconds`）的跨设备断点续播进度高频幂等同步接口**（[`library/history`](../../extensions/domains/library/history) `PUT/GET /api/v1/me/playback-progress/{videoRef}`、`/recent` 分片合并缓冲与客户端时间戳单调幂等落库）

---

## 五、内容互动、情感表态与弹幕服务端

### 5.1 评论服务
- [x] **跨体裁多态评论领域底座（统一支持视频、图文动态、插画、长文专栏、圈子帖、问答答案、播客与条目长评挂载独立评论池）**（[`video/comments`](../../extensions/domains/video/comments) 通过 `comments.targets@1` 接收多体裁目标解析器，提供 `/api/v1/comments/{targetType}/{targetRef}` 并完全向后兼容 `/api/v1/videos/{videoRef}/comments`）
- [x] **视频单层纯文本评论发布接口与单调递增楼层号（`1L, 2L...`）原子分配**（[`video/comments`](../../extensions/domains/video/comments) 1–2000 字符及离线楼层对账修复）
- [x] **两层楼中楼嵌套回复（`rootCommentId` + `parentCommentId`）、子回复计数预聚合、对话串溯源查询及有子回复根评论删除后的墓碑占位机制**（[`video/comments`](../../extensions/domains/video/comments) `GET /api/v1/comments/{commentId}/{replies,thread}`、预览回复单次批量水合、含回复根评论删除墓碑保留及子回复删空自动清理）
- [x] **视频评论按楼层号或发布时间正序 / 倒序分页查询接口**（[`video/comments`](../../extensions/domains/video/comments)）
- [x] **评论热度综合排序算法与索引（结合净赞数、子回复活跃度、作者互动权重与时间衰减）及「只看作者/楼主」过滤查询**（[`video/comments`](../../extensions/domains/video/comments) `sortBy=hot` 单调时间衰减热度分索引与 `authorOnly=true` 过滤）
- [x] **创作者置顶评论（Pinned）、精选评论设定及「作者赞过 / 作者已回复」状态投影**（[`video/comments`](../../extensions/domains/video/comments) `PUT/DELETE /api/v1/comments/{commentId}/{pin,feature}` 及 `authorLiked`/`authorReplied` 实时维护）
- [x] **富媒体评论服务端支持（评论图片直传挂载、表情包 Sticker ID 校验、视频时间点语法解析与 `@username` 目标用户解析）**（[`video/comments`](../../extensions/domains/video/comments) `POST /api/v1/comments/image-upload-sessions`、联动 `stickers.validate@1`、`profiles.username-lookup@1` 与 `profiles.interaction-privacy@1`）
- [x] **单作品评论区准入策略守卫（开放、仅粉丝可评、关注满 N 天可评、评论先审后发模式、关闭评论）**（[`video/comments`](../../extensions/domains/video/comments) 五模式门控及待审评论列表/批准/驳回 `/api/v1/comments/{targetType}/{targetRef}/pending`、`/api/v1/comments/{commentId}/{approve,reject}`）
- [x] **长文段落级批注（段评）锚点哈希绑定、段落评论计数聚合与分页查询接口**（[`video/comments`](../../extensions/domains/video/comments) + [`community/articles`](../../extensions/domains/community/articles) 校验 `ParagraphExists`、`?paragraphHash=` 筛选与 `GET /api/v1/comments/{targetType}/{targetRef}/paragraph-counts`）
- [x] **评论发送者自删、视频作者（UP 主）控评删除与管理员删除归档接口**（[`video/comments`](../../extensions/domains/video/comments) 事务归档至 `removed-video-comments` 并清理关联赞踩）

### 5.2 点赞、投币与多元情感表态服务
- [x] **视频幂等点赞 / 点踩接口、预聚合计数与 5 秒热点缓存**（[`video/votes`](../../extensions/domains/video/votes)）
- [x] **视频评论幂等点赞 / 点踩接口与事务差量计数**（[`video/comments`](../../extensions/domains/video/comments)）
- [x] **跨体裁通用点赞与多元表情反应（Emoji Reactions 多键预聚合计数与当前访问者已选表情集合返回）**（[`community/reactions`](../../extensions/domains/community/reactions) `GET/PUT/DELETE /api/v1/reactions/{targetType}/{targetRef}*` 多键计数、`hotcache` 汇总缓存与访问者已选集合投影）
- [x] **作品投币原子事务（校验并扣减用户硬币余额、写入防重投币记录、累加作品硬币计数与创作者经验/收益权重）**（[`community/reactions`](../../extensions/domains/community/reactions) `POST /api/v1/reactions/{targetType}/{targetRef}/coins`、`GET /api/v1/me/coins/wallet`、`POST /api/v1/me/coins/daily-grant`、`POST /api/v1/admin/users/{uid}/coins/grant` 事务余额锁、单稿上限 2 币、防自投与不可变账本）
- [x] **「一键三连」组合幂等接口（单次请求协调完成点赞 + 投币 + 加入默认收藏夹）**（[`community/reactions`](../../extensions/domains/community/reactions) + [`library/favorites`](../../extensions/domains/library/favorites) `POST /api/v1/reactions/{targetType}/{targetRef}/triple` 经可选 `favorites.default-video@1` 端口幂等编排点赞、投币与默认收藏夹入夹，重复请求零二次扣币）
- [x] **个人「我赞过的内容」与「最近投币记录」分页查询接口（遵循用户公开/私密隐私开关）**（[`community/reactions`](../../extensions/domains/community/reactions) + [`identity/profiles`](../../extensions/domains/identity/profiles) `GET /api/v1/me/{likes,coins/history}` 与 `GET /api/v1/users/{uid}/{likes,coins}`，执行 `privacy.{likes,coins}` 三级隐私与双向屏蔽拦截并水合作品摘要）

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
