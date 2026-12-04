# 批次 08　技术故障在既有接口上的投影

**阶段实测。** 本批沿用 111 条已冻结的 HTTP 方法与路径。账号、机密、视频和分组各自决定面向调用方的结果。访问观测从实际执行分支收取一次最终状态。

| 实际消费点 | 公开结果与内部归因 |
|---|---|
| 登录、注册、改邮箱、改密与找回密码 | 替换证明提供者时，响应继续使用操作自己的前缀和固定验证码文案。TOTP 与邮箱登录各保留原有 `authenticatorType`。证明不成立、存储失败、子调用取消和超时可单独观察，原事务原因及驱动标签仍可向内追溯。[账户投影](../../../../backend/extensions/domains/identity/accounts/internal/http/output.go) · [证明错误链](../../../../backend/extensions/domains/identity/verification/internal/proof/failure.go) |
| 路径许可、会话、预生产机密 | 许可检查的 403/500 文本、CORS 删除和 Token 失败的 200 正文沿原先执行顺序。机密读取只允许本域定义的公开原因，供应商返回未知错误时取固定失败文案，响应省略 `result.envs`。调用被取消或超时有单独的有限结果。[许可](../../../../backend/extensions/platform/sessionguard/internal/guard/permit.go) · [机密投影](../../../../backend/extensions/domains/site/stagingsecrets/internal/http/response.go) |
| 分组管理和视频 | 分组批准、更改及删除的终态由存储调用结果决定。管理员操作成功时保留原有 `success:false` 分支。视频对外保持 BSON 的 JSON 形状、可见性、封面签发和 TUS 协议。存储值序列化失败保留为编码错误；媒体协议失败继续原响应。[分组](../../../../backend/extensions/domains/community/feedgroups/internal/review/commands.go) · [视频读投影](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/read_document.go) |
| 所有使用内置 JSON 能力的叶 | `platform.webpolicy.json` 额外提供可选 `webpolicy.response-observation@1`。access 在本实例观察启用时持有本次 writer 与请求的临时关联，handler 退出即释放。原 `Write/Encode` 的使用者直接受益。序列化失败是 `encode_error`，实际写失败是 `write_error`。写入已提交时保留原状态及字节。真实 panic 继续使用原有 recovery 契约。[请求关联](../../../../backend/extensions/platform/webpolicy/internal/codec/requests.go) · [写出](../../../../backend/extensions/platform/webpolicy/internal/codec/write.go) |

`contracts/infra/fault` 在确需识别可替换提供者原因的边界复用标准库错误匹配；匹配回调异常时返回未识别。`contracts/transport` 的结果只存于当前请求。优先级保证后来的普通成功不会掩盖降级、技术故障、写出失败或 panic。编码器继续使用 Go 标准库，应用观测只保存有限类别。原来的日志和指标消费者均无需保存异常文本或正文。[错误匹配](../../../../backend/contracts/infra/fault/match.go) · [最终结果](../../../../backend/contracts/transport/operation.go)

## 定向核对

在使用替换证明提供者的完整发行中，令邮箱证明返回含合成敏感值的错误，令 TOTP 的错误在调用 Error 方法时触发 panic。两个登录请求和一个找回密码请求均返回 HTTP 200，消息、字段及 Cookie 符合旧契约，库中的口令摘要、Token 和 hint 保持原值。私有度量恰好增加三次依赖故障。把 JSON 提供者清单恢复为仅发布 v1 能力、用原 RegisterJSON 构造，再以同一套测试验证。[真实 HTTPS 检查](../../../../backend/tests/arch/testdata/identity-replacement/tests/identityreplacement/failure_test.go) · [旧声明重建](../../../../backend/tests/arch/identity_replacement_test.go)

完整发行依然有 37 叶、83 单元。公开路由与独立冻结表的双向差集和重复数均为零，排序集合的 SHA-256 为 `66883e9669f27c55378770d746fc27f552d66074ba2f97284e65cee1b00de293`。各路由所有者和测试入口见[逐条断言索引](../../01-current-state/routes-and-setups.md)。Windows/amd64 完整候选 SHA-256 为 `c1d9f9140dc34f8ee0253b994152569c92c19b1fe493ddd0945dd98ccceedb77`。serverfull 和 minimal 的生成一致性检查均通过。源码边界守卫及完整发行的外部身份、证明提供者替换测试在最终工作树重跑通过。本机定向记录保存在 `backend/.cache/architecture-evidence/foundation-review/08/`。

真实 TCP 客户端断开、短写、编码前失败、已经提交 202 后失败、panic 和 writer 可选接口均有定向实测。私有 Prometheus 实际导出并解析了 214 组合法指标组合。小 JSON 的请求期基准中，独立调用及关闭观察都是 17 B、2 次分配，开启观察并计入登记和释放是 65 B、4 次分配。视频详情在历史写入、关注或投票依赖失效时仍保留原有可用结果，并标记为 `degraded`。标准库及应用之外的第三方代码可以自行处理错误；本次核对的保密边界是应用的响应、日志和观测输出。[实际写出与断连](../../../../backend/tests/compat/testdata/httpobservation/tests/observationwire/http_observation_test.go) · [隔离发行入口](../../../../backend/tests/compat/http_observation_test.go) · [并发与成本](../../../../backend/extensions/platform/webpolicy/internal/codec/requests_test.go) · [视频详情](../../../../backend/extensions/domains/video/videos/internal/read/detail.go)

专用 MongoDB 副本集上，机密、分组、视频、屏蔽四个叶的 30 个包通过定向测试。机密读取替代提供者在接口或构造时收到带类型的空指针，均走既有的不可用分支。封面由替代身份服务裁决时保持原签发次数。真实搜索请求的 HTTP、指标和追踪联合回归以及原生和替换出站客户端的协议回归通过。账户、验证、上述四叶、webpolicy、sessionguard 及相关 contracts 的 `go vet` 通过。[机密构造器](../../../../backend/extensions/domains/site/stagingsecrets/internal/read/availability.go) · [搜索联合回归](../../../../backend/tests/compat/search_observation_test.go) · [出站替换回归](../../../../backend/tests/arch/p2_outbound_test.go)

回切优先保留公开错误的安全投影。旧 JSON 提供者仍可与新访问层组合，回切后它只提供原有写出能力。监控面可按发行切回原有类别。没有数据迁移或历史操作重放。

视频封面端点沿用现有身份提供者的布尔裁决。内置账户仓储仅在恰好匹配一条记录且数据库查询成功时返回通过。替代提供者如同时给出矛盾的裁决和技术错误，当前批次记录该错误；统一变更这类替代提供者的准入结果，需要在批次 10 的部署策略中单独评估。[内置裁决](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/session_check.go) · [封面入口](../../../../backend/extensions/domains/video/videos/internal/httpapi/cover_upload.go)
