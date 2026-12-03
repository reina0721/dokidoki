# 批次 1　声明读者与具名接线

上一候选为 `7e75400bec327908c683e2fb4242014e6f96d236`。本批在 Windows amd64 上用 Go 1.27.4 验收。生产叶仍使用 v1；具名格式的消费方是独立 Go 工程和外部 archive。旧工具、配套 profile 和六份生成物可从批次 0 的实物回切。[基线](00-baseline.md) · [具名契约](../binding-design.md)

| 验收点 | 实测 |
|---|---|
| 两代 JSON | v1、v2 的清单及 v1 profile 保持各自的原始 JSON 形状。v1 读到 v2 专用字段即使值为空也拒绝。v2 可将 requires.range 的 `"1.3"` 展成 major=1、minMinor=maxMinor=3；同样的短写放在 SPI 范围上被拒绝。重复键、未知键、带 patch、前导零和未知格式各有独立反例。[严格读取](../../../../backend/tools/extcatalog/internal/scan/json.go) · [格式测试](../../../../backend/tools/extcatalog/internal/scan/scan_test.go) |
| 角色与全量核销 | 注册 ABI 只有一个具名输入根和一个具名输出根。输入来自 requires、contributes、accepts、settings 和 unitSink，输出按 provides.from 发布。扫描器逐项检查字段、实际符号和构建条件。typed 清单也校验同一端点和协议角色的唯一性。contracts 全模块 32 项顶层测试通过、零跳过。临时关闭 selector 唯一性后，两个重复端点用例得到 nil 并使测试退出 1，恢复后重跑通过。[SPI 验证](../../../../backend/contracts/spi/bindings.go) · [目标符号](../../../../backend/tools/extcatalog/internal/validate/named.go) |
| v1 生产选集 | 新工具对 serverfull、minimal、datamaintain、maildeliveryops、videoindexops、videoindexworker 分别 generate/check，逐件和归档 v1 的文件作 SHA-256 比对。六份均逐字节一致，serverfull 保持 211,170 B。[六份摘要](00-baseline.md) |
| 不同代际相互消费 | 独立模块生成、编译、启动四种实际装配。反序的 v2 输入字段、输出、两个同方法槽仍得到 first=A、second=B。v1 提供者加 v2 消费者、v2 提供者加 v1 消费者得到相同结果。未选 optional 字段为 nil。显式交换同型输出的两个合法 from 后，消费者实际得到 first=B、second=A 并拒绝启动。把 from 指向不存在的 `out.Unknown` 时生成命令返回错误，之前的生成文件逐字节保留。[独立进程测试](../../../../backend/tools/extcatalog/named_wiring_test.go) |

清单、符号和目标解析只读元数据。具名消费拿到实际 Go 变量或字段，注册结束照常封存贡献视图。新读者本身没有运行期线程或待关闭句柄。外部工程的持久化与资源退出继续通过所选发行的 host 管理。[装配入口](../../../../backend/extensions/assemble/start.go)

## 发行、归档与回切

六份生成文件均通过新工具 generate/check 和归档摘要比对。Windows 原生工具保存在 `backend/dist/community-evolution/01/extcatalog.exe`，SHA-256 为 `6112f9ac5c3a7c2aa20031d4754fa62edafb671d7e084cb496d952b4b87e1fed`。同一工作树的工具、装配及六个 catalog 包测试通过，完整 compat 在专用副本集上用时 88.570 秒。最后修改构建条件及接收器检查后，扫描、校验、生成、装配全包与受影响的外部子例均重新执行通过。

外部工程保留 v1 profile，采用 v2 的 digest 和 report 实际完成有效归档并识别无效归档。依次移除必选提供者、重复选择单元、让注册函数仅存在于相反目标，三个进程均以 2 退出，构造、配置加载、打开资源、监听、建池和 SMTP 尝试计数均为 0。错误目标原先生成不可编译的双重取反条件，修复后已实际编译两种分区。恢复旧清单、模板、生成物和工具后重复获得有效归档退出 0、无效归档退出 1。完整一组共 8 次独立执行。[外部读者与回切实验](../../../../backend/tests/arch/archive_reader_test.go) · [构建条件](../../../../backend/tools/extcatalog/internal/scan/platform_test.go)

## 聚合器接收方法

本地可解析的聚合器在 `generate` 时检查工厂返回类型、指针方法集、普通提交方法 `func(T) error`、标识方法 `func(T) string` 和可选的带所有者方法 `func(string, T) error`。11 个目标校验用例覆盖本地结构、指针别名、三个方法分别缺失、错误返回、参数个数或类型错误等。在无贡献者的独立叶上，删除普通方法、改坏标识返回类型、改坏所有者参数分别令生成失败，三次均保留上一份目录文件的全部字节。该组实测耗时 0.26 秒。[目标校验](../../../../backend/tools/extcatalog/internal/validate/named_test.go) · [实际生成测试](../../../../backend/tools/extcatalog/receiver_wiring_test.go)

从发现范围外的包返回聚合器时，生成器为所有方法写出由 Go 编译的声明，即使没有选中贡献者也会检查。独立工程运行了一个合法实现。随后分别删除普通方法、将标识返回值改为 int、将所有者参数改为 int、使工厂返回仅有指针方法的不可寻址值。四个变体均通过元数据生成，在 Go 编译时报错。五个子例实测 12.77 秒，生成的验型函数没有运行期调用。复现命令为 `.\backend\tools\go.ps1 -C tools/extcatalog test -count=1 -v -run '^Test(ExternalReceiverMethodsCheckedWithoutContributors|InvalidLocatedReceiverPreservesGeneratedCatalog)$' .`。[外部工程负例](../../../../backend/tools/extcatalog/receiver_wiring_test.go) · [编译期方法检查](../../../../backend/tools/extcatalog/internal/emit/named.go)
