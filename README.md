# DokiDoki

HTTP 请求、响应和 BSON 字段见[接口与数据契约](docs/distill-spec.md)。

## 运行

在 `backend/` 下启动。进程环境变量优先于工作目录中的 `.env`。本地配置可从 [.env.example](backend/.env.example) 开始。

```sh
cd backend
cp .env.example .env
make run
```

Windows PowerShell 在 `backend` 目录运行 `.\tools\go.ps1 run ./cmd/server`。默认监听 HTTPS 30000。开发模式没有配置 PEM 证书时，服务为 localhost 生成仅在本次进程有效的证书。需要浏览器稳定信任时可指定自己的 `SSL_CERT` 和 `SSL_KEY`。部署在 HTTPS 反向代理后时设 `SERVER_TLS_MODE=proxy`，后端监听 HTTP。

| 配置 | 用途 |
|---|---|
| `MONGODB_NAME` | 数据库名称。写入涉及多份文档的 RBAC 操作使用副本集或分片集群事务。 |
| `MONGODB_CLUSTER_HOST`、`MONGODB_USERNAME`、`MONGODB_PASSWORD` | 沿用已有部署凭据，认证库为 admin。可选 `MONGODB_PROTOCOL=mongodb+srv`。也可用完整的 `MONGODB_URI` 取代这些连接参数。 |
| `MONGODB_TLS_CA_BASE64`、`MONGODB_TLS_CERT_BASE64`、`MONGODB_TLS_KEY_BASE64` | 双向 TLS 的 CA、客户端证书及密钥，三项同时配置。 |
| `MONGODB_MAX_POOL_SIZE`、`MONGODB_TIMEOUT` | 默认连接池上限 100，操作、连接及服务器选择超时 8s。普通查询优先从节点，授权检查和事务走主节点。 |
| `SERVER_ENV`、`SERVER_HOST`、`SERVER_PORT`、`LOG_LEVEL` | 默认环境 dev，监听端口 30000，日志级别 info。 |
| `CORS_ALLOWED_ORIGINS`、`SERVER_ROOT_URL` | 跨域前端和控制台可用逗号分隔列出完整 Origin，含非默认端口。未设清单时允许同源 HTTPS、根域及子域的 HTTPS 请求；开发模式另接受 localhost 和回环地址。 |
| `AWS_SECRET_REGION`、`AWS_SECRET_ACCESS_KEY`、`AWS_SECRET_ACCESS_SECRET`、`AWS_SECRET_NAME` | 控制台机密读取接口在 dev/prod 使用。缺少 AWS 配置时该接口返回失败，其他模块可运行。 |
| `SMTP_ENDPOINT`、`SMTP_PORT`、`SMTP_USER_NAME`、`SMTP_PASSWORD`、`DOKIDOKI_EMAIL_SENDER_ADDRESS` | 验证邮件使用 STARTTLS。也可沿用部署中唯一以 `_EMAIL_SENDER_ADDRESS` 结尾的发件地址配置。 |
| `CF_IMAGES_ENDPOINT_URL`、`CF_IMAGES_TOKEN` | 签发头像、视频封面和动态分组封面的直传地址，有效期 660 秒。 |
| `CF_STREAM_TUS_ENDPOINT_URL`、`CF_STREAM_TOKEN` | 为视频创建 TUS 上传地址，客户端向返回的 `Location` 分片上传。 |
| `ELASTICSEARCH_CLUSTER_HOST`、`ELASTICSEARCH_ADMIN_USERNAME`、`ELASTICSEARCH_ADMIN_PASSWORD` | 关键词搜索和审核使用的节点及凭据。节点以逗号分隔，默认 HTTPS。自建 CA 需加入系统信任。|
| `ELASTICSEARCH_VIDEO_INDEX` | 指定单一视频索引或别名。省略时自动查找 `search-*-video-elasticsearch`，有多个匹配时需指定名称。自动查找需要读取索引元数据的权限。 |

启动时核对角色、权限路径、账号、用户资料、设置、邀请码和验证器的唯一索引，并补建缺少的索引。发现已有索引定义或数据冲突时返回集合与字段信息。连接已有 MongoDB 时可沿用现存账号、会话、验证器和角色分配。注册、凭据更新和角色管理需要支持事务的 MongoDB 部署。

## 接入后端扩展

视频赞踩扩展分别声明路由、读端口和 Mongo 准备项，完整服务按稳定单元 ID 选择它们。新增扩展时，在所属叶目录声明能力与贡献，把所需单元加入目标发行并生成绑定。[视频赞踩声明](backend/extensions/domains/video/votes/extension.json) · [扩展指南](backend/extensions/README.md) · [新交付形态](backend/cmd/README.md)

请求处理将 `r.Context()` 传给用例及外部调用，主体和输入作为显式参数。操作归属可从 `operation.From(ctx)` 取得。事务中的每次 Mongo 操作使用驱动回调给出的上下文。变更对外契约时，同步维护规格和独立黑盒用例。[操作上下文](backend/kernel/operation/context.go) · [赞踩用例](backend/extensions/domains/video/votes/internal/ballot/change.go) · [完整发行路由清单](backend/tests/compat/route_inventory_test.go)

## 构建与验收

服务模块使用 `github.com/reina0721/dokidoki/backend`，内核和协议模块分别使用 `github.com/reina0721/dokidoki/backend/kernel` 和 `github.com/reina0721/dokidoki/backend/contracts`。构建入口通过 `backend/.cache/go.work` 加载这三个本地模块。[模块边界与工作区](docs/architecture-upgrade/04-discovery-and-governance/module-boundaries.md)

使用 Go 1.27.4 或更新的稳定版本。在 `backend/` 执行以下命令。首次使用发布任务时，构建入口下载并校验 Task v3.54.0，将工具放在 `.cache/tools/`。Windows 入口也可直接传递原生 Go 参数。

| 用途 | GNU Make | Windows PowerShell |
|---|---|---|
| 三模块静态检查 | `make vet` | `.\tools\go.ps1 --task vet` |
| 三模块测试 | `make test` | `.\tools\go.ps1 --task test` |
| 全量验收（含零跳过检查） | `make verify` | `.\tools\go.ps1 --task verify` |
| Linux 双架构发布 | `make release` | `.\tools\go.ps1 release` |

产物为 `dist/dokidoki-linux-amd64` 和 `dist/dokidoki-linux-arm64`。两种架构都以 `CGO_ENABLED=0` 编译，已内嵌九种语言的验证邮件和 HTML 模板，构建缓存位于 `.cache/`。设置 `DOKIDOKI_TEST_MONGODB_URI` 指向测试用 MongoDB 副本集后，测试会创建并清理独立命名的临时数据库，覆盖 HTTP 鉴权、MongoDB 事务和旧数据投影。

Docker 构建上下文使用 `backend/`。可在该目录运行 `docker build -t dokidoki-backend .`，或用 `docker buildx build --platform linux/amd64,linux/arm64 --output type=oci,dest=dist/dokidoki.oci.tar .` 导出双架构镜像（先创建 `dist/`）。最终镜像使用非 root 用户并含系统 CA。

## 接口覆盖

| 已提供 | 接口 |
|---|---|
| 问候 | `GET /`、`GET /02/koa/hello` |
| RBAC | [9 个路径管理、角色管理及角色分配接口](docs/distill-spec.md#rbac) |
| 控制台机密 | `GET /secret/getStgEnvBackEndSecret` |
| 用户与二次验证 | [36 个接口](docs/distill-spec.md#user--2fa)，涵盖注册、登录、TOTP、邮件验证、邀请码、初始化资料、设置和审核 |
| 屏蔽与隐藏 | [11 个接口](docs/distill-spec.md#block)，涵盖用户、隐藏、标签、关键词和正则规则的新增、删除和查询 |
| 视频 | [12 个视频接口](docs/distill-spec.md#video)、[3 个标签接口](docs/distill-spec.md#videotag)、[4 个投票接口](docs/distill-spec.md#videovote) |
| 评论与弹幕 | [8 个评论接口](docs/distill-spec.md#videocomment)、[2 个弹幕接口](docs/distill-spec.md#danmaku) |
| 动态 | [15 个接口](docs/distill-spec.md#feed)，涵盖关注关系、分组、内容列表和审核 |
| 浏览历史与收藏夹 | [2 个浏览历史接口](docs/distill-spec.md#browsinghistory)、[2 个收藏夹接口](docs/distill-spec.md#favorites) |
| 探针 | `GET /healthz` 检查进程，`GET /readyz` 检查 MongoDB 主节点，失败返回 503 |

契约覆盖 **107 个业务接口**，其中 GET 38、POST 51、DELETE 18。两个运维探针另计。各接口的输入、输出、鉴权和验收用例见[接口与数据契约](docs/distill-spec.md)。
