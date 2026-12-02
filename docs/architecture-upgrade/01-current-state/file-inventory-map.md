# 旧目录和文件的清退总账

**上一轮迁移前基线。** 文中“当前”、旧目录和 P0–P6 均以当时快照为准，供回查迁移责任与行为。现行实现见 [现行所有者导航](../README.md) · [退役目录守卫](../../../backend/tests/arch/imports_test.go)。

[总览](../README.md) · [身份与权限 46 项](identity-files.md) · [社区 30 项](community-files.md) · [视频 36 项](video-files.md) · [执行顺序](../06-migration-and-acceptance/phased-roadmap.md)

本页 70 项加三张域表，共 **182 个**当前项目文件。含 157 份 Go 源文件（其中 51 份测试）及 25 个资源、工程和文档文件。基线覆盖未跟踪源码、点文件、模板、语言包和 tests，不以父仓库的 git ls-files 判断完整性。行首是原路径；目标路径以 `backend` 为产品根，`system/、platform/、domains/、integrations/` 均位于 `backend/extensions/`。混合旧文件按职责切出后，空文件在最后一项迁走时清退。子目录推导自下表及三份领域表。

## 目录归属

| 当前路径 | 目标与处理 |
|---|---|
| `.`、`backend`、`docs` | 工程根、产品 module 与文档保留，研究在 docs/architecture-upgrade 独立组织。 |
| `backend/cmd`、`backend/cmd/server`、`backend/tools` | 保留交付入口与构建工具，发现器另建私有扫描/校验/输出子包。 |
| `backend/internal`、`backend/internal/platform` | 现有横向祖目录分阶段腾空，最后清退。目标可见的只有 kernel、contracts、extensions 与薄装配。 |
| `internal/app`、`internal/features` | 产品发行/生成装配与各 owner 薄入口；产品 golden 独立于内核。 |
| `internal/config`、`internal/middleware` | dotenv/env 与各 owner 私有段分开，权限/Cookie、HTTP 横切、配置加载有不同生命周期。 |
| `internal/handler`、`internal/model`、`internal/repo`、`internal/service` | 按域拆至自有 internal；跨域公开 API 与技术适配有显式所有人。见三份域表与本页的 handler 通用部分。 |
| `internal/i18n`、`internal/i18n/locales` | 随 verification 的 mailcopy embed 私有资源移动。 |
| `internal/platform/{host,httpapi,httpserver,mongostore,operation}` | 分别按本页拆入内核与装配、传输契约、HTTP、Mongo、operation，不保留 platform 通配工具包。 |
| `internal/testutil` | 共享测试设施保留于 tests/support，领域 fake 限于各域。 |

## 非业务文件与共享文件逐项

| 当前文件 | 清退/调整阶段 | 目标目录或文件 | 判定与保留行为 |
|---|---|---|---|
| `AGENTS.md` | 保留 | `AGENTS.md` | 项目工作区和参考树约定。 |
| `backend/.dockerignore` | 保留 | `backend/.dockerignore` | 隔离缓存/产物，包含未来编译所需生成源码和嵌套模块。 |
| `backend/.env.example` | P2–P5 | `backend/.env.example` | 继续作为完整发行部署样本；原 env 名/默认值逐项对应配置 owner。 |
| `backend/.gitignore` | 保留 | `backend/.gitignore` | 区分临时数据与受版本控制的生成 Go。 |
| `backend/cmd/server/main.go` | P6 | `backend/cmd/server/main.go` | 入口路径保留，仅选 serverfull、信号和退出码，预算来自当前 profile。 |
| `backend/Dockerfile` | P1–P6 | `backend/Dockerfile` | 分层复制嵌套 module，复用原镜像交付/TLS/架构约定。 |
| `backend/go.mod` | P1–P6 | `backend/go.mod、backend/{kernel,contracts}/go.mod` | 保留产品 module path；分离版本与依赖闭包，P6 退 Fx。 |
| `backend/go.sum` | P1–P6 | `backend/go.sum、按实际依赖产生的子模块校验记录` | 随所属 module 更新，空标准库 module 无需制造 go.sum。 |
| `backend/internal/app/app_test.go` | P6 | `tests/compat/{reverse_http,operation,mail_registration}_test.go、tests/arch/composition_test.go` | 启动前缺项、逆序装配、真实 HTTP 贯通事务与邮件、基准各自对位。 |
| `backend/internal/app/app.go` | P6 | `extensions/assemble/{plan,bind,start}.go、catalog/serverfull/catalog_gen.go` | 按 P2–P5 消减旧 Fx 选件；原 full checks 移入产品 profile 与契约测试，最终退出临时装配。 |
| `backend/internal/app/inventory.go` | P6 | `tests/compat/{route_inventory,setup_order}_test.go、extensions/catalog/serverfull/profile.json` | 保留行为底账，域声明分回叶子。 |
| `backend/internal/config/config_test.go` | P6 | `system/config/internal/source/load_test.go、system/{http,mongo}/internal/config_test.go、platform/webpolicy/internal/cors/origin_test.go` | 按配置责任迁移表驱动异常、Windows 优先级及默认组合。 |
| `backend/internal/config/config.go` | P6 | `system/config/internal/source/{dotenv,environment}.go；system/http/internal/tls/config.go、system/mongo/internal/pool/config.go；各集成 internal/config.go` | 根域、origin、Mongo、日志和外部 API 字段各落所属扩展；旧汇总等最后依赖切完清退。 |
| `backend/internal/config/user_test.go` | P3 | `domains/identity/verification/internal/limits_test.go、integrations/smtp/internal/settings_test.go` | 逐项校验环境前缀与单位。 |
| `backend/internal/config/user.go` | P3 | `domains/identity/verification/internal/limits.go、integrations/smtp/internal/settings.go` | 分离验证码单位与默认值、SMTP 发件人兼容。 |
| `backend/internal/features/assets.go` | P5 | `integrations/{smtp,cfimages,cfstream,elasticvideo}/extension.go、system/outboundhttp/extension.go` | 原 outbound fx.Out 所有者、三个签名视图和读写索引视图分布注册。 |
| `backend/internal/features/community.go` | P4 | `domains/library/{history,favorites}/extension.go、domains/community/{blocking,relationships,feed,feedgroups}/extension.go` | 拆开 LibraryStore 与两个入口，共用权限只走注入。 |
| `backend/internal/features/public.go` | P2 | `domains/site/{greeting,probes}/extension.go` | 将探针检查集合按 ID 执行，保留 Hello 与显式 HEAD。 |
| `backend/internal/features/storage.go` | P6 | `system/mongo/api/setup.go、extensions/assemble/bind.go` | setup group、Deferred/onDB 在 P2 起逐步替换，P5 后无引用才删。 |
| `backend/internal/features/users_test.go` | P3 | `tests/arch/identity_replacement_test.go` | 外置身份和证明供给者替换的集成测试保留。 |
| `backend/internal/features/users.go` | P3 | `domains/identity/{accounts,invitations,verification,profiles,avatars,rbac}/extension.go、domains/site/stagingsecrets/extension.go、integrations/awssecrets/extension.go、platform/sessionguard/extension.go` | BindIdentity、BindVerification 保持实例内共享，移除把用户模块都聚在同一文件的工厂。 |
| `backend/internal/features/videos.go` | P5 | `domains/video/{videos,tags,votes,comments,danmaku}/extension.go` | 拆 discussion-store 注入与 video 三组公开路由。 |
| `backend/internal/handler/fixtures_test.go` | P6 | `tests/compat/fixtures/{server,auth}.go、各域的 internal/http/fixtures_test.go` | 仅测试代码的 NewServer 及 register* 帮手拆分，消灭绕过 catalog 的第二组装配。 |
| `backend/internal/handler/integration_test.go` | P6 | `tests/compat/http_mongo_test.go` | TestBatchHTTPMongo 由真实 profile 驱动，保留临时副本集数据。 |
| `backend/internal/handler/json_test.go` | P2 | `platform/webpolicy/internal/codec/decode_test.go、tests/compat/json_errors_test.go` | 保留无正文、类型错误、字节边界、尾随内容和缓存差异。 |
| `backend/internal/handler/json.go` | P2 | `platform/webpolicy/api/body.go、platform/webpolicy/internal/codec/{decode,write}.go、各域 internal/http/reject.go` | 解码/大小及头策略归横切，带 message/success 的拒绝响应留产品域。 |
| `backend/internal/handler/routes_test.go` | P6 | `tests/compat/route_inventory_test.go` | 重复路由与中间件顺序断言移入 HTTP 宿主测试，full 同时验证产品清单。 |
| `backend/internal/handler/routes.go` | P6 | `各域的 internal/http/routes.go 与 extension.go、tests/compat/route_inventory_test.go` | 20 个 owner 逐阶段下放；保留原操作 ID 必要时由每个 route 声明 legacy owner。 |
| `backend/internal/handler/server_test.go` | P2 | `system/http/internal/negotiation/methods_test.go、domains/site/{greeting,probes}/internal/http_test.go、tests/compat/server_test.go` | 依方法、头、跨模块输出分派断言。 |
| `backend/internal/handler/server.go` | P2 | `system/http/internal/{router/build,negotiation/methods}.go、domains/site/{greeting,probes}/internal/http.go` | 记录路由、方法协商与两个产品响应分开。临时未迁移域使用同一宿主贡献口。 |
| `backend/internal/i18n/email_test.go` | P3 | `domains/identity/verification/internal/mailcopy/render_test.go` | 保留各个 locale、模板和主题。 |
| `backend/internal/i18n/email.go` | P3 | `domains/identity/verification/internal/mailcopy/{embed,locale,render}.go` | 验证 embed 内容、场景与 fallback；每实例启动检查。 |
| `backend/internal/i18n/locales/en.json` | P3 | `domains/identity/verification/internal/mailcopy/locales/en.json` | 字节原样随 embed 迁移；启动校验每种场景。 |
| `backend/internal/i18n/locales/fr.json` | P3 | `domains/identity/verification/internal/mailcopy/locales/fr.json` | 字节原样随 embed 迁移；启动校验每种场景。 |
| `backend/internal/i18n/locales/id.json` | P3 | `domains/identity/verification/internal/mailcopy/locales/id.json` | 字节原样随 embed 迁移；启动校验每种场景。 |
| `backend/internal/i18n/locales/ja.json` | P3 | `domains/identity/verification/internal/mailcopy/locales/ja.json` | 字节原样随 embed 迁移；启动校验每种场景。 |
| `backend/internal/i18n/locales/ko.json` | P3 | `domains/identity/verification/internal/mailcopy/locales/ko.json` | 字节原样随 embed 迁移；启动校验每种场景。 |
| `backend/internal/i18n/locales/vi.json` | P3 | `domains/identity/verification/internal/mailcopy/locales/vi.json` | 字节原样随 embed 迁移；启动校验每种场景。 |
| `backend/internal/i18n/locales/yue.json` | P3 | `domains/identity/verification/internal/mailcopy/locales/yue.json` | 字节原样随 embed 迁移；启动校验每种场景。 |
| `backend/internal/i18n/locales/zh-Hans-CN.json` | P3 | `domains/identity/verification/internal/mailcopy/locales/zh-Hans-CN.json` | 字节原样随 embed 迁移；启动校验每种场景。 |
| `backend/internal/i18n/locales/zh-Hant-TW.json` | P3 | `domains/identity/verification/internal/mailcopy/locales/zh-Hant-TW.json` | 字节原样随 embed 迁移；启动校验每种场景。 |
| `backend/internal/i18n/verification.html` | P3 | `domains/identity/verification/internal/mailcopy/verification.html` | 字节原样随 embed 迁移；启动校验每种场景。 |
| `backend/internal/middleware/auth_cookies.go` | P3 | `platform/sessionguard/internal/cookie/{read,policy}.go` | 五项产品 Cookie 规则只在平台扩展，跨域靠公开窄视图。 |
| `backend/internal/middleware/auth_test.go` | P3 | `platform/sessionguard/internal/{guard/guard,cookie/policy}_test.go` | 路径拒绝、cookie 属性和重复值用例同步切换。 |
| `backend/internal/middleware/auth.go` | P3 | `platform/sessionguard/internal/guard/{permit,prepare}.go、domains/identity/rbac/internal/decision.go` | 按路径与会话分开接口，保留先后、目标权限和拒绝内容。 |
| `backend/internal/middleware/http_test.go` | P2 | `platform/webpolicy/internal/{access/log,recover/handler,cors/policy}_test.go` | 验证预检、脱敏、指标、writer 能力。 |
| `backend/internal/middleware/http.go` | P2 | `platform/webpolicy/internal/{access/log,recover/handler,cors/policy}.go` | 五层合成顺序由贡献，HEAD/timeout 使用现有中间件；CORS 细节保留。 |
| `backend/internal/platform/host/boundary_test.go` | P6 | `tests/arch/{imports,composition,thin_entry}_test.go` | 原规则只限制部分 Fx API，升级为完整传递依赖守卫。 |
| `backend/internal/platform/host/host_test.go` | P6 | `kernel/host/{state,rollback,drain}_test.go、kernel/graph/sort_test.go` | 独立实例、取消、panic、超时和逆序释放。 |
| `backend/internal/platform/host/host.go` | P6 | `kernel/host/{app,state,resources,supervisor,drain}.go、kernel/graph/{sort,cycle}.go、extensions/assemble/plan.go` | P1 提炼独立内核，过渡宿主仅包装剩余旧图，P6 删 Fx 适配。 |
| `backend/internal/platform/httpapi/extensions.go` | P6 | `contracts/transport/{route,middleware,probe}.go、system/http/internal/router/bind.go、extensions/assemble/bind.go` | Fx Inputs/Readiness/Feature 临时翻译；RouteSet.Register 移入宿主，Bound 保留原操作身份。 |
| `backend/internal/platform/httpapi/router_test.go` | P2 | `system/http/internal/router/{build,conflict}_test.go` | 保留扩展方法、冲突归责及无覆盖。 |
| `backend/internal/platform/httpapi/router.go` | P2 | `system/http/internal/router/{build,conflict}.go` | 声明前后两遍冲突检查，含 chi 参数别名。 |
| `backend/internal/platform/httpserver/localhost.go` | P2 | `system/http/internal/tls/localhost.go` | 保留开发自签、名称、地址和时效。 |
| `backend/internal/platform/httpserver/server_test.go` | P2 | `system/http/internal/{listener/server,listener/drain,tls/validate}_test.go` | 真实端口、异常 Serve 与强制关停验收。 |
| `backend/internal/platform/httpserver/server.go` | P2 | `system/http/internal/{listener/server,listener/drain,listener/requests,tls/validate}.go` | 真正 Listen、ServeTLS 与请求跟踪由同一 owner 排空。 |
| `backend/internal/platform/mongostore/client.go` | P2 | `system/mongo/internal/pool/{config,client}.go` | secondaryPreferred、pool 和 TLS 保留。 |
| `backend/internal/platform/mongostore/store_test.go` | P2 | `system/mongo/internal/{pool/state,setup/run}_test.go` | 部分失败、重复 setup 与无泄漏回滚。 |
| `backend/internal/platform/mongostore/store.go` | P2 | `system/mongo/internal/{pool/state,setup/run}.go` | 锁保护、发布/撤回、失败断开、setup 排序及冲突。 |
| `backend/internal/platform/operation/context_test.go` | P1 | `kernel/operation/context_test.go` | 检验值拷贝与派生上下文继承。 |
| `backend/internal/platform/operation/context.go` | P1 | `kernel/operation/{info,context}.go` | 不可变标识与私有 contextKey；P1 同批改掉全部旧 import（含测试），只留下内核中的同一类型身份。 |
| `backend/internal/testutil/mongo.go` | P6 | `tests/support/mongotest/database.go` | 只供测试；唯一临时 DB，注入 URI，清理 Drop/Disconnect，缺副本集时不得将 Skip 算通过。 |
| `backend/Makefile` | P1–P6 | `backend/Makefile` | 保留既有入口和 Task 转发。 |
| `backend/Taskfile.yml` | P1–P6 | `backend/Taskfile.yml` | 扩展独立模块和发行检查，保留现有构建/缓存路径。 |
| `backend/tools/go.env` | P1 | `backend/tools/go.env` | 独立验证 GOWORK=off，产品联调显式使用项目缓存区工作区；各自继承项目缓存与临时目录。 |
| `backend/tools/go.ps1` | P1 | `backend/tools/go.ps1` | 延续本地 Task 获取、Go 参数原样及项目缓存设置。 |
| `docs/architecture-upgrade-plan.md` | 保留 | `docs/architecture-upgrade-plan.md` | 旧方案历史基线，新的评审入口在本目录。 |
| `docs/distill-spec.md` | 保留 | `docs/distill-spec.md` | 接口/字段权威对照；将来只更新移动后的测试链接。 |
| `docs/wheel-replace-plan.md` | 保留 | `docs/wheel-replace-plan.md` | 历史依赖替换研究。 |
| `README.md` | 保留 | `README.md` | 服务使用入口；后续实现完成时修正目录说明。 |

## 保留在原位的参考源码与非源文件

`.references/AGENTS.md` 原位保留。三棵参考源码以提交树为逐路径身份映射：对提交 `G` 中 **每一个** 路径 `p`，旧 `.references/<树>/p` → 同一条 `.references/<树>/p`，动作始终为“完整保留，只读”。等价的可复核清单是分别在树中执行 `git ls-tree -r --name-only HEAD`。backend `5eb7371dd142b4b3e8983af2b5078d11c99e0707` 126 项；web `f837adbfc75b0575f3b504acfe2a306b4ab973ea` 810 项；console `41dbf67969dc85131e26716a39f69cc19ebba9aa` 59 项。共 995 项，无迁入 Go 扩展的代码。父仓库及各参考树的 `.git/**` 全部保留为版本控制元数据。

`backend/dist/{dokidoki-linux-amd64,dokidoki-linux-arm64,dokidoki.oci.tar}` 三件发布产物原位保留，不作为扩展源码或本轮测试结果。`backend/.cache/**` 统一映射为原位临时数据；盘点快照 22856 项，含历史工具/模块缓存、数据库测试工件和日志。该树的每个文件都受同一规则约束，包含其中的 .go 示例或下载模块。顶层分组如下，计数随工具运行可变化。

`architecture-20261201-141732` (1842)、`batch2-mongo` (345)、`batch2-server.exe` (1)、`batch2-test.jsonl` (1)、`batch3-test.jsonl` (1)、`bench-after.json` (1)、`bench-before.json` (1)、`bind-after.log` (1)、`bind-before.log` (1)、`build` (3324)、`config` (1)、`drop-smoke.go` (1)、`elf-smoke` (155)、`final-test.jsonl` (1)、`gopath` (1)、`make` (8)、`modules` (16963)、`oci-check` (36)、`smoke-server.exe` (1)、`smoke-stderr.log` (1)、`smoke-stdout.log` (1)、`task-proto` (6)、`telemetry` (1)、`tmp` (1)、`tools` (1)、`wheel-baseline.exe` (1)、`wheel-before` (138)、`wheel-before.zip` (1)、`wheel-bench-go.txt` (1)、`wheel-bson-bench` (3)、`wheel-drop.go` (1)、`wheel-pattern-audit` (5)、`wheel-perf-results.jsonl` (1)、`wheel-perf.cjs` (1)、`wheel-result.exe` (1)、`wheel-size` (6)、`wheel-tests.jsonl` (1)。
