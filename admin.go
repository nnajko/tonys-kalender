package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

//go:embed admin.html
var adminPage []byte

func adminState(w http.ResponseWriter, r *http.Request) {
	beers, err := db.beers(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	if beers == nil {
		beers = []beerRow{}
	}
	fake := ""
	if t := fakeToday.Load(); t != nil {
		fake = t.Format("2006-01-02")
	}
	tasters, err := db.tasters(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	reset, err := db.setting(r.Context(), clientResetKey)
	if err != nil {
		serverError(w, err)
		return
	}
	timing, err := lyricsTiming(r.Context(), "")
	if err != nil {
		serverError(w, err)
		return
	}
	timingBarn, err := lyricsTiming(r.Context(), "barn")
	if err != nil {
		serverError(w, err)
		return
	}
	profile, err := db.profile(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	doors, err := db.doors(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	quiz, err := db.quiz(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	quizList := make([]quizQ, 0, len(quiz))
	for _, q := range quiz {
		quizList = append(quizList, q)
	}
	unrated := unratedDoors(doors)
	if unrated == nil {
		unrated = []int{}
	}
	t, _ := today(r)
	writeJSON(w, map[string]any{
		"quiz":             quizList,
		"profile":          profile,
		"profileUnrated":   unrated,
		"geminiReady":      gemini.key != "",
		"geminiModel":      gemini.model,
		"lyricsTiming":     timing,
		"lyricsTimingBarn": timingBarn,
		"clientReset":      reset,
		"tasters":          tasters,
		"beers":            beers,
		"unlocked":         unlockedDays(t, calendarYear()),
		"today":            t.Format("2006-01-02"),
		"realToday":        time.Now().In(stockholm).Format("2006-01-02"),
		"fakeToday":        fake,
		"year":             calendarYear(),
	})
}

var (
	colorRe  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	numberRe = regexp.MustCompile(`^[0-9]{0,12}$`)
)

func decodeBeer(r *http.Request) (Beer, error) {
	var b Beer
	if r.Header.Get("Content-Type") != "application/json" {
		return b, errors.New("fel innehållstyp")
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 16<<10)).Decode(&b); err != nil {
		return b, errors.New("ogiltig data")
	}
	trim := func(s *string) { *s = strings.TrimSpace(*s) }
	for _, s := range []*string{&b.Number, &b.Name, &b.Style, &b.Country, &b.Color, &b.Text, &b.Fact} {
		trim(s)
	}
	b.Color = strings.ToLower(b.Color)
	switch {
	case b.Name == "":
		return b, errors.New("namn saknas")
	case utf8.RuneCountInString(b.Name) > 100:
		return b, errors.New("namnet är för långt")
	case utf8.RuneCountInString(b.Style) > 60 || utf8.RuneCountInString(b.Country) > 40:
		return b, errors.New("stil eller land är för långt")
	case !numberRe.MatchString(b.Number):
		return b, errors.New("artikelnumret får bara innehålla siffror")
	case !colorRe.MatchString(b.Color):
		return b, errors.New("färgen ska vara på formen #rrggbb")
	case math.IsNaN(b.ABV) || b.ABV < 0 || b.ABV > 70:
		return b, errors.New("alkoholhalten ska vara mellan 0 och 70 %")
	case math.IsNaN(b.Cl) || b.Cl < 0 || b.Cl > 300:
		return b, errors.New("volymen ska vara mellan 0 och 300 cl")
	case utf8.RuneCountInString(b.Text) > 1000 || utf8.RuneCountInString(b.Fact) > 1000:
		return b, errors.New("beskrivning och fakta får vara högst 1000 tecken")
	}
	return b, nil
}

func pathID(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}

func registerAdmin(mux *http.ServeMux, a *auth) {
	guard := a.requireAdmin

	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		if !a.enabled() {
			http.NotFound(w, r)
			return
		}
		if !a.loggedIn(r) {
			renderLogin(w, http.StatusOK, "")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(adminPage)
	})
	mux.HandleFunc("POST /admin/login", func(w http.ResponseWriter, r *http.Request) {
		if !a.enabled() {
			http.NotFound(w, r)
			return
		}
		a.handleLogin(w, r)
	})
	mux.HandleFunc("POST /admin/logout", a.handleLogout)

	mux.HandleFunc("GET /api/admin/state", guard(adminState))

	mux.HandleFunc("PUT /api/admin/doors", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "fel innehållstyp", http.StatusUnsupportedMediaType)
			return
		}
		var ids []int64
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&ids); err != nil || len(ids) != doorCount {
			http.Error(w, fmt.Sprintf("skicka exakt %d luckor", doorCount), http.StatusBadRequest)
			return
		}
		var doors [doorCount]int64
		copy(doors[:], ids)
		if err := db.setDoors(r.Context(), doors); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("POST /api/admin/beers", guard(func(w http.ResponseWriter, r *http.Request) {
		b, err := decodeBeer(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if _, err := db.createBeer(r.Context(), b); err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("PUT /api/admin/beers/{id}", guard(func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		b, err := decodeBeer(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b.ID = id
		if err := db.updateBeer(r.Context(), b); errors.Is(err, errNotFound) {
			http.Error(w, "ölet finns inte", http.StatusNotFound)
			return
		} else if err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("DELETE /api/admin/beers/{id}", guard(func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if err := db.deleteBeer(r.Context(), id); errors.Is(err, errNotFound) {
			http.Error(w, "ölet finns inte", http.StatusNotFound)
			return
		} else if err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("DELETE /api/admin/ratings/{id}", guard(func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if err := db.deleteRatings(r.Context(), id); err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("PUT /api/admin/fake-today", guard(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Date string `json:"date"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			http.Error(w, "ogiltig data", http.StatusBadRequest)
			return
		}
		in.Date = strings.TrimSpace(in.Date)
		if in.Date != "" {
			if _, err := time.Parse("2006-01-02", in.Date); err != nil {
				http.Error(w, "datumet ska vara på formen ÅÅÅÅ-MM-DD", http.StatusBadRequest)
				return
			}
		}
		if err := db.setSetting(r.Context(), fakeTodayKey, in.Date); err != nil {
			serverError(w, err)
			return
		}
		setFakeToday(in.Date)
		adminState(w, r)
	}))

	mux.HandleFunc("DELETE /api/admin/tasters/{id}", guard(func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if err := db.deleteTaster(r.Context(), id); errors.Is(err, errNotFound) {
			http.Error(w, "personen finns inte", http.StatusNotFound)
			return
		} else if err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("PUT /api/admin/tasters/{id}", guard(func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			http.NotFound(w, r)
			return
		}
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
		switch err := db.renameTaster(r.Context(), id, name); {
		case errors.Is(err, errTasterExists):
			http.Error(w, fmt.Sprintf("det finns redan någon som heter %s – slå ihop dem i stället", name), http.StatusConflict)
			return
		case errors.Is(err, errNotFound):
			http.Error(w, "personen finns inte", http.StatusNotFound)
			return
		case err != nil:
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("POST /api/admin/tasters/{id}/merge", guard(func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		var in struct {
			Into int64 `json:"into"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			http.Error(w, "ogiltig data", http.StatusBadRequest)
			return
		}
		if err := db.mergeTasters(r.Context(), id, in.Into); errors.Is(err, errNotFound) {
			http.Error(w, "personen finns inte", http.StatusNotFound)
			return
		} else if errors.Is(err, errSameTaster) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		} else if err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("POST /api/admin/profile", guard(func(w http.ResponseWriter, r *http.Request) {
		if _, err := generateProfile(r.Context()); err != nil {
			log.Printf("ölprofil: %v", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("POST /api/admin/profile/test", guard(func(w http.ResponseWriter, r *http.Request) {
		p, err := testProfile(r.Context())
		if err != nil {
			log.Printf("ölprofil (test): %v", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, p)
	}))

	mux.HandleFunc("DELETE /api/admin/profile", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := db.setSetting(r.Context(), profileKey, ""); err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))

	registerQuizAdmin(mux, guard)

	mux.HandleFunc("GET /api/admin/export.csv", guard(handleExportCSV))
	mux.HandleFunc("GET /api/admin/export.json", guard(handleExportJSON))
	mux.HandleFunc("GET /admin/topplista", func(w http.ResponseWriter, r *http.Request) {
		if !a.enabled() {
			http.NotFound(w, r)
			return
		}
		if !a.loggedIn(r) {
			http.Redirect(w, r, "/admin", http.StatusSeeOther)
			return
		}
		handlePrintTop(w, r)
	})

	mux.HandleFunc("POST /api/admin/client-reset", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := db.setSetting(r.Context(), clientResetKey, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("PUT /api/admin/lyrics-timing", guard(func(w http.ResponseWriter, r *http.Request) {
		key, ok := songTimingKeys[r.URL.Query().Get("song")]
		if !ok {
			http.Error(w, "okänd låt", http.StatusBadRequest)
			return
		}
		var t []float64
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&t); err != nil || len(t) > 200 {
			http.Error(w, "ogiltiga tider", http.StatusBadRequest)
			return
		}
		for i, v := range t {
			if math.IsNaN(v) || v < 0 || v > 3600 || (i > 0 && v < t[i-1]) {
				http.Error(w, "tiderna måste vara stigande sekunder", http.StatusBadRequest)
				return
			}
		}
		val := ""
		if len(t) > 0 {
			b, _ := json.Marshal(t)
			val = string(b)
		}
		if err := db.setSetting(r.Context(), key, val); err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))

	mux.HandleFunc("DELETE /api/admin/ratings", guard(func(w http.ResponseWriter, r *http.Request) {
		if err := db.clearRatings(r.Context()); err != nil {
			serverError(w, err)
			return
		}
		adminState(w, r)
	}))
}
