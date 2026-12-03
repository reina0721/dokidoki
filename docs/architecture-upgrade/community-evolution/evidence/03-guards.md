# 批次 3 · 业务结果守卫与逐域实物删减

生产候选 `7c8e4855db00798e4ed022874c1166770168b05f` 包含身份、社区、视频、资料库和站点的全部迁移。守卫读取同一检出中 20 个域的 392 个生产 Go 文件，通过了 20 个按 owner 划分的子测试。使用同一份守卫回放批次 2 的 `f3f0be91fadb36d0023b71ec40f93b07e1a32b7c`，在 377 个生产文件中的 17 个叶报告 263 条路径、符号、规则组合。候选中的组合数为 0。夹具另以 27 个具名反例和 11 个正例校验检出能力。[类型与清单装载](../../../../backend/tests/arch/semantic_guard_test.go) · [数据流分析](../../../../backend/tests/arch/semantic_flow_test.go) · [可执行正反例](../../../../backend/tests/arch/semantic_cases_test.go)

## 从输入追到哪个输出

生产包与参与构建的 Go 文件由 `go list -deps -export` 提供。用 Go AST 与 go/types 识别真实导入、变量、别名、方法接收者、字段和已折叠的字符串常量。逐函数汇总哪些参数或生成值流入返回值和可变映射，再传播到调用者直到稳定。每个诊断给出物理 owner、源文件、实际符号、规则和建议的表达位置。可以用 `-run '^TestBusinessResultsStayInsideDomain$/identity/accounts'` 单查一叶，标准入口扫描全部清单，迁移豁免为零。[表达边界](../expression.md) · [验收规程](../gates.md)

- 业务包引用 HTTP DTO、直接或经 helper 依赖 HTTP/transport、用 transport 分类决定业务审计、返回带表达标签的结构或容器，都有类型证据。读取 JSON 时只用于脱敏的 `json:"-"` 以及 BSON 原生标签可以保留。注册根包和叶内 HTTP、呈现、富邮件包作为适配边缘参与分析。
- 固定英文、转义的中文字面量、raw literal、常量拼接、Sprintf、显式或经 fmt 调用的 Error()，均在到达回包时判定。检查字段、别名 Map 的 `message` 键、间接格式化、函数值、局部闭包、包级字典和引用参数赋值。直接写到 HTTP writer 的上游错误也有反例。
- 技术日志、脱敏错误、审计 action、调用者提交的文字、协议枚举和叶内固定呈现资源均有正例。实际迁移中，守卫找到了 TOTP 业务审计调用 HTTP 失败分类器，以及标签存储、视频索引和投递账本把表达标签带回用例的问题。候选以中立失败原因保留审计差别，独立运维适配负责报告 JSON。[身份与邮件](03-identity.md) · [社区和视频](03-content.md) · [站点](03-site.md)

## 每叶从真实产品移除一次

使用同一生产提交的独立归档。先构建 `./cmd/server`，对每个叶断言完整站点的依赖闭包包含它，且实物字节中存在下面的独有词条或固定片段。每次选一个叶，把整个目录移至临时工程外，检查原位置确实消失，重生成并 check 合法缩减选集，再用该叶自己的空 Go 编译缓存构建。同时检查新实物的三个结果。`go list -deps` 无被删叶包、字节无该片段、实际启动后经 TCP 请求幸存路由得到预期正文，随后正常排空。用同一份移出源码复原后才测下一叶。[逐叶实物实验](../../../../backend/tests/arch/domain_copy_removal_test.go) · [可控启动与停机夹具](../../../../backend/tests/arch/testdata/favoritesremoval/plan/main.go)

每个缩减选集保留配置源、日志与真实 HTTP listener 三个系统单元，再选择一个独立的真实路由单元。删除 greeting 时保留 probes，要求 `GET /healthz` 返回 200 和 `{"status":"ok"}`。其他 19 例保留 greeting，要求 `GET /?something=Beautiful` 返回 200 和 `Hello Beautiful World`。表中的包数来自 `go list -deps`，包括标准库。整站缺选集时的拒绝诊断、完整业务路径和富邮件移除有各自独立的测试。[缺件与合法缩减发行](../../../../backend/tests/arch/p2_platform_test.go) · [完整收藏删除](../../../../backend/tests/arch/favorites_removal_test.go) · [富邮件移除](../../../../backend/tests/arch/expression_removal_test.go)

| 物理叶 | 批 2 诊断数 | 完整实物中存在且删除后消失的片段 | 缩减依赖包数 | 冷构建、请求与排空耗时 |
|---|---:|---|---:|---:|
| community/blocking | 10 | `获取黑名单失败，查询数据失败` | 236 | 22.10 s |
| community/feed | 4 | `获取动态内容失败，参数不合法` | 236 | 15.29 s |
| community/feedgroups | 16 | `失败，更新的动态列表不存在或者不是由当前用户创建` | 236 | 23.32 s |
| community/relationships | 12 | `获取关注统计失败，查询数据失败` | 236 | 15.78 s |
| identity/accounts | 34 | `修改密码失败，用户验证未通过！` | 236 | 13.89 s |
| identity/avatars | 0 | `上传失败，无法获取上传权限` | 236 | 13.53 s |
| identity/invitations | 20 | `检查邀请码可用性失败，参数不合法` | 236 | 16.55 s |
| identity/profiles | 31 | `更新用户数据时失败，非法用户！` | 236 | 18.01 s |
| identity/rbac | 28 | `为角色更新 API 路径权限失败，更新失败` | 236 | 21.26 s |
| identity/verification | 30 | `确认绑定 TOTP 设备失败，非法用户` | 236 | 22.96 s |
| library/favorites | 7 | `创建收藏夹失败，数据存储时出错` | 236 | 30.18 s |
| library/history | 7 | `更新或创建用户浏览历史成功` | 236 | 30.31 s |
| site/greeting | 0 | `Hello Beautiful World` | 237 | 20.40 s |
| site/probes | 0 | `{"status":"unavailable"}` | 236 | 17.68 s |
| site/stagingsecrets | 2 | `获取预生产环境后端环境变量机密成功` | 236 | 18.15 s |
| video/comments | 8 | `获取视频评论列表成功，长度为零` | 236 | 23.24 s |
| video/danmaku | 4 | `弹幕发送失败，存储弹幕数据失败` | 236 | 42.29 s |
| video/tags | 1 | `搜索视频 TAG 时出错，未知原因` | 236 | 22.37 s |
| video/videos | 47 | `上传视频失败，UUID 不存在` | 236 | 26.52 s |
| video/votes | 2 | `获取用户 UID 失败` | 236 | 22.42 s |

完整站点含 710 个依赖包，删除前的实物 SHA-256 为 `fa2a8b25ba61e85f061a7cff31231e1d5e7303db09ac17970b42e42b3d78c9c8`。对同一完整站点另行枚举 go list 返回的本仓库源码与 EmbedFiles，解码 Go 字符串并读取嵌入文件。在 574 个实际构建输入中，每个测量片段都仅在表内对应的 owner 出现。完整测试包用时 509.166 秒，20 个子测试均有独立记录，耗时包含叶移除、重生成、冷编译、依赖检查、请求和排空。完整发行与缩减发行的路径、正文、依赖列表和实物摘要可逐项核对。

测试命令均从冻结检出的仓库根执行，使用项目自带的 Go 包装器。

```powershell
.\backend\tools\go.ps1 -C tests/arch test -count=1 -timeout=8m -v -run '^TestBusiness(ResultGuardExamples|ResultsStayInsideDomain)$' .
.\backend\tools\go.ps1 -C tests/arch test -count=1 -timeout=30m -v -run '^TestDomainExpressionPhysicalRemoval$' .
```

记录位于 `backend/.cache/architecture-evidence/community-evolution/03/`。两代守卫输出分别在 `guard-before.txt` 与 `guard-production-final.txt`。逐叶实物记录在 `copy-production-evidence/domain-copy-<leaf>.json`，完整测试输出在 `copy-production-final.txt`。词条归属的独立检查在 `copy-production-unique.json`。首次正式运行在磁盘空间紧张的窗口构建完整站点时，Go 链接器报 `unexpected fault address`。首轮日志保存在 `copy-production-first-failed.txt`。释放可再生的构建缓存后，使用原冻结源码重跑，得到上表全部结果。

随后修正了测试对 manifest 紧凑版本范围的读取，以及站点兼容测试取得真实 JSON codec 的方式。修订只涉及测试。相应回归覆盖原生 HTTP 物理移除（57.919 s）、源码边界与语义守卫（6.817 s），以及站点独立 codec 的八个分支（2.181 s）。同批线上命令的旧版、候选、回切与再上线证据见[站点与进程记录](03-site.md)。
