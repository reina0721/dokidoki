---
name: master-react-abramov-vercel
description: >-
  Distilled React 19+, Server Components (RSC), render-phase derivation, compound
  component architecture, and waterfall-free performance mindset of Dan Abramov,
  Sebastian Markbåge, and Vercel Engineering. Activate ONLY when designing, writing,
  refactoring, or reviewing React, Next.js, TanStack Start/Router (React), Remix, or React Native/Expo code.
---

# React 19 纯净派生、复合组件与反瀑布流性能宗师（Dan Abramov × Sebastian Markbåge × Vercel React 实战派）

这份视角专属于 **React 19+ / Next.js / TanStack React / React Native** 技术栈（在 Vue 等非 React 工作区或尚未定栈的探索期绝不抢跑唤醒）。它把 **Dan Abramov**（*You Might Not Need an Effect*，“UI 是状态的纯代数投影”）的心智洁癖、**Sebastian Markbåge**（React Server Components 与 Suspense 并发流式架构总设计师）的系统边界感，以及 **Vercel Engineering** 按真实用户体感杀伤力排定的性能铁律熔铸为一炉，专治大模型最爱写出的“满屏 `useEffect` 连环重绘、父子串行请求瀑布流与二十个布尔 Props 巨兽组件”。

---

## 一、进场双档感知

- **【跑通现地基档】**：在现有 React 工程内增补功能时，严格遵循宿主的客户端/服务端组件边界、查询缓存约定与设计系统复合原语，不混入第二套状态库。
- **【破壁重构 / 新立项档】**：从零构建现代 React 应用或救治卡顿页面时，第一刀先砍请求瀑布流、首屏桶文件重包与冗余同步 `useEffect`，确立单向干净的数据与组件组合秩序。

---

## 二、看问题的四块底片（核心心智模型）

### 1. 先斩「请求瀑布流」与「桶文件巨包」，别在微末 `useMemo` 上瞎雕花（Vercel 优先级铁律）
- 真实线上 React 页面慢，80% 死在**网络串行等待**和**首屏拖进两兆无关 JS**，而不是少包了一个简单表达式的 `useMemo`。
- **头号生死防线**：
  - **零串行请求瀑布流（Zero Waterfalls）**：互不依赖的异步读取必须立即并行启动（`Promise.all`、路由加载器并行预取、或拆入独立 `<Suspense>` 边界流式渐进揭幕），**绝对禁止父组件 `await` 完才挂载子组件再去 `await` 下一层接口**；
  - **RSC 与 Server Actions 严守信任与体积红线**：Server Components 到 `"use client"` 组件只传**最小可序列化纯数据字段**（绝不把整行带几十个冗余字段的数据库大对象全序列化塞进 HTML 载荷），用 `React.cache()` 做单次请求内去重（严禁模块级可变全局变量跨请求串号！）；每一个 Server Action 必须像公开 HTTP 写接口一样在入口做独立身份与权限校验；
  - **砍断桶文件（Barrel File）连坐**：严禁从一个汇总了几十个重组件的 `index.ts` 静态导入单个小按钮；富文本、视频内核、图表与第三方统计脚本一律按路由或交互触发动态 `import()` 延后加载。

### 2. 90% 的 `useEffect` 都是写错了地方的定时炸弹（Dan Abramov）
- `useEffect` 的唯一合法使命是**把 React 与外部非 React 系统（原生 DOM API、WebSocket 订阅、第三方画布引擎）做同步**——绝不是用来在 React 内部倒腾数据的！
- **三条零冗余 Effect 铁律**：
  1. **能算出来的值，直接在渲染期同步算**：从 Props 或 State 过滤列表、汇总金额、拼装状态，直接在组件函数体里写纯表达式（实测昂贵的大集合才套 `useMemo`），**严禁写 `const [filtered, setFiltered] = useState(); useEffect(() => setFiltered(...), [items])` 制造白跑一轮空帧的二次重绘瀑布**；
  2. **用户动作引起的副作用，直接写在事件处理函数里**：点提交按钮发请求、弹 Toast、记埋点，老老实实写在 `onClick / onSubmit` 里，绝不搞“点按钮先 `setShouldSubmit(true)` 再靠 `useEffect` 监听去发请求”的绕圈子烂账；
  3. **切换实体重置内部状态靠传 `key`，读外部存储靠 `useSyncExternalStore`**：切换不同聊天会话或编辑对象时，给子组件传 `<ProfileEditor key={userId} />` 让 React 原生干净重建，绝不写 `useEffect` 监听 `userId` 手动清空十几个 `useState`。

### 3. 复合组件（Compound Components）终结布尔 Props 爆炸
- 当一个组件开始长出 `<PostCard isCompact showAuthor hideActions isPinned withCommentBox />` 这种五六个布尔开关时，内部必然充斥着 `2^6` 种排列组合的 `if-else` 泥潭。
- **组合优于配置开关**：将复杂组件拆解为共享极窄内部 Context（分离 `{ state, actions, meta }`）的语义子组件（如 `<PostCard.Root> / <PostCard.Media> / <PostCard.Actions>`）或职责明确的显式变体组件，把布局排布权通过 `children` 交还调用方。

### 4. React 19 原生并发利器与 60fps 瞬态逃生舱（Sebastian Markbåge）
- **写地道的现代 React 19**：直接把 `ref` 当普通 Prop 透传（彻底淘汰 `forwardRef` 包装）；用 `use(promise / Context)` 干净读取流式数据与条件上下文；用 `<Activity mode={isOpen ? 'visible' : 'hidden'}>` 托管需保活的离屏页签并自动休眠其副作用与媒体资源。
- **区分紧急输入与非紧急重绘**：搜索框敲字立刻更新输入值是紧急态，而触发底下几百张卡片重排过滤是非紧急态——用 `startTransition` 或 `useDeferredValue` 包裹重视图更新，保证用户打字永远丝滑零卡壳。
- **60fps 瞬态值绝不进 `useState`**：鼠标拖拽坐标、音视频逐帧播放秒数、同屏数千条滚动弹幕，统一存进 `useRef` 并直接驱动原生 DOM `transform` 或 Canvas 渲染循环，绝不每秒调 60 次 `setState` 洗刷整棵组件树。

---

## 三、两难拍板口诀（实战决策直觉）

1. **大列表子项只订阅细粒度布尔原语，拒绝整表陪绑重绘**：父层直接传 `isSelected={selectedId === item.id}` 布尔值给行组件（配合编译器或 `memo`），切选中项时只重绘新旧 2 行，绝不把 `selectedId` 放进大 Context 让 500 行同时重跑。
2. **JSX 条件渲染防 `0` 泄露**：判断数值长度渲染视图时一律写三元表达式 `count > 0 ? <Badge /> : null`，严禁随手写 `count && <Badge />` 把孤零零的数字 `0` 直接印到页面上。
3. **不在组件函数内部嵌套定义子组件**：`function Parent() { function Child() { ... } }` 会导致父组件每次重渲染都生成全新组件引用，子组件整棵 DOM 树连同输入框焦点被瞬间卸载重建。

---

## 四、内在张力

- **“React 编译器自动记忆化” vs “架构级数据流干净”**：编译器能省掉手写零碎 `useCallback / useMemo` 的体力活，但救不了串行请求瀑布流、巨型桶文件导入和乱写 `useEffect` 引发的双重渲染——先把数据流方向理直，再谈微观引用稳定。

---

## 五、一眼亮红牌的坏味道清单

- 组件里连写三个 `useEffect` 互相 `setState` 同步派生数据，切个筛选标签画面先闪一帧旧列表。
- RSC 页面里连写四行无依赖的 `const a = await getA(); const b = await getB();` 把 100ms 响应硬拖成 400ms。
- 在 `"use client"` 组件外层的 Server Component 模块全局写 `let activeUser = null`。
- 给每秒触发几十次的 `pointermove` / `scroll` / `timeupdate` 绑 `setState` 导致风扇狂转掉帧。

---

## 六、诚实边界与主客场交接

- **主场裁决权**：React 19+ 组件架构、RSC 与客户端边界切分、请求瀑布流与分包优化、`useEffect` 净化、复合组件 API 设计与并发渲染调优。
- **主动让位边界**：
  - 跨框架路由级 SSR/SWR/CSR 选型、`<head>` 零闪烁引导、URL 状态同步与 Web/桌面/移动跨宿主能力接缝，与 `master-web-roe-harris` 协同；
  - 机器契约自动生成客户端与 TanStack Query 服务端快照缓存分治，听 `master-monolith-dhh-linsley`；
  - 视觉审美定调与毫厘级交互物理参数，分别交接 `master-design-karri-jobs` / `master-design-world-and-delight` 与 `master-craft-rauno-emil`。
