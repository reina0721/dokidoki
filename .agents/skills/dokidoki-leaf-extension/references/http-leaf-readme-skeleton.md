# HTTP 与流式扩展叶双资产骨架（`openapi.yaml` + `README.md`）

凡在 `extension.json` 中声明了 `transport.http.routes` 或 `transport.stream.routes` 的扩展叶，在叶根目录下同时维护实心 `openapi.yaml` 与颗粒化调用说明书 `README.md`（契约深度与行文语感分别遵循 [api-contract-and-usage-design](../../api-contract-and-usage-design/SKILL.md) 与 [direct-technical-writing](../../direct-technical-writing/SKILL.md)）。

## 1. `openapi.yaml` 实心契约要求

- 每个 HTTP 操作必须具备全局唯一的 `operationId` 与准确的 `summary`；
- `security` 仅引用 [`openapi-base.yaml`](../../../../backend/contracts/transport/openapi-base.yaml) 已注册的方案（`sessionCookie`、`bearerAuth`）：
  - `RequireBearerOnly` 路由仅声明 `- bearerAuth: []`，不声明 `sessionCookie`；
  - `RequireSession` / `RequireActiveSession` / `RequirePermission` 路由同时声明 `sessionCookie` 与 `bearerAuth`；
  - 匿名公开或 `Optional` 路由省略必选 `security`（或显式包含空对象 `{}`）；
- 所有解码 JSON 请求体的 `POST` / `PUT` / `PATCH` 操作须声明 `requestBody.content.application/json.schema`；所有返回 JSON 信封的 `200` / `201` 操作须声明 `responses["200"|"201"].content.application/json.schema`，且覆盖 `internal/http*` 中对应传输 DTO 的全部 `json:"..."` 字段。

## 2. 扩展叶 `README.md` 标准三节骨架

标题固定采用纯名词短标题（`doccheck` 与 `HTTPContractAndUsageFacet` 自动核验以下三个 `##` 二级标题、`openapi.yaml` 链接、路由 1:1 覆盖、权限码与 `<leaf>.*` 业务错误码闭环）：

````markdown
# <扩展中文名称>（`<manifest.id>`）

[← 业务域目录](../../../../docs/specs/domain-catalog.md) · [HTTP 协议与认证规范](../../../../docs/specs/http-and-auth.md) · [OpenAPI 契约](openapi.yaml)

<一句话直接陈述本扩展叶承载的核心业务边界、主体标识约定及关键跨叶协作端口，不写“本文档旨在介绍…”等自我指涉导语。>

## 接口与鉴权

| 方法与路径 | 鉴权与前置守卫 | 幂等与频控 | 说明 |
|---|---|---|---|
| `GET /api/v1/...` | `RequireSession`（Cookie / Bearer / PAT） | 只读 | ... |
| `POST /api/v1/...` | `RequireActiveSession`（非禁言；Cookie 写校验 `Origin`） | 非幂等 · `Guarded` 限流 | ... |
| `GET /api/v1/admin/...` | `RequireBearerOnly` + `<permission.code>` | 只读 · 直查主库 | ... |

## 能力详解与调用示例

### <能力一名称>

- **前置条件与调用时序**：<前置状态、权限/等级/合规要求；若涉及多步编排如直传授权、票据握手或草稿发布，按步骤列明先后衔接关系。>
- **参数与字段约束**：<关键路径参数（明确 `uid`/`videoId`/`DK1` 公开短号还是 `UUIDv7`）、查询参数、`PATCH` 三态或按枚举分支切换的必填字段、配额与字符上限。>
- **副作用与可见性**：<L1 缓存刷新窗口、持久审计记录或跨叶联动副作用。>

请求示例：

```http
POST /api/v1/... HTTP/1.1
Content-Type: application/json
Origin: https://dokidoki.example

{
  "field": "value"
}
```

响应示例（`201 Created`）：

```json
{
  "data": {
    "id": "0194a1b0-7c42-7000-8a10-3d2e1f004b12"
  },
  "meta": {
    "requestId": "9f82c1a0b4d24e7f9102c88e1d4a7b03"
  }
}
```

## 错误示范与排障

### <典型踩坑场景一：如高敏接口误传 Cookie / 主键类型混传 / 跳步提交 / 高危输入>

- **错误写法**：
  ```http
  ...
  ```
- **错误响应（`<HTTP Status>`）**：
  ```json
  {
    "error": {
      "code": "<leaf>.<reason>",
      "message": "..."
    }
  }
  ```
- **原因与正确写法**：<直接指出源码守卫拒绝根因及正确的调用/恢复方式。>

### 业务错误码对照

| 错误码 | HTTP 状态码 | 触发条件 | 客户端处理建议 |
|---|---|---|---|
| `<leaf>.<reason_a>` | `422` | ... | ... |
| `<leaf>.<reason_b>` | `409` | ... | ... |
````
