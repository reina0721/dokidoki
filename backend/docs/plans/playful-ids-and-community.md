# 高可玩性编号体系与社区玩法蓝图（Phase 2）

[← 上一篇：现代 API 收官与联调计划](active-modernization.md) · [文档中心](../README.md) · [下一篇：多人在线互动社区演进总览 →](community-evolution-roadmap.md)

本蓝图规划面向二次元视频社区的 **Phase 2 热插拔高可玩性体系**，在严格遵守微内核四象限、单叶自治与“物理删叶 100% 净退”的前提下，打通编号文化、可组合规则引擎、站长造物主控制台与用户沉浸式探索体验。

> **底座就绪状态**：本蓝图依赖的 **Phase 1 核心底座已在当前源码落盘**——包括 `accountId` / `videoUuid`（UUIDv7）与对外 `uid` / `videoId`（`int64`）彻底解耦、O(1) 跳跃发号器（[`accounts/.../allocator.go`](../../extensions/domains/identity/accounts/internal/identifier/allocator.go) 与 [`videos/.../allocator.go`](../../extensions/domains/video/videos/internal/identifier/allocator.go)）、版本化可逆双射短码（[`videos/.../shortcode.go`](../../extensions/domains/video/videos/internal/shortcode/shortcode.go)）、评论单调楼层 `floor` 以及用户偏好 `reducedMotion` 静默开关。以下三枚高阶玩法叶可在后续任意时刻零侵入热插拔接入。

---

## 一、编号形态全景矩阵

| 编号形态 | 适用实体 | 核心特征与社区玩法上限 |
|---|---|---|
| **纯正整数（`int64`）** | `uid`、`videoId`、评论 `floor`、`tagId`、`favoriteId` | 简短有序、携带编年史坐标与稀缺感：支撑开服元老号段（`#1~#999`）、豹子/顺子/回文靓号、整千/整万里程碑投稿、1L 沙发与彩蛋楼层踩楼抽奖。 |
| **双轨叠加（`int64` ↔ 可逆短码）** | `videoId`（`10086` ↔ `DK1...`） | 底层只存唯一 `int64`，外层通过纯数学双射零查库互转，路由兼容两种输入，兼顾防顺序遍历与数字编号文化。 |
| **混合语义顺位编码** | 徽章证书号、活动门票、限时口令、`@handle`、虚荣短链 | 语义前缀 + 全球纯数字解锁顺位或口令（如 `S1-EGG-#0019`、`FEST26-000721`、`/@reina`），兼具辨识度与收藏炫耀价值。 |
| **纯小写 UUIDv7** | `accountId`、`videoUuid` 及全部内部实体 ID | 全站跨叶关联外键永久绑定不可变的 `accountId` 与 `videoUuid`，使“凭券更换靓号 `uid`”、“草稿过审再落 `videoId`”与“官方保留号重发”零历史数据断裂。 |

---

## 二、三层可组合玩法引擎（Trigger × Rule × Effect）

为避免把特定活动逻辑硬编码散落在 `videos`、`comments`、`danmaku` 内部，跨能力互动统一抽象为正交三层积木：

```mermaid
flowchart LR
    subgraph T["1. 纯语义触发事实 (Trigger)"]
        T1["账号注册 / 获得 UID"]
        T2["视频过审正式落 videoId"]
        T3["评论落楼 floor / 发送特定弹幕"]
        T4["访问保留路由 / 搜索暗号"]
    end

    subgraph R["2. 可编排规则引擎 (Rule)"]
        R1["编号模式: 号段 / 尾号 / 豹子 / 回文"]
        R2["时空窗口: 站庆日 / 跨年零点 / 深夜时段"]
        R3["聚合阈值: 个人连击 / 全站共创进度条"]
        R4["多步状态机: ARG 寻宝任务链 A -> B -> C"]
    end

    subgraph E["3. 表现与权益发放 (Effect)"]
        E1["视觉氛围: 烟花雨 / 进度条小人 / 限定皮肤"]
        E2["稀缺荣誉: 全球顺位证书号徽章 / 楼层角标"]
        E3["社区权益: 靓号认领券 / 邀请码 / 虚荣短链"]
        E4["里世界探索: 隐藏彩蛋剧场 / 站长纪念信"]
    end

    T --> R
    R --> E
```

---

## 三、站长「造物主控制台」与用户「沉浸式探索」双视角设计

### 1. 站长在 `console` 的无代码运营能力
- **号码版图与靓号金库**：可视化配置保留号段（如官方/NPC 段、创始贡献者段）与自动拦截规则（豹子、顺子、回文、整千整万、自定义纪念号），支持在“顺序 `+1`”、“防算号随机小步长”与“盲盒自然掉落”间切换；被拦截靓号进入金库支持定向颁授或凭券兑换。
- **全站节庆与整活剧本排期器**：按起止时间排期下发节日 Logo、点赞爆发粒子、播放器进度条小人与愚人节趣味展示开关，到期自动复原。
- **ARG 站内解谜编排器与实时观战台**：编排跨页面线索链（如保留号彩蛋页 → 搜索暗号 → 指定视频弹幕通关），自动颁发限量全球顺位徽章，并在后台实时查看各关通关漏斗与首通名单。
- **限时口令空投**：随时配置限量名额、有效期与外观奖励的趣味口令。
- **安全护栏四件套**：白名单灰度预览模式（`preview_only`）、强制 TTL 自动过期与一键总熔断、防刷账号门槛 + `admission` 频控、全管理动作写入 `audit` 不可篡改审计。

### 2. 用户在 `web` 的探索与收集体验
- **轻量微彩蛋与静默尊重**：神秘数字巡礼、播放器秘籍皮肤、连击彩蛋；同时尊重极简观影党，开启 `profiles` 中的 `reducedMotion` 即一键关闭非必要彩蛋动效。
- **成就博物馆与稀缺顺位**：未解锁彩蛋仅展示剪影与谜面线索，已解锁徽章展示全站达成率与全球唯一顺位号（`#0019`）。
- **集体共鸣玩法**：基于不可篡改单调 `floor` 的公平踩楼抽奖、弹幕暗号接龙、全站共创充能进度条与跨年「时空胶囊」。

---

## 四、三枚热插拔扩展叶落盘拓扑

Phase 2 按需引入三枚完全自治的扩展叶，不污染任何核心业务叶：

| 规划扩展叶目录 | 核心职责与私有集合归属 | 与核心域的极窄交互边界 | 物理删叶后果 |
|---|---|---|---|
| `domains/community/vanity` | 靓号金库、号段/规律规则、认领券、定向换号审批、`@handle` 与虚荣短链映射 | 向 `accounts` / `videos` 注入可选发号跳跃策略；消费 `accounts.directory@1` / `videos.cards@1` 解析目标 | 删叶后自动回退默认连续 `+1` 发号与标准数字路径，0 残留 |
| `domains/community/playgrounds` | Trigger × Rule × Effect 引擎、成就顺位证书、共创进度条、ARG 解谜漏斗、口令空投、踩楼抽奖、时空胶囊 | 订阅单向非阻塞事实或按需拉取已提交数据核验；自持集合、`internal/locales/*.json` 与 `openapi.yaml` | 删叶后全部活动与成就玩法 100% 净退，主站观影与投稿零感知 |
| `domains/site/atmosphere` | 站长节庆/愚人节定时剧本、全站皮肤/粒子/神秘数字配置下发、灰度白名单与一键熔断 | 纯独立配置管理与强缓存只读下发叶（附 ETag + `Content-Language`） | 删叶后前端自动回落默认清爽主题，零报错零残留 |

---

## 五、六项架构红线与硬性实施约束

在实现上述三枚扩展叶时，必须严格遵守以下六项工程约束：

1. **双单元拆分严防 `vanity` 静态依赖环**：
   - 若同一单元既向 `accounts`/`videos` 提供发号策略，又消费 `accounts.directory@1`/`videos.cards@1`，会形成静态环依赖被 `extcatalog check` 拒绝。
   - 必须拆为同叶不同向的两个单元：`domains.vanity.allocator-policy`（仅依赖 `database.connection`，对外提供 `vanity.id-policy@1`）与 `domains.vanity.http`（消费 `accounts`/`videos` 目录与定向赋号端口处理管理与兑换请求）。
2. **发号热路径 O(1) 跳跃与内存快照铁律**：
   - 发号位于 MongoDB 多文档事务内，严禁逐号循环查库；策略必须实现 `NextEligible(candidate int64) int64` O(1) 整段跳跃，并以 `atomic.Pointer` 不可变内存快照驻留，规则自动覆盖的号码采用虚拟池 + 稀疏状态表存储。
3. **主事务绝对隔离**：
   - 任何玩法触发、成就计算与进度累加严禁阻塞注册、登录、视频投稿与评论写入主事务。
4. **复用 `kernel/bus` 拒造全局事件大包 + 多副本稀缺发奖一致性**：
   - 严禁在 `contracts/events/` 新建罗列几十种业务事件的全局大包；复用 [`kernel/bus/topic.go`](../../kernel/bus/topic.go) 有界非阻塞通道传递极窄信号。
   - 氛围与充能增量走异步尽最大努力投递；限量顺位徽章、里程碑与口令空投必须通过 **MongoDB 唯一索引 `(ruleId, accountId)` + 原子配额扣减 + 提交事实反查核验（Pull/Verify-on-Claim）** 保证多副本零超发、重启零丢失。
5. **正则与客户端边界**：
   - 号码规律匹配优先采用受限枚举模板（连号/顺子/回文/后缀/区间），任何自定义模式必须经 `platform/patterncheck` 安全检查，严禁裸拼数据库 `$regex`；纯前端交互彩蛋不在每次点击时请求后端；时空胶囊独立建表，绝不污染核心评论与弹幕主集合索引。
6. **原生遵守多语言与 OpenAPI 守卫**：
   - 三枚新叶落地时同样自持 `internal/locales/{en,zh-Hans}.json` 与 `openapi.yaml`，自动纳入 `i18n_guard_test.go`、`anti_pileup_test.go`、`modern_api_guard_test.go` 与物理删叶冷构建验证。

---

[← 上一篇：现代 API 收官与联调计划](active-modernization.md) · [文档中心](../README.md) · [下一篇：多人在线互动社区演进总览 →](community-evolution-roadmap.md)
