# 批次 4 机密读取、依赖预算与指标

## 机密读取与既有控制台

站点只用 `secrets.read@1` 读取逻辑资源 `console.staging-backend`。存储端分别返回未绑定、无文本、已找到。站点沿原来的顺序先做路径授权，再检查运行环境与客户端可用性，再检查会话。会话通过后，未绑定映射到缺名字，缺文本、非对象或无效 JSON 映射到解析失败，厂商故障映射到获取失败。取消与上游 deadline 保留原类别。物理标识、区域、凭据和签名只在 AWS 叶使用。公开旧控制台文案仍由站点的 HTTP 边缘投影。[机密读取](../../../../backend/extensions/domains/site/stagingsecrets/internal/read/envs.go) · [AWS 加载与映射](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/awssecrets/extension.go)

完整发行的隔离副本实际移除 AWS 叶、选择 `integrations.textvault.serve` 并重新生成。服务命令的依赖包含独立 vault，未链接 AWS SDK。提供者仅接受自己的配置和上述逻辑资源。在专用副本集随机库中建立角色与会话，通过带 Cookie 的原 GET 路由实测有值、无文本、非法 JSON、上游失败、未绑定五种情形。逐次核对 HTTP 200、Content-Type、无 Set-Cookie、完整响应体和换行。刻意冲突的两份 AWS 资源设置和非法 AWS 预算均未传给替身。原生 AWS 实验调用 SDK、经本地 TLS 接收端重算 SigV4，对旧新签名、轮换窗口、错误签名和错误物理资源共观察 8 次签名尝试、4 次成功。全部使用测试凭据。[独立替换](../../../../backend/tests/arch/secret_replacement_test.go) · [真实 HTTP 断言](../../../../backend/tests/arch/testdata/secret-replacement/tests/secretreplacement/secret_test.go) · [本地签名校验](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/awssecrets/rotation_test.go)

## 配置所有者与退出窗口

| 所选集成 | 现行键 | 兼容键 | 逻辑用途 | 兼容指标操作 |
| --- | --- | --- | --- | --- |
| cfimages | IMAGE_SIGNING_DEPENDENCY_POLICY | DEPENDENCY_CFIMAGES_POLICY | image.sign | cfimages |
| cfstream | VIDEO_UPLOAD_DEPENDENCY_POLICY | DEPENDENCY_CFSTREAM_POLICY | video.upload | cfstream |
| elasticvideo | VIDEO_INDEX_DEPENDENCY_POLICY | DEPENDENCY_ELASTICVIDEO_POLICY | video.index | elasticvideo |
| awssecrets | SECRET_READ_DEPENDENCY_POLICY | DEPENDENCY_AWSSECRETS_POLICY | secret.read | awssecrets |
| smtp | EMAIL_DELIVERY_DEPENDENCY_POLICY | DEPENDENCY_SMTP_POLICY | mail.deliver | smtp |
| awssecrets | AWS_STAGING_BACKEND_SECRET_ID | AWS_SECRET_NAME | console.staging-backend | 无 |

五份策略各由第一列的集成加载。超时和熔断窗口解析为实际时长，JSON 字段顺序和等价单位不影响相等判定。显式空字符串表示零策略，物理资源名称保持原字节。完整发行同时加载六对别名，覆盖全旧、全新、两套相等，以及逐对冲突和显式空值冲突。冲突错误只含 profile、声明单元和现行字段名。双键并存部署须让值等价；沿用旧键时可省略新键。SMTP 历史发件地址后缀规则、原有系统环境缺省值、各厂商的凭据和连接参数沿用其既有读取者。[完整发行矩阵](../../../../backend/extensions/catalog/serverfull/vendor_config_test.go) · [严格策略解析](../../../../backend/contracts/infra/dependency/policy.go) · [运行示例](../../../../backend/.env.example)

最后读取旧预算键的是各自表中具名集成，最后读取旧物理资源键的是 awssecrets。旧指标标签最后由私有 Prometheus 抓取端所服务的既有 dashboard、告警规则读取。v1 在整个并行部署及滚动回切窗口保留这些映射。最早可在对应的 secrets.read 或 dependency.gates 下一主版本 v2 退出，前提是部署清单已改用新键、旧制品回切窗口结束，且抓取方已把既有看板、告警迁到约定新操作标签。未获得这些消费者的迁移确认时继续保留 v1 映射。[私有指标端](../../../../backend/extensions/system/observability/internal/metrics/registry.go)

## 预算与观测

每个集成在装配时用稳定用途打开 Gate。五个供应商名称不再进入系统预算或指标白名单。工厂和私有指标实例分别限定最多 64 个用途，拒绝非法名称、重复用途和超过上限的注册；指标同时拒绝互相冲突的出口标签。只有已注册用途能新增时序，未声明标签、来自另一实例的标签均被丢弃。视频检索与写投影共用一个 Gate 和熔断状态。调用方在网络边界保有取消、限并发、超时、半开试探和幂等完成语义；配置了非零预算却没有 Gate 绑定时在装配期报错。[工厂](../../../../backend/extensions/system/dependency/extension.go) · [并发、熔断、超时与实例隔离](../../../../backend/extensions/system/dependency/extension_test.go) · [指标隔离](../../../../backend/extensions/system/observability/internal/metrics/registry_test.go)

完整发行中，第一笔搜索持有配额时第二笔保持原失败正文，只发一次上游请求，readiness 独立成功；放开后正常搜索恢复。私有指标也从原客户端搜索路径实测得到原先的 elasticvideo/ok 样本。完整发行的构造函数另经捕获工厂核对，五个集成分别把自身用途、旧标签与不同的非零并发值交给所选提供者，各只调用一次。签名、上传、SMTP、AWS 和索引各叶还通过本地上游及取消测试。[真实搜索并发](../../../../backend/tests/compat/dependency_policy_test.go) · [真实指标抓取](../../../../backend/tests/compat/search_observation_test.go)

## 查询工作量的兼容指标

公共 observer 对标签搜索、RBAC 列表过滤和历史标题过滤均收到 `input.work/query_pattern`。私有 Prometheus 注册表接收通过白名单校验的样本后，把该用途映射到已部署的 `operation="mongo_regex"`。同一请求只向旧计数器与耗时直方图各记录一次。真实站点逐条触发三种查询，经私有端点抓取后，两族观测数都由 0 依次增加至 1、2、3，未出现额外的 query_pattern 序列。公共 observer 单测覆盖 within、over、unknown 和取消。原始记录为 `vendor-query-metrics.log`。现有 input.work 告警与看板是旧标签读者；其查询迁用覆盖两种命名的匹配式并经过至少一个并行部署/回滚窗口后，才可在遥测命名下一主版本 v2 取消映射。[公共样本](../../../../backend/contracts/infra/telemetry/work.go) · [私有指标出口](../../../../backend/extensions/system/observability/internal/metrics/registry.go) · [三个真实仓储及双指标断言](../../../../backend/tests/compat/query_work_metrics_test.go)

## 生产复验记录

在已签批次 3 和私有控制候选 `cf4c4f3132f77a3e0d13bd8601fbe29b29a2f40c` 之上合并。六个发行的 generate/check 共 12 项通过。归档基线 `5f7e3ede6059fa7c60e06346f8309b4141f2bb7c` 的独立预演，也覆盖全部五个网络适配器与真实 HTTP。

实际源码运行 `TestProductReplacesAWSSecretsWithExternalVault`，历时 172.10 秒。物理移除 AWS 后，保留旧选集的严格检查和真实命令均在 I/O 前指出缺少的单元。更换选集使用空 Go build cache 构建，编译依赖仅含独立提供者；完整安全链路下五组 GET 实体通过。随后还原原生叶及原始 profile 字节，重新生成，并用真实站点运行原身份/机密字节验收。原始输出 `backend/.cache/architecture-evidence/community-evolution/04/vendor-native-cold.log`；选集记录 `vendor-signed-six.log`。[负例、冷编译和回切代码](../../../../backend/tests/arch/secret_replacement_test.go)

定向运行生产源码的 27 个叶内及发行测试包全通过。历史站点带身份请求、匿名实体、准入和真实供应商指标共七个入口通过（31.15 秒），日志见 `vendor-signed-owners.log` 与 `vendor-signed-http.log`。私有控制端另行复验 mTLS、实例日志隔离、执行器失败时的级别恢复和审计，见 `vendor-signed-mtls.log`。

回切需以同一旧应用制品、原物理机密标识、同一预算配置和既有指标查询为一组。装配不发起外部请求、不修改机密，不需要恢复 Mongo 数据。原生凭据轮换仍按其真实服务授权窗口执行。
