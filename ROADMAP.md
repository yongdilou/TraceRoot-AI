# Roadmap

## V1 foundation
- [x] Product and trust principles documented.
- [x] Go API and Vue application bootstrap.
- [x] PostgreSQL initial schema and project/repository registry APIs.
- [x] Bounded Elasticsearch search with redacted evidence snapshots.
- [x] Commit-pinned Git text-file reads from pre-populated local mirrors, with redacted code evidence.
- [x] Bounded commit-scoped source inventory and structural indexing for Go AST plus Vue/TypeScript/JavaScript declarations and import/route edges.
- [x] Read-only ES/Git policy boundaries and tests.
- [x] Docker Compose mirror mount and CI baseline.
- [ ] Automated, operator-approved Git mirror ingestion and real ES 7.7.1 integration test.
- [ ] Authentication, authorization and secret manager.
- [ ] First end-to-end logistics investigation.

## V1.1 Trustworthy Investigation (in progress)
- [x] Additive event ledger schema with per-investigation sequence, actor metadata and previous-event hash.
- [x] Canonical SHA-256 event hashing and complete-chain verification helpers.
- [x] Atomic investigation intake plus the initial `INVESTIGATION_CREATED` event.
- [x] Serialized event append repository using a parent-row lock.
- [x] Bounded, cursor-based read-only investigation event timeline API.
- [x] Database trigger preventing ordinary UPDATE/DELETE of event rows.
- [x] Project-scoped composite foreign keys for hypothesis/evidence/test relationships.
- [x] Unit and HTTP tests authored for event chain integrity and timeline pagination.
- [ ] Confirm CI green and run PostgreSQL migration/integration tests.
- [ ] Hypothesis/evidence attach/list APIs and discriminating-test lifecycle.
- [ ] Investigation transition service, reviewer decision and completion gate.
- [ ] End-to-end logistics and invoice investigation golden cases.
- [ ] Claim report assembly with evidence manifest, unknowns and conflict disclosure.

## V1.2 Code intelligence
- [x] Initial commit-scoped source file, symbol and edge tables with parser-versioned snapshots.
- [x] Go AST extraction for packages, functions/methods, types, struct fields, imports, local function calls and literal HTTP route declarations.
- [x] Vue SFC script extraction and conservative TypeScript/JavaScript declaration/import/route scanning.
- [x] Go `go/types` local-package checking and type-aware resolution of in-snapshot cross-package function/method calls when dependencies are complete.
- [x] Literal Gin-style route declaration and route-to-handler method mapping (`ROUTE_HANDLES`) when type information resolves the handler.
- [x] Snapshot summary, symbol search and typed edge query APIs with bounded pagination; console browsing view.
- [ ] Full module/workspace and external dependency resolution; TypeScript compiler-backed parsing; API-to-handler and handler-to-service semantic mapping; cross-layer graph queries and impact analysis.

## V1.3 Requirement reverse engineering
Page/API/backend flow extraction; atomic claims; observed/inferred/approved/target/unknown separation; review workflow; observability coverage.

## V1.4 Continuous reconciliation
Git change ingestion; impact closure; content-addressed caches; evidence re-anchoring; immutable snapshots; full reconciliation.

## V1.5 Patrol and governance
Scheduled log patrol; checkpoints; anomaly fingerprints; negative knowledge; conflict lifecycle; correction propagation; shadow-mode evaluation and calibration.

## Explicit non-deliverables of this foundation
Autonomous root-cause analysis, complete project understanding, production security certification and calibrated model confidence are not claimed complete until separately implemented and verified.
