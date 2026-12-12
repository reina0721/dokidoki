# DokiDoki 参考控制台

根目录 `console/` 提供 React 参考面板，使用 DokiDoki 后端登录、查询用户。相邻的 [frontend](../frontend/README.md) 使用 Nuxt 和 Vue，两套应用可以并排运行。

## 快速开始

使用 Node.js 22.19+ 和 pnpm 12.26.0。用户目录需要已初始化的[后端服务](../README.md#快速开始)和具有 `admin.users.read` 权限的账号。

```sh
cd console
pnpm install --frozen-lockfile
pnpm dev
```

打开终端输出的控制台地址。`/users` 提供真实用户查询，`/design` 和 `/examples/` 提供本地设计示例。默认开发入口为 [用户目录](http://127.0.0.1:3101/users) 和 [完整原版面板](http://127.0.0.1:3101/examples/)。

## 本地开发配置

团队共享默认值在 [.env.example](.env.example)。首次使用默认配置可直接启动；需要个性化时，在 `console/.env.local` 中只写要覆盖的项。已有 `console/.env` 的成员可以直接追加配置，保留自己的后端地址。两个个人文件均由 Git 忽略。

| 配置项 | 用途 |
| --- | --- |
| `DOKIDOKI_CONSOLE_HOST` | 开发、预览和浏览器测试的监听 IP 或主机名 |
| `DOKIDOKI_CONSOLE_PORT` | `pnpm dev` 的端口 |
| `DOKIDOKI_CONSOLE_PREVIEW_PORT` | `pnpm build` 后运行 `pnpm preview` 的端口，可与开发服务器并行使用 |
| `DOKIDOKI_CONSOLE_TEST_PORT` | `pnpm test:browser` 启动独立预览进程的端口 |
| `DOKIDOKI_BACKEND_ORIGIN` | 代理连接的后端源地址，包含协议、主机和可选端口 |
| `DOKIDOKI_BACKEND_INSECURE_TLS` | 可选；设为 `1` 时允许开发代理在非回环容器网桥或局域网连接使用自签证书的后端，`0` 为严格校验证书 |
| `DOKIDOKI_CONSOLE_HMR_PORT` | 可选；宿主机与容器端口映射不一致时指定浏览器 Vite HMR 客户端连接端口 |

如需通过一端一容器方式与后端联调（含 `examples/` 增量热构建），可进入 [`dev-scaffold/`](../dev-scaffold/README.md) 执行 `docker compose --profile ref-console up --watch`。

例如，开发端口已被占用时，`console/.env.local` 只需一行：

```dotenv
DOKIDOKI_CONSOLE_PORT=4101
```

下面是团队共用开发后端的本地配置示例。将后端域名替换为团队实际地址：

```dotenv
DOKIDOKI_CONSOLE_HOST=0.0.0.0
DOKIDOKI_CONSOLE_PORT=4101
DOKIDOKI_BACKEND_ORIGIN=https://api.dev.example.com
```

`0.0.0.0` 表示监听本机所有 IPv4 网卡。其他设备用开发机的局域网 IP 和所配端口打开页面。真实登录依赖 Secure Cookie，跨设备登录需经 HTTPS 访问控制台。

覆盖顺序从高到低为进程环境变量、`.env.<mode>.local`、`.env.<mode>`、`.env.local`、`.env`、`.env.example`。开发、预览和浏览器测试分别使用 `development`、`production` 和 `test` 模式。配置更改后重新运行对应命令；端口冲突时可修改该命令的端口项。

## 接口

浏览器请求当前控制台地址下的 `/api/`，Vite 将请求转发到配置的后端。开发代理接受回环地址后端的自签名证书，远程后端使用受信任的证书。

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
