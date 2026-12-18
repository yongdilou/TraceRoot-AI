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

## Evidence anchors
Code: repository + commit SHA + file blob SHA + symbol identity/hash; line number is a display hint.
Log: cluster/index + document ID + query/time range + redacted snapshot URI + content hash + collection metadata.
Deployment: deployment ID + image digest + build ID + instance + validity window.
Snapshots are immutable and redacted before model submission.

## Typed relations
SUPPORTS, CONTRADICTS, QUALIFIES, DERIVED_FROM, CALLS, IMPLEMENTS, PRECEDES, SAME_REQUEST, RUNS_VERSION and APPROVED_BY belong to distinct relation families. Validate each family separately; do not ban all cycles.

## Retention and correction
Evidence expiry changes lifecycle and triggers downstream impact evaluation. Claim revisions are append-only; current view points to a revision but prior revisions remain queryable. Reports store evidence manifests and snapshot references.

Initial schema: `backend/migrations/001_initial.sql`. Later migrations are additive and reversible where practical.
