# 批次 6 的集合所有者与只读投影

原批次 `0a2197045` 在完整 Linux 验收中将动态页的 `videos.Aggregate` 计为第二个视频集合所有者。Windows 从同一提交独立归档，单跑 `TestSelectedResourceOwnership` 复现了 `page.go:58` 与视频写侧的归属冲突。修订 `b5a1a612c85186847ef389317e73b183ad7f5515` 更新了三份架构测试。业务查询、清单及选集沿用批次 6 的实物。[原生动态查询](https://github.com/reina0721/dokidoki/blob/b5b21ea320bffaa4575b11cf595c19c86957f74f/backend/extensions/domains/community/feedmongo/internal/store/page.go) · [归属守卫](../../../../backend/tests/arch/ownership_test.go)

| 读取的集合 | `collection-owners.json` 的所有者 | `collection-readers.json` 的读者与用途 |
|---|---|---|
| `videos` | `domains/video/videos` | `domains/community/feedmongo` 聚合分页和总数 |
| `user-infos` | `domains/identity/profiles` | 同一查询的 `$facet.rows` 内通过 `$lookup.from` 读取作者资料 |

守卫先核对独立清单的单一数据输出、唯一原生库依赖及贡献和生命周期声明，再以 Go 类型检查该叶的实现。集合句柄只可直接或经单次使用的局部变量交给已证明的 `Aggregate` 调用。聚合阶段、嵌套分面及关联集合须可从固定 BSON 结构求出。普通域仍接受原先的排他归属检查。[声明和类型证明](../../../../backend/tests/arch/projection_ownership_test.go)

两个专项共 **34 个子例**。清单有 1 个通过、6 个预期拒绝，驱动及聚合有 2 个通过、25 个预期拒绝。拒绝样本包含写操作、隐藏在嵌入类型上的写方法、句柄逃逸、定制 BSON 编码、动态管线、嵌套 `$out` 和 `$merge`。[可运行样本](../../../../backend/tests/arch/projection_examples_test.go)

另在真实叶上逐次注入三项变更，三次守卫都返回 1。加 HTTP 贡献后触发原先的双所有者检查。将真实首阶段改为 `$merge` 后拒绝聚合。另开集合执行 `DeleteOne` 后，即使该集合没有第二个所有者也被拒绝。按原字节恢复后，在 Windows amd64、Go 1.27.4 下运行以下命令，六个顶层测试及全部子例通过，耗时 9.387 秒，原生边界发现数为 0。[跨域投影与历史签名](06-projection-retirement.md)

```powershell
.\backend\tools\go.ps1 test -p=1 -count=1 -v -run '^(TestSelectedResourceOwnership|TestIndependentProjectionDeclaration|TestProjectionCollectionOwnershipExamples|TestSourceBoundaries|TestNeutralPortsAndProviderNames|TestNativeEmbeddingKeepsOnlyTheHistoricalSignature)$' ./tests/arch
```

原始记录位于 `backend/.cache/architecture-evidence/community-evolution/06/ownership-trial/`。其中 `red.log` 是旧版失败，三份 `negative-*.log` 记录注入拒绝，`final-exact.log` 记录恢复后实测。两份集合清单位于该目录的 `backend/.cache/architecture-evidence/P6/ownership/`。三文件补丁 `b6-ownership.patch` 的 SHA-256 为 `45ced463f5422c710b61153646ebf5b7fca86719b8eb2339b3252d62eebbd6d9`。
