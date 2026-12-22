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
- `GET /api/v1/projects/{projectID}/members`: list project memberships (OWNER/ADMIN only).
- `PUT /api/v1/projects/{projectID}/members/{subject}`: grant/reactivate a membership or change its role (OWNER/ADMIN only; ADMIN cannot grant OWNER/ADMIN or change privileged memberships).
- `DELETE /api/v1/projects/{projectID}/members/{subject}`: revoke an active membership without deleting its history (OWNER/ADMIN only; ADMIN cannot revoke OWNER/ADMIN).
- `GET /api/v1/projects/{projectID}/audit-events?request_id={requestID}&limit=50&offset=0`: read a metadata-only project correlation view for one exact request ID across Claim, Investigation and project-membership event streams (OWNER/ADMIN only; `request_id` must be 1–128 ASCII characters from `[A-Za-z0-9._:-]`; limit defaults to 50 and is capped at 100; offset is capped at 100000; response is `Cache-Control: no-store`). The response contains event/resource IDs, source/event type, recorded actor metadata, occurrence time, and source-ledger hash fields where present; it never returns event payloads. Actor fields are copied as recorded: Claim events currently use `ANONYMOUS`, and Investigation actor metadata is not automatically a verified human identity; only the membership `actor_subject` is derived from the server-validated token subject. `correlation_semantics` is `REQUEST_ID_MATCH_ONLY`: matching labels do not prove a shared transaction, causal relationship, authenticity or actor identity. Each domain ledger remains independently authoritative and its hash chain must be verified in that ledger; this projection does not verify or rewrite chains.
- `GET /api/v1/projects/{projectID}/members/{subject}/events?limit=50`: read the append-only membership audit timeline (OWNER/ADMIN only; limit defaults to 50 and is capped at 100; response is `Cache-Control: no-store`). Each event includes actor subject, request ID, event type, previous/new role and previous/new status. The request ID is a correlation label for matching the HTTP `X-Request-ID` response header to logs; it is not an identity credential, signature or proof of source authenticity. Actor identity comes from the server-validated token subject.
- `POST /api/v1/projects/{projectId}/repositories`: register an HTTPS GitHub or GitLab repository; registration does not clone or fetch.
- `GET /api/v1/projects/{projectId}/repositories?limit=50&offset=0`: list registered repositories.
- `GET /api/v1/repositories/{id}`: get one registered repository.
- `GET /api/v1/repositories/{id}/files?commit_sha={fullSHA}&path={relativePath}`: read a UTF-8 file from the pre-populated mirror at an exact commit and persist a redacted `GIT_BLOB` evidence snapshot. This route is enabled only when PostgreSQL and `GIT_MIRROR_ROOT` are configured.
- `POST /api/v1/repositories/{id}/index`: build or refresh a bounded structural index for one exact commit; persists the source snapshot, source files, symbols and typed edges. Enabled only when PostgreSQL and `GIT_MIRROR_ROOT` are configured.
- `GET /api/v1/repositories/{id}/index?commit_sha={fullSHA}`: retrieve one commit's index summary and counts.
- `GET /api/v1/repositories/{id}/symbols?commit_sha={fullSHA}&q={text}&kind={kind}&limit=50&offset=0`: search indexed symbols by name/qualified name and optional kind.
- `GET /api/v1/repositories/{id}/edges?commit_sha={fullSHA}&relation_type={type}&resolution_status={status}&limit=50&offset=0`: browse typed import/call/route/route-handler/SQL/Protobuf/gRPC relations, including unresolved and ambiguous references.
- `POST /api/v1/logs/search`: typed anchor search (request/trace/business ID, service, deployed commit SHA, deployment ID or environment) with a maximum seven-day window and 100-hit limit; persists redacted evidence snapshots.
- `POST /api/v1/otel/v1/traces`: bounded OTLP/HTTP JSON trace receiver. Requires `X-TraceRoot-Project-ID`, accepts at most 5 MiB / 500 spans, and persists sanitized runtime trace evidence with conservative snapshot / Proto RPC linkage.
- `GET /api/v1/projects/{id}/runtime-spans?trace_id={traceId}&service_name={name}&limit=100`: query runtime span evidence by at least one exact Trace ID or service name; returns evidence ID plus snapshot and static RPC match statuses.
- `POST /api/v1/projects/{projectId}/investigations`: create a bounded human-submitted investigation intake record.
- `GET /api/v1/investigations/{id}`: retrieve an intake record.
- `GET /api/v1/investigations/{id}/events?after=0&limit=50`: retrieve the append-only event timeline in sequence order. `after` is an exclusive sequence cursor; `limit` defaults to 50 and is capped at 100. Each event includes its SHA-256 digest and previous-event digest.
- `POST /api/v1/investigations/{id}/run`: manually trigger a deterministic bounded evidence-collection pass using only the saved anchors and budget.
- `GET /api/v1/investigations/{id}/steps?limit=50&run_id={runId}`: retrieve append-only tool-step summaries; `run_id` is optional and scopes the results to one run.
- `POST /api/v1/investigations/{id}/hypotheses/{hypothesisID}/tests`: create a discriminating-test definition with a stable test key and expected observations.
- `PATCH /api/v1/investigations/{id}/hypotheses/{hypothesisID}/tests/{testID}/result`: record a test outcome once, with an explanatory note.
- `POST /api/v1/investigations/{id}/hypotheses/{hypothesisID}/tests/{testID}/evidence`: attach ACTIVE project-scoped evidence to a test.
- `GET /api/v1/investigations/{id}/hypotheses/{hypothesisID}/tests`: retrieve the bounded test and evidence manifest.

## Planned contracts (not yet implemented)

The following contracts remain planned until handlers, persistence, authorization and tests are present:
- Sources: `POST /repositories/{id}/sync`, `POST /projects/{id}/connections`, `POST /connections/{id}/test`.
- Code: cross-layer semantic graph joins, accurate callers/callees, impact analysis, go/types and TypeScript compiler-backed resolution.
- Requirements: end-to-end requirement reverse engineering, automatic cross-layer requirement extraction and authenticated review workflows.
- Logs: cross-service correlation, timeline aggregation and saved search endpoints.
- Investigations: scheduled runs, autonomous root-cause reasoning, automatic hypothesis generation, cross-investigation orchestration and final diagnosis/report synthesis.
- Governance: authenticated reviewer decisions, conflict resolution, negative-knowledge workflows and knowledge snapshots.
- Patrol: schedule CRUD, recurring manual/automatic patrol and run status.

## Repository registration

The initial registrar accepts only HTTPS URLs hosted on `github.com` or `gitlab.com`. Credentials, ports, query strings, fragments, local paths and arbitrary hosts are rejected. GitHub repository URLs use the `owner/repository` form; GitLab subgroup paths are supported. The remote URL is metadata only: the API never clones, fetches or executes code.

Operators pre-populate the configured mirror root outside the API. Each mirror directory is named with its registered repository UUID and may be either a normal clone or bare mirror. The analysis reader accepts only a full commit SHA, a safe relative path and a bounded text blob. Source files are treated as untrusted data; common credential assignments, bearer tokens, GitHub tokens and PEM private-key blocks are redacted before the evidence payload is stored and returned. Evidence preserves the original content SHA-256 as its source anchor, while the payload hash covers the redacted snapshot.

## Commit-scoped structural source index

Request:

```json
{
  "commit_sha": "40-or-64-character-full-commit-sha",
  "max_files": 100
}
```

`max_files` defaults to 100 and may not exceed 300. The reader lists at most 1,000 Git tree entries (tree output capped at 8 MiB), reads only supported source extensions (.go, .vue, .ts, .tsx, .js, .jsx, .proto), and caps aggregate source content at 32 MiB per run. Per-file blob size is also bounded by `GIT_MAX_BLOB_BYTES` (2 MiB by default). A truncated or partially parsed run is stored with status `PARTIAL`; warnings describe skipped files and parser limitations.

The parser uses Go's standard AST parser for packages, functions/methods, types, struct fields, import paths, calls, literal HTTP route declarations and route-handler references. Protobuf files are parsed without protoc to index package/import declarations, messages, enums, services, RPC methods, stream flags and request/response references. Generated Go gRPC client/server interface methods are connected only when service, method, request and response message types match uniquely. With a root `go.mod`, the indexer uses `go/types` to check packages in dependency order when their required in-repository source packages are present in the bounded snapshot. It resolves package-qualified function calls and method selections to exact local declarations, including literal Gin-style `router.GET/POST/...` handler arguments recorded as `ROUTE_HANDLES` edges. A package with syntax/type errors, unavailable local dependencies, or ambiguous package layout is not used to assert call targets; affected edges remain unresolved and the index is marked `PARTIAL`. `type_checked_packages` reports how many Go packages completed type checking. This first implementation does not fetch modules or execute source. Vue single-file components expose the first `<script>` block; TypeScript/JavaScript declarations, imports and literal route patterns use a conservative structural scanner, not a TypeScript compiler or type checker.

Each index is pinned to `repository_id + commit_sha + tree_sha + parser_version`. The tables `code_source_files`, `code_symbols` and `code_edges` store blob/content hashes, names, source line hints and typed relationships. They do not store full source text. Re-running an index for the same repository commit transactionally replaces derived rows while preserving the stable `source_snapshots` record.

Example response:

```json
{
  "snapshot_id": "uuid",
  "repository_id": "uuid",
  "commit_sha": "full-sha",
  "tree_sha": "tree-sha",
  "parser_version": "go-ast-go-types-v2+vue-sfc-structure-v1",
  "type_checked_packages": 8,
  "status": "INDEXED",
  "files_found": 42,
  "files_indexed": 42,
  "symbols": 318,
  "edges": 204,
  "truncated": false,
  "warnings": []
}
```
## HTTP request correlation

The API returns an `X-Request-ID` response header. A caller may provide the same header to correlate a request across its own systems, but the API accepts it only when it is 1–128 ASCII characters from `[A-Za-z0-9._:-]`. Missing or invalid values are replaced by a server-generated 128-bit hexadecimal identifier. Request IDs are correlation labels only: they are not authenticated identities, trusted-source assertions, idempotency keys, or digital signatures. Audit actor identity comes from the server-validated OAuth2 subject.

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

The caller supplies anchors, never Elasticsearch DSL. Operators may configure timestamp/request/trace/business/service field paths (for example `request.id.keyword`) to match the source index mappings. The server builds a bounded bool-filter query, validates the configured index allowlist, redacts sensitive source fields and persists each hit as an evidence record plus immutable payload. This endpoint is only registered when PostgreSQL and the Elasticsearch connector are both configured.

## Investigation intake request

```json
{
  "title": "Invoice amount mismatch",
  "problem_statement": "The amount submitted by the UI differs from the amount persisted by the backend.",
  "input_anchors": {
    "request_id": "req-example",
    "business_id": "invoice-example",
    "service": "invoice-service",
    "environment": "production",
    "occurred_at": "2026-12-18T09:30:00Z",
    "expected": "3579.84",
    "actual": "3573.98"
  },
  "budget": {
    "max_queries": 20,
    "max_tokens": 30000,
    "max_duration_seconds": 600
  }
}
```

The server defaults omitted budget values and enforces upper bounds. The response status is `CREATED`; it does not imply that an autonomous investigator has started.

## Bounded call-chain query

`GET /api/v1/repositories/{id}/call-chain?commit_sha={fullSHA}&symbol_key={exactKey}&max_depth=6&max_nodes=100`

Starts from one exact symbol key and follows only `RESOLVED` local Go `CALLS` edges. For every reached function, resolved `EXECUTES_SQL` relations are included as terminal SQL-operation nodes. The response contains root, nodes, edges, depth/node limits and a `truncated` flag. `max_depth` is limited to 1–12 and `max_nodes` to 2–200. Missing snapshot or symbol keys return 404; invalid bounds or missing anchors return 400.

SQL operation nodes contain summary metadata (SQL verb, access kind, table names and SHA-256) rather than raw SQL or parameter values. The call-chain result is a static, commit-pinned structural view; it does not establish runtime path execution, branch feasibility, dynamic dispatch or transaction semantics.


## Protobuf and gRPC graph semantics

The initial .proto parser emits service, RPC, message and enum symbols, plus service-to-RPC and RPC-to-request/response edges. Request/response targets resolve only to a unique indexed message. Generated Go client/server interface declarations in _grpc.pb.go files are linked only where service name, RPC name and both message types match. This is a signature-level link; it does not prove concrete server registration, interceptor policy, a client call site or runtime execution. The parser does not execute protoc or repository code.

## Runtime log version filters

The log search request accepts optional commit_sha, deployment_id and environment values. commit_sha must be a full 40- or 64-character hexadecimal value. Configure corresponding Elasticsearch field paths with ES_COMMIT_SHA_FIELD, ES_DEPLOYMENT_ID_FIELD and ES_ENVIRONMENT_FIELD; defaults are git_commit_sha.keyword, deployment_id.keyword and environment.keyword. These are exact-term filters over log metadata and do not independently attest deployment identity or the running binary.


## OpenTelemetry trace ingestion

The OTLP/HTTP JSON receiver is registered only when PostgreSQL is configured. Configure an SDK exporter using HTTP/JSON, for example:

```sh
OTEL_EXPORTER_OTLP_PROTOCOL=http/json
OTEL_EXPORTER_OTLP_ENDPOINT=http://api:8080/api/v1/otel
OTEL_EXPORTER_OTLP_HEADERS=X-TraceRoot-Project-ID=<project-uuid>
OTEL_RESOURCE_ATTRIBUTES=service.name=orders,service.version=<full-commit-sha>,deployment.environment.name=staging,deployment.id=deploy-42
```

The SDK appends `/v1/traces` to the endpoint. This receiver currently accepts `application/json` only; OTLP protobuf payloads and OTLP/gRPC are not implemented. The project UUID header is mandatory. Requests are capped at 5 MiB and 500 spans per batch.

Only normalized span identity, operation name, kind/status, timestamps, selected service/version/deployment/environment metadata, and an allowlist of RPC/HTTP/database/messaging attributes are stored. Arbitrary span attributes, event attributes, resource attributes outside the selected metadata, and the original raw OTLP request are not persisted. Export batches are saved as one `OTEL_TRACE` evidence record plus an indexed span set in one PostgreSQL transaction. Evidence is labelled as untrusted external runtime telemetry.

Code linkage is intentionally conservative:
- A reported full commit SHA may be taken from `vcs.ref.head.revision`, `git.commit.id`, or `service.version` only when it is a full 40- or 64-character hex SHA. Conflicting SHA values disable automatic linking.
- Resource `service.name` must exactly equal the registered repository name in the same project, and that exact commit must have an indexed source snapshot.
- gRPC spans link to a `PROTO_RPC` symbol only when `rpc.service` and `rpc.method` exactly match one symbol in that snapshot.
- HTTP linkage is attempted only for OTLP `SERVER` spans that carry both `http.request.method` and `http.route`. The method must be one of GET/POST/PUT/PATCH/DELETE; the route template is canonicalized so Gin `:param` / `*wildcard` and OpenTelemetry `{param}` forms can be compared. It links to the source symbol that declares exactly one matching `DECLARES_ROUTE` edge with a statically resolved Gin group prefix. It does not use the span name, concrete URL, query string, or an inferred route. This is a route-registration symbol, not an assertion that middleware or the final handler was executed.
- HTTP client spans, unresolved/dynamic group prefixes, invalid route templates, and duplicate route candidates stay `UNRESOLVED` or `AMBIGUOUS`.

The Trace Explorer groups returned spans by Trace ID, reconstructs parent/child rows from `parent_span_id`, and draws a relative timing waterfall. A parent absent from the returned set is marked as missing from the result, not necessarily missing from the trace; the 200-span bound can truncate a large trace.

Unmatched data is retained with `UNRESOLVED` status; multiple candidates are `AMBIGUOUS`. A matched snapshot, Proto RPC or Gin route declaration is a correlation based on telemetry declarations and the commit-pinned index, not independent proof of deployed binary identity, actual handler execution or business meaning. The query endpoint requires a Trace ID or service name and returns at most 200 spans.

The receiver has no built-in authentication or per-project authorization in this foundation. Keep it on a private network or behind an authenticated collector gateway; do not expose this endpoint directly to the public internet.


## Claim revision lineage (V1.5)

Create a successor revision without overwriting the prior Claim:

`POST /api/v1/claims/{id}/revisions`

Request body (all content fields are optional; at least one must change):

```json
{
  "claim_type": "BUSINESS_RULE",
  "statement": "The invoice total equals the sum of the active invoice lines.",
  "scope": {"service": "invoice"},
  "conditions": ["production"],
  "change_reason": "Corrected after checking the persisted calculation path."
}
```

The prior Claim is marked `SUPERSEDED` in the same transaction that creates the successor. The prior Approval and Validation states remain unchanged. The new revision starts as `UNKNOWN / DRAFT / NOT_TESTED`, points to its immediate predecessor through `supersedes_claim_id`, and emits immutable events on both Claim timelines. A Claim with an existing successor cannot be revised again; create the next revision from the latest Claim.

A revision is a correction record, not an approval. Reviewer identity and approval decisions remain unavailable until authentication and authorization are implemented.


## Bounded investigation evidence collection (V1.6)

A manual evidence-collection pass can be triggered for an existing investigation:

- `POST /api/v1/investigations/{id}/run`: starts one deterministic collection pass. The request body is not used; the runner reads only anchors and budgets saved on the investigation.
- `GET /api/v1/investigations/{id}/steps?limit=50&run_id={runId}`: returns append-only step summaries. The optional `run_id` limits results to one run.

Optional `input_anchors` fields for the fixed collection plan:

- `trace_id`: exact, non-zero 32-character hex Trace ID for runtime span retrieval.
- `log_index`, `log_from`, `log_to`: must be supplied together; one concrete lowercase index and an explicit RFC3339 time window no wider than seven days. At least one supported correlation anchor must also be present.
- `repository_id`, `commit_sha`, `symbol_key`: must be supplied together; the repository must belong to the investigation's project, the commit must be a full SHA, and the symbol key must be exact.
- `request_id`, `business_id`, `service`, `deployment_id`, `environment`: typed correlation fields. Arbitrary Elasticsearch DSL, URLs, SQL, shell commands and Git commands are not accepted.

The fixed plan may retrieve at most 100 runtime spans, 50 log hits, one static call chain (depth 6 / 50 nodes), and three read-only source files chosen only from paths returned by that call chain. Every tool call produces an append-only `investigation_steps` row and an event entry in the investigation hash chain. Each step and its event-ledger entry are committed atomically.

The run has a unique `run_id`; use it to distinguish concurrent or historical runs. Connector work is bounded by the effective duration cap (at most 25 seconds), and external connector calls consume the stored `max_queries` budget. This deterministic V1.6 path invokes no language model, so token usage is zero. Missing anchors and unconfigured sources are recorded as `SKIPPED` or `BLOCKED`, while source failures and timeouts are recorded explicitly.

A completed collection is reported as `INCONCLUSIVE` with `causal_conclusion=NOT_EVALUATED`. It does not infer root cause, manufacture hypotheses, attach SUPPORTS/CONTRADICTS judgments, promote Claims, or resolve conflicts. Hypothesis assessment, Claim changes and reviewer decisions remain separate governed actions. Autonomous causal reasoning and scheduled patrol are not implemented.

Authentication and per-project API authorization are not yet complete. Keep the API on a private/local network or behind an authenticated gateway; do not publicly expose it.


## Hypothesis test lifecycle (V1.7)

A hypothesis can contain named discriminating-test records. The API records a test definition, one outcome and the evidence observed during that test. It does not automatically infer what the outcome means for the hypothesis.

- `POST /api/v1/investigations/{id}/hypotheses/{hypothesisID}/tests`: create a definition with `test_key`, `test_kind`, `proposition`, optional `expected_if_true`, `expected_if_false` and optional JSON-object `method`. New tests start as `NOT_RUN`.
- `PATCH /api/v1/investigations/{id}/hypotheses/{hypothesisID}/tests/{testID}/result`: record `PASS`, `FAIL`, `INCONCLUSIVE`, `BLOCKED` or `STALE`, with a required 10-2000 character `result_note`. Only one result can be recorded; a rerun/correction requires a new `test_key`.
- `POST /api/v1/investigations/{id}/hypotheses/{hypothesisID}/tests/{testID}/evidence`: attach an ACTIVE evidence record using `evidence_id`, `relation_type` (`SUPPORTS`, `CONTRADICTS`, `CONTEXTUALIZES`, `OBSERVED_DURING`) and a rationale.
- `GET /api/v1/investigations/{id}/hypotheses/{hypothesisID}/tests`: read test outcomes and evidence links.

Test kinds: `LOG_QUERY`, `TRACE_CORRELATION`, `SOURCE_INSPECTION`, `STATIC_ANALYSIS`, `DEPLOYMENT_CHECK`, `REPRODUCTION`, `HUMAN_REVIEW`, `OTHER`. The kind is descriptive metadata and does not execute the method object. Every result actor is stored as `ANONYMOUS` until authentication exists.

Test definitions cannot be rewritten, result records are single-write, and test-evidence links are append-only. Each write and its corresponding Investigation hash-chain event are committed in one transaction. Only ACTIVE same-project evidence can be attached.

PASS/FAIL is the outcome of the declared test proposition only. It does not automatically change hypothesis status, create or promote a Claim, approve a business rule, or establish deployed behavior. Hypothesis assessment and Claim governance remain separate, explicit actions.


## Investigation evidence dossier (V1.8)

GET /api/v1/investigations/{id}/dossier

Returns a read-only, versioned consolidation of the investigation record, up to 100 hypotheses, up to 100 tests per hypothesis, linked evidence provenance, up to 100 collection steps grouped by run ID, and up to 1,000 audit events. The response declares truncation where a configured read cap is reached. Collection evidence IDs found only in step summaries are references; they are not represented as full evidence records unless a hypothesis or test link provides the metadata.

The event ledger reports one of VERIFIED, BROKEN, NOT_VERIFIED_TRUNCATED, EMPTY, or UNAVAILABLE. VERIFIED checks sequence continuity, previous-event hashes and SHA-256 event digests across the complete returned stream. This is tamper-evident consistency metadata, not a digital signature, proof of actor identity, or proof that a source observation is true.

The dossier does not write data, execute tools, infer root cause, resolve project-level conflicts, approve Claims, or promote hypothesis/test states. Hypothesis states and PASS/FAIL test outcomes remain recorded assessments. The route is enabled only when the existing hypothesis lifecycle and hypothesis-test repositories are available; run steps and the event ledger are included when their respective stores are configured. The response is marked Cache-Control: no-store.


## Negative knowledge governance (V1.9)

- POST /api/v1/projects/{projectID}/negative-knowledge
- GET /api/v1/projects/{projectID}/negative-knowledge?limit=50&offset=0
- POST /api/v1/projects/{projectID}/negative-knowledge/{id}/invalidate
- GET /api/v1/projects/{projectID}/negative-knowledge/{id}/events?after=0&limit=50

Create accepts one category (EXPECTED_BEHAVIOR, FALSE_POSITIVE, NOT_A_DEFECT, NOT_REPRODUCIBLE, ACCEPTED_RISK, INCONCLUSIVE, DUPLICATE), a bounded statement, JSON-object scope and conditions, 1–20 same-project ACTIVE evidence IDs with a required 10–2000 character explanation of how they support the exclusion, optional future RFC3339 expiry and invalidation conditions. Each record, evidence link and event is append-only. Invalidation appends an INVALIDATED event with a required reason; it does not overwrite the original record. Existing pre-V1.9 rows without events are returned as LEGACY_UNAUDITED, not retroactively trusted.

List derives ACTIVE / EXPIRED / INVALIDATED / LEGACY_UNAUDITED from the current time and latest recorded event. Dependency status is CURRENT or STALE_DEPENDENCIES based on linked evidence lifecycle and expiry at read time. Evidence links are accepted only while ACTIVE but later lifecycle changes remain visible.

## Evidence conflict graph and freshness (V1.9)

- GET /api/v1/projects/{projectID}/evidence-conflicts?limit=250

The read-only graph includes explicit project Claim conflicts and recorded CONTRADICTS relations from Claim, Hypothesis and Hypothesis Test evidence links. Evidence nodes include current lifecycle, expiry-derived freshness, content hash, source version and taint labels. The endpoint does not infer semantic contradictions or root causes. Results are bounded to 500 edges per response and set truncated=true when additional rows exist.


## Knowledge reconciliation preview (V2.0)

- `GET /api/v1/projects/{projectID}/reconciliation?limit=100`

Returns a bounded, read-only revalidation preview across explicit Claim, Hypothesis, Hypothesis Test and Negative Knowledge evidence links. The maximum limit is 200; the response includes `returned_count`, `truncated`, and interpretation semantics.

For evidence lifecycle, the API flags non-ACTIVE evidence and evidence whose `expires_at` has passed. For `GIT_BLOB` evidence, it locates the exact original source snapshot and compares the same repository/path with the latest later indexed snapshot. It distinguishes changed content, a missing path in a complete newer snapshot, a partial snapshot that cannot be compared, a missing original snapshot, and the absence of a newer indexed snapshot. The last two conditions are UNKNOWN, not evidence of unchanged source.

V2.1 adds an append-only deployment declaration registry, but it has no authenticated authoritative baseline yet. The V2.0 reconciliation preview deliberately does not treat these declarations as trusted deployment evidence. Snapshot ordering uses indexing-record creation time only; the schema does not establish Git parent ancestry or branch membership, so a candidate from another branch must be checked manually. A later indexed commit is not assumed to be deployed. Non-Git evidence is assessed only for lifecycle and expiry; telemetry metadata is not independently treated as proof of the running binary. Only explicit persisted evidence links are traversed. No Claim, Hypothesis, test result, evidence lifecycle, or Negative Knowledge record is changed; new source captures and test assessments must be recorded through their separate governed workflows. The endpoint returns `Cache-Control: no-store`.


## Deployment baseline declarations and Git ancestry (V2.1)

- `POST /api/v1/projects/{projectID}/deployment-baselines`
- `GET /api/v1/projects/{projectID}/deployment-baselines?repository_id={repositoryID}&environment=production&limit=50&offset=0`
- `GET /api/v1/projects/{projectID}/deployment-baselines/compare?repository_id={repositoryID}&environment=production&commit_sha={fullSHA}`

A deployment declaration requires a registered same-project repository, a normalized environment name, deployment ID, full 40- or 64-character commit SHA, source kind and a 10–2000 character origin/verification note. Records are immutable; corrections and new releases append new records. The latest record for a repository/environment is the latest declaration timestamp, not an authenticated or guaranteed-current production baseline.

Source kinds:
- `MANUAL_DECLARATION`: a caller-supplied declaration. Trust status is permanently represented as `ANONYMOUS_DECLARATION` while authentication is absent.
- `OTEL_REPORTED`: requires an ACTIVE, unexpired same-project `OTEL_TRACE` evidence record that contains the exact registered repository service name, environment, deployment ID and commit SHA tuple. Trust status remains `UNVERIFIED_TELEMETRY`; OTel resource/span fields are externally supplied and can be wrong or spoofed.

Every declaration actor is `ANONYMOUS`. The `record_hash` is a SHA-256 integrity digest over canonical declaration fields, not a digital signature or proof of who submitted it. Database triggers reject mismatching OTel tuples and all UPDATE/DELETE operations.

The compare endpoint checks both directions of commit ancestry using `git merge-base --is-ancestor` against the configured local read-only Git mirror. It never fetches, checks out, executes repository code, or writes Git refs. Results include `EXACT_MATCH`, `CANDIDATE_DESCENDS_FROM_BASELINE`, `CANDIDATE_ANCESTOR_OF_BASELINE`, `DIVERGED_OR_UNRELATED`, `UNKNOWN`, or `ANCESTRY_UNAVAILABLE`. Missing commit objects and shallow-history ambiguity are `UNKNOWN`, not proof of unrelated history. Ancestry proves graph relationship only; it does not prove branch membership, release approval, deployment identity or that the declared baseline is actually running.


## Commit-diff evidence impact preview (V2.2)

- `GET /api/v1/projects/{projectID}/deployment-baselines/impact?repository_id={repositoryID}&environment=production&candidate_commit_sha={fullSHA}`

The endpoint selects the latest append-only declaration for the requested repository/environment and checks whether the candidate is the same commit or a verified descendant in the configured local read-only Git mirror. Only a same-commit or descendant candidate is diffed. Diverged, unrelated, missing-object, shallow-history or unavailable ancestry returns a non-analysis status instead of a speculative path list.

The path-only Git diff is bounded to 200 paths and 2 MiB of name-status output. Rename detection is disabled so a rename is represented as a deletion and an addition. For each changed path, the API returns baseline/candidate index status, parse status, content hashes and up to 100 symbol keys from each exact commit-scoped index when available.

Knowledge dependencies are direct only. An evidence record is associated with a changed path only when it is a GIT_BLOB for the same registered repository/path and either names the baseline commit or its captured content hash matches that path's baseline indexed content hash. Explicit links from Claims, Hypotheses, Hypothesis Tests and Negative Knowledge are then listed. Each is marked POTENTIALLY_AFFECTED; it is not proof that the statement became false. Results contain lifecycle and taint context and are marked Cache-Control: no-store.

No stored Claim, Hypothesis, test result, Negative Knowledge, evidence lifecycle or deployment declaration is changed. No automated revalidation or promotion occurs.

## Reverse call-graph impact propagation (V2.3)

The same impact response now includes call_graphs, one entry for the exact baseline snapshot and one for the exact candidate snapshot. For each side, changed-file symbols are graph seeds. The traversal walks in reverse caller direction over only resolved CALLS and EXECUTES_SQL edges: an indexed caller whose edge targets a changed or already-reached symbol is returned as a potentially affected code dependency.

Per snapshot the hard bounds are depth 4, 300 nodes and 600 edges. The response includes seed/node/edge counts, graph snapshot status, a snapshot-wide unresolved CALLS/SQL edge count, changed-file index gaps, depth_limited and truncated. Both baseline and candidate traversals execute in one PostgreSQL REPEATABLE READ, READ ONLY transaction so a concurrent re-index cannot mix graph rows during the traversal. A result may be ANALYZED_WITH_GAPS or ANALYZED_TRUNCATED; absence of a returned edge must not be interpreted as proof that no dependency exists.

The traversal does not follow IMPORTS, route registration, gRPC declaration, dynamic dispatch, reflection or runtime trace relationships. It does not assert runtime execution, branch feasibility, causal influence or business meaning. Baseline and candidate graphs are not merged into one synthetic graph; changes in graph shape must be inspected side by side.

Crucially, transitive reachability remains a code-structure observation. It does not manufacture indirect evidence links or mark a Claim, Hypothesis, test or Negative Knowledge record as affected. Only the separately computed direct evidence-link section lists knowledge objects. No knowledge state, assessment, evidence lifecycle or deployment declaration is mutated. The route remains read-only and Cache-Control: no-store.

### Trust and authentication boundary

V2.3 does not accept user-supplied signature strings or unsigned attestations as trusted deployment proof. Existing manual declarations remain `ANONYMOUS_DECLARATION`; OTel observations remain `UNVERIFIED_TELEMETRY`. Authenticated deployment proof is still unimplemented until an issuer identity, signature verification, trust-root/identity policy, certificate or key rotation, replay protection, and auditable revocation/expiry model are established.

## API capability governance

The implemented endpoints are the routes registered by the current API process, as
reported by `GET /api/v1/capabilities`. All other endpoints in the V5 target design are
planned contracts until a handler, persistence implementation, authorization rule,
migration and tests exist.

A successful evidence collection run means evidence was collected, not that the cause
was established. Hypothesis test results are recorded observations; they do not
automatically transition hypotheses or Claims. Reconciliation and impact APIs are
read-only previews and must not mutate knowledge state.


## Golden-case check assessments (Phase 1.2)

### Record a check assessment

`POST /api/v1/investigations/{id}/golden-case-check-assessments`

Request:

```json
{
  "case_id": "invoice-amount-recalculation",
  "check_id": "currency_minor_units",
  "status": "PASS",
  "rationale": "Currency scale and minor-unit conversion were independently checked.",
  "evidence": [
    {
      "evidence_id": "00000000-0000-4000-8000-000000000001",
      "relation_type": "SUPPORTS",
      "rationale": "This pinned source snapshot supports the recorded check result."
    }
  ]
}
```

Supported statuses: `PASS`, `FAIL`, `UNKNOWN`, `BLOCKED`. Evidence relation types:
`SUPPORTS`, `CONTRADICTS`, `QUALIFIES`, `CONTEXTUALIZES`, `DERIVED_FROM`.
A PASS requires at least one SUPPORTS evidence link; PASS and FAIL require evidence.
Each evidence link must refer to an ACTIVE record in the same project and include a rationale.
The actor subject is taken from the validated OIDC token introspection result, not request JSON.

A correction must include `supersedes_assessment_id` equal to the latest assessment ID for
that investigation/case/check stream. The database serializes revisions on the parent
investigation row and rejects branching, out-of-order revisions, UPDATE or DELETE. A new
Investigation event of type `GOLDEN_CASE_CHECK_ASSESSED` is appended in the same transaction.

### Read latest check assessments

`GET /api/v1/investigations/{id}/golden-case-check-assessments?case_id={manifest_id}`

Returns the latest revision for each recorded check in the selected manifest. Full revisions
remain available in the append-only Investigation event timeline. The golden-case evaluation
preview consumes these latest records, while unrecorded checks remain `UNKNOWN`.

## Golden-case evaluation snapshots (Phase 1.4)

Create an immutable, server-derived snapshot:

`POST /api/v1/investigations/{id}/golden-case-evaluation-snapshots`

Request:

```json
{
  "case_id": "invoice-amount-recalculation"
}
```

The server re-derives the preview from the investigation, dossier evidence, related Claims,
conflicts and latest case-check assessments. The client cannot supply the report, evidence
fingerprints, assessment revision IDs, manifest digest, evaluator version or actor identity.

The persisted snapshot records:
- the full input document (investigation, exact manifest, derived report and warnings);
- manifest schema version and SHA-256 digest;
- evaluator version and complete evaluation response;
- input SHA-256 and snapshot-envelope SHA-256;
- the exact latest assessment IDs/revision numbers/statuses used;
- evidence IDs, types, content hashes, source versions, lifecycle states and taint labels;
- authenticated principal subject, request ID and creation timestamp.

The snapshot row and `GOLDEN_CASE_EVALUATION_SNAPSHOTTED` Investigation event are written in
one PostgreSQL transaction. Snapshot UPDATE and DELETE are rejected by a database trigger.
Input and evaluation JSON are stored as TEXT (with JSON object checks) so whitespace/key-order
normalization cannot alter the exact bytes covered by the hashes. Assessment/evidence reference
arrays remain structured JSONB.

Read snapshot summaries:

`GET /api/v1/investigations/{id}/golden-case-evaluation-snapshots?case_id={manifest_id}&limit=20`

Read a complete snapshot:

`GET /api/v1/investigations/{id}/golden-case-evaluation-snapshots/{snapshot_id}`

The detail response includes `integrity_status` (`VERIFIED` or `BROKEN`). VERIFIED means
the stored input bytes, embedded manifest digest and snapshot hash envelope are internally
consistent. It is not a digital signature, authenticated source attestation, or proof that
the captured source data was true.

Snapshot inputs are collected through existing read services rather than one cross-service
repeatable-read transaction. The stored input is an exact record of what the request observed,
but it does not claim a globally atomic database point-in-time. The evaluation preview remains
conservative: missing provenance/coverage stays UNKNOWN and READY_FOR_HUMAN_REVIEW is not a
root-cause verdict.

### Snapshot comparison UI

The Investigation workspace includes a snapshot history comparison action. It loads two
snapshot detail records using the existing project-scoped detail endpoint and compares
evaluation status, input hash, manifest/evaluator versions, assessment revision references
and evidence fingerprints. The UI is read-only and does not re-run historical evaluations
or infer causality from differences.

### Controlled historical snapshot re-evaluation (Phase 1.4)

Re-evaluate the exact input captured by one immutable source snapshot:

`POST /api/v1/investigations/{id}/golden-case-evaluation-snapshots/{snapshot_id}/reevaluations`

Request:

```json
{
  "reason": "Recheck the captured report after reviewing the evaluator guardrails."
}
```

The request accepts only a bounded reason. The client cannot supply or replace the source
report, manifest, evaluator version, evaluation result, project ID or actor identity.

The server:
1. loads the source snapshot under the same investigation/project scope;
2. verifies its exact input bytes, embedded manifest digest and snapshot hash envelope;
3. checks the captured input schema, case ID and manifest version/digest;
4. loads the exact manifest and report embedded in that snapshot (not the current investigation
   state and not the latest embedded case manifest);
5. runs the evaluator version pinned by the source snapshot.

Historical evaluator availability is explicit. A snapshot may remain `VERIFIED` even when its
pinned evaluator version is no longer installed; the re-evaluation request then returns HTTP 409
with `GOLDEN_CASE_EVALUATOR_VERSION_OR_CONTRACT_UNAVAILABLE`. The server never silently substitutes a
newer evaluator. A malformed or mismatched historical input returns HTTP 422.

Each re-evaluation is a separate immutable record containing the source snapshot ID/hash,
manifest digest, evaluator version, output/status/result hash, reason, authenticated principal,
request ID and timestamp. The record and `GOLDEN_CASE_SNAPSHOT_REEVALUATED` Investigation event
are inserted in one PostgreSQL transaction. UPDATE and DELETE are rejected.

Read the re-evaluation history:

`GET /api/v1/investigations/{id}/golden-case-evaluation-snapshots/{snapshot_id}/reevaluations?limit=20`

Re-evaluation operates on the historical captured report. It is not a refresh of the present-day
investigation, it does not collect new evidence, and it does not compare current database state
with the historical source. Result hashes provide internal tamper-evident consistency, not a
digital signature or external source authenticity proof.

### Controlled historical snapshot re-evaluation (Phase 1.4)

Re-evaluate the exact input captured by one immutable source snapshot:

`POST /api/v1/investigations/{id}/golden-case-evaluation-snapshots/{snapshot_id}/reevaluations`

Request:

```json
{
  "reason": "Recheck the captured report after reviewing the evaluator guardrails."
}
```

The request accepts only a bounded reason. The client cannot supply or replace the source report,
manifest, evaluator version, evaluation result, project ID or actor identity.

The server loads the source snapshot under the same investigation/project scope, verifies its
input bytes and embedded manifest/snapshot hashes, validates the captured input schema and
manifest identity, extracts the exact historical Manifest and Report from the snapshot, and runs
the evaluator version pinned to that snapshot. It does not read current investigation state or
substitute the latest embedded manifest.

A snapshot may remain `VERIFIED` even when its pinned evaluator version is no longer installed.
In that case the re-evaluation endpoint returns HTTP 409 with
`GOLDEN_CASE_EVALUATOR_VERSION_OR_CONTRACT_UNAVAILABLE`; it never silently substitutes a newer evaluator.
A malformed or mismatched historical input returns HTTP 422.

Each re-evaluation is a separate immutable record containing the source snapshot ID/hash,
manifest digest, evaluator version, output/status/result hash, reason, authenticated principal,
request ID and timestamp. The row and `GOLDEN_CASE_SNAPSHOT_REEVALUATED` Investigation event are
inserted in one PostgreSQL transaction. UPDATE and DELETE are rejected.

Read history:

`GET /api/v1/investigations/{id}/golden-case-evaluation-snapshots/{snapshot_id}/reevaluations?limit=20`

Re-evaluation is a replay of the captured historical input, not a refresh of present-day evidence,
a comparison against live system state, or root-cause confirmation. Result hashes provide internal
tamper-evident consistency, not a digital signature or external source-authenticity proof.

### Snapshot observation window metadata

Snapshot input schema `traceroot.golden-case-evaluation-input.v3` records
`capture_started_at`, `capture_completed_at`, the verification-pass start/end timestamps,
`consistency_status=READ_SET_MATCHED_TWO_PASSES`, and both
`read_set_sha256` / `verification_read_set_sha256` fingerprints. The writer runs two
complete, read-only derivations across the Investigation, Manifest, Report, latest case-check
assessments, related Claims, conflicts and warnings. If the two canonical fingerprints differ,
snapshot creation returns HTTP 409 (`GOLDEN_CASE_SNAPSHOT_SOURCE_CHANGED_DURING_CAPTURE`)
and persists nothing. The detail workspace displays the observation and verification windows
and both fingerprints.

The model is
`DOUBLE_COLLECT_EQUAL_READ_SET_NOT_GLOBAL_REPEATABLE_READ`. Matching fingerprints detect
changes visible between the two passes, but the operation is not a database-wide MVCC
transaction and cannot exclude a change that is reverted between observations. It must not
be described as a globally atomic point-in-time. Existing v2 snapshots retain the older
`SEQUENTIAL_READS_NOT_GLOBAL_REPEATABLE_READ` contract and remain eligible for historical
re-evaluation.


### Evaluator contract identity and registry

The API capability response includes `golden_case_evaluator_identity` when the snapshot
service has a valid active identity. The object contains the deterministic semantic-contract
descriptor and best-effort runtime build metadata.

The contract fingerprint binds evaluator version, the manually maintained implementation
revision, manifest/evaluation schema versions and the embedded manifest catalog SHA-256.
The immutable registry is populated during API startup. A snapshot and its historical
re-evaluation record persist the contract digest and build metadata; the digest is covered
by the respective snapshot/result hash envelopes.

A historical re-evaluation requires both the logical evaluator version and the exact
semantic-contract digest to match the active runtime. Legacy snapshots without a contract
digest remain readable but return HTTP 409
(`GOLDEN_CASE_EVALUATOR_IDENTITY_UNAVAILABLE`) when re-evaluation is requested.
A mismatch returns HTTP 409
(`GOLDEN_CASE_EVALUATOR_VERSION_OR_CONTRACT_UNAVAILABLE`).

This identity is a semantic-contract fingerprint, not a compiled executable hash or a
cryptographically signed build attestation. Go VCS revision/dirty metadata is best effort.
Compiled artifact hashing, signed provenance verification, trust-root rotation and revocation
are not implemented by this phase.
