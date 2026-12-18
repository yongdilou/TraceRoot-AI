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
