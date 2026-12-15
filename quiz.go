package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The tasting quiz: one general knowledge question per beer, shown on the TV after the beer and answered
// out loud. Gemini drafts them from admin, where they can be edited before julafton.

type quizQ struct {
	BeerID      int64    `json:"beerId"`
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Answer      int      `json:"answer"`
	Explanation string   `json:"explanation"`
}

func migrateV4(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TABLE quiz (
		beer_id     INTEGER PRIMARY KEY REFERENCES beers(id) ON DELETE CASCADE,
		question    TEXT NOT NULL,
		options     TEXT NOT NULL,
		answer      INTEGER NOT NULL,
		explanation TEXT NOT NULL DEFAULT '',
		updated     TEXT NOT NULL
	)`)
	if err != nil {
		return err
	}
	return seedQuizFor(ctx, tx)
}

func (s *store) quiz(ctx context.Context) (map[int64]quizQ, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT beer_id, question, options, answer, explanation FROM quiz")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]quizQ{}
	for rows.Next() {
		var q quizQ
		var opts string
		if err := rows.Scan(&q.BeerID, &q.Question, &opts, &q.Answer, &q.Explanation); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(opts), &q.Options); err != nil {
			log.Printf("ogiltig fråga för öl %d ignoreras: %v", q.BeerID, err)
			continue
		}
		out[q.BeerID] = q
	}
	return out, rows.Err()
}

func (s *store) setQuiz(ctx context.Context, q quizQ) error {
	opts, err := json.Marshal(q.Options)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO quiz (beer_id, question, options, answer, explanation, updated) VALUES (?,?,?,?,?,?)
		ON CONFLICT (beer_id) DO UPDATE SET question = excluded.question, options = excluded.options,
		answer = excluded.answer, explanation = excluded.explanation, updated = excluded.updated`,
		q.BeerID, q.Question, string(opts), q.Answer, q.Explanation, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

func (s *store) deleteQuiz(ctx context.Context, beerID int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM quiz WHERE beer_id = ?", beerID)
	return err
}

// clean trims a question and checks it is complete enough to show on the TV.
func (q *quizQ) clean() error {
	q.Question = strings.TrimSpace(q.Question)
	q.Explanation = strings.TrimSpace(q.Explanation)
	opts := make([]string, 0, len(q.Options))
	for _, o := range q.Options {
		if o = strings.TrimSpace(o); o != "" {
			opts = append(opts, o)
		}
	}
	switch {
	case q.Question == "" || utf8.RuneCountInString(q.Question) > 300:
		return errors.New("frågan ska vara 1–300 tecken")
	case len(opts) != len(q.Options) || len(opts) < 2 || len(opts) > 4:
		return errors.New("fyll i 2–4 svarsalternativ")
	case q.Answer < 0 || q.Answer >= len(opts):
		return errors.New("välj vilket alternativ som är rätt")
	case utf8.RuneCountInString(q.Explanation) > 400:
		return errors.New("förklaringen får vara högst 400 tecken")
	}
	for _, o := range opts {
		if utf8.RuneCountInString(o) > 120 {
			return errors.New("ett svarsalternativ får vara högst 120 tecken")
		}
	}
	q.Options = opts
	return nil
}

// shuffle mixes the options, since models like to put the right answer first.
func (q *quizQ) shuffle() {
	right := q.Options[q.Answer]
	rand.Shuffle(len(q.Options), func(i, j int) { q.Options[i], q.Options[j] = q.Options[j], q.Options[i] })
	for i, o := range q.Options {
		if o == right {
			q.Answer = i
		}
	}
}

const quizSystem = `Du skriver allmänbildningsfrågor på svenska till en familjs ölprovning på julafton. Familjen har druckit en öl om dagen ur en adventskalender, och på tv:n visas en fråga efter varje öl. Svaren ges högt i rummet.

Skriv exakt en fråga per öl i datan. Frågan ska utgå från ölet: dess stil, land, region, stad, bryggeri, råvaror eller ölhistoria, gärna med en utvikning till allmänbildning (geografi, historia, språk, mat, kultur). Exempel: en tysk weissbier kan ge en fråga om Bayern, en belgisk trappist om munkordnar.

- Lagom svåra: en vuxen ska kunna klura ut svaret, och det ska vara roligt att gissa. Familjevänligt.
- Fråga inte om exakt samma sak som står i ölets beskrivning eller "visste du att"-faktan, den har de just läst på tv:n.
- Frågorna ska vara sakligt korrekta. Är du osäker på ett faktum, välj ett annat.
- 4 svarsalternativ, ett rätt och tre trovärdiga fel. answer är index (0–3) för det rätta.
- Frågan högst 200 tecken, varje alternativ högst 60 tecken.
- explanation: 1–2 meningar som berättar svaret och något kul om det.
- door är luckans nummer från datan.`

var quizSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"questions": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"door":        map[string]any{"type": "integer"},
					"question":    map[string]any{"type": "string"},
					"options":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"answer":      map[string]any{"type": "integer"},
					"explanation": map[string]any{"type": "string"},
				},
				"required": []string{"door", "question", "options", "answer", "explanation"},
			},
		},
	},
	"required": []string{"questions"},
}

var quizMu sync.Mutex

// generateQuiz has Gemini write questions for the beers in doors that have none yet, and returns how many it saved.
func generateQuiz(ctx context.Context) (int, error) {
	if gemini.key == "" {
		return 0, errors.New("GEMINI_API_KEY är inte satt")
	}
	if !quizMu.TryLock() {
		return 0, errors.New("frågor skapas redan, vänta en stund")
	}
	defer quizMu.Unlock()

	doors, err := db.doors(ctx)
	if err != nil {
		return 0, err
	}
	have, err := db.quiz(ctx)
	if err != nil {
		return 0, err
	}
	type beer struct {
		Door        int     `json:"door"`
		Name        string  `json:"name"`
		Style       string  `json:"style"`
		Country     string  `json:"country"`
		ABV         float64 `json:"abv"`
		Description string  `json:"description,omitempty"`
		Fact        string  `json:"fact,omitempty"`
	}
	var want []beer
	beerAt := map[int]int64{}
	for i, d := range doors {
		if d == nil {
			continue
		}
		if _, ok := have[d.ID]; ok {
			continue
		}
		want = append(want, beer{Door: i + 1, Name: d.Name, Style: d.Style, Country: d.Country, ABV: d.ABV, Description: d.Text, Fact: d.Fact})
		beerAt[i+1] = d.ID
	}
	if len(want) == 0 {
		return 0, errors.New("alla öl i luckorna har redan en fråga")
	}
	data, err := json.MarshalIndent(map[string]any{"beers": want}, "", " ")
	if err != nil {
		return 0, err
	}
	text, err := gemini.interact(ctx, quizSystem, "Skriv en fråga till varje öl.\n\n"+string(data), quizSchema)
	if err != nil {
		return 0, err
	}
	var out struct {
		Questions []struct {
			Door int `json:"door"`
			quizQ
		} `json:"questions"`
	}
	if err := json.Unmarshal([]byte(stripFence(text)), &out); err != nil {
		return 0, fmt.Errorf("Gemini svarade inte med giltig JSON: %w", err)
	}
	saved := 0
	for _, g := range out.Questions {
		id, ok := beerAt[g.Door]
		if !ok {
			continue
		}
		q := g.quizQ
		q.BeerID = id
		if err := q.clean(); err != nil {
			log.Printf("frågesport: hoppar över fråga till lucka %d: %v", g.Door, err)
			continue
		}
		q.shuffle()
		if err := db.setQuiz(ctx, q); err != nil {
			return saved, err
		}
		delete(beerAt, g.Door)
		saved++
	}
	if saved == 0 {
		return 0, errors.New("Gemini gav inga användbara frågor, försök igen")
	}
	return saved, nil
}

func registerQuizAdmin(mux *http.ServeMux, guard func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("POST /api/admin/quiz/generate", guard(func(w http.ResponseWriter, r *http.Request) {
		if _, err := generateQuiz(r.Context()); err != nil {
			log.Printf("frågesport: %v", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("PUT /api/admin/quiz/{id}", guard(func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		var q quizQ
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&q); err != nil {
			http.Error(w, "ogiltig data", http.StatusBadRequest)
			return
		}
		q.BeerID = id
		if err := q.clean(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := db.setQuiz(r.Context(), q); err != nil {
			// The foreign key fails when the beer is gone.
			http.Error(w, "ölet finns inte", http.StatusNotFound)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("DELETE /api/admin/quiz/{id}", guard(func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if err := db.deleteQuiz(r.Context(), id); err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))
}
