# ceng413-sqs-group13

CENG413 term project: a tracker for requirements, sprints and tests (Go, Postgres).

## Run

```
go vet ./...
go test ./...
go run .            # listens on PORT (default 8080)
```

Health: `GET /healthz`, `GET /readyz`. API under `/api` (projects, epics, requirements, tests, sprints, sprint board).

## Configuration (environment variables)

| Variable | Meaning |
|----------|---------|
| `PORT` | HTTP port, default `8080` |
| `DATABASE_URL` | Postgres connection string (VibeHub injects it). Unset: in-memory store, data lost on restart |
| `VK_LLM_API_KEY`, `VK_LLM_BASE_URL`, `VK_AVAILABLE_LLM_MODELS` | Injected by VibeHub when AI is enabled for the service (budget-capped key). Unset: the app runs normally with the AI buttons hidden |
| `AI_MODEL` | Optional preferred model; used only if it is in `VK_AVAILABLE_LLM_MODELS`, otherwise the first allowed model |
| `AUTH_USERS` | Users as `name:role:token` separated by `;`. Roles: `manager`, `analyst`, `qa`. Tokens need 16+ characters. Unset: login is OFF and everyone acts as manager (local development only) |

Example (use your own long random tokens, never commit them):
`AUTH_USERS="pm:manager:<token1>;ba:analyst:<token2>;qa:qa:<token3>"`

## Roles

| Role | May do |
|------|--------|
| manager | everything: projects (create, rename, archive), sprints and board, plus all analyst and QA actions |
| analyst | epics (create, edit), requirements (create, edit, delete with their tests), test cases (create, edit steps, copy), read everything |
| qa | record test step results, attach and delete evidence files, read everything |

No token gives 401, a role that may not do the action gives 403. The web page sends the token as `Authorization: Bearer <token>`; it is kept in the browser tab (sessionStorage) only.

## Evidence attachments

QA (and the manager) can attach a file to a test step. Limits: png, jpg, gif, pdf or txt, up to 2 MiB per file, 20 files per test. The type is detected from the file bytes, not from the name or the type the browser claims; names are cleaned. Files are stored in Postgres (`evidence` table), so they survive restarts and the app stays stateless. Downloads are sent as attachments with `nosniff` and a locked-down policy. Editing a test's steps removes the files of the old steps. API: `POST /api/tests/{id}/steps/{n}/evidence` (multipart field `file`), `GET /api/tests/{id}/evidence`, `GET /api/evidence/{id}`, `DELETE /api/evidence/{id}`.

## AI features (optional)

Three helpers, all through the VibeHub AI gateway; the key comes from the environment and is never in the code, the repo or the browser.

- **Suggest priorities** (Requirements tab): proposes a priority 1 to 3 per requirement, each with a short reason.
- **Draft test cases** (open a requirement's tests): proposes up to 3 test cases with ordered steps.
- **Sprint summary** (Sprints tab): a short status text for the manager.

The AI only proposes. Nothing is saved until the user presses **Accept**, and accepting uses the normal API with the user's own role (so a QA analyst cannot accept a priority change). **Reject** drops it. Safeguards: requirement texts are sent as data with an instruction to ignore instructions inside them, every reply is validated (ids must exist, priority 1 to 3, lengths clipped, at most 3 drafts of 8 steps), calls are limited to 20 per minute, replies are capped in size, and gateway errors show a friendly message without details. Roles: priorities and drafts for manager and analyst, summary for everyone signed in.

## Pipeline

`.github/workflows/ci.yml` runs on every push and pull request:

- `test`: gofmt check, `go vet`, unit tests with the race detector, and the Postgres integration test against a throwaway Postgres service.
- `security`: `govulncheck` (known vulnerable dependencies), `gosec` (static analysis) and `gitleaks` (secret scan).
- `image`: builds the Dockerfile and checks that the image has a non-root user.

VibeHub runs its own secret scan, SAST, SCA and image scan on every build; a HIGH finding blocks the build.

## Status rules

- A test fails if any step failed, passes if all steps passed, otherwise is not run.
- A requirement is `failed` if any test failed, `verified` if all tests passed, otherwise `waiting_for_tests`.

## Status

Done: Postgres storage, web UI, roles and permissions, deployed on VibeHub. Pipeline in GitHub Actions. Evidence attachments done. AI features (optional) done. Next: demo polish.

## AI use log

| Tool | Task | What was changed | One mistake it made |
|------|------|------------------|---------------------|
| Claude Code | Initial skeleton, status rules, API, tests | – | – |
| Claude Code | Postgres storage behind a Repository interface | – | – |
| Claude Code | Web UI | UI sent step numbers from 1 but the API counts from 0, so results landed on the wrong step; fixed after testing in the browser | Off-by-one in step numbering |
| Claude Code | Roles and permissions (auth.go) | Added token login, 401/403 and tests | – |
| Claude Code | Delete requirement (store, pg, route, button) | Added removal of a requirement with its tests, results, evidence and sprint links; tests for 403/404 and Postgres | Postgres has no cascade here, so the delete runs the child tables first in one transaction |
| Claude Code | Edit requirement button and fix for acceptance criteria (index.html) | Added an inline Edit form; found that the page sent the field as AcceptanceCriteria, so acceptance criteria were never saved; changed it to acceptance_criteria and added a role test | The UI used a key that did not match the JSON tag; a test that reads the saved value back caught it |
| Claude Code | Edit project, epic and test steps; CI workflow | Editing a test clears its results because old results no longer match new steps | – |
| Claude Code | Evidence attachments | File type is detected from the bytes, files live in Postgres, size and count limits | A test asserted on the wrong thing (a `/` in `image/png` looked like a path) |
| Claude Code | AI features (priority suggestions, draft tests, sprint summary) | Replies are validated and never applied without the user; unit tests use a fake assistant, UI tried against a fake gateway | Wrote a role test that expected 404 for an empty project, but the list API returns 200 with an empty list |
| Claude Code | Docker image | Added `apk upgrade` after the image scan blocked a busybox CVE | Base image shipped a known HIGH CVE |
