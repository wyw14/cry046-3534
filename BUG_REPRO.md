## Bug 是什么

补件请求错误占用工单归属，非负责人可提交复核，附件上传者和协作关系数据不能形成可靠追踪。

## 如何触发

运行 `go test ./internal/application -run '^TestExceptionCollaboration_ResubmitReleasesOwnershipAndReviewStaysSeparated$'`。

## 错误信息

测试会报告补件后的工单仍带有 `assignee="reviewer-a"`，而业务预期是回到无负责人的待认领队列。
