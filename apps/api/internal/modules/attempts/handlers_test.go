package attempts

import (
	"encoding/json"
	"testing"
	"time"
)

func TestEffectiveDeadlineUsesEarlierLimit(t *testing.T) {
	start := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	examEnd := start.Add(40 * time.Minute)
	if got := effectiveDeadline(start, 60, examEnd); !got.Equal(examEnd) {
		t.Fatalf("expected exam end, got %v", got)
	}
	if got := effectiveDeadline(start, 30, examEnd); !got.Equal(start.Add(30 * time.Minute)) {
		t.Fatalf("expected duration deadline, got %v", got)
	}
}

func TestAnswerValidation(t *testing.T) {
	choices := []string{"0f8fad5b-d9cb-469f-a165-70867728950e"}
	if !validAnswer("single_choice", json.RawMessage(`{"option_id":"0f8fad5b-d9cb-469f-a165-70867728950e"}`), choices) {
		t.Fatal("valid option answer rejected")
	}
	if validAnswer("single_choice", json.RawMessage(`{"option_id":"other"}`), choices) {
		t.Fatal("unassigned option accepted")
	}
	if !validAnswer("essay", json.RawMessage(`{"text":"jawaban"}`), nil) {
		t.Fatal("valid essay rejected")
	}
	if validAnswer("essay", json.RawMessage(`{"answer":"jawaban"}`), nil) {
		t.Fatal("unknown essay shape accepted")
	}
}
