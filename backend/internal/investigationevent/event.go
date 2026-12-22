package investigationevent

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

type ActorType string
type EventType string

const (
	ActorHuman     ActorType = "HUMAN"
	ActorAgent     ActorType = "AGENT"
	ActorSystem    ActorType = "SYSTEM"
	ActorConnector ActorType = "CONNECTOR"
	ActorAnonymous ActorType = "ANONYMOUS"
	ActorAuthenticatedPrincipal ActorType = "AUTHENTICATED_PRINCIPAL"
)

const (
	EventInvestigationCreated  EventType = "INVESTIGATION_CREATED"
	EventStatusChanged         EventType = "STATUS_CHANGED"
	EventHypothesisCreated     EventType = "HYPOTHESIS_CREATED"
	EventHypothesisStatus      EventType = "HYPOTHESIS_STATUS_CHANGED"
	EventEvidenceAttached      EventType = "EVIDENCE_ATTACHED"
	EventEvidenceInvalidated   EventType = "EVIDENCE_INVALIDATED"
	EventEvidenceLifecycleChanged EventType = "EVIDENCE_LIFECYCLE_CHANGED"
	EventConflictOpened        EventType = "CONFLICT_OPENED"
	EventConflictResolved      EventType = "CONFLICT_RESOLVED"
	EventReviewRequested       EventType = "REVIEW_REQUESTED"
	EventReviewDecided         EventType = "REVIEW_DECIDED"
	EventInvestigationComplete EventType = "INVESTIGATION_COMPLETED"
	EventInvestigationUnknown  EventType = "INVESTIGATION_INCONCLUSIVE"
	EventInvestigationBlocked  EventType = "INVESTIGATION_BLOCKED"
	EventInvestigationRunStarted EventType = "INVESTIGATION_RUN_STARTED"
	EventInvestigationRunInconclusive EventType = "INVESTIGATION_RUN_INCONCLUSIVE"
	EventInvestigationRunBlocked EventType = "INVESTIGATION_RUN_BLOCKED"
	EventToolStepSucceeded EventType = "TOOL_STEP_SUCCEEDED"
	EventToolStepSkipped EventType = "TOOL_STEP_SKIPPED"
	EventToolStepBlocked EventType = "TOOL_STEP_BLOCKED"
	EventToolStepFailed EventType = "TOOL_STEP_FAILED"
	EventToolStepTimedOut EventType = "TOOL_STEP_TIMED_OUT"
	EventHypothesisTestCreated EventType = "HYPOTHESIS_TEST_CREATED"
	EventHypothesisTestResultRecorded EventType = "HYPOTHESIS_TEST_RESULT_RECORDED"
	EventHypothesisTestEvidenceAttached EventType = "HYPOTHESIS_TEST_EVIDENCE_ATTACHED"
	EventGoldenCaseCheckAssessed EventType = "GOLDEN_CASE_CHECK_ASSESSED"
	EventGoldenCaseEvaluationSnapshotted EventType = "GOLDEN_CASE_EVALUATION_SNAPSHOTTED"
	EventGoldenCaseSnapshotReevaluated EventType = "GOLDEN_CASE_SNAPSHOT_REEVALUATED"
)

var (
	ErrInvalidEvent = errors.New("invalid investigation event")
	ErrBrokenChain  = errors.New("investigation event hash chain is invalid")
)

type Event struct {
	ID               string          `json:"id"`
	InvestigationID  string          `json:"investigation_id"`
	SequenceNo       int64           `json:"sequence_no"`
	EventType        EventType       `json:"event_type"`
	ActorType        ActorType       `json:"actor_type"`
	ActorID          string          `json:"actor_id"`
	OccurredAt       time.Time       `json:"occurred_at"`
	RequestID        string          `json:"request_id,omitempty"`
	CorrelationID    string          `json:"correlation_id,omitempty"`
	Payload          json.RawMessage `json:"payload"`
	PreviousEventHash string         `json:"previous_event_hash,omitempty"`
	EventHash        string          `json:"event_hash"`
}

type Page struct {
	Items      []Event `json:"items"`
	After      int64   `json:"after"`
	NextAfter  int64   `json:"next_after,omitempty"`
	HasMore    bool    `json:"has_more"`
}

type envelope struct {
	InvestigationID string          `json:"investigation_id"`
	SequenceNo      int64           `json:"sequence_no"`
	EventType       EventType       `json:"event_type"`
	ActorType       ActorType       `json:"actor_type"`
	ActorID         string          `json:"actor_id"`
	OccurredAt      string          `json:"occurred_at"`
	RequestID       string          `json:"request_id"`
	CorrelationID   string          `json:"correlation_id"`
	Payload         json.RawMessage `json:"payload"`
	PreviousHash    string          `json:"previous_event_hash"`
}

// New creates an event with a canonical JSON payload and a deterministic SHA-256 hash.
// The hash is tamper-evident metadata, not a digital signature.
func New(investigationID string, sequence int64, kind EventType, actor ActorType, actorID string,
	occurredAt time.Time, requestID, correlationID string, payload json.RawMessage, previousHash string) (Event, error) {
	e := Event{
		InvestigationID: investigationID,
		SequenceNo: sequence,
		EventType: kind,
		ActorType: actor,
		ActorID: actorID,
		OccurredAt: occurredAt.UTC(),
		RequestID: requestID,
		CorrelationID: correlationID,
		Payload: payload,
		PreviousEventHash: previousHash,
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = time.Now().UTC()
	}
	canonical, err := canonicalizePayload(e.Payload)
	if err != nil {
		return Event{}, fmt.Errorf("%w: payload: %v", ErrInvalidEvent, err)
	}
	e.Payload = canonical
	if err := validate(e); err != nil {
		return Event{}, err
	}
	e.EventHash, err = Hash(e)
	if err != nil {
		return Event{}, err
	}
	return e, nil
}

// Hash computes the event hash over an explicit, version-stable envelope.
// Struct field order and UTC RFC3339Nano timestamps are part of the v1 format.
func Hash(e Event) (string, error) {
	if err := validate(e); err != nil {
		return "", err
	}
	payload, err := canonicalizePayload(e.Payload)
	if err != nil {
		return "", fmt.Errorf("%w: payload: %v", ErrInvalidEvent, err)
	}
	raw, err := json.Marshal(envelope{
		InvestigationID: e.InvestigationID,
		SequenceNo: e.SequenceNo,
		EventType: e.EventType,
		ActorType: e.ActorType,
		ActorID: e.ActorID,
		OccurredAt: e.OccurredAt.UTC().Format(time.RFC3339Nano),
		RequestID: e.RequestID,
		CorrelationID: e.CorrelationID,
		Payload: payload,
		PreviousHash: e.PreviousEventHash,
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// Verify validates sequence continuity, previous hashes and each event digest.
// It expects a complete stream starting at sequence 1.
func Verify(events []Event) error {
	previous := ""
	for i, e := range events {
		expectedSequence := int64(i + 1)
		if e.SequenceNo != expectedSequence || e.PreviousEventHash != previous {
			return fmt.Errorf("%w: sequence %d", ErrBrokenChain, e.SequenceNo)
		}
		expected, err := Hash(e)
		if err != nil || !bytes.Equal([]byte(expected), []byte(e.EventHash)) {
			return fmt.Errorf("%w: digest at sequence %d", ErrBrokenChain, e.SequenceNo)
		}
		previous = e.EventHash
	}
	return nil
}

func validate(e Event) error {
	if e.InvestigationID == "" || e.SequenceNo < 1 || !validEventType(e.EventType) || !validActor(e.ActorType) {
		return ErrInvalidEvent
	}
	if e.OccurredAt.IsZero() {
		return fmt.Errorf("%w: occurred_at is required", ErrInvalidEvent)
	}
	if e.SequenceNo == 1 && e.PreviousEventHash != "" {
		return fmt.Errorf("%w: first event cannot have a previous hash", ErrInvalidEvent)
	}
	if e.SequenceNo > 1 && !validHash(e.PreviousEventHash) {
		return fmt.Errorf("%w: previous hash must be a SHA-256 hex digest", ErrInvalidEvent)
	}
	if len(e.EventHash) != 0 && !validHash(e.EventHash) {
		return fmt.Errorf("%w: event hash must be a SHA-256 hex digest", ErrInvalidEvent)
	}
	return nil
}

func validEventType(v EventType) bool {
	switch v {
	case EventInvestigationCreated, EventStatusChanged, EventHypothesisCreated, EventHypothesisStatus,
		EventEvidenceAttached, EventEvidenceInvalidated, EventEvidenceLifecycleChanged, EventConflictOpened, EventConflictResolved,
		EventReviewRequested, EventReviewDecided, EventInvestigationComplete, EventInvestigationUnknown,
		EventInvestigationBlocked, EventInvestigationRunStarted, EventInvestigationRunInconclusive,
		EventInvestigationRunBlocked, EventToolStepSucceeded, EventToolStepSkipped, EventToolStepBlocked,
		EventToolStepFailed, EventToolStepTimedOut, EventHypothesisTestCreated,
		EventHypothesisTestResultRecorded, EventHypothesisTestEvidenceAttached, EventGoldenCaseCheckAssessed,
		EventGoldenCaseEvaluationSnapshotted, EventGoldenCaseSnapshotReevaluated:
		return true
	default:
		return false
	}
}

func validActor(v ActorType) bool {
	switch v {
	case ActorHuman, ActorAgent, ActorSystem, ActorConnector, ActorAnonymous, ActorAuthenticatedPrincipal:
		return true
	default:
		return false
	}
}

func validHash(v string) bool {
	if len(v) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(v)
	return err == nil
}

func canonicalizePayload(raw json.RawMessage) (json.RawMessage, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return json.RawMessage("{}"), nil
	}
	var value map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if value == nil {
		return nil, errors.New("event payload must be a JSON object")
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("multiple JSON values are not allowed")
		}
		return nil, err
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical, nil
}
