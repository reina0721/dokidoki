# 批次 10　视频封面签发遇到矛盾鉴权结果时的默认裁决

**2026-12-02 已批准方案 1。** 身份校验报告技术错误时，视频封面签发默认走原有校验失败分支。 涉及一个实际运行的入口 `GET /video/cover/preUpload`。入口从会话服务取得布尔裁决和技术错误。内置账户存储只在匹配成功且数据库查询无误时给出通过。可替换会话提供者的 Go 接口在类型上允许同时返回通过与错误，08 的定向回归已覆盖这一组合。[生产路由绑定](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/transfer.go) · [封面签发](../../../../backend/extensions/domains/video/videos/internal/httpapi/cover_upload.go) · [内置存储](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/session_check.go)

| 裁决 | 这一组合的可观察行为 |
|---|---|
| 本批前的实际行为 | 内部观测记录依赖故障。签发器仍被调用一次；受控提供者签发成功时，公开响应为 HTTP 200、`success:true`，包含既有上传字段。 |
| 方案 1，默认遇错拒绝 | 该请求复用已有身份校验失败分支，HTTP 200、`success:false`，签发器调用零次。正常成功和其他既有失败分支保持原契约。 |
| 方案 2，默认保留兼容观察 | 默认继续既有布尔裁决与内部故障观测；只有显式选择严格策略的部署，对这个组合走身份校验失败分支。两种策略分别验证。 |

08 已冻结旧输出和副作用次数。10 的独立验收要求“授权故障拒绝”，实施约定要求单独批准任何新增拒绝。批准范围为替代提供者返回矛盾裁决时的默认值。现有回归可直接比对公开响应和签发次数，无需生产凭据或线上请求。[冻结回归](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/httpapi/transfer_test.go) · [08 的回切约束](08-wire-failures.md) · [10 的批次门禁](../implementation.md)

浏览器来源、防刷阈值、bcrypt 成本及转发代理是不同的部署策略。这项决定只适用于上述封面签发裁决。现有 `CORS_ALLOWED_ORIGINS` 用于浏览器跨域响应，`TELEMETRY_TRUSTED_PEERS` 用于追踪上下文的接收；两者均不能作为写操作或转发来源已经获准的证据。[运行与安全专题](../runtime-security.md)
