# HTTP 兼容判据与边缘投影

[专题总览](00-index.md) · [111 条逐路由原始响应](07-route-ledger.md) · [逐路由成功投影与补样缺口](07a-authenticated-coverage.md) · [集成协议](05-provider-boundaries.md) · [运维协议](06-config-cli.md) · [实施门禁](10-batches-and-gates.md)

## 核对范围

本次静态比对取三份互相独立的数据，即生产清单 `transport.http.routes` 的贡献 ID、测试硬编码的操作归属和匿名响应金样。三者的方法与路径集合相等，均为 111；包括两个显式 HEAD。夹具单独增加的 `GET /test-extension` 不计入生产。状态分布为 74 个 200、30 个 500、7 个 403；其中许多业务拒绝仍返回 200。状态分布只适用于该匿名输入。逐行表提供完整匿名实体、头、操作归属、内容会员和业务分支金样位置。静态一致性可以证明接口库存，验证新实现还需向两个真实进程发请求。[库存比对](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/route_inventory_test.go#L179) · [匿名比较器](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/route_wire_test.go#L27)

59 条内容路由另有会员、有 Origin、写方法传残缺 JSON 的测试；这些请求的结果为 39 个 400、17 个 200、2 个 204、1 个 500。25 个具名内容场景另检验带参数和空集等结果；它们是 25 个案例，同一路由可出现多次。身份、内容成功写、操作员与直接上传等还有独立测试。不能由这三组计数推导成功写、并发和重启路径已经全覆盖。[会员用例](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/route_wire_test.go#L90) · [25 个实参及状态检查](../../../backend/tests/compat/content_outcome_test.go#L26) · [身份成功用例](../../../backend/tests/compat/identity_wire_test.go#L28)

## 对外裁决

| 边界与证据 | 裁决与冻结内容 | 成本与验收方法 |
|---|---|---|
| HTTP 状态、头与实体。[比较器](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/tests/compat/route_wire_test.go#L37) · [JSON 入口](../../../backend/extensions/platform/webpolicy/internal/codec/write.go#L20) | 保持现状。按方法＋路径＋状态分支比较字节；冻结中文、大小写、键序、LF、null、缺席、空对象与空数组。Content-Type、长度、Cache-Control、Vary、CORS、暴露头、有序多值 Cookie 逐项相同。 | 每条以同一金样独立比较两端，再做差异比较。Date 单值可解析；动态票据、时钟和 ID 使用注入夹具，无法固定时从独立存储读出值按既有模板构造，禁止整体 JSON 解码重排。 |
| 注册、登录、self、撤权和 RBAC。[注册回执](../../../backend/tests/compat/identity_wire_test.go#L44) · [RBAC](../../../backend/tests/compat/identity_wire_test.go#L158) · [Origin](../../../backend/tests/compat/cookie_write_origin_test.go#L15) | 保持现状。注册实体中的 `UUID`、`uid`、`token` 跟已提交账号相符，五个有序 Cookie（含 hint 的字面值 `undefined`）；匿名登出和 self 均清六个 Cookie，其中 uid 各有 Lax 和 Strict。保留先身份/路径、再操作验证/准入的各路由顺序。 | 逐条验证 Cookie 的属性、失效时间、头缺席，数据库和审计结果也要对账。失效凭证、撤权与并发投票不能只断言 HTTP 200。 |
| 公开 ID 与历史字段。[评论映射](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/list.go#L109) · [标签](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/tags/internal/persistence/document.go#L55) · [动态字节](../../../backend/tests/compat/content_wire_test.go#L124) | 局部重构。外部 `_id`、`__v` 等逐路由保留类型、出现条件和嵌套层级；已有对象原样回传。历史 24-hex 输入继续解析、定位同一个逻辑对象。新行用稳定的对外 ID，表 PK 不序列化；适配器持久维护别名及唯一性。 | 对输入大小写、不可解析值、合法但不存在、同值不同历史类型、重启再查及页内遗漏逐例对照；扩展物理映射需要回填与冲突清单。 |
| 图片、视频直传与机密。[TUS 实现](../../../backend/extensions/domains/video/videos/internal/httpapi/stream_create.go#L23) · [上游线协议](../../../backend/tests/compat/tus_wire_test.go#L51) · [数据端回执](../../../backend/tests/compat/asset_transfer_capacity_test.go#L75) · [机密错误](../../../backend/extensions/domains/site/stagingsecrets/internal/http/response.go#L28) | 局部重构。`userAvatarUploadSignedUrl`、`signedUrl` 等旧 DTO 留在各 HTTP 边缘。`/video/tus` 成功 200、纯文本 `true`、Location 与 CORS 保留；`stream-media-id` 属于客户端随后访问的上传服务，替代数据端需复现。保留 `AWS Secret Manage` 的原始中文失败句。 | 真客户端脚本依次取票、上传、读远端响应、提交、查询播放资源；检验拒绝时零出站、失败头与成功头差别、非 ASCII 元数据。详见集成规格。 |
| 动态、资料审核、历史与互动。[动态缺资料](../../../backend/tests/compat/content_wire_test.go#L113) · [审核窗口](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/internal/store/reviews.go#L25) · [观看](../../../backend/tests/compat/watch_confirmation_test.go#L34) | 保持现状。测试同时断言候选总数、页内记录及顺序、缺资料、屏蔽方向、观察记录与显式进度。分页次序未充分定义的历史数据，先固定输入顺序与迁移遍历依据，见关系等价设计。 | 同一历史快照做两页相邻/跨页验证；对无序同值候选记录实际歧义，未经拍板不借切库纠正线上行为。 |
| 探针、HEAD、静态文本、协商与私有面。[探针](../../../backend/extensions/domains/site/probes/internal/http.go#L11) · [HEAD](../../../backend/tests/compat/server_test.go#L68) · [路由操作名](../../../backend/extensions/system/http/internal/router/build.go#L72) | 保持现状。`/healthz` 和 `/readyz` 用 application/json，无 LF，后者 no-store；写库不可用返回 503。HEAD 空实体。404、自动方法协商、私有指标与日志控制另收样本，不能占 111 条产品配额。 | 补测写库降级、恢复、listener 排空、私有端口开关与不同身份；区分 socket 实际响应和 httptest 记录器。 |

管理员审核分组与管理员删除分组共享同一成功分支，实际成功后可以返回 `success:false` 和“管理员通过动态分组信息更新审核成功”。兼容测试须分别核对 HTTP 字节、业务状态和审计结论。仅凭 JSON 布尔值判断事务成败会误判。[实际返回](../../../backend/extensions/domains/community/feedgroups/internal/http/members.go#L143) · [管理操作断言](../../../backend/tests/compat/audit_wire_test.go#L171)

## 把逐行基线变成双路径证据

对每行路由维护带归属的场景表。只读接口至少录入命中、空/缺席、无授权、畸形参数四种适用结果；写接口录入成功、业务拒绝、重复写/老凭证、事务确定失败、提交未决；非幂等外部动作加调用计数。逐例标注不适用原因，例如 HEAD 无 JSON 解析分支。已有金样逐字沿用，缺少的先向冻结的 Mongo 版本取样，再由域所有者核对持久状态、旧错误文本与独立断言。两后端的测试数据以语义场景维护；老 BSON 特例由 Mongo 私有导入器读取，关系库从等价的有类型快照播种。[身份字面量比较](../../../backend/tests/compat/identity_wire_test.go#L94) · [完整列表失败原子性](../../../backend/tests/compat/read_capacity_test.go#L22)

同一输入同时保存方法、路径、Origin、准入结果、出站次数、stdout/stderr 或原始 HTTP 头/实体、事前事后状态摘要。摘要剔除密钥、完整 Cookie、签名 URL；测试只在隔离夹具内核对秘密值。不得把实现输出自动覆盖金样。对外协议差异数须为零；未决定的排序/旧数据问题会阻止对应迁移批次。内部能力升 major 可以在外部零差异的同一次发行完成。[双路径完整链](09-end-to-end.md) · [跨叶对照](08-internal-matrix.md)
