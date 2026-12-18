package investigationevent

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func makeEvent(t *testing.T, seq int64, previous string, payload string) Event {
	t.Helper()
	e, err := New("investigation-1", seq, EventStatusChanged, ActorSystem, "test",
		time.Date(2026, 12, 18, 10, 0, int(seq), 0, time.UTC), "", "", json.RawMessage(payload), previous)
	if err != nil { t.Fatal(err) }
	return e
}

func TestHashIsDeterministicForEquivalentJSON(t *testing.T) {
	a := makeEvent(t, 1, "", `{"b":2,"a":1}`)
	b := makeEvent(t, 1, "", `{"a":1,"b":2}`)
	if a.EventHash != b.EventHash { t.Fatalf("equivalent JSON should hash identically: %s != %s", a.EventHash, b.EventHash) }
}

func TestVerifyAcceptsCompleteChain(t *testing.T) {
	first := makeEvent(t, 1, "", `{"status":"CREATED"}`)
	second := makeEvent(t, 2, first.EventHash, `{"from":"CREATED","to":"TRIAGING"}`)
	if err := Verify([]Event{first, second}); err != nil { t.Fatalf("valid chain rejected: %v", err) }
}

func TestVerifyRejectsPayloadMutation(t *testing.T) {
	first := makeEvent(t, 1, "", `{"status":"CREATED"}`)
	first.Payload = json.RawMessage(`{"status":"COMPLETED"}`)
	if err := Verify([]Event{first}); !errors.Is(err, ErrBrokenChain) { t.Fatalf("expected broken chain, got %v", err) }
}

func TestVerifyRejectsSequenceGapAndBrokenLink(t *testing.T) {
	first := makeEvent(t, 1, "", `{}`)
	second := makeEvent(t, 3, first.EventHash, `{}`)
	if err := Verify([]Event{first, second}); !errors.Is(err, ErrBrokenChain) { t.Fatalf("expected sequence gap rejection, got %v", err) }
}

func TestNewRejectsMissingPreviousHash(t *testing.T) {
	_, err := New("investigation-1", 2, EventStatusChanged, ActorSystem, "test", time.Now(), "", "", nil, "")
	if !errors.Is(err, ErrInvalidEvent) { t.Fatalf("expected invalid event, got %v", err) }
}


func TestNewRejectsNonObjectAndTrailingJSON(t *testing.T) {
	for _, payload := range []string{`[]`, `null`, `{"a":1} {"b":2}`} {
		_, err := New("investigation-1", 1, EventStatusChanged, ActorSystem, "test",
			time.Now().UTC(), "", "", json.RawMessage(payload), "")
		if !errors.Is(err, ErrInvalidEvent) {
			t.Fatalf("expected invalid event for payload %q, got %v", payload, err)
		}
	}
}
