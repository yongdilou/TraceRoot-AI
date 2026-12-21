# Data Model

PostgreSQL is the system of record. Relational typed edges provide initial graph capability.

## Core entities
Projects and boundary charters; repositories, source snapshots, files, symbols and parse runs; deployments, environments, services and index registry; code/business nodes and edges; claims, revisions and evidence; claim-evidence relations; hypotheses, investigations and steps; conflicts, negative knowledge and unknowns; requirements, approvals and validation runs; knowledge snapshots, change sets and impact runs; patrol schedules/runs/checkpoints/anomalies; users, roles, permissions, audit events, prompt/model versions and token usage.

## Independent status dimensions
- Claim epistemic: UNKNOWN / OBSERVED / INFERRED / EVIDENCE_SUPPORTED / CONTESTED / REFUTED / SUPERSEDED.
- Approval: DRAFT / REVIEW_REQUIRED / APPROVED / REJECTED / REVOKED / EXPIRED.
- Validation: NOT_TESTED / PASS / FAIL / STALE_VALIDATION / BLOCKED.
- Evidence lifecycle: ACTIVE / REANCHORED / STALE / EXPIRED / UNAVAILABLE / INVALIDATED.

Never collapse these into one status.

## Investigation event ledger

- `investigation_events` is an append-only, per-investigation sequence. Every event records actor type/identity, request/correlation IDs, occurrence time, canonical JSON payload, previous hash and SHA-256 event hash.
- The application locks the parent investigation row before allocating a sequence number. Investigation intake and its first `INVESTIGATION_CREATED` event are committed in one transaction.
- Event payload is stored as canonical JSON text so PostgreSQL JSON normalization cannot change the bytes covered by the event digest. A database trigger rejects row UPDATE/DELETE operations for the application role; it is not a digital signature or protection against a database superuser.
- `hypothesis_evidence` and `hypothesis_test_evidence` carry `project_id` and use composite foreign keys. Cross-project evidence/hypothesis/test associations are rejected by PostgreSQL, not merely by API validation.

## Evidence anchors
Code: repository + commit SHA + file blob SHA + symbol identity/hash; line number is a display hint.
Log: cluster/index + document ID + query/time range + redacted snapshot URI + content hash + collection metadata.
Deployment: deployment ID + image digest + build ID + instance + validity window.
Snapshots are immutable and redacted before model submission.

## Commit-scoped structural index

- `source_snapshots` identifies repository + commit SHA + tree SHA + parser version and stores `type_checked_packages`, the number of Go packages that completed type checking for this snapshot.
- `code_source_files` records each indexed path, Git blob SHA, content SHA-256, language, size and parse status.
- `code_symbols` stores file/package/function/method/type/field/component declarations with stable snapshot-local keys and source line hints.
- `code_edges` stores typed `IMPORTS`, `CALLS`, `DECLARES_ROUTE` and `ROUTE_HANDLES` relationships. `resolution_status` is `RESOLVED`, `UNRESOLVED` or `AMBIGUOUS`; unresolved references remain visible instead of being guessed into links. Go call and route-handler edges become `RESOLVED` only when `go/types` maps the referenced object to a concrete source declaration in the same indexed snapshot.
- Index writes are transactional per snapshot. Re-indexing the same commit replaces its derived source-file/symbol/edge rows and retains the stable snapshot record.
- Structural indexing stores metadata and hashes, not complete source bodies. Parser version is part of the snapshot provenance.
- Read endpoints scope every query through the registered repository UUID plus full commit SHA; symbol search and edge browsing use bounded pagination. Relation types and resolution statuses are allowlisted.

## Typed relations
SUPPORTS, CONTRADICTS, QUALIFIES, DERIVED_FROM, CALLS, IMPLEMENTS, PRECEDES, SAME_REQUEST, RUNS_VERSION and APPROVED_BY belong to distinct relation families. Validate each family separately; do not ban all cycles.

## Retention and correction
Evidence expiry changes lifecycle and triggers downstream impact evaluation. Claim revisions are append-only; current view points to a revision but prior revisions remain queryable. Reports store evidence manifests and snapshot references.

Initial schema: `backend/migrations/001_initial.sql`. Later migrations are additive and reversible where practical, including `003_repository_registry_indexes.sql`, `004_code_index.sql` and `005_go_type_resolution.sql`.

## V5.0 data-model implementation boundary

Current migrations implement projects, repositories, source snapshots/files/symbols/typed
edges, runtime traces, investigations/events/steps, hypotheses/tests, evidence lifecycle,
Claims/revisions/conflicts, negative knowledge, deployment baselines, code impact,
evidence derivation lineage, memberships and request correlation.

The following target entities remain future work unless a migration and tested repository
implementation are added: project boundary charter versioning; service/index/environment
registry completeness; first-class business/process graph; full immutable Knowledge
Snapshot manifest; persisted patrol schedule/run/checkpoint/anomaly fingerprint; atomic
reconciliation jobs/outbox; calibrated confidence assessments; explicit authenticated
review decisions and correction propagation to reports/tests/suppressions.

Additive migrations must preserve old evidence and claim revisions. Do not reinterpret
legacy rows as reviewed or trusted; retain their legacy provenance status.
