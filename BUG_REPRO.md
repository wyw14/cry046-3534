## Bug 是什么

年度调整没有可靠的租户范围和幂等身份，重复提交会重复扣减，项目年度相同的租户会串账。

## 如何触发

运行 `go test ./internal/application -run '^TestAnnualAdjustment_IsTenantScopedAndIdempotent$'`。

## 错误信息

测试会报告累计对象缺少租户身份（`TenantID` 为空），导致业务预期的租户隔离与幂等校验无法成立。
