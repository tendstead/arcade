# Working on Tendstead Arcade

Read [product](docs/product.md), [architecture](docs/architecture.md), [design](docs/design.md) and [implementation plan](docs/implementation-plan.md) before changing code. The November brief and prototype reports are historical. Implement only the approved batch, include regression tests and record unresolved issues. Never infer approval for the next batch from a passing build.

## Required dependency preflight

- At the start of **each implementation batch**, the connected maintainer or coordinating agent must run `make update-deps`, review the manifest and lockfile diffs, then run `make deps` and `make check`. Update npm dependencies and Go modules. Keep TypeScript on the latest stable **6.x**. Never install TypeScript 7, bypass peer checks, lower dependency versions to match a cache, or reuse another project's node_modules. A future compiler migration needs explicit review.
- Use current @tendstead/ui exports, including Modal. Read the actual installed types. Report incompatible updates instead of weakening checks. Preserve the npm lockfile, go.mod and go.sum together with relevant changes.
- For an offline Pi run, perform the connected preflight **before handoff**. Supply the verified checkout and matching dependency caches. Explicitly include these instructions in the prompt when context discovery is disabled. Pi runs `make check-local` offline, including both builds. The coordinator must rerun `make check` online after the batch. Never claim online verification from cached results.
- Run a focused integration test for changed capabilities, including denied paths and failure cases. Start a preview from the reviewed revision for manual approval. Do not mark untested features as verified.

## Runner contract

For runner work on a prepared snapshot run `make deps`, verify that go.mod, go.sum and web/package-lock.json are unchanged, run `make fmt`, then `make check-local`. Do not update dependencies during this sequence. Keep the literal check-local target in the Makefile. The worker must not require Docker, a database or live provider credentials. Keep formatter output in cmd, internal and web. Run the separate `make check` Docker suite on a connected development host. See [check details](README.md#development-checks).

## Boundaries

Keep source files read-only. Use synthetic fixtures, no real game files, personal data, NAS paths, credentials, private addresses or machine-specific settings in tracked files, screenshots or model prompts. Keep tests on loopback with isolated data. No production changes, NAS scans, external lookups, GPU inference or deployment as incidental tests. Do not execute game files or installer recipes.

Use the Tendstead Roadmap directly on GitHub. Do not clone it. Do not publish, push, create PRs or merge without authorization. Only signed alex-heine commits may be pushed. On signing timeout retry once, then stop and report. Manual review precedes merging.
