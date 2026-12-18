# API Specification

Base path: `/api/v1`. JSON over HTTP. Accept/generate a request ID and return `X-Request-ID`.

## Implemented endpoints
- `GET /healthz`: process liveness.
- `GET /readyz`: database readiness.
- `GET /api/v1/meta`: product/API version.
- `GET /api/v1/capabilities`: implemented vs planned capability declaration.
- `POST /api/v1/projects`: create a project (requires PostgreSQL).
- `GET /api/v1/projects?limit=50&offset=0`: list projects with bounded pagination.
- `GET /api/v1/projects/{id}`: get a project by UUID.
- `POST /api/v1/logs/search`: typed anchor search (request/trace/business ID or service) with a maximum seven-day window and 100-hit limit; persists redacted evidence snapshots.
- `POST /api/v1/logs/search`: execute a bounded, typed anchor search and persist each returned redacted log as an evidence snapshot (requires PostgreSQL and configured Elasticsearch).

## Planned contracts (not yet implemented)

The project registry endpoints above are implemented. The following contracts remain planned until handlers, persistence, authorization and tests are present:
- Projects: `POST /projects`, `GET /projects`, `GET /projects/{id}`, `GET|PUT /projects/{id}/boundary`.
- Sources: `POST /projects/{id}/repositories`, `POST /repositories/{id}/sync`, `POST /projects/{id}/connections`, `POST /connections/{id}/test`.
- Code: `POST /projects/{id}/code-analysis`, snapshots, symbols, callers/callees and impact-analysis endpoints.
- Requirements: requirement-analysis, requirements, claims and review endpoints.
- Logs: cross-service correlation, timeline aggregation and saved search endpoints.
- Investigations: create, retrieve, lifecycle actions, steps, hypotheses and report.
- Governance: evidence, reanchor/invalidate, conflicts, negative knowledge and snapshots.
- Patrol: schedule CRUD, manual run and run status.

## Error envelope
```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "The request is invalid.",
    "request_id": "req_...",
    "details": []
  }
}
```
Never return credentials, raw stack traces or sensitive source data in error responses.

## Log search request

```json
{
  "project_id": "d9428888-122b-4c91-b2c5-7e4f2e7f4c11",
  "index": "app-logs-2026",
  "from": "2026-12-18T09:00:00Z",
  "to": "2026-12-18T09:15:00Z",
  "request_id": "req-example",
  "limit": 50
}
```

The caller supplies anchors, never Elasticsearch DSL. The server builds a bounded bool-filter query, validates the configured index allowlist, redacts sensitive source fields and persists each hit as an evidence record plus immutable payload. This endpoint is only registered when PostgreSQL and the Elasticsearch connector are both configured.
