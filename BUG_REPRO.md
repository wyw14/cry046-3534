## Bug 是什么

汇总只把待处理异常视为阻断状态，处理中和待复核异常会错误放行；复算摘要与差异来源同时缺失异常状态信息。

## 如何触发

运行 `go test ./internal/application -run '^TestSummaryRecalculation_UsesEveryBlockingStatusAndTraceableDiff$'`。

## 错误信息

测试会报告存在处理中异常时仍得到 `approved=6000 pending=0`，业务预期是 `approved=4000 pending=2000`。
