# ADR: 阶段一社区业务闭环与单机高并发底座

Status: implemented

[← 架构演进与 ADR](../architecture-evolution.md) · [文档中心](../../README.md) · [后续演进 ADR：「外简内熟」自研轮子收敛与成熟开源内核换血 →](2026-12-06-mature-foundations-and-wheel-convergence.md)

## Problem

在完成微内核三模块与现代 `/api/v1` 底座后，面向高并发在线视频社区运行时存在两类结构性缺口：

1. **业务闭环与风控盲区**：`POST /api/v1/videos/{videoRef}/views` 未驱动播放量递增；`platform/webpolicy` 准入策略对 `Guarded` / `Credentials` 静默放行且高频写接口未全量接入；`community/blocking` 的关键词与正则屏蔽规则从未在读链路执行编译匹配，且缺少 `operatorUid` 反向索引导致详情查询触发全表扫描；弹幕缺少撤回与清理入口，账号缺少阶梯禁言/封禁写入与写边界拦截。
2. **热点读写直穿与锁冲突**：视频详情、会话认证、RBAC 权限、资料卡与屏蔽策略无进程内 L1 缓存与单飞合并；赞踩与关注统计在热路径反复执行全表 `CountDocuments`；热门视频并发评论在同一 `Snapshot` 多文档事务内争抢 `sequence-values` 引发冲突风暴；关注动态流无上限拉取且仅支持深翻页。

## Decision

在不引入新外部中间件（保持纯 MongoDB + 进程内底座）、坚持单叶自治与零全局堆积物的前提下，确立七项阶段一核心设计：

1. **通用底座先行**：新增系统叶 [`system/hotcache`](../../../extensions/system/hotcache/extension.json)（`HOTCACHE_ENABLED`，提供 `hotcache.factory@1`），内置有界 L1 缓存、Singleflight 与宿主停机回收（后续在[「外简内熟」内核换血 ADR](2026-12-06-mature-foundations-and-wheel-convergence.md) 中升级为自适应 W-TinyLFU `otter/v2 + x/sync/singleflight` 内核并免除业务手算字节），向 `system/observability` 注册 `read.cache` 指标信号；`platform/webpolicy` 与 `platform/sessionguard` 统一承接全部 8 类准入限流与账号状态拦截。
2. **异步攒批播放量闭环**：[`video/videos`](../../../extensions/domains/video/videos/extension.json) 新增独立单元 `domains.videos.views`，登录与匿名观看均按 `VIDEOS_VIEW_DEDUP_WINDOW`（默认 `6h`）在有界内存窗口去重（已统一收敛至 `hotcache` `videos-view-dedup` TTL 命名空间），`GET /api/v1/videos/{videoRef}` 保持纯只读，仅由 `POST /views` 入队并通过异步有界 `BulkWrite` 落盘、停机 `Quiesce` 排空。
3. **双键限流与真实重试时间**：`platform/webpolicy` 接通全部 8 个准入类别（含 `Guarded`、`Credentials`、`Interaction`、`Lookup`），支持 IP 与账号分离配额（`peerRatePerSecond`/`peerBurst` 与 `accountRatePerSecond`/`accountBurst`），触发 `429` 时输出精确计算的 `Retry-After` 秒数，并在 `system/observability` 指标白名单完整放行全部类别。
4. **缓存化 `regexp2` 屏蔽与无环取关**：`community/blocking` 拆分独立内部缓存单元 `domains.blocking.cache` 共享每账号编译后 `regexp2`（ECMAScript 语法，单次 5ms 超时）策略，后置文本过滤单页最多回补 1 页；`community/relationships` 拆分薄写单元 `domains.relationships.unfollow`（`relationships.unfollow@1`）供 `blocking` 消费，消除两叶双向循环依赖。
5. **阶梯封控与高敏直查主库**：`muted` 允许登录、浏览、登出与改密，在 `RequireActiveSession` 写边界统一拦截 UGC 写入；`banned` 立即吊销全设备会话并拒绝登录，可选会话令牌降级为游客只读；`SetRoles` 始终清理权限缓存，且在降权或撤销管理角色时强踢会话；`RequireBearerOnly` 显式走绕缓存的 `accounts.direct-session@1` 与 `rbac.direct-path@1` 直查主库。
6. **无锁评论抢楼与预聚合非负计数**：评论楼层 `$inc` 移出多文档事务（接受极小概率失败跳号，与删评不重排楼层语义一致）；视频赞踩（`video-vote-counters`）、评论赞踩与关注/粉丝数（`relationship-counters`）改为原子差量更新，通过并发 upsert 重试与 `$max(0, field + delta)` 聚合管道保证非负，并在 `datamaintain` 补齐 `relationships.counters`、`votes.counters`、`comments.uuidfloor`、`comments.votecounters` 对账回填动作。
7. **受控读扩散与游标分页**：保留 `?page=&pageSize=` 向后兼容并施加 `DefaultMaxOffsetWindow = 10000` 上限，新增 `?cursor=&limit=` 游标分页；限制最大关注数（`RELATIONSHIPS_MAX_FOLLOWING`，默认 `2000`）与分组人数（`FEEDGROUPS_MAX_MEMBERS`，默认 `500`），保持纯读扩散并切 `SecondaryPreferred` 从库读取，不提前建设收件箱表。

## Alternatives considered

- **直接引入 Redis 承担 L1 缓存、限流与播放量去重**：否决。单实例与中前期规模下无需增加外部有状态运维面，且违反单机零新依赖先跑满的演进原则；待跨副本回源或跨节点刷量达到量化门槛后再接入外部适配器。
- **把 `patterncheck` 收窄为 Go 标准库 RE2 子集**：否决。会破坏既有 ECMAScript 屏蔽正则契约；使用带 5ms 超时的 `regexp2` 并按账号缓存编译结果可兼顾兼容性与 ReDoS 防护。
- **保留事务内取评论楼层并通过视频级队列串行化**：否决。多副本部署下进程内队列无法跨节点消除文档写锁冲突，且会拉长热点视频评论尾部延迟。
- **提前为动态流建设写扩散收件箱集合**：否决。大 V 粉丝写放大显著且运维复杂；在关注上限 + 复合索引 + 从库游标读可覆盖的规模区间内保持纯读扩散更简洁可控。

## Consequences

- **正向收益**：热点读链路（视频详情、会话、权限、资料卡、屏蔽策略、赞踩汇总）在进程内合并并发回源并大幅降低主库读压；高并发抢楼与赞踩消除事务回滚风暴与全表 `CountDocuments`；屏蔽规则、播放量、限流与封禁全链路闭环且有完整并发验收测试覆盖。
- **权衡与约束**：
  - 单机内存 L1 缓存与播放量去重窗口在多副本部署时按节点独立生效，存在短 TTL 跨节点传播窗口（最高敏接口 `RequireBearerOnly` 已强制绕缓存直读主库规避风险）。
  - 评论插入在楼层预分配后若偶发失败可能产生 1 个空楼层号，业务层与客户端不得假定活跃评论楼层连续无间隔。
  - 存量数据库升级后需按运维手册在 `data-maintenance` 执行新增对账动作完成历史计数回填。
