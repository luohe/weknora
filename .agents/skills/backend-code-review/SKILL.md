---
name: backend-code-review
description: Review or audit WeKnora Go backend changes for concrete regressions in HTTP contracts, tenant and session permissions, service behavior, persistence, migrations, or sandbox integration. Use for a requested review of files or diffs under internal/, cmd/server/, or migrations/.
---

# WeKnora Backend Code Review

Read the requested diff, the behavior it changes, its callers, and the closest tests. Use the repository's CONTRIBUTING.md and any more specific instructions. Follow the relevant path from router to handler to service and repository. For Tool, Agent, or Sandbox changes, include the execution boundary when it determines correctness.

- **Routes and contracts** — Check existing authentication and scope guards, input validation, error semantics, and compatibility with current API clients. For streaming responses, check event order, completion, cancellation, and reconnect behavior. If a documented route or DTO changes, check the Swagger annotations and generated artifacts.
- **Resource ownership** — Check that tenant, user, session, agent, and attachment ownership are enforced before reads or writes. Follow background jobs and server callbacks when they can cross the request boundary. Look for sensitive values in logs, events, or persisted messages.
- **Persistence** — Check GORM tenant predicates, transaction boundaries, concurrent writes and retries, old rows, and migration coverage for supported database modes affected by the change.
- **Agent execution** — Trace model, tool, and sandbox failures. Check whether cancellation, approvals, or reconnect can duplicate execution, strand a session, or leave conflicting run state.

Use the smallest relevant existing tests. From the repository root, run `go test -race ./internal/<package> -count=1` for the affected packages and `make docs-check` for changed API contracts. Generate Swagger with `make docs` when implementing a contract change. During a review, report any generated diff or baseline failure with evidence.

Lead with findings ordered by severity. Include the file and line, trigger, impact, and a concrete fix direction. If there are no findings, state that and name any material verification gaps.
