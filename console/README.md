# DokiDoki 参考控制台

根目录 `console/` 提供 React 参考面板，使用 DokiDoki 后端登录、查询用户。相邻的 [frontend](../frontend/README.md) 使用 Nuxt 和 Vue，两套应用可以并排运行。

## 快速开始

使用 Node.js 22.19+ 和 pnpm 12.26.0。用户目录需要已初始化的[后端服务](../README.md#快速开始)和具有 `admin.users.read` 权限的账号。

```sh
cd console
pnpm install --frozen-lockfile
pnpm dev
```

- [用户目录](http://127.0.0.1:3101/users)支持 UID 精确查询、待审筛选、排序和分页。会话过期后会返回登录页。
- [设计示例](http://127.0.0.1:3101/design)可直接浏览，工作台使用本地示例数据。从这里可以进入[完整原版面板](http://127.0.0.1:3101/examples/)，体验任务表、用户编辑弹窗、设置与登录等上游交互。正式前端的开发地址是 [3100](http://127.0.0.1:3100)。

## 接口

开发服务器仅监听回环地址。默认代理目标为 `https://127.0.0.1:30000`。其他后端地址可在 `.env.local` 中设置 `DOKIDOKI_BACKEND_ORIGIN`，重启后生效。开发代理接受本机后端的自签名证书。

浏览器使用后端签发的 HttpOnly 会话 Cookie。启用来源校验时，后端允许列表应包含控制台的准确来源。部署 `dist/` 时使用 HTTPS，在同一站点按[接口清单](tools/api-surface.json)转发请求到后端。原版示例的页面路由回退到 `/examples/index.html`，其余前端页面回退到 `/index.html`。

## 页面与交互

原版页面保存在 [examples](examples/)，业务页面保存在 [src/features](src/features/)。两边使用同一套 [Shadcn 控件](src/components/ui/)和[数据表组件](src/components/data-table/)。新业务从上游选取对应页面，保留布局、键盘操作和窄屏行为，将示例数据、筛选和提交动作接入实际后端。业务页的按钮、输入框、下拉框和表格由静态检查约束。

| 页面 | 可操作的交互 | 源码 |
| --- | --- | --- |
| 应用布局 | 宽屏下收起侧栏，窄屏下从侧边打开导航，选中页面后自动关闭 | [侧栏](src/components/layout/app-sidebar.tsx) · [响应式布局](src/components/ui/sidebar.tsx) |
| 用户目录 | 提交 UID、切换待审条件或排序时回到第一页，浏览器后退恢复查询条件 | [筛选与表格](src/features/users/users-table.tsx) · [分页与请求状态](src/features/users/index.tsx) |
| 工作台 | 切换概览与访问分析，调整窗口宽度查看指标卡与图表的排列 | [设计示例](src/features/dashboard/index.tsx) |
| 登录 | 密码登录、按账号要求完成二次验证、刷新后恢复会话 | [登录表单](src/features/auth/sign-in/components/user-auth-form.tsx) |

| 后续业务场景 | 可直接对照的上游页面 | 接入位置 |
| --- | --- | --- |
| 用户与内容审核队列 | [任务表](examples/src/features/tasks/)的状态筛选、列排序、行操作和分页 | 复用[数据表组件](src/components/data-table/)，查询和翻页交给后端 |
| 资料编辑与操作确认 | [上游用户页](examples/src/features/users/)的行菜单、编辑弹窗与删除确认 | 表单动作接对应管理接口，依据真实权限展示操作，提交后刷新列表 |
| 站点设置 | [设置页](examples/src/features/settings/)的分组导航、表单和保存反馈 | 保留分组与校验交互，读取和提交项目配置 |

## 常用命令

| 命令 | 用途 |
| --- | --- |
| `pnpm dev` | 开发服务器与同源接口代理 |
| `pnpm build` | 生成 `dist/` 并执行 TypeScript 检查 |
| `pnpm preview` | 在本机预览生产构建 |
| `pnpm sync:openapi` | 从后端 OpenAPI 片段生成面板所需类型 |
| `pnpm check:openapi` | 检查已生成类型与后端契约的一致性 |
| `pnpm lint`、`pnpm test` | 静态边界检查与回归测试 |
| `pnpm test:browser` | 构建后用 Chromium 验证真实页面的表格键盘操作和原版对照入口；首次运行使用 `pnpm exec playwright install chromium` 安装浏览器 |

## 上游

面板基于 [Shadcn Admin v2.2.1](https://github.com/satnaing/shadcn-admin/tree/0217f8cb73af66f3cbf4141d5e0d00e1c5c30434)，沿用其 React、Vite、shadcn/ui 布局和工作台组件。版权声明见 [MIT 许可证](LICENSE)。
