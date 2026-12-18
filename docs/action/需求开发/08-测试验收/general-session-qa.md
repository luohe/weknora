> 状态：代码验收通过，浏览器联调未跑 | 日期：2026-12-17

# 通用 Session QA 验收记录

[产品需求](../02-PRD/general-session-qa.md) · [技术方案](../03-TRD/general-session-qa.md) · [任务拆解](../07-任务拆解与排期/general-session-qa.md)

## 已跑命令

```bash
go test -race ./internal/agent/acp ./internal/handler/session ./internal/router -count=1
```

结果：三个包都是 `ok`。覆盖 Reduce、原生 SSE 映射、Host 确认与取消、timeline HTTP、历史投影，以及会话和路由回归。`qa.go` 不再引用 `acp`。

```bash
frontend/node_modules/.bin/tsx --test frontend/src/views/generalSessionQA/timeline.test.ts
```

结果：通过。覆盖用户气泡按 `clientMessageId` 合并、确认前撤回并取回草稿、确认后保留气泡、审批不进时间线、未知 kind 保留为 raw。

```bash
cd frontend && ./node_modules/.bin/vue-tsc --build --pretty false
```

结果：通过。本机 `vue-tsc --noEmit` 不会按项目配置检查，改用仓库里的 `vue-tsc --build`。

## 未跑

真实模型问答、两页并发、审批只能跳转原生页。这三项没有在浏览器里走过，不能写成已通过。
