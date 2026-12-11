package exams

import (
	"testing"
	"time"
)

func TestExamInputValidation(t *testing.T) {
	start := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	end := start.Add(90 * time.Minute)
	in := examInput{SubjectID: "0f8fad5b-d9cb-469f-a165-70867728950e", Title: "Matematika", StartsAt: &start, EndsAt: &end, DurationMinutes: 60, MaxAttempts: 1, ResultVisibility: "after_publish"}
	if !valid(in) {
		t.Fatal("valid exam config rejected")
	}
	in.EndsAt = &start
	if valid(in) {
		t.Fatal("end equal to start accepted")
	}
	in.EndsAt = &end
	in.DurationMinutes = 601
	if valid(in) {
		t.Fatal("excessive duration accepted")
	}
}
