# BUG-005 复现与验收

REQ-014：处理人工作台、超期提醒和升级。

`TestRemindOverdueSkipsEscalatedExceptions` 构造一个处理中超期异常和一个已升级超期异常。缺陷基线会为二者都发送提醒；正确实现只提醒处理中异常，升级异常仍可在工作台的 `Escalated` 列表中追踪。

验收命令：`go test ./...`
