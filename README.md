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
| `AUTH_USERS` | Users as `name:role:token` separated by `;`. Roles: `manager`, `analyst`, `qa`. Tokens need 16+ characters. Unset: login is OFF and everyone acts as manager (local development only) |

Example (use your own long random tokens, never commit them):
`AUTH_USERS="pm:manager:<token1>;ba:analyst:<token2>;qa:qa:<token3>"`

## Roles

| Role | May do |
|------|--------|
| manager | everything: projects (create, rename, archive), sprints and board, plus all analyst and QA actions |
| analyst | epics (create, edit), requirements, test cases (create, edit steps, copy), read everything |
| qa | record test step results, attach and delete evidence files, read everything |

No token gives 401, a role that may not do the action gives 403. The web page sends the token as `Authorization: Bearer <token>`; it is kept in the browser tab (sessionStorage) only.

## Evidence attachments

QA (and the manager) can attach a file to a test step. Limits: png, jpg, gif, pdf or txt, up to 2 MiB per file, 20 files per test. The type is detected from the file bytes, not from the name or the type the browser claims; names are cleaned. Files are stored in Postgres (`evidence` table), so they survive restarts and the app stays stateless. Downloads are sent as attachments with `nosniff` and a locked-down policy. Editing a test's steps removes the files of the old steps. API: `POST /api/tests/{id}/steps/{n}/evidence` (multipart field `file`), `GET /api/tests/{id}/evidence`, `GET /api/evidence/{id}`, `DELETE /api/evidence/{id}`.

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

Done: Postgres storage, web UI, roles and permissions, deployed on VibeHub. Pipeline in GitHub Actions. Evidence attachments done. Next: AI features (optional), demo polish.

## AI use log

| Tool | Task | What was changed | One mistake it made |
|------|------|------------------|---------------------|
| Claude Code | Initial skeleton, status rules, API, tests | – | – |
| Claude Code | Postgres storage behind a Repository interface | – | – |
| Claude Code | Web UI | UI sent step numbers from 1 but the API counts from 0, so results landed on the wrong step; fixed after testing in the browser | Off-by-one in step numbering |
| Claude Code | Roles and permissions (auth.go) | Added token login, 401/403 and tests | – |
| Claude Code | Edit project, epic and test steps; CI workflow | Editing a test clears its results because old results no longer match new steps | – |
| Claude Code | Evidence attachments | File type is detected from the bytes, files live in Postgres, size and count limits | A test asserted on the wrong thing (a `/` in `image/png` looked like a path) |
| Claude Code | Docker image | Added `apk upgrade` after the image scan blocked a busybox CVE | Base image shipped a known HIGH CVE |
