# 批九媒体资产验收

[批次顺序](../rollout.md) · [媒体边界](../media.md) · [验收规程](../gates.md)

| 切片 | 基线 | 实际消费者 |
| --- | --- | --- |
| 头像签发、资料引用与维护盘点 | `0784b91 → 42d849c` | 头像 HTTP、资料更新、`data-maintenance` |
| 分组与视频封面 | `42d849c → ff9ef30` | 分组新增、更改、审核，视频投稿与管理 |
| TUS、投稿分段、审核和归档 | `ff9ef30 → 8bf0df3` | 视频上传及投稿 HTTP、原生写事务、只读维护命令 |

上表为三次切片实测时使用的源码。合入批次 8 后，头像、两类封面和 TUS 三个正式切片依次为 `c14da3b692c7`、`4e2df3dba48d`、`77af2fc8892f`。封面切片同时把独立文件仓储选集的提供键改为 `assets.group-cover`。原夹具在物理移除六个原生仓储后仍发布 `images.group-cover`，严格检查准确指出缺失的消费项。仅更改该键后，同一选集通过生成和检查。另对两套出站传输、媒体、邮件、收藏及资产删叶共 12 个相关独立配置逐一完成生成和检查。[独立消费方](../../../../backend/tests/arch/testdata/social-repositories/extensions/platform/socialfixture/extension.json)

每片重新生成并严格检查 `serverfull` 和 `datamaintain`，三片使用同一版格式 2 工具。以下运行来自第三片完整源码。时间、内存与容量是本机 Windows amd64 专用副本集和回环 HTTP 的观测值。

## 从签发到引用

已登录用户取得头像文件名和上传 URL 时，测试逐字节检查响应，包括换行。供应商替身在接收签发时先查询本地账本。成功重交同一头像只保留一份业务槽位。另一账号引用同名资产列为归属不符；旧外链正常写入资料，空值恢复默认。供应商断线后保留签发未确认状态。引用随资料事务回滚，不会把尚未提交的业务结果返回给调用方。[头像与资料 HTTP](../../../../backend/tests/compat/asset_lifecycle_test.go) · [签发顺序与取消](../../../../backend/extensions/domains/library/assets/internal/issue/images_test.go) · [账本更新](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/assets/internal/mongo/journal_test.go)

分组和视频封面保留原名称、上传响应及审核行为。视频分段可以沿用旧链接。投稿、审核与删除归档更新本地引用，业务事务失败时引用一起回滚。多槽引用、重复确认、未识别的确认、迟到的成功和迟到的不确定状态都在原生副本集上验过。没有可信完结回执时账本只记录签发及已观察到的业务引用；本次发行只开放盘点，拒绝销毁模式。[分组路由](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedgroups/internal/acceptance/routes_test.go) · [视频 HTTP](../../../../backend/extensions/domains/video/videos/internal/httpapi/) · [账本行为](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/assets/internal/mongo/journal_test.go)

## 旧写入与只读盘点

回切试验实际启动既有 Windows 站点，停止为其配置签发服务，用旧资料接口提交一条引用。所用发行源码为 `0a219704514d71846b9415d4fdcc6193db16fa64`，程序 SHA-256 为 `0b09fc5c63a10ea51077796b42331ce4af28a050f46e183888bfdddc78c6e45b`。新维护二进制以 `MONGO_MAINTENANCE_MODE=retention`、`MONGO_MAINTENANCE_REPORT=assets` 连跑两遍，两次均找到旧资料、分组和视频各一项未追踪引用。尝试 `delete` 返回失败，账本与引用表计数保持 2 和 2。既有四项报告按原默认选集输出。[旧站点启动与写回](../../../../backend/tests/compat/asset_rollback_test.go) · [命令黑盒](../../../../backend/tests/compat/asset_lifecycle_test.go) · [原报告字节](../../../../backend/tools/retentionviews/report_wire_test.go)

独立认证试验只为六张集合授予 `find`，即 `media-asset-reservations`、`media-asset-references`、`user-infos`、`feed-groups`、`videos` 和 `removed-videos`。原生授权粒度为集合；命令输出包含分类、数量、最老待核实记录的年龄，测试检查凭据和实际媒体定位符不进入报告。该账号无法查账号表，六张集合都拒绝更新和删除。撤销角色后命令退出失败，原始记录仍在。每个读取批次上限 128；试验扫描资料 132、分组 131、视频 262 个槽，分别发现 2、1、3 个未追踪引用，包括第 129 个资料、分组与视频封面，以及归档分段第 65 和 129 项。零进度、重复页、跳页和循环均使报告失败。[认证与跨页用例](../../../../backend/tools/retentionviews/asset_report_test.go) · [读取协议测试](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/library/assets/internal/mongo/report_test.go)

## 控制进程与对象直传

`TestMediaDirectDataPlaneCapacity` 实际运行五轮。每轮用独立站点子进程签发两张票，先写 8 MiB，重复偏移获得 409，HEAD 读取续传偏移，再将余下载荷送至供应商端点。十次传输的最终偏移都等于对象字节数，供应商独有的最终标识只由直传端收到。API 入站请求体与 API 发往供应商的控制请求体均为 0 字节；十次独立观测的 API GC 增量均为 0。[客户端与直传端](../../../../backend/tests/compat/asset_transfer_capacity_test.go) · [独立 API 进程与内存采样](../../../../backend/tests/compat/asset_control_process_test.go)

| 对象字节数 | 五轮 API 累积分配增量（字节） | 首轮 API 工作集，传输前 / 首段后 / 末段后（字节） |
| ---: | --- | --- |
| 107,374,182 | 79,544 / 80,632 / 80,072 / 80,984 / 80,968 | 31,170,560 / 31,178,752 / 31,186,944 |
| 1,073,741,824 | 79,544 / 80,504 / 79,864 / 78,696 / 81,480 | 31,137,792 / 31,145,984 / 31,154,176 |

最终测试由容量用例本身启动独立控制进程。父进程持有文件载荷，子进程通过标准输入输出提供相同的签发及内存观测。调整测试入口后，两种对象长度、续传偏移、API 正文和账本断言均重新通过。

工作集按三个时点采样，分配量取子进程的 Go `TotalAlloc` 差值。结束后账本中的两项均保持已签发、远端对应关系未知。环境可通过 `DOKIDOKI_TEST_PRE_ASSET_SERVER` 指向此前的真实站点，再在仓库根复验。

```powershell
.\backend\tools\go.ps1 test -count=1 ./extensions/domains/library/assets/... ./extensions/domains/identity/profiles/internal/store
.\backend\tools\go.ps1 test -count=1 ./tools/retentionviews -run '^TestAssetReportUsesScopedReadIdentityAndCannotDestroy$'
.\backend\tools\go.ps1 test -count=1 ./tests/compat -run '^TestAvatarIssuanceProfileReferenceAndSelectedInventory$'
.\backend\tools\go.ps1 test -v -count=5 ./tests/compat -run '^TestMediaDirectDataPlaneCapacity$'
```
