# Evaluation, Golden Dataset and Acceptance Plan

## 1. Ground-truth principles

Past incident reports and approved requirements can themselves be wrong. Preserve provenance. For high-value cases, use two independent annotators and a third adjudicator. Separate observed source behavior, normative business policy, runtime outcome, technical root cause, impact and evidence completeness.

## 2. Dataset families

Positive: confirmed production defects, requirement/implementation drift, regressions introduced by known commits, verified data/amount inconsistencies.

Negative: legitimate empty query, normal batch update, legitimate pagination, normal residual allocation, expected business rejection, benign retry, expected timeout/cancellation.

Hard negatives: similar error but different cause; risky code not executed; same request but independent events; similar service names; stale comment contradicted by current approved rule.

Unknown/challenge: missing logs, partial sampling, expired index, unresolved deployment, contradictory commit metadata, dynamic route/reflection, unconnected rule engine/config/SOP, injected instructions in logs/comments, changed source hash or unavailable evidence.

## 3. Metrics

Detection: precision/recall by finding type, false-positive rate, duplicate alert rate, clustering quality, time-to-detect.

Investigation: root-cause accuracy, evidence retrieval precision/recall, contradiction/alternative coverage, deployment identity accuracy, report completeness, overclaim rate, correct INCONCLUSIVE/BLOCKED rate.

Knowledge: provenance coverage, taint propagation tests, independent-source coverage, conflict detection/resolution latency, stale evidence exposure, downstream invalidation coverage, reanchor precision, correction latency and Knowledge Correction Cost.

Requirement reverse engineering: page/route/API extraction precision and recall, frontend-backend mapping precision, call-edge resolution coverage, atomic claim quality, approved-rule false-promotion rate (target zero), unknown coverage and review burden.

Cost/attention: tokens/query/compute per run, cache hit rate, human review minutes, queue age/depth, agent vs human investigation duration, cost per confirmed useful finding.

## 4. Calibration

Do not display model self-reported confidence as probability. Calibrate each task category separately using Brier score, expected calibration error and reliability diagrams. Parser resolution, log correlation and causal root-cause inference are different tasks.

## 5. Shadow mode

Before active alerting:
1. Run patrol in shadow.
2. Compare to human triage.
3. Label false positives and misses.
4. Review evidence manifests and unknowns.
5. Tune thresholds.
6. Define escalation ownership.
7. Enable notifications gradually.

No write/remediation action is allowed in shadow or active patrol.

## 6. Required golden cases

### Case A — Logistics unrelated picking update
Trace sales-order change → OrderChange → picking-line lookup → empty ID collection → repository filter semantics → default sort/page → downstream update. Verify all other guards, deployed revision and historical event evidence. Count impacted records only from reproducible query evidence. Preserve version/observability unknowns.

### Case B — Invoice amount rewrite
Correlate submitted and persisted amounts by request ID, normalize minor/display units, inspect residual allocation/mutable parameter branch, reconstruct cancel → price update → resubmit sequence, compare code revisions and test rounding/conversion/retry alternatives. A refuted hypothesis must be superseded rather than reused.

## 7. Release gates

No shared/production deployment until authentication/RBAC/ABAC, secret management, authenticated telemetry intake, source-side read-only roles, network egress controls, adversarial tests and audit review pass.

No autonomous patrol notifications until shadow evaluation meets organization-approved precision/recall and noise thresholds.

No normative requirement drift enforcement until approved rule ownership, provenance/taint, executable validation and stale-validation handling exist.
