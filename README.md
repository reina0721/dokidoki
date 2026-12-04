# DokiDoki

当前完整发行由三个 Go 模块和四类扩展组成。查找能力所有者、现有接线、待实施批次及门禁，见[底座审阅总览](docs/architecture-upgrade/foundation-review/README.md)。HTTP 请求、响应和 BSON 字段见[接口与数据契约](docs/distill-spec.md)。

审阅能力边界时，可以从[当前设计](docs/architecture-upgrade/capability-semantics/README.md)进入，或在[固定的源码和历史归档](https://github.com/reina0721/dokidoki/tree/e82dc0a549695549b03bd27789f343b90a937462/docs/architecture-upgrade)核对源码链接和行号。基础专题第 10、11 批另有两条指向本机缓存的链接。已归档的[查询测试记录](docs/architecture-upgrade/capability-semantics/evidence/foundation-review/10/input-query-tests.txt)和[数据库测试记录](docs/architecture-upgrade/capability-semantics/evidence/foundation-review/11/mongo-tests.txt)给出了对应旧版的独立复跑结果及其覆盖范围；当时的原始日志未随版本发布。

离线索引诊断、序列修复和灾备复核使用独立 `data-maintenance` 命令。该发行读专属 Mongo 凭据，输出只含分类与数量的 JSON。视频索引恢复由 `video-index-worker` 消费持久记录，`video-index-ops` 提供积压查询与人工重放。[数据维护入口](backend/cmd/README.md) · [隔离演练配置](backend/tools/recoverydrill/isolated.example.json)

## 运行

从仓库根运行 `.\backend\tools\go.ps1 run ./tools/extcatalog config -profile serverfull`，可以按选中单元查看配置键、所属包和读取函数。它静态读取清单与签名，输出可纳入发布差异；`-profile minimal` 的空选集输出 `[]`。各字段的单位、兼容缺省和显式空值规则见[运行配置](docs/distill-spec.md#外部服务与运行配置)。

在 `backend/` 下启动。进程环境变量优先于工作目录中的 `.env`。本地配置可从 [.env.example](backend/.env.example) 开始。

```sh
cd backend
cp .env.example .env
make run
```

Windows PowerShell 在 `backend` 目录运行 `.\tools\go.ps1 run ./cmd/server`。默认监听 HTTPS 30000。开发模式没有配置 PEM 证书时，服务为 localhost 生成仅在本次进程有效的证书。需要浏览器稳定信任时可指定自己的 `SSL_CERT` 和 `SSL_KEY`。部署在 HTTPS 反向代理后时设 `SERVER_TLS_MODE=proxy`，后端监听 HTTP。

| 配置 | 用途 |
|---|---|
| `DATABASE_NAME` | 数据库名称。写入涉及多份文档的 RBAC 操作使用副本集或分片集群事务。 |
| `DATABASE_URI`、`DATABASE_USERNAME`、`DATABASE_PASSWORD` | 可使用完整 URI。沿用旧部署的分项连接时，保留真实驱动参数 `MONGODB_CLUSTER_HOST` 和可选的 `MONGODB_PROTOCOL`，认证库沿用 admin。 |
| `DATABASE_TLS_CA_BASE64`、`DATABASE_TLS_CERT_BASE64`、`DATABASE_TLS_KEY_BASE64` | 双向 TLS 的 CA、客户端证书及密钥，三项同时配置。 |
| `DATABASE_MAX_POOL_SIZE`、`DATABASE_TIMEOUT` | 默认连接池上限 100，操作、连接及服务器选择超时 8s。普通查询优先从节点，授权检查和事务走主节点。 |
| `SERVER_ENV`、`SERVER_HOST`、`SERVER_PORT`、`LOG_LEVEL` | 默认环境 dev，监听端口 30000，日志级别 info。 |
| `CORS_ALLOWED_ORIGINS`、`SERVER_ROOT_URL` | 跨域前端和控制台可用逗号分隔列出完整 Origin，含非默认端口。未设清单时允许同源 HTTPS、根域及子域的 HTTPS 请求；开发模式另接受 localhost 和回环地址。 |
| `SECRET_LOCATION`、`SECRET_ACCESS_ID`、`SECRET_ACCESS_KEY`、`SECRET_RESOURCE_BINDINGS` | 将逻辑资源映射至物理机密，例如 `{"console.staging-backend":"physical-id"}`。控制台域在 dev/prod 允许该路由。只配原单个 ID 的站点沿用旧映射。 |
| `MAIL_DELIVERY_HOST`、`MAIL_DELIVERY_PORT`、`MAIL_DELIVERY_USER`、`MAIL_DELIVERY_PASSWORD`、`MAIL_FROM_ADDRESS` | 验证邮件使用 STARTTLS。选中 SMTP 后，非空标准发件地址优先；省略或留空时，可沿用所有同后缀非空值一致的旧地址。 |
| `IMAGE_UPLOAD_ENDPOINT`、`IMAGE_UPLOAD_BEARER_TOKEN` | 签发头像、视频封面和动态分组封面的直传地址，有效期 660 秒。 |
| `VIDEO_UPLOAD_ENDPOINT`、`VIDEO_UPLOAD_BEARER_TOKEN` | 为视频创建 TUS 上传地址，客户端向返回的 `Location` 分片上传。 |
| `VIDEO_SEARCH_ENDPOINTS`、`VIDEO_SEARCH_SHARED_USER`、`VIDEO_SEARCH_SHARED_PASSWORD` | 关键词搜索和审核使用的节点及凭据。节点以逗号分隔，默认 HTTPS。自建 CA 需加入系统信任。分权部署成套配置 `VIDEO_SEARCH_READ_USER`、`VIDEO_SEARCH_READ_PASSWORD`、`VIDEO_SEARCH_WRITE_USER` 和 `VIDEO_SEARCH_WRITE_PASSWORD`。[账号作用域与轮换](docs/architecture-upgrade/foundation-review/evidence/10-credential-rotation.md) |
| `VIDEO_SEARCH_TARGET` | 指定单一视频索引或别名。省略时自动查找 `search-*-video-elasticsearch`，有多个匹配时需指定名称。自动查找需要读取索引元数据的权限。 |

升级时可以继续只用旧键，也可并列填写等值的新旧输入。选中的 loader 遇到矛盾会在启动前报告字段与 owner，凭据值不会写入诊断。`PREVIOUS_` 开头的名字仅用于描述受限配置段。回退到旧二进制前保留对应旧环境键。[配置兼容表](docs/architecture-upgrade/capability-semantics/07-process-config.md) · [部署示例](backend/.env.example)

完整发行在开始监听前完成 12 项 `database.setup` 准备，覆盖身份、社区、视频和个人资料库等数据所有者。唯一索引及序列修复由各叶提交；实际执行的顺序及同级子序见[准备顺序验收](backend/tests/compat/setup_order_test.go)。发现已有索引定义或数据冲突时返回集合与字段信息。连接已有 MongoDB 时可沿用现存账号、会话、验证器和角色分配。注册、凭据更新和角色管理需要支持事务的 MongoDB 部署。

## 接入后端扩展

视频赞踩扩展分别声明路由、读端口和 Mongo 准备项，完整服务按稳定单元 ID 选择它们。新增扩展时，在所属叶目录声明能力与贡献，把所需单元加入目标发行并生成绑定。[视频赞踩声明](backend/extensions/domains/video/votes/extension.json) · [扩展指南](backend/extensions/README.md) · [新交付形态](backend/cmd/README.md)

请求处理将 `r.Context()` 传给用例及外部调用，主体和输入作为显式参数。操作归属可从 `operation.From(ctx)` 取得。事务中的每次 Mongo 操作使用驱动回调给出的上下文。变更对外契约时，同步维护各叶 `openapi.yaml` 与独立黑盒用例。[操作上下文](backend/kernel/operation/context.go) · [赞踩存储](backend/extensions/domains/video/votes/internal/store/votes.go) · [完整发行路由清单](backend/tests/compat/route_inventory_test.go) · [现代 API 与 i18n 专题](docs/architecture-upgrade/modern-api-and-i18n/README.md)

## 构建与验收

服务模块使用 `github.com/reina0721/dokidoki/backend`，内核和协议模块分别使用 `github.com/reina0721/dokidoki/backend/kernel` 和 `github.com/reina0721/dokidoki/backend/contracts`。构建入口通过 `backend/.cache/go.work` 加载这三个本地模块。[模块边界与工作区](docs/architecture-upgrade/04-discovery-and-governance/module-boundaries.md)

使用 Go 1.27.4 或更新的稳定版本。在 `backend/` 执行以下命令。首次使用发布任务时，构建入口下载并校验 Task v3.54.0，将工具放在 `.cache/tools/`。Windows 入口也可直接传递原生 Go 参数。

| 用途 | GNU Make | Windows PowerShell |
|---|---|---|
| 三模块静态检查 | `make vet` | `.\tools\go.ps1 --task vet` |
| 三模块测试 | `make test` | `.\tools\go.ps1 --task test` |
| 全量验收（含零跳过检查） | `make verify` | `.\tools\go.ps1 --task verify` |
| 本机与 Linux 双架构二进制 | `make release` | `.\tools\go.ps1 release` |
| 本地供应链核查 | `make release-audit` | `.\tools\go.ps1 --task release-audit` |
| 文档路径与锚点 | `make doccheck` | `.\tools\go.ps1 --task doccheck` |

`dist/` 收录五个命令在所选平台的二进制及 `release-<os>-<arch>.json` 清单。站点 Linux 产物为 `dokidoki-linux-amd64` 和 `dokidoki-linux-arm64`。两种架构都以 `CGO_ENABLED=0` 编译，已内嵌九种语言的验证邮件和 HTML 模板，构建缓存位于 `.cache/`。设置 `DOKIDOKI_TEST_MONGODB_URI` 指向测试用 MongoDB 副本集后，测试会创建并清理独立命名的临时数据库，覆盖 HTTP 鉴权、MongoDB 事务和旧数据投影。审计权限、过期和补投测试使用单独的带认证副本集；测试从 PATH 查找 `mongod`，也可用 `DOKIDOKI_TEST_MONGOD_EXE` 指定本机程序。角色和用户仅在该夹具内创建。[审计启用与回切](docs/architecture-upgrade/foundation-review/evidence/09-audit-policy.md)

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

契约覆盖 **107 个业务接口**，其中 GET 38、POST 51、DELETE 18。另有两个显式 HEAD 和两个运维探针，共 111 个已登记的方法与路径。各接口的输入、输出、鉴权和验收用例见[接口与数据契约](docs/distill-spec.md)。
