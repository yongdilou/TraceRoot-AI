# System Knowledge Model and Reconciliation Specification

## 1. Model purpose

The System Knowledge Model is TraceRoot's shared, versioned representation of the software system. Agents query this model and attach conclusions to its snapshot and source evidence.

PostgreSQL is the initial system of record. A graph database is not required until measured query patterns justify it. Vector retrieval is auxiliary recall, never authoritative evidence.

## 2. Three logical graphs

### Code Graph
Nodes: project, repository, snapshot, file, package, symbol, route, handler, API contract, DTO, Proto service/RPC/message, model, database table/index, Redis key, event and test.

Relations: CONTAINS, DEFINES, IMPORTS, CALLS, IMPLEMENTS, DECLARES_ROUTE, ROUTE_HANDLES, CALLS_API, MATCHES_ROUTE, READS_FROM, WRITES_TO, PUBLISHES, SUBSCRIBES, TESTS, DEPENDS_ON.

Call cycles and recursion are valid. Dynamic dispatch, reflection, generated code and unresolved imports remain unresolved/ambiguous rather than guessed.

### Business Graph
Nodes: business domain, capability, actor/role, page operation, process, activity, entity, state, rule, event, requirement, exception and external dependency.

Relations: BELONGS_TO, TRIGGERS, CONSISTS_OF, TRANSITIONS_TO, REQUIRES, CONSTRAINED_BY, IMPLEMENTED_BY, OBSERVED_IN, APPROVED_BY.

The graph distinguishes observed implementation from normative policy.

### Runtime Graph
Nodes: environment, deployment, image/build, instance, request, trace, span, log event, business entity, query, error and data observation.

Relations: RUNS_VERSION, HAS_INSTANCE, PARENT_SPAN, CORRELATES_WITH, CALLS (only with adequate span evidence), EMITS, CONSUMES, OPERATES_ON, BEFORE, AFTER.

Every runtime edge stores correlation method, coverage and uncertainty. Correlation is not causality.

## 3. Versioned system snapshot

A SystemSnapshot manifest contains project/boundary version; one immutable commit/tree per repository; deployment/config/feature-flag revisions where available; parser/analyzer versions; dependency manifest; graph versions; claim/evidence set versions; coverage report; unknown budget; open conflicts; creation/publication time.

Repositories in a multi-repo project do not share an assumed common commit/time. The manifest records exact revisions independently.

States: BUILDING, VALIDATING, READY, ACTIVE, SUPERSEDED, FAILED. Failed builds never replace the active snapshot.

## 4. Normalized node and edge contract

Every node: node ID, project, type, natural key, snapshot, source repository/commit, locator, content hash, validity, provenance and creation time.

Every edge: edge ID, project, source/target, relation family/type, resolution status (RESOLVED/UNRESOLVED/AMBIGUOUS), evidence IDs, inference-rule version, correlation basis, confidence assessment, snapshot and timestamp.

Do not force one scalar confidence to carry provenance, authority, independence, freshness and task calibration.

## 5. Parser pipeline

1. Discover files/workspaces/modules under limits.
2. Classify generated/vendor/build/secret/config/test/source files.
3. Record exclusions and reasons.
4. Parse deterministic syntax and symbol facts.
5. Resolve types and local references where dependencies are present.
6. Extract route/API/proto/data access candidates.
7. Connect frontend contracts to backend routes conservatively.
8. Build static graphs.
9. Ask LLM only for bounded semantic interpretation tasks.
10. Validate emitted references against parser output.
11. Persist warnings and coverage.
12. Build candidate snapshot.

Initial focus: Go AST/go-types; Vue SFC; TypeScript/JavaScript structural parser; Protobuf; selected literal SQL/ORM/ES/Redis patterns. Compiler-backed TypeScript and full workspace/module resolution are later enhancements.

Never run repository scripts, code generators or tests during static indexing.

## 6. Cross-layer resolution rules

Evidence preference: explicit OpenAPI/Proto; typed request/response; literal frontend API client path/method; backend route/handler; static service calls; data access metadata; runtime observations where coverage and deployment identity permit.

Path normalization must account for base URL, gateway rewrite, prefixes, dynamic parameters and API version. Unmatched endpoints are gaps/candidates, not automatically defects; external callers may exist.

## 7. Runtime and deployment reconciliation

Runtime identity priority:
1. Signed build provenance + image digest + deployment inventory.
2. Build ID plus immutable source revision.
3. VCS revision embedded in binary/telemetry, verified against indexed snapshot.
4. Source fingerprint as a candidate only.
5. Otherwise VERSION_UNRESOLVED.

Store per-instance and validity interval. Rollouts can have multiple active versions. Conflicting revision attributes disable automatic linking.

Telemetry linkage is correlation from untrusted declarations to source snapshots, not binary attestation or proof a handler branch executed.

## 8. Incremental reconciliation

Cache keys:
- File parse: blob hash + parser version + parser config hash.
- Symbol analysis: normalized AST/content hash + dependency context hash.
- LLM analysis: normalized input hash + provider/model + prompt + output schema + inference parameters.

Change algorithm:
1. Compare base/target commits for each repository.
2. Identify added/modified/deleted/renamed files.
3. Reparse changed blobs.
4. Compute changed/removed symbols and normalized AST hashes.
5. Find reverse dependants.
6. Expand impact closure for public types, Proto, routes, DTOs, models, repository queries, permissions and state transitions.
7. Recompute affected edges and semantic claims.
8. Mark implementation validation stale where dependencies changed.
9. Reanchor evidence conservatively.
10. Create change proposals/conflicts.
11. Run consistency checks.
12. Atomically publish candidate snapshot.

Parser upgrade creates a new full parse run. Compare old/new symbols and edges, retain old results, reanchor only unique matches, mark ambiguous matches stale, publish only after reconciliation.

Periodic full reconciliation detects missed webhooks, deletions, cache drift, orphan edges and parser changes. Produce a diff and auditable correction plan; do not silently rewrite truth.

## 9. Unknown and coverage

Track file/language/module parse coverage, dynamic call resolution, frontend API match, backend route resolution, business-flow mapping, test coverage, runtime trace, entity correlation, sampling, retention and deployment identity. Unknown budget is a vector, not a single understanding percentage.
