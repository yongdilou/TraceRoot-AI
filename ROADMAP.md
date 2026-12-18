# Roadmap

## V1 foundation
- [x] Product, architecture and trust principles documented.
- [x] Go API and Vue application bootstrap.
- [x] PostgreSQL project/repository registry APIs.
- [x] Bounded typed Elasticsearch search with redacted evidence capture.
- [x] Commit-pinned read-only Git file reads and structural code indexing.
- [x] Go AST/go-types indexing plus conservative Vue/TypeScript/JavaScript structural scanning.
- [x] Read-only ES/Git boundaries, Docker Compose and CI baseline.
- [ ] Automated, operator-approved Git mirror ingestion and a real Elasticsearch 7.7.1 integration environment.
- [ ] Authentication, authorization, secret manager and production deployment controls.
- [ ] Golden-case validation against the logistics and invoice incidents.

## V1.1 Trustworthy investigation foundations
- [x] Additive per-investigation event ledger with serialized append and hash-chain verification.
- [x] Atomic investigation intake and event creation.
- [x] Cursor-based read-only event timeline.
- [x] Hypothesis creation, typed evidence relations, falsification fields and guarded status transitions.
- [x] Evidence lifecycle transitions with append-only lifecycle event history.
- [x] Project-scoped hypothesis/evidence relationships and migration assertions.
- [ ] Reviewer identity, authenticated review decisions and final investigation completion gate.
- [ ] Golden-case evidence manifests, negative evidence and alternative-hypothesis coverage.

## V1.2 Code intelligence
- [x] Commit-scoped source inventory, snapshots, symbols and typed edges.
- [x] Go AST extraction and conditional go/types cross-package call resolution for complete in-snapshot packages.
- [x] Literal Gin route declaration and route-to-handler mapping when statically resolvable.
- [x] Vue SFC and TypeScript/JavaScript declaration/import scanning.
- [ ] Full module/workspace resolution; TypeScript compiler-backed parsing; cross-layer business-flow joins and impact analysis.

## V1.5 Knowledge governance
- [x] Claim registry with AS-IS, BUSINESS_RULE, REQUIREMENT, INFERENCE, ASSUMPTION, GAP, UNKNOWN and CONSTRAINT types.
- [x] Evidence relations and guarded epistemic status transitions.
- [x] Claim and investigation append-only event histories.
- [x] Conflict registry (create/list); final conflict review and resolution remain gated.
- [x] Evidence ACTIVE/STALE/EXPIRED/UNAVAILABLE/INVALIDATED lifecycle.
- [x] Immutable Claim revision lineage: successor creation, supersedes links and independent approval/validation state preservation.
- [ ] Authenticated reviewers, RBAC/ABAC and approved conflict-resolution workflow.
- [ ] Negative knowledge, correction propagation and content-addressed knowledge snapshots.

## V1.6 Bounded evidence collection
- [x] Manual run endpoint uses only investigation-persisted anchors and budgets.
- [x] Fixed connectors: exact Trace ID lookup, typed log search over one concrete index and explicit time window, same-project commit-pinned CodeGraph lookup and bounded source-file capture.
- [x] Query budget, shared 25-second connector deadline, capped result counts and no arbitrary shell/URL/SQL/ES DSL/Git commands.
- [x] Per-run UUID, append-only tool-step rows and matching hash-chained event entries.
- [x] Explicit SKIPPED/BLOCKED/FAILED/TIMED_OUT outcomes; no fabricated root cause.
- [ ] Hypothesis-guided evidence planning and discriminating-test suggestions with evaluation.
- [ ] LLM-based causal synthesis with calibrated uncertainty and contradiction handling.
- [ ] Asynchronous job execution, recurring patrol and code-change reconciliation.

## Explicit non-deliverables
Autonomous root-cause analysis, complete project understanding, calibrated model confidence and production security certification are not claimed complete. A successful V1.6 collection pass is still INCONCLUSIVE / NOT_EVALUATED until evidence is assessed against explicit hypotheses and validated against ground truth.
