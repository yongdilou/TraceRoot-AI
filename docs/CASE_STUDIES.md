# Historical Golden Cases (Redacted)

These cases define early end-to-end evaluation scenarios. Production identifiers, internal hostnames, credentials and raw customer data must remain in the operator's controlled environment and must not be committed to this public repository.

## Case A — Logistics owner changed on unrelated records

### Observed investigation pattern
A sales-order change triggered a logistics update. An upstream lookup returned no picking-line IDs. The next repository query only added an ID filter when the list was non-empty. With an empty list, the intended restriction could be omitted; a default sort and page size then made an unrelated batch of recent records a candidate set for a downstream owner update.

### Expected system behavior
- Extract a business anchor and relevant event window.
- Reconstruct change event → line lookup → empty ID list → repository query → downstream update.
- Inspect empty-slice behavior and all other filters at a pinned commit.
- Verify sort and pagination defaults.
- Correlate historical batches without assuming they are one event.
- Check actual deployment identity.
- Search for other filters or guards that could disprove the hypothesis.
- Report scope and count only when supported by reproducible query evidence.

### Required UNKNOWN cases
If runtime deployment cannot be mapped to a commit, report VERSION_UNRESOLVED. If logs are sampled or expired, do not infer that an event did not occur.

## Case B — Invoice amount differs from submitted amount

### Observed investigation pattern
The UI amount and persisted amount differed. Logs shared a request correlation identifier. A calculation path included a residual/redistribution branch and mutable pointer data. Historical operations showed a cancel → price change → resubmit sequence, changing the initial interpretation of the business timeline.

### Expected system behavior
- Normalize monetary minor units and display units explicitly.
- Reconstruct event order using request/business identifiers and timestamps.
- Inspect calculation branches and whether pointers/objects are mutated.
- Use Git history to establish when logic changed.
- Seek alternate causes such as rounding, conversion, retries and later edits.
- Preserve and mark superseded the earlier incorrect hypothesis when new evidence shows the actual sequence.

## Benchmark use
These are smoke tests, not proof of production accuracy. Convert each into redacted, provenance-preserving fixtures plus independently reviewed expected claims, counter-evidence and UNKNOWN conditions.

## Machine-readable evaluation contract

The two case patterns now have machine-readable acceptance manifests under
`backend/internal/goldencase/testdata/`. The offline evaluator checks coverage and
provenance requirements but deliberately does not embed customer identifiers or alleged
historical ground truth. Its synthetic tests validate the guardrails only; they do not
reproduce either incident. See [Phase 1 golden-case evaluation](PHASE1_GOLDEN_CASE_EVALUATION.md).
