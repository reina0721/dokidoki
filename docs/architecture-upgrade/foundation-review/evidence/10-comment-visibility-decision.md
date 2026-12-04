# 批次 10　评论个性化过滤的二次会话校验

**已执行方案 1。** 依 2026-12-02 的严格策略授权，评论个性化过滤的会话校验遇到技术错误时终止读取，复用既有查询失败响应。封面签发和评论读取分别在各自的业务所有者处执行。[已批准的封面裁决](10-cover-authorization.md) · [本批实现记录](10-ingress-security.md)

## 已确认的代码路径

1. `GET /video/comment` 可以匿名读取。有完整会话输入时，评论用例会先做会话校验；这一步遇到错误就返回既有“用户校验未通过”响应。内置 Mongo 账户提供者只在查询成功且唯一匹配时才返回肯定裁决。[评论用例](../../../../backend/extensions/domains/video/comments/internal/discussion/list.go) · [账户会话实现](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/accounts/internal/store/session_check.go)
2. 第一次校验成功后，`domains.comments.read` 通过 `blocking.visibility@1` 取得评论过滤管线。屏蔽扩展会再次询问会话提供者。旧候选在这一步只检查布尔值。当前候选要求布尔裁决为真且没有错误，两项均满足后才读取该账户的屏蔽规则。首轮校验的拒绝分支和匿名调用均不经过这个组合。[读取端](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/internal/persistence/list.go) · [二次裁决](https://github.com/reina0721/dokidoki/blob/142908c623abd573bf72ae14a5c212aea559058c/backend/extensions/domains/community/blocking/internal/visibility/viewer.go)
3. 屏蔽端口已能传递错误。二次校验将错误传回时，评论用例复用原查询失败分支，HTTP 200、`success:false`、计数 0、空列表，且不发起后续屏蔽规则查询与评论聚合。旧候选下，相同组合仍可能返回成功的个性化列表。回切演练使用内置提供者。[过滤端口](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/blocking/internal/store/visibility.go) · [公开契约](../../../distill-spec.md)

## 方案记录

| 选项 | 仅对上述二次校验组合的处理 |
|---|---|
| **1　默认遇错终止，已采用** | 由屏蔽扩展原样向上返回技术错误。评论入口复用已有查询失败响应；过滤规则和评论列表的数据库读取均不执行。正常登录、匿名读取及第一次校验失败继续沿用各自路径。 |
| **2　默认保留旧结果，显式严格模式再终止** | 未切换的替代发行继续采用既有肯定裁决，同时把这个组合记为有限的技术故障。由屏蔽扩展持有显式模式，严格发行才应用上面的终止行为。内置 Mongo 提供者的正常输出一致。 |

实际消费端回归覆盖匿名、已证明身份、首次拒绝、二次返回错误及矛盾裁决。二次错误时屏蔽规则读取与评论聚合均为零。[消费端回归](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/comments/visibility_session_test.go)

本次仅改变二次校验出现矛盾裁决时的读取行为。10 → 09 → 10 的同库回切已以新候选重新执行，三个实际服务进程均通过就绪、授权读取并正常退出。[批次约定](../implementation.md) · [公开差异门禁](../gates.md)
