# AI Coding Implementation Playbook

## 1. Mission

Implement TraceRoot incrementally against the Product Specification, Trust Charter, System Knowledge Model, API/Data Model, Security and Evaluation documents. Inspect current repository code before editing; never represent planned contracts as implemented behavior.

## 2. Existing repository baseline

The branch feat/traceroot-v1-foundation already contains:
- Go API and Vue UI shells.
- PostgreSQL schema for projects, repositories, evidence, investigations and code index.
- Bounded ES search with redacted evidence capture.
- Commit-pinned Git reads from pre-populated local read-only mirrors.
- Bounded Go AST/go-types and conservative Vue/TS structural indexing.
- Partial typed code graph and bounded call-chain query.
- Protobuf/gRPC structural indexing and selected SQL operation metadata.
- OTLP/HTTP JSON trace ingestion and trace exploration with conservative correlation.
- Investigation intake and append-only hash-chained event timeline.
- Trust/security/reverse-engineering/API/data/evaluation design documents.

Do not rebuild these. Inspect implementations and tests first.

## 3. Mandatory operating rules

1. Read README, ROADMAP, relevant docs and actual implementations before edits.
2. Verify each API, migration, test and UI capability; docs alone are not evidence.
3. Keep each task a vertical slice with acceptance criteria.
4. No mass scaffolding of empty packages or placeholder endpoints.
5. No arbitrary shell, URL, SQL, filesystem or Git command exposed to an LLM.
6. Business systems remain read-only by credentials, gateway policy and network boundary.
7. Static analysis never executes repository code.
8. Untrusted tests run only after explicit policy approval in an ephemeral sandbox with no network/secrets and quotas.
9. LLM output is candidate data; validate schema, references, scope, provenance, taint, budget and permissions before persistence.
10. No claim/requirement state is promoted by model confidence alone.
11. Approval does not clear taint or change original source authority.
12. Every meaningful action/state transition is auditable.
13. Preserve unknown, stale, ambiguous, conflict, blocked and inconclusive outcomes.
14. Evidence/claim revisions and investigation events are append-only or versioned; corrections create new records.
15. Add migrations, tests, docs and capability metadata for every feature.
16. Insufficient evidence must produce visible unknown/blocked state, not a guess.

## 4. Definition of done

For each task:
- Requirements/scope cited.
- Existing implementation inspected.
- Data model/API contract updated.
- Migration additive and tested on fresh DB and upgrade path.
- Unit tests cover validation/state transitions.
- Integration tests cover persistence and project isolation.
- Adversarial/security tests cover trust boundaries.
- Frontend loading/error/empty/unknown states implemented.
- Audit events and metrics added.
- Docs/run instructions updated.
- Build/test commands executed with exact results.
- Known limitations and unresolved risks listed.

Never claim a test passed unless it was run and output observed.

## 5. Implementation epics

### EPIC A — AuthN/AuthZ and production boundary (release blocker)
Identity, RBAC+ABAC, project-scoped access, secret references, audit actor identity, authenticated telemetry intake, TLS/egress and export controls.
Acceptance: cross-project access denied at API and database relation level; anonymous OTLP cannot be exposed; credentials never appear in prompts/logs. Until complete, local-only deployment.

### EPIC B — Provenance and taint enforcement
Typed provenance, source authority scope, integrity method, independence groups, transformation lineage, taint propagation; review stores exact claim revision and evidence manifest. Approval never clears taint.
Acceptance: comment→LLM summary→claim retains taint; descendants share independence group; approval cannot elevate source authority.

### EPIC C — Investigation lifecycle
Claim/Evidence APIs, hypothesis attach/list, discriminating checks, state transitions, reviewer decision, completion gate, resumable workflow and report evidence manifest.

### EPIC D — First value wedge: historic investigations
End-to-end logistics and invoice cases with deployment mapping, timeline, code navigation, hypotheses, counter-evidence, unknowns and report. Smoke/evaluation baseline, not accuracy proof.

### EPIC E — Deployment and observability truth
Per-instance deployment inventory, build/image identity, build provenance, config/flag snapshots, sampling/retention/coverage metrics and VERSION_UNRESOLVED handling.

### EPIC F — Evidence lifecycle and correction
Redacted snapshots, blob/symbol anchors, reanchor events, stale/expired propagation, dependent report/test/suppression impact and atomic knowledge snapshot.

### EPIC G — Conflict and negative knowledge
Conflict lifecycle, typed relation rules, expected behavior/false positive/accepted risk/inconclusive records, scoped expiry and invalidation.

### EPIC H — Code reverse engineering and requirements
Extend current bounded indexer: TypeScript compiler-backed parsing, workspace support, handler/service/repository semantics, frontend action/state extraction, cross-layer contract graph, atomic requirement claims and review.

### EPIC I — Continuous reconciliation
Git change ingestion, base/target manifests, symbol hashes, impact closure, content-addressed cache, parser-upgrade full reparse, full reconciliation and atomic publish.

### EPIC J — Patrol
Schedules/time zones, durable checkpoints, log normalization, anomaly fingerprints, negative-knowledge gates, budgets, shadow mode and escalation.

### EPIC K — Evaluation and attention/cost governance
Positive/negative/hard-negative/unknown data, double annotation, calibration, reviewer queue economics, correction cost and human-vs-agent baseline.

## 6. Recommended execution order

1. EPIC A security gate for any shared/production exposure.
2. EPIC B provenance/taint enforcement.
3. EPIC C investigation lifecycle and Claim/Evidence closure.
4. EPIC D first two real investigations (value wedge).
5. EPIC E deployment and observability truth.
6. EPIC F evidence correction.
7. EPIC G conflict and negative knowledge.
8. EPIC H scoped code reverse engineering and requirements.
9. EPIC I reconciliation.
10. EPIC J patrol.
11. EPIC K evaluation and economic tuning.

Some parser work can proceed in parallel, but no production patrol or authoritative requirement drift should depend on unverified claims.

## 7. Required tests

Trust: taint survives transformation/review; descendants do not inflate independence; approval cannot change source authority; contradictory evidence remains visible.

Read-only: ES write methods and arbitrary paths denied by proxy and source credentials; Git write/network commands denied; SSRF/redirect/private IP and DNS rebinding attempts denied; repository scripts/hooks/submodule/LFS are not executed.

Reconciliation: changed shared type invalidates dependency closure; parser upgrade creates new snapshot; deleted symbol affects dependants; failed publish leaves previous snapshot active.

Investigation: both historic cases; benign empty query and legitimate batch updates; missing request/trace, partial sampling and unresolved deployment; new evidence refutes earlier hypothesis and old report is flagged.

Patrol: idempotent checkpoint; expired negative knowledge re-enters review; repeated anomalies cluster without erasing occurrences; budget exhaustion yields blocked/partial, not fabricated success.

## 8. Coding agent response format

For each increment report baseline commit/branch, files changed, APIs/migrations, capabilities actually implemented, tests actually executed, security implications, coverage/limitations, known unknowns and remaining tasks.

Do not push directly to main. Prefer a feature branch and reviewable pull request. Do not merge unless separately requested.
