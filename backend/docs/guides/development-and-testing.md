# 开发与测试

[← 文档首页](../README.md) · [下一篇：运行维护与发布 →](operations-and-release.md)

## 工作区准备

仓库包含 `backend/kernel`、`backend/contracts` 与 `backend` 三个本地 Go 模块。首次克隆或切换分支后，在 `backend/` 下生成本地工作区配置 `.cache/go.work`（所有编译缓存、模块缓存与临时测试数据均隔离在 `backend/.cache/`，不写入系统全局目录，详见 [`tools/devgo/README.md`](../../tools/devgo/README.md)）：

```sh
cd backend
make prepare
```

也可使用支持 Dev Container 的编辑器打开仓库根目录（[`.devcontainer/devcontainer.json`](../../../.devcontainer/devcontainer.json)），容器启动后会自动完成 Go 工作区初始化，不强依赖外部数据库容器。跨平台多端并行联调与 Go 后端热重启（Air 自动监听 Go 源码及 `//go:embed` 静态模板增量重编并平滑切换）统一由 [`dev-scaffold/`](../../../dev-scaffold/README.md) 编排，执行 `docker compose up --watch` 即可拉起。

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

验证按隔离边界与执行成本分为四层（实现见 [`tools/devgo/main.go`](../../tools/devgo/main.go) 与 [`tools/testgate/main.go`](../../tools/testgate/main.go)）：

| 层级 | 适用场景 | 外部依赖 | 命令（`backend/` 下） |
|---|---|---|---|
| **Tier 1 · 单叶与静态守卫** | 修改单叶逻辑、DTO、词条、导入边界或测试卫生 | 无 | ① 单包测试：`./tools/go --fast test -count=1 ./extensions/domains/<group>/<leaf>/...`<br>② 静态边界检查：`make arch-static`（或 `make test-l1`） |
| **Tier 2 · O(1) 冷构建与删叶** | 验证独立内核消费、外部模块装配、整片物理删叶与叶替换 | 无 | `make verify-cold`（`tests/archcold`） |
| **Tier 3 · 全量核心与竞态** | 按依赖图增量检验，或三模块全量单测与竞态检测 | 无 | ① 自动增量：`make gate-auto`<br>② 选集与类型校验：`make vet`<br>③ 契约与文档：`make surface-check`、`make doccheck`<br>④ 全量核心验收：`make verify`、`make race`、`make release-audit` |
| **Tier 4 · 外置存储适配器** | 修改 PostgreSQL 或 MongoDB 驱动、跨引擎迁移及最小权限隔离用例 | 对应外置引擎容器 | PostgreSQL：`make verify-postgres`（需 `DOKIDOKI_TEST_POSTGRES_URI`）<br>MongoDB：`make verify-mongo`（需 `DOKIDOKI_TEST_MONGODB_URI` 与 `DOKIDOKI_TEST_MONGOD_EXE`） |

### 本地零外库默认测试与可选外置适配器
全站 64 个业务域、控制面（`system/controlconfig`）、队列（`system/jobs`）、审计（`system/auditstore`）、事件总线（`system/eventbus`）、`cmd/server`、`cmd/server-lite` 以及 `tests/compat` 默认使用内嵌纯 Go SQLite（`t.TempDir()` 隔离文件），无需启动 Docker 或任何外部数据库即可直接通过 `make verify`、`make race` 与 `make verify-cold`。

修改特定外置数据库驱动或跨引擎迁移逻辑时，可通过 [`compose.dev.yaml`](../../compose.dev.yaml) 按需拉起与 CI（[`.github/workflows/backend.yml`](../../../.github/workflows/backend.yml)）一致的 PostgreSQL 17 或 MongoDB 8.0 实例，并运行对应构建标签套件（`-tags postgres` 或 `-tags mongodb`）：

```sh
# 按需验证 PostgreSQL 适配器与跨引擎迁移
make dev-postgres-up
export DOKIDOKI_TEST_POSTGRES_URI="postgres://dokidoki:dokidoki_test_password@127.0.0.1:5432/dokidoki_test?sslmode=disable"
make verify-postgres

# 按需验证 MongoDB 适配器与跨引擎迁移
make dev-mongo-up
export DOKIDOKI_TEST_MONGODB_URI="mongodb://127.0.0.1:27017/?replicaSet=dokidoki-test"
export DOKIDOKI_TEST_MONGOD_EXE="/path/to/mongod"
make verify-mongo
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
