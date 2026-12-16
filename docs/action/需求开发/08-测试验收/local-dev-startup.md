# 本地开发与验证

| 组件 | WeKnora 环境 |
|---|---|
| 后端 | Go 1.26+，CGO 和 C 编译器 |
| 前端 | Node.js 22，Vue 3、TypeScript、Vite，使用 npm 和仓库锁文件 |
| 文档解析 | Python 3.10.18+、uv，锁文件在 `docreader/uv.lock` |
| BMAD 需求文档 Skill | BMAD 6.11.0 随项目安装，配置在 `_bmad/`。运行配置解析脚本需要 uv 与 Python 3.11+ |
| 基础设施 | Docker Compose 管理 PostgreSQL（开发默认 ParadeDB）、Redis 和 DocReader，按需启用向量库 |
| API 文档 | Go 注解和 `make docs` 生成的 Swagger |

从仓库根目录用 `bash scripts/check-dev-workflow.sh` 查看当前环境。对本机用 `n` 管理的 Node，可以把已有版本目录临时加到 PATH，无需修改全局版本。脚本会报告当前 shell 的版本。

## 第一次启动或完整联调

1. 根目录缺少 `.env` 时，从 `.env.example` 创建。机器专属配置放在 `.env.local`。如已运行 PostgreSQL、Redis、DocReader 或 Weaviate，先检查服务状态并复用。
2. 需要启动依赖时用 `make dev-start`，也可用 `make dev-status` 查看现有开发栈。默认 DocReader 由 Compose 启动。
3. 在不同终端运行 `make dev-app` 和 `make dev-frontend`。服务默认端口为 8080、5173。健康接口在 `http://127.0.0.1:8080/health`。
4. 需要独立调试 DocReader 时，从仓库根目录运行 `uv sync --project docreader --locked`，再用 `uv run --project docreader -m docreader.main`。复用本机环境中的 DocReader 认证配置，客户端与服务端的认证需要一致，检查端口 50051 的现有监听。

## 按变更范围验证

| 变更 | 命令 |
|---|---|
| Go 包 | `go test -race ./internal/<package> -count=1`，全量门禁用 `make test` |
| HTTP API / Swagger | `make docs`（契约变更时），再用 `make docs-check` |
| 前端 | `cd frontend && npm ci`（首次或锁文件变化时），`npm test`、`npm run type-check`、`npm run build` |
| 国际化 | 在 `frontend/` 运行 `npm run check-i18n` |
| DocReader | `uv run --project docreader python -m unittest discover -s docreader/tests -p 'test_*.py' -v` |
| DocReader 浏览器相关测试 | 按 CI 预先安装 WebKit，使用 `uv run --project docreader python -m playwright install webkit`，Linux 系统依赖见 CI |
| 浏览器验收 | 用本地运行的真实前后端，逐项验证 PRD；涉及对话时覆盖发送、流式展示、停止、刷新后历史 |

依据 [WeKnora 开发指南](../../../../website-docs/06-development/01-dev-guide.md)、[贡献指南](../../../../CONTRIBUTING.md) 和 [DocReader CI](../../../../.github/workflows/docreader.yml)。数据库、模型密钥、用户数据和机器专属配置留在各自的环境中。
