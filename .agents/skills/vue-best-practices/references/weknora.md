# WeKnora Vue 约定

写或改 `frontend/` 里的 Vue 组件、composable 时先遵守这里，再使用本 Skill 的通用流程。

- 使用 Vue 3、`<script setup lang="ts">`、Composition API。这个仓库不使用 Options API 或 JSX。
- 跨页面组件放在 `frontend/src/components/`。只服务一个页面的组件放在 `frontend/src/views/<页面>/components/`。通用 Session QA 的事件组件留在 `frontend/src/views/generalSessionQA/components/`。
- 页面状态和请求放在该页的 composable 里。组件接收明确的 props，用事件把操作交回去。
- 界面组件使用已经安装的 TDesign。通用 Session QA 的颜色和圆角继续用现有 TDesign CSS 变量，布局约束见 `frontend-design` 的 `references/weknora-brief.md`。
- 文案走 `frontend/src/i18n`，六种语言一起补。
- 测试用 `frontend/node_modules/.bin/tsx --test`。类型检查在 `frontend/` 里运行 `./node_modules/.bin/vue-tsc --build --pretty false`。不要改成 Vitest 或 Vue Test Utils。
- 改通用 Session QA 时，不要改原生聊天页 `frontend/src/views/chat/`、`useStream` 和 `/agent-chat` 的契约。
