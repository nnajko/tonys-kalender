package main

import (
	"cmp"
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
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
	Day    int     `json:"day"`
	Beer   *Beer   `json:"beer,omitempty"`
	Rating *Rating `json:"rating,omitempty"`
}

type calendar struct {
	Year     int    `json:"year"`
	Today    string `json:"today"`
	Unlocked int    `json:"unlocked"`
	Doors    []door `json:"doors"`
}

func calendarYear() int {
	if y, err := strconv.Atoi(os.Getenv("CALENDAR_YEAR")); err == nil {
		return y
	}
	return 2026
}

// FAKE_TODAY=2026-12-10 lets you test unlocking before December.
func now() time.Time {
	if s := os.Getenv("FAKE_TODAY"); s != "" {
		if t, err := time.ParseInLocation("2006-01-02", s, stockholm); err == nil {
			return t
		}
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
	c := calendar{Year: year, Today: t.Format("2006-01-02"), Unlocked: n, Doors: make([]door, 0, doorCount)}
	for i, row := range doors {
		d := door{Day: i + 1}
		if d.Day <= n && row != nil {
			d.Beer = &row.Beer
			d.Rating = row.Rating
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
	go runBackups(context.Background(), filepath.Join(dataDir, "backups"))

	site, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/calendar", handleCalendar)
	mux.HandleFunc("PUT /api/rating/{day}", handlePutRating)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	registerAdmin(mux, newAuth(os.Getenv("ADMIN_PASSWORD")))
	mux.Handle("GET /", http.FileServerFS(site))

	addr := ":" + cmp.Or(os.Getenv("PORT"), "8080")
	log.Printf("Tonys kalender lyssnar på %s", addr)
	srv := &http.Server{Addr: addr, Handler: securityHeaders(mux), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
