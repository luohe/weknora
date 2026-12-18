> 状态：草稿 | 日期：2026-12-17

# 通用 Session QA Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把通用 Session QA 从「浏览器直连 ACP」改成旁路 Timeline Host：页面只渲染 `TimelineItem`，Go 把 WeKnora SSE 收成 `SessionUpdate` 再 `Reduce`。

**Architecture:** `internal/agent/acp` 保留为 Host 包。`Reduce` 是唯一的时间线归并。`WeKnoraRuntime` 只产出 `SessionUpdate` 和独立的 `permission` 事件。官方 ACP runtime 本计划只留接口，不拉起进程。原生 `/agent-chat`、`executeQA`、`useStream()` 不改；删除 `qa.go` 里的 `acp.IsNativePrompt` 分支。

**Tech Stack:** Go、Gin、进程内 HTTP、Vue 3、TypeScript、现有 `tsx --test`。

[产品需求](../02-PRD/general-session-qa.md) · [技术方案](../03-TRD/general-session-qa.md) · [架构](../04-架构设计/general-session-qa.md) · [决策](../10-决策记录/general-session-qa-timeline-host.md)

## 文件

| 文件 | 职责 |
|---|---|
| `internal/agent/acp/timeline.go` | `SessionUpdate`、`TimelineItem`、`Reduce` |
| `internal/agent/acp/timeline_test.go` | 分片、工具、plan、compaction、重复终态 |
| `internal/agent/acp/weknora.go` | 原生 SSE 帧 → `SessionUpdate` 或 `Permission` |
| `internal/agent/acp/weknora_test.go` | 映射夹具 |
| `internal/agent/acp/host.go` | `Open` / `Prompt` / `Cancel` / `Load`，确认前后失败语义 |
| `internal/agent/acp/runtime.go` | runtime 接口；`OfficialAcpRuntime` 只有未启用的构造失败 |
| `internal/agent/acp/timeline_http.go` | 同源 SSE：页面 POST 命令，GET 收事件 |
| `internal/router/router.go` | `/api/v1/session-qa/timeline` 替换 `/acp` |
| `internal/handler/session/qa.go` | 删除 `IsNativePrompt` 分支 |
| `frontend/src/views/generalSessionQA/timeline.ts` | 页面侧合并、失败回滚、历史替换 |
| `frontend/src/api/timeline/index.ts` | timeline 通道客户端，替代 `frontend/src/api/acp/index.ts` |
| `frontend/src/views/generalSessionQA/index.vue` | 按 kind 渲染，permission 叠在时间线外 |

原生 `frontend/src/views/chat`、`streame.ts`、`useChatStreamHandler.ts` 不在本计划内。

---

### Task 1: Reduce 文本分片

**Files:**
- Create: `internal/agent/acp/timeline.go`
- Test: `internal/agent/acp/timeline_test.go`

- [x] **Step 1: 写失败测试**

```go
func TestReduceAppendsThenSplitsOnKindChange(t *testing.T) {
	r := NewReducer()
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "First"})
	r.Apply(SessionUpdate{Kind: "agent_thought_chunk", Text: "Think"})
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Last"})
	got := r.Items()
	if len(got) != 3 || got[0].Kind != "assistant_message" || got[0].Text != "First" ||
		got[1].Kind != "reasoning" || got[1].Text != "Think" ||
		got[2].Kind != "assistant_message" || got[2].Text != "Last" {
		t.Fatalf("%+v", got)
	}
}

func TestReduceReplacesSameEventID(t *testing.T) {
	r := NewReducer()
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Hel", EventID: "e1"})
	r.Apply(SessionUpdate{Kind: "agent_message_chunk", Text: "Hello", EventID: "e1", Replace: true})
	if items := r.Items(); len(items) != 1 || items[0].Text != "Hello" {
		t.Fatalf("%+v", items)
	}
}
```

- [x] **Step 2: 运行并确认失败**

Run: `go test ./internal/agent/acp -run 'TestReduceAppendsThenSplitsOnKindChange|TestReduceReplacesSameEventID' -count=1`

Expected: FAIL，`NewReducer` 未定义。

- [x] **Step 3: 实现最小 Reduce**

`SessionUpdate.Kind` 取 `agent_message_chunk` 与 `agent_thought_chunk`。`TimelineItem.Kind` 分别是 `assistant_message` 与 `reasoning`。同一条当前段在 kind 与 `EventID` 都相同且 `Replace=false` 时追加文本；`Replace=true` 覆盖该 `EventID`。kind 变化时开新段。没有 `EventID` 时，连续同 kind 共用 fallback id，直到另一种更新打断。

- [x] **Step 4: 测试通过**

Run: `go test ./internal/agent/acp -run 'TestReduce' -count=1`

Expected: PASS

---

### Task 2: 工具、plan、compaction、终态

**Files:**
- Modify: `internal/agent/acp/timeline.go`
- Test: `internal/agent/acp/timeline_test.go`

- [x] **Step 1: 写失败测试**

覆盖：`tool_call` 后 `tool_call_update` 仍是一条、位置不变；随后的回答是新段；`plan` 变成一条 `todo`；`compaction_update` 变成 `compaction`；第二次 `end_turn` 不追加条目。

- [x] **Step 2: 运行确认失败**

Run: `go test ./internal/agent/acp -run 'TestReduceTool|TestReducePlan|TestReduceDuplicateTerminal' -count=1`

Expected: FAIL

- [x] **Step 3: 实现**

`tool_call` / `tool_call_update` 按 `ToolCallID` 原地更新 `status` 与 `title`。`plan` 整表替换 id 为 `acp-plan` 的 `todo`。终态只记录在 `Reducer.Settled`，不生成聊天气泡。

- [x] **Step 4: 测试通过**

Run: `go test ./internal/agent/acp -run 'TestReduce' -count=1`

Expected: PASS

---

### Task 3: 原生 SSE 映射

**Files:**
- Create: `internal/agent/acp/weknora.go`
- Test: `internal/agent/acp/weknora_test.go`

- [x] **Step 1: 写失败测试**

用 TRD 的映射表做表驱动测试。至少包括：

- `answer` 增量 → `agent_message_chunk`
- `progress` 且有 `event_id` → 同一 `EventID` 的 replace
- `thinking` → `agent_thought_chunk`
- `tool_approval_required` → `EventPermission`，`Updates` 为空
- `error` 且 `done=false` → 空结果
- `error` 且 `done=true` → 终态失败
- `agent_query` → 只返回 assistant id，不产生 update
- `complete` 且 `suspended` 非空 → `EventPermission`，不是 `end_turn`

- [x] **Step 2: 运行确认失败**

Run: `go test ./internal/agent/acp -run TestMapNativeFrame -count=1`

Expected: FAIL

- [x] **Step 3: 实现 `MapNativeFrame`**

签名：

```go
type MapResult struct {
	Updates     []SessionUpdate
	Permission  *PermissionEvent
	AssistantID string
	Terminal    string // "", "end_turn", "cancelled", "error"
}

func MapNativeFrame(frame nativeEvent) MapResult
```

`permission` 不得放进 `Updates`。

- [x] **Step 4: 测试通过**

Run: `go test ./internal/agent/acp -run 'TestMapNativeFrame|TestReduce' -count=1`

Expected: PASS

---

### Task 4: Host 的确认与取消

**Files:**
- Create: `internal/agent/acp/host.go`
- Create: `internal/agent/acp/runtime.go`
- Test: `internal/agent/acp/host_test.go`

- [x] **Step 1: 写失败测试**

`Prompt` 在 runtime 返回前先发出用户 `TimelineItem`，`ClientMessageID` 与入参相同。runtime 在确认前返回错误时，Host 再发一条撤回（`RetractClientMessageID`），且不调用 runtime 的第二次方法。runtime 确认后返回 409 时，不发撤回。`Cancel` 在 assistant id 出现前只记意图，id 出现后 stop 一次；再调 `Cancel` 不再 stop。

- [x] **Step 2: 运行确认失败**

Run: `go test ./internal/agent/acp -run 'TestHostPrompt|TestHostCancel' -count=1`

Expected: FAIL

- [x] **Step 3: 实现**

`Runtime` 接口：

```go
type Runtime interface {
	Prompt(ctx context.Context, req PromptRequest, emit func(HostEvent)) error
	Cancel(ctx context.Context, sessionID, assistantID string) error
	Load(ctx context.Context, sessionID string) ([]TimelineItem, error)
}
```

`OfficialAcpRuntime` 的 `Prompt` 返回 `errors.New("official ACP runtime is not enabled")`。本任务用 fake runtime 测 Host。WeKnora 的真实 HTTP 仍用现有 `bridge`，在 Task 5 接到这个接口上。

确认点：`WeKnoraRuntime` 在 `POST /agent-chat` 返回 200 且 `Content-Type` 为 `text/event-stream` 之后才算确认。在此之前的 4xx/网络错误走撤回。

- [x] **Step 4: 测试通过**

Run: `go test ./internal/agent/acp -run 'TestHost' -count=1`

Expected: PASS

---

### Task 5: Timeline HTTP，并退出原生 Handler

**Files:**
- Create: `internal/agent/acp/timeline_http.go`
- Modify: `internal/router/router.go`
- Modify: `internal/handler/session/qa.go`
- Modify: `internal/agent/acp/native.go`（删除只被 `qa.go` 使用的 `IsNativePrompt`，若 Host 不再需要）
- Test: `internal/agent/acp/timeline_http_test.go`

- [ ] **Step 1: 写失败测试**

未登录 GET `/api/v1/session-qa/timeline` 得到 401 或 403。已登录 POST `prompt` 后，SSE 第一条用户条目的 `clientMessageId` 等于请求体。功能开关 `WEKNORA_GENERAL_SESSION_QA_ENABLED=false` 时路由不存在。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/agent/acp -run TestTimelineHTTP -count=1`

Expected: FAIL

- [ ] **Step 3: 改路由**

删除 `routes.GET/POST/DELETE("/acp")`。改为：

- `POST /api/v1/session-qa/timeline/prompt`
- `POST /api/v1/session-qa/timeline/cancel`
- `GET /api/v1/session-qa/timeline/events`
- `GET /api/v1/session-qa/timeline/load`

仍用现有 `WEKNORA_GENERAL_SESSION_QA_ENABLED` 与 `rbacGuards`。从 `qa.go` 删除 `acp.IsNativePrompt` 分支和对应 import。

- [ ] **Step 4: 测试通过**

Run: `go test ./internal/agent/acp ./internal/handler/session ./internal/router -count=1`

Expected: PASS。`qa.go` 中不再出现 `acp.`。

---

### Task 6: 历史 Load

**Files:**
- Modify: `internal/agent/acp/weknora.go`
- Test: `internal/agent/acp/weknora_test.go`

- [ ] **Step 1: 写失败测试**

给定一条用户消息、一条带 `agent_steps`（一段 progress、一次工具、最终 content）的助手消息。`ProjectHistory` 经 `Reduce` 后顺序为 user、reasoning 或 assistant 步骤、tool、最终 assistant。条目用消息 id，不用流式 fallback id。两次投影结果相同。

- [ ] **Step 2: 运行确认失败**

Run: `go test ./internal/agent/acp -run TestProjectHistory -count=1`

Expected: FAIL

- [ ] **Step 3: 实现 `ProjectHistory`**

每个已保存步骤变成一条 `SessionUpdate`，再调用 Task 1 的 `Reduce`。不要按字符拆分。

- [ ] **Step 4: 测试通过**

Run: `go test ./internal/agent/acp -run 'TestProjectHistory|TestReduce' -count=1`

Expected: PASS

---

### Task 7: 前端时间线状态

**Files:**
- Modify: `frontend/src/views/generalSessionQA/timeline.ts`
- Modify: `frontend/src/views/generalSessionQA/timeline.test.ts`

- [ ] **Step 1: 改测试**

```ts
test('echoed user message merges on clientMessageId and pre-ack failure restores the draft', () => {
  const state = createTimeline()
  state.insertLocalUser({ clientMessageId: 'c1', text: 'Read', files: ['a.pdf'] })
  state.apply({ type: 'timeline.item', item: { kind: 'user_message', id: 'c1', clientMessageId: 'c1', text: 'Read' } })
  assert.equal(state.items.filter(item => item.kind === 'user_message').length, 1)
  const restored = state.retract('c1')
  assert.equal(restored?.text, 'Read')
  assert.deepEqual(restored?.files, ['a.pdf'])
  assert.equal(state.items.length, 0)
})

test('post-ack failure keeps the user message', () => {
  const state = createTimeline()
  state.insertLocalUser({ clientMessageId: 'c1', text: 'Read', files: [] })
  state.acknowledge('c1')
  assert.equal(state.retract('c1'), undefined)
  assert.equal(state.items.length, 1)
})
```

- [ ] **Step 2: 运行确认失败**

Run: `frontend/node_modules/.bin/tsx --test frontend/src/views/generalSessionQA/timeline.test.ts`

Expected: FAIL

- [ ] **Step 3: 实现 `createTimeline`**

`apply` 对 `assistant_message`、`reasoning`、`tool_call`、`todo`、`compaction`、`notification` 按 TRD 归并。未知 `kind` 保留为 `raw`。`permission` 不进 `items`，进 `permissions`。

- [ ] **Step 4: 测试通过**

Run: 同上命令。

Expected: PASS，且旧的 ACP `sessionUpdate` 测试已删掉，不再引用 `@/api/acp`。

---

### Task 8: 页面改接 timeline 通道

**Files:**
- Create: `frontend/src/api/timeline/index.ts`
- Delete: `frontend/src/api/acp/index.ts`
- Modify: `frontend/src/views/generalSessionQA/index.vue`

- [ ] **Step 1: 客户端**

`TimelineClient.prompt` 在 POST 前调用 `insertLocalUser`。SSE `timeline.item` 调用 `apply`。HTTP 在 Host 确认前失败时调用 `retract`，并把文字、附件交回调用方。确认后的 `session.error` 只设置错误文案。`permission` 事件写入叠层状态。

- [ ] **Step 2: 页面**

`index.vue` 按 `kind` 分支渲染。`permission` 放在时间线上方，只含「打开原生会话」链接，没有同意按钮。删除对 `AcpClient` 的引用。

- [ ] **Step 3: 类型检查**

Run: `cd frontend && ./node_modules/.bin/vue-tsc --noEmit --pretty false`

若仓库脚本是 `npm run type-check` 且本机没有 npm，改用已有的 `vue-tsc` 二进制。

Expected: 无 `generalSessionQA` 与 `api/timeline` 的类型错误。

---

### Task 9: 对照验收记录

**Files:**
- Modify: `docs/action/需求开发/08-测试验收/general-session-qa.md`

- [ ] **Step 1: 跑命令**

```bash
go test -race ./internal/agent/acp ./internal/handler/session ./internal/router -count=1
```

```bash
frontend/node_modules/.bin/tsx --test frontend/src/views/generalSessionQA/timeline.test.ts
```

- [ ] **Step 2: 把命令、结果、未跑的浏览器联调写进验收记录**

未跑项保持为：真实模型问答、两页并发、审批只能跳转原生页。不要写成已通过。

---

## 自检

| TRD 要求 | 任务 |
|---|---|
| `Reduce` 分片、replace、工具、plan、compaction | Task 1–2 |
| 原生 SSE 映射与独立 permission | Task 3 |
| 确认前撤回、确认后保留、取消一次 | Task 4 |
| 新路由、删除 `/acp` 与 `IsNativePrompt` | Task 5 |
| 历史不保留分片边界 | Task 6 |
| 页面合并、填回输入、叠层 | Task 7–8 |
| 官方 ACP 不拉起 | Task 4 的禁用 runtime |
| 原生聊天文件不改 | 文件表排除 |
