package main

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxCommentRunes = 1000

func handlePutRating(w http.ResponseWriter, r *http.Request) {
	day, err := strconv.Atoi(r.PathValue("day"))
	if err != nil || day < 1 || day > doorCount {
		http.Error(w, "ogiltig lucka", http.StatusBadRequest)
		return
	}
	if t, _ := today(r); day > unlockedDays(t, calendarYear()) {
		http.Error(w, "luckan är inte öppen än", http.StatusForbidden)
		return
	}

	var in struct {
		Taster  int64   `json:"taster"`
		Score   float64 `json:"score"`
		Comment string  `json:"comment"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "ogiltig data", http.StatusBadRequest)
		return
	}
	if math.IsNaN(in.Score) || in.Score < 0 || in.Score > 5 {
		http.Error(w, "betyget ska vara mellan 0.0 och 5.0", http.StatusBadRequest)
		return
	}
	comment := strings.TrimSpace(in.Comment)
	if utf8.RuneCountInString(comment) > maxCommentRunes {
		http.Error(w, "kommentaren är för lång", http.StatusBadRequest)
		return
	}

	if ok, err := db.tasterExists(r.Context(), in.Taster); err != nil {
		serverError(w, err)
		return
	} else if !ok {
		http.Error(w, "välj vem som betygsätter", http.StatusBadRequest)
		return
	}

	beerID, err := db.beerIDAtDoor(r.Context(), day)
	if errors.Is(err, errNotFound) {
		http.Error(w, "luckan är tom", http.StatusNotFound)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	rating := Rating{TasterID: in.Taster, Score: math.Round(in.Score*10) / 10, Comment: comment, Updated: time.Now().UTC()}
	if err := db.setRating(r.Context(), beerID, rating); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, rating)
}

const maxTasters = 30

// tasterName collapses whitespace and checks the length of a person's name.
func tasterName(s string) (string, error) {
	name := strings.Join(strings.Fields(s), " ")
	if name == "" || utf8.RuneCountInString(name) > 30 {
		return "", errors.New("namnet ska vara 1–30 tecken")
	}
	return name, nil
}

func handleCreateTaster(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
		http.Error(w, "ogiltig data", http.StatusBadRequest)
		return
	}
	name, err := tasterName(in.Name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	list, err := db.tasters(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	if len(list) >= maxTasters {
		http.Error(w, "det får inte vara fler än 30 personer", http.StatusBadRequest)
		return
	}
	t, err := db.createTaster(r.Context(), name)
	if err != nil && !errors.Is(err, errTasterExists) {
		serverError(w, err)
		return
	}
	// An existing name is not an error: picking "Anna" twice should just select Anna.
	writeJSON(w, t)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
