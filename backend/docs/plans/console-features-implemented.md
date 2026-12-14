# 管理控制台（`console`）· 已实现功能清单

[← 文档中心](../README.md) · [⇄ 管理台待建勾选池](console-features-unimplemented.md) · [后端已实现清单](backend-features-implemented.md) · [前端架构文档](../../../frontend/docs/README.md)

当前仓库 [`frontend/`](../../../frontend/README.md) 已完成管理控制台宿主 [`apps/console`](../../../frontend/apps/console/nuxt.config.ts)、6 个共享基础包、4 个平台层、7 个纵向自治业务域以及 11 项前端静态/构建架构守卫，全量对接后端现有 242 个 `/api/v1/admin/*` 接口与探针/认证前置契约（`GET /api/v1/me/permissions`、`POST /api/v1/auth/elevate`）。

---

## 已实现管理台能力统计

| 序号 | 管理台能力域 | 已实现 `[x]` | 核心模块路径 |
|---:|---|---:|---|
| 零 | 控制台架构与工程底座 | 5 | `frontend/{packages/*,apps/console,layers/platform/*,tests/arch/*}` |
| 一 | 内容审核与安全审单工作台 | 5 | `frontend/layers/domains/{video,moderation,community}` |
| 二 | 用户治理、举报工单、申诉与风纪督导台 | 6 | `frontend/layers/domains/{identity,moderation}` |
| 三 | 社区结构、圈子版务、标签百科与题库管理 | 4 | `frontend/layers/domains/{community,video,identity}` |
| 四 | 站点运营、征稿活动、文化靓号与商业化清结算后台 | 6 | `frontend/layers/domains/{site,community,commerce}` |
| 五 | RBAC 权限、邀请码、安全审计、BI 驾驶舱与系统运维台 | 7 | `frontend/layers/domains/{identity,site,overview,community}` |
| **合计** | **工程底座 + 5 大后台管理域** | **33** | **覆盖 242 / 242 存量后端管理端点** |

---

## 零、控制台架构与工程底座

- [x] **前端 Monorepo 与微内核扩展架构**（[`frontend/packages/kernel`](../../../frontend/packages/kernel/src/host.ts)、[`frontend/packages/contracts`](../../../frontend/packages/contracts/src/extension.ts)、[`frontend/packages/nuxt-kit`](../../../frontend/packages/nuxt-kit/src/index.ts)、[`frontend/apps/console`](../../../frontend/apps/console/nuxt.config.ts)：Nuxt 4.7.1 + Vue 3.5 + Vite 8/Rolldown + Nitro BFF，扩展点 `ExtensionPointEngine`、DAG 拓扑解析与故障隔离、按域自动代码分割与物理删域零残留）
- [x] **OpenAPI 3.1 自动类型生成与零 XSS 双轨安全请求层**（[`frontend/packages/api-sdk`](../../../frontend/packages/api-sdk/src/client.ts)、[`frontend/internal/scripts/sync-openapi.mjs`](../../../frontend/internal/scripts/sync-openapi.mjs)、[`frontend/apps/console/server/utils/backend.ts`](../../../frontend/apps/console/server/utils/backend.ts)：自动同步后端 929 路由 OpenAPI 契约；常规路由走 Cookie 通道，高敏路由通过 Nitro BFF AES-256-GCM 封装托管的 `POST /api/v1/auth/elevate` 15 分钟 Bearer 令牌转发，原始 Bearer 令牌永不落入浏览器 JS）
- [x] **动态 RBAC 菜单、路由与操作按钮权限守卫**（[`frontend/layers/platform/auth`](../../../frontend/layers/platform/auth/app/composables/usePermission.ts) + [`backend/extensions/domains/identity/rbac`](../../extensions/domains/identity/rbac/README.md) `GET /api/v1/me/permissions`：路由全局中间件鉴权、401 原地重认证弹窗、`BroadcastChannel` 多标签页登出同步与高危操作 `DkConfirmDangerDialog` 二次确认/审计原因校验）
- [x] **无边框 MD3 + KIRAKIRA 涟漪设计系统与大数据量表格基建**（[`frontend/packages/ui`](../../../frontend/packages/ui/src/index.ts)、[`directive.ts`](../../../frontend/packages/ui/src/motion-ripple/directive.ts)、[`boot-script.ts`](../../../frontend/packages/ui/src/tokens/boot-script.ts)、[`theme-hydration.ts`](../../../frontend/apps/console/server/plugins/theme-hydration.ts)：按需注册 `@material/web@2.5.0+` 表单/对话框自定义元素，直接接入 KIRAKIRA 同源 `vue-directive-ripple` 将 `DkButton`、`DkIconButton`、`DkFilterChips`、菜单、表格行、导航与卡片统一为单轨多波水波纹；`reka-ui` + `@tanstack/vue-table` + `@tanstack/vue-virtual` 封装 `DkDataTable`、`DkElevatedCard`、`DkInsetCanvas`、`DkCommandPalette`、`DkBatchTaskBar`、`DkSplitReviewPane`、5 语种域自治 i18n、三层偏好存储与 Nitro `render:html` 动态首帧引导注入）
- [x] **静态架构守卫、类型检查与物理删域门禁**（[`frontend/tests/arch`](../../../frontend/tests/arch/boundaries.test.ts)、[`preference-sovereignty.test.ts`](../../../frontend/tests/arch/preference-sovereignty.test.ts)、[`frontend/internal/lint-config`](../../../frontend/internal/lint-config/depcruise.cjs)、[`frontend/internal/scripts/verify-domain-removal.mjs`](../../../frontend/internal/scripts/verify-domain-removal.mjs)、[`frontend/tests/e2e/console.spec.ts`](../../../frontend/tests/e2e/console.spec.ts) 与 GitHub Actions 工作流）

---

## 一、内容审核与安全审单工作台

- [x] **视频稿件先审后发审阅工作台**（[`video/pending.vue`](../../../frontend/layers/domains/video/app/pages/video/pending.vue)：对接 `/api/v1/admin/videos*` 4 路由，支持分栏预览、`disposeMediaElement` 硬件解码器显式回收、自定义 `assignVideoId` 批准上架、模板原因驳回与归档删除，并向总览与用户详情注入跨域槽位）
- [x] **跨体裁内容统一审单台**（[`community/content.vue`](../../../frontend/layers/domains/community/app/pages/community/content.vue)：集中覆盖动态、文章专栏、视觉画作、问答折叠与 Wiki 锁定/回滚/修订提案审批 18 路由）
- [x] **专业审核调度与质检面板**（[`moderation/workbench.vue`](../../../frontend/layers/domains/moderation/app/pages/moderation/workbench.vue)：领单/释放租约锁倒计时、`J`/`K`/`Enter`/`A`/`R` 键盘流审单、批量裁决与审核员质检抽样复核）
- [x] **评论、弹幕与标签巡查清理台**（[`video/patrol.vue`](../../../frontend/layers/domains/video/app/pages/video/patrol.vue) 与 [`video/tags.vue`](../../../frontend/layers/domains/video/app/pages/video/tags.vue)：对接评论删除、弹幕删除、多分 P 弹幕迁移与标签治理 12 路由）
- [x] **全站敏感词库与测试沙盒管理台**（[`moderation/sensitive-words.vue`](../../../frontend/layers/domains/moderation/app/pages/moderation/sensitive-words.vue)：分级词条 CRUD、批量导入与实时命中干跑沙盒）

---

## 二、用户治理、举报工单、申诉与风纪督导台

- [x] **用户目录检索与待审资料审批工作台**（[`identity/users.vue`](../../../frontend/layers/domains/identity/app/pages/identity/users.vue) 与 [`UserDetailDrawer.vue`](../../../frontend/layers/domains/identity/app/components/UserDetailDrawer.vue)：URL 同步分页虚拟列表、封控列表切换、资料审批/代改/违规清空，并托管 `identity.user-detail.tabs@1` 跨域详情插槽）
- [x] **账号阶梯封控、纪念化与精细化能力限制操作台**（[`UserDetailDrawer.vue`](../../../frontend/layers/domains/identity/app/components/UserDetailDrawer.vue) + [`ModerationUserTab.vue`](../../../frontend/layers/domains/moderation/app/components/ModerationUserTab.vue)：禁言/封禁与解封、纪念化、单项能力限制与信用分调整）
- [x] **全场景用户举报聚合工单与反欺诈风控台**（[`moderation/workbench.vue`](../../../frontend/layers/domains/moderation/app/pages/moderation/workbench.vue) + [`moderation/risk-control.vue`](../../../frontend/layers/domains/moderation/app/pages/moderation/risk-control.vue)：固化快照安全预览、风控事件驳回/回滚与隔离主体解除）
- [x] **用户处罚申诉复核台与版权侵权（DMCA）/无损换源审理界面**（[`moderation/appeals-jury.vue`](../../../frontend/layers/domains/moderation/app/pages/moderation/appeals-jury.vue) + [`moderation/copyright.vue`](../../../frontend/layers/domains/moderation/app/pages/moderation/copyright.vue)）
- [x] **官方认证黄蓝 V 资质审核与头衔授予管理台**（[`identity/badges.vue`](../../../frontend/layers/domains/identity/app/pages/identity/badges.vue)：申请审批/驳回与按 UID 直接授予/撤销）
- [x] **众包「风纪委员会」案件派单督导台**（[`moderation/appeals-jury.vue`](../../../frontend/layers/domains/moderation/app/pages/moderation/appeals-jury.vue) 对接 `POST /api/v1/admin/jury/cases`）

---

## 三、社区结构、圈子版务、标签百科与题库管理

- [x] **全站频道分区目录配置页与待审关注分组审批台**（[`community/structure.vue`](../../../frontend/layers/domains/community/app/pages/community/structure.vue)：分区 CRUD、发现条目写入与待审关注分组批准/删除）
- [x] **兴趣圈子创建申请审批工作台**（[`community/structure.vue`](../../../frontend/layers/domains/community/app/pages/community/structure.vue) 圈子标签页与 `circle` 实体直达深链）
- [x] **多语言标签百科归并管理与热点 `#话题#` 主持人编排台**（[`video/tags.vue`](../../../frontend/layers/domains/video/app/pages/video/tags.vue) + [`community/structure.vue`](../../../frontend/layers/domains/community/app/pages/community/structure.vue)：同义合并/解绑、父子层级、编辑锁定、精选推荐与话题主持人维护）
- [x] **社区入站转正答题与成长进阶题库/任务编辑器**（[`identity/admission.vue`](../../../frontend/layers/domains/identity/app/pages/identity/admission.vue) + [`community/culture.vue`](../../../frontend/layers/domains/community/app/pages/community/culture.vue)：注册准入策略切换、入站题库编辑、进阶测验题库与成长任务 CRUD、经验/硬币授予与年度报告触发）

---

## 四、站点运营、征稿活动、文化靓号与商业化清结算后台

- [x] **首页运营位、站点文档、「每周必看」期刊与系统公告编排台**（[`site/operations.vue`](../../../frontend/layers/domains/site/app/pages/site/operations.vue) + [`community/structure.vue`](../../../frontend/layers/domains/community/app/pages/community/structure.vue) + [`community/search-ops.vue`](../../../frontend/layers/domains/community/app/pages/community/search-ops.vue)）
- [x] **官方主题征稿活动、入围同步、评审打分与发奖结算后台**（[`site/operations.vue`](../../../frontend/layers/domains/site/app/pages/site/operations.vue) 征稿标签页 + 客服工单与状态页事件维护）
- [x] **靓号金库、成就空投与节庆氛围主题控制台**（[`community/culture.vue`](../../../frontend/layers/domains/community/app/pages/community/culture.vue) + [`community/open-federation.vue`](../../../frontend/layers/domains/community/app/pages/community/open-federation.vue)：靓号跳号规则/金库/认领券、成就与口令空投、节庆皮肤与开放平台机器人/联邦域策略）
- [x] **大会员 VIP 权益包与数字装扮商城管理台**（[`commerce/storefront.vue`](../../../frontend/layers/domains/commerce/app/pages/commerce/storefront.vue) + [`identity/decorations.vue`](../../../frontend/layers/domains/identity/app/pages/identity/decorations.vue)）
- [x] **品牌商单仲裁与自助推广广告审核台**（[`commerce/promotions.vue`](../../../frontend/layers/domains/commerce/app/pages/commerce/promotions.vue)）
- [x] **退款争议处理、高危钱包人工调账与创作者激励结算台**（[`commerce/settlement.vue`](../../../frontend/layers/domains/commerce/app/pages/commerce/settlement.vue)：全部 6 个 `RequireBearerOnly` 结算路由统一经由 High-Sec 隔离代理与二次关键字确认执行）

---

## 五、RBAC 权限、邀请码、安全审计、BI 驾驶舱与系统运维台

- [x] **动态 RBAC 权限码、角色矩阵与用户角色指派管理界面**（[`identity/rbac.vue`](../../../frontend/layers/domains/identity/app/pages/identity/rbac.vue)：角色权限勾选矩阵与自降权 `DEMOTE` 保护确认）
- [x] **邀请码溯源反查与违规吊销界面**（[`identity/invitations.vue`](../../../frontend/layers/domains/identity/app/pages/identity/invitations.vue)）
- [x] **不可篡改安全审计日志 High-Sec 检索与 SHA-256 校验导出界面**（[`site/audit-logs.vue`](../../../frontend/layers/domains/site/app/pages/site/audit-logs.vue)：浏览器端 Web Crypto 校验 `X-Export-SHA256` 摘要）
- [x] **全站服务探针总览与 BI 数据驾驶舱**（[`overview/app/pages/index.vue`](../../../frontend/layers/domains/overview/app/pages/index.vue) + [`overview/analytics.vue`](../../../frontend/layers/domains/overview/app/pages/overview/analytics.vue)：浮雕 KPI 卡片、`/healthz` `/readyz` 探针卡与 7 个 `/api/v1/admin/bi/*` 洞察与汇总重算接口）
- [x] **动态运行时配置（51 命名空间）与特性开关（Feature Flags）控制台**（[`site/runtime-config.vue`](../../../frontend/layers/domains/site/app/pages/site/runtime-config.vue) + [`site/feature-flags.vue`](../../../frontend/layers/domains/site/app/pages/site/feature-flags.vue)：`lockedLocal` 只读标记、版本回滚、全局重载与秒级 Kill-Switch）
- [x] **万能更新源多目标编排、白名单脚本钩子与 8 阶段实时 SSE 自更新控制中心及受控密钥只读检视面板**（[`site/system-update.vue`](../../../frontend/layers/domains/site/app/pages/site/system-update.vue) + [`site/secrets.vue`](../../../frontend/layers/domains/site/app/pages/site/secrets.vue)：支持 6 类角色中立更新驱动与脚本钩子动态配置、`handover_restarting` 自动续连 SSE 进度面板、High-Sec 隔离通道、纯内存只读掩码显示与 `APPLY` 二次确认）
- [x] **动态多存储拓扑、连通性探测、按域热切换与跨引擎在线迁移控制台**（[`site/storage-topology.vue`](../../../frontend/layers/domains/site/app/pages/site/storage-topology.vue) + [`community/search-ops.vue`](../../../frontend/layers/domains/community/app/pages/community/search-ops.vue)：8 逻辑角色拓扑编排、探测、热绑定、跨引擎迁移进度跟踪，以及搜索同义词/热词/文档索引与翻译缓存运维）

---

[← 文档中心](../README.md) · [⇄ 管理台待建勾选池](console-features-unimplemented.md) · [后端已实现清单](backend-features-implemented.md) · [前端架构文档](../../../frontend/docs/README.md)
