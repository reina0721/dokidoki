# 站点域的逐叶声明与物理文件

[专题索引](README.md) · [五域裁决与统计](03-domain-ledger.md) · [数据库设计](04-database-design.md) · [全局绑定账](09-binding-ledger.md)

同册分域：[社区](03a-community.md) · [身份](03b-identity.md) · [个人库与资产](03c-library.md) · [站点](03d-site.md) · [视频](03e-video.md)

基线 `b5b21ea`，此域有 3 份生产叶清单、4 个具名单元。本页的直接 Mongo 导入清点覆盖 14 个生产 Go 文件，命中 0 个，排除测试及 testdata。S、D、W、I、M、∅ 代表 serverfull、datamaintain、videoindexworker、videoindexops、maildeliveryops、minimal。具名输入、输出及贡献点取自现有清单，迁移后的边界与兼容条件见[五域裁决](03-domain-ledger.md)。

### site/greeting

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.greeting.http](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/greeting/extension.json#L12) | [RegisterHTTP](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/greeting/extension.go#L10) · 无能力输入 | 贡献 `transport.http.routes@1` out（4 项） |

该叶生产 Go 文件无 Mongo 驱动直接导入。第一张表列出其仍需保护的外部契约。

### site/probes

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.probes.http](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/probes/extension.json#L15) | [BindHTTP](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/probes/extension.go#L88) · `telemetry.observe@1` → in.Observer（可选） | 贡献 `transport.http.routes@1` in.Routes（GET /healthz、GET /readyz）；收集 `transport.http.probes@1` in.Checks |
| S [domains.probes.require-writer](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/probes/extension.json#L53) | [RequireWriter](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/probes/extension.go#L73) · `storage.write-readiness@1` → in.Writable | 贡献 `transport.http.probes@1` in.Probes（storage.write） |

该叶生产 Go 文件无 Mongo 驱动直接导入。第一张表列出其仍需保护的外部契约。

**本叶清单未选作注册入口的根包装**。[Bind](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/probes/extension.go#L96)、[RegisterHTTP](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/probes/extension.go#L107)。仅此一条不能证明无其他嵌入调用；用正常选集、仓内调用和兼容测试分别判断删除或迁移。

### site/stagingsecrets

| 选集与 unit | 绑定入口与输入 | 输出与插槽 |
|---|---|---|
| S [domains.stagingsecrets.http](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/stagingsecrets/extension.json#L14) | [BindAdmission](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/site/stagingsecrets/extension.go#L39) · `secrets.read@1` → in.Secrets、`sessionguard.decisions@1` → in.Decisions、`webpolicy.json@1` → in.JSON、`audit.recorder@1` → in.Audit（可选）、`admission.policy@1` → in.Admission（可选） | 贡献 `transport.http.routes@1` in.Routes（GET /secret/getStgEnvBackEndSecret） |

该叶生产 Go 文件无 Mongo 驱动直接导入。第一张表列出其仍需保护的外部契约。
