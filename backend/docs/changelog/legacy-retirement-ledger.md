# 历史包袱清退对照台账

[← 上一篇：六阶段架构演进史与核心 ADR](architecture-evolution.md) · [文档中心](../README.md)

本台账汇总后端告别原 TypeScript（KIRAKIRA）兼容期后已彻底清退的**旧环境变量、旧观测指标、旧认证与协议怪癖、废弃代码包及旧路由家族**，供研发阅读历史提交或开发新 `web` / 新 `console` 时速查“旧机制被什么现代方案替代了”。

---

## 一、环境变量清退与现行标准键对照

全局双读兼容包 `extensions/internal/deployment/`、`contracts/infra/config/alias.go` 及全部 43 项 `PREVIOUS_*` 映射已彻底移除，各扩展直读右侧标准中立键（详见[标准运行配置字典](../specs/configuration.md)）：

| 已清退的旧环境变量名 / 前缀 | 现行标准环境变量名 | 变更说明 |
|---|---|---|
| `MONGODB_URI`、`MONGODB_CLUSTER_HOST`、`MONGODB_PROTOCOL`、`MONGODB_USERNAME`、`MONGODB_PASSWORD`、`MONGODB_NAME`、`MONGODB_MAX_POOL_SIZE`、`MONGODB_TIMEOUT` | `DATABASE_URI`、`DATABASE_USERNAME`、`DATABASE_PASSWORD`、`DATABASE_NAME`、`DATABASE_MAX_POOL_SIZE`、`DATABASE_TIMEOUT` | 统一收口于 `system/storage` 中立拓扑覆盖键，按显式 URI 协议头识别驱动并移除分项拼接集群主机逻辑。 |
| `MONGO_MAINTENANCE_MODE`、`MONGO_MAINTENANCE_REPORT` | `MAINTENANCE_MODE`、`MAINTENANCE_REPORT` | 归属 `system/maintenance`。 |
| `CF_IMAGES_ENDPOINT_URL`、`CF_IMAGES_API_TOKEN` | `IMAGE_UPLOAD_ENDPOINT`、`IMAGE_UPLOAD_BEARER_TOKEN` | 归属中立集成 `integrations/imageupload`。 |
| `CF_STREAM_ENDPOINT_URL`、`CF_STREAM_API_TOKEN` | `VIDEO_UPLOAD_ENDPOINT`、`VIDEO_UPLOAD_BEARER_TOKEN` | 归属中立集成 `integrations/videoupload`。 |
| `ELASTICSEARCH_ENDPOINTS`、`ELASTICSEARCH_ADMIN_*`、`ELASTICSEARCH_READ_*`、`ELASTICSEARCH_WRITE_*`、`ELASTICSEARCH_INDEX_ALIAS` | `VIDEO_SEARCH_ENDPOINTS`、`VIDEO_SEARCH_SHARED_*`、`VIDEO_SEARCH_READ_*`、`VIDEO_SEARCH_WRITE_*`、`VIDEO_SEARCH_TARGET` | 归属中立集成 `integrations/videosearch`。 |
| `SMTP_ENDPOINT`、`SMTP_PORT`、`SMTP_USER_NAME`、`SMTP_PASSWORD`、`*_EMAIL_SENDER_ADDRESS` | `MAIL_DELIVERY_HOST`、`MAIL_DELIVERY_PORT`、`MAIL_DELIVERY_USER`、`MAIL_DELIVERY_PASSWORD`、`MAIL_FROM_ADDRESS` | 归属 `integrations/maildelivery`，清除多品牌前缀发件地址回退链。 |
| `AWS_REGION` / `AWS_SECRET_ACCESS_*` / `AWS_SECRET_NAME` | `SECRET_LOCATION`、`SECRET_ACCESS_ID`、`SECRET_ACCESS_KEY`、`SECRET_RESOURCE_BINDINGS` | 归属 `integrations/secretreader`，强制显式逻辑资源白名单映射。 |
| `DEPENDENCY_CFIMAGES_POLICY`、`DEPENDENCY_CFSTREAM_POLICY`、`DEPENDENCY_ELASTICVIDEO_POLICY`、`DEPENDENCY_AWSSECRETS_POLICY`、`DEPENDENCY_SMTP_POLICY` | `IMAGE_SIGNING_DEPENDENCY_POLICY`、`VIDEO_UPLOAD_DEPENDENCY_POLICY`、`VIDEO_INDEX_DEPENDENCY_POLICY`、`SECRET_READ_DEPENDENCY_POLICY`、`EMAIL_DELIVERY_DEPENDENCY_POLICY` | 通道级策略键全部去厂商化。 |
| `TELEMETRY_ZIPKIN_URL` | `TELEMETRY_TRACE_ENDPOINT` | 归属 `system/observability`。 |
| `ACCOUNTS_BCRYPT_COST`、`ACCOUNTS_BCRYPT_MAX_IN_FLIGHT` | `ACCOUNTS_PASSWORD_MEMORY_KIB`、`ACCOUNTS_PASSWORD_TIME`、`ACCOUNTS_PASSWORD_THREADS`、`ACCOUNTS_PASSWORD_MAX_IN_FLIGHT` | 密码算法由客户端预哈希 + bcrypt 升级为服务端 Argon2id。 |
| `VERIFICATION_MAIL_EXPIRY_COPY` | *（彻底删除，无替代开关）* | 移除强制谎报“30 分钟有效”的兼容开关，邮件始终渲染真实配置有效期。 |

---

## 二、可观测性指标信号与追踪 Span 清退对照

[`system/observability`](../../extensions/system/observability/internal/metrics/labels.go) 已移除出口处的旧厂商标签倒译壳与业务域硬编码指标名：

| 已清退的旧信号 / Span / 标签名 | 现行标准中立名称 |
|---|---|
| `mongo.command`、`mongo.pool`、`mongo.checkout` | `database.command`、`database.pool`（`operation="checkout"`） |
| `mongo.transaction`（Tracing Span） | `database.transaction` |
| `smtp.send`（Metrics & Tracing Span） | `mail.delivery` |
| `bcrypt.work` | `password.work` |
| `input.work` 下的 `mongo_regex` | `input.work` 下的 `query_pattern` |
| `video.detail`、`video.detail.evicted_bytes`（系统层硬编码） | 通用缓存信号 `read.cache`（各域通过注册期有界缓存槽接入） |
| `cfimages` / `cfstream` / `elasticvideo` / `awssecrets` / `smtp` 通道标签 | 按中立依赖通道名上报 `dependency.gate` |
| `admission.origin` 下的 `secrets` 类别 | 已移除（`site/secrets` 升级为严格非 Cookie `Bearer-Only`，不再走浏览器 Cookie Origin 准入） |

---

## 三、旧协议怪癖、废弃包与历史路由清退总览

| 清退类别 | 已移除的历史设计 / 缺陷 | 现行替代方案 |
|---|---|---|
| **响应信封与状态码** | 业务错误与限流过载一律返回 HTTP 200 `{success: false, message: "<硬编码中文>"}`；封面签发失败返回 HTTP 204；RBAC 失败返回 HTTP 500/403 纯文本并删除 CORS 头；`feedgroups` 审核/删除成功反报 `success: false`；`comments` 事务回滚误报发送成功。 | 严格使用语义化 HTTP 状态码（`200`/`201`/`204`/`400`/`401`/`403`/`404`/`409`/`422`/`429`/`500`/`503`）、泛型 `Envelope[T]` 与双轨本地化 `ErrorEnvelope`，全程保留 CORS 头。 |
| **会话与鉴权机制** | 下发 5 枚 Cookie（`token`、`email`、`uid`、`uuid`、`user-data-bootstrap-hint` 及注册字面量 `"undefined"`）；先用未验证 Cookie 查原始 URL 路径 RBAC、再解码、最后验令牌；JSON Body 明文回传 `token`。 | 单枚不透明 `HttpOnly` Cookie `dokidoki_session` + 服务端 `user_sessions` 表 + 可选 `Bearer`；固定五段正序管线 + 静态逻辑权限码 `Route.Permission`。 |
| **数据与字段泄漏** | 向外裸吐 MongoDB `_id`、24 位 `ObjectID`、Mongoose `__v`、`kvid`、`isLonely` 多态字段、`privary` 历史拼写错、`float64` ID、`DecimalPrefix` 截尾及 `"Upload-Length": "NaN"`。 | 全部 DTO 强类型 `camelCase` + `DisallowUnknownFields()`；内部外键统一小写 UUIDv7，公开短号严格正整数 `int64`；偏好字段正名为 `locale`/`timezone`/`unitSystem`/`privacy`/`reducedMotion`。 |
| **废弃模块与依赖** | `domains/site/greeting`（`/02/koa/hello`）、`domains/site/stagingsecrets`（浏览器 Cookie 机密端点）、`contracts/infra/naturalkey`（12 字节确定性摘要）、`videos/legacy_search.go`、第三方库 `github.com/ggicci/httpin`。 | `greeting`、`naturalkey`、`legacy_search.go`、`httpin` 物理删除；机密读取重塑为 Bearer-Only 的 `domains/site/secrets`。 |
| **111 条旧非版本化路由** | `/user/*Controller`、`/video/tus`、`/video/{up,down}vote*`（4 条）、`/block/*`（11 条）、`/feed/*FeedGroup*`、`/rbac/*Rbac*`、`/history/*` 等动词拼接路径与 `DELETE` 读 Body。 | 全部收敛重塑为规范 RESTful `/api/v1/...` 与 `/api/v1/admin/...` 资源族，完整新路由清单见[五大业务域 20 叶全景目录](../specs/domain-catalog.md)及各叶 `openapi.yaml`。 |

---

[← 上一篇：六阶段架构演进史与核心 ADR](architecture-evolution.md) · [文档中心](../README.md)
