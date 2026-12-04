# 批次 05　Cloudflare 凭据的重定向范围

**已批准选项 1，同源限制应用于承载 Images 或 Stream 凭据的服务端请求。** 2026-12-02 确认该项默认行为变更。各通道的授权边界由自身配置端点的协议、主机和有效端口确定。

## 切换前的行为与影响

两个适配器分别读取各自的端点和令牌，使用 Resty 构造带 Bearer 的创建请求。完整发行从 `system.outboundhttp.client` 借用客户端。池设置 Transport，未设置 CheckRedirect；两个适配器均未调用 Resty 的 SetRedirectPolicy。仓库锁定的 Resty v2.17.2 在 NewWithClient 中沿用传入的客户端。当前构建工具链的 net/http 按初始主机名和目标主机名决定跳转时是否保留敏感请求头，允许同主机及其子域；这一判定没有使用完整的 scheme、主机与有效端口。此处是静态调用链核对。仓库没有提供线上代理依赖这种行为的证据。[池构造](../../../../backend/extensions/system/outboundhttp/internal/pool/client.go) · [Images 请求](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/internal/client/direct_upload.go) · [Stream 请求](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfstream/internal/client/create.go)

这里讨论的是后端向供应商创建上传时遇到的 HTTP 重定向。Stream 创建成功后，供应商在成功响应中返回的 `Location` 仍需按旧接口交给网页。Images 成功响应里的 `result.uploadURL` 同样由调用方消费。[已有线协议](../../../distill-spec.md#外部服务与运行配置)

## 决策记录

| 可选范围 | 需要确认的部署事实及行为影响 |
|---|---|
| 只允许配置端点的同源目标获取凭据 | 可以直接以各端点的 scheme、主机和有效端口作为授权边界。依赖其他来源跳转的旧签发会走已有业务失败分支。部署方已批准此范围。 |
| 现有部署有获准的 HTTPS 代理或跳转来源 | 由部署方按 Images 和 Stream 分别配置具体来源。需要确认这类例外确有授权，并在切换前填入，不能从令牌、主机后缀或公共 CORS 白名单推断。 |
| 继续观察，严格规则由指定实例显式启用 | 兼容实例继续原有转发语义，只采集固定类别的计数，观察端不保存令牌、完整地址或提交字段。此阶段必须明确记录兼容实例仍有旧转发边界，严格凭据目的地保证仅适用于已启用的实例。 |

本轮实施采用首项。用受控替身核对初始请求、批准的目标、被拒绝后的原失败契约，以及正常 201/Location 的透传。只需部署决定，评审与测试均不需要真实令牌。本页不授权连接生产供应商。[运行与安全](../runtime-security.md) · [批次和原定门禁](../implementation.md)

## 阶段实测

| 通道 | 定向验真 |
|---|---|
| Images、Stream | 两个创建适配都借用同源客户端。新来源收到零次请求，同源跳转保留调用方已有的检查。完整发行分别用原生池和替换传输实跑头像、两种封面与 TUS。正常响应的上传 URL 与 Location 仍可指向另一个域，受拒的头像签发返回原 200 失败 JSON，TUS 返回原 500 文本。不可信 TLS 证书按固定安全类别区分。[同源策略](../../../../backend/contracts/transport/httpclient.go) · [完整请求夹具](../../../../backend/tests/arch/testdata/outbound/tests/mediafull/server_test.go) |
| Elasticsearch | 一次准入涵盖索引发现、节点故障转移和响应确认。保留每节点八秒与 SDK 的单层重试。完整服务只允许一个搜索在途时，第二个搜索返回原 200 失败结构，主库就绪继续返回 200。释放第一笔后可再次搜索。[跨边界定向测试](../../../../backend/tests/compat/dependency_policy_test.go) |
| AWS、SMTP | AWS 由 SDK 选择和签名目的地，独立借用的 HTTP 客户端阻止签名跳转。SMTP 的两个超时点分别实测。DATA 未获确认时返回失败；确认后仅 QUIT 超时仍返回成功，一封邮件只投递一次。配额预留及业务补偿顺序保持原样。[AWS 适配](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/awssecrets/internal/client/get_value.go) · [SMTP 投递](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/smtp/internal/delivery/send.go) |
| 通道供应方 | 五个通道的总预算、同时在途上限和连续故障保护由各自私有策略控制。空配置沿用旧行为。熔断和单个半开试探复用 Sony gobreaker v2.4.0 的两步 API。父调用取消不计依赖故障，成功投递后超时不触发熔断。32 个并发调用争用配置为 3 席的通道，16 个重复结束回调未重复释放。独立的协议替换发行未链接断路器实现。[供应方验证](../../../../backend/extensions/system/dependency/extension_test.go) · [配置与回切](../../../distill-spec.md#外部服务与运行配置) |

本地摘要在 `backend/.cache/architecture-evidence/foundation-review/05/`。原生和替换出站发行的合成协议门禁记录在 `outbound-matrix.txt`，三叶共 12 个包的结果在 `integrations-index.txt`，CF 与完整实例的定向结果分别在 `cf.txt`、`bindings.txt`。完整选集有 36 叶、81 单元、111 条公开路由。配置清单有 16 个 owner、60 个不同字面键及 1 个 SMTP 后缀选择器。Windows/amd64 开发候选的 SHA-256 为 `caea9455209b2e982e732981947c3ce3307b256bd4cf8bf1be5e6efef1911de9`。

策略回切使用同一版本将对应通道配置恢复为空并滚动重启。部署方批准的 CF 同源限制继续生效。切换期间不重复提交 CF 创建、SMTP 投递或 ES 变更。
