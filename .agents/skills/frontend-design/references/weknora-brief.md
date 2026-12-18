# WeKnora 通用 Session QA 视觉约束

这份说明钉死了视觉方向。和 `SKILL.md` 的默认流程冲突时，以这里为准。

## 范围

只调整 `frontend/src/views/generalSessionQA/` 的样式和组件结构。原生会话页 `frontend/src/views/chat/`、`/agent-chat`、`useStream` 保持不动。

## 已定的视觉

- 颜色、圆角、边框、字号使用页面里已经在用的 TDesign CSS 变量，例如 `--td-text-color-primary`、`--td-text-color-secondary`、`--td-text-color-placeholder`、`--td-component-stroke`、`--td-bg-color-container`、`--td-bg-color-container-hover`、`--td-brand-color`、`--td-success-color`、`--td-error-color`。不新增色板，不写一套新的十六进制颜色。
- 不引入新的字族。正文字号保持 13px 到 14px，行高约 20px。
- 布局对齐 agent-forge 的预览线程，而不是气泡聊天或落地页：
  - 用户消息是通栏卡片，附件名在正文上方。
  - 助手侧是左侧时间线。圆点表示正文、进行中、完成、失败，竖线在下一条用户消息前结束。
  - 思考默认可折叠，流式输出时展开。
  - 工具调用显示名称和状态，详情放在可展开区域。
  - 待办是带完成计数的列表，已完成项用删除线。
  - 输入区是圆角卡片：附件、多行文本、智能体选择、发送。进行中时发送按钮变为停止。
- 权限不是时间线条目。它显示在输入框上方，只提供跳到原生会话的链接，没有同意或拒绝按钮。
- 不加入场动画，不做首屏大标题。动效只用于状态变化，例如正在生成的圆点。

## 协议不能为了样式改掉

浏览器看到的仍是 TimelineItem：`user_message`、`assistant_message`、`reasoning`、`tool_call`、`todo`、`notification`、`compaction`、`raw`。未知种类继续按原文显示。确认前失败要收回本条并还原输入；确认后保留气泡。停止、断线和重复终态沿用现有 composable。

## 打磨时可以做的事

在上面的约束里调整间距、对齐、焦点环、对比度和空态文案。文案用现有 i18n 键，按钮写出动作本身。键盘焦点必须可见。窄屏下时间线和输入框仍然可用。
