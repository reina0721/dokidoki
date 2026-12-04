# 四象限自治扩展树（`extensions/`）

[← 后端总入口](../README.md) · [单叶自治与具名协议](../docs/architecture/extension-autonomy.md) · [研发与分层测试指南](../docs/guides/development-and-testing.md) · [20 业务域全景目录](../docs/specs/domain-catalog.md)

`backend/extensions/` 承载全部系统宿主、平台横切策略、业务领域与外部服务集成实现。每个扩展叶在自身目录内独立持有 `extension.json`（manifest format 2）、薄装配入口 `extension.go` 与私有 `internal/` 实现；**任何两个扩展叶之间严禁直接手写 `import`**（由 [`imports_test.go`](../tests/arch/imports_test.go) 与 [`named_production_test.go`](../tests/arch/named_production_test.go) 强制守护）。

## 目录布局与活代码参照模板

| 子目录 | 角色边界 | 直接参照的活代码模板 |
|---|---|---|
| `catalog/` | 六份静态发行选集（`profile.json`）及由工具生成的强类型装配代码（`catalog_gen.go`） | [`serverfull/profile.json`](catalog/serverfull/profile.json) · [`serverfull/catalog_gen.go`](catalog/serverfull/catalog_gen.go) |
| `assemble/` | 将选集声明翻译为微内核拓扑计划、执行图预检与绑定诊断 | [`assemble/plan.go`](assemble/plan.go) · [`assemble/bind.go`](assemble/bind.go) |
| `system/<name>/` | 宿主底层资源、配置源、HTTP 监听、数据库连接池（[`internal/dbconn`](internal/dbconn/connection.go)）、审计专库与遥测底座 | [`system/http`](system/http/extension.go) · [`system/config`](system/config/extension.go) · [`system/primitives`](system/primitives/extension.go) |
| `platform/<name>/` | 跨业务共享的无业务语义策略（CORS/语言协商/Responder、会话与权限码守卫、DTO 校验、正则安全、富模板编译、审计） | [`platform/webpolicy`](platform/webpolicy/extension.go) · [`platform/sessionguard`](platform/sessionguard/extension.go) · [`platform/expression`](platform/expression/extension.json) |
| `domains/<group>/<leaf>/` | 五大业务大类（`identity`、`community`、`library`、`video`、`site`）共 20 个自治叶：自持用例、`internal/locales/*.json`、`openapi.yaml` 与私有仓储 | 轻量探针 [`site/probes`](domains/site/probes/extension.go) · 受控密钥 [`site/secrets`](domains/site/secrets/extension.go) · 完整 CRUD [`community/blocking`](domains/community/blocking/extension.go) · 富邮件资源 [`verification/mailcopy`](domains/identity/verification/internal/mailcopy/embed.go) |
| `integrations/<name>/` | 五个外部上游适配器（图片直传、视频 TUS、视频搜索、邮件投递、密钥只读），隔离第三方 SDK 与凭据 | [`integrations/imageupload`](integrations/imageupload/extension.go) |

> 外部独立产品模块消费具名扩展清单的写法参照[外部发行具名扩展模板](../tests/arch/testdata/archive-bindings/README.md)。

## 清单声明与校验常用命令

在 `extension.json` 中使用 `"to"` 指定 `requires` / `contributes` / `accepts` 绑定的注册函数入参或导出字段，使用 `"from"` 指定 `provides` 绑定的具名返回值或导出字段；生命周期与配置分别通过 `"unitSink"` 与 `"settings"`（配合 `"loadMode"`）声明。

在 `backend/` 下执行以下命令检查端口绑定、重生成发行代码并运行快速静态守卫：

```powershell
# 查看指定选集中各单元的完整版本区间与具名绑定端点
.\tools\go.ps1 run ./tools/extcatalog describe -profile serverfull

# 修改 extension.json 或 profile.json 后重生成并校验绑定
.\tools\go.ps1 run ./tools/extcatalog generate -profile serverfull
.\tools\go.ps1 run ./tools/extcatalog check -profile serverfull

# 运行毫秒级静态架构、i18n 与反全局堆积守卫
.\tools\go.ps1 --task arch-static
```
