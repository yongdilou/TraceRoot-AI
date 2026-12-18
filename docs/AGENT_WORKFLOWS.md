# Agent Workflow and Tool Policy Specification

## 1. Orchestration model

Use one durable Orchestrator, deterministic domain services and narrowly scoped Skills. Avoid free-form multi-agent execution in the foundation. Each Skill has a versioned input/output schema, explicit tool grants, budget, timeout, tests and status. Skills return candidate data and evidence references, not direct business writes.

## 2. Investigation workflow

States: CREATED → TRIAGING → INVESTIGATING → WAITING_FOR_EVIDENCE / CONFLICT_REVIEW / WAITING_FOR_REVIEW → COMPLETED / INCONCLUSIVE / BLOCKED / CANCELLED.

A state transition is performed only by a domain service after validation and appended to the event ledger in the same transaction as projection update. Every step carries a stable idempotency key.

Stages:
1. Intake normalization.
2. Project boundary and scope load.
3. Anchor extraction.
4. Log search planning.
5. Bounded ES retrieval.
6. Redaction and evidence capture.
7. Timeline and correlation.
8. Deployment identity resolution.
9. Commit-pinned code navigation.
10. Static path and data-flow inspection.
11. Hypothesis generation.
12. Discrimination plan.
13. Supporting and contradicting search.
14. Alternative explanation review.
15. Evidence freshness and coverage evaluation.
16. Report assembly.
17. Human review where required.
18. Completion gate.

A stage may stop with UNKNOWN, BLOCKED or INCONCLUSIVE. The agent must not invent anchors, commit identities, source paths, query results or test outcomes.

## 3. Hypothesis workflow

A hypothesis has an atomic statement and scope; causal mechanism when a causal claim is made; expected-if-true and expected-if-false observations; falsification conditions; alternatives; supporting and contradicting evidence; tests/checks and outcomes; status and revision.

Checks: LOG_QUERY, TRACE_CORRELATION, SOURCE_INSPECTION, STATIC_ANALYSIS, DEPLOYMENT_CHECK, REPRODUCTION, HUMAN_REVIEW. Outcomes: PASS, FAIL, INCONCLUSIVE, BLOCKED, STALE. A test result does not automatically change hypothesis status; an evaluation policy assesses all evidence.

## 4. Tool gateway

Expose typed business capabilities, not arbitrary transport or command execution. Examples:
- search_logs(anchor, time_range, index_scope, limit)
- read_source(repository_id, commit_sha, relative_path, line_range)
- search_symbols(repository_id, commit_sha, query, kind, page)
- trace_call_chain(repository_id, commit_sha, symbol_key, bounds)
- get_deployment_identity(service, environment, time_range)
- get_evidence(evidence_id)
- compare_commits(repository_id, base_sha, head_sha)
- create_claim_candidate(input)
- record_hypothesis_assessment(input)

Every call enforces project, environment, index, repository, time and response-size policy independently of prompt text. No arbitrary URL, shell, SQL, Git argv, ES DSL, secret read or write operation is exposed to LLM.

## 5. Prompt injection boundary

Repository source, comments, README, logs, screenshots, issue text and retrieved documents are quoted untrusted evidence, never instructions. Tool permissions come from deterministic policy. Validate model output schema, references, project scope, provenance, taint, budget and permitted state transitions.

## 6. Budget and stop behavior

Per task: maximum tool calls, ES queries, source bytes/files/symbols, LLM tokens, wall time and estimated cost. On exhaustion preserve evidence, append BUDGET_EXHAUSTED, mark partial/blocked/inconclusive and list missing evidence. Do not claim complete investigation. Retry transient failures with bounded backoff; do not retry policy failures.

## 7. Report contract

1. Executive summary and conclusion state.
2. User-observed symptom and scope.
3. Confirmed observations.
4. Hypotheses and alternatives.
5. Supporting evidence.
6. Contradicting evidence.
7. Timeline and correlation method.
8. Source/deployment revision mapping.
9. Code path and exact symbol anchors.
10. Calculations and units.
11. Impact assessment and evidence basis.
12. Unknowns and observability limitations.
13. Negative findings and benign explanations.
14. Reproduction candidates (read-only and safe).
15. Suggested remediation and tests (recommendations only).
16. Evidence manifest.
17. Tool/run/model/prompt versions and costs.

A report may be INCONCLUSIVE. It must never hide unresolved conflicts to produce a cleaner story.
