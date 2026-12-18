# Trust, Evidence and Knowledge Governance Specification

## 1. Purpose

Define mechanisms that keep TraceRoot from laundering untrusted input into approved policy, confusing model confidence with evidence strength, silently overwriting contradictions, or allowing stale knowledge to influence decisions.

## 2. Trust is multidimensional

Do not use one scalar trust_score as a substitute for provenance. Keep these dimensions separate:
- Source integrity: was this artifact obtained from the claimed source and preserved?
- Source authority: is the source authorized to make the specific claim?
- Evidence independence: is the information independent of other evidence?
- Contamination: what untrusted inputs or transformations influenced it?
- Freshness: does it still apply to the relevant version/time/scope?
- Claim confidence: how strongly does evidence support this proposition?
- Approval: has an authorized person made a normative decision?
- Validation: has implementation been tested against the approved rule?

AST proves a structure exists in a pinned commit, not that behavior is correct policy. A log proves a record was emitted subject to coverage. A test proves what it executed and asserted, not that its expectation is authoritative.

## 3. Provenance and taint

Every source artifact gets source type, identity, locator, version, collection time, integrity method, authority scope, collector version, transformation chain, parent evidence IDs and independence group.

Suggested taint labels: UNTRUSTED_TEXT, USER_SUPPLIED, COMMENT_DERIVED, README_DERIVED, LOG_DERIVED, TEST_FIXTURE_DERIVED, EXTERNAL_DOC_DERIVED, MODEL_INFERRED, GENERATED_CONTENT, UNVERIFIED_SOURCE, SECRET_REDACTED.

Taint is monotonic across derived artifacts unless an explicit independently auditable sanitization operation proves a specific property. Summarization, quoting, formatting, parser extraction and human approval do not clear taint. Derived evidence records parent IDs and transformation versions. Descendants of one source are one independence group.

## 4. Approval anti-laundering

Approval is a separate governance event, not a mutation of evidence trust.

Approval record includes exact claim revision, evidence manifest reviewed, reviewer identity/role/scope, decision/rationale, known counter-evidence, whether decision is observation/policy/risk acceptance, validity or review trigger, required validation and owner.

A model-generated or single-source inferred statement cannot be promoted to approved policy merely by attaching a code line. High-impact rules require an authorized domain owner and independent cross-check or explicitly documented normative decision. Original source remains unchanged and tainted.

## 5. Claims and evidence

Claim is the atomic unit of knowledge. Compound statements must be split into falsifiable propositions.

Each claim includes statement, type, scope, preconditions, epistemic status, approval status, implementation validation, source snapshot, provenance, supporting/contradicting/qualifying/context evidence, alternatives, falsification conditions, verification result, owner and history.

Relation families:
- Epistemic: SUPPORTS, CONTRADICTS, QUALIFIES, CONTEXTUALIZES.
- Provenance: DERIVED_FROM, CAPTURED_FROM, APPROVED_USING, REANCHORED_FROM.
- Structural: CALLS, IMPLEMENTS, DEPENDS_ON.
- Temporal: BEFORE, AFTER, OVERLAPS.
- Identity/correlation: SAME_REQUEST, SAME_ENTITY.
- Causal: CAUSED_BY, TRIGGERED_BY, only with a causal rule and adequate evidence.

Temporal precedence is not causation. Same-request is correlation, not causality. Graph cycles are validated per family; code call graphs may contain recursion.

## 6. Conflict records

Create first-class conflicts for static/runtime mismatch, deployment/source mismatch, API contract mismatch, requirement/implementation mismatch, incompatible business rules, inconsistent data observations, timeline and identity ambiguity. Preserve both sides, intersecting scope, source versions, evidence, candidate explanations, severity, assigned investigation and resolution. Never resolve by simply choosing the newest or highest model score.

## 7. Negative knowledge

Negative outcomes: EXPECTED_BEHAVIOR, FALSE_POSITIVE, NOT_A_DEFECT, NOT_REPRODUCIBLE, ACCEPTED_RISK, INCONCLUSIVE, DUPLICATE.

Each entry has fingerprint, environment/service scope, conditions, code/config/deployment validity, evidence, owner, expiry, invalidation conditions and recurrence threshold. INCONCLUSIVE cannot suppress as confirmed benign. Changes to related code/config/flag/deployment/coverage trigger re-review. High-risk security/data-integrity findings cannot be permanently hidden by ordinary suppression.

## 8. Evidence lifecycle and anchoring

Code anchor: repository ID + full commit SHA + tree SHA + file path + Git blob SHA + qualified symbol + normalized symbol/content hash. Line range is a convenience locator.

Log anchor: cluster/index/document ID, query fingerprint, filters/time window, observed/collection timestamps, redacted snapshot URI, payload hash, collector version, retention and sampling context. Store only necessary redacted evidence under project retention.

Deployment anchor: deployment ID, image digest, build ID, source revision evidence, instance/validity interval, config/feature-flag snapshot and build provenance.

Lifecycle: ACTIVE, REANCHORED, STALE, EXPIRED, UNAVAILABLE, INVALIDATED. Reanchoring creates an event and preserves old locator. Ambiguous matches remain stale.

## 9. Knowledge correction protocol

1. Detect contradiction or invalidated source.
2. Create Conflict and preserve both claims.
3. Compute dependants (reports, tests, rules, suppressions, snapshots).
4. Mark affected claims/validations stale or contested.
5. Gather discriminating evidence.
6. Refute/revoke/supersede with immutable revision.
7. Revalidate dependants.
8. Publish new snapshot atomically.
9. Record actor, evidence, rationale and impact.
10. Notify owners of materially affected reports.

No correction deletes the historical conclusion.

## 10. Correction economics

Track reviewer minutes, re-analysis runs, tokens/query cost, impacted claims/reports/tests and time invalid knowledge remained active. Do not invent monetary values before an organization provides a cost model.

## 11. Acceptance tests

- An untrusted comment's taint remains on derived claims.
- An LLM summary does not become independent evidence.
- Descendants of one source do not inflate independence.
- Approval cannot change source authority or remove taint.
- An unapproved inference cannot define a normative property test.
- Supporting and contradicting evidence coexist.
- Conflict creation preserves both sides.
- Expired evidence remains visible and cannot silently support a current conclusion.
- Reanchor preserves the previous locator/hash.
- Negative knowledge expires and is invalidated on dependency changes.
- Correction updates dependants or leaves visible blocked status.
- Hash-chain integrity is described as tamper-evidence, not protection against privileged administrators.
