# DokiDoki

完整发行含三个 Go 模块、四类扩展和五个进程入口。Mongo 与纯 Go SQLite 两个发行版在编译时选择各自的数据适配，HTTP 路径和 CLI 命令相同。能力、验证记录及生产适用范围见[存储与外部能力专题](docs/architecture-upgrade/storage-provider-neutrality/00-index.md)。HTTP 请求、响应和历史 BSON 字段见[接口与数据契约](docs/distill-spec.md)。

离线索引诊断、序列修复和灾备复核使用独立 `data-maintenance` 命令。该命令使用所选数据库的检查点，读取模式只执行巡检，apply 按页提交修复和进度。视频索引恢复由 `video-index-worker` 消费持久记录，`video-index-ops` 提供积压查询与人工重放。[数据维护入口](backend/cmd/README.md) · [隔离演练配置](backend/tools/recoverydrill/isolated.example.json)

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
| `SQLITE_PATH`、`SQLITE_MODE` | SQLite 版使用本机文件，模式为 `writer` 或 `reader`。只读进程打开已准备的库。 |
| `MONGODB_NAME` | 数据库名称。写入涉及多份文档的 RBAC 操作使用副本集或分片集群事务。 |
| `MONGODB_CLUSTER_HOST`、`MONGODB_USERNAME`、`MONGODB_PASSWORD` | 沿用已有部署凭据，认证库为 admin。可选 `MONGODB_PROTOCOL=mongodb+srv`。也可用完整的 `MONGODB_URI` 取代这些连接参数。 |
| `MONGODB_TLS_CA_BASE64`、`MONGODB_TLS_CERT_BASE64`、`MONGODB_TLS_KEY_BASE64` | 双向 TLS 的 CA、客户端证书及密钥，三项同时配置。 |
| `MONGODB_MAX_POOL_SIZE`、`MONGODB_TIMEOUT` | 默认连接池上限 100，操作、连接及服务器选择超时 8s。普通查询优先从节点，授权检查和事务走主节点。 |
| `SERVER_ENV`、`SERVER_HOST`、`SERVER_PORT`、`LOG_LEVEL` | 默认环境 dev，监听端口 30000，日志级别 info。 |
| `CORS_ALLOWED_ORIGINS`、`SERVER_ROOT_URL` | 跨域前端和控制台可用逗号分隔列出完整 Origin，含非默认端口。未设清单时允许同源 HTTPS、根域及子域的 HTTPS 请求；开发模式另接受 localhost 和回环地址。 |
| `SECRET_RESOURCE_BINDINGS`、`MAIL_FROM_ADDRESS` | 机密提供方读取逻辑资源到物理选择器的 JSON 映射。邮件提供方读取标准发件地址。原生适配继续接受旧键，两套配置同时指定的值须符合各自的等价规则。 |
| `AWS_SECRET_REGION`、`AWS_SECRET_ACCESS_KEY`、`AWS_SECRET_ACCESS_SECRET`、`AWS_STAGING_BACKEND_SECRET_ID` | AWS 适配在 dev/prod 将控制台逻辑资源映射至物理机密，旧 AWS_SECRET_NAME 仍可提供同一标识。 |
| `SMTP_ENDPOINT`、`SMTP_PORT`、`SMTP_USER_NAME`、`SMTP_PASSWORD`、`DOKIDOKI_EMAIL_SENDER_ADDRESS` | 验证邮件使用 STARTTLS。选中 SMTP 后，非空标准发件地址优先；省略或留空时，可沿用所有同后缀非空值一致的旧地址。 |
| `CF_IMAGES_ENDPOINT_URL`、`CF_IMAGES_TOKEN` | 签发头像、视频封面和动态分组封面的直传地址，有效期 660 秒。 |
| `CF_STREAM_TUS_ENDPOINT_URL`、`CF_STREAM_TOKEN` | 为视频创建 TUS 上传地址，客户端向返回的 `Location` 分片上传。 |
| `ELASTICSEARCH_CLUSTER_HOST`、`ELASTICSEARCH_ADMIN_USERNAME`、`ELASTICSEARCH_ADMIN_PASSWORD` | 关键词搜索和审核使用的节点及凭据。节点以逗号分隔，默认 HTTPS。自建 CA 需加入系统信任。分权部署成套配置 `ELASTICSEARCH_READ_USERNAME`、`ELASTICSEARCH_READ_PASSWORD`、`ELASTICSEARCH_WRITE_USERNAME` 和 `ELASTICSEARCH_WRITE_PASSWORD`。[账号作用域与轮换](docs/architecture-upgrade/foundation-review/evidence/10-credential-rotation.md) |
| `ELASTICSEARCH_VIDEO_INDEX` | 指定单一视频索引或别名。省略时自动查找 `search-*-video-elasticsearch`，有多个匹配时需指定名称。自动查找需要读取索引元数据的权限。 |

Mongo 版在监听前执行所选业务叶的索引、序列和受限只读视图准备。SQLite 写进程执行所选叶的版本化 SQL 准备，读进程核对已登记版本。唯一索引及序列修复由各叶提交；实际执行的顺序及同级子序见[准备顺序验收](backend/tests/compat/setup_order_test.go)。发现已有索引定义或数据冲突时返回集合与字段信息。连接已有 MongoDB 时可沿用现存账号、会话、验证器和角色分配。注册、凭据更新和角色管理需要支持事务的 MongoDB 部署。

## 接入后端扩展

视频赞踩用例声明路由与端口，Mongo 和 SQLite 适配在本叶登记仓储与建库准备，完整服务按稳定单元 ID 选择它们。新增扩展时，在所属叶目录声明能力与贡献，把所需单元加入目标发行并生成绑定。[视频赞踩声明](backend/extensions/domains/video/votes/extension.json) · [扩展指南](backend/extensions/README.md) · [新交付形态](backend/cmd/README.md)

请求处理将 `r.Context()` 传给用例及外部调用，主体和输入作为显式参数。操作归属可从 `operation.From(ctx)` 取得。事务内操作沿用当前宿主传入的上下文。变更对外契约时，同步维护规格和独立黑盒用例。[操作上下文](backend/kernel/operation/context.go) · [赞踩用例](backend/extensions/domains/video/votes/internal/ballot/change.go) · [完整发行路由清单](backend/tests/compat/route_inventory_test.go)

## 构建与验收

服务模块使用 `github.com/reina0721/dokidoki/backend`，内核和协议模块分别使用 `github.com/reina0721/dokidoki/backend/kernel` 和 `github.com/reina0721/dokidoki/backend/contracts`。构建入口通过 `backend/.cache/go.work` 加载这三个本地模块。[模块边界与工作区](docs/architecture-upgrade/04-discovery-and-governance/module-boundaries.md)

在 `backend/` 使用 `go run ./tools/edition -edition sqlite -out ../sqlite-release` 生成独立的六个选集及其绑定。输出目录由工具新建。然后在 `../sqlite-release/` 使用该树的 `.cache/go.work` 构建五个命令。例如在 POSIX shell 执行 `GOWORK="$PWD/.cache/go.work" CGO_ENABLED=0 go build ./cmd/server`。Mongo 对应 `-edition mongo`。选择供应商时，`-replace image|video|search|secret|mail` 每次替换一个独立提供者。[发行构建](backend/tools/edition/main.go) · [五项替换声明](backend/extensions/catalog/serverfull/provider-replacements.json)

`go run ./tools/testgate -edition sqlite` 独立验证 SQLite 的五个进程、A–F 场景与 111 条匿名 HTTP 响应。`go run ./tools/testgate -edition mongo` 验证三模块完整测试与 Mongo 场景，`-race` 覆盖相同模块。核验历史文档的本仓固定提交链接需完整 Git 对象历史。浅克隆可先执行 `git fetch --unshallow`。脱机验收可使用含历史对象的本地 clone 或 Git bundle。[测试命令与证据](backend/tools/testgate/README.md) · [历史文档核验](docs/architecture-upgrade/storage-provider-neutrality/00-index.md#文档验收与历史证据)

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
| 探针 | `GET /healthz` 检查进程，`GET /readyz` 检查所选存储的写就绪能力，失败返回 503 |

契约覆盖 **107 个业务接口**，其中 GET 38、POST 51、DELETE 18。另有两个显式 HEAD 和两个运维探针，共 111 个已登记的方法与路径。各接口的输入、输出、鉴权和验收用例见[接口与数据契约](docs/distill-spec.md)。
