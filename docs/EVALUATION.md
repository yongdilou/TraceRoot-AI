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

## Phase 1 golden-case acceptance runner

The repository includes `backend/internal/goldencase` and the
`backend/cmd/golden-case-eval` offline CLI. It loads embedded case manifests for
`logistics-bulk-owner-update` and `invoice-amount-recalculation`.

The evaluator checks that required investigative steps have recorded outcomes and
evidence references; required evidence types are ACTIVE, content-hashed, source-versioned
where required and carry taint labels; Git evidence is pinned to a full Commit SHA; runtime
identity uses signed build provenance, a verified build ID or a verified runtime revision;
and the report preserves alternatives, conflicts, observability gaps and explicit UNKNOWN
codes. It also validates Claim epistemic/approval/validation fields independently and
requires evidence relations to match the declared epistemic state. DERIVED_FROM never
counts as SUPPORTS. A causal assertion requires a controlled reproduction or intervention.
A negative assertion cannot be presented as OBSERVED/EVIDENCE_SUPPORTED when observability
is partial or unknown.

The output states are:
- `READY_FOR_HUMAN_REVIEW`: deterministic evidence-quality checks are satisfied; no truth
  or root-cause decision is made.
- `INCONCLUSIVE`: required evidence, coverage, version identity or checks remain unknown.
- `REJECTED`: malformed provenance, unsupported claims or prohibited inference patterns
  were found.

The report is strict JSON and capped at 4 MiB. Keep customer IDs, production hostnames,
raw log bodies, credentials and unredacted source out of report files and public fixtures.
The evaluator does not access Git, Elasticsearch, databases, identity providers or LLMs.

The current test data is synthetic metadata designed to test guardrail behavior. It must
not be described as a replay or validation of either real incident. End-to-end case
acceptance remains open until independently reviewed, provenance-preserving, redacted
fixtures and trusted runtime-version evidence are supplied.
