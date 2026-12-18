> 状态：草稿 | 日期：2026-12-17

# 通用 Session QA TRD

[产品需求](../02-PRD/general-session-qa.md) · [架构](../04-架构设计/general-session-qa.md) · [决策](../10-决策记录/general-session-qa-timeline-host.md) · [任务拆解](../07-任务拆解与排期/general-session-qa.md) · [本地验证](../08-测试验收/local-dev-startup.md)

本文替代「浏览器直连 ACP、页面自行解析 `session/update`」的方案。首版仍只运行 WeKnora 原生智能推理 Agent。Claude 与 Codex 只预留官方 ACP runtime，不进入本版验收。

## 调用链

```text
原生 Session QA 页面 ── 原生 HTTP/SSE ── AgentQA / executeQA
                                      ▲
通用 Session QA 页面 ── Timeline ── Session Host ── WeKnoraRuntime（HTTP 客户端）
                                      └── OfficialAcpRuntime（首版不启用）
```

Host 通过进程内 HTTP 调用固定的原生路由，复用鉴权、会话归属、附件、沙箱租约、执行和消息保存。不修改 AgentEngine，不修改原生 SSE 的字段和顺序。服务端把已验证的 Web 用户和当前空间放入 `InternalDispatch`，由原生认证中间件重新校验。

[ACP v1](https://github.com/agentclientprotocol/agent-client-protocol/blob/main/docs/protocol/v1/overview.mdx) · [对话与取消](https://github.com/agentclientprotocol/agent-client-protocol/blob/main/docs/protocol/v1/prompt-turn.mdx) · [Paseo ACP→时间线](../../../../../paseo/packages/plugin/src/server/acp-internal/connection.ts#L1920) · [Paseo 条目渲染](../../../../../paseo/packages/app/src/agent-stream/view.tsx#L1000)

参考 Paseo `4c0f021` 的是 daemon 侧 ACP 客户端、通知串行和 `sessionUpdate` 到时间线条目的归并。不引入 Paseo 的 WebSocket 时间线协议、游标追帧、虚拟列表、插件 timeline 和进程重启。

## 页面协议

浏览器不再发送 ACP JSON-RPC。通用页使用同源 SSE 作为 timeline 通道，载荷固定：

| 方向 | 载荷 |
|---|---|
| 页面 → Host | `open`、`prompt`、`cancel`、`load` |
| Host → 页面 | `timeline.item`、`turn.settled`、`permission`、`session.error` |

`timeline.item` 的 `kind` 与 Paseo `StreamItem` 对齐，首版实现并测试这些种类：

| kind | 含义 |
|---|---|
| `user_message` | 用户文本和附件名。带 `clientMessageId`；落库后补 `messageId` |
| `assistant_message` | 对用户可见的回答段 |
| `reasoning` | 思考，不并进回答段 |
| `tool_call` | 同 `toolCallId` 原地更新，位置按首次出现固定 |
| `todo` | ACP `plan` |
| `compaction` | 上下文压缩 |
| `notification` | 断线、停止未确认、执行失败 |

`usage`、可用命令、mode、config 属于会话控制态，不插入聊天气泡。审批、追问、OAuth、安装确认走独立的 `permission` 事件，由页面在时间线外叠一层，不进入 `timeline.item`。未知 `kind` 原样展示，避免新 Agent 的条目把流中断。

用户消息由页面在发送时立刻插入，并带上 `clientMessageId`。Host 在调用 runtime 之前回显同一条 `timeline.item`（同一个 `clientMessageId`）。页面只按该 id 合并，不追加第二条。Host 尚未确认时失败，页面删掉这条气泡，并把文字和附件填回输入框。Host 已确认之后失败，气泡留下，输入框保持空白，不自动重发。

连续的 `assistant_message` 或 `reasoning` 在同 kind、同 messageId 下追加。kind 变化、工具、plan 或轮次边界会切开当前段。没有 messageId 时，Host 按 Paseo 的 fallback：同一 kind 的连续分片共用一个 id，直到被另一种更新打断。

进行中的轮次用 `clientMessageId` 合并用户气泡。刷新后的 `load` 按已保存消息重建条目，再用 `messageId` 换掉仍带 `clientMessageId`、尚未对上库记录的临时气泡，避免用户消息出现两次。重建不保留流式分片边界。切换会话后，上一轮的 `timeline.item` 和未处理的 `permission` 必须丢弃。

## WeKnora SSE 如何进入 Reduce

`WeKnoraRuntime` 只产出 ACP `SessionUpdate`。下面的左列是原生 SSE，右列是收成的更新。`Reduce` 再把它变成上一节的 kind。

| 原生 SSE | SessionUpdate |
|---|---|
| `answer` | `agent_message_chunk`。沿用原生增量语义；`data.replace` 且带 `event_id` 时覆盖该段，不把累计正文再追加一次 |
| `progress` | 带 `event_id` 时按 replace 更新对应段；无 id 的进度文本收成 `agent_thought_chunk` |
| `thinking` | `agent_thought_chunk` |
| `tool_call` / `tool_result` / `command_output` | `tool_call` / `tool_call_update`，保留 toolCallId、标题、状态和输出摘要 |
| `tool_approval_required` / `agent_prompt_required` / `mcp_oauth_required` / `install_prompt` | 独立 `permission` 事件。不自动同意，不把本轮标成回答成功，也不写成 `timeline.item` |
| `run_suspended` / `run_resumed` | 更新对应 `permission` 或发 `notification`，不把本轮结算为 `end_turn` |
| `context_compacted` | `compaction_update` |
| `agent_query` | 不进时间线。只保存 `assistant_message_id`，供取消使用 |
| `complete` | 若 `suspended` 非空，发 `permission` 事件；若 `error` 非空，本轮失败；否则 `end_turn`。尚无回答且带 `final_content` 时先补一条 `agent_message_chunk` |
| `stop` | `cancelled` |
| `error` 且 `done=true` | 本轮失败 |
| `error` 且 `done=false` | 忽略该帧，继续读流。与原生「非终态 error 后面仍可 complete」一致 |
| `heartbeat` / `session_title` | 不进时间线。标题仍由原生会话列表展示 |

官方 ACP runtime 不经过这张表。它的 `session/update` 直接进入同一个 `Reduce`。因此 Claude/Codex 以后接入时，页面和 Reduce 不变，只注册新的进程启动配置。

## 运行语义

- 创建会话调用 `POST /api/v1/sessions`，使用返回的普通 Session ID。打开已有会话时用 `GET /api/v1/sessions/:id` 核对用户和空间。不新增会话 kind，不加表。
- 上传仍由页面调用现有附件接口。`prompt` 只带附件 ID。Host 拒绝空文本、非文本内容块、非法 Agent ID 和非法来源空间。
- 首版 `prompt` 只接受 `agent_mode=smart-reasoning` 的 Agent。判断在 Host 内完成。调用 `/agent-chat` 之前失败时，Host 不确认这条 `clientMessageId`，页面删掉气泡并填回输入。删除 `qa.go` 中的 `acp.IsNativePrompt` 分支。
- 取消：过早取消只记意图；拿到助手消息 ID 后对原生 stop 请求一次。重复取消合并。停止请求成功只表示已送达。12 秒内没有终态则页面显示未确认，并用 `load` 核对。已结束的轮次清掉意图，避免停到下一轮。
- 断流不是成功，也不自动重发 `prompt`。重复终态只处理一次。
- 连接状态放在拥有该连接的进程内。多副本必须把同一连接粘回该进程后才能上线，不纳入首版验收。
- 原生审批在首版只显示时间线外的 `permission` 叠层，并提供打开原生会话的链接。该叠层不能提交同意或拒绝。WeKnora runtime 不调用原生同意接口。

## 历史

`Load` 读取 `GET /api/v1/messages/:session_id/load`，把已保存的用户消息、`agent_steps` 和最终回答投影成 `SessionUpdate` 序列，再经 `Reduce` 得到 `TimelineItem`。一条已保存步骤对应一条更新，不拆回原来的流式分片。页面不再用另一套 `historyEntries` 投影。分页游标仍是原生 `before_time`。一次交互结束后若重新 `load`，按 `messageId` 替换临时条目。进行中的轮次不在刷新后续接。

官方 ACP 的 `session/load` 回放走同一 `Reduce`。首版没有该 runtime，不实现这条回放。

## 失败

| 条件 | 页面 |
|---|---|
| 打开会话或加载历史失败 | 错误文案，不插入假消息 |
| `prompt` 在 Host 确认前失败（校验、404、网络） | 删除该 `clientMessageId` 的气泡，文字和附件填回输入框，不重发 |
| Host 已确认后失败，含原生 409、附件不属于本会话、执行失败 | 保留气泡，不填回输入，不重发。执行失败另发 `notification`，与断线区分 |
| 停止超时 | 未确认。不显示已停止 |
| 需要审批或输入 | 时间线外的 `permission` 叠层，并链接到同一 Session 的原生页 |
| timeline 连接断开且本轮已提交 | 断线提示，引导 `load` |

## 文件范围

| 位置 | 动作 |
|---|---|
| 新建 Host 包（由现有 `internal/agent/acp/` 演进而来） | `Reduce`、WeKnoraRuntime、timeline 通道、连接生命周期。官方 ACP client 只留接口和夹具，不拉起进程 |
| `internal/router/router.go` | 只注册新的 timeline 路由，继续用 `WEKNORA_GENERAL_SESSION_QA_ENABLED` |
| `internal/handler/session/qa.go` | 删除 ACP 专用分支，不增加其它判断 |
| `frontend/src/views/generalSessionQA/` | 只渲染 `TimelineItem`。按 kind 分发。复用 Markdown、Agent 选择器、附件组件 |
| `frontend/src/api/acp/` | 删除页面用的 ACP JSON-RPC 客户端，改为 timeline 通道客户端 |
| 原生 `frontend/src/views/chat`、`streame.ts`、`useChatStreamHandler.ts` | 不改 |

关闭方式不变：后端 `WEKNORA_GENERAL_SESSION_QA_ENABLED=false` 后重启；前端 `VITE_GENERAL_SESSION_QA_ENABLED=false` 后重启 Vite 或重新构建。已有普通会话仍从原生页访问。无数据库迁移。

## 测试

- `Reduce`：分片追加、replace、kind 切换开新段、工具原地更新、plan、compaction、重复终态、未完成的 error 帧。`permission` 另测为独立事件，不进入 `TimelineItem`。
- WeKnoraRuntime：用 httptest 喂原生 SSE 夹具，断言收成的 `SessionUpdate` 和最终 `TimelineItem`。覆盖提前取消、重复取消、409、附件拒绝、审批、断流。
- 原生回归：`qa.go` 删除分支后，`go test ./internal/handler/session ./internal/router` 保持通过。浏览器原生发送路径不引用 Host。
- 前端：timeline reducer 夹具覆盖交错顺序、切会话丢弃旧事件、`messageId` 替换临时用户消息。`npm run type-check`。不把新用例加进原生 `streame` 测试来证明通用页。

## 首版不做

Claude、Codex 进程；官方 `session/load`；通用页内完成审批；刷新后续接进行中的流；多副本；虚拟列表；独立会话表。
