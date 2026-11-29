# Life Engine

The shared personal data layer for the agent harness: the system of record for a person's **goals, tasks and events**, and the alerts on them. A reminder is an alert on a task or event, a routine is a task that repeats, and the day is a view, not a record ([ADR 0008](https://github.com/kumarabd/project-hub/blob/main/projects/life-engine/adr/0008-goal-task-event-primitives.md)). One operation registry serves the router (`POST /api/v1/operations/<name>`, for apps) and MCP (`/mcp`, for the agent via mcp-hub). Design, contract and plan live in Project Hub: [`projects/life-engine/`](https://github.com/kumarabd/project-hub/tree/main/projects/life-engine).

## Status

Clean-slate rebuild on branch `clean-slate-engine` (2026-10-21), not yet merged or deployed. Implemented and tested against Postgres 17 and a real Temporal server: goals (progress derived from linked tasks), tasks and calendar events (versioned, soft-delete, repeating on the person's local clock, alert before, snooze, per-occurrence completion), a `subject` of person or agent on every item, `day_get`, `batch_apply`/`batch_undo`/`batch_dry_run`, settings, audit history, and the `events_pending`/`events_ack` contract (the engine emits no events, so it answers empty).

The engine owns the clock: it keeps a Temporal Schedule matched to each item with an alert (`internal/clock`, updated in place, native recurrence in the item's zone) and runs the worker for `FireWorkflow`. A person's alert is posted to the gateway's events intake (`GATEWAY_EVENTS_URL`, `GATEWAY_EVENTS_TOKEN`), which stores it in their inbox and pushes it to their devices; mcp-hub is not involved. An agent's alert signals the conversation it was created from. Needs `TEMPORAL_ADDRESS` and `TENANT_SLUG` together (alerts are off without them). Migration 0022 drops the older model (reminders, schedules, routines, plan, steps, commitments, monitors, trackers and views, journal, notes, captures, attachments): nothing is migrated.

Artifacts are `{template, params, sources}` (`templates_get` lists the templates and their schemas); the current templates include authored documents/decks and boards plus app-backed collections, trackers and live dashboards. Views, the old view kit and numeric measurements are removed ([ADR 0011](https://github.com/kumarabd/project-hub/blob/main/projects/life-engine/adr/0011-artifacts-are-templates-apps-are-backends.md)). Not here: the client apps, which draw the templates natively.

## Run

```sh
make test-db                       # disposable Postgres on :56393
export TEST_DATABASE_URL=postgres://life_test:local-life-test-only@127.0.0.1:56393/life_test
make check                         # format, vet, unit tests, build, OpenAPI drift
make integration                   # full tests against Postgres, with -race
# LIVE_TEMPORAL_ADDRESS=host:7233 go test ./internal/clock -run Live   # real Temporal; needs TenantSlug, WakeKind, WakeSubject, WakeUserVisible registered
DATABASE_URL=$TEST_DATABASE_URL make run   # serves on 127.0.0.1:8093
```

`make contract` regenerates `api/openapi.json` after changing operations.

## Conventions (same as finance-engine and retro)

- Writes carry `idempotency_key`; a retry replays the stored response. Edits carry `expected_version`; a stale one returns `conflict`.
- Errors are `{"error":{"code","message"}}`: `invalid_input` 400, `not_found` 404, `conflict`/`duplicate` 409, `too_large` 413, `busy` 503, `internal` 500.
- One person per database; the engine has no authentication or user handling. The router verifies Clerk and the tenant's network policy is the boundary, so never expose this service directly.
- Timestamps are RFC 3339 UTC. A repeating item repeats on its own IANA zone's wall-clock time.
- `artifacts_list` returns paged document and deck summaries, optionally filtered by creator agent ID. Artifact creator is immutable provenance, not authorization: MCP uses the forwarded session key, or the direct plugin's runtime-supplied `X-Agent-ID` when no valid session key is available. Legacy and non-agent writes may have no creator. Artifact updates retain tags when omitted and clear them when sent as `[]`.
- The engine owns the clock (Temporal Schedules, see Status). A person's alert is posted straight to the gateway by `FireWorkflow`; `events_pending` is empty: the engine emits no events, and the agent reaches the person with `notify_user`.
- Add a numbered migration; never edit an applied one.
- "Today" is computed in the time zone from `settings_get`; set it first.

## Client fixtures

`fixtures/*.json` are real responses recorded from this engine (regenerate with
`LIFE_WRITE_FIXTURES=$PWD/fixtures go test ./internal/engine -run TestWriteClientFixtures`, needs `TEST_DATABASE_URL`). Client apps
decode them in their own tests so a contract change shows up as a failing test, not a broken screen; the iOS app keeps a copy
under `Tests/Fixtures/life`. IDs the scenario chooses are fixed; timestamps are whatever the server produced.
