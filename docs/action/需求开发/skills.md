# 阶段与 Skill 映射

阶段、Skill 名称和产物位置沿用 AgentForge 需求开发指引。项目内安装保留 Skill 原名，在 Codex 中按短名称识别。表中的命名空间用于标注原插件来源。

| 开发阶段 | Skill | 产出物 | 存放到 |
|---------|-------|--------|-------|
| 产品规划 | `bmad-product-brief` | 产品简报（愿景、问题、方案、差异化） | `00-总体规划/` |
| PRD 写作 | `bmad-prd` | 产品需求文档 | `02-PRD/` |
| UX 设计 | `bmad-ux` | UX Design / 交互方案 | `06-交互与流程/` |
| 领域建模 | `mattpocock-skills:domain-modeling` | 领域建模文档 | `04-架构设计/` |
| 领域建模压测 | `mattpocock-skills:grilling` | 压测结果（`*-pressure-test.md`） | 与 spec 同目录 |
| 架构设计 | `mattpocock-skills:codebase-design` | 架构设计文档 | `04-架构设计/` |
| 架构设计压测 | `mattpocock-skills:grilling` | 压测结果（`*-pressure-test.md`） | 与 spec 同目录 |
| 技术设计 | `superpowers:brainstorming` | TRD 文档 | `03-TRD/` |
| 设计压测 | `superpowers:design-pressure-test` | 压测结果（`*-pressure-test.md`） | 与 spec 同目录 |
| 实现计划（接口） | `mattpocock-skills:codebase-design` | 接口定义 | `05-接口与数据契约/` |
| 实现计划 | `superpowers:writing-plans` | 任务分解计划 | `07-任务拆解与排期/` |
| 工作空间隔离 | `superpowers:using-git-worktrees` | 独立分支 | — |
| 编码实现 | `superpowers:subagent-driven-development` / `superpowers:executing-plans` | 代码 | — |
| TDD 测试 | `superpowers:test-driven-development` | 测试文件 | `08-测试验收/` |
| 调试 | `superpowers:systematic-debugging` | 修复代码 | — |
| 代码审查 | `superpowers:requesting-code-review` / `superpowers:receiving-code-review` | 审查意见 | — |
| 完成验证 | `superpowers:verification-before-completion` | 验证通过 | `08-测试验收/` |
| 分支收尾 | `superpowers:finishing-a-development-branch` | PR 或合并 | `09-发布运维/` |
| 并行任务 | `superpowers:dispatching-parallel-agents` | 多子代理执行 | — |

## 本地安装与版本

- [BMAD Method 6.11.0](https://www.npmjs.com/package/bmad-method/v/6.11.0) 提供 `bmad-product-brief`、`bmad-prd`、`bmad-ux`。随项目保留其模板和评审依赖 `bmad-review`，共享运行脚本在 `_bmad/scripts/`。
- [Superpowers](https://github.com/obra/superpowers) 使用本机已安装的 5.1.3，迁移表中可定位的 Skill 及 `using-superpowers` 入口。
- mattpocock-skills 使用原项目可用的本机 1.3.1，迁移 `domain-modeling`、`codebase-design` 与 `grilling`。
- `superpowers:design-pressure-test` 在源项目、本机插件及所查的官方 Superpowers 版本中未找到原件。设计压测在当前环境可使用表中已有的 `grilling`，专用 Skill 保留待补。

Skill 目录在 [.agents/skills](../../../.agents/skills/)。Claude 通过 `.claude/skills` 使用同一份目录。项目流程的产物目录规则优先于各 Skill 自带的默认路径。

## WeKnora 项目级审查与测试

这三项保留 AgentForge 的 Skill 名称，规则和命令按 WeKnora 的技术栈适配。它们补充上表中的通用审查和测试流程。

| 场景 | 项目 Skill |
|---|---|
| Go 后端审查，涵盖 API 契约、租户和会话权限、持久化与迁移 | [backend-code-review](../../../.agents/skills/backend-code-review/SKILL.md) |
| Vue 前端审查，涵盖组件状态、流式事件、可访问性和国际化 | [frontend-code-review](../../../.agents/skills/frontend-code-review/SKILL.md) |
| 前端回归测试，涵盖现有聊天与后续适用的 ACP 消息处理 | [frontend-testing](../../../.agents/skills/frontend-testing/SKILL.md) |
| 通用 Session QA 的界面打磨。官方 `frontend-design` 流程保留，视觉方向由项目 brief 钉死 | [frontend-design](../../../.agents/skills/frontend-design/SKILL.md) |
| 编写 Vue 组件和 composable。官方 `vue-best-practices` 保留，组件位置和测试命令由项目说明钉死 | [vue-best-practices](../../../.agents/skills/vue-best-practices/SKILL.md) |
