# 本地开发、扩展接入与分层测试指南

[← 文档中心](../README.md) · [下一篇：五进程运行维护与发布审计手册 →](operations-and-release.md)

本指南面向后端日常研发，说明如何初始化本地工作区、按单叶自治规范开发或修改业务能力、执行 **L1 / L2 / L3 分层测试**，以及快速排查架构与文档门禁报错。

---

## 一、初始化本地三模块工作区

仓库包含 `backend/kernel`、`backend/contracts` 与 `backend` 三个本地 Go 模块。首次克隆或切换分支后，在 `backend/` 下生成本地工作区配置 `.cache/go.work`（所有编译缓存、临时测试数据与工具下载均收敛在 `backend/.cache/`，不污染系统全局目录）：

```powershell
cd backend
.\tools\go.ps1 --task prepare
```

Linux / macOS 下直接运行 `make prepare`（构建脚本会自动下载并校验 SHA-256 固定的 Task 执行器）。

---

## 二、开发或修改业务扩展叶的标准五步 SOP

所有日常业务研发均封闭在目标扩展目录 `backend/extensions/domains/<group>/<leaf>/` 内完成，遵循以下五步：

1. **编写语言无关的领域用例（`internal/<domain>/`）**：
   - 使用纯 Go 结构体接收显式认证主体（如 `accountId`、`uid`）与参数，`ctx` 作为首个参数向下透传；
   - 返回强类型结果或领域状态枚举，**严禁引入 `net/http`、严禁硬编码面向用户的文案、严禁将底层驱动错误直接作为公开消息返回**。
2. **补充本叶多语言词条（`internal/locales/`）**：
   - 在 `en.json` 与 `zh-Hans.json`（及其他已启用语种）中同步维护以 `<leaf>.` 开头的语义键，确保各语种键集与 `{param}` 占位符完全一致；
   - 通过 `embed.go` 导出 `expression.LazyCatalog("<leaf>", files)`（详见[去中心化全量 i18n 规范](../specs/i18n-and-expression.md)）。
3. **绑定现代 HTTP 路由与 DTO（`internal/http/` 或 `internal/httpapi/`）**：
   - 使用 `platform/webpolicy` 提供的 `Responder` 解码请求（自动拒绝未知字段并映射 `400`/`413`/`422`）并写出 `Envelope[T]` 或双轨 `ErrorEnvelope`；
   - 对写操作按需附加 `transport.CookieMutation` 与静态逻辑权限码 `Route.Permission`（详见[现代 HTTP 与认证权限规范](../specs/http-and-auth.md)）。
4. **维护本叶契约与清单（`openapi.yaml` + `extension.json` + `extension.go`）**：
   - 在本叶 `openapi.yaml` 同步更新路径、可选本地 `components` 与错误码描述（[`tools/extcatalog/openapi.go`](../../tools/extcatalog/openapi.go) 基于标准 YAML 1.2 AST 拼装并静态拦截组件冲突与本地 `#/...` `$ref` 断链）；
   - 若新增跨叶依赖或新单元，在 `extension.json`（manifest format 2）补齐具名 `to` / `from` 映射，并在薄入口 `extension.go` 中完成纯构造委派。
5. **重生成静态绑定（仅当改动 `extension.json` 或 `profile.json` 时需要）**：
   ```powershell
   # 在 backend/ 下重生成并校验受影响的发行选集
   .\tools\go.ps1 run ./tools/extcatalog generate -profile serverfull
   .\tools\go.ps1 run ./tools/extcatalog check -profile serverfull
   ```

### 「外简内熟」第三方依赖准入五条硬门槛
业务叶严禁在 `extensions/domains/**` 手搓 `container/list`、`container/ring` 淘汰表或直接引入 `golang.org/x/sync/singleflight`（统一复用 `contracts/infra/hotcache`）。当基础设施叶 `internal/` 或研发工具 `tools/` 需要封装成熟开源库时，须同时满足五条硬门槛：
1. **零 CGO 纯 Go 跨平台编译**（`CGO_ENABLED=0` 双架构可重现构建）；
2. **纯宽松 SPDX 许可证白名单**（仅限 `MIT`、`MIT-0`、`Apache-2.0`、`BSD-2-Clause`、`BSD-3-Clause`、`ISC`、`0BSD`、`Unlicense`、`CC0-1.0`、`BlueOak-1.0.0`；[`tools/localrelease/licenses.go`](../../tools/localrelease/licenses.go) 在 `make release-audit` 中自动阻断 `MPL-2.0`、`GPL`/`AGPL`/`SSPL` 及未识别协议）；
3. **可控生命周期**：零包级 `init()` 全局副作用与失控后台协程，异步任务须纳入宿主 `Quiesce`/`Defer` 等待排空；
4. **可注入虚拟时钟**：保证过期与退避单测零 `time.Sleep`、零偶发抖动；
5. **严密私有封装**：第三方符号完全关在所属叶 `internal/` 或 `tools/` 内，`contracts/`、`extension.go` 与跨叶 `api/` 零三方类型外泄。

---

## 三、L1 / L2 / L3 分层测试执行纪律

为杜绝“改一行文案或单个 DTO 就空转几十分钟全量冷构建”，日常开发严格按以下三级漏斗执行验证（底层实现见 [`tools/go.ps1`](../../tools/go.ps1) 与 [`tools/testgate/main.go`](../../tools/testgate/main.go)）：

| 层级 | 触发场景 | 目标耗时 | 是否需 MongoDB | 执行命令（在 `backend/` 下） |
|---|---|---|---|---|
| **L1 · 秒级快反** | 修改单叶业务逻辑、DTO、本地化词条或局部工具时 | **5–15 秒** | **否** | ① 单包测试（`-Fast` 跳过 6 次选集重检）：<br>`.\tools\go.ps1 -Fast test -count=1 ./extensions/domains/<group>/<leaf>/...`<br>② 毫秒级静态守卫（AST/导入/i18n/反堆积）：<br>`.\tools\go.ps1 --task arch-static`（或 `make test-l1`） |
| **L2 · 批次影响面** | 修改 `extension.json`、跨叶 `api/`、存储层查询或准备提交批次前 | **1–3 分钟** | 仅涉及存储或契约测试时按需提供 | ① 受影响选集 `extcatalog check` + `.\tools\go.ps1 --task vet`<br>② 本叶及直接消费叶全量测试<br>③ 定向契约测试：`.\tools\go.ps1 -Fast test -count=1 ./tests/compat -run <Pattern>`<br>④ 若涉及文档改动：`.\tools\go.ps1 --task doccheck` |
| **L3 · 收官全量门禁** | 重大演进收官或合入主干前执行完整验收 | **10–25 分钟** | **是**（专用可写副本集 + `mongod`） | 依次执行：<br>1. `.\tools\go.ps1 --task verify`（含全部物理删叶冷构建，零 skip）<br>2. `.\tools\go.ps1 --task race`<br>3. `.\tools\go.ps1 --task release-audit`<br>4. `.\tools\go.ps1 --task doccheck` |

### 本地配置 L3 副本集测试环境
运行 `verify` 或 `race` 时，需提供独立可写 MongoDB 副本集；隔离权限与审计补投测试还需本机 `mongod` 可执行文件（参考 CI 配置 [`.github/workflows/backend.yml`](../../../.github/workflows/backend.yml)）：

```powershell
$env:DOKIDOKI_TEST_MONGODB_URI = "mongodb://127.0.0.1:27017/?replicaSet=dokidoki-test"
$env:DOKIDOKI_TEST_MONGOD_EXE = "C:\path\to\mongod.exe"
.\tools\go.ps1 --task verify
```

测试框架会自动为每个用例创建独立命名的临时数据库并在结束后清理，仅在专用隔离夹具内创建测试角色与账号。

---

## 四、常见门禁报错快速排障表

| 报错测试或工具 | 典型原因 | 修复方法 |
|---|---|---|
| `TestCheckedInCatalogs`（`closure_test.go`） | 修改了 `extension.json`、注册函数签名或 `profile.json`，未重生成 `catalog_gen.go` | 对受影响 profile 运行 `extcatalog generate -profile <name>`。 |
| `i18n_guard_test.go` | `en.json` 与 `zh-Hans.json` 键集不等、`{param}` 不一致、键前缀不是 `<leaf>.` 或存在未引用的孤儿词条 | 对齐各语种 JSON 键与占位符，确认 Go 代码与词条键双向一一对应。 |
| `imports_test.go` / `anti_pileup_test.go` | 跨叶直接 `import` 其他叶包、在 `domains/**` 导入 `container/list` / `container/ring` / `singleflight`、新增包级可变 `map`/`slice`，或在公共包放入业务词条/DTO | 跨叶协作声明本地窄接口交由选集静态绑定；有界缓存/去重与单飞统一走 `contracts/infra/hotcache`；业务资产迁回所属叶。 |
| `localrelease`（`licenses.go`） | 生产二进制引入了非纯宽松白名单许可证（如 `MPL-2.0`、`GPL`/`AGPL`/`SSPL`）或无法自动识别的 `LICENSE`（`Review == true`） | 更换为符合纯宽松 SPDX 白名单的替代库，严禁带病放行传染性或不明协议依赖。 |
| `thin_entry_test.go` | 在 `extension.go` 注册函数中执行了 JSON 解析、文件/网络读取，或业务代码调用了 `context.WithValue` | 将运行时初始化移入 `Unit.Init` 或使用 `LazyCatalog`；上下文槽仅限 `contracts` 受控封装。 |
| `doccheck` | Markdown 相对路径拼写/大小写错误、标题锚点失配、源码行号越界，或在受控目录外新建了 `.md` 文件 | 按报错输出的 `file:line reason` 修正链接，确保文档位于 `backend/docs/` 五大标准分区内。 |

---

[← 文档中心](../README.md) · [下一篇：五进程运行维护与发布审计手册 →](operations-and-release.md)
