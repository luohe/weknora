---
name: frontend-testing
description: Write or change WeKnora frontend tests under frontend/, or choose a test strategy for Vue components, composables, chat and ACP events, API adapters, and route behavior.
---

# WeKnora Frontend Testing

Read the changed code, nearest `.test.ts` or `.test.mjs` files, frontend/package.json, and the verification section of CONTRIBUTING.md. Tests run through `tsx --test` and use the repository's existing Node test conventions.

1. Define an observable behavior and choose the smallest boundary that owns it. Use pure parsing or state tests for protocol logic and browser verification for rendered behavior or user interaction.
2. Reproduce the relevant failure when practical. Use representative messages or payloads from the actual contract. Mock only external boundaries that would obscure the behavior or make the test unstable.
3. For a chat or ACP change, consider the cases the diff affects, such as assembling chunks into one reply, updating tools, terminating a run, ignoring stale events on session switch, and reconnecting or replaying history. Keep ACP-shaped fixtures for code that consumes ACP.
4. From `frontend/`, run `npm test -- <path>`, then the affected tests or `npm test`. Use `npm run type-check` and `npm run build` when the changed scope calls for them. Cover actual focus, scrolling, and live streaming in a browser when those behaviors are part of the change.
5. Report the command, result, and any behavior left for integration or browser verification.
