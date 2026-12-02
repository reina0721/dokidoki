# 批次 06　可贡献的表达资源与验证码邮件

**阶段实测。** 本批候选的完整发行选择 37 个叶、83 个单元、111 条显式路由。此次增加的两个单元分别是 `domains.verification.resources` 和 `platform.expression.renderer`，注册和邮件专用能力继续沿用原 major。

| 位置 | 职责与消费 |
|---|---|
| verification 的资源单元 | 向 `expression.resources@1` 贡献一个 `verification.mail`。验证码域持有品牌、九份译文、HTML 及八个场景的完整性检查。贡献单元没有渲染依赖。[资源定义](../../../../backend/extensions/domains/identity/verification/internal/mailcopy/embed.go) |
| 平台渲染单元 | 每个实例用具 owner 的贡献构建一个目录。Init 完成所有资源的预编译后才发布。重复作用域诊断保留两个贡献者身份，模板及载荷原文不进入错误。不同作用域的局部名称可以相同。[声明](../../../../backend/extensions/platform/expression/extension.json) · [实例测试](../../../../backend/extensions/platform/expression/extension_test.go) |
| 单资源只读视图 | `contracts/expression` 中的编译器复用标准库 text/template、html/template，提供并发只读视图。静态主题启动时生成，动态 HTML 每次以本次验证码渲染并转义。旧独立发行调用同一个 Compile。[编译与渲染](../../../../backend/contracts/expression/compile.go) |
| 验证码邮件与 SMTP | full 的模板单元以 `expression.renderer@1` 取本域一个视图；选了平台却缺少本域资源时，初始化失败。旧 profile 沿 `RegisterTemplates` 和原 `RegisterMail` 运行。邮件消费者只需验证码作用域，SMTP 收到成品主题和 HTML。身份验证与数据库无需依赖通用渲染器。[绑定](../../../../backend/extensions/domains/identity/verification/extension.go) · [组装测试](../../../../backend/extensions/catalog/serverfull/catalog_test.go) |

## 定向检查与成本

- 完整发行与独立入口分别比对批次 00 的 72 组默认邮件主题及完整 HTML，包含前导零和 HTML 特殊字符。七个 Mongo/邮件/HTTP 专项验证失败模板没有预留或发信、投递次数、不同用途的有效期和撤销代际。[邮件金样测试](../../../../backend/extensions/domains/identity/verification/internal/mailcopy/render_test.go)
- 两次真实 HTTPS 发码分别启动当前 full 和物理删除平台的旧式 full。捕获投递各一次，Mongo 中的六位码与邮件内一致。第三个发行物理删除验证码域与金样，使用空 Go 构建缓存编译独立公告扩展，验证纯文本与 HTML 的转义差异，并检查依赖闭包、实际嵌入文件与二进制没有旧邮件资源。[独立发行实验](../../../../backend/tests/arch/expression_removal_test.go)
- 同一 Windows/amd64 主机以同一组嵌入资源、相同基准函数测旧提交和候选，各运行三轮、每轮 500 ms。旧版每次预热 77–106 µs、约 36 KB，候选 433–438 µs、约 227 KB。候选在启动时执行全部场景并生成静态主题。并行热渲染旧版 1.27–1.33 µs、2387 B/29 次分配，候选 1.48–1.57 µs、2402–2403 B/38 次分配。此数据用于版本对照，生产容量仍需环境实测。[基准函数](../../../../backend/extensions/domains/identity/verification/internal/mailcopy/benchmark_test.go)
- serverfull 和 minimal 的 generate/check、绑定和源码边界专项均通过。Windows/amd64 候选 SHA-256 为 `5e0b5675930184dd69f48650192d78587ded12338e8f012825193ba648b8f7bb`。命令原始结果在 `backend/.cache/architecture-evidence/foundation-review/06/` 的 bindings、resource-removal、verification-render、verification-mail、old-render 和 shared-render 文本中。

回切时整体恢复原模板绑定及 profile，滚动启动候选并验探针。已经完成的发码请求保留其原预约和投递记录，切换配置无需重放邮件或迁移数据。
