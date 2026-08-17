## Bug 是什么

结算导入对来源编号、参与方编号的格式差异使用了不一致的去重口径，导致等价明细重复创建、跨租户相互影响，并使审计计数失真。

## 如何触发

运行 `go test ./internal/application -run '^TestImportEntries_CanonicalIdentityKeepsCountsAndTenantsIsolated$'`。

## 错误信息

测试会报告等价行实际得到 `Created:2 Updated:0 Skipped:0`，而业务预期是只创建一条并将另一条计为跳过。
