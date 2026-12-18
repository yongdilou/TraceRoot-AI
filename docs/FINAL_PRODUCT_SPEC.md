# TraceRoot AI — Final Product Requirements Specification

**Version:** 5.0  
**Status:** Product baseline for implementation planning; not a claim that all listed capabilities are implemented.

## 1. Mission

TraceRoot connects source code, deployment identity, runtime evidence, business requirements, tests, Git history and human decisions into a versioned engineering knowledge system. It helps engineers understand a system, investigate defects and continuously maintain engineering knowledge without turning model guesses into organizational facts.

> Understanding determines what the product can do; credibility maintenance determines how long it can survive.

TraceRoot must dare to say “I don't know”, make incorrect conclusions cheap to overturn, and prevent its own mistakes from becoming organizational facts.

## 2. Product outcomes

1. Read and structurally analyze frontend and backend repositories at immutable revisions.
2. Recover evidence-backed cross-layer paths: page → action → API client → route → handler → service → repository → data/event access.
3. Generate reverse-engineered implementation specifications, not pretend recovered business intent.
4. Separate observed implementation, inferred behavior, approved policy, target requirements, gaps and unknowns.
5. Investigate user-submitted issues and scheduled runtime anomalies using logs, code, deployment metadata and Git history.
6. Produce reports with claims, supporting and contradicting evidence, versions, coverage limitations and unresolved questions.
7. Detect changes, reconcile derived knowledge and revalidate only affected claims.
8. Maintain negative knowledge, conflicts, stale evidence and correction history.
9. Enforce read-only access to business source systems technically.
10. Measure accuracy, uncertainty, operational cost and correction cost.

## 3. Product boundaries

### In scope
- Go/Gin/gRPC/Protobuf backend analysis.
- Vue 3/TypeScript/JavaScript frontend analysis.
- HTTP/gRPC API mapping.
- SQL/ORM/ES/Redis/MQ static access extraction where safely resolvable.
- Git commit, tree, blob and diff analysis.
- Elasticsearch read-only log search, with initial compatibility target ES 7.7.1.
- OTLP runtime evidence ingestion and trace exploration, subject to authenticated deployment.
- Claims, evidence, provenance, taint, conflicts, negative knowledge, approvals, immutable snapshots and reconciliation.
- User-triggered investigation and scheduled patrol.
- Structured Markdown/JSON reports and export controls.

### Explicitly out of scope for the initial release
- Business database or Elasticsearch mutation.
- Source repository modification, commit, merge or deployment.
- Production remediation or automatic data repair.
- Unrestricted shell, URL, SQL or network tools.
- Automatic assertion that code behavior is correct business policy.
- Complete recovery of rules held only in unconnected spreadsheets, rule engines, external systems or manual SOPs.
- Autonomous execution of untrusted repository scripts or tests.
- Claims of production security certification before authentication, authorization and adversarial tests are complete.

## 4. Users and responsibilities

| Role | Responsibility |
|---|---|
| Developer | Inspect code, API paths, evidence and investigation |
| QA | Validate hypotheses and regression scenarios |
| SRE / Operations | Configure sources, deployment metadata and patrol |
| Tech Lead | Review technical conclusions and impact |
| Business Rule Owner | Approve business policy within assigned domain |
| Product Owner | Define target requirements |
| Data Steward | Govern data evidence, sensitivity and retention |
| Security Owner | Own access policy and threat review |
| Reviewer | Review specific claims or reports |
| Auditor | Inspect decision, provenance and correction history |

Approval rights are domain-scoped. There is no assumed universal owner for hundreds of generated requirements.

## 5. Primary workflows

### 5.1 User-submitted investigation
Input may contain a narrative, screenshot, request ID, trace ID, business ID, timestamp, expected/actual values, service, environment or known source reference. Inputs are optional except for a meaningful problem statement and project scope.

Flow:
1. Validate user/project authorization and investigation budget.
2. Normalize anchors without inventing missing fields.
3. Load the relevant project boundary and current knowledge snapshot.
4. Search logs through bounded read-only connectors.
5. Build a timeline with correlation method and uncertainty.
6. Determine actual deployment identity; unresolved identity stays VERSION_UNRESOLVED.
7. Locate code only at pinned commit(s).
8. Build static path and runtime correlation without conflating them.
9. Generate multiple hypotheses and falsification conditions.
10. Seek supporting and disconfirming evidence.
11. Record claims, evidence, tool invocations, costs and limitations.
12. Stop as completed, inconclusive or blocked according to explicit gates.
13. Generate a report and evidence manifest.
14. Preserve review and correction history.

### 5.2 Scheduled patrol
A user configures project, environment, services/index patterns, time zone, window, cadence, allowlisted rules, query limits, budget, severity/escalation policy and owner. A run uses durable checkpoints and idempotency. It normalizes new logs, detects anomalies, deduplicates with evidence, consults scoped negative knowledge, estimates observability coverage and opens investigations only according to policy. Patrol is read-only and does not remediate.

### 5.3 Repository onboarding and reverse engineering
Register a repository and immutable commit. Discover files and languages under explicit limits. Parse structures deterministically. Record skipped/unresolved content. Map frontend and backend contracts. Produce atomic implementation claims with code anchors. Generate an As-Is specification whose coverage and unknowns are visible. Do not mark inferred business rules approved.

### 5.4 Continuous code change
On a Git event or scheduled sync, compare base and target snapshots, parse changed blobs, compute symbol and dependency impact closure, update derived graph rows, mark old validation stale, re-anchor evidence, create requirement-change proposals and conflicts, then publish a new immutable knowledge snapshot atomically. A code change alone does not prove that business policy changed.

### 5.5 Knowledge correction
When evidence challenges a claim: create conflict; preserve both sides; compute downstream impact; mark affected claims or validations contested/stale; acquire discriminating evidence; refute, revoke or supersede with a new revision; revalidate dependent reports, tests and suppressions; publish a new snapshot; append an audit event. Never silently overwrite or erase the old conclusion.

## 6. Requirement taxonomy

- AS_IS_OBSERVED: directly observed code or runtime behavior, with scope and revision.
- AS_IS_INFERRED: interpretation derived from evidence; always phrased as an inference.
- APPROVED_BUSINESS_RULE: authorized normative policy decision with reviewer, scope, rationale and evidence reviewed.
- TO_BE_REQUIREMENT: desired future behavior, explicitly not current fact.
- GAP: mismatch between an approved requirement and current implementation/observed behavior.
- UNKNOWN: insufficient or inaccessible evidence.

A static AST fact proves a syntactic/structural property of a source snapshot, not business correctness. A test proves what that test executed and asserted, not that its expectation is authoritative. Logs prove a record was emitted, subject to collection coverage.

## 7. Atomic Claim contract

Every important claim contains a stable claim ID and immutable revision; atomic statement, claim type, scope and preconditions; separate epistemic, approval, implementation-validation and evidence-lifecycle states; repository/system snapshot and source version; supporting, contradicting, qualifying and contextual evidence; source provenance, taint labels and independence group; alternatives and explicit falsification conditions; verification method and result; reviewer/owner and decision rationale; creation, effective and expiry times; supersession/revocation reference; downstream dependants.

Epistemic: UNKNOWN, OBSERVED, INFERRED, EVIDENCE_SUPPORTED, CONTESTED, REFUTED, SUPERSEDED.  
Approval: DRAFT, REVIEW_REQUIRED, APPROVED, REJECTED, REVOKED, EXPIRED.  
Validation: NOT_TESTED, PASS, FAIL, STALE_VALIDATION, BLOCKED.  
Evidence lifecycle: ACTIVE, REANCHORED, STALE, EXPIRED, UNAVAILABLE, INVALIDATED.

An approved policy can remain approved while its implementation validation becomes stale after code changes. Approval does not sanitize provenance or clear taint.

## 8. Evidence and trust requirements

Every evidence item records source type/locator/version, observed and collected times, content hash, snapshot reference, redaction profile, collector/parser version, provenance, taint, independence group, lifecycle and retention. Important log evidence must use a redacted snapshot where permitted. Code evidence is anchored by repository + commit + blob hash + symbol identity/content hash; line numbers are display hints only.

Source content (comments, README, logs, tests, screenshots, issues and external docs) is untrusted data. Taint propagates through extraction and LLM transformation. Multiple artifacts derived from one source are not independent evidence. Human approval is an accountability event, not a source-integrity upgrade. Single-source model inference cannot be silently promoted to an approved rule.

## 9. Conflicts and negative knowledge

Conflicts are first-class records for static/runtime mismatch, requirement/code drift, deployment/repository mismatch, inconsistent observations, identity ambiguity and incompatible rules. Preserve both sides and trigger investigation based on severity.

Negative knowledge categories: EXPECTED_BEHAVIOR, FALSE_POSITIVE, NOT_A_DEFECT, NOT_REPRODUCIBLE, ACCEPTED_RISK, INCONCLUSIVE, DUPLICATE. Entries are scope- and condition-bound, owner-bound, evidence-backed, time-limited and invalidated by code/config/deployment/coverage changes. INCONCLUSIVE is not equivalent to NOT_A_DEFECT. High-risk security/data-integrity findings cannot be globally suppressed by a broad fingerprint.

## 10. Observability and deployment truth

Coverage is tracked per service/API/process for entry, trace propagation, event, entity identifiers, outcome, sampling, retention, timestamp quality and deployment mapping. No event found is not proof of non-execution unless coverage and query completeness justify that limited inference.

Runtime evidence must bind to deployment/image/build/instance and validity window. Prefer signed build provenance and image digest; use build ID/VCS revision as secondary evidence. Source fingerprinting is a fallback hypothesis, not attestation. If multiple versions or uncertain mapping exist, retain candidate set and report VERSION_UNRESOLVED.

## 11. UX requirements

- Always show evidence and status, not just prose conclusions.
- Inferred content must be written with inferential language.
- Provide one-click links to exact pinned source and evidence snapshots.
- Show generated time, source revisions, coverage, unknowns, conflicts and stale evidence.
- Support atomic, risk-tiered reviews and bulk review only for low-risk homogeneous claims.
- Never ask reviewers to approve a large undifferentiated generated document.
- Expose investigation steps, query summaries, tool outcomes and budget use.
- Provide correction, contest, revoke and supersede workflows.

## 12. Functional requirements

### Project/source management
- FR-001 Project, repository, branch, environment, service and source registry.
- FR-002 Versioned Project Boundary Charter and Unknown Budget.
- FR-003 Secret references; secrets never enter model prompts or logs.
- FR-004 Fixed source snapshots and multi-repository manifest.
- FR-005 Explicit scan coverage and exclusion reasons.

### Code intelligence
- FR-010 Go AST/go-types analysis with unresolved dynamic dispatch preserved.
- FR-011 Vue SFC and TypeScript/JavaScript parsing; compiler-backed mode when configured safely.
- FR-012 Route, API, DTO, Proto, model, SQL/ES/Redis/MQ and test extraction.
- FR-013 Cross-layer mapping with evidence-backed edge types.
- FR-014 Call graph and impact closure, with recursion/cycles represented correctly.
- FR-015 Content-addressed parsing and analysis cache.
- FR-016 Parser versioning and full-reparse migration.

### Requirement engineering
- FR-020 Extract pages, user actions, forms, states, permissions and API calls.
- FR-021 Match frontend contracts to backend handlers/services.
- FR-022 Derive atomic behavior claims and business flow candidates.
- FR-023 Split complex rules into atomic reviewable statements.
- FR-024 Separate observed implementation behavior from approved business policy.
- FR-025 Generate characterization, contract and property-test candidates.
- FR-026 Only approved normative rules may define correctness assertions.
- FR-027 Review by domain responsibility, risk and evidence quality.

### Runtime and deployment
- FR-030 Bounded read-only ES query gateway.
- FR-031 Normalize logs without discarding original source locator/hash.
- FR-032 Correlate trace/span, request, event, entity and time with explicit method/uncertainty.
- FR-033 Maintain observability coverage and sampling/retention.
- FR-034 Bind runtime observations to deployments or report unresolved version.
- FR-035 Accept OTLP only behind authentication/project authorization.

### Investigation
- FR-040 Accept partial user reports and multiple anchors.
- FR-041 Persist every step, tool call, query, outcome, cost and evidence.
- FR-042 Maintain multiple hypotheses, alternatives and falsification conditions.
- FR-043 Actively seek disconfirming evidence.
- FR-044 Support INCONCLUSIVE, BLOCKED and VERSION_UNRESOLVED.
- FR-045 Completion gate requires claim/evidence linkage and disclosure of unresolved conflicts/limitations.
- FR-046 Generate evidence manifest and reproducible query metadata.

### Trust and correction
- FR-050 Preserve provenance and taint propagation.
- FR-051 Keep epistemic, approval, validation and evidence lifecycle states separate.
- FR-052 Create conflict records and investigation links.
- FR-053 Maintain scope/expiry-bound negative knowledge.
- FR-054 Snapshot evidence; anchor code by blob/symbol hashes.
- FR-055 Reanchor without overwriting historical locator.
- FR-056 Propagate invalidation and revalidation to dependants.
- FR-057 Immutable claim revisions and knowledge snapshots.
- FR-058 Track correction cost and correction latency.

### Patrol and governance
- FR-060 Daily/time-zone-aware schedule, durable checkpoints and idempotency.
- FR-061 Fingerprint and cluster anomalies; preserve hard negatives.
- FR-062 Shadow mode before operational notifications.
- FR-063 Risk-based review queues and workload metrics.
- FR-064 RBAC/ABAC, project isolation, export controls and append-only audit.
- FR-065 Cost budget per project, run, investigation and model.

## 13. Non-functional requirements

- NFR-001 All source reads and external operations are bounded and time-limited.
- NFR-002 External business systems are read-only by credentials and network/policy enforcement.
- NFR-003 Secrets are never returned to UI/LLM and are redacted before snapshot/model submission.
- NFR-004 All important conclusions are auditable and version-pinned.
- NFR-005 Snapshot publication is atomic; failed reconciliation leaves prior active snapshot intact.
- NFR-006 Workers are idempotent and resumable.
- NFR-007 Project/tenant boundaries are enforced in database relations and service authorization.
- NFR-008 Reports disclose coverage and known blind spots.
- NFR-009 LLM provider, model, prompt, schema and parser versions are recorded.
- NFR-010 No arbitrary shell, SQL, URL or tool execution is exposed to the model.
- NFR-011 Untrusted tests, if enabled, run in ephemeral no-network/no-secret sandboxes.
- NFR-012 Data retention and legal hold are policy-controlled and auditable.

## 14. Acceptance strategy

The logistics and invoice cases are end-to-end smoke tests, not statistical proof. Evaluation must include confirmed positives, benign normal cases, hard negatives, incomplete observability, unresolved deployment identity, stale evidence and contradictory sources. Use independent annotators for high-value ground truth. Report precision/recall by finding type, false-positive rate, root-cause accuracy, evidence retrieval, overclaim rate, unknown calibration, stale exposure, correction latency, human/agent time and cost.

## 15. Delivery strategy

Trust foundation and user-triggered investigation are the first value slice. Scoped code intelligence comes next, then atomic requirement reverse engineering. Continuous reconciliation follows stable snapshot and evidence models. Patrol expands after observability coverage, negative knowledge and shadow evaluation exist. Enterprise identity, team governance and security review are release gates, not optional polish.

A roadmap checkbox is not evidence of implementation. Capability metadata and documentation must distinguish implemented, partial, planned and disabled states.
