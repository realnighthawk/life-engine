# Life Engine

The shared personal data layer for the agent harness: the system of record for a person's **intentions, commitments, decisions, states, activities, tasks**, linked to each other, plus the artifacts the agent builds for them. One operation registry serves the router (`POST /api/v1/operations/<name>`, for apps) and MCP (`/mcp`, for the agent via mcp-hub). Design, contract and plan live in Project Hub: [`projects/life-engine/`](https://github.com/kumarabd/project-hub/tree/main/projects/life-engine) ([personal model](https://github.com/kumarabd/project-hub/blob/main/projects/life-engine/specs/personal-model.md)).

## Status

Every record is the person's. The agent's own timers and event watches are not here: they are the harness's `schedule` and `watch` tools, with state in the harness's Postgres and delivery by Temporal ([ADR 0014](https://github.com/kumarabd/project-hub/blob/main/projects/life-engine/adr/0014-agent-wakes-and-watches-are-the-harnesss.md)). Events, reminders and routines are not here either: they are the person's calendar, created by the agent in whatever calendar is connected (the `manage-calendar` skill in nighthawk-plugins). A task is something to do, with an optional deadline or cue; it has no alert and does not repeat. Migrations 0034 and 0035 removed watches, `subject`, calendar events, task alerts, repeats and snoozes, and the Temporal clock.

Artifacts are `{template, params, sources}` (`templates_get` lists the templates and their schemas); the current templates include authored documents/decks and boards plus app-backed collections, trackers and live apps. Views, the old view kit and numeric measurements are removed ([ADR 0011](https://github.com/kumarabd/project-hub/blob/main/projects/life-engine/adr/0011-artifacts-are-templates-apps-are-backends.md)). Not here: the client apps, which draw the templates natively. Not here: the client apps, which must drop the removed `subject` field and the goal fixtures.

## Run

```sh
make test-db                       # disposable Postgres on :56393
export TEST_DATABASE_URL=postgres://life_test:local-life-test-only@127.0.0.1:56393/life_test
make check                         # format, vet, unit tests, build, OpenAPI drift
make integration                   # full tests against Postgres, with -race
DATABASE_URL=$TEST_DATABASE_URL make run   # serves on 127.0.0.1:8093
```

`make contract` regenerates `api/openapi.json` after changing operations.

## Conventions (same as finance-engine and retro)

- Writes carry `idempotency_key`; a retry replays the stored response. Edits carry `expected_version`; a stale one returns `conflict`.
- Errors are `{"error":{"code","message"}}`: `invalid_input` 400, `not_found` 404, `conflict`/`duplicate` 409, `too_large` 413, `busy` 503, `internal` 500.
- One person per database; the engine has no authentication or user handling. The router verifies Clerk and the tenant's network policy is the boundary, so never expose this service directly.
- Timestamps are RFC 3339 UTC.
- `artifacts_list` returns paged document and deck summaries, optionally filtered by creator agent ID. Artifact creator is immutable provenance, not authorization: MCP uses the forwarded session key, or the direct plugin's runtime-supplied `X-Agent-ID` when no valid session key is available. Legacy and non-agent writes may have no creator. Artifact updates retain tags when omitted and clear them when sent as `[]`.
- The engine emits no events: `events_pending` answers an empty list and `events_ack` is idempotent, because mcp-hub asks every engine for events. The agent reaches the person with `notify_user`.
- Add a numbered migration; never edit an applied one.
- "Today" is computed in the time zone from `settings_get`; set it first.

## Client fixtures

`fixtures/*.json` are real responses recorded from this engine (regenerate with
`LIFE_WRITE_FIXTURES=$PWD/fixtures go test ./internal/engine -run TestWriteClientFixtures`, needs `TEST_DATABASE_URL`). Client apps
decode them in their own tests so a contract change shows up as a failing test, not a broken screen; the iOS app keeps a copy
under `Tests/Fixtures/life`. IDs the scenario chooses are fixed; timestamps are whatever the server produced.
