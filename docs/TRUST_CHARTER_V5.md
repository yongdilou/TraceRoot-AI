# TraceRoot AI — Trust Charter V5

## Constitutional principle

Understanding determines what the product can do; credibility maintenance determines how long it can survive.

TraceRoot must dare to say “I don't know”, make errors cheap to overturn, and prevent its own mistakes from becoming organizational facts.

This charter is normative. Architecture, domain models, Agent workflows, UI, tests and release decisions must comply.

## 1. Unknown is a valid result

Distinguish Code Unknown, Business Unknown, Runtime Unknown, Deployment Unknown, External Unknown, Data Unknown, Requirement Unknown and Conflict Unknown. Missing evidence must not be filled with the most likely narrative. UNKNOWN, INCONCLUSIVE and BLOCKED are first-class outcomes.

## 2. Evidence before factual claims

Every material conclusion identifies source, version, scope, collection time, evidence, counter-evidence, coverage and falsification conditions. LLM prose is not evidence. A citation proves only what its source can establish.

## 3. Claims must be falsifiable

A Claim is atomic, scoped and conditional, with verification/falsification methods. Investigators seek evidence that could disprove the current hypothesis, not merely confirming examples.

## 4. Approval does not launder provenance

Comments, README, logs, test data and external content are potentially untrusted. Taint propagates through transformations. Human approval records an accountable decision about a particular claim revision; it does not rewrite source provenance or prove the source true.

A single-source inference cannot automatically become an approved business rule. High-impact rules require source review, independent corroboration or an explicit accountable business decision, counter-evidence review and immutable approval records.

## 5. Separate four state dimensions

Epistemic state, governance approval, implementation validation and evidence lifecycle are independent. A rule can remain APPROVED while its implementation validation becomes STALE_VALIDATION. An active source can support an inference without authorizing it as policy.

## 6. Conflicts are first-class

Static/runtime, requirement/code, deployment/source and evidence/evidence contradictions create explicit Conflict records. Do not silently pick a winner or overwrite the losing side. A conflict is not automatically a defect; it triggers discriminating investigation.

## 7. Absence of evidence is not evidence of absence

Every runtime conclusion carries observability coverage, sampling, retention, ingestion delay, identity correlation and deployment mapping context. Say “not observed in available telemetry” unless the capture path is demonstrably complete for the scope.

## 8. The deployed artifact is the runtime baseline

Repository HEAD is not the production baseline. Use signed build provenance, image digest, deployment inventory and per-instance validity intervals. Anonymous declarations and unverified telemetry remain unverified. If identity cannot be established, use VERSION_UNRESOLVED.

## 9. Evidence decays

Persist minimal redacted snapshots when allowed, stable hashes, exact source versions, lifecycle state and retention policy. Code anchors use commit/blob/symbol/content hash; line numbers are display hints. Reanchor only unique matches. Expired/unavailable evidence affects dependent conclusions.

## 10. Knowledge is reversible and historical

Never silently overwrite important claims, approvals, evidence or negative knowledge. Corrections create successor versions, append-only events and downstream impact reassessment. Preserve the old conclusion and explain why it was superseded or refuted.

## 11. Negative findings are knowledge

Expected behavior, false positives, not-a-defect, not-reproducible, accepted risk, inconclusive and duplicate are distinct outcomes. Suppressions are scoped, evidence-backed, owned, expiring and invalidated by relevant changes or contradiction. INCONCLUSIVE is not NOT_A_DEFECT.

## 12. Read-only is enforced, not promised

Source-side read-only identities, query proxies, index/repository allowlists, network egress boundaries, sandbox isolation and adversarial tests are required. Agents have no arbitrary shell, URL, SQL or business write capabilities.

## 13. Confidence must be calibrated

Model self-confidence is not a probability. Calibrate by task against labeled data. Keep source integrity, authority, independence, taint, freshness and task confidence separate.

## 14. Minimize correction cost

Use immutable snapshots, content-addressed caches, dependency invalidation, unique evidence reanchoring and bounded downstream reconciliation. Measure human time, recomputation, affected objects and propagation duration.

## 15. Protect people and organizational knowledge

Use neutral, non-blaming incident language. Git blame is forensic provenance, not performance scoring. Business approval roles must be explicit and scoped. The knowledge base is sensitive and requires least-privilege access, audit, retention and export controls.

## Release gate

A release must demonstrate no automatic promotion from inference to policy, no taint removal through LLM or approval, explicit UNKNOWN/conflict outcomes, read-only adversarial tests, evidence lifecycle and downstream invalidation, no unsupported causality from timestamps/correlation, deployment uncertainty disclosure, negative knowledge expiry/invalidation, and evaluation on positive/negative/hard-negative/unknown cases.

A product that cannot meet these gates must state limitations and remain in local/private or shadow mode as appropriate.
