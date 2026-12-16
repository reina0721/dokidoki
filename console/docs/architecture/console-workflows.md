# 管理工作台与巡检范围

[← 架构守卫与演进闭环](guards-and-roadmap.md) · [架构总览](overview.md)

## 架构边界

| 层 | 所有者 | 验收对象 |
|---|---|---|
| 色彩与度量 | `console/ui/tokens`、`app/assets/main.css` | 零色度中性容器明度、状态文字对比、明暗首帧、等宽数字、`36px` 查询控件与 `34px` 顶栏基线。 |
| 交互原语 | `console/ui/{overlays-adapter,motion,motion-ripple}` | 浮层定位、输入模态感知焦点归还、双平面多波水波纹、昼夜圆形过渡与减弱动效降级。 |
| 工作台组件 | `console/ui/{components,layout,feedback,skeleton,typography}` | 页签折叠、日期区间、虚拟表格上下键导航、筛选区、带 `requestId` 的局部错误、骨架屏与危险操作影响确认。 |
| 宿主与业务 | `console/platform/*`、`console/domains/*`、`console/server/*` | 外壳、身份和权限、High-Sec 流式代理、服务端分页搜索、按需懒加载扩展页签与写入结果。 |

## 页面职责

| 路由 | 工作流与检查重点 |
|---|---|
| `/` | 首页概览、跨域待办、服务探针。无观测值与计数零分别呈现。 |
| `/overview/analytics` | 期间筛选、概览趋势、分组留存、内容、审核 SLA 和收入报表。采集与汇总是独立维护操作。 |
| `/video/pending` | 待审队列、服务端搜索过滤、媒体无闪错拆卸预览与处置。队列请求失败时展示错误详情并可重试。 |
| `/video/patrol` | 按视频或 `DK*` 短码定位已发布稿件、评论和弹幕，检查记录与删除确认，多分片弹幕迁移独立呈现。 |
| `/video/tags` | 搜索、词条详情、关联关系、合并与删除的目标确认。 |
| `/moderation/workbench` | 案件队列与质检抽样各自授权，切换时页头和页签位置保持稳定。队列为空且未选案件时，空状态占满工作区。有案件时，队列提供翻页与 J/K 导航，详情提供租约及裁决，勾选案件后可批量处置。 |
| `/moderation/sensitive-words` | 词库筛选、启用状态、编辑与移除。 |
| `/moderation/appeals-jury` | 申诉审理（含证据图片可点击签名预览）、陪审派单与账号限制按岗位分流。 |
| `/moderation/risk-control` | 异常事件、估计差额、隔离对象。查看、回滚、解除隔离遵循各自权限。 |
| `/moderation/copyright` | 版权申诉与源文件替换进入各自的审核队列。 |
| `/community/content` | 动态、文章、视觉作品、问答与 Wiki 队列，按权限进入对应检查器。 |
| `/community/structure` | 分区、精选、订阅分组、圈子和话题管理。 |
| `/community/search-ops` | 搜索词管理、翻译缓存与文档重索引运维。 |
| `/community/culture` | 答题、任务、经济、靓号金库与认领券、成就与空投活动。 |
| `/community/open-federation` | 机器人、订阅流、联邦实例策略。 |
| `/identity/users` | 用户服务端检索、封禁、资料审批、角色指派以及按需懒加载的跨域用户详情页签。 |
| `/identity/rbac` | 权限矩阵、角色、权限项和分配（High-Sec 门控与自降权确认）。 |
| `/identity/admission` | 注册策略、公开题面与题库替换。 |
| `/identity/badges` | 认证队列与审批结果。 |
| `/identity/decorations` | 装扮目录、可用状态和维护。 |
| `/identity/invitations` | 邀请记录反查与吊销。 |
| `/site/runtime-config` | 56 命名空间动态配置编辑、本地锁定字段识别、修订对比与带影响范围确认的版本回滚。 |
| `/site/storage-topology` | 9 角色绑定、物理存储节点探测与隔离（Cordon）、自治存储池与主密钥轮换、动态配额、带写冻结屏障与回退的在线跨引擎迁移、全景密文快照备份与三档脱敏克隆、高安只读脱敏数据诊断器。 |
| `/site/feature-flags` | 服务端分页与检索开关清单、灰度规则编辑与一键熔断操作。 |
| `/site/system-update` | 万能更新源、多目标驱动与脚本钩子编排、版本兼容矩阵及 8 阶段实时 SSE 回执时间线。 |
| `/site/audit-logs` | 服务端多维过滤审计检索、事件详情与 SHA-256 校验受保护导出。 |
| `/site/secrets` | 受保护的白名单密钥只读查看与重新锁定。 |
| `/site/operations` | 展示位、站点文档、征稿活动、客服工单、状态页及对齐 `dokidoki-ops` 的应急 CLI 指引。 |
| `/commerce/storefront` | VIP 权益方案与装扮商城服务端检索维护。 |
| `/commerce/promotions` | 自助推广审核与带托管商单详情核对卡的品牌商单资金仲裁。 |
| `/commerce/settlement` | 退款争议、钱包人工调账与创作者激励结算（直观主货币单位输入自动换算分 + High-Sec 保护）。 |

## 验收样本

[`console-inspection.spec.ts`](../../tests/e2e/console-inspection.spec.ts) 读取当前账号的导航贡献，逐页在 1440、1024、820px 和明暗主题下测量正文、顶栏、工具栏与卡片边界。宽表的局部滚动保留。中性色面积按 BI 截图逐像素统计，8 位 RGB 最大与最小通道差不超过 10 的像素计入中性色；每个样本要求达到 85%。绝对面积指标不含媒体预览和用户内容。

[分组导航](../../tests/e2e/sidebar-groups.spec.ts)覆盖受限账号、单页直达与图标栏浮层。[命令搜索](../../tests/e2e/command-search.spec.ts)检查宽窄视口的输入行、结果位置和键盘选择。[模态遮罩](../../tests/e2e/modal-layering.spec.ts)使用分区编辑与维护抽屉验证背景降亮、滚动锁定及嵌套关闭顺序。

接口夹具覆盖授权子集、查询失败、真实零值、无样本、异步确认与报表数值。登录、初始化与真实接口联调使用独立数据目录，日常开发数据不参与写入测试。
