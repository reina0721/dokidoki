# 111 个显式路由与十项 Mongo 启动准备

路由以当前 `app.requiredRoutes` 中的“方法 + 路径”二元组为键，用 `handler.Owner*` 对应实际入口构造器。全量发行保留 107 个业务接口（38 GET、51 POST、18 DELETE），另有两个显式 HEAD 和两个探针 GET。框架为其他路径回退的 HEAD、自动协商的 OPTIONS、404/405/501 单独验收。表中“接管叶”使用扩展简称，完整路径为 `backend/extensions/domains/<业务大类>/<叶名>/`。阶段表示该叶接管路由的时间。索引准备在下半部分按原启动执行顺序列出。[业务大类与目标目录树](../README.md#目标目录树) · [当前发行清单](../../../backend/internal/app/inventory.go) · [全部 owner 及构造器](../../../backend/internal/handler/routes.go) · [协议的 107 行](../../distill-spec.md)

## 逐条路由与调用端

“网页”“控制台”链接直达固定参考提交的 API 封装，表示源码引用。107 项中网页引用 73 项，控制台引用 18 项，共有 8 项，并集 83 项。两端都未见引用的 24 项亦保留。User 各行取规范末列的端标记。其余按规范「客户端调用核对」及两端实际封装判定，用例沿用规范末列。两个发码 URL 的尾空格按浏览器解析口径计，TUS 上传地址注册只计一次。`U` 表示 uuid + token，`I` 表示 uid + token。具体 RBAC 主体、请求体、Cookie 回退、分页、失败字段按各行用例及原规范复核。[固定参考提交](../../../.references/AGENTS.md) · [调用端计数依据](../../distill-spec.md#客户端调用核对)

| 显式方法与路径 | 旧 owner | 接管叶与阶段 | 身份与访问 | 调用端 | 原契约测试 |
| --- | --- | --- | --- | --- | --- |
| `GET /` | `hello` | `greeting` · P2 | 公开 | 两端未见 | [现有用例](../../../backend/internal/handler/server_test.go) |
| `GET /02/koa/hello` | `hello` | `greeting` · P2 | 公开 | 两端未见 | [现有用例](../../../backend/internal/handler/server_test.go) |
| `HEAD /` | `hello` | `greeting` · P2 | 公开 | 显式 HEAD | [宿主用例](../../../backend/internal/handler/server_test.go) |
| `HEAD /02/koa/hello` | `hello` | `greeting` · P2 | 公开 | 显式 HEAD | [宿主用例](../../../backend/internal/handler/server_test.go) |
| `GET /healthz` | `probes` | `probes` · P2 | 公开 | 运维探针 | [宿主用例](../../../backend/internal/handler/server_test.go) |
| `GET /readyz` | `probes` | `probes` · P2 | 公开 | 运维探针 | [宿主用例](../../../backend/internal/handler/server_test.go) |
| `POST /rbac/createRbacApiPath` | `rbac` | `rbac` · P3 | RBAC + 会话 | [控制台](../../../.references/console/src/api/Rbac/RbacController.ts) | [现有用例](../../../backend/internal/handler/rbac_test.go) |
| `DELETE /rbac/deleteRbacApiPath` | `rbac` | `rbac` · P3 | RBAC + 会话 | [控制台](../../../.references/console/src/api/Rbac/RbacController.ts) | [现有用例](../../../backend/internal/handler/rbac_test.go) |
| `GET /rbac/getRbacApiPath` | `rbac` | `rbac` · P3 | RBAC + 会话 | [控制台](../../../.references/console/src/api/Rbac/RbacController.ts) | [现有用例](../../../backend/internal/handler/rbac_test.go) |
| `POST /rbac/createRbacRole` | `rbac` | `rbac` · P3 | RBAC + 会话 | [控制台](../../../.references/console/src/api/Rbac/RbacController.ts) | [现有用例](../../../backend/internal/handler/rbac_test.go) |
| `DELETE /rbac/deleteRbacRole` | `rbac` | `rbac` · P3 | RBAC + 会话 | [控制台](../../../.references/console/src/api/Rbac/RbacController.ts) | [现有用例](../../../backend/internal/handler/rbac_test.go) |
| `GET /rbac/getRbacRole` | `rbac` | `rbac` · P3 | RBAC + 会话 | [控制台](../../../.references/console/src/api/Rbac/RbacController.ts) | [现有用例](../../../backend/internal/handler/rbac_test.go) |
| `POST /rbac/updateApiPathPermissionsForRole` | `rbac` | `rbac` · P3 | RBAC + 会话 | [控制台](../../../.references/console/src/api/Rbac/RbacController.ts) | [现有用例](../../../backend/internal/handler/rbac_test.go) |
| `POST /rbac/adminUpdateUserRole` | `rbac` | `rbac` · P3 | RBAC + 管理员会话 | [网页](../../../.references/web/composables/api/Rbac/RbacController.ts)、[控制台](../../../.references/console/src/api/Rbac/RbacController.ts) | [现有用例](../../../backend/internal/handler/rbac_test.go) |
| `GET /rbac/adminGetUserRolesByUid` | `rbac` | `rbac` · P3 | RBAC + 管理员会话 | [控制台](../../../.references/console/src/api/Rbac/RbacController.ts) | [现有用例](../../../backend/internal/handler/rbac_test.go) |
| `GET /secret/getStgEnvBackEndSecret` | `secrets` | `stagingsecrets` · P3 | RBAC + 管理员会话。运行环境限 dev/prod | [控制台](../../../.references/console/src/api/Secret/ConsoleSecretController.ts) | [现有用例](../../../backend/internal/handler/secrets_test.go) |
| `POST /user/registering` | `accounts` | `accounts` · P3 | 公开，邮箱验证码、邀请码 | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `POST /user/login` | `accounts` | `accounts` · P3 | 公开，按账户状态二次验证 | [网页](../../../.references/web/composables/api/User/UserController.ts)、[控制台](../../../.references/console/src/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `GET /user/existsCheck` | `accounts` | `accounts` · P3 | 公开 | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `POST /user/update/email` | `accounts` | `accounts` · P3 | U | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `GET /user/check` | `accounts` | `accounts` · P3 | I | [网页](../../../.references/web/composables/api/User/UserController.ts)、[控制台](../../../.references/console/src/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `GET /user/logout` | `accounts` | `accounts` · P3 | U，缺失或失效时幂等成功 | [网页](../../../.references/web/composables/api/User/UserController.ts)、[控制台](../../../.references/console/src/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `POST /user/createInvitationCode` | `accounts` | `invitations` · P3 | I | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `GET /user/myInvitationCode` | `accounts` | `invitations` · P3 | I | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `POST /user/checkInvitationCode` | `accounts` | `invitations` · P3 | 公开 | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `GET /user/getUserByInvitationCode` | `accounts` | `invitations` · P3 | U + RBAC | 两端未见 | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `POST /user/update/password` | `accounts` | `accounts` · P3 | U | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `POST /user/forgot/password` | `accounts` | `accounts` · P3 | 公开，邮箱验证码 | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_account_test.go) |
| `POST /user/createTotpAuthenticator` | `factors` | `verification` · P3 | U | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_factor_test.go)、[补充用例](../../../backend/internal/service/user_factor_test.go) |
| `POST /user/confirmUserTotpAuthenticator` | `factors` | `verification` · P3 | U | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_factor_test.go)、[补充用例](../../../backend/internal/service/user_factor_test.go) |
| `DELETE /user/deleteTotpAuthenticatorByTotpVerificationCodeController` | `factors` | `verification` · P3 | U | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_factor_test.go)、[补充用例](../../../backend/internal/service/user_factor_test.go) |
| `POST /user/createEmailAuthenticator` | `factors` | `verification` · P3 | U | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_factor_test.go)、[补充用例](../../../backend/internal/service/user_factor_test.go) |
| `DELETE /user/deleteUserEmailAuthenticator` | `factors` | `verification` · P3 | U | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_factor_test.go)、[补充用例](../../../backend/internal/service/user_factor_test.go) |
| `GET /user/checkUserHave2FAByEmail` | `factors` | `verification` · P3 | 公开 | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_factor_test.go)、[补充用例](../../../backend/internal/service/user_factor_test.go) |
| `GET /user/checkUserHave2FAByUUID` | `factors` | `verification` · P3 | U | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_factor_test.go)、[补充用例](../../../backend/internal/service/user_factor_test.go) |
| `POST /user/sendGeneral2FAEmailVerificationCode` | `factors` | `verification` · P3 | U | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_factor_test.go)、[补充用例](../../../backend/internal/service/user_factor_test.go) |
| `POST /user/sendGeneralEmailVerificationCode` | `factors` | `verification` · P3 | 公开，可选 U。提供完整凭据时会校验 | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_factor_test.go)、[补充用例](../../../backend/internal/service/user_factor_test.go) |
| `POST /user/update/info` | `profiles` | `profiles` · P3 | U + RBAC | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `POST /user/self` | `profiles` | `profiles` · P3 | U，可回退 body | [网页](../../../.references/web/composables/api/User/UserController.ts)、[控制台](../../../.references/console/src/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `POST /user/getUserBootstrapDataByHintController` | `profiles` | `profiles` · P3 | uid + hint，可回退 body | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `GET /user/info` | `profiles` | `profiles` · P3 | 公开，可选 U | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `GET /user/exists` | `profiles` | `profiles` · P3 | 公开 | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `POST /user/settings` | `profiles` | `profiles` · P3 | U，可回退 body | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `POST /user/settings/update` | `profiles` | `profiles` · P3 | I | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `GET /user/checkUsername` | `profiles` | `profiles` · P3 | 公开 | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `GET /user/blocked/info` | `profiles` | `profiles` · P3 | U + RBAC | [网页](../../../.references/web/composables/api/User/UserController.ts)、[控制台](../../../.references/console/src/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `GET /user/adminGetUserInfo` | `profiles` | `profiles` · P3 | U + RBAC | [网页](../../../.references/web/composables/api/User/UserController.ts)、[控制台](../../../.references/console/src/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `POST /user/adminEditUserInfo` | `profiles` | `profiles` · P3 | U + RBAC | [控制台](../../../.references/console/src/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `POST /user/approveUserInfo` | `profiles` | `profiles` · P3 | U + RBAC | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `POST /user/adminClearUserInfo` | `profiles` | `profiles` · P3 | U + RBAC | [网页](../../../.references/web/composables/api/User/UserController.ts)、[控制台](../../../.references/console/src/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `POST /user/adminRotationAllUserDataBootstrapHintController` | `profiles` | `profiles` · P3 | U + RBAC | 两端未见 | [现有用例](../../../backend/internal/handler/user_profile_test.go) |
| `GET /user/avatar/preUpload` | `avatar` | `avatars` · P3 | I | [网页](../../../.references/web/composables/api/User/UserController.ts) | [现有用例](../../../backend/internal/handler/user_avatar_test.go) |
| `POST /block/user` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `POST /block/hideuser` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `POST /block/tag` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `POST /block/keyword` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `POST /block/regex` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `DELETE /block/delete/user` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `DELETE /block/delete/hideuser` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `DELETE /block/delete/tag` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `DELETE /block/delete/keyword` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `DELETE /block/delete/regex` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `GET /block/list` | `block` | `blocking` · P4 | 会话 | [网页](../../../.references/web/composables/api/BlockList/BlockController.ts) | [现有用例](../../../backend/internal/handler/block_test.go) |
| `POST /video/upload` | `video-management` | `videos` · P5 | RBAC 取 uid，uid、token 会话 | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_management_test.go) |
| `DELETE /video/delete` | `video-management` | `videos` · P5 | RBAC 取 uid，uid、token 会话 | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_management_test.go) |
| `GET /video/pending` | `video-management` | `videos` · P5 | RBAC 取 uid，uid、token 会话 | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_management_test.go) |
| `POST /video/pending/approved` | `video-management` | `videos` · P5 | RBAC 取 uid，uid、token 会话 | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_management_test.go) |
| `GET /video/home` | `video-read` | `videos` · P5 | 公开，可选 uid、uuid、user-data-bootstrap-hint | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_read_test.go) |
| `GET /video/exists` | `video-read` | `videos` · P5 | 公开 | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_read_test.go) |
| `GET /video` | `video-read` | `videos` · P5 | 公开，可选 uuid、token | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_read_test.go) |
| `GET /video/user` | `video-read` | `videos` · P5 | 公开，可选 uuid、token | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_read_test.go) |
| `GET /video/search` | `video-read` | `videos` · P5 | 公开 | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_read_test.go) |
| `POST /video/search/tag` | `video-read` | `videos` · P5 | 公开 | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_read_test.go) |
| `POST /video/tus` | `video-transfer` | `videos` · P5 | RBAC 取 uid，uid、token 会话 | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_transfer_test.go) |
| `GET /video/cover/preUpload` | `video-transfer` | `videos` · P5 | uid、token 会话 | [网页](../../../.references/web/composables/api/Video/VideoController.ts) | [现有用例](../../../backend/internal/handler/video_transfer_test.go) |
| `POST /video/upvote` | `video-vote` | `votes` · P5 | RBAC 取 uuid，uuid、token 会话 | 两端未见 | [现有用例](../../../backend/internal/handler/video_vote_test.go) |
| `POST /video/downvote` | `video-vote` | `votes` · P5 | RBAC 取 uuid，uuid、token 会话 | 两端未见 | [现有用例](../../../backend/internal/handler/video_vote_test.go) |
| `DELETE /video/upvote/cancel` | `video-vote` | `votes` · P5 | RBAC 取 uuid，uuid、token 会话 | 两端未见 | [现有用例](../../../backend/internal/handler/video_vote_test.go) |
| `DELETE /video/downvote/cancel` | `video-vote` | `votes` · P5 | RBAC 取 uuid，uuid、token 会话 | 两端未见 | [现有用例](../../../backend/internal/handler/video_vote_test.go) |
| `POST /video/tag/create` | `video-tag` | `tags` · P5 | RBAC 取 uid，uid、token 会话 | [网页](../../../.references/web/composables/api/VideoTag/VideoTagController.ts) | [现有用例](../../../backend/internal/handler/video_tag_test.go) |
| `GET /video/tag/search` | `video-tag` | `tags` · P5 | 公开 | [网页](../../../.references/web/composables/api/VideoTag/VideoTagController.ts) | [现有用例](../../../backend/internal/handler/video_tag_test.go) |
| `POST /video/tag/get` | `video-tag` | `tags` · P5 | 公开 | [网页](../../../.references/web/composables/api/VideoTag/VideoTagController.ts) | [现有用例](../../../backend/internal/handler/video_tag_test.go) |
| `POST /history/merge` | `history` | `history` · P4 | Cookie `uuid + token`，且 body.uuid 必须等于 Cookie uuid | 两端未见 | [现有用例](../../../backend/internal/handler/library_test.go) |
| `GET /history/filter` | `history` | `history` · P4 | Cookie `uid + token` | [网页](../../../.references/web/composables/api/BrowsingHistory/BrowsingHistoryController.ts) | [现有用例](../../../backend/internal/handler/library_test.go) |
| `POST /favorites/create` | `favorites` | `favorites` · P4 | Cookie `uid + token` | 两端未见 | [现有用例](../../../backend/internal/handler/library_test.go) |
| `GET /favorites` | `favorites` | `favorites` · P4 | Cookie `uid + token` | 两端未见 | [现有用例](../../../backend/internal/handler/library_test.go) |
| `POST /video/comment/emit` | `video-comment` | `comments` · P5 | RBAC 取 uuid，uuid、token 会话 | [网页](../../../.references/web/composables/api/Comment/VideoCommentController.ts) | [现有用例](../../../backend/internal/handler/video_discussion_test.go) |
| `GET /video/comment` | `video-comment` | `comments` · P5 | 公开，可选 uid、uuid、token，同时给出 uuid 和非空 token 时验证失败即返回失败 | [网页](../../../.references/web/composables/api/Comment/VideoCommentController.ts) | [现有用例](../../../backend/internal/handler/video_discussion_test.go) |
| `POST /video/comment/upvote` | `video-comment` | `comments` · P5 | uid、token 会话 | [网页](../../../.references/web/composables/api/Comment/VideoCommentController.ts) | [现有用例](../../../backend/internal/handler/video_discussion_test.go) |
| `POST /video/comment/downvote` | `video-comment` | `comments` · P5 | uid、token 会话 | [网页](../../../.references/web/composables/api/Comment/VideoCommentController.ts) | [现有用例](../../../backend/internal/handler/video_discussion_test.go) |
| `DELETE /video/comment/upvote/cancel` | `video-comment` | `comments` · P5 | uid、token 会话 | [网页](../../../.references/web/composables/api/Comment/VideoCommentController.ts) | [现有用例](../../../backend/internal/handler/video_discussion_test.go) |
| `DELETE /video/comment/downvote/cancel` | `video-comment` | `comments` · P5 | uid、token 会话 | [网页](../../../.references/web/composables/api/Comment/VideoCommentController.ts) | [现有用例](../../../backend/internal/handler/video_discussion_test.go) |
| `DELETE /video/comment/deleteSelfComment` | `video-comment` | `comments` · P5 | uid、token 会话，校验评论作者 | [网页](../../../.references/web/composables/api/Comment/VideoCommentController.ts) | [现有用例](../../../backend/internal/handler/video_discussion_test.go) |
| `DELETE /video/comment/adminDeleteComment` | `video-comment` | `comments` · P5 | RBAC 取 uid，uid、token 会话 | [网页](../../../.references/web/composables/api/Comment/VideoCommentController.ts) | [现有用例](../../../backend/internal/handler/video_discussion_test.go) |
| `POST /video/danmaku/emit` | `danmaku` | `danmaku` · P5 | RBAC 取 uuid，uuid、token 会话 | [网页](../../../.references/web/composables/api/Danmaku/DanmakuController.ts) | [现有用例](../../../backend/internal/handler/video_discussion_test.go) |
| `GET /video/danmaku` | `danmaku` | `danmaku` · P5 | 公开，可选 uid、uuid、user-data-bootstrap-hint | [网页](../../../.references/web/composables/api/Danmaku/DanmakuController.ts) | [现有用例](../../../backend/internal/handler/video_discussion_test.go) |
| `POST /feed/following` | `feed` | `relationships` · P4 | RBAC 发起者与目标，且发起者会话 | [网页](../../../.references/web/composables/api/Feed/FeedController.ts) | [现有用例](../../../backend/internal/handler/feed_test.go) |
| `POST /feed/unfollowing` | `feed` | `relationships` · P4 | 会话 | [网页](../../../.references/web/composables/api/Feed/FeedController.ts) | [现有用例](../../../backend/internal/handler/feed_test.go) |
| `GET /feed/getFeedContent` | `feed` | `feed` · P4 | 会话，指定分组按创建者匹配 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_test.go) |
| `GET /feed/stats` | `feed` | `relationships` · P4 | 公开 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_test.go) |
| `GET /feed/following/list` | `feed` | `relationships` · P4 | 按目标 `privacy.follow` 和查看者身份判定 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_test.go) |
| `GET /feed/follower/list` | `feed` | `relationships` · P4 | 按目标 `privacy.fans` 和查看者身份判定 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_test.go) |
| `POST /feed/createFeedGroup` | `feed-groups` | `feedgroups` · P4 | RBAC + 会话 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_groups_test.go) |
| `POST /feed/addNewUid2FeedGroup` | `feed-groups` | `feedgroups` · P4 | RBAC + 会话，分组创建者 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_groups_test.go) |
| `POST /feed/removeUidFromFeedGroup` | `feed-groups` | `feedgroups` · P4 | 会话，分组创建者 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_groups_test.go) |
| `DELETE /feed/deleteFeedGroup` | `feed-groups` | `feedgroups` · P4 | 会话，按创建者匹配 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_groups_test.go) |
| `GET /feed/getFeedGroupCoverUploadSignedUrl` | `feed-groups` | `feedgroups` · P4 | 会话 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_groups_test.go) |
| `POST /feed/createOrEditFeedGroupInfo` | `feed-groups` | `feedgroups` · P4 | RBAC + 会话，按创建者匹配 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_groups_test.go) |
| `POST /feed/administratorApproveFeedGroupInfoChange` | `feed-groups` | `feedgroups` · P4 | RBAC + 管理员会话 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_groups_test.go) |
| `DELETE /feed/administratorDeleteFeedGroup` | `feed-groups` | `feedgroups` · P4 | RBAC + 管理员会话 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_groups_test.go) |
| `GET /feed/getFeedGroupList` | `feed-groups` | `feedgroups` · P4 | 会话 | 两端未见 | [现有用例](../../../backend/internal/handler/feed_groups_test.go) |

### 不能从客户端清单删掉的契约

- 24 项为两个问候 GET、按邀请码查用户、全量轮换引导标识、四条视频投票、显式历史合并、两个收藏夹接口，以及 Feed 除关注/取关以外的十三条。这些接口逐项参与全量发行验收。新的关系叶拥有关注/取关、统计和粉丝/关注列表，动态叶拥有内容接口，分组叶拥有其余九条。[调用矩阵](../../distill-spec.md#客户端调用核对) · [社区所有权](community-files.md)
- 首页等 SSR 请求透传 Cookie。会话引导提示只适用于有限读取，详情、评论投票和私有写入沿用各自的凭据证明。全站有 37 个路由执行路径授权，共 38 处检查，关注额外检查目标 UID。Guard 的典型顺序是路径授权、请求预检、token 验证再执行；纯文本提前拒绝、JSON 业务失败、TUS 文本及空体响应分开基线。控制台用户审核仅传标志的业务失败保留。[授权入口](../../../backend/internal/middleware/auth.go) · [Cookie 与权限](../../distill-spec.md#会话与权限) · [视频上传特例](video-consistency.md)
- 问候路径只有一个 something 值且严格等于 Beautiful 时选择特殊正文。显式 HEAD 在真实 HTTP 边界检验状态、头与空正文。healthz 为 200、status=ok；readyz 设 Cache-Control: no-store、2 秒超时，按 ID 排序执行已注册检查，含 mongo.primary，失败为 503/unavailable，成功为 200/ready。路由声明与实际 HTTP/middleware 故障时语义分开核对。[实现](../../../backend/internal/handler/server.go) · [探针装配](../../../backend/internal/features/public.go) · [真实宿主测试](../../../backend/internal/app/app_test.go)

## Mongo 启动准备

以下是全站已执行的十个准备函数。U 表示要求全量唯一索引，N 表示查询索引。用单独括号区分独立索引；同一括号内逗号分隔表示有序复合键。默认主键 _id 由 Mongo 提供。表中“阶段”是域接管准备声明的阶段，P2 已先接管连接和执行器。原始声明来自[身份侧](../../../backend/internal/features/users.go)、[社区侧](../../../backend/internal/features/community.go)、[视频侧](../../../backend/internal/features/videos.go)和[统一 setup 构造器](../../../backend/internal/features/storage.go)。

| 原顺位 / setup ID | 实际集合、索引与启动写入 | 所有者与接管门槛 |
| --- | --- | --- |
| 10 · `rbac` | rbac-api-lists U(apiPath) U(apiPathUuid)，rbac-roles U(roleName) U(roleUuid)。 | P3 rbac，保留单列唯一查找、路径权限数据及其引用。[EnsureRBACIndexes](../../../backend/internal/repo/rbac.go) |
| 20 · `accounts` | 按序处理 user-auths U(UUID) U(uid) U(email) U(emailLowerCase) U(token)，user-infos U(UUID) U(uid) U(username)，user-settings U(UUID) U(uid)，user-invitation-codes U(invitationCode)。 | P3 accounts、profiles、invitations 各持有自己集合的贡献，完整发行在同一兼容顺位展开子项。展开键可用 (20, 子序号)；对旧的只接受唯一整数顺位的执行器，由唯一桥封成一项转交，不向旧执行器送多个 order=20。[EnsureUserAccountIndexes](../../../backend/internal/repo/user_account.go) |
| 30 · `factors` | general-email-verification-codes U(email) U(emailLowerCase) U(verificationCreatedDate)，general-2fa-email-verification-codes U(uuid) U(verificationCreatedDate)，user-totp-authenticators U(otpAuth) U(UUID,secret)。 | P3 verification。普通码、绑定码与 TOTP 的键大小写、单列或复合结构逐项对照。[EnsureUserFactorIndexes](../../../backend/internal/repo/user_factor_indexes.go) |
| 40 · `block` | blocklists N(createDateTime) N(operatorUUID,type,value)。 | P4 blocking。保留列表排序与每作者可见性查询。[EnsureBlockIndexes](../../../backend/internal/repo/block_indexes.go) |
| 50 · `video-management` | videos U(videoId)，removed-videos U(videoId)。分别读取最大 videoId，取两者最高值，对 sequence-values 的 _id=video 以 `$max` 更新 sequenceValue，可 upsert。 | P5 videos。恢复高号归档库后再投稿不得重用 ID，不让索引声明掩盖这项数据写入。[EnsureVideoManagementIndexes](../../../backend/internal/repo/video_management.go) |
| 60 · `video-tag` | video-tags U(tagId) U(tagNameList.tagName.name)。sequence-values 的 _id=video-tag 以 `$setOnInsert` 初始化 sequenceValue=0。 | P5 tags。启动只建缺项，创建标签事务仍读取恢复库已有最大 tagId 后推进序列。[EnsureVideoTagIndexes](../../../backend/internal/repo/video_tag.go) |
| 70 · `video-vote` | video-upvotes 与 video-downvotes 各 U(videoId,UUID)、N(UUID)、N(videoId)。 | P5 votes。旧的 UID-only 票仍应用兼容归属查询，不能为了索引迁移删除或重写所有旧票。[EnsureVideoVoteIndexes](../../../backend/internal/repo/video_vote.go) |
| 80 · `history` | video-watch-records N(UUID) N(uid) N(videoId) N(watchDateTime)。 | P4 history。已部署的 U(UUID,videoId,watchDate) 继续共存；隔日写入可因旧索引冲突，详情目前允许观看写入失败。[EnsureWatchLookupIndexes](../../../backend/internal/repo/block_indexes.go) · [兼容用例](../../../backend/internal/repo/video_watch_test.go) |
| 90 · `video-comment` | video-comments 与 removed-video-comments 各 U(commentRoute)。 | P5 comments。按视频的 KVID 楼层计数器在写事务中按需建，启动勿批量预建。[EnsureVideoCommentIndexes](../../../backend/internal/repo/video_discussion.go) |
| 100 · `favorites` | favorites U(favoritesId)。 | P4 favorites。缺序列时的恢复位于收藏夹创建事务，使用存量最高号与序列最大值 +1。[EnsureFavoritesIndex](../../../backend/internal/repo/library.go) |

### 准备失败及重入

`mongostore.New` 复制并排序准备表，拒绝空 ID、重复 ID、空 Ensure、相同 Order。`Start` 在实例互斥下以 3 倍连接配置超时构造启动上下文，先探主节点，再顺序执行，全部成功后才公布 database。在启动半途失败或 panic 的情况下，已建立连接的释放路径仍执行；逆序释放不会尝试删除已创建的索引或恢复已推进的序列。Mongo 单项准备针对既有状态设计，重试从头执行。新发行分别验证连接失败、索引冲突、恢复序列超前、各项重复运行和 shutdown 中的 readiness。[Mongo 启动与暂停发布](../../../backend/internal/platform/mongostore/store.go) · [全站顺序要求](../../../backend/internal/app/app.go)

`ensureIndexes` 按字段名和有序键序列识别已存在定义，允许自定义索引名；当前匹配器未比较键方向。非唯一要求找到该键即接受，唯一要求现有定义确为 unique、非 sparse、无 partial filter 且为 simple 或无 locale。新建命令使用升序；存在同键但不兼容的唯一要求时报告索引名，重复数据建唯一索引失败时报告集合及字段。命名空间不存在（Mongo 26）可继续创建。目录重构保持这些判断和故障路径，部署侧未核对的索引列入环境复验。[索引匹配实现](../../../backend/internal/repo/mongo.go) · [Mongo 存量契约](../../distill-spec.md#mongodb-数据契约)

P0 保存方法/路径、route owner、实际中间件排序、setup ID/顺位以及数据库样本。每一批仅更换该路由或准备项的一个所有者。P6 以独立预期清单对照完整发行的显式注册集（至少逐一要求这 111 个键）、展开后的十组实际准备动作，再跑所有原测试、HEAD、探针、OPTIONS/Allow/404/405/501 与 CORS。精简发行按自己声明的所有者子集验证。[迁移门槛与回切](../06-migration-and-acceptance/phased-roadmap.md)
