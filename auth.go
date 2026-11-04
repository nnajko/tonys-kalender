package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"html/template"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookie = "kalender_admin"
	sessionTTL    = 30 * 24 * time.Hour
	maxFails      = 5
	failWindow    = 15 * time.Minute
)

//go:embed login.html
var loginHTML string
var loginTmpl = template.Must(template.New("login").Parse(loginHTML))

type auth struct {
	password string
	key      []byte // derived from the password, so changing it logs everyone out

	mu    sync.Mutex
	fails map[string][]time.Time
}

func newAuth(password string) *auth {
	mac := hmac.New(sha256.New, []byte("tonys-kalender-session"))
	mac.Write([]byte(password))
	return &auth{password: password, key: mac.Sum(nil), fails: map[string][]time.Time{}}
}

func (a *auth) enabled() bool { return a.password != "" }

func (a *auth) sign(exp int64) string {
	mac := hmac.New(sha256.New, a.key)
	mac.Write([]byte(strconv.FormatInt(exp, 10)))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *auth) loggedIn(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	expStr, sig, ok := strings.Cut(c.Value, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(a.sign(exp)))
}

func (a *auth) passwordOK(pw string) bool {
	got, want := sha256.Sum256([]byte(pw)), sha256.Sum256([]byte(a.password))
	return subtle.ConstantTimeCompare(got[:], want[:]) == 1
}

func clientIP(r *http.Request) string {
	if ip := r.Header.Get("CF-Connecting-IP"); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *auth) blocked(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	cutoff := time.Now().Add(-failWindow)
	recent := a.fails[ip][:0]
	for _, t := range a.fails[ip] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(a.fails, ip)
	} else {
		a.fails[ip] = recent
	}
	return len(recent) >= maxFails
}

func (a *auth) recordFail(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fails[ip] = append(a.fails[ip], time.Now())
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func renderLogin(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	loginTmpl.Execute(w, struct{ Error string }{msg})
}

func (a *auth) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if a.blocked(ip) {
		renderLogin(w, http.StatusTooManyRequests, "För många felaktiga försök. Vänta en kvart och försök igen.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil || !a.passwordOK(r.PostFormValue("password")) {
		a.recordFail(ip)
		time.Sleep(700 * time.Millisecond)
		renderLogin(w, http.StatusUnauthorized, "Fel lösenord.")
		return
	}
	exp := time.Now().Add(sessionTTL).Unix()
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    strconv.FormatInt(exp, 10) + "." + a.sign(exp),
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (a *auth) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

// requireAdmin guards the admin JSON API. It answers 401 without WWW-Authenticate so browsers never show their own login dialog.
func (a *auth) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.enabled() {
			http.NotFound(w, r)
			return
		}
		if !a.loggedIn(r) {
			http.Error(w, "inte inloggad", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}
