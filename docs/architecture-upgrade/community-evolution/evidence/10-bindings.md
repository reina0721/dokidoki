# 批十六个发行的接线复核

核对提交 `17fc6a3baf6584d826dc890d77e7afaf1a710abe` 的 Git 源文件，在隔离目录为六个真实 profile 逐一运行 `extcatalog describe -root backend -profile <名称>`。输出与已有六份描述逐字段相同。以本次输出独立重建消费表，`profile / consumer / input / provider / key` 全部 425 行与已有表相等。三个旧图片提供端点均已退役。[六个发行](../../../../backend/extensions/catalog/) · [清退记录](10-retirements.md)

最终批九 `77af2fc8` 与批十 `17fc6a3b` 都重新从 Git 归档运行了六个发行的描述。物理移除六个社交仓储及另外 12 个替代场景的原始执行分别来自 `9299d19b` 与 `53165cf7`。这些输入在相应最终版本中逐项同 blob。两版均继承集合归属守卫与真实列表预算夹具，且纳入批八观看、批九媒体两组测试入口修正。批十证据另更新了批九切片号。批九的 109 个提供端点含 3 个无内置消费者的旧图片键，批十退役这 3 个端点后，425 个已接通输入逐条匹配原表。[批九对照](09-removal.md) · [集合归属守卫](../../../../backend/tests/arch/projection_ownership_test.go) · [列表预算试验](../../../../backend/tests/compat/list_budget_routes_test.go)

| 发行 | 选中单元数 | 已接通的 requires | 无供方的 optional | 当前 describe 原始 stdout SHA-256 |
| --- | ---: | ---: | ---: | --- |
| datamaintain | 28 | 30 | 1 | `a21a726b5d730ef36b01ccebe4817c7b944a1f1ae87d6263ebb65e810d95253d` |
| maildeliveryops | 5 | 3 | 1 | `d60e7a2eb19aa8992f5b3fc5f79b2654ca6e67e047be27fb487d4b39914f12ff` |
| minimal | 0 | 0 | 0 | `38e0b9de817f645c4bec37c0d4a3e58baecccb040f5718dc069a72c7385a0bed` |
| serverfull | 124 | 373 | 0 | `5600c05fe533dced65f0f063cb8582b3822f26a67d7345d410315e7f14a780ff` |
| videoindexops | 5 | 5 | 1 | `26142627995e70697a27c1e324f4c2f0499816ce297c804221846f214fec2866` |
| videoindexworker | 11 | 14 | 3 | `b0243e49c7e1bd7b9f2ac89bff2a611d1c37e5d4506f16f947a39249150feb59` |

**43** 是四个扩展象限中具有不同扩展 ID 的生产清单数，均为格式 2。**156** 是这些清单声明的不同 unit ID 数，全部至少被一个内置发行选中。六档的选择次数相加为 173，共用的单元只计入 156 一次。**106** 按提供单元与 `能力名称@主版本` 联合去重，每个端点都至少有一个内置需求。**425** 按发行逐个查看选中消费者的 `requires`，匹配名称和主版本、次版本区间以及 profile 的显式提供方选择；只有唯一可解析的提供方才计一条。6 个空的可选输入保留其回退。425 条边中，同一绑定跨档可以出现多次；忽略发行、按消费单元、输入端点、提供单元和能力键去重后为 419 条。贡献槽、路由数、资源声明和一次请求里的函数调用都另有自己的计量。[具名清单协议](../../../../backend/contracts/spi/) · [工具解析入口](../../../../backend/tools/extcatalog/main.go)

## 新行为的实际调用

- 热读沿 `domains.videos.read → videos.card-views@1` 注入视频读取路由的 `in.Videos` 和管理路由的 `in.ReviewQueue`。工厂按该单元的配置选择原生 reader 或包裹该 reader 的公开详情读取器。详情服务先读公开字段，再按当前请求取会话、可见性、关注和投票；身份专属状态保留在这一次调用中。收藏列表与历史过滤路由则分别从 `webpolicy.complete-list@1` 取得 `in.Lists`，实际调用 `WriteList`。[视频读口构造](../../../../backend/extensions/domains/video/videos/extension.go) · [详情消费](../../../../backend/extensions/domains/video/videos/internal/read/detail.go) · [收藏](../../../../backend/extensions/domains/library/favorites/internal/http/list.go) · [历史](../../../../backend/extensions/domains/library/history/internal/http/filter.go)
- 观看确认沿已有 `domains.history.watch` 单元发布 `history.watch@1` 与 `history.merge@1`。视频详情的 `in.History` 在许可、有效身份和非零视频 ID 条件下调用 `RecordWatch`；请求历史按原有位置调用 `RecordHistory`。合并模式由 `BindWatch` 在单元生命周期注册缓冲，包装器只替代观看确认的方法；历史合并路由的 `in.Merges` 仍持有既有 writer。[观看工厂](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/history/mongo.go) · [确认调用](../../../../backend/extensions/domains/library/history/watch.go) · [提交前不回执的断言](../../../../backend/extensions/domains/library/history/internal/watch/buffer_test.go)
- 头像、两类封面、TUS 各自从 `domains.assets.avatars/covers/streams` 取得具体的签发能力。图片用例先调用供应商的 `PlanImage`，写 `Journal.Reserve` 后才 `SignImage`；TUS 顺序为本地预约、供应商 `Reserve`、本地确认。资料、分组和视频写方将 `assets.references@1` 注入各自业务事务；只读任务把三种来源 reader 注入 `domains.assets.inventory`，再向 `maintenance.retention` 贡献报告，命令调用报告的 `Count`。[图片用例](../../../../backend/extensions/domains/library/assets/internal/issue/images.go) · [TUS 用例](../../../../backend/extensions/domains/library/assets/internal/issue/stream.go) · [引用事务](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/video/videos/internal/persistence/upload.go) · [资产报告装配](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/assets/store.go) · [命令消费](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/system/mongomaintenance/internal/maintenance/retention.go)

## 运行时查找守卫

`TestSourceBoundaries` 检查叶内实现对 `kernel/bind` 的禁止依赖，`TestBindingAndRuntimeTypes` 使用实际 Go 类型判断别名、嵌套字段及签名。它识别 `bind` 类型、`assemble.Scope`、宿主查找能力和以字符串索引通用返回值的服务接口，并单独识别宿主生命周期回调。对绑定时副作用、`context` 偷渡服务和非所有者直接取环境等限制，有带所有者及符号的反例。`TestProductionUsesOnlyNamedBindings` 另查生产声明和生成绑定。上面的三段调用都经构造时注入的具体端口。以下为从 `backend` 重验守卫的命令；完整目标版本的实际终态以其 `make verify` 的 product.jsonl 为准。[依赖守卫](../../../../backend/tests/arch/imports_test.go) · [类型与反例](../../../../backend/tests/arch/thin_entry_test.go) · [具名绑定](../../../../backend/tests/arch/named_production_test.go)

```sh
go test -count=1 ./tests/arch -run '^(TestSourceBoundaries|TestForbiddenSourceExamples|TestBindingAndRuntimeTypes|TestLookupTypeAliases|TestViolationFixturesReportOwnerAndSymbol|TestProductionUsesOnlyNamedBindings|TestNamedCatalogGuardRejectsPositionalWiring)$'
```

此次使用 Go 1.27.4 编译的 Windows amd64 `extcatalog`，文件 SHA-256 为 `b32c4fb94158226c819bc65be8ddcaabc481691f1359018cd124b4c3b7e800de`。它的 Go build 信息没有嵌入 Git 提交；另行核对工具对应的 extcatalog、contracts、kernel 与 assemble 目录和这次冻结源之间的全部文件差异为零。原有消费表的原始文件摘要为 `e93dbfeee2187a27721689b5d2263a5ab2334621d14ae3fff7c6df15c20fcf2d`。下表列出从 Git 对象及独立副本直接求得的生产清单 SHA-256。完整路径按 Git 顺序逐项拼出 `<文件摘要>  <仓库相对路径>\n`，合并摘要为 `74b0403543ca205727e4687b17243ed4e74c27e42f5bbf9c1873b2008f596dc2`。

原始 13 项选集试验位于 `backend/.cache/architecture-evidence/community-evolution/06/linux-gates/removal-inventory/final-53165cf7/`。相邻的 `final-17fc6a3b/identity-audit.json` 记录了两个批次各 29 项 Git 对象对照。包括工具、契约、内核、六个选集、完整架构夹具树与宿主测试。整棵 `extensions` 因观看测试变更而换了树对象，排除 Go 测试后的全部 708 个文件在各自新旧候选间逐项同名同 blob。该目录还保留从两个最终提交重新取得的 12 份发行描述。

批十先前原生 `go vet` 实际检查的 `extensions/catalog/serverfull`、`extensions/integrations/cfimages`、`extensions/integrations/cfimages/api`、`tests/arch` 四个包，在 `53165cf7` 与最终提交的整个目录 Git 树逐一相同。原生图片预留调用所用的提供方、客户端、协议探针和替代测试也保留原对象。这里复用原执行结果，最终站点的完整运行由该提交的正式 verify 记录。[提供方预留断言](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/integrations/cfimages/api/sign_test.go)

<details>
<summary>43 份生产清单的 SHA-256</summary>

| 扩展 ID | SHA-256 |
| --- | --- |
| domains.blocking | `d814be4c24311bd4252c6923d20e5c06a61e8ba136554214ad0cff8886567908` |
| domains.feed | `5b8da583f81231bbc79e536132346f97a7c6006704b925e5ffd7f25e90337436` |
| domains.feedgroups | `90839281c7a01f90d26661e2cda01533ba3b59edc7b276581e402bfd31a0c8b4` |
| domains.feedmongo | `d595df3361c8681ca82d4adc799fad609cfbee2ba9220abfa85006972edb0d14` |
| domains.relationships | `793e03bdbc5cb6b6129261429fab749970b1d28f2c0df7d91b0e30bd1d6b3232` |
| domains.accounts | `8d4750405cbdc1cd241e72e1a02aca8620f6fa93b30077212a1e630c0efa3105` |
| domains.avatars | `835f120558a59795c20e372a694c11656bb4f2879e46d5c89191f0d7b4672c4b` |
| domains.invitations | `13be56a71b0697f949d4c2547f5de3a92721251d9d2a990a35dab37fa0d2ddde` |
| domains.profiles | `1da0fb18c861187998db55494d0c3cf0f256527a41535b5fe6e1c812b03e68aa` |
| domains.rbac | `d45aea52fc9e723259e4be2464f81811df16677b74f9bd76b12f8ffff5554649` |
| domains.verification | `3179b6d8ab82dd0637a47d00adbe7336d1900c9ddaf3f85a2931b91a3a4e2a28` |
| domains.assets | `855a6f435bb64bf4ee94a8ee37c863a3cedf6a6890362d93a1ef21a5ec9e61d7` |
| domains.favorites | `2e424d4ca0116f0d47790e3f34ae06a8c7aa233d570b4463a1ad59275bc0a300` |
| domains.history | `ede599a7be7394cf4d8832b5c52960228efdf7fa2e7a1de2446beaf033ff6e5d` |
| domains.greeting | `55c42fed8ea50401ae2d632fac340dcf9c4d3c6413c5819cc66d4bfad8c5c204` |
| domains.probes | `56454620462af6c6034a53b73f64bc68edacc82efc9582daf8222674e5c390cf` |
| domains.stagingsecrets | `4b6aac311ab12b72ff6e392c1f9e806f187d22d4e3e1d2a90f8401f488b02db5` |
| domains.comments | `851f2a635deb5ed0d603331f03e422581c0cf9e191cb790f7f7441e1581b5dc0` |
| domains.danmaku | `7921ef907ac4cce4a774864a84db733c46dc6c1d4e67418feb8fefb3f884ba0d` |
| domains.tags | `b97c760ae50506f559632d235a9f19ec1cafe42236575e047cb1fa424ed7ecea` |
| domains.videos | `badde3fd92624d2e128ebaa1407e4d7fe26c4a5a6c4d2e600e28d475f51793e7` |
| domains.votes | `939d163065ee5ba0989bb0116dbdd92793f67b877980db297c918e8dbba502ce` |
| integrations.awssecrets | `9df1cf4cb9071be7f4eeda60f5c3c53962746971e2cf1910eec8fd376613473d` |
| integrations.cfimages | `ce28b70d3b900508bc0fd577917db6af37d5a3698f1a97aa20e1d78823daf107` |
| integrations.cfstream | `4c5685e8356469ca1310e59dbc4b48903316742cb436ad21f2c4333297fae71a` |
| integrations.elasticvideo | `d7f6687ee4ee31abd9841fe405d0b70d8c14be196490e54a7036a1dcb1aa04d0` |
| integrations.smtp | `dbfef5a127cec6ae6b285497f21ec93dac6d7e61f6a66b6485696d0d50d31601` |
| platform.audit | `244178d45192028758a1ae232f8279f1c0a2ef0fcaaa370427833dce753d60cb` |
| platform.expression | `ac4c530bad44a09f76104c76b1bb022dfda92991e33a674fbece235b3f9bc124` |
| platform.patterncheck | `2a89ba95c79b28ed1a01062f37e6b753531ac52b7ce680cb649c50e797e68abf` |
| platform.sessionguard | `f76a07838521b7584c6faedc961bbfe4634888afc2ac355f0e0a540d9e775c0b` |
| platform.validation | `ffaed0385f5f596137d33b4c1746a8355751f0553e483f85a8c87cee54a864c4` |
| platform.webpolicy | `6acbf4a4ac814e0d8b498c81b8fcd44381ed2318f4bba3dcb1b9a32b853eddab` |
| system.auditstore | `81972a0979a6683fa7b0e79ce3b387c7a11d1d39567795ed3ecb7fd06828cf31` |
| system.config | `778d2147f61d7c0263f0e6ba7fd1f843e5ceb80bbcc9eb9eb6ee86b3d3a4929b` |
| system.dependency | `b9f39bb9c860e5b6289e66a46d39d7e7d7410ec6200c2026abc026de0609ff62` |
| system.http | `ea822e60266f14f96bab9fdc27853f62ce7504f1e7fbed483be225f005e1e03b` |
| system.mongo | `0fca5aec887ecb43cf61f229658fa0ecc5622f03b859a8edbc93adc20c0f497f` |
| system.mongomaintenance | `5c5fb5a4f803fdef721c3f9504825bdbeb38517669f1f7cd3bef42e450239d84` |
| system.observability | `4ee04dfc3d197296e8a09bf230f9e0887928374f5557cf6a06871703d55cfa51` |
| system.outboundhttp | `d27f0eb3f014b5beb8eea2d44be26a3d8abb5487030522886693f7dd3cc1181f` |
| system.primitives | `42b1e6e4961346f6c7c0338f22f9a4ea99ae5c2dd2cc0643ef6c7c6eada56172` |
| system.telemetry | `73c4baa80b5556c4bac40decbf4288d997292851fde4ea34b8e9f1b326901941` |

</details>
