# Product Requirements Specification

## Product definition
TraceRoot AI is a trusted engineering intelligence platform connecting source code, Git history, runtime logs, deployment metadata, business requirements and human review to investigate defects and maintain versioned engineering knowledge.

Delivery order: human-triggered investigations first; scoped code intelligence and requirement reverse engineering next; continuous reconciliation and scheduled patrol after the trust foundation is proven.

## Users
Backend/frontend developers, QA, SRE/operations, tech leads, business rule owners/product owners, data stewards, security owners, reviewers and auditors. Git blame is technical provenance, never a personnel-ranking feature.

## Primary workflows
### Investigation
Accept narrative, screenshot, business IDs, request/trace IDs, timestamp, expected/actual behavior, environment, affected service and repository. Missing inputs are allowed. Flow: triage → log retrieval → timeline → deployment identity → commit-pinned code → multiple hypotheses → supporting/contradicting evidence → uncertainty evaluation → report.

### Scheduled patrol
Configure project, environment, service/index scope, time window, schedule, rules, query limits, investigation budget and escalation policy. Use checkpoints/idempotency, cluster anomalies, match scoped negative knowledge and create investigations only when policy allows.

### Code reconciliation
A new commit creates a change set. Reparse changed files/symbols; compute dependency impact closure; reevaluate related requirement claims and implementation validations; reanchor evidence; publish a new immutable snapshot atomically. Code changes alone do not prove business policy changed.

### Requirement reverse engineering
Map frontend route/page/state/API to backend route/handler/service/repository/data access and runtime events where available. Emit atomic claims classified AS_IS_OBSERVED, AS_IS_INFERRED, APPROVED_BUSINESS_RULE, TO_BE_REQUIREMENT, GAP or UNKNOWN.

## Functional requirements
- FR-001 Create projects, repositories, branches, environments, services and source connections.
- FR-002 Maintain a Project Boundary Charter for connected, disconnected and unknown sources.
- FR-003 Store credentials as secret references; never expose secret values to LLMs.
- FR-004 Pin analysis to immutable source snapshots and Commit SHAs.
- FR-010 Index files, symbols, packages, routes, API contracts, data access and tests.
- FR-011 Support Go AST/go-types and Vue SFC/TypeScript parsing.
- FR-012 Store typed structural edges with parser version and source anchors.
- FR-013 Represent unresolved dynamic dispatch and missing links explicitly.
- FR-014 Compute impact closure for changed files, symbols, public types and contracts.
- FR-015 Cache parsing by content hash and parser/config version.
- FR-020 Extract frontend pages, operations, forms, permissions and API calls.
- FR-021 Map API calls to backend route, handler, service and repository.
- FR-022 Extract entities, state transitions, conditions, side effects and exceptions as candidate claims.
- FR-023 Split complex rules into atomic reviewable statements.
- FR-024 Separate observed implementation behavior from approved business policy.
- FR-025 Show coverage, source commit, generation time, unknowns and stale evidence.
- FR-030 Connect to approved ES indices through a read-only query gateway.
- FR-031 Normalize service fields without discarding original evidence.
- FR-032 Correlate trace/span, request ID, event ID, business ID/time window and weaker fallbacks in descending reliability.
- FR-033 Record correlation method/uncertainty; never fabricate call edges.
- FR-034 Show sampling/retention; absence of a log is not proof of non-execution.
- FR-035 Associate runtime observations with actual deployments; otherwise VERSION_UNRESOLVED.
- FR-040 Accept incomplete reports and extract available anchors.
- FR-041 Record every tool action, query, result, cost and evidence artifact.
- FR-042 Maintain multiple hypotheses and falsification conditions.
- FR-043 Actively seek disconfirming evidence and alternatives.
- FR-044 Stop as INCONCLUSIVE or BLOCKED when evidence, permissions or budget are insufficient.
- FR-045 Generate reports with claims, evidence, versions, conflicts, unknowns and limitations.
- FR-050 Keep epistemic, approval, validation and evidence lifecycle states separate.
- FR-051 Preserve provenance/taint through transformations; approval does not clear taint.
- FR-052 Create first-class Conflict records.
- FR-053 Preserve negative knowledge with scope, owner, expiry and invalidation conditions.
- FR-054 Store immutable claim revisions and knowledge snapshots.
- FR-055 Propagate evidence expiry/invalidity downstream.
- FR-056 Audit review, approval, revocation, reanchoring, export and connector actions.
- FR-060 Schedule scoped, checkpointed, idempotent patrols.
- FR-061 Cluster anomalies using stable fingerprints plus context.
- FR-062 Route by impact, novelty, evidence quality, observability, known behavior and cost.
- FR-063 Support shadow mode before operational escalation.

## Non-functional requirements
Least privilege; project isolation; secret references; audit; technically read-only sources; idempotent workers; bounded queries/tokens; immutable evidence references; local correction; parser/provider versioning; redaction before model submission; metrics/traces; accessible UI.

## Investigation report
Executive status; problem and anchors; environment/time/deployment; timeline and correlation method; commit-pinned code path; atomic claims and evidence; alternatives and falsification; impact methodology; unknowns and observability limitations; recommendations separated from facts; evidence manifest/hashes/retention; model/prompt/parser versions and audit references.

## Evaluation and exclusions
Use logistics bulk owner update and invoice amount recalculation as smoke tests, not proof of general accuracy. Build positive, benign-negative, hard-negative, unknown and version-conflict datasets. Initial release does not write business data, modify code, deploy, automatically remediate, run arbitrary shell, execute unsandboxed tests or claim all business rules can be inferred from source.

## V5.0 delivery constraints

The implementation sequence is deliberately vertical:
1. Establish project/source boundaries, least-privilege connectors, audit, identity and
   deterministic evidence anchors.
2. Close the two historical defect investigation loops (logistics bulk owner update and
   invoice amount recalculation) with independently reviewed evidence manifests.
3. Expand commit-scoped Go and frontend structural indexing and conservative cross-layer
   API mapping.
4. Add requirement reverse engineering as atomic candidate Claims, with an explicit
   business-owner approval gate.
5. Add asynchronous reconciliation and scheduled patrol only after idempotency,
   authorization, retention, checkpointing and shadow-mode evaluation are in place.

No phase may bypass independent epistemic, approval, validation and evidence-lifecycle
states. No automated workflow may mutate business databases, source repositories,
deployment systems or Elasticsearch documents.
