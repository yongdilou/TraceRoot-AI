# Evaluation Strategy

Use EVALUATION_AND_ACCEPTANCE.md as the complete evaluation specification.

Ground truth may itself be wrong. High-value cases use independent annotators and adjudication. Separate observed code behavior, normative business policy, runtime outcome, technical root cause and evidence completeness.

Dataset families include confirmed defects, benign expected behavior, hard negatives, missing-log/partial-sampling/unresolved-version cases, stale evidence, source conflicts, parser/reconciliation regressions and prompt-injection/provenance-laundering attempts.

Measure precision/recall and false-positive rate by finding type; evidence retrieval; contradiction and alternative coverage; root-cause accuracy; unsupported assertion rate; unknown calibration; deployment mapping; stale knowledge exposure; correction latency/downstream invalidation; human/agent time; token/query/compute cost; reviewer queue depth and Knowledge Correction Cost.

Do not display model self-reported confidence as probability. Use Brier score, ECE and reliability diagrams by task category. The two historical cases are smoke tests, not statistical proof. Use shadow mode before active patrol notifications.

This evaluation plan is a target. Do not claim statistical accuracy until the dataset, labeling process, evaluation run and results are available.
