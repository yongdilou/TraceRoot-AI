# TraceRoot AI — Trust Charter

## Mission
Build an engineering intelligence system whose important conclusions can be traced, challenged, falsified, revoked and re-validated. TraceRoot is not required to always know the answer. It must expose the boundary between observed, inferred, approved, validated and unknown.

> Understanding determines what the product can do; credibility maintenance determines how long it can survive.

## Non-negotiable principles
1. Unknown is first-class. Missing logs, incomplete traces, unresolved deployment identity and inaccessible external rules remain explicit unknowns.
2. No evidence, no factual assertion. Important claims cite evidence, source version, scope and collection time.
3. Important claims are falsifiable. Store alternatives, expected evidence, disconfirmation conditions and a revocation/supersession path.
4. Approval does not sanitize provenance. Human review records accountability; it does not make a compromised source authoritative.
5. Separate epistemic, approval, implementation-validation and evidence-lifecycle states.
6. Conflicts are first-class. Never silently choose a side or overwrite contradictory evidence.
7. Absence of observation is not observation of absence. Negative conclusions require adequate observability coverage.
8. Never assume production runs Git HEAD. Bind runtime claims to deployment/image/build/commit identity; otherwise report VERSION_UNRESOLVED.
9. Knowledge is versioned. Corrections supersede prior claims and propagate impact; they do not erase history.
10. Negative results are knowledge: expected behavior, false positive, not-a-defect, not-reproducible, accepted-risk, inconclusive and duplicate remain distinct.
11. Read-only is enforced technically through least-privilege credentials, allowlisted proxies, network boundaries, sandboxing and adversarial tests.
12. Confidence is empirically calibrated. Model self-reported confidence is not a probability.

## Independent state dimensions
- Epistemic: UNKNOWN, OBSERVED, INFERRED, EVIDENCE_SUPPORTED, CONTESTED, REFUTED, SUPERSEDED.
- Approval: DRAFT, REVIEW_REQUIRED, APPROVED, REJECTED, REVOKED, EXPIRED.
- Validation: NOT_TESTED, PASS, FAIL, STALE_VALIDATION, BLOCKED.
- Evidence lifecycle: ACTIVE, REANCHORED, STALE, EXPIRED, UNAVAILABLE, INVALIDATED.

A business rule can remain APPROVED while its implementation validation becomes STALE_VALIDATION after code changes.

## Claim contract
Each important Claim has an atomic statement, type, scope, conditions, source snapshot/version, provenance, supporting/contradicting/qualifying evidence, alternatives, falsification conditions, verification method, all status dimensions, owner/reviewer and immutable revision history.

## Source taint
Treat repository text, logs, test fixtures, generated docs and external content as untrusted data. Preserve original sources and transformations. Taint labels flow into derived claims. LLM summaries do not increase authority or independence. Tool permissions come from policy, never source text.

## Correction protocol
Create Conflict → identify impacted claims/tests/reports/suppressions → mark disputed knowledge → collect discriminating evidence → refute/revoke/supersede → revalidate downstream artifacts → publish immutable snapshot → audit actor/reason/evidence/impact.

## Success measures
Traceability, unsupported assertion rate, conflict detection, stale knowledge exposure, unknown calibration, correction latency, downstream invalidation coverage and Knowledge Correction Cost. Do not optimize merely for fewer UNKNOWN results or more reports.

## V5.0 operational rule

Never turn an implementation trace, test record, hash, human approval label or model
summary into stronger evidence than its provenance supports. Hashes detect content
changes; they do not attest who created the content. Request IDs correlate records; they
do not prove common causality. Static call edges describe possible code relationships;
they do not prove runtime execution. A PASS record is an observed test outcome, not proof
of a business rule.
