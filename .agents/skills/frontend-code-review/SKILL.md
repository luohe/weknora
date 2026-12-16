---
name: frontend-code-review
description: Review or audit WeKnora Vue and TypeScript changes under frontend/ for reproducible UI regressions, state or route bugs, API and streaming mismatches, accessibility issues, and concrete performance defects.
---

# WeKnora Frontend Code Review

Read the diff, neighboring Vue components and composables, routes, API callers, and relevant tests. For review-and-fix requests, establish findings before editing. Review only what the change affects.

- **Components and navigation** — Check ownership of state between Vue components, composables, stores, and routes. Verify cleanup of listeners, timers, and subscriptions on unmount or session changes. Check TDesign component conventions, keyboard and focus behavior, labels, and loading, empty, and failure states.
- **API and streaming** — Compare request payloads and event parsing with the Go handler or DTO. Check sequence, final state, error and cancellation paths. If reconnect is supported, check that late or duplicate events cannot corrupt a different session. Read `frontend/src/api/chat/` and `frontend/src/composables/useChatStreamHandler.ts` for existing chat conventions when relevant.
- **Access and output** — Check route or control visibility against server permissions, rendered content against the existing sanitization boundary, and user-facing strings against the i18n conventions.
- **Verification** — Read the nearest tests before proposing new coverage. Run focused tests with `npm test -- <path>` from `frontend/`. Use `npm run type-check` for type changes and `npm run check-i18n` for locale changes.

Lead with findings ordered by severity. For each, include the file and line, the user-visible or contract failure, and a fix direction. Report any material gap between local checks and browser behavior.
