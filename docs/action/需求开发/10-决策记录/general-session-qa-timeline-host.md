> 状态：已确认 | 日期：2026-12-17

# ADR：通用 Session QA 使用独立 Timeline Host

[产品需求](../02-PRD/general-session-qa.md) · [技术方案](../03-TRD/general-session-qa.md) · [架构](../04-架构设计/general-session-qa.md)

## 背景

通用页需要同时覆盖 WeKnora 原生智能推理 Agent，以及后续 Claude、Codex 等官方 ACP Agent。页面若直接消费 ACP，或直接消费原生 SSE，就会和原生 Session QA 的流式协议绑在一起，也无法在不改页面的情况下接入下一种 Agent。

## 决策

1. 通用 Session QA 是旁路。不修改原生 `/agent-chat` 契约、`executeQA`、`useStream()` 和原生聊天页。
2. 浏览器只消费规范 `TimelineItem`。Go 里的 Session Host 是唯一的 ACP 客户端。
3. WeKnora runtime 把原生 SSE 收成 ACP `SessionUpdate`，再进入与官方 ACP 相同的 `Reduce`。它不单独生成 `TimelineItem`。
4. Claude、Codex 使用官方 ACP（stdio）。首版不拉起这些进程；Host 的 runtime 接口现在就按两种实现设计。
5. 智能推理校验放在 Host 内、调用原生接口之前。不在 `AgentQA` 上增加 ACP 分支。已有的 `acp.IsNativePrompt` 判断在本次改造中删除。

## 否决

- 浏览器同时做 ACP 客户端和原生 SSE 客户端。两种运行时会各写一套投影。
- WeKnora 适配器直接产出 `TimelineItem`，官方 ACP 再另写一个投影。两套映射会漂移。
- 为通用页改写 `executeQA` 或新增会话表。原生执行、权限、附件和落库继续走现有 HTTP。

## 后果

通用页的实时通道从 `/api/v1/session-qa/acp` 改为 timeline 通道。现有 ACP 页面客户端不再是页面协议。多副本粘滞、进行中的流恢复、Claude/Codex 进程管理仍不在首版验收内，但接口上要留出 runtime 替换点。
