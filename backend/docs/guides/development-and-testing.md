# 开发与测试

[← 文档首页](../README.md) · [下一篇：运行维护与发布 →](operations-and-release.md)

## 工作区准备

仓库包含 `backend/kernel`、`backend/contracts` 与 `backend` 三个本地 Go 模块。首次克隆或切换分支后，在 `backend/` 下生成本地工作区配置 `.cache/go.work`（所有编译缓存、模块缓存与临时测试数据均隔离在 `backend/.cache/`，不写入系统全局目录，详见 [`tools/devgo/README.md`](../../tools/devgo/README.md)）：

```sh
cd backend
make prepare
```

也可使用支持 Dev Container 的编辑器打开仓库根目录（[`.devcontainer/devcontainer.json`](../../../.devcontainer/devcontainer.json)），容器启动后会自动拉起 MongoDB 8.0 副本集并完成工作区初始化。

---

## 开发业务扩展

业务研发封闭在目标扩展目录 `backend/extensions/domains/<group>/<leaf>/` 内完成：

1. **领域用例（`internal/<domain>/`）**：
   - 使用纯 Go 结构体接收显式认证主体（如 `accountId`、`uid`）与参数，`ctx` 作为首个参数向下传递；
   - 返回强类型结果或领域状态枚举，不引入 `net/http`，不硬编码面向用户的文案，不将底层驱动错误直接作为公开消息返回。
2. **多语言词条（`internal/locales/`）**：
   - 在 `en.json`、`zh-Hans.json`、`zh-Hant.json`、`ja.json` 与 `ko.json` 中同步维护以 `<leaf>.` 开头的语义键，保持各语种键集与 `{param}` 占位符一致；
   - 通过 `embed.go` 导出 `expression.LazyCatalog("<leaf>", files)`（详见[多语言与表达](../specs/i18n-and-expression.md)）。
3. **HTTP 路由与 DTO（`internal/http/` 或 `internal/httpapi/`）**：
   - 使用 `platform/webpolicy` 的 `Responder` 解码请求并写出 `Envelope[T]` 或 `ErrorEnvelope`；
   - 对写操作按需附加 `transport.CookieMutation` 与逻辑权限码 `Route.Permission`（详见[HTTP 协议与认证权限](../specs/http-and-auth.md)）。
4. **引擎无关仓储与准备项（`internal/store/`）**：
   - 消费作用域路由的 `datastore.store@1` 并向 `datastore.schemas@1` 贡献幂等表/索引定义，持久化结构体统一使用 `store:"..."` 标签（零数据库驱动导入，详见[存储拓扑与持久契约](../specs/storage-and-datastore.md)）；
   - 单测使用 `tests/support/datastoretest.NewStore` 默认在纯 Go SQLite 上运行，并支持通过 `DOKIDOKI_TEST_DATASTORE_DRIVER=mongodb|postgresql` 无缝切换目标引擎复验。
5. **契约、调用说明与清单（`openapi.yaml` + `README.md` + `extension.json` + `extension.go`）**：
   - 在本叶 `openapi.yaml` 完整声明请求/响应 DTO Schema、操作标识与 `security` 方案（[`tools/extcatalog/openapi.go`](../../tools/extcatalog/openapi.go) 基于 YAML 1.2 AST 拼装并静态校验组件冲突、安全方案与本地 `$ref` 引用）；
   - 在本叶 `README.md` 同步维护 `接口与鉴权`、`能力详解与调用示例` 与 `错误示范与排障` 三节调用说明，由 [`context_sync_facets_test.go`](../../tests/arch/context_sync_facets_test.go) 对路由、权限码、传输 DTO 字段与业务错误码执行静态双向对账；
   - 若新增跨叶依赖或新单元，在 `extension.json`（manifest format 2）补齐具名 `to` / `from` 映射，并在 `extension.go` 中完成构造委派。
6. **生成静态绑定（仅在改动 `extension.json` 或 `profile.json` 时执行）**：
   ```sh
   ./tools/go run ./tools/extcatalog generate -profile serverfull
   ./tools/go run ./tools/extcatalog check -profile serverfull
   ```

### 第三方依赖准入条件
业务扩展不在 `extensions/domains/**` 内重复实现淘汰链表或直接导入 `golang.org/x/sync/singleflight`（统一使用 `contracts/infra/hotcache`）。基础设施扩展 `internal/` 或工程工具 `tools/` 引入开源库时须满足五项条件：
1. **零 CGO 纯 Go 编译**（支持 `CGO_ENABLED=0` 多架构构建）；
2. **宽松 SPDX 许可证白名单**（仅限 `MIT`、`MIT-0`、`Apache-2.0`、`BSD-2-Clause`、`BSD-3-Clause`、`ISC`、`0BSD`、`Unlicense`、`CC0-1.0`、`BlueOak-1.0.0`；[`tools/localrelease/licenses.go`](../../tools/localrelease/licenses.go) 在 `make release-audit` 中自动拦截非白名单协议）；
3. **可控生命周期**：无包级 `init()` 全局副作用与失控后台协程，异步任务纳入宿主 `Quiesce`/`Defer` 排空；
4. **可注入时钟**：过期与退避单测不依赖 `time.Sleep`；
5. **私有封装**：第三方符号封闭在所属模块 `internal/` 或 `tools/` 内，`contracts/`、`extension.go` 与跨叶 `api/` 不暴露第三方类型。

---

## 分层测试

日常验证按变更影响面分为三级（实现见 [`tools/devgo/main.go`](../../tools/devgo/main.go) 与 [`tools/testgate/main.go`](../../tools/testgate/main.go)）：

| 层级 | 适用场景 | 耗时量级 | 依赖副本集 | 命令（`backend/` 下） |
|---|---|---|---|---|
| **L1 · 单叶与静态检查** | 修改单叶内部逻辑、DTO、词条或局部工具 | **5–15 秒** | **否** | ① 单包测试：`./tools/go --fast test -count=1 ./extensions/domains/<group>/<leaf>/...`<br>② 静态边界检查：`make arch-static`（或 `make test-l1`） |
| **L2 · 批次影响面** | 修改 `extension.json`、跨叶 `api/`、存储查询或提交前验证 | **1–3 分钟** | 按需 | ① 自动依赖图增量检查：`make gate-auto`<br>② 全选集与类型检查：`make vet`<br>③ 定向协议测试：`./tools/go --fast test -count=1 ./tests/compat -run <Pattern>`<br>④ 表面锁与文档检查：`make surface-check`、`make doccheck` |
| **L3 · 完整验收** | 触碰共享底座或合入主干前全量验证 | **10–25 分钟** | **是** | 依次执行：`make verify`、`make race`、`make release-audit`、`make doccheck` |

### 本地存储与副本集环境
全站 64 个业务域、控制面（`system/controlconfig`）、队列（`system/jobs`）、审计（`system/auditstore`）、事件总线（`system/eventbus`）以及 `tests/compat` 协议与端到端套件默认使用内嵌纯 Go SQLite（`t.TempDir()` 隔离文件），无需启动 Docker 或任何外部数据库即可直接运行全量扩展单测与端到端启动测试。

涉及 `integrations/datastore_mongo` 原生驱动、SQLite ↔ MongoDB 在线跨引擎迁移及最小权限副本集隔离演练（`tools/retentionviews`、`tools/recoverydrill`）时，可通过 [`compose.dev.yaml`](../../compose.dev.yaml) 一键启动与 CI（[`.github/workflows/backend.yml`](../../../.github/workflows/backend.yml)）一致的 MongoDB 8.0 副本集；运行隔离权限用例时还需指定 `mongod` 二进制路径：

```sh
make dev-db-up
export DOKIDOKI_TEST_MONGODB_URI="mongodb://127.0.0.1:27017/?replicaSet=dokidoki-test"
export DOKIDOKI_TEST_MONGOD_EXE="/path/to/mongod"
make verify
```

测试框架会为每个用例创建独立命名的临时数据库并在结束后自动清理。

---

## 常见门禁报错排查

| 报错测试或工具 | 原因 | 处理方式 |
|---|---|---|
| `TestCheckedInCatalogs`（`closure_test.go`） | 修改了 `extension.json`、注册函数签名或 `profile.json`，未重生成 `catalog_gen.go` | 运行 `./tools/go run ./tools/extcatalog generate -profile <name>`。 |
| `i18n_guard_test.go` | 多语种 JSON 键集或 `{param}` 占位符不一致、键前缀非 `<leaf>.` 或存在未引用词条 | 对齐各语种 JSON 键与占位符，确认 Go 代码与词条键一一对应。 |
| `imports_test.go` / `anti_pileup_test.go` | 跨叶直接 `import` 其他扩展包、新增包级可变 `map`/`slice`，或在公共包放入业务 DTO/词条 | 跨叶协作声明本地窄接口交由选集静态绑定；有界缓存使用 `contracts/infra/hotcache`；业务资产迁回所属叶。 |
| `tooling_governance_test.go` | 新增了未受管脚本，或修改工具/参数后未同步更新文档与 Skill 中的命令 | 将脚本逻辑收口进 `tools/devgo` 或 `tools/*`，并同步更新报错指出的命令引用。 |
| `localrelease`（`licenses.go`） | 引入了非白名单许可证依赖或无法自动识别的 `LICENSE` | 更换为符合宽松 SPDX 白名单的替代库。 |
| `thin_entry_test.go` | 在 `extension.go` 注册函数中执行了 I/O 或 JSON 解析，或业务代码调用了 `context.WithValue` | 将运行时初始化移入 `Unit.Init` 或使用 `LazyCatalog`；上下文槽仅由 `contracts` 封装。 |
| `context_sync_facets_test.go` | 扩展叶 HTTP 路由、权限码、传输 DTO `json` 字段或业务错误码与同目录 `openapi.yaml` / `README.md` 或 `domain-catalog.md` 失步 | 按报错指出的字段名、错误码或路由项同步更新所属叶 `openapi.yaml`、`README.md` 或业务域目录索引。 |
| `doccheck` | Markdown 链接、锚点或源码行号失效，文档落位不合规，或标题含旁白口号词汇 | 按报错输出的 `file:line reason` 修正链接、位置或标题表述。 |

---

[← 文档首页](../README.md) · [下一篇：运行维护与发布 →](operations-and-release.md)
