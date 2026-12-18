> 状态：已归档 | 日期：2026-12-17

# 通用 Session QA 任务拆解（浏览器直连 ACP）

已被 [新计划](../07-任务拆解与排期/general-session-qa.md) 替代。保留本文只为对照旧方案，不要再按 T1–T5 实现。

## 排期与依赖

| 顺序 | 任务 | 预期变更 | 验收和证据 |
|---|---|---|---|
| T1 | ACP 路由、握手与会话 | 新建 `internal/agent/acp/`；在 `internal/router/` 注册同源入口 | AC-01、AC-06 |
| T2 | 原生请求桥接和事件转换 | ACP 模块映射问答、附件 ID、流式回答、工具进度和完成 | AC-02、AC-03、AC-06 |
| T3 | 停止与断线 | 助手 ID、提前取消、重复停止、有界确认 | AC-04、AC-05、AC-06 |
| T4 | 独立页面和 ACP 客户端 | `frontend/src/views/generalSessionQA/`、`frontend/src/api/acp/` | AC-01 至 AC-06 |
| T5 | 集成验收和回退 | 新旧入口、关闭开关 | AC-01 至 AC-07 |
