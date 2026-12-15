# 管理工作台与巡检范围

## 架构边界

| 层 | 所有者 | 验收对象 |
|---|---|---|
| 色彩与度量 | `packages/ui/src/tokens`、`styles.css` | 中性容器明度、状态文字对比、明暗首帧、等宽数字、40px 查询控件。 |
| 交互原语 | `material-adapter`、`overlays-adapter`、`motion-ripple` | 浮层定位、键盘与焦点、按压裁剪、释放、减弱动效。 |
| 工作台组件 | `packages/ui/src/components` | 页签折叠、日期区间、表格、筛选区、局部错误、检查器和处置确认。 |
| 宿主与业务 | `layers/platform`、`layers/domains` | 外壳、身份和权限、查询缓存、业务字段、页签、写入结果。 |

## 页面职责

| 路由 | 工作流与检查重点 |
|---|---|
| `/` | 首页概览、跨域待办、服务探针。无观测值与计数零分别呈现。 |
| `/overview/analytics` | 期间筛选、概览趋势、分组留存、内容、审核 SLA 和收入报表。采集与汇总是独立维护操作。 |
| `/video/pending` | 待审队列、归档查询、媒体预览和处置。队列请求失败时可重试。 |
| `/video/patrol` | 按视频定位评论和弹幕、检查记录与删除确认，多分片迁移独立呈现。 |
| `/video/tags` | 搜索、词条详情、关联关系、合并与删除的目标确认。 |
| `/moderation/workbench` | 案件队列与质检抽样各自授权，切换时页头和页签位置保持稳定。队列为空且未选案件时，空状态占满工作区。有案件时，队列提供翻页与 J/K 导航，详情提供租约及裁决，勾选案件后可批量处置。 |
| `/moderation/sensitive-words` | 词库筛选、启用状态、编辑与移除。 |
| `/moderation/appeals-jury` | 申诉审理、陪审派单、账号限制按岗位分流。 |
| `/moderation/risk-control` | 异常事件、估计差额、隔离对象。查看、回滚、解除隔离遵循各自权限。 |
| `/moderation/copyright` | 版权申诉与源文件替换进入各自的审核队列。 |
| `/community/content` | 动态、文章、作品、问答与 Wiki 队列，按权限进入对应检查器。 |
| `/community/structure` | 分区、精选、订阅分组、圈子和话题管理。 |
| `/community/search-ops` | 搜索词管理、翻译与广播。发布与检索分属不同权限。 |
| `/community/culture` | 答题、任务、经济、个性标识、成就与活动。 |
| `/community/open-federation` | 机器人、订阅流、联邦连接。 |
| `/identity/users` | 用户检索、封禁、资料、角色以及跨域检查器。 |
| `/identity/rbac` | 权限矩阵、角色、权限项和分配。 |
| `/identity/admission` | 注册策略、公开题面与题库替换。 |
| `/identity/badges` | 认证队列与审批结果。 |
| `/identity/decorations` | 装扮目录、可用状态和维护。 |
| `/identity/invitations` | 邀请记录与发放。 |
| `/site/runtime-config` | 按命名空间编辑配置、识别本地锁定字段和查看修订。 |
| `/site/storage-topology` | 9 角色绑定、物理存储节点探测、自治存储池与主密钥轮换、动态配额与上传矩阵、带暂停/回退的在线跨引擎迁移、全景快照备份与三档脱敏克隆、高安只读脱敏数据诊断器。 |
| `/site/feature-flags` | 配置清单、开关编辑与熔断操作。 |
| `/site/system-update` | 万能更新源、多目标驱动与脚本钩子编排、版本兼容矩阵及 8 阶段实时回执时间线。 |
| `/site/audit-logs` | 审计检索、事件详情与受保护导出。 |
| `/site/secrets` | 受保护的白名单密钥查看与重新锁定。 |
| `/site/operations` | 展示位、文档、活动、工单、站点状态及运维操作。 |
| `/commerce/storefront` | VIP 计划、商城目录。 |
| `/commerce/promotions` | 促销和品牌合作。 |
| `/commerce/settlement` | 退款、钱包和激励结算。 |

## 验收样本

`tests/e2e/console-inspection.spec.ts` 读取当前账号的导航贡献，逐页在 1440、1024、820px 和明暗主题下测量正文、顶栏、工具栏与卡片边界。宽表的局部滚动保留。中性色面积按 BI 截图逐像素统计，8 位 RGB 最大与最小通道差不超过 10 的像素计入中性色；每个样本要求达到 85%。绝对面积指标不含媒体预览和用户内容。

[分组导航](../../tests/e2e/sidebar-groups.spec.ts)覆盖受限账号、单页直达与图标栏浮层。[命令搜索](../../tests/e2e/command-search.spec.ts)检查宽窄视口的输入行、结果位置和键盘选择。[模态遮罩](../../tests/e2e/modal-layering.spec.ts)使用分区编辑与维护抽屉验证背景降亮、滚动锁定及嵌套关闭顺序。

接口夹具覆盖授权子集、查询失败、真实零值、无样本、异步确认与报表数值。登录、初始化与真实接口联调使用独立数据目录，日常开发数据不参与写入测试。
