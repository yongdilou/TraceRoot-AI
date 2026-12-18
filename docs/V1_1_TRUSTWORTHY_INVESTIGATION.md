# V1.1 Trustworthy Investigation — Design Note

## Scope

This increment closes three gaps in the V1 foundation without introducing autonomous write access or changing the existing API:

1. An append-only investigation event ledger records the actor, operation, time, correlation, and previous-event hash for each meaningful transition.
2. A hypothesis/evidence relation makes SUPPORTS, CONTRADICTS, QUALIFIES, CONTEXTUALIZES, and DERIVED_FROM explicit.
3. A hypothesis test record captures a discriminating check, its expected observations, and PASS / FAIL / INCONCLUSIVE / BLOCKED / STALE outcomes.

The SQL migration is additive. Existing `investigation_steps`, `hypotheses`, `claim_evidence`, and `audit_events` remain intact.

## Non-negotiable semantics

- A relation is an assessment, not an assertion that the hypothesis is true.
- A test result does not automatically promote or refute a hypothesis.
- INCONCLUSIVE and BLOCKED are valid terminal outcomes for an individual test.
- Approval does not remove taint or upgrade source authority.
- Event history is append-only. Corrections are new events, never edits to prior events.
- Hash chaining is tamper-evidence, not a digital signature and not protection against a privileged database administrator rewriting the whole chain.
- The caller must canonicalize the event envelope, lock the investigation row, allocate the next sequence number, calculate the hash, insert the event, and update the current projection in one database transaction.
- Never include raw credentials, unredacted logs, or unrestricted source text in event payloads. Store evidence IDs and content hashes instead.

## Event hash envelope

Canonical JSON fields, in fixed key order:

`investigation_id, sequence_no, event_type, actor_type, actor_id, occurred_at, request_id, correlation_id, payload, previous_event_hash`

Hash the UTF-8 canonical representation with SHA-256. The first event has a null previous hash. The event hash field itself is excluded from the envelope.

## Investigation completion gate

An investigation may be marked COMPLETED only when:
- the report identifies its claims and linked evidence;
- every material hypothesis has a status and at least one recorded assessment;
- contradictory evidence and unresolved conflicts are disclosed;
- evidence freshness and source/deployment version limitations are stated;
- the reviewer decision is recorded where policy requires review.

Otherwise use INCONCLUSIVE or BLOCKED. Do not force a single root cause when the evidence does not discriminate between alternatives.

## Safe implementation sequence

1. Apply migration 007 and add repository tests for FK, unique sequence, relation allowlists, and event hash format.
2. Implement an event append repository method using a transaction and SELECT ... FOR UPDATE on investigations.
3. Add event-list read API with bounded pagination. Do not expose event payload fields that could contain sensitive information.
4. Add hypothesis evidence attach/list APIs, validating that hypothesis, evidence, and investigation belong to the same project.
5. Add hypothesis test create/complete APIs. Require explicit actor and method metadata.
6. Add deterministic tests proving append sequence serialization, hash-chain verification, event immutability, and cross-project rejection.
7. Only then wire an orchestrator to emit events. Agent tool output must be treated as untrusted evidence, never as executable instructions.

## Required tests

- Sequence numbers are strictly increasing per investigation under concurrent writers.
- Two concurrent appends cannot point to the same previous event hash.
- Hash verification detects payload, ordering, and previous-hash mutation.
- A hypothesis can have both supporting and contradicting evidence.
- A test may return INCONCLUSIVE or BLOCKED without changing hypothesis status.
- Expired, stale, unavailable, or invalidated evidence remains visible and cannot silently support a current conclusion.
- Evidence and hypothesis IDs from different projects cannot be linked.
- Raw secrets and arbitrary source content are excluded from event payloads.
- Replaying the event stream reconstructs the current investigation status projection.

## Out of scope

This migration does not implement an LLM agent, confidence scoring, causal inference, automatic root-cause claims, authentication, per-project authorization, or production compliance certification. Those require separate designs and tests.
