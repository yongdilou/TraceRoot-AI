# Evaluation, Trust Metrics and Knowledge Correction Cost

## 1. Purpose

A handful of golden cases are smoke tests, not proof of general quality. Evaluation must measure capability and the system's ability to recognize when it cannot conclude.

## 2. Dataset classes

- Positive: confirmed defects, verified regressions, approved requirement violations.
- Negative: normal business events, legal empty results, valid batch operations, expected amount remainders.
- Hard negative: similar normal patterns, unrelated events with similar messages, risky static code that did not execute.
- Unknown: missing logs, partial sampling, unknown deployment version, unavailable external system, conflicting evidence.
- Poisoned-source: misleading comments/docs/log text/test fixtures, copied sources, prompt injection attempts.
- Stale-evidence: expired ES records, deleted source paths, changed symbol anchors, parser-version changes.

Ground truth distinguishes implementation behavior, business intent, runtime fact, deployment identity and defect outcome. Important cases require independent annotation and adjudication. Historical defect reports are evidence, not unquestionable ground truth.

## 3. Metrics

### Code analysis
- file/language parse coverage
- symbol precision/recall
- route/API matching precision/recall
- call graph resolution and ambiguity
- workflow mapping coverage

### Requirements
- atomic claim support rate
- unsupported assertion rate
- inferred-to-approved policy violations (target zero)
- requirement drift precision/recall
- stale validation exposure

### Detection
- anomaly precision/recall
- false-positive rate
- duplicate alert rate
- high-severity miss rate
- suppression expiry correctness

### Investigation
- root-cause accuracy by certainty tier
- evidence recall
- counter-evidence recall
- alternative hypothesis coverage
- deployment version correctness
- unsupported causality rate
- UNKNOWN/INCONCLUSIVE calibration

### Trust/lifecycle
- provenance completeness
- taint propagation correctness
- source independence correctness
- conflict detection and resolution time
- evidence freshness and reanchor success
- stale knowledge exposure
- downstream invalidation coverage
- correction latency

### Economics
- human investigation baseline vs agent time
- reviewer minutes per approved rule
- review queue age
- token/tool/query cost
- cache hit rate
- Knowledge Correction Cost

## 4. Calibration

Use Brier Score, Expected Calibration Error and reliability diagrams per task family. Never equate LLM self-reported certainty with probability. Confidence is shown as probability only after representative held-out calibration and with calibration version attached.

## 5. Shadow mode

Run patrol without external alerts. Compare with human investigation outcomes, label false positives/misses, inspect evidence quality and adjust. Widen notifications only after project-specific acceptance.

## 6. Knowledge Correction Cost

Record human correction time, recomputation/model/tool cost, dependent Claim/report/test count, erroneous-knowledge propagation duration and reviewer count. KCC is initially a vector, not a pseudo-precise currency number.
