# 批六身份存储验收

[批次顺序](../rollout.md) · [数据边界](../domain-storage.md) · [验收规程](../gates.md)

## 资料与角色消费者先取得账号缺失原因

从 `8f87b34` 起，`ProfileAccount` 与 `SetRoles` 保持既有方法签名。账号域通过可包装的 `AccountAbsent() bool` 暴露未匹配结果。原生实现保留 `errors.Is(err, mongo.ErrNoDocuments)`。资料查找沿用 UUID 或 UID 的单主体约束、可选令牌、字段投影和 simple collation。角色更新继续要求账号数据库所属客户端的活动事务。后续资料、视频和权限消费者可以用同一个判定区分未命中与存储失效。[账号原因](../../../../backend/extensions/domains/identity/accounts/api/missing.go) · [读取](../../../../backend/extensions/domains/identity/accounts/internal/store/session_check.go) · [角色写入](../../../../backend/extensions/domains/identity/accounts/internal/store/roles.go)

专用副本集用 UID 42 检验空主体、双主体、有效主体缺失、现存账号错误令牌、正确令牌及已取消请求。在同一原生事务内给缺失账号设角色时，同时验证中立判定与旧驱动原因。首刀继续提供原账号资料投影、角色来源与相同选集绑定，供尚在切换中的实际消费者使用。六个发行分别重新生成并严格检查，并运行账号 API、原生仓储和统一边界守卫。[可执行断言](../../../../backend/extensions/domains/identity/accounts/internal/store/absence_test.go)

