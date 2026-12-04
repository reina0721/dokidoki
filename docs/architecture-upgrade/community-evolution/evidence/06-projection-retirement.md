# 三个旧投影工厂的退场

资料、屏蔽和视频的最后一批调用方已经迁入本叶查询仓储。生产声明与选集删除 `profiles.read`、`blocking.visibility`、`videos.feed-projection` 及 `videos.history-lookup` 对应的旧工厂。关注列表、动态和历史不再接收作者或视频的聚合片段。屏蔽只提供已验证主体的规则，三个查询方按各自的分页和计数语义应用。仍有外部 Go 使用者的原生路由签名，在默认构建中继续接受原参数。独立目标的编译闭包另有守卫。

同一副本集写入正向屏蔽、隐藏、重复反向屏蔽、反向隐藏、脏标签号、转义关键词、前瞻正则和超长存量表达式，分别通过真实视频首页、评论页、弹幕页读取。只有首页过滤标签，评论的总数在过滤之后计算。反向隐藏不产生反向屏蔽标记。模糊 UID、错误 token 和旧 hint 不能产生已验证主体。存量超限表达式仍参与查询，并记录原有观测值。[三类真实查询](../../../../backend/tests/compat/testdata/filterconsumers/policy_test.go)

资料发送者和上传者查询保留数字 UID 的存量行为。视频的存在性与作者缺失导致的详情空结果可以区分，取消查询仍返回取消。收藏及动态接口通过独立 Go 调用分别核对显式 null、缺失字段及大于 2⁵³ 的标识。十二个维护叶的直接测试核对关键索引的集合、键序与方向、唯一性、旧布局标识以及读取错误的传播。[资料](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/identity/profiles/api/public_test.go) · [视频](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/api/views_test.go) · [收藏](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/favorites/api/repository_test.go) · [动态](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/api/page_test.go) · [索引检查](../../../../backend/tests/support/mongotest/inspection.go)

在含全部身份、内容及上述三项退役的隔离源码中，六发行生成、严格检查和四象限图通过。类型守卫实测 0 个待清位置、0 个漏网问题，随后删除了按到期清单豁免发现的代码。此后每个新发现都由守卫直接报错。[类型与声明守卫](../../../../backend/tests/arch/neutral_debt_test.go)
