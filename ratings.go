package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const maxCommentRunes = 1000

type Rating struct {
	Score   float64   `json:"score"`
	Comment string    `json:"comment"`
	Updated time.Time `json:"updated"`
}

// ratingStore is keyed by beer product number so ratings follow the beer when doors are reordered.
type ratingStore struct {
	mu   sync.Mutex
	path string
	data map[string]Rating
}

func openRatings(dir string) (*ratingStore, error) {
	s := &ratingStore{path: filepath.Join(dir, "ratings.json"), data: map[string]Rating{}}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	return s, json.Unmarshal(b, &s.data)
}

func (s *ratingStore) get(num string) (Rating, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.data[num]
	return r, ok
}

func (s *ratingStore) saveLocked() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.path, b)
}

func (s *ratingStore) set(num string, r Rating) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[num] = r
	return s.saveLocked()
}

func (s *ratingStore) remove(num string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, num)
	return s.saveLocked()
}

func (s *ratingStore) clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = map[string]Rating{}
	return s.saveLocked()
}

func (s *ratingStore) handlePut(w http.ResponseWriter, r *http.Request) {
	day, err := strconv.Atoi(r.PathValue("day"))
	if err != nil || day < 1 || day > 24 {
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

	rating := Rating{Score: math.Round(in.Score*10) / 10, Comment: comment, Updated: time.Now().UTC()}
	if err := s.set(order.numberForDay(day), rating); err != nil {
		http.Error(w, "kunde inte spara", http.StatusInternalServerError)
		return
	}
	writeJSON(w, rating)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
