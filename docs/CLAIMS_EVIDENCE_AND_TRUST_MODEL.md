# Claims, Evidence, Provenance, Taint and Trust Model

## 1. Purpose

This document defines the normative information model for what TraceRoot says, what supports it, who may approve it, and how it is corrected. It complements existing investigation/claim implementation; it does not imply every model element is implemented.

## 2. Core entities

### Claim
An atomic statement with ID, project, stable key, revision, type, statement, scope, conditions, epistemic status, approval status, validation status, calibrated confidence assessment, supporting/contradicting evidence, falsification conditions, source snapshot and revision lineage.

Claim examples:
- CODE_BEHAVIOR: “At commit X, repository method Y adds a terms filter only when IDs are non-empty.”
- RUNTIME_BEHAVIOR: “The captured event set contains an update event for entity Z in time window W.”
- CAUSAL_HYPOTHESIS: “The missing filter allowed unrelated records into the update set.”
- BUSINESS_RULE: “Only records linked to the source order may be updated.”

These are different claims and require different evidence and authority.

### Evidence
A bounded source observation with ID, project, type, source identity/locator/version, environment/deployment, observed/collected time, content hash, optional redacted snapshot, provenance, authority, taint, derivation parents, independence group, lifecycle, retention and collector/parser version.

### Hypothesis
A candidate explanation with statement/scope, expected observations if true/false, falsification conditions, alternatives, supporting/contradicting evidence, status and budget. A Hypothesis is not a Claim and cannot automatically promote a Claim.

### Conflict
A first-class set of inconsistent claims/observations with participants, scope/version/time overlap, evidence on both sides, candidate explanations, coverage limitations, owner, status and resolution history.

### Approval
An immutable decision by an authenticated authorized actor on one exact Claim revision and evidence set. It includes role/scope, rationale, counter-evidence reviewed, independent evidence, validity/revalidation policy and event history.

### Negative Knowledge
A scoped statement that a detector/pattern was assessed as expected, false-positive, not-a-defect, not-reproducible, accepted-risk, inconclusive or duplicate. It carries evidence, owner, conditions, expiry and invalidation triggers.

## 3. Independent states

Epistemic: UNKNOWN, OBSERVED, INFERRED, EVIDENCE_SUPPORTED, CONTESTED, REFUTED, SUPERSEDED.

Approval: DRAFT, REVIEW_REQUIRED, APPROVED, REJECTED, REVOKED, EXPIRED.

Validation: NOT_TESTED, PASS, FAIL, STALE_VALIDATION, BLOCKED.

Evidence lifecycle: ACTIVE, REANCHORED, STALE, EXPIRED, UNAVAILABLE, INVALIDATED.

No state transition in one dimension may silently change another. PASS on a characterization test does not approve a business rule. APPROVED does not prove current implementation. Removing counter-evidence does not increase confidence. LLM summarization does not reduce taint. Evidence expiry does not delete historical approval; it can make current validation stale.

## 4. Provenance and taint

Source types include source/AST, Git, deployment attestation, runtime log, OTLP telemetry, test output, business document, user content and model-generated content.

Taint labels include UNTRUSTED_TEXT, USER_SUPPLIED, COMMENT_DERIVED, README_DERIVED, LOG_DERIVED, TEST_DERIVED, MODEL_INFERRED, GENERATED_CONTENT and UNVERIFIED_TELEMETRY.

Every derived object records parent evidence. Taint is monotonic through ordinary transformations: summarization, embedding, paraphrasing, approval or copying into documentation cannot remove it. A separate verification event may add corroborating evidence; it never rewrites original source labels.

Independence groups prevent correlated copies being counted as independent sources. Ten logs from one request, documents copied from one README, or tests generated from one comment are not independent corroboration.

## 5. Evidence relation semantics

- Epistemic: SUPPORTS, CONTRADICTS, QUALIFIES, CONTEXTUALIZES.
- Provenance: DERIVED_FROM, CAPTURED_FROM, REANCHORED_FROM.
- Structural: CALLS, IMPLEMENTS, DEPENDS_ON.
- Temporal: BEFORE, AFTER, OVERLAPS.
- Correlation/identity: SAME_REQUEST, SAME_ENTITY, CORRELATES_WITH.
- Causal: CAUSED_BY, TRIGGERED_BY.

Causal edges require explicit causal support, not only ordering or correlation. Runtime correlation requires trace/span or documented correlation basis and retains coverage/uncertainty. Each relation family has its own validation rules.

## 6. Approval policy

Approval binds exact Claim ID/revision, evidence set/version, provenance review, counter-evidence, independent corroboration or explicit accountable business decision, role/project/business scope, rationale, timestamp and revalidation condition.

Anonymous actors cannot approve policy. Until AuthN/RBAC exists, review endpoints must not be exposed as authenticated human approvals. A HUMAN_REVIEW test kind or actor string is not proof of human identity.

Approval does not cleanse source taint. It records an accountable decision. High-impact rules require designated owners and explicit scope.

## 7. Correction and revision

Corrections create immutable successor Claims. A successor starts UNKNOWN / DRAFT / NOT_TESTED and needs fresh evidence and review. Do not overwrite prior Claim content. Avoid branching revision lineage unless forks are explicitly modeled.

When evidence becomes stale/expired/unavailable/invalidated: append lifecycle event, find dependent Claims/Hypotheses/Tests/Reports/Negative Knowledge, mark assessments for review or stale, do not automatically promote confidence, create reconciliation work, and publish a new snapshot only after validation.

## 8. Evidence snapshots and anchoring

ES locator alone is insufficient because source retention may expire. Preserve a redacted minimal snapshot when policy allows, its content hash, original index/document ID, query/time window, collector version and redaction profile.

Code anchor priority: repository ID + full commit SHA + Git blob SHA + qualified symbol + symbol content hash. Line range is a UI convenience only.

Reanchor only if mapping is unique and verifiable. Multiple candidate symbols or changed semantics result in STALE, not automatic reassignment.

## 9. Conflict lifecycle

DETECTED → INVESTIGATING → EXPLAINED / RESOLVED / ACCEPTED_VARIANCE / UNRESOLVED.

Resolution includes both sides/evidence, scope/version comparison, alternatives, additional evidence, decision maker for policy, affected Claims/downstream artifacts, final reason and event history. A conflict is not automatically a defect.

## 10. Negative knowledge lifecycle

ACTIVE, EXPIRED, INVALIDATED, STALE_DEPENDENCIES, LEGACY_UNAUDITED.

Expiry or relevant code/config/feature-flag/deployment/requirement change triggers revalidation. Suppressions are scoped to exact service/environment/condition/fingerprint. High-risk security or data-integrity alerts cannot be permanently muted through ordinary negative knowledge.

## 11. Correction-cost measurement

Track human correction minutes, recomputation/model/tool cost, downstream Claim/report/test count, erroneous-knowledge propagation duration and unresolved dependants. Optimize cheap bounded corrections rather than raw knowledge volume.
