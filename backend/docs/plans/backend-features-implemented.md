# 后端服务（`backend`）· 已实现功能清单

[← 文档中心](../README.md) · [⇄ 后端待建勾选池](backend-features-unimplemented.md) · [用户前端待建池](web-features-unimplemented.md) · [管理台待建池](console-features-unimplemented.md)

本文档归档当前仓库 [`backend/`](../../../backend/README.md) 已真实落盘的全部服务端业务、接口契约、存储、检索、风控与运维底座能力，与 [后端待建勾选池](backend-features-unimplemented.md) 保持 **16 大能力域 1:1 章节对齐**。客户端页面与纯前端交互归口于独立的 `frontend` 与 `console` 清单，不与后端底账混排。

---

## 已实现后端能力总览

| 序号 | 一级能力域 | 已实现 `[x]` | 已落盘核心模块 |
|---:|---|---:|---|
| 一 | 账号体系、身份认证与账户安全 | 21 | `identity/{accounts,verification,invitations,compliance,dataexport,passkeys}`、`integrations/{maildelivery,geoip,realname}`、`system/jobs`、`cmd/dokidoki-ops` |
| 二 | 个人主页、身份形象与用户偏好设置 | 15 | `identity/{profiles,badges,decorations}`、`community/space`、`library/assets`、`system/outboundhttp` |
| 三 | 多元内容载体（视频/图文/专栏/圈子/问答/条目/音频/共创） | 35 | `video/{videos,interactive,collections}`、`community/{moments,articles,circles,feed,visualworks,qa,wiki,cocreate}` |
| 四 | 媒体上传、转码处理与播放阅读服务端支撑 | 12 | `integrations/{objectstorage,mediaproc,speechasr}`、`library/{assets,mediaedge,history}`、`video/{videos,transcode,subtitles}`、`cmd/media-worker` |
| 五 | 内容互动、情感表态与弹幕服务端 | 25 | `video/{comments,votes,danmaku}`、`community/reactions`、`site/oembed` |
| 六 | 直播、语聊派对与实时同屏服务端 | 0 | — |
| 七 | 个人资料库、收藏夹与消费历史沉淀 | 11 | `library/{favorites,history,bookmarks,assets}` |
| 八 | 社交关系链、内容屏蔽与即时通讯（IM） | 9 | `community/{relationships,feedgroups,blocking}`、`platform/patterncheck` |
| 九 | 全渠道消息通知与订阅推送服务端 | 9 | `community/notifications`、`realtime/gateway`、`platform/realtimehub`、`integrations/{webpush,pubsub,maildelivery}`、`cmd/{realtime-gateway,async-worker}` |
| 十 | 信息流分发、个性化推荐与榜单服务 | 11 | `community/{feed,discovery}`、`video/videos`、`cmd/async-worker` |
| 十一 | 全站综合搜索、多语言标签与话题服务 | 11 | `community/{search,topics}`、`integrations/{searchindex,embedding,videosearch}`、`video/tags`、`cmd/{async-worker,dokidoki-ops}` |
| 十二 | 创作者工作台（Creator Studio）与数据洞察服务 | 12 | `community/studio`、`video/videos`、`cmd/async-worker` |
| 十三 | 社区文化、成长激励与荣誉装扮服务 | 11 | `community/{growth,vanity,playgrounds}`、`identity/accounts`、`video/videos`、`platform/sessionguard` |
| 十四 | 商业化生态与创作者变现清结算服务 | 10 | `commerce/{monetization,storefront,promotions}`、`contracts/infra/{billing,entitlement}`、`identity/decorations`、`community/riskcontrol`、`site/analytics`、`cmd/async-worker` |
| 十五 | 社区治理、信任安全（Trust & Safety）与风控防刷 | 16 | `community/{moderation,riskcontrol}`、`platform/{contentfilter,sessionguard,webpolicy}`、`integrations/captcha`、`site/runtimeconfig` |
| 十六 | 国际化、运营配置、开放平台、管理鉴权与高可用运维底座 | 27 | `site/{runtimeconfig,operations,auditquery,analytics,secrets,systemupdate}`、`identity/{pats,rbac}`、`community/{translation,openplatform,federation}`、`platform/{realtimehub,cachecoord}`、`integrations/{pubsub,cachestore,ratestore,translate}`、`library/assets`、`cmd/{realtime-gateway,async-worker}` |
| **合计** | **16 大后端能力域** | **235** | **四象限 105 个扩展叶 + 6 个可执行进程** |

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
- [x] **WebAuthn / Passkey 通行密钥（FIDO2 公钥注册、挑战签发与无密码断言验签）**（[`identity/passkeys`](../../extensions/domains/identity/passkeys) + [`identity/accounts`](../../extensions/domains/identity/accounts) `accounts.session-issuer@1`；基于 `go-webauthn/webauthn`，提供 `/api/v1/me/passkeys*` 与 `/api/v1/auth/passkeys/login/{begin,finish}`，支持 Discoverable 无用户名与标识优先登录、单次 CAS 挑战核销、克隆计数检测、完整封禁/异地预警及 `passkeys` 控制台动态配置）

### 1.3 多因素认证（2FA）与验证投递
- [x] **TOTP 动态口令验证器两步绑定、登录挑战核验与解绑接口**（[`identity/verification`](../../extensions/domains/identity/verification) 标准 RFC 6238 `otpauth://` 签发确认、登录挑战与每日错误锁定）
- [x] **2FA 一次性备用验证码与主恢复码签发及单次 CAS 核销**（[`identity/verification`](../../extensions/domains/identity/verification) 启用 TOTP 时返回 5 枚 6 位单次备用码与 1 枚 24 位重置主恢复码，主恢复码登录自动重置损坏的 TOTP 设备）
- [x] **邮箱二次验证（Email 2FA）开启、登录挑战与解绑接口**（[`identity/verification`](../../extensions/domains/identity/verification) 支持与 TOTP 互斥切换）
- [x] **多场景邮件验证码限频预留与持久投递收据对账**（[`identity/verification`](../../extensions/domains/identity/verification) + [`integrations/maildelivery`](../../extensions/integrations/maildelivery) + [`cmd/dokidoki-ops`](../../cmd/dokidoki-ops) 覆盖注册、登录、改密、找回密码、换绑邮箱、关闭 2FA 场景，55 秒冷却与每日配额门控，SMTP 强制 STARTTLS）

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
- [x] **个人头像受控直传预签名会话接口与资产原子挂载**（[`identity/profiles`](../../extensions/domains/identity/profiles) `POST /api/v1/avatars/upload-sessions` + [`library/assets`](../../extensions/domains/library/assets)）
- [x] **个人主页背景头图（Banner）专用直传上传会话签发与裁切焦点元数据存储**（[`identity/profiles`](../../extensions/domains/identity/profiles) `POST /api/v1/me/banner-upload-sessions`、`PATCH /api/v1/me/profile` 校验 `profile-banner` 资产所有权并存储归一化焦点坐标 `focalX`/`focalY`/`zoom`）
- [x] **个人空间代表作与置顶内容配置接口（支持置顶指定视频、图文动态或专栏文章）**（[`identity/profiles`](../../extensions/domains/identity/profiles) + [`community/space`](../../extensions/domains/community/space) `PUT /api/v1/me/pinned-works`、`GET /api/v1/users/{uid}` 校验作品归属并在读取时实时水合可见性）
- [x] **单用户空间内跨体裁已发布内容检索与分栏聚合查询接口**（[`community/space`](../../extensions/domains/community/space) `GET /api/v1/users/{uid}/works` 通过 `space.works@1` 聚合视频、图文动态、长文专栏与圈子帖，支持 `?kind=`、`?q=`、`?sort=` 与时间线范围裁剪）
- [x] **个人外链名片存储与外部域名/社交主页所有权自动验证（DNS TXT 记录或 `rel="me"` 异步核验绿标）**（[`identity/profiles`](../../extensions/domains/identity/profiles) + [`system/outboundhttp`](../../extensions/system/outboundhttp) `GET/POST/PATCH/DELETE /api/v1/me/external-links*` 与 `/verify`，`rel="me"` 全程经防 SSRF 客户端核验）
- [x] **用户最近活跃与内容发布时刻的省/国家地区级 IP 属地解析与存储投影**（[`identity/profiles`](../../extensions/domains/identity/profiles) + [`integrations/geoip`](../../extensions/integrations/geoip) 粗粒度国家/省区归属记录并随视频、动态、文章、圈子帖与评论发布快照投影）
- [x] **个人资料修改待审标记与管理端资料审批、代改及违规清空接口**（[`identity/profiles`](../../extensions/domains/identity/profiles) `/api/v1/admin/users*`）

### 2.2 身份认证标识与个性化装扮状态
- [x] **官方认证体系后端服务（创作者黄 V、机构蓝 V、领域行家申请工单、管理端审批授予与资料卡认证标识输出）**（[`identity/badges`](../../extensions/domains/identity/badges) `/api/v1/me/verification-badge*`、`/api/v1/admin/verification-badges*`、`/api/v1/users/{uid}/badge` 与 L1 缓存 `badges.summary@1`）
- [x] **用户数字装扮背包与当前佩戴状态服务（头像框、空间背景、评论气泡、昵称色、粉丝勋章及有效期核验）**（[`identity/decorations`](../../extensions/domains/identity/decorations) `/api/v1/decorations/catalog`、`/api/v1/me/decorations*`、`/api/v1/admin/decorations*`，提供 `decorations.equipped@1` 佩戴投影与 `stickers.validate@1` 表情包校验）
- [x] **自定义在线状态与限时心情签名存储（到期自动清理）**（[`identity/profiles`](../../extensions/domains/identity/profiles) `PUT/DELETE /api/v1/me/presence` 读写过期时间并由定时任务自动清理失效心情）
- [x] **个人主页最近访客记录存储、去重更新与隐身访问权限控制**（[`identity/profiles`](../../extensions/domains/identity/profiles) `GET/DELETE /api/v1/me/visitors` 按访客去重刷新时间戳，支持 `invisibleVisit` 隐身访问与访客记录可见性开关）

### 2.3 隐私权限与偏好云端同步服务
- [x] **关注列表、粉丝列表、点赞投币记录与公开收藏夹三级可见性隐私策略与拦截**（[`identity/profiles`](../../extensions/domains/identity/profiles) `privacy.{favorites,following,followers,likes,coins}` 执行 `public` / `followers` / `private` 拦截；另有 `history`、`linkedAccounts`、`website` 偏好字段持久化）
- [x] **细粒度交互与收录隐私策略强制守卫（时间线可见时间范围［三天/半年/全部］、谁可私信我、谁可 `@` 我、默认原图下载/水印授权及禁止搜索引擎/AI 抓取标记输出）**（[`identity/profiles`](../../extensions/domains/identity/profiles) + [`contracts/transport`](../../contracts/transport/robots.go) 经 `profiles.interaction-privacy@1` 供空间/视频/动态/文章/评论/通知执行门控并输出标准 `X-Robots-Tag` 响应头）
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
- [x] **图文动态可见范围守卫（公开、仅粉丝、仅互关好友、指定分组可见、仅自己可见）**（[`community/moments`](../../extensions/domains/community/moments) + [`community/feed`](../../extensions/domains/community/feed) 五级可见性校验，联动 `relationships.mutual@1`、`feedgroups.membership@1` 与 `GET /api/v1/feed` 多源归并）

### 3.3 插画、漫画、摄影与视觉作品集服务
- [x] **高清插画与摄影作品集存储（相机 EXIF 参数结构化提取/可选擦除、主色调色板提取与原图下载权限门控）**（[`community/visualworks`](../../extensions/domains/community/visualworks) + [`integrations/mediaproc`](../../extensions/integrations/mediaproc) + [`library/assets`](../../extensions/domains/library/assets) 基于 `bep/imagemeta` 提取结构化 EXIF 并默认剥离 GPS、基于 `marekm4/color-extractor` 提取主色调色板、支持 JPEG/PNG 无损 EXIF 擦除洁净原档，提供 `/api/v1/visual-works*` 与 `POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download` 原图下载门控）
- [x] **多页连载漫画章节与页序元数据、阅读方向（条漫/右翻/左翻）标记及上下话目录串联接口**（[`community/visualworks`](../../extensions/domains/community/visualworks) `/api/v1/manga-series*`、`/directory` 与 `GET /api/v1/visual-works/{workId}/navigation` 支持 `webtoon`/`rtl`/`ltr` 阅读方向与分卷分话顺序导航）
- [x] **视觉作品敏感分级标记（全年龄 / 敏感遮罩 / 防剧透标记）与 AIGC 生成内容声明字段及过滤查询支持**（[`community/visualworks`](../../extensions/domains/community/visualworks) 支持 `all_ages`/`sensitive_mask`/`spoiler` 分级与青少年模式强制隔离、`none`/`assisted`/`generated` AIGC 声明、`?kind=&sensitivity=&excludeAigc=&aigcOnly=&colorHex=&tagIds=` 过滤与 `visualworks` 动态配置）

### 3.4 深度长文、专栏与连载文集服务
- [x] **结构化富文本 AST / Markdown 双格式长文存储、服务端 XSS 净化、字数与预计阅读时长计算及目录大纲（TOC）提取**（[`community/articles`](../../extensions/domains/community/articles) 支持 `cv<articleNo>` 与无状态可逆 12 位 `DA1...` 短码双轨公开寻址、16 类结构化 AST 块与 Extended GFM Markdown 双向互转、预解析 `$inline$` / `$$display$$` LaTeX 公式保护、`goldmark` + `bluemonday` 净化、持久 `blockId` 段落哈希、9 级可见性服务端物理试读截断 `accessGate` 与 `article-working-drafts` CAS 独立工作草稿隔离）
- [x] **长文内嵌站内富媒体资源引用核验（视频、音频、投票卡片所有权与可见性校验）**（[`community/articles`](../../extensions/domains/community/articles) + [`community/space`](../../extensions/domains/community/space) + [`library/assets`](../../extensions/domains/library/assets) 经 `content.embed-lookup@1` 批量水合 13 类社区内嵌卡片［含视频 `startSeconds` 空降秒数］，并提供 Magic Bytes 白名单与 SHA-256 完整性核验的受控非图片工程附件保险箱 `/api/v1/articles/{articleId}/attachments*` 及多人联合署名握手 `/collaborators*`）
- [x] **专栏连载文集（Anthology）创建管理、文章顺序编排、完结标记与文集订阅接口**（[`community/articles`](../../extensions/domains/community/articles) `/api/v1/anthologies*`、`/api/v1/me/anthologies*`、`/api/v1/users/{uid}/anthologies` 及标准 RSS 2.0 / Atom 1.0 / JSON Feed 1.1 输出）
- [x] **长文历史修订快照存储、版本差异对比（Diff）接口与读者勘误建议提交审核流**（[`community/articles`](../../extensions/domains/community/articles) 不可变 `article-revisions` 快照、基于 `sergi/go-diff` 的 `/revisions/{fromRev}/diff/{toRev}` 差异对比、`/errata` 读者勘误采纳自动升版，以及段评 `annotations` 与主楼 `sage` 免顶帖严格分流）

### 3.5 兴趣圈子、板块论坛与贴吧自治服务
- [x] **兴趣圈子 / 讨论版创建审批、分类目录、圈子资料及入圈准入（自由加入、答题准入、申请审批、邀请私密圈）服务**（[`community/circles`](../../extensions/domains/community/circles) `/api/v1/circles*`、`/api/v1/admin/circles*` 支持四类入圈模式、邀请链接与动态 `runtimecfg` 配置）
- [x] **圈内子分区（Flairs）管理、发帖结构模板校验与圈内帖子 CRUD 接口**（[`community/circles`](../../extensions/domains/community/circles) + [`community/articles`](../../extensions/domains/community/articles) 经窄接口 `circles.mount-policy@1` / `articles.circle-board@1` 统一底层富文档模型与可选单圈挂载 `0..1`，100% 兼容 `/api/v1/circles/{circleId}/posts*` 与 `/api/v1/circle-posts/{postId}*` 并强制私密邀请圈可见性钳制）
- [x] **论坛帖双模列表查询索引（按最后回复时间 `lastRepliedAt` 顶帖排序、按发布时间排序、按热度排序）**（[`community/circles`](../../extensions/domains/community/circles) `GET /api/v1/circles/{circleId}/posts?sort=last_replied|latest|hot|essence` 与置顶优先复合索引，配合主楼 `sage: true` 免顶帖与段评不顶帖不变量）
- [x] **圈子自治版务权限体系（圈主/大小吧主任命、圈内加精/置顶/锁帖禁回/移出圈子/圈内局部禁言封禁及公开版务审计日志接口）**（[`community/circles`](../../extensions/domains/community/circles) `/api/v1/circles/{circleId}/{roles*,bans*,mod-logs}` 与非破坏性「移出本圈」`DELETE /api/v1/articles/{articleId}/circle-mount`：仅卸下 `circleId` 并记入 `circle-mod-logs`，完整保全原作者底层文章）
- [x] **圈子每日签到计数、圈内经验头衔晋升与圈内精品资料库聚合接口**（[`community/circles`](../../extensions/domains/community/circles) `POST /api/v1/circles/{circleId}/check-in`、`GET /api/v1/circles/{circleId}/essence` 与 `GET /api/v1/circles/{circleId}/ranks`）

### 3.6 问答社区、悬赏求助与众包百科（Wiki）服务
- [x] **结构化问题发布、话题关联、问题描述补充与定向邀请用户回答接口**（[`community/qa`](../../extensions/domains/community/qa) `/api/v1/questions*`、`/supplements`、`/invitations` 联动 `topics.ensure@1`、`tags.resolve@1`、`blocking`、`profiles.interaction-privacy@1` 与 `notifications.inbox@1`）
- [x] **积分/硬币悬赏托管提问、提问者采纳最佳答案原子结算及超时未采纳按高赞比例自动分账任务**（[`community/qa`](../../extensions/domains/community/qa) + [`community/growth`](../../extensions/domains/community/growth) `growth.escrow@1` 单事务原子托管与守恒结算、`POST /api/v1/questions/{questionId}/accept-answer` 与 `domains.qa.worker` 最大余数法按净赞比例精确分账/零有效回答退款）
- [x] **一问多答列表服务（每人限一答约束、回答增补修订、赞同反对加权排序与低质回答折叠标记）**（[`community/qa`](../../extensions/domains/community/qa) `(questionId, authorAccountId)` 部分唯一索引强锁每人限一答、`qa-answer-revisions` 不可变修订、Wilson 加权排序、`PUT/DELETE /api/v1/answers/{answerId}/vote` 与自动/管理低质折叠）
- [x] **众包社区百科（Wiki 词条创建、协作者编辑提案提交、版主审核合并、历史版本回滚、词条锁定与术语卡片批量查询接口）**（[`community/wiki`](../../extensions/domains/community/wiki) `/api/v1/wiki/{entries*,proposals*,glossary/batch}`、`/api/v1/admin/wiki/*` 基于 `goldmark`+`bluemonday`+`sergi/go-diff` 实现提案 Diff、乐观锁合入、不可变追加回滚、锁定与 L1 缓存化术语卡端口 `wiki.glossary@1`）

### 3.9 投票、PK 辩论、问卷与接龙共创服务
- [x] **单选/多选文字与图片投票引擎（截止时间、实名/匿名票箱、防重唯一选票约束、投票前隐藏结果控制与票数预聚合）**（[`community/cocreate`](../../extensions/domains/community/cocreate) `/api/v1/polls*` 唯一索引防重投、匿名票箱隔离、投票前隐藏与事务原子计数）
- [x] **红蓝正反阵营观点 PK 台状态管理与分阵营弹幕/短评池接口**（[`community/cocreate`](../../extensions/domains/community/cocreate) `/api/v1/debates*` 站队冷却防刷、分阵营短评/弹幕池及可选 `realtime.publish@1` 实时广播）
- [x] **结构化调查问卷与活动报名表引擎（题型校验、报名名额原子扣减与提交结果异步导出 CSV）**（[`community/cocreate`](../../extensions/domains/community/cocreate) `/api/v1/forms*` + `domains.cocreate.export-worker` 支持 7 类题型严格校验、条件更新零超卖名额扣减/取消释放及防公式注入 UTF-8 BOM 异步 CSV 导出）
- [x] **社区接龙与衍生共创树状父子溯源关系（Parent-Child Remix Graph）存储与查询接口**（[`community/cocreate`](../../extensions/domains/community/cocreate) `/api/v1/remixes*` 物化祖先路径 O(1) 拒环、深度限流与 `content.embed-lookup@1` 树状水合查询）

---

## 四、媒体上传、转码处理与播放阅读服务端支撑

### 4.1 媒体上传签发、对象存储与云端转码管线
- [x] **标准 TUS 1.0.0 视频分片断点续传直传会话签发接口**（[`video/videos`](../../extensions/domains/video/videos) `POST /api/v1/videos/upload-sessions` + [`integrations/objectstorage`](../../extensions/integrations/objectstorage)）
- [x] **图片（头像、视频封面、关注分组封面、收藏夹封面等）受控直传预签名授权与两阶段预约对账账本**（[`library/assets`](../../extensions/domains/library/assets) + [`integrations/objectstorage`](../../extensions/integrations/objectstorage) 660 秒短期上传令牌与业务事务归属强校验）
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
- [x] **作品投币原子事务（校验并扣减用户硬币余额、写入防重投币记录、累加作品硬币计数与创作者经验/收益权重）**（[`community/reactions`](../../extensions/domains/community/reactions) + [`community/growth`](../../extensions/domains/community/growth) `POST /api/v1/reactions/{targetType}/{targetRef}/coins`、`GET /api/v1/me/coins/wallet` 桥接统一复式硬币总账 `growth.coins@1`，事务余额锁、单稿上限 2 币、防自投）
- [x] **「一键三连」组合幂等接口（单次请求协调完成点赞 + 投币 + 加入默认收藏夹）**（[`community/reactions`](../../extensions/domains/community/reactions) + [`library/favorites`](../../extensions/domains/library/favorites) `POST /api/v1/reactions/{targetType}/{targetRef}/triple` 经可选 `favorites.default-video@1` 端口幂等编排点赞、投币与默认收藏夹入夹，重复请求零二次扣币）
- [x] **个人「我赞过的内容」与「最近投币记录」分页查询接口（遵循用户公开/私密隐私开关）**（[`community/reactions`](../../extensions/domains/community/reactions) + [`identity/profiles`](../../extensions/domains/identity/profiles) `GET /api/v1/me/{likes,coins/history}` 与 `GET /api/v1/users/{uid}/{likes,coins}`，执行 `privacy.{likes,coins}` 三级隐私与双向屏蔽拦截并水合作品摘要）

### 5.3 弹幕与站外嵌入服务
- [x] **视频时间点弹幕发射接口（支持滚动 / 顶部 / 底部模式、十六进制颜色、小中大字号与彩虹弹幕标记）**（[`video/danmaku`](../../extensions/domains/video/danmaku) 1–200 字符，支持通过可选 `realtime.publish@1` 广播同屏实时弹幕）
- [x] **视频弹幕按播放时间窗口（`fromSeconds`–`toSeconds`）有界拉取接口与观看者屏蔽规则实时过滤**（[`video/danmaku`](../../extensions/domains/video/danmaku)）
- [x] **弹幕发送者撤回、视频作者删除与管理员清理归档接口**（[`video/danmaku`](../../extensions/domains/video/danmaku)）
- [x] **多 P 视频按独立分集（`partId`）隔离弹幕池存储、索引与查询迁移**（[`video/danmaku`](../../extensions/domains/video/danmaku) `(videoUuid, partId, timeSeconds)` 复合索引、默认主分集 `partId=""` 兼容迁移与 `?partId=` 隔离拉取）
- [x] **弹幕点赞（「+1」幂等计数）与高赞弹幕权重标记接口**（[`video/danmaku`](../../extensions/domains/video/danmaku) `PUT/DELETE /api/v1/danmaku/{danmakuId}/upvote` 原子维护 `upvotes` 并按动态阈值计算高赞权重标记）
- [x] **视频人像/字幕防挡蒙版（SVG / WebMask 时间轴关键帧数据）生成存储与分段下发接口**（[`video/danmaku`](../../extensions/domains/video/danmaku) `GET/PUT/DELETE /api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks` 及异步蒙版生成任务，支持 SVG 路径校验、分段拉取与外部推理回写）
- [x] **高级定位脚本弹幕与字幕君保护弹幕池专用权限校验、独立配额与持久存储**（[`video/danmaku`](../../extensions/domains/video/danmaku) `pool=standard|protected|script` 三池分治、创作者/授权字幕君与角色配额校验及专用参数校验）
- [x] **按历史自然日查询弹幕快照（历史弹幕回溯）接口与创作者弹幕全文检索管理接口**（[`video/danmaku`](../../extensions/domains/video/danmaku) `GET /api/v1/videos/{videoRef}/danmaku/history/{day}`、`GET /api/v1/videos/{videoRef}/danmaku/history-dates`、`GET /api/v1/creator/videos/{videoRef}/danmaku/search` 及每日快照任务）
- [x] **全站作品 OpenGraph / Twitter Card 元数据接口与标准 oEmbed JSON 发现协议端点**（[`site/oembed`](../../extensions/domains/site/oembed) `GET /api/v1/oembed`、`GET /api/v1/embed/metadata/{targetType}/{targetRef}` 与 `GET /api/v1/embed/preview/{targetType}/{targetRef}`，消费 `content.embed-lookup@1` 与动态 `runtimecfg` 配置）

---

## 六、直播、语聊派对与实时同屏服务端

> 当前暂无已落地条目，待建项见 [后端待建勾选池 §六](backend-features-unimplemented.md#六直播语聊派对与实时同屏服务端)。

---

## 七、个人资料库、收藏夹与消费历史沉淀

### 7.1 收藏夹与跨用户播单服务
- [x] **多收藏夹 CRUD 接口与公开 / 私密可见性控制**（[`library/favorites`](../../extensions/domains/library/favorites) 支持标题、500 字简介、封面字段及按创建/更新时间排序）
- [x] **视频幂等加入 / 移出收藏夹与跨用户公开收藏夹访问接口**（[`library/favorites`](../../extensions/domains/library/favorites) 联动隐私开关与双向拉黑拦截）
- [x] **收藏夹条目多态化升级（支持收藏视频、图文动态、插画、长文专栏、圈子帖、问答回答与播客单集）**（[`library/favorites`](../../extensions/domains/library/favorites) `/api/v1/me/favorites/{favoriteId}/items*` 统一多态收藏条目并保持 `/videos*` 100% 向后兼容）
- [x] **收藏夹自定义封面专用直传会话签发接口**（[`library/favorites`](../../extensions/domains/library/favorites) `POST /api/v1/favorites/cover-upload-sessions` + [`library/assets`](../../extensions/domains/library/assets) `favorite-cover` 目的隔离直传与 `assets.uses@1` 纳管）
- [x] **收藏夹内条目自定义排序权重调整、夹内关键词搜索及跨收藏夹批量移动/复制原子接口**（[`library/favorites`](../../extensions/domains/library/favorites) `PUT /api/v1/me/favorites/{favoriteId}/items/reorder`、`GET /api/v1/me/favorites/{favoriteId}/items?q=`、`POST /api/v1/me/favorites/{favoriteId}/items/batch-transfer`）
- [x] **他人公开收藏夹 / 播单订阅收藏接口，以及多人协同收藏夹协作者授权与操作记录服务**（[`library/favorites`](../../extensions/domains/library/favorites) `PUT/DELETE /api/v1/favorites/{favoriteId}/subscribe`、`GET /api/v1/me/subscribed-favorites`、`/api/v1/me/favorites/{favoriteId}/collaborators*` 及 `/activity-log` 协同变更审计流）

### 7.2 稍后再看、历史记录与书签服务
- [x] **观看与浏览历史记录接口、字符串进度锚点（`anchor`）保存及按日分片合并缓冲**（[`library/history`](../../extensions/domains/library/history) 支持 `video`/`photo` 目标类型，播放上报时联动 `noViewHistory` 免记录偏好）
- [x] **个人历史记录关键词安全搜索、单条删除与一键清空接口**（[`library/history`](../../extensions/domains/library/history)）
- [x] **「稍后再看 / 待读清单（Watch & Read Later）」独立上限队列 CRUD 与看完自动移出接口**（[`library/bookmarks`](../../extensions/domains/library/bookmarks) `/api/v1/me/watch-later*` 独立上限队列、排序重排及完播自动移出触发器）
- [x] **跨体裁统一浏览与消费进度历史扩展（覆盖长文阅读百分比、问答、圈子帖、播客秒数与直播观看记录）**（[`library/history`](../../extensions/domains/library/history) `/api/v1/me/consumption-progress*` 支持 `video`/`article`/`qa`/`circle_post`/`podcast`/`live` 进度百分比、秒数与锚点跨端同步）
- [x] **私人跨作品时间点书签与长文划线笔记存储、标签归类检索及结构化 Markdown 导出接口**（[`library/bookmarks`](../../extensions/domains/library/bookmarks) `/api/v1/me/bookmarks*`、`/api/v1/me/bookmarks/export.md` 支持时间点书签、段落划线笔记、多标签筛选与结构化 Markdown 导出）

---

## 八、社交关系链、内容屏蔽与即时通讯（IM）

### 8.1 关注关系链与分组服务
- [x] **幂等关注 / 取消关注（默认上限 2000）、预聚合关注粉丝计数与主客态互关状态接口**（[`community/relationships`](../../extensions/domains/community/relationships)）
- [x] **关注列表与粉丝列表分页查询接口（执行三级隐私开关与双向拉黑拦截）**（[`community/relationships`](../../extensions/domains/community/relationships)）
- [x] **自定义关注分组 CRUD、成员增删（上限 500）、分组封面直传与管理端分组审核接口**（[`community/feedgroups`](../../extensions/domains/community/feedgroups)）
- [x] **特别关注与悄悄关注关系类型扩展（悄悄关注对公开关注列表与被关注通知完全隐身）**（[`community/relationships`](../../extensions/domains/community/relationships) `relationType=normal|special|whisper`、公开列表与计数严密隐身、管理可配上限）
- [x] **独立互关好友分页列表接口、关注对象私人备注名（Alias 存储并在动态/评论查询时按观看者水合）及主动移除粉丝接口**（[`community/relationships`](../../extensions/domains/community/relationships) `GET /api/v1/me/friends`、`PUT/DELETE /api/v1/me/aliases/{uid}`、`DELETE /api/v1/me/followers/{uid}` 及窄批量端口 `relationships.aliases@1`）
- [x] **共同关注交集计算接口（「你关注的 N 人也关注了 Ta」）与基于共同关系链的同好推荐召回**（[`community/relationships`](../../extensions/domains/community/relationships) `GET /api/v1/users/{uid}/mutual-following` 与 `GET /api/v1/me/recommendations/peers` 两跳关系链去重召回）

### 8.2 多维拉黑与全站屏蔽过滤引擎
- [x] **双向用户拉黑规则与联动双向取关、全站主页/交互阻断**（[`community/blocking`](../../extensions/domains/community/blocking) `user` 规则，单账号上限 500）
- [x] **单向用户静默隐藏规则（不取关，仅过滤自身视频列表、关注流、评论与弹幕视图）**（[`community/blocking`](../../extensions/domains/community/blocking) `hide_user` 规则，单账号上限 500）
- [x] **按标签、关键词与防 ReDoS 安全正则表达式（5ms 超时熔断）全站内容屏蔽及分页自动回补**（[`community/blocking`](../../extensions/domains/community/blocking) + [`platform/patterncheck`](../../extensions/platform/patterncheck)）

---

## 九、全渠道消息通知与订阅推送服务端

### 9.1 站内通知收件箱与聚合引擎
- [x] **评论回复与 `@` 提及解析投递收件箱（落库前自动校验接收者拉黑、静音与谁可 `@` 我隐私策略）**（[`community/notifications`](../../extensions/domains/community/notifications) 暴露 `notifications.inbox@1` 并在落库前统一执行双向屏蔽、`profiles.interaction-privacy@1` 与免打扰门控）
- [x] **高频获赞、投币、收藏与转发时间窗口折叠聚合引擎（同一目标合并计数与最近操作者头像列表，防止大 V 消息风暴）**（[`community/notifications`](../../extensions/domains/community/notifications) 滚动时间窗口按 `(recipient, category, targetType, targetRef)` 原子合并计数与最近操作者列表，配套有界异步队列与 `Quiesce` 排空）
- [x] **新增粉丝通知与系统站务通知（稿件审核结果、勋章发放、安全预警、举报回执、处罚与申诉通知）持久投递服务**（[`community/notifications`](../../extensions/domains/community/notifications) 区分同步强落库系统通知与有界异步社交通知，支持 `system`/`follow`/`reply`/`mention`/`like`/`coin` 多类分类）
- [x] **分类型未读通知计数器、游标分页收件箱查询、单类已读与全量一键标为已读接口**（[`community/notifications`](../../extensions/domains/community/notifications) `GET /api/v1/me/notifications`、`/unread-count`、`POST /read-all`、`POST /{notificationId}/read` 与原子维护 `user-notification-counters`）

### 9.2 订阅分发与外部多通道推送网关
- [x] **特别关注创作者发新稿/开播、关注问题新增回答、订阅合集/专栏/番剧更新的异步扇出提醒任务**（[`community/notifications`](../../extensions/domains/community/notifications) `POST /api/v1/me/subscriptions` 与异步分批扇出作业 `notifications.subscription-fanout`）
- [x] **在线用户实时通知角标与弹窗事件经长连接网关即时下发**（[`community/notifications`](../../extensions/domains/community/notifications) + [`realtime/gateway`](../../extensions/domains/realtime/gateway) + [`platform/realtimehub`](../../extensions/platform/realtimehub) + [`cmd/realtime-gateway`](../../cmd/realtime-gateway) 经 `realtime.publish@1` 向 `user:<accountId>` 频道推送实时角标与事件帧）
- [x] **浏览器 Web Push（VAPID 订阅管理与加密载荷推送）及移动端 APNs / FCM 推送通道集成**（[`integrations/webpush`](../../extensions/integrations/webpush) + [`community/notifications`](../../extensions/domains/community/notifications) 基于 `webpush-go`、`apns2` 与 `jwt/v5`，提供 `/api/v1/me/push-devices*` 订阅管理与多端加密推送）
- [x] **离线未读精选通知每日/每周多语言邮件摘要（Email Digest 结合用户语言与时区定时投递）**（[`community/notifications`](../../extensions/domains/community/notifications) `domains.notifications.digest-worker` 经 `cmd/async-worker` / `system/jobs` 按用户本地时区与语种定时汇总并投递邮件摘要）
- [x] **用户分通知类型 × 分投递通道开关矩阵存储与本地时区夜间免打扰（DND）静默拦截策略**（[`community/notifications`](../../extensions/domains/community/notifications) `GET/PUT /api/v1/me/notification-preferences` 细粒度矩阵开关与按 IANA 时区计算的夜间免打扰拦截）

---

## 十、信息流分发、个性化推荐与榜单服务

### 10.1 多体裁关注流与频道分区服务
- [x] **关注创作者与指定关注分组的视频时间倒序信息流接口（兼容游标分页与页码分页，实时执行屏蔽过滤）**（[`community/feed`](../../extensions/domains/community/feed) `GET /api/v1/feed`）
- [x] **全站已发布视频按最新上传或累计播放量分页列表接口（支持按作者 UID 与多标签交集筛选）**（[`video/videos`](../../extensions/domains/video/videos) `GET /api/v1/videos`）
- [x] **多体裁混合关注时间线升级（融合关注作者的视频、图文动态、转发、长文专栏、圈子帖、开播状态与回答，支持 `?kind=` 体裁过滤及大 V 读扩散 + 普通作者写扩散混合模型）**（[`community/feed`](../../extensions/domains/community/feed) 接收反转槽 `feed.sources@1` 并支持普通作者写扩散收件箱 + 大 V 读扩散 N 路归并）
- [x] **关注流上次阅读水位线记录与新动态未读增量计数接口**（[`community/feed`](../../extensions/domains/community/feed) `PUT /api/v1/me/feed/watermark`、`GET /api/v1/me/feed/unread-count`）
- [x] **全站两级频道分区（Category / Partition）元数据配置与按分区筛选分页接口（补齐当前 `GET /api/v1/videos` 缺失的分区过滤）**（[`community/discovery`](../../extensions/domains/community/discovery) `/api/v1/partitions*`、`/api/v1/admin/partitions*` 与 [`video/videos`](../../extensions/domains/video/videos) `GET /api/v1/videos?partition=&subPartition=&category=`）

### 10.2 推荐系统与多维榜单服务
- [x] **首页个性化综合推荐流（「为你推荐」多路召回［协同过滤/标签兴趣/热门补足］、特征排序、已读曝光去重与作者打散服务）**（[`community/discovery`](../../extensions/domains/community/discovery) `GET /api/v1/recommendations/for-you` 四路召回、窗口曝光去重与同作者打散）
- [x] **单作品详情页相似与关联内容推荐召回接口**（[`community/discovery`](../../extensions/domains/community/discovery) `GET /api/v1/recommendations/related/{targetType}/{targetRef}`）
- [x] **推荐负反馈记录接口（「不感兴趣」「减少该作者」「屏蔽该标签/话题」实时写入用户负向画像并过滤后续召回）**（[`community/discovery`](../../extensions/domains/community/discovery) `POST/GET/DELETE /api/v1/me/recommendations/feedback*`）
- [x] **时间衰减综合热度分计算任务与多窗口热门排行榜接口（日榜、三日榜、周榜、分区榜、图文热帖榜、专栏榜）**（[`community/discovery`](../../extensions/domains/community/discovery) `GET /api/v1/rankings/{window}` + `domains.discovery.worker` 定时衰减重算）
- [x] **低粉新人新作冷启动曝光池、人工编辑精选期刊（每周必看）配置接口与小时级飙升榜服务**（[`community/discovery`](../../extensions/domains/community/discovery) `GET /api/v1/discovery/{newbies,surging,weekly-picks*}` 与 `/api/v1/admin/weekly-picks*`）
- [x] **基于 GeoHash / 城市编码的同城动态与线下活动附近发现流接口**（[`community/discovery`](../../extensions/domains/community/discovery) 基于 `mmcloughlin/geohash` 九宫格邻域查询，提供 `GET /api/v1/discovery/nearby` 与 `PUT /api/v1/me/location`）

---

## 十一、全站综合搜索、多语言标签与话题服务

### 11.1 跨体裁检索与搜索增强服务
- [x] **基于 Elasticsearch 的视频关键词全文检索接口（标题 `^3`、标签 `^2`、简介加权相关性排序，故障安全 `503`）及持久意向后台索引对账守护进程**（[`integrations/videosearch`](../../extensions/integrations/videosearch) + [`cmd/async-worker`](../../cmd/async-worker) + [`cmd/dokidoki-ops`](../../cmd/dokidoki-ops)）
- [x] **跨体裁统一搜索索引与多索引联邦查询（覆盖视频、图文动态、长文专栏、问答、圈子帖、用户、公开收藏夹、直播间与条目库）**（[`community/search`](../../extensions/domains/community/search) + [`integrations/searchindex`](../../extensions/integrations/searchindex) `GET /api/v1/search` 接收 `search.sources@1` 覆盖 11 类体裁联邦检索与权限后置过滤）
- [x] **Elasticsearch 索引 Schema 自动化管理与中日韩分词（ICU / IK）、同义词、拼音前缀补全（Autocomplete）及拼写纠错建议接口**（[`community/search`](../../extensions/domains/community/search) + [`integrations/searchindex`](../../extensions/integrations/searchindex) 基于 `go-pinyin`、`gojianfan` 与 `levenshtein` 提供 `GET /api/v1/search/suggest` 及 `/api/v1/admin/search/synonyms*` 与索引 Schema 自动同步）
- [x] **搜索多维过滤与排序扩展（支持发布时间区间、时长档位、分区、字幕有无过滤，以及综合/播放/最新/弹幕/收藏排序）**（[`community/search`](../../extensions/domains/community/search) `GET /api/v1/search` 支持多维过滤与五维排序）
- [x] **结构化高级搜索查询解析器（支持 `from:uid`、精确短语匹配、`-排除词` 及输入数字号/`DK1` 短码直达解析）**（[`community/search`](../../extensions/domains/community/search) 纯函数解析器支持 `from:`、`tag:`、`partition:`、短语引号、`-排除词` 与 `DK1`/数字号直达跳转）
- [x] **个人云端最近搜索词同步接口与全站实时热搜词统计防刷聚合榜服务**（[`community/search`](../../extensions/domains/community/search) `GET/DELETE /api/v1/me/search/history*`、`GET /api/v1/search/hot` 及 `domains.search.hot-worker` 独立用户去重防刷热搜聚合）
- [x] **文本 Embedding 向量混合语义检索（搜字幕/长文语义段落）与插画摄影感知哈希/特征向量以图搜图服务**（[`community/search`](../../extensions/domains/community/search) + [`integrations/embedding`](../../extensions/integrations/embedding) 基于 RRF 融合排序与 `corona10/goimagehash` 提供 `POST /api/v1/search/semantic` 与 `POST /api/v1/search/reverse-image`）

### 11.2 多语言标签与话题服务
- [x] **多语言 UGC 视频标签创建、多语种主名与别名维护、按请求语言动态协商展示名、检索及管理端删除接口**（[`video/tags`](../../extensions/domains/video/tags) 单标签支持最多 32 种语言译名与别名）
- [x] **多语言标签体系跨体裁扩展（图文、长文、问答、音频统一接入 `tags`）与用户订阅关注标签接口**（[`video/tags`](../../extensions/domains/video/tags) + [`contracts/infra/content`](../../contracts/infra/content/content.go) `tags.content-sources@1` 与 `tags.resolve@1`；视频、图文、长文、圈子、视觉作品、问答与百科全量接入规范化 `tagIds`、同义标签屏蔽展开与 `/api/v1/tags/{tagId}/subscription`、`/api/v1/me/subscribed-tags` 用户订阅）
- [x] **标签百科详情、父子上下位与同义标签归并映射、高热标签锁定权限及标签页精选/最新流接口**（[`video/tags`](../../extensions/domains/video/tags) `/api/v1/tags/{tagId}/{wiki,works}`、`/api/v1/admin/tags/{tagId}/{parents/*,merge,lock,featured*}` 支持不可变百科修订、DAG 防环层级、同义归并迁移、人工与高热自动锁定、跨体裁精选/最新/热门流及标准标签 RSS 订阅源）
- [x] **`#话题#` 实体自动创建与管理、话题主持人指派、事件进展时间轴编排及话题热度聚合流接口**（[`community/topics`](../../extensions/domains/community/topics) `/api/v1/topics*`、`/api/v1/admin/topics*` 提供 `topics.ensure@1` 自动落库、主持人指派、事件时间轴与热门聚合流）

---

## 十二、创作者工作台（Creator Studio）与数据洞察服务

### 12.1 创作排期与稿件高级管理接口
- [x] **创作者个人视频稿件状态列表查询接口（返回待审 `pending`、已发布 `published`、已驳回 `rejected` 及驳回原因）**（[`video/videos`](../../extensions/domains/video/videos) `GET /api/v1/me/videos`）
- [x] **跨体裁云端草稿箱自动保存快照、多版本历史存储与指定版本回滚接口**（[`community/studio`](../../extensions/domains/community/studio) `/api/v1/studio/drafts*` 支持视频/动态/长文/圈子草稿自动快照、版本历史与一键回滚）
- [x] **定时发布任务持久化调度器（精确到分钟触发状态切换、索引同步与粉丝动态分发）**（[`community/studio`](../../extensions/domains/community/studio) + [`video/videos`](../../extensions/domains/video/videos) `/api/v1/studio/schedules*` 与分钟级持久化发布调度作业）
- [x] **已发布视频无损换源补档接口（经管理端复审通过后原子替换视频流引用，完整保留原 `videoId`、计数、评论与弹幕）**（[`community/studio`](../../extensions/domains/community/studio) + [`video/videos`](../../extensions/domains/video/videos) `/api/v1/studio/videos/{videoUuid}/source-replacements*` 与 `/api/v1/admin/studio/source-replacements*` 经 `videos.studio@1` 原子换源）
- [x] **作品 A/B 双封面点击率分流实验统计与创作者默认合成水印模板配置服务**（[`community/studio`](../../extensions/domains/community/studio) `/api/v1/studio/cover-experiments*` 确定性分桶与双封面曝光点击统计、`/api/v1/studio/watermark-template`）
- [x] **创作者稿件批量操作接口（批量增删标签、调整分区、修改可见性）**（[`community/studio`](../../extensions/domains/community/studio) `POST /api/v1/studio/works/batch-update` 事务/逐条结果明细返回）

### 12.2 互动集中管理与经营数据聚合服务
- [x] **创作者名下全量作品评论与弹幕跨稿件聚合查询、未读筛选、关键词搜索、批量控评及创作者专属屏蔽词接口**（[`community/studio`](../../extensions/domains/community/studio) `/api/v1/studio/interactions*`、`/api/v1/studio/blocked-words*`）
- [x] **创作者经营核心指标按日预聚合账本（净增/取关粉丝、曝光量、播放阅读量、赞币藏转互动率与环比计算接口）**（[`community/studio`](../../extensions/domains/community/studio) `GET /api/v1/studio/analytics/overview` 与按日指标聚合账本）
- [x] **单作品留存漏斗分析服务（曝光点击率 CTR、观众逐秒留存完播率分桶统计与站内外流量来源归因统计接口）**（[`community/studio`](../../extensions/domains/community/studio) `GET /api/v1/studio/analytics/works/{workRef}/funnel` 与来源归因分桶）
- [x] **创作者受众画像匿名统计聚合（活跃时段分布、设备端占比、新老观众比例与兴趣标签分布接口）**（[`community/studio`](../../extensions/domains/community/studio) `GET /api/v1/studio/analytics/audience` 匿名聚合统计）
- [x] **创作者经营数据报表异步生成导出任务（CSV / PDF）**（[`community/studio`](../../extensions/domains/community/studio) `POST/GET /api/v1/studio/analytics/exports*` + `domains.studio.export-worker` 基于 `go-pdf/fpdf` 与 RFC 4180 CSV 生成）

### 12.3 版权保护服务
- [x] **原创声明与 CC 知识共享协议元数据、站内音视频指纹撞车比对预警及版权侵权投诉（DMCA）工单与证据归档服务**（[`community/studio`](../../extensions/domains/community/studio) `/api/v1/studio/copyright/*`、`/api/v1/dmca/claims*`、`/api/v1/admin/dmca/claims*` 结合 `corona10/goimagehash` 关键帧感知哈希与音频特征指纹撞车比对）

---

## 十三、社区文化、成长激励与荣誉装扮服务

### 13.1 等级、答题与任务硬币账本
- [x] **用户经验值（EXP）事件流水、每日上限控制与社区等级（LV0–LV6）自动晋升及权限门槛守卫**（[`community/growth`](../../extensions/domains/community/growth) + [`platform/sessionguard`](../../extensions/platform/sessionguard) `/api/v1/me/growth*`、`/api/v1/users/{uid}/level`，贡献 `sessionguard.level-guard@1` 实现动态等级门槛校验）
- [x] **入站转正与分区进阶题库管理、随机抽题组卷、限时防重判分与正式会员晋升接口**（[`community/growth`](../../extensions/domains/community/growth) `/api/v1/quizzes/*`、`/api/v1/admin/quizzes/questions*` 支持限时组卷与单次判分晋升）
- [x] **每日签到、连续签到统计、补签卡核销与新手/日常任务进度自动结算中心**（[`community/growth`](../../extensions/domains/community/growth) `/api/v1/me/check-in*`、`/api/v1/me/tasks*`、`/api/v1/admin/tasks*` 原子连续签到、补签卡核销与任务奖励结算）
- [x] **非现金社区虚拟硬币/积分复式账本（每日活跃发放、投币/悬赏/改名扣减、防透支并发安全事务与流水查询接口）**（[`community/growth`](../../extensions/domains/community/growth) 提供 `growth.coins@1` 复式借贷总账、并发防透支与 `/api/v1/me/coins/{ledger,spend}`，与 `community/reactions` 投币钱包统一对账）

### 13.2 靓号、徽章、粉丝团与节庆玩法引擎
- [x] **用户 `uid` 与视频 `videoId` 的 O(1) 区间跳跃发号器底座及管理员过审指定 `videoId` 接口能力**（[`identity/accounts`](../../extensions/domains/identity/accounts)、[`video/videos`](../../extensions/domains/video/videos)）
- [x] **靓号金库管理、连号/回文/纪念号段跳跃规则热更新、靓号认领券核销换号与个人虚荣短链（`/@handle`）路由解析服务**（[`community/vanity`](../../extensions/domains/community/vanity) + [`identity/accounts`](../../extensions/domains/identity/accounts) 双单元无环拆分 `allocator-policy` 无锁 `atomic.Pointer` O(1) 跳跃策略热更新 + `SwapUID` 原子换号与 `GET /@{handle}` 短链解析）
- [x] **成就徽章定义、达成条件核验、全球唯一解锁顺位证书号（`#0001`）原子签发与徽章墙查询接口**（[`community/playgrounds`](../../extensions/domains/community/playgrounds) `/api/v1/achievements*`、`/api/v1/me/achievements*`、`/api/v1/users/{uid}/achievements` 原子单调序列签发全球顺位证书号）
- [x] **创作者专属粉丝团开通、每日互动亲密度升降级计算与全站评论/直播间勋章铭牌水合服务**（[`community/growth`](../../extensions/domains/community/growth) `/api/v1/me/fanclub*`、`/api/v1/fanclubs/{creatorUid}/*` 暴露 `growth.fan-medals@1` 佩戴铭牌水合）
- [x] **评论楼层「踩楼抽奖」任务引擎（开奖时间/指定尾号/可验证随机种子抽取、防刷小号过滤与中奖名单固化公示接口）**（[`community/playgrounds`](../../extensions/domains/community/playgrounds) `/api/v1/raffles*` 支持尾号与 SHA-256 可验证随机种子公平开奖、账龄/等级防小号门槛与结果验算公示）
- [x] **全站节庆主题配置下发、限时口令空投原子抢领（唯一索引防超发）与跨年「时空胶囊」定时解锁服务**（[`community/playgrounds`](../../extensions/domains/community/playgrounds) `/api/v1/festival-theme` 强 ETag + 一键熔断、`/api/v1/airdrops/claim` 唯一索引+原子配额防超发、`/api/v1/time-capsules*` 封存脱敏与到期解锁）
- [x] **个人年度社区足迹离线聚合统计与年度报告数据快照生成服务**（[`community/growth`](../../extensions/domains/community/growth) `GET /api/v1/me/annual-reports/{year}`、`POST /api/v1/admin/annual-reports/{year}/generate` 与 `domains.growth.annual-worker` 离线快照作业）

---

## 十四、商业化生态与创作者变现清结算服务

### 14.1 创作者直接激励与订阅服务
- [x] **单次打赏 / 充电订单创建、支付回调入账与作品/创作者月度及总充电鸣谢榜聚合接口**（[`commerce/monetization`](../../extensions/domains/commerce/monetization) + [`contracts/infra/billing`](../../contracts/infra/billing/billing.go) `/api/v1/monetization/charges*`、`/api/v1/commerce/payments/callback` HMAC 签名回调与月度/总充电鸣谢榜预聚合）
- [x] **创作者包月分档赞助订阅体系（档位定义、周期续费状态机与赞助者专属视频/图文/高清原档访问鉴权守卫）**（[`commerce/monetization`](../../extensions/domains/commerce/monetization) + [`contracts/infra/entitlement`](../../contracts/infra/entitlement/entitlement.go) `/api/v1/creator/sponsorship-tiers*`、`/api/v1/me/sponsorships*`、`domains.monetization.worker` 续费宽限期巡检及统一 `commerce.entitlements@1` 守卫）
- [x] **平台流量分成创作激励金周期核算批处理任务（结合有效完播/完读时长、互动质量与反作弊系数计算分成）**（[`commerce/monetization`](../../extensions/domains/commerce/monetization) + [`community/riskcontrol`](../../extensions/domains/community/riskcontrol) `riskcontrol.trust-signals@1` 与 `domains.monetization.worker` 最大余数法精确分账、`/api/v1/admin/monetization/incentives/*` 与 `/api/v1/creator/incentives/statements`）
- [x] **联合投稿多创作者收益按签约比例自动分账（Split Ledger）结算服务**（[`commerce/monetization`](../../extensions/domains/commerce/monetization) `/api/v1/creator/works/{workKind}/{workId}/split-agreement`、`/api/v1/me/split-agreements*` 与 `/api/v1/creator/split-ledger`，校验 `videos.access@1` 联投成员、全员确认握手与 `sum(shareBps)==10000` 守恒拆账）

### 14.2 会员、付费内容与商城服务
- [x] **平台大会员 / VIP 订阅状态机、续费宽限期管理、高码率流/专享内容鉴权及月度卡券硬币自动派发任务**（[`commerce/storefront`](../../extensions/domains/commerce/storefront) + [`video/transcode`](../../extensions/domains/video/transcode) + [`community/growth`](../../extensions/domains/community/growth) `/api/v1/vip/*`、`/api/v1/me/{vip*,coupons}`、高码率/HDR 播放策略门控及 `domains.storefront.worker` 幂等月度硬币与优惠券派发）
- [x] **买断制付费专栏、系统视频课程（试看试读章节放行、已购鉴权、学习进度记录）与单点付费点播（PPV）服务**（[`commerce/storefront`](../../extensions/domains/commerce/storefront) `/api/v1/paid-offerings*`、`/api/v1/creator/paid-offerings*`、`/api/v1/me/courses/{offeringId}/progress` 试看试读放行与已购鉴权贡献至 `commerce.entitlement-providers@1`）
- [x] **数字个性装扮商城（套装/头像框/表情包专辑库存、购买发放事务与联名创作者销售分成记账）**（[`commerce/storefront`](../../extensions/domains/commerce/storefront) + [`identity/decorations`](../../extensions/domains/identity/decorations) `decorations.grants@1` `/api/v1/mall/decorations*` 限量原子库存扣减、联名创作者分成结算与单调续期背包发放重试补偿）
- [x] **创作者周边与数字商品橱窗管理、库存预占扣减及订单履约状态跟踪服务**（[`commerce/storefront`](../../extensions/domains/commerce/storefront) `/api/v1/creator/showcase/*`、`/api/v1/showcase/orders`、`/api/v1/me/showcase/orders*` 原子库存预占与超时自动释放、物流履约与数字商品签名下载）

### 14.3 商单撮合与原生推广服务
- [x] **官方品牌商单撮合服务（需求发布、创作者报价签约、托管资金冻结验收结算与作品「含商业推广」强制披露标记）**（[`commerce/promotions`](../../extensions/domains/commerce/promotions) `/api/v1/brand-deals/*`、`/api/v1/admin/brand-deals/*` 资金托管冻结/验收自动结算与 `promotions.disclosures@1` 跨载体强制披露锁）
- [x] **自助原生信息流推广投放服务（预算包扣减、定向曝光频控、「推广」透明标记注入与用户负反馈屏蔽过滤）**（[`commerce/promotions`](../../extensions/domains/commerce/promotions) + [`community/feed`](../../extensions/domains/community/feed) + [`community/discovery`](../../extensions/domains/community/discovery) `/api/v1/promotions/*`、`promotions.feed-injector@1` 青少年/VIP 屏蔽、单用户日频控、HMAC 防重放事件扣费与负反馈屏蔽）

---

## 十五、社区治理、信任安全（Trust & Safety）与风控防刷

### 15.1 自动初审与审单调度服务
- [x] **视频先审后发管理端审核接口（待审队列、批准发布、附理由驳回、违规下架归档）**（[`video/videos`](../../extensions/domains/video/videos) `/api/v1/admin/videos*`）
- [x] **用户公开资料与关注分组待审队列及管理端审批/重置接口**（[`identity/profiles`](../../extensions/domains/identity/profiles)、[`community/feedgroups`](../../extensions/domains/community/feedgroups)）
- [x] **管理员对违规评论、弹幕与标签的强制删除归档接口**（[`video/comments`](../../extensions/domains/video/comments)、[`video/danmaku`](../../extensions/domains/video/danmaku)、[`video/tags`](../../extensions/domains/video/tags)）
- [x] **全站分级敏感词与变体匹配引擎（支持配置直接拒发、掩码替换、先发后审或静默转人工队列四级策略）**（[`platform/contentfilter`](../../extensions/platform/contentfilter) + [`community/moderation`](../../extensions/domains/community/moderation) 基于 `BobuSumisu/aho-corasick` + `siongui/gojianfan` + Unicode NFKC 归一化，支持词库热更新广播与四级命中处置策略）
- [x] **审核工单优先级派单队列、审核员领单租约锁（防多人重复审同一单）、批量裁决接口与审核质检抽样接口**（[`community/moderation`](../../extensions/domains/community/moderation) `/api/v1/admin/moderation/{cases*,qa-samples*}` 优先级队列、原子租约防撞单、批量裁决与 QA 抽检）

### 15.2 举报聚合、精细处罚与众包治理服务
- [x] **账号阶梯封控接口与会话实时拦截（支持定时到期或永久禁言 `muted` 与封禁 `banned`：禁言保留只读与安全自服务并阻断 UGC 写入；封禁吊销全端会话并降级匿名；支持封控列表与解封）**（[`identity/accounts`](../../extensions/domains/identity/accounts) + [`platform/sessionguard`](../../extensions/platform/sessionguard)）
- [x] **全场景用户举报提交接口（覆盖全量 UGC 与账号；自动固化被举报时刻内容快照、同目标举报合并升级与处置结果自动通知举报人）**（[`community/moderation`](../../extensions/domains/community/moderation) `POST /api/v1/reports`、`GET /api/v1/me/reports` 按目标聚合去重升级、固化内容快照并经 `notifications.inbox@1` 回传处置结果）
- [x] **细粒度单项能力限制守卫（支持独立限制发弹幕、改资料、发私信或公域推荐池降权，无需一刀切全站禁言）**（[`community/moderation`](../../extensions/domains/community/moderation) + [`platform/sessionguard`](../../extensions/platform/sessionguard) 贡献 `sessionguard.capability-guard@1` 与 `moderation.demotion@1`，提供 `/api/v1/admin/users/{uid}/capability-restrictions*` 与 `/api/v1/me/restrictions`）
- [x] **用户社区信用分增减流水账本、处罚决定书下发、附证据在线申诉工单复核流及月度治理公示数据汇总接口**（[`community/moderation`](../../extensions/domains/community/moderation) `/api/v1/me/{credit-score*,penalties,appeals*}`、`/api/v1/admin/appeals*` 与 `/api/v1/governance/transparency/{month}`）
- [x] **众包「风纪委员会」自治评审后端服务（高信用评审员资格准入、争议评论/弹幕匿名脱敏抽样派发、投票共识结算与自动处置）**（[`community/moderation`](../../extensions/domains/community/moderation) `/api/v1/jury/*`、`/api/v1/me/jury/status`、`/api/v1/admin/jury/cases` 高信用准入、匿名盲抽派发与投票共识自动执行）
- [x] **公共事件多方背景附注（Community Notes 附注提交、跨立场评分共识算法与达标附注自动挂载展示接口）**（[`community/moderation`](../../extensions/domains/community/moderation) `/api/v1/community-notes*` 跨立场桥梁共识评分与自动挂载）

### 15.3 风险挑战、反作弊与安全头
- [x] **分业务等级（9 类准入通道，含开放 API 独立配额）的进程内/分布式 IP + 账号双维度令牌桶限流与在途并发门控**（[`platform/webpolicy`](../../extensions/platform/webpolicy) + [`integrations/ratestore`](../../extensions/integrations/ratestore) 超限返回 `429` 与 `Retry-After`）
- [x] **Cookie 写请求同源 Origin / CSRF 强制拦截、严格凭证化 CORS 白名单、1 MiB 请求体上限、未知 JSON 字段拒绝与外部源双层防 SSRF 拨号校验**（[`platform/sessionguard`](../../extensions/platform/sessionguard)、[`platform/webpolicy`](../../extensions/platform/webpolicy)、[`integrations/releasefeed`](../../extensions/integrations/releasefeed)）
- [x] **高风险操作自适应人机验证令牌核验（按风险策略在异常注册、撞库登录、高频发评时强制校验服务端验证码票据）**（[`community/riskcontrol`](../../extensions/domains/community/riskcontrol) + [`integrations/captcha`](../../extensions/integrations/captcha) + [`platform/sessionguard`](../../extensions/platform/sessionguard) 贡献 `sessionguard.captcha-guard@1`，提供 `/api/v1/risk/captcha/{challenge,verify}` 支持 Turnstile / hCaptcha / 内置挑战）
- [x] **刷量与黑灰产群控异步识别清洗任务（异常播放量、机器买赞刷粉识别拦截与虚假计数回滚）**（[`community/riskcontrol`](../../extensions/domains/community/riskcontrol) `/api/v1/risk/events`、`/api/v1/admin/risk/{incidents*,quarantined*}` 与 `domains.riskcontrol.worker` 异常簇检测、账号隔离及 `risk.rollback-hooks@1` 计数回滚）
- [x] **API 与静态响应安全头统一注入配置（`Strict-Transport-Security`、`X-Content-Type-Options`、`X-Frame-Options`、`Referrer-Policy`）**（[`platform/webpolicy`](../../extensions/platform/webpolicy) + [`site/runtimeconfig`](../../extensions/domains/site/runtimeconfig) 全站 `security-headers` 中间件层与 `webpolicy.security-headers@1` 控制台动态热覆盖）

---

## 十六、国际化、运营配置、开放平台、管理鉴权与高可用运维底座

### 16.1 服务端国际化（i18n）、多语种扩展与机器翻译
- [x] **无状态 BCP-47 多语言请求协商与去中心化单叶词条/富模板引擎**（[`platform/expression`](../../extensions/platform/expression) + [`contracts/expression`](../../contracts/expression) 含验证邮件 9 语种双格式模板与无状态语言链协商）
- [x] **减弱动态效果（`reducedMotion`）、公英制单位（`unitSystem`）与 IANA 时区用户偏好存储接口**（[`identity/profiles`](../../extensions/domains/identity/profiles)）
- [x] **业务叶与平台叶 HTTP 错误/提示词条扩展更多语种语言包（如 `zh-Hant`、`ja`、`ko` 等，维持与 `en.json` 100% 键对齐守卫）**（全仓所有 HTTP 业务叶与 3 个平台叶完备覆盖 `en`/`zh-Hans`/`zh-Hant`/`ja`/`ko` 5 语种，由 [`tests/arch/i18n_guard_test.go`](../../tests/arch/i18n_guard_test.go) 与 [`tests/arch/modern_api_guard_test.go`](../../tests/arch/modern_api_guard_test.go) 强制执行 100% 键与占位符对齐门禁）
- [x] **社区 UGC 帖子与评论按需机器翻译代理与结果缓存服务**（[`community/translation`](../../extensions/domains/community/translation) + [`integrations/translate`](../../extensions/integrations/translate) `POST /api/v1/translate`、`GET /api/v1/translate/languages`、`GET/DELETE /api/v1/admin/translate/cache*` 支持 SHA-256 内容键 L1 + `datastore` 持久缓存与按用户/游客日配额控制）

### 16.2 站点运营配置与活动后端服务
- [x] **首页轮播 Banner、分区运营推荐位与全站弹窗公告定时上下线配置及强缓存（ETag）只读下发接口**（[`site/operations`](../../extensions/domains/site/operations) `GET /api/v1/site/placements` 强 SHA-256 `ETag`/`304` + `hotcache` 及 `/api/v1/admin/site/placements*` 定时排期 CRUD）
- [x] **主题征稿激励活动后端服务（活动配置、关联标签投稿自动入围统计、人气/评委评分汇总与奖励发放账本）**（[`site/operations`](../../extensions/domains/site/operations) `/api/v1/contests*`、`/api/v1/admin/contests*` 加权评分排名、防重奖励账本与可选 `growth.coins@1` 自动发币）
- [x] **官方公告、面向用户的更新日志（Changelog）、帮助文档 CRUD 及用户反馈客服工单后端服务**（[`site/operations`](../../extensions/domains/site/operations) `/api/v1/site/{announcements*,changelogs,help-docs*}`、`/api/v1/admin/site/docs*` 及 `/api/v1/{me,admin}/support-tickets*` 含内部备注严格脱敏）
- [x] **面向外部状态页的子系统健康度历史采样与故障事件通告接口**（[`site/operations`](../../extensions/domains/site/operations) `GET /api/v1/status`、`/api/v1/status/incidents`、`/api/v1/admin/status/*` 与 `domains.operations.worker` 周期探活采样及 24h 可用率计算）

### 16.3 开放平台、Webhook、Bot 与内容协议
- [x] **全站 HTTP 路由 1:1 自动化静态拼装标准 OpenAPI 3.1.0 规范与契约表面防破坏锁**（[`tools/extcatalog`](../../tools/extcatalog) `openapi` 命令与 [`tools/surfacecheck`](../../tools/surfacecheck)）
- [x] **个人访问令牌（Personal Access Token 细粒度权限 Scopes、过期时间、最后使用记录）与开放 API 独立配额限流**（[`identity/pats`](../../extensions/domains/identity/pats) + [`platform/sessionguard`](../../extensions/platform/sessionguard) `/api/v1/me/tokens*`、`GET /api/v1/pats/scopes` 贡献 `sessionguard.pat-resolver@1`，SHA-256 哈希落库并强制执行独立 `admission.OpenAPI` 配额限流）
- [x] **创作者与圈子出站 Webhook 事件订阅投递（HMAC 签名、指数退避重试与投递日志）及官方机器人（Bot 账号与指令网关）**（[`community/openplatform`](../../extensions/domains/community/openplatform) `/api/v1/{me,circles/{circleId}}/webhooks*` HMAC-SHA256 签名 + 防 SSRF 投递与指数退避重试，以及 `/api/v1/{bots*,admin/bots*}` 官方 Bot 指令网关）
- [x] **创作者作品流、专栏文集、圈子与标签频道标准 RSS / Atom / JSON Feed 订阅源输出端点**（[`community/openplatform`](../../extensions/domains/community/openplatform) 基于 `gorilla/feeds` 提供 `/api/v1/feeds/{users/{uid},anthologies/{anthologyId},circles/{circleId},tags/{tagId}}/{rss|atom|json}` 及被动槽 `syndication.sources@1`）
- [x] **可选联邦宇宙协议桥接（ActivityPub / AT Protocol Actor 发现与跨实例动态互通）**（[`community/federation`](../../extensions/domains/community/federation) 默认关闭并经 `runtimecfg` 热启停，基于 `go-fed/httpsig` 提供 WebFinger、Actor JSON-LD、Outbox/Inbox 验签投递、实例屏蔽策略与 ATProto `/.well-known/atproto-did` / `resolveHandle`）

### 16.4 管理权限（RBAC）、安全审计、BI 聚合与特性开关
- [x] **基于点分逻辑权限码的动态角色权限管理接口（权限与角色 CRUD、用户角色指派、降权即时吊销全端会话）**（[`identity/rbac`](../../extensions/domains/identity/rbac) `/api/v1/admin/rbac*`）
- [x] **独立审计数据库 + 本地 `bbolt` 预写重试日志（WAL）持久安全审计底座**（[`platform/audit`](../../extensions/platform/audit) + [`system/auditstore`](../../extensions/system/auditstore)）
- [x] **强制仅限 `Bearer` 令牌且绕过缓存直查主库的白名单逻辑密钥只读查询接口**（[`site/secrets`](../../extensions/domains/site/secrets) + [`integrations/secretreader`](../../extensions/integrations/secretreader)）
- [x] **审计数据库分页检索、按操作人/动作/目标对象多维过滤与合规归档导出管理端接口**（[`site/auditquery`](../../extensions/domains/site/auditquery) + [`system/auditstore`](../../extensions/system/auditstore) `GET /api/v1/admin/audit-logs` 与 `POST /api/v1/admin/audit-logs/export` 强制 `RequireBearerOnly`、防 CSV 公式注入、输出 `X-Export-SHA256` 并自审计导出动作）
- [x] **管理端全站运营核心指标（DAU/MAU、留存率、日产消量、审核队列积压 SLA、营收汇总）离线/准实时聚合查询接口**（[`site/analytics`](../../extensions/domains/site/analytics) `/api/v1/admin/bi/{overview,retention,content-flow,moderation-sla,revenue,events,rollup}` 接收 `analytics.collectors@1` 并由 `domains.analytics.worker` 离线聚合 D1/D7/D30 留存与 SLA）
- [x] **运行时特性开关（Feature Flags 按用户 UID 哈希比例、角色或白名单灰度计算及一键熔断降级配置接口）**（[`site/runtimeconfig`](../../extensions/domains/site/runtimeconfig) `/api/v1/admin/runtime-config*`、`/api/v1/admin/feature-flags*`、`/api/v1/feature-flags/evaluate` 全站动态控制台配置 Schema 注册表与一键熔断开关）

### 16.5 高可用缓存、多副本协同、自动回收与平滑自更新底座
- [x] **单实例有界内存热点缓存（`otter/v2` + `singleflight` 防击穿 + 代际围栏防脏回填）**（[`system/hotcache`](../../extensions/system/hotcache)）
- [x] **外部依赖超时控制、最大并发信号量与 `gobreaker` 熔断器门控**（[`system/dependency`](../../extensions/system/dependency) + [`system/outboundhttp`](../../extensions/system/outboundhttp)）
- [x] **离线数据库索引漂移巡检、发号序列与预聚合计数断点续跑修复、留存统计与跨叶孤儿媒体资产盘点 CLI**（[`cmd/dokidoki-ops`](../../cmd/dokidoki-ops) 及备份恢复演练 [`tools/recoverydrill`](../../tools/recoverydrill)）
- [x] **进程存活（`/healthz`）与写主库就绪探针（`/readyz`）、Prometheus 指标、W3C 分布式追踪（Zipkin v2 导出）及 mTLS 审计租约动态日志调级**（[`site/probes`](../../extensions/domains/site/probes)、[`system/observability`](../../extensions/system/observability)、[`system/telemetry`](../../extensions/system/telemetry)、[`system/http`](../../extensions/system/http)）
- [x] **基于 Universal Update Source Schema v2 离线 Ed25519 多签验签的角色中立多目标自更新编排、6 类可插拔驱动（受管多守护进程/后端托管静态包热切/宿主机白名单脚本钩子/远端 HMAC Webhook）、`/readyz` 自愈回退与 8 阶段 `PhaseReceipt` 实时 SSE 控制面**（[`site/systemupdate`](../../extensions/domains/site/systemupdate) + [`integrations/releasefeed`](../../extensions/integrations/releasefeed) + [`system/releasehost`](../../extensions/system/releasehost) + [`cmd/system-updater`](../../cmd/system-updater) + [`tools/localrelease`](../../tools/localrelease)）
- [x] **双架构（`linux/amd64`、`linux/arm64`）确定性零 CGO 构建、离线 `govulncheck` 源码与二进制符号漏洞扫描、CycloneDX SBOM 及宽松开源许可证门禁**（[`tools/localrelease`](../../tools/localrelease)）
- [x] **多副本分布式适配器（跨节点二级缓存 `integrations/cachestore`、跨节点分布式限流 `integrations/ratestore`、跨实例消息背板 `integrations/pubsub` 与异步重任务 Worker）**（[`integrations/cachestore`](../../extensions/integrations/cachestore) + [`platform/cachecoord`](../../extensions/platform/cachecoord)、[`integrations/ratestore`](../../extensions/integrations/ratestore)、[`integrations/pubsub`](../../extensions/integrations/pubsub) + [`platform/realtimehub`](../../extensions/platform/realtimehub) + [`cmd/realtime-gateway`](../../cmd/realtime-gateway)、[`system/jobs`](../../extensions/system/jobs) `heavy-worker` + [`cmd/async-worker`](../../cmd/async-worker)，默认单机零外部中间件开箱即用，配置后零代码切换多副本）
- [x] **孤儿媒体文件两轮零误判影子盘点后定时自动回收销毁守护任务**（[`library/assets`](../../extensions/domains/library/assets) `domains.assets.orphan-gc` + `domains.assets.orphan-gc-schema` 默认 `dryRun: true` 两轮零误判快照确认后再调用对象存储安全销毁）
- [x] **零配置四库隔离 SQLite 启动、引擎无关 `datastore` 三路可插拔驱动（SQLite / PostgreSQL / MongoDB）、Console 动态存储探针/无停机热切/跨引擎在线数据迁移与本地事务发件箱事件总线底座**（[`system/storage`](../../extensions/system/storage)、[`system/datastore`](../../extensions/system/datastore)、[`system/eventbus`](../../extensions/system/eventbus)、[`integrations/datastore_sqlite`](../../extensions/integrations/datastore_sqlite)、[`integrations/datastore_postgres`](../../extensions/integrations/datastore_postgres)、[`integrations/datastore_mongo`](../../extensions/integrations/datastore_mongo)、[`site/runtimeconfig`](../../extensions/domains/site/runtimeconfig) `/api/v1/admin/runtime-config/{topology,stores/probe,stores/{storeId},bindings,migrations*}` 及主选集 [`catalog/serverfull`](../../extensions/catalog/serverfull)）

---

[← 文档中心](../README.md) · [⇄ 后端待建勾选池](backend-features-unimplemented.md) · [用户前端待建池](web-features-unimplemented.md) · [管理台待建池](console-features-unimplemented.md)
