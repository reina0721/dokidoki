# 四象限自治扩展树（`extensions/`）

[← 后端总入口](../README.md) · [单叶自治与具名协议](../docs/architecture/extension-autonomy.md) · [研发与分层测试指南](../docs/guides/development-and-testing.md) · [56 业务域目录](../docs/specs/domain-catalog.md)

`backend/extensions/` 承载全部系统宿主、平台横切策略、业务领域与外部服务集成实现。每个扩展叶在自身目录内独立持有 `extension.json`（manifest format 2）、薄装配入口 `extension.go` 与私有 `internal/` 实现；**任何两个扩展叶之间严禁直接手写 `import`**（由 [`imports_test.go`](../tests/arch/imports_test.go) 与 [`named_production_test.go`](../tests/arch/named_production_test.go) 强制守护）。

## 目录结构

| 子目录 | 角色边界 | 源码示例 |
|---|---|---|
| `catalog/` | 十份静态发行选集（`profile.json`）及由工具生成的强类型装配代码（`catalog_gen.go`） | [`serverfull/profile.json`](catalog/serverfull/profile.json) · [`serverfull/catalog_gen.go`](catalog/serverfull/catalog_gen.go) |
| `assemble/` | 将选集声明翻译为微内核拓扑计划、执行图预检与绑定诊断 | [`assemble/plan.go`](assemble/plan.go) · [`assemble/bind.go`](assemble/bind.go) |
| `system/<name>/` | 宿主底层资源、Tier 0 启动配置、多库存储路由（[`system/storage`](system/storage/extension.go)）、动态配置控制面（[`system/controlconfig`](system/controlconfig/extension.go)）、文档/关系库连接池（[`internal/docconn`](internal/docconn/connection.go)、[`internal/sqlconn`](internal/sqlconn/connection.go)）、多引擎作业与审计底座 | [`system/http`](system/http/extension.go) · [`system/storage`](system/storage/extension.go) · [`system/controlconfig`](system/controlconfig/extension.go) |
| `platform/<name>/` | 跨业务共享的无业务语义策略（CORS/语言协商/Responder、会话与权限码守卫、DTO 校验、正则安全、富模板编译、审计） | [`platform/webpolicy`](platform/webpolicy/extension.go) · [`platform/sessionguard`](platform/sessionguard/extension.go) · [`platform/expression`](platform/expression/extension.json) |
| `domains/<group>/<leaf>/` | 六大业务大类（`identity`、`community`、`library`、`video`、`site`、`realtime`）共 56 个自治叶：自持用例、`internal/locales/*.json`、实心 `openapi.yaml`、调用说明书 `README.md` 与私有仓储 | 轻量探针 [`site/probes`](domains/site/probes/extension.go) · 受控密钥 [`site/secrets`](domains/site/secrets/extension.go) · 完整 CRUD [`community/blocking`](domains/community/blocking/extension.go) · 富邮件资源 [`verification/mailcopy`](domains/identity/verification/internal/mailcopy/embed.go) |
| `integrations/<name>/` | 十九路外部上游适配器（对象/图片直传、视频 TUS、搜索、邮件投递、密钥只读、PubSub 集群唤醒等），隔离第三方 SDK 与凭据 | [`integrations/imageupload`](integrations/imageupload/extension.go) · [`integrations/pubsub`](integrations/pubsub/extension.go) |

> 外部独立产品模块消费具名扩展清单的写法参照[外部发行具名扩展模板](../tests/arch/testdata/archive-bindings/README.md)。

## 清单声明与校验

在 `extension.json` 中使用 `"to"` 指定 `requires` / `contributes` / `accepts` 绑定的注册函数入参或导出字段，使用 `"from"` 指定 `provides` 绑定的具名返回值或导出字段；生命周期与配置分别通过 `"unitSink"` 与 `"settings"`（配合 `"loadMode"`）声明。

```sh
# 查看指定选集中各单元的版本区间与具名绑定端点
./tools/go run ./tools/extcatalog describe -profile serverfull

# 修改 extension.json 或 profile.json 后重生成并校验绑定
./tools/go run ./tools/extcatalog generate -profile serverfull
./tools/go run ./tools/extcatalog check -profile serverfull

# 运行静态架构与多语言边界检查
make arch-static
```
