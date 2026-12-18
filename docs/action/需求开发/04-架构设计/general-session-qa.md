> 状态：草稿 | 日期：2026-12-17

# 通用 Session QA 架构

[产品需求](../02-PRD/general-session-qa.md) · [技术方案](../03-TRD/general-session-qa.md) · [决策](../10-决策记录/general-session-qa-timeline-host.md)

## 模块

Session Host 是深模块。调用方只看到会话生命周期和 `TimelineItem`。ACP 报文、原生 SSE、分片合并、工具卡片更新和终态都留在实现里。

```text
通用页
  │  Prompt / Cancel / Load
  │  TimelineItem、TurnState、permission
  ▼
Session Host
  ├─ Reduce(SessionUpdate) → TimelineItem
  ├─ WeKnoraRuntime     原生 HTTP/SSE → SessionUpdate
  └─ OfficialAcpRuntime 官方 ACP stdio → SessionUpdate   （首版不装配）

原生页 ── /agent-chat SSE ── AgentQA / executeQA     （不经过 Host）
```

## 接口

Host 对外只有这些操作：

| 操作 | 行为 |
|---|---|
| `Open` | 校验当前 Web 用户和空间，绑定已有普通会话，或创建一个 |
| `Prompt` | 提交文本、Agent、附件 ID 和 `clientMessageId`。Host 确认前先回显同一条用户 `TimelineItem`，再交给当前 runtime。确认前失败则不回显 |
| `Cancel` | 对本轮至多停止一次。终态仍由 runtime 结算 |
| `Load` | 按已保存消息重建 `TimelineItem`。不恢复流式分片，也不续接进行中的轮次 |

runtime 是 Host 内部的 seam，不是页面接口。两种 adapter：

- `WeKnoraRuntime`：进程内 HTTP 调用现有 `POST /api/v1/sessions`、`POST /api/v1/agent-chat/:id`、`POST /api/v1/sessions/:id/stop`、`GET /api/v1/messages/:id/load`。身份用 `InternalDispatch`，由原生认证中间件重新校验。
- `OfficialAcpRuntime`：作为 ACP 客户端连接官方 Agent 进程。`session/update` 原样进入 `Reduce`。首版不注册这个 adapter。

删除测试：去掉 Host 之后，原生问答仍完整；通用页会失去全部流式能力。说明复杂度留在 Host，而不是漏回原生链路。

## 不变量

- 原生请求不携带 Host 的上下文标记，行为与改造前一致。
- 同一业务会话在 Host 内只有一轮 `Prompt`。跨页面并发仍由原生 AgentQA 的冲突结果约束，Host 把该结果显示为错误，不重试。
- `Reduce` 对同一种 `SessionUpdate` 只有一份实现。WeKnora 映射测试和官方 ACP 夹具都打这份实现。
- 页面发送时先插入用户条目。Host 用同一个 `clientMessageId` 回显，页面只合并不追加。Host 确认前失败则删除该条目并填回输入；确认后失败则保留条目。
- 审批是独立的 `permission` 事件，叠在时间线外。它不是 `TimelineItem`。
- 未知 `kind` 渲染为原始卡片，不丢事件。
