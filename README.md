# ceng413-sqs-group13

CENG413 term project: a tracker for requirements, sprints and tests (Go, standard library only).

## Run

```
go vet ./...
go test ./...
go run .            # listens on PORT (default 8080)
```

Health: `GET /healthz`, `GET /readyz`. API under `/api` (projects, epics, requirements, tests, sprints, sprint board).

## Status rules

- A test fails if any step failed, passes if all steps passed, otherwise is not run.
- A requirement is `failed` if any test failed, `verified` if all tests passed, otherwise `waiting_for_tests`.

## Status

Week 1 skeleton: in-memory store (data is lost on restart). Next: VibeHub Postgres (`DATABASE_URL`), UI screens, pipeline.

## AI use log

| Tool | Task | What was changed | One mistake it made |
|------|------|------------------|---------------------|
| Claude Code | Initial skeleton, status rules, API, tests | – | – |
