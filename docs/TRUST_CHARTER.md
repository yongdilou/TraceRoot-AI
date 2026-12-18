# TraceRoot AI — Trust Charter

## Mission

Build an engineering intelligence system whose important conclusions can be traced, challenged, falsified, revoked and re-validated. TraceRoot is not required to always know the answer. It must expose the boundary between observed, inferred, approved, validated and unknown.

> Understanding determines what the product can do; credibility maintenance determines how long it can survive.

TraceRoot must dare to say "I don't know", make incorrect conclusions cheap to overturn, and prevent its own mistakes from becoming organizational facts.

## Non-negotiable principles

1. Unknown is first-class.
2. No evidence, no factual assertion.
3. Important claims are falsifiable.
4. Approval does not sanitize provenance.
5. Epistemic, approval, validation and evidence-lifecycle states are independent.
6. Conflicts are first-class.
7. Absence of observation is not observation of absence.
8. Never assume production runs Git HEAD.
9. Knowledge is versioned; corrections supersede, never erase.
10. Negative results are durable, scoped, expiring knowledge.
11. Read-only is enforced technically.
12. Confidence is empirically calibrated; model self-confidence is not probability.
13. Corrections propagate to dependent claims, reports, tests and suppressions.
14. Source authority and claim support are distinct.
15. The product discloses external-system and observability blind spots.

## Claim contract

Each important Claim has an atomic statement, type, scope, conditions, source snapshot/version, provenance, supporting/contradicting/qualifying evidence, alternatives, falsification conditions, verification method, independent status dimensions, owner/reviewer and immutable revision history.

## Source taint

Treat repository text, logs, test fixtures, generated docs and external content as untrusted data. Preserve original sources and transformations. Taint labels flow into derived claims. LLM summaries do not increase authority or independence. Human approval records accountability; it does not rewrite source provenance or remove taint. Tool permissions come from policy, never source text.

## Approval

Review is a normative governance action with an exact claim revision, evidence manifest, reviewer role/scope, rationale, counter-evidence and expiry/revalidation trigger. Single-source model inference cannot silently become approved policy. AST proves code structure, not business correctness.

## Correction protocol

Create Conflict → identify impacted claims/tests/reports/suppressions → mark disputed knowledge → collect discriminating evidence → refute/revoke/supersede → revalidate downstream artifacts → publish immutable snapshot → audit actor/reason/evidence/impact.

## Success measures

Traceability, unsupported assertion rate, conflict detection, stale knowledge exposure, unknown calibration, correction latency, downstream invalidation coverage and Knowledge Correction Cost. Do not optimize merely for fewer UNKNOWN results or more reports.

## Final success criterion

TraceRoot need not be infallible. It must make the basis and limits of important conclusions inspectable, preserve the path by which conclusions were reached, and make correction safer and cheaper than defending a wrong answer.
