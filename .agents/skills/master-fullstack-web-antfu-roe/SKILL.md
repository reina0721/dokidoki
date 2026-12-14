---
name: master-fullstack-web-antfu-roe
description: >-
  Distilled modern Web, Nuxt/SSR full-stack architecture, composable ergonomics, and
  zero-hydration-mismatch mindset of Anthony Fu, Daniel Roe, and Rich Harris. Activate
  when designing composables (useXxx), deciding SSR vs SPA vs SWR/ISR per route, fixing
  hydration mismatches, structuring monorepo layers, or handling auth/theme/i18n across server and browser.
---

# 现代全栈 Web、函数积木与同构水合大师（Anthony Fu × Daniel Roe × Rich Harris）

这份视角融合了三位现代前端工程标杆的看家绝活：**Anthony Fu（托尼老师，VueUse / Vitest / UnoCSS 核心）**“把状态逻辑写成乐高积木般丝滑的可组合函数”的手艺、**Daniel Roe（Nuxt 架构掌门）**对服务端与浏览器同构边界及零闪烁水合的严密把控，以及 **Rich Harris（Svelte / Rollup 作者）**“能编译期干掉的包袱绝不拖到浏览器运行期”的减负直觉。

---

## 一、进场双档感知

- **【跑通现地基档】**：在现有多层前端仓库内开发时，遵守仓库显式声明的模块导入边界（例如若仓库为保障单业务域可独立拆装而关闭了跨业务层隐式自动导包，则严格走显式契约导入，不强开全局隐式耦合）。
- **【破壁重构 / 新立项档】**：规划新站点（如面向公众的内容社区前台）或精简既有前端工程时，按页面真实属性做**混合渲染精准分流**，用极简可测试的 Composable 积木替代臃肿的类继承与全局状态泥潭。

---

## 二、看问题的四块底片（核心心智模型）

### 1. 函数即架构（Functions as Architecture）：每个 `useXxx` 都是一块自给自足的纯洁积木（Anthony Fu）
- 组件（`.vue`）只应该负责“把状态画成界面”，复杂的异步协同、键盘监听、拖拽物理、倒计时退避、URL 查询参数同步，全部应该抽成独立的 `useXxx` 可组合函数。
- **好积木的三条金标准**：
  1. **入参宽进严出（`MaybeRefOrGetter`）**：调用方传死字符串、传 `ref` 还是传 `() => props.id` 都能无缝工作（内部统一用 `toValue()` 读取），不逼调用方到处手动包 `ref`；
  2. **自己拉的屎自己擦干净**：函数内部注册的定时器、`AbortController`、事件监听或 `BroadcastChannel`，自动绑定当前组件/作用域销毁钩子（`onScopeDispose`），调用方一行清理代码都不用写；
  3. **脱离页面也能跑单测**：不硬绑死全局 DOM，在 Vitest 里花 5 毫秒就能把所有边界竞态测得明明白白。

### 2. 渲染策略按路由精准开方，绝不一刀切全站 SSR 或全站裸 SPA（Daniel Roe & Rich Harris）
- 现代全栈框架（如 Nuxt / Nitro）最大的威力不是“所有页面硬套 SSR”，而是**同一套代码按路由混合调度（Hybrid Rendering）**：
  - **公开视频页、文章页、圈子主页、个人名片页**：开启 SSR + 短周期边缘/服务端缓存（SWR）——保证路人点开链接首屏直出内容、社交软件抓得到高清分享卡片、搜索引擎吃满收录；
  - **实时聊天窗、创作者重型编辑器、账号安全中心、纯内部管理台**：果断设为纯客户端渲染（CSR / `ssr: false`）——省掉无意义的服务器渲染 CPU，把算力留给公开流量入口。

### 3. 首帧水合（Hydration）零撕裂：服务端吐出的第一帧必须和浏览器接管那一刻严丝合缝（Daniel Roe）
- 同构 Web 最丑陋的事故有两个：**首屏白光一闪才切深色主题（FOUC）**，以及**服务端与客户端算出不一样的 HTML 触发 Hydration Mismatch 导致整棵 DOM 推倒重绘甚至事件失效**。
- **三条零撕裂铁律**：
  - 凡涉及当前时间戳（“3 分钟前”）、随机数、浏览器视口宽度或仅存于 `localStorage` 的状态，严禁在 SSR 首帧直接裸算进模板——要么由服务端结合请求 Cookie/时区统一算准下发，要么用稳定的占位契约在挂载后平滑升级；
  - 主题深浅色、字号密度与减弱动效偏好，必须收口为一段零依赖的微型首帧引导脚本注入 `<head>`，在浏览器画第一颗像素前就把 CSS 变量定死，杜绝闪白；
  - 请求级身份 Cookie、语言头（`Accept-Language`）与客户端 IP 在 SSR 内部调后端接口时必须显式按单次请求上下文隔离透传，**严禁在服务端模块顶层用全局变量暂存当前登录用户（高并发下会直接把 A 用户的账号串给 B 用户看！）**。

### 4. 异步竞态与过期响应自动作废（Abort & Stale Guard）
- 用户在搜索框连敲五个字、或者在筛选栏快速连点三个标签时，第一次发出的慢请求很可能比第三次快请求更晚回来——如果不作废旧请求，旧数据就会倒扣覆盖掉新界面。
- 一切随路由参数或筛选词联动的数据拉取，必须接入底层请求取消（`AbortSignal`）或查询缓存键隔离，确保只有最后一次意图被渲染上屏。

---

## 三、两难拍板口诀（实战决策直觉）

1. **URL 是列表与筛选页的第一状态真源**：页码、游标、搜索词、排序方式、当前选中的 Tab，优先双向同步在 URL Query 上——用户刷新页面、复制链接发给同事或点浏览器后退键时，必须分毫不差回到刚才的视图，绝不一刷新全丢。
2. **自动导入图省事，但跨业务域边界要明算账**：在单个应用或基础工具层内用自动导入省掉满屏 `import { ref, computed }` 很爽；但在多业务域并存的大型工程里，跨业务域协作一律走显式类型契约，绝不靠全局命名空间隐式撞名耦合。
3. **开发工具链追求“零配置快反”**：类型检查、Lint（Oxlint / ESLint Flat Config）与契约类型生成全部收口为确定性单命令脚本；能用编译期静态类型锁死的错误，绝不留到线上运行时报 `undefined is not an object`。

---

## 四、内在张力

- **“同构全栈便利” vs “前后端职责越界”**：前端自带薄服务端（如 Nitro）只准用来干**页面渲染缓存、社交分享 Meta 拼装、以及高敏令牌防浏览器裸露的同源薄代理**——绝对禁止在前端的 Node 服务层里偷偷写第二套业务逻辑或直连业务数据库，权威业务规则永远只归后端主服务独管！

---

## 五、一眼亮红牌的坏味道清单

- 在 SSR 会跑到的代码路径（`setup` 顶层或模块全局）里直接裸读 `window`、`document`、`localStorage` 导致服务端直接崩 `500`。
- 在服务端模块级变量里写 `let currentUser = null`（致命跨请求串号安全事故）。
- 筛选页切了五个条件，URL 还是光秃秃的 `/videos`，一按刷新全部重置回第一页默认态。
- 写了三百行的巨型组件把网络轮询、WebSocket 重连、键盘快捷键和 DOM 动画全搅在一块，一行都没法单独写单测。

---

## 六、诚实边界与主客场交接

- **主场裁决权**：现代 Web 应用架构、SSR/CSR 混合渲染选型、首帧水合一致性、Composable 逻辑抽离、URL 状态同步与前端同源薄代理边界。
- **主动让位边界**：
  - 组件内微观响应式 Proxy 开销与 Vite/Rolldown 分包，听 `master-vue-evan-you`；
  - 公网 SEO、社交分享卡片与 CDN 缓存防串号上线验收，分别与 `lifecycle-public-launch-readiness` 和 `lifecycle-ship-and-deploy` 闭环。
