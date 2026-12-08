# ADR: 通行密钥、多元视觉与知识共创、跨体裁标签与商业化生态底座

Status: implemented

[← 架构演进与 ADR](../architecture-evolution.md) · [文档中心](../../README.md)

## Problem

在扩展 WebAuthn 通行密钥、高清视觉作品集与连载漫画、问答悬赏与众包百科、多元互动共创、跨体裁多语言标签以及全套商业化生态（§14.1–§14.3）时，既有后端底座存在六类结构性限制：

1. **无密码认证缺跨叶会话签发接缝**：`identity/accounts` 未暴露跨叶会话签发端口（`accounts.issuer@1` 仅服务邀请码），新建 Passkey 及未来短信/扫码/OAuth2 登录叶无法在不耦合 `accounts` 内部包的前提下复用封禁、纪念态、冷静期撤销、GeoIP 与异地预警管线。
2. **媒体管线缺少 EXIF 提取、色板分析与原图无损擦除**：`integrations/mediaproc` 与 `library/assets` 仅生成缩略衍生图，未支持结构化 EXIF 解析（及 GPS 剥离）、主色调色板提取、原图无损 EXIF 擦除及单步直传后的异步处理入队。
3. **虚拟硬币账本缺少原子托管原语**：`community/growth` 仅提供单向 `Credit`/`Debit`，无法在单事务内保证悬赏冻结、采纳结算与超时比例分账的硬币严格守恒。
4. **多语言标签受限于视频域且存在成环风险**：`video/tags` 已被 `video/videos` 消费；若直接在 `domains.tags.repository` 聚合跨体裁内容会构成依赖环，且 `moments`/`articles`/`circles` 与屏蔽过滤未统一接入同义归并后的规范 `tagId`。
5. **商业化权益、高码率流、装扮发放与原生推广缺少中立扩展槽**：内容与播放叶缺少 fail-closed 权益守卫与强制商单披露叠加；`identity/decorations` 缺少跨叶单调续期发放端口；信息流与推荐流缺少保持有机游标不变性的原生推广注入端口；`riskcontrol` 缺少反作弊信任系数只读端口；`site/analytics` 未将营收采集器计数器折叠入日营收快照。
6. **新资产叶漏配孤儿回收清单的隐性数据丢失风险**：任何新增媒体或异步导出叶若未同步加入 `asyncworker` 与 `datamaintain` 选集，孤儿回收任务会将有效业务文件误判为孤儿并清理。

## Decision

按「共享契约先行 + 六路底座接缝升维 + 高内聚自治叶落地 + 负向对照守卫闭环」落地架构升级：

1. **新增纯标准库中立契约与扩展槽（`contracts/infra/`）**：
   - 新增 [`contracts/infra/billing`](../../../contracts/infra/billing/billing.go)（整数分 `Money`、确定性最大余数分账 `ComputeSplit`、费率拆分 `ComputeFee` 与可插拔支付回调接口 `CheckoutProvider`）与 [`contracts/infra/entitlement`](../../../contracts/infra/entitlement/entitlement.go)（`WorkAccessRequest`/`PlaybackPolicy`/`CommercialDisclosure` 与被动收集槽 `commerce.entitlement-providers@1`）；
   - 扩展 [`contracts/infra/mediaproc`](../../../contracts/infra/mediaproc/mediaproc.go)（`EXIFMetadata`、色板与无损擦除开关）与 [`contracts/infra/content`](../../../contracts/infra/content/content.go)（跨体裁标签反转槽 `tags.content-sources@1`）。
2. **六路底座接缝升级与宽松协议纯 Go 开源库封装**：
   - `identity/accounts` 新增 `domains.accounts.session-issuer`（`accounts.session-issuer@1`），统一承载外部认证叶的会话签发与标识解析；
   - `integrations/mediaproc` 封装 `github.com/bep/imagemeta`（MIT）与 `github.com/marekm4/color-extractor`（MIT），配流式 JPEG/PNG 无损 EXIF 段剥离；`library/assets` 扩展 12 类用途、扩展元数据与 `assets.processing@1` 入队端口；
   - `community/growth` 新增单事务守恒托管端口 `growth.escrow@1` 及 `vip_monthly_grant` 原因码；`identity/decorations` 新增 `decorations.grants@1` 并将 `Grant` 升级为单调续期；`community/riskcontrol` 暴露 `riskcontrol.trust-signals@1`；`site/analytics` 在 `rollup.go` 累加折叠多来源营收采集器。
3. **八个新自治扩展叶与标签原位无环升级**：
   - 新增 `identity/passkeys`（在 `internal/fido` 内封装 BSD-3-Clause `github.com/go-webauthn/webauthn`）、`community/visualworks`、`community/qa`、`community/wiki`、`community/cocreate` 以及新域组 `domains/commerce/{monetization,storefront,promotions}`；
   - `video/tags` 原位保留 `domains.tags.repository` 居于依赖图底层并暴露 `tags.resolve@1`，由上层 `domains.tags.syndication` 唯一接收 `tags.content-sources@1` 并向 `domains.tags.http` 提供 `tags.content-registry@1`、向 `openplatform` 贡献标签 RSS 源，彻底消除依赖环；
   - 商业化结算统一收口至 `commerce/monetization`（`commerce.settlement@1` + 默认 HMAC 签名回调适配器），经 `domains.monetization.entitlements` 聚合 `commerce.entitlement-providers@1` 对外输出单一 `commerce.entitlements@1` 端口，为未来 §14.4 外部多支付网关与复式总账预留零侵入替换边界；
   - 全部 9 个业务能力域均注册独立 `runtimecfg.schemas@1` 动态控制台配置命名空间，敏感密钥启用 AES-256-GCM 静态加密。
4. **孤儿回收资产守卫（负向对照）**：
   - 新增 [`tests/arch/orphan_gc_asset_uses_guard_test.go`](../../../tests/arch/orphan_gc_asset_uses_guard_test.go)，静态核验全仓每一个贡献 `assets.uses@1` 的域单元均被 `asyncworker` 与 `datamaintain` 选集同时包含。

## Alternatives considered

- **将 Passkey 直接塞入 `identity/accounts`、将问答与百科合并为单一巨叶**：否决。会持续膨胀 `accounts` 单元与路由边界并削弱百科/问答独立可拔除性；独立 `identity/passkeys`、`community/qa` 与 `community/wiki` 各自保持物理删叶净退。
- **商业化三叶各自维护独立钱包与跨叶共享数据库事务**：否决。违反单叶事务防火墙（`transaction.ErrCrossOwnerTransaction`）且分散账本真相；统一经 `commerce.settlement@1` 单叶原子结算 + 幂等补偿任务保持严格守恒与未来 §14.4 演进收敛。
- **使用浮点金额或硬编码商业化费率/频控/高码率门槛**：否决。全部金额采用整数分与最大余数分账，全部业务参数收口至 `system/controlconfig` 控制台热配置。

## Consequences

- **正向收益**：后端扩展矩阵平滑演进至 7 大业务域 64 叶（全仓四象限 108 叶），`serverfull` / `asyncworker` / `datamaintain` 编译期零环依赖；所有新增第三方依赖均满足零 CGO 与宽松 SPDX 许可证门禁；所有新能力开箱支持控制台动态调优与 5 语种双轨错误信封。
- **持续约束**：后续引入 §14.4 外部支付渠道（支付宝/微信/Stripe/IAP）只需实现 `billing.checkout@1` 并接入 `commerce.settlement@1` 结算边界；任何新增含上传/导出的业务叶必须同步贡献 `assets.uses@1` 并纳入 `asyncworker` 与 `datamaintain` 选集（由静态守卫强制阻断遗漏）。
