package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
)

//go:embed admin.html
var adminPage []byte

type adminDoor struct {
	Day    int     `json:"day"`
	Beer   *Beer   `json:"beer"`
	Rating *Rating `json:"rating,omitempty"`
}

func adminState() map[string]any {
	nums := order.list()
	doors := make([]adminDoor, len(nums))
	for i, num := range nums {
		d := adminDoor{Day: i + 1, Beer: beerByNumber[num]}
		if r, ok := ratings.get(num); ok {
			d.Rating = &r
		}
		doors[i] = d
	}
	return map[string]any{
		"doors":        doors,
		"defaultOrder": defaultOrder(),
		"unlocked":     unlockedDays(now(), calendarYear()),
		"today":        now().Format("2006-01-02"),
	}
}

func registerAdmin(mux *http.ServeMux, a *auth) {
	requireAdmin := a.requireAdmin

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

	mux.HandleFunc("GET /api/admin/state", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, adminState())
	}))

	mux.HandleFunc("PUT /api/admin/order", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "fel innehållstyp", http.StatusUnsupportedMediaType)
			return
		}
		var nums []string
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		if err := json.NewDecoder(r.Body).Decode(&nums); err != nil {
			http.Error(w, "ogiltig data", http.StatusBadRequest)
			return
		}
		if err := order.set(nums); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, adminState())
	}))

	mux.HandleFunc("DELETE /api/admin/ratings/{number}", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if err := ratings.remove(r.PathValue("number")); err != nil {
			http.Error(w, "kunde inte spara", http.StatusInternalServerError)
			return
		}
		writeJSON(w, adminState())
	}))

	mux.HandleFunc("DELETE /api/admin/ratings", requireAdmin(func(w http.ResponseWriter, r *http.Request) {
		if err := ratings.clear(); err != nil {
			http.Error(w, "kunde inte spara", http.StatusInternalServerError)
			return
		}
		writeJSON(w, adminState())
	}))
}
