# Data Model

PostgreSQL is the system of record. Relational typed edges provide initial graph capability. This is a target logical model; consult migration files to determine which entities are actually implemented.

## Core entities

Projects and versioned boundary charters; repositories, source snapshots, files, symbols and parse runs; deployments, environments, services and index registry; code/business/runtime graph nodes and typed edges; claims and immutable revisions; evidence and provenance; claim-evidence relations; hypotheses, investigations and steps; conflicts and negative knowledge; requirements, approvals and validation runs; knowledge snapshots, change sets and impact runs; patrol schedules/runs/checkpoints/anomalies; users, roles, permissions, audit events, prompt/model versions and token usage.

See DATA_AND_API_CONTRACTS.md for consolidated target entity and endpoint contracts.

## Independent status dimensions

- Claim epistemic: UNKNOWN / OBSERVED / INFERRED / EVIDENCE_SUPPORTED / CONTESTED / REFUTED / SUPERSEDED.
- Approval: DRAFT / REVIEW_REQUIRED / APPROVED / REJECTED / REVOKED / EXPIRED.
- Validation: NOT_TESTED / PASS / FAIL / STALE_VALIDATION / BLOCKED.
- Evidence lifecycle: ACTIVE / REANCHORED / STALE / EXPIRED / UNAVAILABLE / INVALIDATED.

Never collapse these into one status. Approval does not clear provenance taint or raise source authority.

## Investigation event ledger

- investigation_events is an append-only, per-investigation sequence with actor, time, correlation and hash chain.
- Event hash is tamper-evident metadata, not a digital signature or protection against privileged database administrators rewriting the whole chain.
- Caller locks the investigation row, allocates sequence, computes canonical hash, inserts event and updates projection in one transaction.
- Event payload must not contain raw credentials, unredacted logs or unrestricted source text.

## Evidence anchors

Code: repository + commit SHA + file blob SHA + symbol identity/hash; line number is a display hint.

Log: cluster/index + document ID + query/time range + redacted snapshot URI + content hash + collection metadata.

Deployment: deployment ID + image digest + build ID + instance + validity window.

Snapshots are immutable and redacted before model submission. Retention and access are project-scoped.

## Typed relations

Epistemic, provenance, structural, temporal, identity/correlation, causal and governance relations have distinct semantics. Temporal order alone does not prove causality. Validate cycles per relation family; call graphs can contain recursion.

## Reconciliation and correction

Evidence expiry changes lifecycle and triggers downstream impact evaluation. Claim revisions are append-only; reports store evidence manifests and snapshot references. Corrections create new revisions and do not erase old conclusions. Parser upgrades create new parse snapshots and conservative reanchoring events.

Initial schema: backend/migrations/001_initial.sql. Later migrations are additive. Compare actual migrations before implementing new tables to avoid duplication.
