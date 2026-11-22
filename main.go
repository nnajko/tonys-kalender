package main

import (
	"cmp"
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"
	_ "time/tzdata" // distroless image has no zoneinfo
)

//go:embed static
var staticFiles embed.FS

var (
	stockholm *time.Location
	db        *store
)

type door struct {
	Day     int      `json:"day"`
	Beer    *Beer    `json:"beer,omitempty"`
	Ratings []Rating `json:"ratings,omitempty"`
	Avg     *float64 `json:"avg,omitempty"`
}

type calendar struct {
	Year     int      `json:"year"`
	Today    string   `json:"today"`
	Unlocked int      `json:"unlocked"`
	TestMode bool     `json:"testMode"`
	Reset    string   `json:"reset,omitempty"`
	Tasters  []Taster `json:"tasters"`
	Doors    []door   `json:"doors"`
	// LyricsTiming holds the start second of each lyric line, clocked in admin.
	LyricsTiming []float64 `json:"lyricsTiming,omitempty"`
}

func calendarYear() int {
	if y, err := strconv.Atoi(os.Getenv("CALENDAR_YEAR")); err == nil {
		return y
	}
	return 2026
}

// fakeToday is a test date set from admin; nil means the real date.
var fakeToday atomic.Pointer[time.Time]

const (
	fakeTodayKey    = "fake_today"
	clientResetKey  = "client_reset"
	lyricsTimingKey = "lyrics_timing"
)

func lyricsTiming(ctx context.Context) ([]float64, error) {
	v, err := db.setting(ctx, lyricsTimingKey)
	if err != nil || v == "" {
		return nil, err
	}
	var t []float64
	if err := json.Unmarshal([]byte(v), &t); err != nil {
		log.Printf("ogiltiga karaoketider ignoreras: %v", err)
		return nil, nil
	}
	return t, nil
}

func setFakeToday(s string) error {
	if s == "" {
		fakeToday.Store(nil)
		return nil
	}
	t, err := time.ParseInLocation("2006-01-02", s, stockholm)
	if err != nil {
		return err
	}
	fakeToday.Store(&t)
	return nil
}

func now() time.Time {
	if t := fakeToday.Load(); t != nil {
		return *t
	}
	return time.Now().In(stockholm)
}

func unlockedDays(t time.Time, year int) int {
	switch {
	case t.Year() > year:
		return 24
	case t.Year() == year && t.Month() == time.December:
		return min(t.Day(), 24)
	default:
		return 0
	}
}

func handleCalendar(w http.ResponseWriter, r *http.Request) {
	year := calendarYear()
	t := now()
	n := unlockedDays(t, year)

	doors, err := db.doors(r.Context())
	if err != nil {
		serverError(w, err)
		return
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
	timing, err := lyricsTiming(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	c := calendar{LyricsTiming: timing, Reset: reset, Tasters: tasters, Year: year, Today: t.Format("2006-01-02"), Unlocked: n, TestMode: fakeToday.Load() != nil, Doors: make([]door, 0, doorCount)}
	for i, row := range doors {
		d := door{Day: i + 1}
		if d.Day <= n && row != nil {
			d.Beer = &row.Beer
			d.Ratings = row.Ratings
			d.Avg = row.Avg
		}
		c.Doors = append(c.Doors, d)
	}
	writeJSON(w, c)
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("fel: %v", err)
	http.Error(w, "något gick fel på servern", http.StatusInternalServerError)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; script-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:")
		next.ServeHTTP(w, r)
	})
}

func main() {
	var err error
	if stockholm, err = time.LoadLocation("Europe/Stockholm"); err != nil {
		log.Fatal(err)
	}

	dataDir := cmp.Or(os.Getenv("DATA_DIR"), "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	if db, err = openStore(dataDir); err != nil {
		log.Fatal(err)
	}
	if v, err := db.setting(context.Background(), fakeTodayKey); err != nil {
		log.Fatal(err)
	} else if err := setFakeToday(v); err != nil {
		log.Printf("ogiltigt testdatum %q ignoreras", v)
	} else if v != "" {
		log.Printf("OBS: testdatum %s är aktivt", v)
	}
	go runBackups(context.Background(), filepath.Join(dataDir, "backups"))

	pin, err := newPinGate(os.Getenv("SITE_PIN"), dataDir)
	if err != nil {
		log.Fatal(err)
	}

	site, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/calendar", pin.require(handleCalendar))
	mux.HandleFunc("PUT /api/rating/{day}", pin.require(handlePutRating))
	mux.HandleFunc("POST /api/tasters", pin.require(handleCreateTaster))
	mux.HandleFunc("GET /provning", pin.serveFile(site, "provning.html"))
	mux.HandleFunc("GET /api/pin", pin.handleStatus)
	mux.HandleFunc("POST /api/pin", pin.handleLogin)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	admin := newAuth(os.Getenv("ADMIN_PASSWORD"))
	pin.bypass = admin.loggedIn
	registerAdmin(mux, admin)
	mux.Handle("GET /", pin.protectMedia(http.FileServerFS(site)))

	addr := ":" + cmp.Or(os.Getenv("PORT"), "8080")
	log.Printf("Tonys kalender lyssnar på %s", addr)
	srv := &http.Server{Addr: addr, Handler: securityHeaders(mux), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
