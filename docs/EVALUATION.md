# Evaluation Strategy

## Dataset families
Positive confirmed defects; benign expected behavior; hard negatives with similar symptoms but different causes; unknown/missing-log/unresolved-version cases; static/runtime conflicts; regression cases. The two historical cases are smoke tests, not a statistically sufficient benchmark.

## Ground-truth governance
Ground truth may itself be wrong. For high-value cases use two independent annotators and a third adjudicator. Preserve provenance for incident reports, code fixes, tests and business-rule approvals. Separate technical root cause from policy correctness.

## Metrics
Precision/recall and false-positive rate by finding type; root-cause and evidence retrieval accuracy; contradiction and alternative-hypothesis coverage; unsupported assertion/overclaim rate; unknown detection/calibration; deployment version resolution; stale evidence exposure; correction latency/downstream invalidation; human vs agent investigation time; token/query/compute costs.

## Calibration
Do not display model confidence as probability until calibrated by task category. Use Brier score, expected calibration error and reliability diagrams. Keep parser, correlation and causal confidence separate.

## Shadow mode
Run patrol without operational action; compare with human triage, annotate misses/false positives, inspect evidence manifests, tune policy and only then increase escalation.
