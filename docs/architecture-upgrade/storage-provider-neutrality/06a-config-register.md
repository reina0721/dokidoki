# 发行配置逐键登记

[专题索引](00-index.md) · [配置迁移与 CLI](06-config-cli.md) · [外部能力](05-provider-boundaries.md)

逐项读取生产 extensions 下的 extension.json。下表 121 行按旧键排序，声明列给出所有消费单元及其清单行号，示例列给出 [backend/.env.example](../../../backend/.env.example) 中赋值或注释赋值的位置。横线表示示例中没有赋值行，即使其他注释曾提及。各组的收益、代价、双读冲突和旧行为见[配置迁移规则](06-config-cli.md)。同名键直接保留现有部署语义。

|键或兼容选择器|选中它的单元及清单行|示例行|裁决与目标输入|
|---|---|---|---|
|`*_EMAIL_SENDER_ADDRESS`|[integrations.smtp.delivery L35](../../../backend/extensions/integrations/smtp/extension.json#L35)|—|重新设计 · `MAIL_FROM_ADDRESS`|
|`ACCOUNTS_BCRYPT_COST`|[domains.accounts.passwords L39](../../../backend/extensions/domains/identity/accounts/extension.json#L39)|66|保持现状 · 同名，密码散列实现|
|`ACCOUNTS_BCRYPT_MAX_IN_FLIGHT`|[domains.accounts.passwords L40](../../../backend/extensions/domains/identity/accounts/extension.json#L40)|67|保持现状 · 同名，密码散列实现|
|`ADMISSION_ALLOWED_ORIGINS`|[platform.webpolicy.admission L68](../../../backend/extensions/platform/webpolicy/extension.json#L68)|62|保持现状 · 同名|
|`ADMISSION_ENFORCE_ORIGIN`|[platform.webpolicy.admission L68](../../../backend/extensions/platform/webpolicy/extension.json#L68)|64|保持现状 · 同名|
|`ADMISSION_LOGIN_POLICY`|[platform.webpolicy.admission L68](../../../backend/extensions/platform/webpolicy/extension.json#L68)|56|保持现状 · 同名|
|`ADMISSION_MAIL_POLICY`|[platform.webpolicy.admission L68](../../../backend/extensions/platform/webpolicy/extension.json#L68)|58|保持现状 · 同名|
|`ADMISSION_REGISTER_POLICY`|[platform.webpolicy.admission L68](../../../backend/extensions/platform/webpolicy/extension.json#L68)|57|保持现状 · 同名|
|`ADMISSION_SIGNING_POLICY`|[platform.webpolicy.admission L68](../../../backend/extensions/platform/webpolicy/extension.json#L68)|59|保持现状 · 同名|
|`ADMISSION_TRUSTED_PROXIES`|[platform.webpolicy.admission L68](../../../backend/extensions/platform/webpolicy/extension.json#L68)|61|保持现状 · 同名|
|`AUDIT_DATABASE`|[system.auditstore.sink L12](../../../backend/extensions/system/auditstore/extension.json#L12)|13|局部重构 · 同名，Mongo 审计接收端|
|`AUDIT_JOURNAL_CAPACITY`|[system.auditstore.sink L17](../../../backend/extensions/system/auditstore/extension.json#L17)|18|局部重构 · 同名，本地账本|
|`AUDIT_JOURNAL_PATH`|[system.auditstore.sink L16](../../../backend/extensions/system/auditstore/extension.json#L16)|17|局部重构 · 同名，本地账本|
|`AUDIT_READER_ROLE`|[system.auditstore.sink L14](../../../backend/extensions/system/auditstore/extension.json#L14)|15|局部重构 · 同名，Mongo 审计接收端|
|`AUDIT_READER_USER`|[system.auditstore.sink L13](../../../backend/extensions/system/auditstore/extension.json#L13)|16|局部重构 · 同名，Mongo 审计接收端|
|`AUDIT_RETENTION_DAYS`|[system.auditstore.sink L15](../../../backend/extensions/system/auditstore/extension.json#L15)|14|局部重构 · 同名，保留策略|
|`AWS_SECRET_ACCESS_KEY`|[integrations.awssecrets.read L13](../../../backend/extensions/integrations/awssecrets/extension.json#L13)|—|保持现状 · 同名，秘密服务的 AWS 认证配置|
|`AWS_SECRET_ACCESS_SECRET`|[integrations.awssecrets.read L14](../../../backend/extensions/integrations/awssecrets/extension.json#L14)|—|保持现状 · 同名，秘密服务的 AWS 认证配置|
|`AWS_SECRET_NAME`|[integrations.awssecrets.read L16](../../../backend/extensions/integrations/awssecrets/extension.json#L16)|—|局部重构 · `SECRET_RESOURCE_BINDINGS`|
|`AWS_SECRET_REGION`|[integrations.awssecrets.read L12](../../../backend/extensions/integrations/awssecrets/extension.json#L12)|—|保持现状 · 同名，秘密服务的 AWS 认证配置|
|`AWS_STAGING_BACKEND_SECRET_ID`|[integrations.awssecrets.read L17](../../../backend/extensions/integrations/awssecrets/extension.json#L17)|118（注释）|局部重构 · `SECRET_RESOURCE_BINDINGS`|
|`CF_IMAGES_ENDPOINT_URL`|[integrations.cfimages.sign L18](../../../backend/extensions/integrations/cfimages/extension.json#L18)|89|局部重构 · `IMAGE_UPLOAD_ENDPOINT`|
|`CF_IMAGES_TOKEN`|[integrations.cfimages.sign L19](../../../backend/extensions/integrations/cfimages/extension.json#L19)|90|局部重构 · `IMAGE_UPLOAD_BEARER_TOKEN`|
|`CF_STREAM_TOKEN`|[integrations.cfstream.create L15](../../../backend/extensions/integrations/cfstream/extension.json#L15)|92|局部重构 · `VIDEO_UPLOAD_BEARER_TOKEN`|
|`CF_STREAM_TUS_ENDPOINT_URL`|[integrations.cfstream.create L14](../../../backend/extensions/integrations/cfstream/extension.json#L14)|91|局部重构 · `VIDEO_UPLOAD_ENDPOINT`|
|`CORS_ALLOWED_ORIGINS`|[platform.webpolicy L20](../../../backend/extensions/platform/webpolicy/extension.json#L20)|51|保持现状 · 同名|
|`DEPENDENCY_AWSSECRETS_POLICY`|[integrations.awssecrets.read L19](../../../backend/extensions/integrations/awssecrets/extension.json#L19)|—|保持现状 · `SECRET_READ_DEPENDENCY_POLICY`|
|`DEPENDENCY_CFIMAGES_POLICY`|[integrations.cfimages.sign L17](../../../backend/extensions/integrations/cfimages/extension.json#L17)|—|保持现状 · `IMAGE_SIGNING_DEPENDENCY_POLICY`|
|`DEPENDENCY_CFSTREAM_POLICY`|[integrations.cfstream.create L13](../../../backend/extensions/integrations/cfstream/extension.json#L13)|—|保持现状 · `VIDEO_UPLOAD_DEPENDENCY_POLICY`|
|`DEPENDENCY_ELASTICVIDEO_POLICY`|[integrations.elasticvideo.index L13](../../../backend/extensions/integrations/elasticvideo/extension.json#L13)|—|保持现状 · `VIDEO_INDEX_DEPENDENCY_POLICY`|
|`DEPENDENCY_SMTP_POLICY`|[integrations.smtp.delivery L29](../../../backend/extensions/integrations/smtp/extension.json#L29)|—|保持现状 · `EMAIL_DELIVERY_DEPENDENCY_POLICY`|
|`DOKIDOKI_EMAIL_SENDER_ADDRESS`|[integrations.smtp.delivery L34](../../../backend/extensions/integrations/smtp/extension.json#L34)|78|重新设计 · `MAIL_FROM_ADDRESS`|
|`ELASTICSEARCH_ADMIN_PASSWORD`|[integrations.elasticvideo.index L16](../../../backend/extensions/integrations/elasticvideo/extension.json#L16)|97|局部重构 · `VIDEO_SEARCH_SHARED_PASSWORD`|
|`ELASTICSEARCH_ADMIN_USERNAME`|[integrations.elasticvideo.index L15](../../../backend/extensions/integrations/elasticvideo/extension.json#L15)|96|局部重构 · `VIDEO_SEARCH_SHARED_USER`|
|`ELASTICSEARCH_CLUSTER_HOST`|[integrations.elasticvideo.index L14](../../../backend/extensions/integrations/elasticvideo/extension.json#L14)|95|局部重构 · `VIDEO_SEARCH_ENDPOINTS`|
|`ELASTICSEARCH_READ_PASSWORD`|[integrations.elasticvideo.index L19](../../../backend/extensions/integrations/elasticvideo/extension.json#L19)|100|局部重构 · `VIDEO_SEARCH_READ_PASSWORD`|
|`ELASTICSEARCH_READ_USERNAME`|[integrations.elasticvideo.index L18](../../../backend/extensions/integrations/elasticvideo/extension.json#L18)|99|局部重构 · `VIDEO_SEARCH_READ_USER`|
|`ELASTICSEARCH_VIDEO_INDEX`|[integrations.elasticvideo.index L17](../../../backend/extensions/integrations/elasticvideo/extension.json#L17)|114|局部重构 · `VIDEO_SEARCH_TARGET`|
|`ELASTICSEARCH_WRITE_PASSWORD`|[integrations.elasticvideo.index L21](../../../backend/extensions/integrations/elasticvideo/extension.json#L21)|102|局部重构 · `VIDEO_SEARCH_WRITE_PASSWORD`|
|`ELASTICSEARCH_WRITE_USERNAME`|[integrations.elasticvideo.index L20](../../../backend/extensions/integrations/elasticvideo/extension.json#L20)|101|局部重构 · `VIDEO_SEARCH_WRITE_USER`|
|`EMAIL_DELIVERY_DEPENDENCY_POLICY`|[integrations.smtp.delivery L28](../../../backend/extensions/integrations/smtp/extension.json#L28)|42（注释）|保持现状 · 同名|
|`GENERAL_2FA_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS`|[domains.verification.runtime L52](../../../backend/extensions/domains/identity/verification/extension.json#L52)|—|保持现状 · 同名|
|`GENERAL_2FA_EMAIL_VERIFICATION_CODE_DAILY_MAX_CREATE_ATTEMPTS`|[domains.verification.runtime L50](../../../backend/extensions/domains/identity/verification/extension.json#L50)|—|保持现状 · 同名|
|`GENERAL_2FA_EMAIL_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS`|[domains.verification.runtime L51](../../../backend/extensions/domains/identity/verification/extension.json#L51)|—|保持现状 · 同名|
|`GENERAL_2FA_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS`|[domains.verification.retention L19](../../../backend/extensions/domains/identity/verification/extension.json#L19)、[domains.verification.runtime L53](../../../backend/extensions/domains/identity/verification/extension.json#L53)|—|保持现状 · 同名|
|`GENERAL_2FA_TOTP_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS`|[domains.verification.runtime L54](../../../backend/extensions/domains/identity/verification/extension.json#L54)|—|保持现状 · 同名|
|`GENERAL_2FA_TOTP_VERIFICATION_CODE_MAX_VERIFIER_COOLINGDOWN_MILLISECONDS`|[domains.verification.runtime L57](../../../backend/extensions/domains/identity/verification/extension.json#L57)|—|保持现状 · 同名|
|`GENERAL_EMAIL_VERIFICATION_CODE_COOLINGDOWN_SECONDS`|[domains.verification.runtime L48](../../../backend/extensions/domains/identity/verification/extension.json#L48)|—|保持现状 · 同名|
|`GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_CREATE_ATTEMPTS`|[domains.verification.runtime L46](../../../backend/extensions/domains/identity/verification/extension.json#L46)|—|保持现状 · 同名|
|`GENERAL_EMAIL_VERIFICATION_CODE_DAILY_MAX_VERIFIER_ATTEMPTS`|[domains.verification.runtime L47](../../../backend/extensions/domains/identity/verification/extension.json#L47)|—|保持现状 · 同名|
|`GENERAL_EMAIL_VERIFICATION_CODE_TIMEOUT_MILLISECONDS`|[domains.verification.retention L18](../../../backend/extensions/domains/identity/verification/extension.json#L18)、[domains.verification.runtime L49](../../../backend/extensions/domains/identity/verification/extension.json#L49)|—|保持现状 · 同名|
|`HISTORY_WATCH_MODE`|[domains.history.watch L71](../../../backend/extensions/domains/library/history/extension.json#L71)|108（注释）|保持现状 · 同名|
|`IMAGE_SIGNING_DEPENDENCY_POLICY`|[integrations.cfimages.sign L16](../../../backend/extensions/integrations/cfimages/extension.json#L16)|38（注释）|保持现状 · 同名|
|`LOG_CONTROL_CLIENT_CA`|[system.http.log-control L90](../../../backend/extensions/system/http/extension.json#L90)|24|保持现状 · 同名|
|`LOG_CONTROL_LISTEN`|[system.http.log-control L87](../../../backend/extensions/system/http/extension.json#L87)|21|保持现状 · 同名|
|`LOG_CONTROL_SERVER_CERT`|[system.http.log-control L88](../../../backend/extensions/system/http/extension.json#L88)|22|保持现状 · 同名|
|`LOG_CONTROL_SERVER_KEY`|[system.http.log-control L89](../../../backend/extensions/system/http/extension.json#L89)|23|保持现状 · 同名|
|`LOG_LEVEL`|[system.telemetry.logger L12](../../../backend/extensions/system/telemetry/extension.json#L12)|9|保持现状 · 同名|
|`MONGODB_CLUSTER_HOST`|[system.mongo.pool L61](../../../backend/extensions/system/mongo/extension.json#L61)|—|保持现状 · 同名，Mongo 驱动宿主|
|`MONGODB_MAX_POOL_SIZE`|[system.mongo.pool L62](../../../backend/extensions/system/mongo/extension.json#L62)|47|保持现状 · 同名，Mongo 驱动宿主|
|`MONGODB_NAME`|[system.mongo.pool L63](../../../backend/extensions/system/mongo/extension.json#L63)|45|保持现状 · 同名，Mongo 驱动宿主|
|`MONGODB_PASSWORD`|[system.mongo.pool L64](../../../backend/extensions/system/mongo/extension.json#L64)|—|保持现状 · 同名，Mongo 驱动宿主|
|`MONGODB_PROTOCOL`|[system.mongo.pool L65](../../../backend/extensions/system/mongo/extension.json#L65)|—|保持现状 · 同名，Mongo 驱动宿主|
|`MONGODB_TIMEOUT`|[system.mongo.pool L66](../../../backend/extensions/system/mongo/extension.json#L66)|48|保持现状 · 同名，Mongo 驱动宿主|
|`MONGODB_TLS_CA_BASE64`|[system.mongo.pool L67](../../../backend/extensions/system/mongo/extension.json#L67)|—|保持现状 · 同名，Mongo 驱动宿主|
|`MONGODB_TLS_CERT_BASE64`|[system.mongo.pool L68](../../../backend/extensions/system/mongo/extension.json#L68)|—|保持现状 · 同名，Mongo 驱动宿主|
|`MONGODB_TLS_KEY_BASE64`|[system.mongo.pool L69](../../../backend/extensions/system/mongo/extension.json#L69)|—|保持现状 · 同名，Mongo 驱动宿主|
|`MONGODB_URI`|[system.mongo.pool L70](../../../backend/extensions/system/mongo/extension.json#L70)|46|保持现状 · 同名，Mongo 驱动宿主|
|`MONGODB_USERNAME`|[system.mongo.pool L71](../../../backend/extensions/system/mongo/extension.json#L71)|—|保持现状 · 同名，Mongo 驱动宿主|
|`MONGO_MAINTENANCE_MODE`|[system.mongomaintenance.run L44](../../../backend/extensions/system/mongomaintenance/extension.json#L44)|—|局部重构 · `MAINTENANCE_MODE`|
|`MONGO_MAINTENANCE_REPAIR`|[system.mongomaintenance.run L45](../../../backend/extensions/system/mongomaintenance/extension.json#L45)|—|局部重构 · `MAINTENANCE_REPAIR`|
|`MONGO_MAINTENANCE_REPORT`|[system.mongomaintenance.run L46](../../../backend/extensions/system/mongomaintenance/extension.json#L46)|—|局部重构 · `MAINTENANCE_REPORT`|
|`OUTBOUND_HTTP_CONNECTIONS_PER_HOST`|[system.outboundhttp.client L37](../../../backend/extensions/system/outboundhttp/extension.json#L37)|—|保持现状 · 同名|
|`OUTBOUND_HTTP_DIAL_TIMEOUT`|[system.outboundhttp.client L38](../../../backend/extensions/system/outboundhttp/extension.json#L38)|—|保持现状 · 同名|
|`OUTBOUND_HTTP_HEADER_TIMEOUT`|[system.outboundhttp.client L39](../../../backend/extensions/system/outboundhttp/extension.json#L39)|—|保持现状 · 同名|
|`OUTBOUND_HTTP_IDLE_CONNECTIONS`|[system.outboundhttp.client L35](../../../backend/extensions/system/outboundhttp/extension.json#L35)|—|保持现状 · 同名|
|`OUTBOUND_HTTP_IDLE_PER_HOST`|[system.outboundhttp.client L36](../../../backend/extensions/system/outboundhttp/extension.json#L36)|—|保持现状 · 同名|
|`PROBES_REQUIRE_HOST_READY`|[domains.probes.http L18](../../../backend/extensions/domains/site/probes/extension.json#L18)|8|保持现状 · 同名|
|`SECRET_READ_DEPENDENCY_POLICY`|[integrations.awssecrets.read L18](../../../backend/extensions/integrations/awssecrets/extension.json#L18)|41（注释）|保持现状 · 同名|
|`SERVER_ENV`|[domains.stagingsecrets.http L18](../../../backend/extensions/domains/site/stagingsecrets/extension.json#L18)、[integrations.awssecrets.read L15](../../../backend/extensions/integrations/awssecrets/extension.json#L15)、[platform.sessionguard.cookies L68](../../../backend/extensions/platform/sessionguard/extension.json#L68)、[platform.webpolicy L18](../../../backend/extensions/platform/webpolicy/extension.json#L18)、[system.http.accept L12](../../../backend/extensions/system/http/extension.json#L12)|3|保持现状 · 同名|
|`SERVER_HOST`|[system.http.accept L13](../../../backend/extensions/system/http/extension.json#L13)|4|保持现状 · 同名|
|`SERVER_PORT`|[system.http.accept L14](../../../backend/extensions/system/http/extension.json#L14)|5|保持现状 · 同名|
|`SERVER_ROOT_URL`|[platform.sessionguard.cookies L69](../../../backend/extensions/platform/sessionguard/extension.json#L69)、[platform.webpolicy L19](../../../backend/extensions/platform/webpolicy/extension.json#L19)|52|保持现状 · 同名|
|`SERVER_TLS_MODE`|[system.http.accept L15](../../../backend/extensions/system/http/extension.json#L15)|6|保持现状 · 同名|
|`SMTP_ENDPOINT`|[integrations.smtp.delivery L30](../../../backend/extensions/integrations/smtp/extension.json#L30)|74|保持现状 · 同名，SMTP 传输设置|
|`SMTP_PASSWORD`|[integrations.smtp.delivery L33](../../../backend/extensions/integrations/smtp/extension.json#L33)|77|保持现状 · 同名，SMTP 传输设置|
|`SMTP_PORT`|[integrations.smtp.delivery L31](../../../backend/extensions/integrations/smtp/extension.json#L31)|75|保持现状 · 同名，SMTP 传输设置|
|`SMTP_USER_NAME`|[integrations.smtp.delivery L32](../../../backend/extensions/integrations/smtp/extension.json#L32)|76|保持现状 · 同名，SMTP 传输设置|
|`SSL_CERT`|[system.http.accept L16](../../../backend/extensions/system/http/extension.json#L16)|—|保持现状 · 同名|
|`SSL_KEY`|[system.http.accept L17](../../../backend/extensions/system/http/extension.json#L17)|—|保持现状 · 同名|
|`TAG_SEARCH_QUERY_TIMEOUT`|[domains.tags.repository L145](../../../backend/extensions/domains/video/tags/extension.json#L145)|70|保持现状 · 同名|
|`TELEMETRY_METRICS_LISTEN`|[system.http.metrics L64](../../../backend/extensions/system/http/extension.json#L64)|27|保持现状 · 同名|
|`TELEMETRY_TRACE_ORIGINS`|[system.observability.runtime L15](../../../backend/extensions/system/observability/extension.json#L15)|32|保持现状 · 同名|
|`TELEMETRY_TRACE_SAMPLE_RATIO`|[system.observability.runtime L13](../../../backend/extensions/system/observability/extension.json#L13)|30|保持现状 · 同名|
|`TELEMETRY_TRUSTED_PEERS`|[system.observability.runtime L14](../../../backend/extensions/system/observability/extension.json#L14)|31|保持现状 · 同名|
|`TELEMETRY_ZIPKIN_URL`|[system.observability.runtime L12](../../../backend/extensions/system/observability/extension.json#L12)|28|保持现状 · 同名，Zipkin exporter|
|`TOTP_ADDITIONAL_WINDOWS`|[domains.verification.runtime L55](../../../backend/extensions/domains/identity/verification/extension.json#L55)|—|保持现状 · 同名|
|`TOTP_MAX_ADDITIONAL_WINDOWS`|[domains.verification.runtime L56](../../../backend/extensions/domains/identity/verification/extension.json#L56)|86（注释）|保持现状 · 同名|
|`VALIDATION_DTO_OBSERVE_BUDGET`|[platform.validation.dto L17](../../../backend/extensions/platform/validation/extension.json#L17)|69|保持现状 · 同名|
|`VERIFICATION_DELIVERY_ACTION`|[domains.verification.delivery-ops L333](../../../backend/extensions/domains/identity/verification/extension.json#L333)|—|保持现状 · 同名|
|`VERIFICATION_DELIVERY_BEFORE`|[domains.verification.delivery-ops L334](../../../backend/extensions/domains/identity/verification/extension.json#L334)|—|保持现状 · 同名|
|`VERIFICATION_DELIVERY_ID`|[domains.verification.delivery-ops L335](../../../backend/extensions/domains/identity/verification/extension.json#L335)|—|保持现状 · 同名|
|`VERIFICATION_DELIVERY_REVISION`|[domains.verification.delivery-ops L336](../../../backend/extensions/domains/identity/verification/extension.json#L336)|—|保持现状 · 同名|
|`VERIFICATION_MAIL_EXPIRY_COPY`|[domains.verification.mail L149](../../../backend/extensions/domains/identity/verification/extension.json#L149)|82|保持现状 · 同名|
|`VIDEO_DETAIL_MODE`|[domains.videos.read L110](../../../backend/extensions/domains/video/videos/extension.json#L110)|104（注释）|保持现状 · 同名|
|`VIDEO_DETAIL_PERCENT`|[domains.videos.read L112](../../../backend/extensions/domains/video/videos/extension.json#L112)|106（注释）|保持现状 · 同名|
|`VIDEO_DETAIL_WRITER_EPOCH`|[domains.videos.read L111](../../../backend/extensions/domains/video/videos/extension.json#L111)|105（注释）|保持现状 · 同名|
|`VIDEO_INDEX_DEPENDENCY_POLICY`|[integrations.elasticvideo.index L12](../../../backend/extensions/integrations/elasticvideo/extension.json#L12)|40（注释）|保持现状 · 同名|
|`VIDEO_INDEX_REPAIR_ACTION`|[domains.videos.index-ops L489](../../../backend/extensions/domains/video/videos/extension.json#L489)|—|保持现状 · 同名|
|`VIDEO_INDEX_REPAIR_ATTEMPT_TIMEOUT`|[domains.videos.index-worker L448](../../../backend/extensions/domains/video/videos/extension.json#L448)|—|保持现状 · 同名|
|`VIDEO_INDEX_REPAIR_BACKOFF`|[domains.videos.index-intents L384](../../../backend/extensions/domains/video/videos/extension.json#L384)|—|保持现状 · 同名|
|`VIDEO_INDEX_REPAIR_HOLD`|[domains.videos.index-intents L382](../../../backend/extensions/domains/video/videos/extension.json#L382)|—|保持现状 · 同名|
|`VIDEO_INDEX_REPAIR_ID`|[domains.videos.index-ops L490](../../../backend/extensions/domains/video/videos/extension.json#L490)|—|保持现状 · 同名|
|`VIDEO_INDEX_REPAIR_INVENTORY_INTERVAL`|[domains.videos.index-worker L449](../../../backend/extensions/domains/video/videos/extension.json#L449)|—|保持现状 · 同名|
|`VIDEO_INDEX_REPAIR_LEASE`|[domains.videos.index-intents L383](../../../backend/extensions/domains/video/videos/extension.json#L383)|—|保持现状 · 同名|
|`VIDEO_INDEX_REPAIR_MAX_ATTEMPTS`|[domains.videos.index-intents L386](../../../backend/extensions/domains/video/videos/extension.json#L386)|—|保持现状 · 同名|
|`VIDEO_INDEX_REPAIR_MAX_BACKOFF`|[domains.videos.index-intents L385](../../../backend/extensions/domains/video/videos/extension.json#L385)|—|保持现状 · 同名|
|`VIDEO_INDEX_REPAIR_POLL`|[domains.videos.index-worker L447](../../../backend/extensions/domains/video/videos/extension.json#L447)|—|保持现状 · 同名|
|`VIDEO_UPLOAD_DEPENDENCY_POLICY`|[integrations.cfstream.create L12](../../../backend/extensions/integrations/cfstream/extension.json#L12)|39（注释）|保持现状 · 同名|
|`WEBPOLICY_LIST_ACTIVE`|[platform.webpolicy.json L76](../../../backend/extensions/platform/webpolicy/extension.json#L76)|—|保持现状 · 同名|
|`WEBPOLICY_LIST_WAITING`|[platform.webpolicy.json L76](../../../backend/extensions/platform/webpolicy/extension.json#L76)|—|保持现状 · 同名|
