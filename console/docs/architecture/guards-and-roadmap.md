# 架构守卫与演进闭环

[← 上一篇：设计系统、空间布局与涟漪交互](design-system-and-motion.md) · [架构总览](overview.md)

管理控制台的模块边界通过静态分析、自动化架构单测、构建后分包断言与真实无头浏览器端到端套件闭环守护。所有守卫均遵循**先在违规样本上观察到预期报错（负向对照），再恢复变绿**的验证规范。

---

## 自动化架构守卫体系

全部 11 类静态与构建期守卫归口于 `console/internal/lint-config/`、`console/tests/arch/` 与 `console/package.json` 统一命令（`pnpm run arch:check` 与 `pnpm run verify`）：

| 守卫类别 | 执行载体与路径 | 强制拦截的违规行为 | 负向对照验证方式 |
|---|---|---|---|
| **单包结构与单向分层图** | `dependency-cruiser`（`internal/lint-config/depcruise.cjs`）+ [`boundaries.test.ts`](../../tests/arch/boundaries.test.ts) | 残留多包工作区套娃（`pnpm-workspace.yaml`、`turbo.json`、嵌套 `package.json`）；任何 `domains/<A>` 导入 `domains/<B>`；`platform/*` 反向导入 `domains/*`；`sdk/` 导入 `ui/`、`vue` 或 `nuxt`；`ui/` 导入 `sdk/`、`platform/` 或 `domains/`；任意循环依赖。 | 在测试样本中从 `identity` 导入 `overview` 或在 `sdk` 导入 `vue`，确认门禁红灯报错。 |
| **Nuxt 自动导入隔离** | [`auto-import-isolation.test.ts`](../../tests/arch/auto-import-isolation.test.ts) | `console/nuxt.config.ts` 未显式声明 `components: []` 与 `imports: { scan: false }`。 | 将 `imports.scan` 设为 `true`，确认负向对照拦截。 |
| **设计系统十层导出真源** | [`design-system-layers.test.ts`](../../tests/arch/design-system-layers.test.ts) | `console/ui/index.ts` 保留零消费空壳导出或遗漏核心语义原语层级。 | 向 `ui/index.ts` 添加未绑定实现的死导出，确认测试红灯指出具体符号。 |
| **UI 封装、单核原语与单轨涟漪** | ESLint 自定义规则 + [`ui-encapsulation.test.ts`](../../tests/arch/ui-encapsulation.test.ts) | 应用和业务层直接声明野生原生表单控件、硬编码十六进制色值；卡片或列表行绑定点击事件却缺少 `href` 或 `interactive`；表格绑定 `row-click` 却缺少 `row-action-label`；出现 `<md-*>` 标签或导入 `@material/web`；在 `ui/` 之外直接导入 `reka-ui`、`vue-directive-ripple`、`@tanstack/vue-table`、`@tanstack/vue-virtual`。 | 在 `.vue` 中插入原生 `<input>`、硬编码色值或直引 `reka-ui`，确认 Lint 与架构测试同步拦截。 |
| **服务端状态边界** | ESLint 规则 + [`state-boundary.test.ts`](../../tests/arch/state-boundary.test.ts) | 在 `stores/` 目录内直接导入 `~/sdk`、`ofetch` 或调用 `useApiClient()` 缓存服务端实体列表。 | 在 Store 文件内引入 `~/sdk`，确认拦截生效。 |
| **五语种完备与命名空间** | [`i18n-parity.test.ts`](../../tests/arch/i18n-parity.test.ts) | `platform/*` 或 `domains/*` 缺失 `en`、`zh-Hans`、`zh-Hant`、`ja`、`ko` 任一词包；键集或 `{param}` 占位符与 `en.json` 不一致；键名越权使用他域前缀。 | 删去 `ja.json` 中一个键或改坏 `{count}` 占位符，确认测试指出文件路径与差异键。 |
| **静态域注册表与词条闭包** | [`manifest-closure.test.ts`](../../tests/arch/manifest-closure.test.ts) | 7 大业务域缺少 `extension.manifest.ts`、`bootDomainRegistry` 诊断快照未就绪、导航或命令标题词条键未命中本域词包。 | 指向缺失词条键，确认测试红灯指出业务域与缺失键。 |
| **按域懒加载分包隔离** | [`chunk-isolation.test.ts`](../../tests/arch/chunk-isolation.test.ts)（构建后在 `verify` 末尾强制执行） | `.output/public/_nuxt` 未按业务域切分独立 `domain-*.js` 页面块，或首屏入口块静态耦合全部业务域页面包。 | 在 `pnpm run build` 后自动运行 `pnpm run test:arch` 校验构建产物分包图谱。 |
| **UI 适配层替换与无边框表面** | [`ui-swap-surface.test.ts`](../../tests/arch/ui-swap-surface.test.ts) | `ui/index.ts` 向外泄露底层第三方适配器符号，或核心卡片默认样式引入装饰性 `1px solid` 边框。 | 从 `ui/index.ts` 重导出 `reka-ui` 或为卡片添加实线边框，确认负向对照报错。 |
| **偏好主权与首帧脚本动态注入** | [`preference-sovereignty.test.ts`](../../tests/arch/preference-sovereignty.test.ts) | 偏好存储键在 `ui/tokens/boot-script.ts` 之外散落定义；组件绕过 `updateVisualSettings()` 直接调用 `setLocale`；`nuxt.config.ts` 静态烘焙首帧脚本而绕过 `server/plugins/theme-hydration.ts`。 | 在 `nuxt.config.ts` 静态导入 `palette.ts` 或在 `.vue` 直调 `setLocale`，确认守卫红灯拦截。 |
| **OpenAPI 编译期契约派生** | [`openapi-contract-derivation.test.ts`](../../tests/arch/openapi-contract-derivation.test.ts) + `sync:openapi:check` | 7 大业务域或 `platform/auth` 未从 `~/sdk` OpenAPI `components['schemas']` 派生后端 DTO 而手抄脱节的影子类型；OpenAPI 生成类型与后端 `.cache/final-openapi.yaml` 漂移。 | 在业务域手写与 `openapi.d.ts` 同名的影子 `export type Foo = { ... }`，确认负向对照立即拦截。 |

---

## 跨仓命令与构建交付联动守卫

除 `console/` 内部守卫外，控制台还纳入全仓跨端门禁：

1. **后端 CLI 命令存活联动（`backend/tests/arch/tooling_governance_test.go`）**：
   - `TestToolingAndCommandLiveness` 同时扫描 `console/**/*.md` 与 `console/**/*.{vue,ts}` 中的 `make`、`./tools/go` 及 `go run|build ./cmd/*` 指令（如应急运维手册标签页 `SiteOpsCliRunbookTab.vue`），任何已退役或拼写错误的后端命令均无法混入管理台界面。
2. **全链路自动化 CI（[`.github/workflows/console.yml`](../../../.github/workflows/console.yml)）**：
   - 当 `console/**`、`dev-scaffold/**` 或后端 `openapi.yaml` / `serverfull/profile.json` 变更时自动触发：先由 Go 导出最新 `final-openapi.yaml`，再在 `console/` 依次跑通 `pnpm run verify`（含构建后 `chunk-isolation` 校验）、Playwright 真实 Chromium `pnpm run test:e2e`、`dev-scaffold` Compose 拓扑校验与 `docker build ./console` 镜像实编。

---

## 已交付底座与增量演进规则

管理控制台底座与覆盖全部存量后端 `/api/v1/admin/*` 管理接口的 7 个业务域均已落地（逐项清单见 [管理台已实现清单](../../../backend/docs/plans/console-features-implemented.md)，剩余依赖新后端接口的远期项见 [管理台待建清单](../../../backend/docs/plans/console-features-unimplemented.md)）：

```mermaid
flowchart LR
    S1["1. 后端新增或变更<br/>/api/v1/admin/* 契约"] --> S2["2. extcatalog openapi 导出<br/>& pnpm run sync:openapi"]
    S2 --> S3["3. 对应 console/domains/*<br/>编译期派生类型并实现视图 + 5 语种词包"]
    S3 --> S4["4. pnpm run verify + test:e2e<br/>& 勾选清单归档"]
```

增量接入新管理能力时遵循以下闭环：
1. 先在 `backend/` 完成对应业务叶 `openapi.yaml` 并导出 `backend/.cache/final-openapi.yaml`；
2. 在 `console/` 执行 `pnpm run sync:openapi` 刷新 `sdk/generated/openapi.d.ts`；
3. 在归属业务域内从 `components['schemas']` 派生类型、使用 `~/ui` 语义控件构建工作台并补齐 5 语种词条；
4. 实跑 `pnpm run verify`、`pnpm run test:e2e` 与后端 `make doccheck` 全部通过后归档清单。

## 工作台验收

[管理工作台与巡检范围](console-workflows.md) 记录各域页面职责、明暗分屏布局、权限分流与端到端数据状态测试样本。
