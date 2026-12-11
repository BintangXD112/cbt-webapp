package questions

import (
	"encoding/json"
	"testing"
)

func TestQuestionValidation(t *testing.T) {
	content := json.RawMessage(`{"text":"Berapa hasil 2 + 2?"}`)
	valid := questionInput{Type: "single_choice", Content: content, Difficulty: "easy", Points: 2, Options: []optionInput{{Content: json.RawMessage(`{"text":"4"}`), Correct: true, Position: 1}, {Content: json.RawMessage(`{"text":"5"}`), Position: 2}}}
	if !validQuestion(valid) {
		t.Fatal("valid single choice rejected")
	}
	valid.Options[1].Correct = true
	if validQuestion(valid) {
		t.Fatal("multiple correct choices accepted")
	}
	essay := questionInput{Type: "essay", Content: content, Difficulty: "medium", Points: 5}
	if !validQuestion(essay) {
		t.Fatal("valid essay rejected")
	}
	essay.Options = valid.Options
	if validQuestion(essay) {
		t.Fatal("essay with options accepted")
	}
}
