# TraceRoot AI V5.0 — Final Product Design & Technical Implementation Blueprint

**Status:** Normative product and engineering blueprint. This document defines intended architecture and acceptance criteria; it does not claim every capability is implemented.

**Core principle:** Understanding determines what the product can do; credibility maintenance determines how long it can survive.

> Build a machine that dares to say “I don't know”, makes errors cheap to overturn, and does not turn its own mistakes into organizational facts.

## 1. Product definition

TraceRoot AI is a trust-first engineering intelligence platform that continuously understands software systems, reconstructs evidence-backed implementation specifications, analyzes code changes, investigates runtime anomalies, and maintains the validity and provenance of its own knowledge.

It is not merely a log search UI, code Q&A bot, requirements generator, or autonomous agent. Its durable asset is a versioned, evidence-linked, contestable System Knowledge Model.

### 1.1 Product outcomes

1. Understand frontend and backend code, APIs, data access, events, and deployment relationships.
2. Reverse-engineer observed implementation behavior without pretending that code alone reveals business intent.
3. Turn broad requirements into atomic, falsifiable claims and testable constraints.
4. Track Git changes and calculate bounded impact on code, contracts, processes, claims, tests, and evidence.
5. Search logs and telemetry read-only; reconstruct events with explicit correlation and observability limitations.
6. Investigate user-submitted and automatically detected issues through hypotheses, supporting evidence, counter-evidence, and alternatives.
7. Run scheduled patrols with budgets, checkpoints, deduplication, negative knowledge, and shadow mode.
8. Preserve evidence snapshots, provenance, taint, deployment identity, and lifecycle.
9. Detect conflicts between static analysis, runtime observations, deployment declarations, approved requirements, and historical knowledge.
10. Make corrections auditable and cheap, including downstream impact reassessment.

### 1.2 Non-goals and safety boundary

V1–V2 do not modify business source systems, production databases, Elasticsearch documents, source repositories, or deployments. They do not autonomously commit code, deploy, repair data, or execute repository scripts. They do not claim complete business understanding from source code alone. Generated tests are not automatically executed unless an explicitly authorized isolated sandbox is implemented and enabled.

Agent autonomy means autonomous read-only investigation, not unrestricted system access or autonomous remediation.

## 2. Product architecture

Use a Go modular monolith with independently runnable API, worker, scheduler, and analyzer processes. Use Vue 3 + TypeScript for the web application. PostgreSQL is the system of record; Redis is optional for cache/coordination; Elasticsearch is an external read-only log source; Git mirrors are read-only analysis inputs; encrypted object storage holds evidence snapshots.

### 2.1 Four planes

- **Source Plane:** Git repositories, build/deployment metadata, configuration/feature-flag snapshots, ES logs, OTLP traces, API/Proto definitions, migrations, tests, and approved business documents.
- **Knowledge Plane:** Code Graph, Business Graph, Runtime Graph, Claims, Evidence, Conflicts, Negative Knowledge, Requirements, System Snapshots, Unknown Budget.
- **Intelligence Plane:** parsers, cross-layer resolution, requirement reverse engineering, change impact, patrol, anomaly clustering, hypothesis investigation, evaluation.
- **Governance Plane:** provenance, taint, approval, authorization, evidence lifecycle, conflict resolution, retention, audit, cost budgets, correction and evaluation.

### 2.2 Architecture constraints

- Agents share one System Knowledge Model; no agent-owned private truth stores.
- PostgreSQL is authoritative for structured knowledge; vector search is auxiliary recall only.
- Deterministic parsers establish structural facts; LLMs perform bounded semantic interpretation.
- All important statements are Claims linked to evidence and scope.
- All source references are version-pinned.
- New knowledge snapshots are built and validated before atomic activation.
- Missing or ambiguous relationships remain unresolved, never guessed into certainty.

## 3. System Knowledge Model

Maintain three logical graphs.

### Code Graph
Nodes: project, repository, snapshot, file, package, symbol, route, handler, API contract, DTO, Proto service/RPC/message, model, database table/index, Redis key, event, job and test.

Relations: CONTAINS, DEFINES, IMPORTS, CALLS, IMPLEMENTS, DECLARES_ROUTE, ROUTE_HANDLES, CALLS_API, MATCHES_ROUTE, READS_FROM, WRITES_TO, PUBLISHES, SUBSCRIBES, TESTS, DEPENDS_ON.

Recursive calls and cycles are valid. Dynamic dispatch, reflection, generated code and unresolved imports remain unresolved/ambiguous rather than guessed.

### Business Graph
Nodes: domain, capability, actor/role, page operation, process, activity, entity, state, rule, event, requirement, exception and external dependency.

Relations: BELONGS_TO, TRIGGERS, CONSISTS_OF, TRANSITIONS_TO, REQUIRES, CONSTRAINED_BY, IMPLEMENTED_BY, OBSERVED_IN, APPROVED_BY.

Observed implementation, inferred intent, approved policy and target requirements are distinct node/claim types.

### Runtime Graph
Nodes: environment, deployment, artifact, instance, request, trace, span, log event, business entity, query, error and data observation.

Relations: RUNS_VERSION, HAS_INSTANCE, PARENT_SPAN, CORRELATES_WITH, CALLS (only when span evidence supports it), EMITS, CONSUMES, OPERATES_ON, BEFORE, AFTER.

Every runtime edge stores correlation method, coverage and uncertainty. Correlation is not causality. Temporal ordering is not causal proof.

### 3.1 Typed relation families

- Structural: CALLS, IMPLEMENTS, DEPENDS_ON.
- Epistemic: SUPPORTS, CONTRADICTS, QUALIFIES, CONTEXTUALIZES.
- Causal: CAUSED_BY, TRIGGERED_BY (requires explicit causal evidence).
- Temporal: BEFORE, AFTER, OVERLAPS.
- Identity/correlation: SAME_REQUEST, SAME_ENTITY, CORRELATES_WITH.
- Provenance: DERIVED_FROM, CAPTURED_FROM, REANCHORED_FROM.
- Governance: APPROVED_BY, REVIEWED_BY, REVOKED_BY.

Apply family-specific graph rules. Do not ban cycles in Code Graph. Check causal/provenance cycles where relevant. A BEFORE edge can never be promoted to CAUSE solely by ordering.

### 3.2 Versioned System Snapshot

A snapshot manifest includes project boundary version; one immutable commit/tree per repository; deployment/config/feature-flag revisions where available; build and dependency metadata; parser/analyzer/prompt/model versions; graph versions; Claim and Evidence set versions; coverage report; Unknown Budget; open conflicts; creation and publication time.

Repositories in a multi-repository project do not share an assumed common commit or timestamp. Each repository has an exact revision. States: BUILDING, VALIDATING, READY, ACTIVE, SUPERSEDED, FAILED. Failed snapshots never replace the active one.

## 4. Trust-first cognition model

A single confidence score is prohibited as a substitute for provenance, source authority, independence, contamination, freshness, approval, and validation.

### 4.1 Claim

A Claim is an atomic, scoped, falsifiable statement. Required fields include ID, project, type, statement, scope, conditions, epistemic status, approval status, implementation validation status, confidence assessment method/version, supporting and contradicting evidence, falsification conditions, source snapshot and revision lineage.

Claim types include CODE_BEHAVIOR, RUNTIME_BEHAVIOR, BUSINESS_RULE, REQUIREMENT, INFERENCE, ASSUMPTION, GAP, UNKNOWN, CONSTRAINT, CAUSAL_HYPOTHESIS.

### 4.2 Independent state dimensions

Epistemic: UNKNOWN, OBSERVED, INFERRED, EVIDENCE_SUPPORTED, CONTESTED, REFUTED, SUPERSEDED.

Approval: DRAFT, REVIEW_REQUIRED, APPROVED, REJECTED, REVOKED, EXPIRED.

Validation: NOT_TESTED, PASS, FAIL, STALE_VALIDATION, BLOCKED.

Evidence lifecycle: ACTIVE, REANCHORED, STALE, EXPIRED, UNAVAILABLE, INVALIDATED.

These dimensions must never be collapsed into one status field. A business rule may remain APPROVED while its implementation validation becomes STALE_VALIDATION after relevant code changes.

### 4.3 Provenance and taint

Every source item carries source identity/type/locator/version, collection and observation time, integrity and authority assessment, taint labels, parent/derivation evidence, independence group, transformations and content hash.

Taint labels include UNTRUSTED_TEXT, USER_SUPPLIED, LOG_DERIVED, TEST_DERIVED, COMMENT_DERIVED, MODEL_INFERRED, GENERATED_CONTENT and UNVERIFIED_SOURCE.

Taint propagates through summaries, extracted rules, derived documents and downstream claims. LLM paraphrasing does not remove taint. Human approval does not rewrite source provenance.

AST facts prove a source revision contains a structure; they do not prove that behavior is correct business policy. A test proves only that the test passed under its environment and inputs; it does not prove the test expectation is authoritative.

### 4.4 Promotion and approval

A single-source inference cannot automatically be promoted to an approved business rule. Approval requires authenticated reviewer identity and role/scope, exact claim revision and evidence set, source provenance review, independent corroboration or an explicit accountable business decision, counter-evidence review, scope and conditions, rationale, revalidation policy and immutable event.

Approval changes governance state, not historical provenance or source truth.

### 4.5 Unknown-first behavior

If evidence, source access, deployment identity, coverage, scope or causal discrimination is insufficient, return UNKNOWN, INCONCLUSIVE or BLOCKED. Never fill gaps with the most likely story merely to complete a report.

## 5. Requirement reverse engineering

The product generates a **Reverse-Engineered Functional Specification**, not an automatically authoritative business requirements baseline.

Distinguish AS_IS_OBSERVED, AS_IS_INFERRED, APPROVED_BUSINESS_RULE, TO_BE_REQUIREMENT, GAP and UNKNOWN.

### 5.1 Frontend analysis

Support Vue 3, TypeScript and JavaScript initially: workspaces, modules, routing, pages, components, forms, validation, tables, filters, actions, API clients, request/response types, Pinia/Vuex/local state, route/menu/button permissions, feature flags and dynamic registration where statically discoverable.

Do not infer backend authorization from hidden frontend buttons.

### 5.2 Backend analysis

Support Go initially: modules/packages/imports, Gin groups/middleware/handlers, gRPC/Protobuf, Handler-Service-Repository paths, structs/DTOs/models/enums, SQL/ORM, ES DSL, Redis, MQ, transactions, retries, idempotency, concurrency, errors, jobs and consumers.

Use go/parser, go/types and conservative static analysis. Dynamic dispatch/reflection remains ambiguous unless safely resolved.

### 5.3 Cross-layer mapping

Resolve Page → User Operation → API Client → Gateway/Rewrite → Backend Route → Middleware → Handler → Service → Repository → Data/Events.

Prefer explicit OpenAPI/Proto, typed request/response, literal API client, backend route and static calls. Normalize base URLs, prefixes, path parameters, gateway rewrite and versions. Unmatched endpoints are candidates/gaps, not automatic defects; external callers may exist.

### 5.4 Atomic requirements and executable specifications

Break broad prose into atomic claims with explicit conditions, scope, source evidence, counterexamples and validation method.

Support Characterization Test (current behavior only), Contract Test, Property Test (approved invariant), Invariant Assertion and Regression Test. Generated tests are candidates. Never run untrusted repository tests during indexing. Execution requires an authorized no-network sandbox with resource limits and no business credentials.

### 5.5 Review economy

Risk-tier review: L0 deterministic structural facts as technical observations; L1 low-impact descriptions batch/sample review; L2 ordinary inference lightweight review; L3 state/data integrity rules domain owner review; L4 finance, inventory, security and permissions designated accountable review.

Do not assign one reviewer hundreds of prose requirements. Review atomic questions, group low-risk items, and keep high-risk approvals independent.

## 6. Continuous change and reconciliation

A Git change is not automatically a business requirement change.

Pipeline: capture per-repository Base/Target commit and tree; identify changed files; hash; reparse changed blobs; diff normalized symbols; find reverse dependants; expand impact closure for public types, routes, DTOs, Proto, models, repository queries, permissions and state transitions; recompute affected edges/claims; mark affected validations stale; reanchor only unique evidence; create proposals/conflicts; run consistency checks; publish atomically.

Cache keys:
- File: blob hash + parser version + parser config hash
- Symbol: normalized AST/content hash + dependency-context hash
- LLM: normalized input + provider/model + prompt + schema + inference parameters

Parser upgrades create a new full parse run; retain old results, compare new results, reanchor only unique matches and leave ambiguous matches stale. Weekly full reconciliation detects missed webhooks, deletions, cache drift, orphan edges and parser changes. Emit an auditable repair plan; never silently rewrite knowledge.

## 7. Runtime intelligence and observability coverage

Do not interpret missing logs as proof that a behavior did not occur.

Track coverage by service/API/business flow: entry/outcome logging, request/trace propagation, entity ID presence, event coverage, sampling, ingestion delay, retention, deployment/instance identity, timestamp quality and external dependency coverage.

Coverage states: FULL, PARTIAL, LOW, UNKNOWN, NOT_INSTRUMENTED. Every runtime conclusion carries coverage context. Otherwise say “not observed in available telemetry”.

## 8. Deployment identity

The investigation baseline is the actual deployed artifact set, not repository HEAD.

Priority: signed build provenance + image digest + deployment inventory; Build ID + immutable source revision; verified VCS revision embedded in binary/telemetry; source fingerprint as candidate only; otherwise VERSION_UNRESOLVED.

Track per instance and validity interval. Multiple versions may run simultaneously during rollout. Store config and feature-flag revisions. Anonymous manual declarations and externally reported OTel attributes remain unverified.

## 9. Investigation engine

Entry points: user issue, patrol anomaly, webhook or external incident.

Workflow: initialize project boundary/snapshot; extract anchors; search logs/trace; build timeline; determine deployment identity; locate frontend/backend code; construct static/runtime relations; generate competing hypotheses; define expected-if-true/false; search support and counter-evidence; analyze Git/history; check reproduction candidates; assess provenance/freshness/coverage; preserve conflicts; report knowns, unknowns, assumptions and limitations.

A completed evidence collection is not a root-cause conclusion. Correlation does not imply causation.

Every report includes summary, environment/time, deployment identity, event timeline, code path, Claims/Hypotheses, support and contradiction evidence, alternatives, negative knowledge, observability coverage, evidence lifecycle, conclusion status, impact, limitations, advisory fix/test plan, unknowns and next discriminating observations.

## 10. Patrol and negative knowledge

Patrol schedules are scoped by project/environment/service/index/time window and include checkpoint, idempotency key, query/time/result/token budgets, ruleset version and failure policy.

Negative knowledge categories: EXPECTED_BEHAVIOR, FALSE_POSITIVE, NOT_A_DEFECT, NOT_REPRODUCIBLE, ACCEPTED_RISK, INCONCLUSIVE, DUPLICATE. INCONCLUSIVE is not NOT_A_DEFECT. Suppression is scoped and expires. Relevant code/config/deployment/rule changes or contradicting evidence invalidate dependencies. High-risk security/data-integrity anomalies cannot be permanently suppressed by ordinary negative knowledge.

Use Shadow Mode before broad notifications.

## 11. Trust, conflict and correction

Conflict is a first-class record between static/runtime, source/deployment, frontend/backend, approved rule/current implementation, evidence, timeline or identity. Store both sides, scope, versions, coverage, candidate explanations, status, owner and resolution history.

Correction workflow: detect conflict; preserve both sides; compute dependent claims/reports/tests/negative knowledge; mark affected conclusions contested/stale; collect discriminating evidence; create successor claim or refute prior; reassess dependants; publish new snapshot and audit correction.

## 12. Evidence lifecycle

Store a minimal redacted snapshot when policy permits, source locator, content hash, collection time, retention and redaction version.

Code anchors prioritize Repository + Commit SHA + File Blob SHA + Qualified Symbol + Symbol Content Hash. Line numbers are presentation hints only. ES expiry changes evidence availability; it does not erase historic investigation. Reanchor only unique matches. Evidence expiry propagates to linked claims, reports and assessments.

Hash chains provide tamper-evident consistency, not actor authentication, source truth or digital signatures.

## 13. Security and read-only enforcement

Mechanism + source-side permission + proxy + network boundary + adversarial tests are mandatory.

Elasticsearch: least-privilege read-only principal, deny writes, allow scoped _search/_msearch/_count and restricted metadata endpoints, validate every msearch item, bound query/result/aggregation/time/bytes, disable redirects, TLS and egress allowlist, redaction, ES 7.7.1 integration tests.

Git: separate ingestion identity and analyzer; read-only mirror; no hooks, submodules, LFS smudge or scripts; disable system/global config; command and path allowlists; low-privilege OS user; read-only mount.

LLM: no direct business credentials; all tools through policy gateway; treat source text/logs as untrusted; no arbitrary shell/HTTP/SQL. Test execution only in authorized no-network sandbox.

Before team/external deployment implement AuthN, project-scoped RBAC/ABAC, reviewer identity, secret storage, CSRF/session/token controls, audit and tenant isolation. Until then keep API/OTLP private/local or behind authenticated gateway.

## 14. Attention, cost and organization

Track review queue volume, risk, owner, SLA, age and correction load. Keep technical validation and business approval separate. Approved policy is not automatically invalidated by Git changes; its implementation validation may become stale.

Use deterministic rules/AST first, cache exact analysis, use low-cost models for bounded classification and capable models for complex causal synthesis. Budget time, tokens, tools, queries, bytes and concurrency. Use neutral, non-blaming incident language. Git blame is forensic provenance, not performance ranking.

## 15. Evaluation

Golden cases are smoke tests, not a full evaluation program. Build labeled positive, negative, hard-negative and unknown datasets from reviewed incidents, approved requirements, normal logs and code histories. Use dual annotation for important cases and adjudicate disagreement.

Track parser/API mapping precision-recall, requirement drift precision-recall, anomaly precision-recall, root cause accuracy, counter-evidence recall, unknown calibration, overclaim rate, provenance completeness, stale knowledge exposure, conflict resolution, reanchor success, investigation time, token/tool cost, cache hit rate and Knowledge Correction Cost.

Calibrate confidence per task with Brier Score, ECE and reliability diagrams. A model's self-reported confidence is not a calibrated probability.

## 16. Delivery strategy

Separate technical dependency from value delivery:
- Wedge 1: Manual investigation for two historical defects with read-only ES/Git, pinned versions, evidence and unknown reporting.
- Foundation 1: Claim/Evidence/Provenance, taint, lifecycle, audit and security gates.
- Wedge 2: Relevant frontend/backend mapping and bounded Code Graph.
- Wedge 3: Runtime coverage and deployment identity.
- Wedge 4: Scheduled patrol in shadow mode with negative knowledge.
- Wedge 5: Reverse-engineered specifications and atomic requirements.
- Wedge 6: Git change impact, content-addressed reconciliation and review proposals.
- Enterprise: authenticated reviewers, tenant isolation, signed deployment attestations and measured scale.

Reuse existing implementation; do not rewrite working modules to match a new folder layout.

## 17. Definition of Done

A feature is complete only when domain transitions are guarded, project scoping/authorization tested, migrations and API contracts updated, provenance/taint/lifecycle preserved, UNKNOWN modeled, unit/integration/negative/security tests pass, budgets/audit exist and limitations are documented. A mock, stub or planned endpoint is never described as implemented.
