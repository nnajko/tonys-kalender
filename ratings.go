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
	if day > unlockedDays(now(), calendarYear()) {
		http.Error(w, "luckan är inte öppen än", http.StatusForbidden)
		return
	}

	var in struct {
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

	beerID, err := db.beerIDAtDoor(r.Context(), day)
	if errors.Is(err, errNotFound) {
		http.Error(w, "luckan är tom", http.StatusNotFound)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	rating := Rating{Score: math.Round(in.Score*10) / 10, Comment: comment, Updated: time.Now().UTC()}
	if err := db.setRating(r.Context(), beerID, rating); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, rating)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
