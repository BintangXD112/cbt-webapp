package questions

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"

	"cbt-platform/apps/api/internal/modules/auth"
	"cbt-platform/apps/api/internal/platform/csvinput"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

var questionColumns = []string{"question_type", "prompt", "difficulty", "points", "option_a", "option_b", "option_c", "option_d", "correct_option"}

func (h *Handler) importQuestions(w http.ResponseWriter, r *http.Request) {
	bank := chi.URLParam(r, "id")
	p, _ := auth.CurrentPrincipal(r)
	if !h.ownsBank(r, bank, p) {
		fail(w, 404, "Bank soal tidak ditemukan.")
		return
	}
	source, status, err := csvinput.Read(w, r, questionColumns, 100)
	if err != nil {
		fail(w, status, err.Error())
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		fail(w, 500, "Soal tidak dapat diimpor.")
		return
	}
	defer tx.Rollback(r.Context())
	var locked string
	err = tx.QueryRow(r.Context(), `SELECT id::text FROM question_banks WHERE id=$1::uuid AND ($2 OR owner_id=$3::uuid) FOR UPDATE`, bank, canManageAll(p), p.ID).Scan(&locked)
	if err != nil {
		notfound(w, err)
		return
	}
	inputs := make([]questionInput, 0, len(source))
	problems := make([]csvinput.RowError, 0)
	seen := make(map[[2]string]bool)
	for _, row := range source {
		input, prompt, valid := parseQuestionRow(row.Fields)
		key := [2]string{input.Type, prompt}
		message := ""
		switch {
		case !valid:
			message = "Jenis soal, teks, poin, tingkat kesulitan atau pilihan tidak valid."
		case seen[key]:
			message = "Soal duplikat dalam CSV."
		default:
			var exists bool
			err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM questions WHERE bank_id=$1::uuid AND question_type=$2 AND btrim(content->>'text')=$3)`, bank, input.Type, prompt).Scan(&exists)
			if err != nil {
				fail(w, 500, "Duplikat soal tidak dapat diperiksa.")
				return
			}
			if exists {
				message = "Soal sudah ada dalam bank ini."
			}
		}
		seen[key] = true
		if message != "" {
			problems = append(problems, csvinput.RowError{Line: row.Line, Message: message})
		}
		inputs = append(inputs, input)
	}
	if len(problems) > 0 {
		write(w, 422, map[string]any{"errors": problems})
		return
	}
	if r.URL.Query().Get("dry_run") == "true" {
		success(w, map[string]int{"validated": len(inputs)})
		return
	}
	for _, input := range inputs {
		id, err := insertQuestion(r, tx, bank, input)
		if err == nil {
			err = auditTx(r, tx, p.ID, "question.imported", "question", id)
		}
		if err != nil {
			fail(w, 500, "Soal tidak dapat diimpor.")
			return
		}
	}
	if tx.Commit(r.Context()) != nil {
		fail(w, 500, "Soal tidak dapat diimpor.")
		return
	}
	successStatus(w, 201, map[string]int{"imported": len(inputs)})
}

func parseQuestionRow(fields []string) (questionInput, string, bool) {
	kind, prompt, difficulty := strings.TrimSpace(fields[0]), strings.TrimSpace(fields[1]), strings.TrimSpace(fields[2])
	pointsText := strings.TrimSpace(fields[3])
	points, err := strconv.ParseFloat(pointsText, 64)
	input := questionInput{Type: kind, Content: textContent(prompt), Difficulty: difficulty, Points: points}
	fraction := strings.SplitN(pointsText, ".", 2)
	if err != nil || math.IsNaN(points) || math.IsInf(points, 0) || strings.ContainsAny(pointsText, "eEpPxX_") ||
		(len(fraction) == 2 && len(fraction[1]) > 2) || prompt == "" || len(prompt) > 4000 {
		return input, prompt, false
	}
	correct := strings.ToUpper(strings.TrimSpace(fields[8]))
	seen := make(map[string]bool)
	for i, raw := range fields[4:8] {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if len(value) > 1000 || seen[value] {
			return input, prompt, false
		}
		seen[value] = true
		input.Options = append(input.Options, optionInput{Content: textContent(value), Correct: correct == string(rune('A'+i)), Position: i + 1})
	}
	return input, prompt, validQuestion(input) && (kind != "essay" || correct == "")
}

func textContent(value string) json.RawMessage {
	data, _ := json.Marshal(map[string]string{"text": value})
	return data
}

func insertQuestion(r *http.Request, tx pgx.Tx, bank string, input questionInput) (string, error) {
	var id string
	err := tx.QueryRow(r.Context(), `INSERT INTO questions(bank_id,question_type,content,difficulty,points) VALUES($1::uuid,$2,$3::jsonb,$4,$5) RETURNING id::text`, bank, input.Type, input.Content, input.Difficulty, input.Points).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, insertOptions(r, tx, id, input.Options)
}
