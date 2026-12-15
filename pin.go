package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	pinCookie = "kalender_pin"
	pinTTL    = 365 * 24 * time.Hour
)

var pinRe = regexp.MustCompile(`^[0-9]{4,8}$`)

type limiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

func (l *limiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fails == nil {
		l.fails = map[string][]time.Time{}
	}
	cutoff := time.Now().Add(-failWindow)
	recent := l.fails[ip][:0]
	for _, t := range l.fails[ip] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(l.fails, ip)
	} else {
		l.fails[ip] = recent
	}
	return len(recent) >= maxFails
}

func (l *limiter) recordFail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fails == nil {
		l.fails = map[string][]time.Time{}
	}
	l.fails[ip] = append(l.fails[ip], time.Now())
}

// pinGate keeps the calendar data behind a short PIN. The cookie is signed with a
// random secret stored in the data dir, so knowing the scheme is not enough to forge it.
type pinGate struct {
	pin   string
	token string
	lim   limiter
	// bypass lets a logged-in admin through, e.g. to clock the karaoke without the PIN cookie.
	bypass func(*http.Request) bool
}

func newPinGate(pin, dataDir string) (*pinGate, error) {
	g := &pinGate{pin: pin}
	if pin == "" {
		return g, nil
	}
	if !pinRe.MatchString(pin) {
		return nil, errors.New("SITE_PIN ska vara 4–8 siffror")
	}
	secret, err := loadSecret(filepath.Join(dataDir, "secret.key"))
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("pin:" + pin))
	g.token = hex.EncodeToString(mac.Sum(nil))
	return g, nil
}

func loadSecret(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err == nil && len(b) >= 32 {
		return b, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	b = make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, writeAtomic(path, b, 0o600)
}

func (g *pinGate) ok(r *http.Request) bool {
	if g.pin == "" {
		return true
	}
	if g.bypass != nil && g.bypass(r) {
		return true
	}
	c, err := r.Cookie(pinCookie)
	return err == nil && hmac.Equal([]byte(c.Value), []byte(g.token))
}

func (g *pinGate) require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !g.ok(r) {
			http.Error(w, "pin krävs", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// protectMedia gates the songs and their lyrics (they name the family); the page itself holds no calendar content.
func (g *pinGate) protectMedia(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (strings.HasSuffix(r.URL.Path, ".mp3") || strings.HasPrefix(r.URL.Path, "/lattext")) && g.pin != "" {
			if !g.ok(r) {
				http.Error(w, "pin krävs", http.StatusUnauthorized)
				return
			}
			// Keep shared caches (Cloudflare) from serving it to visitors without the PIN.
			w.Header().Set("Cache-Control", "private, max-age=86400")
		}
		next.ServeHTTP(w, r)
	})
}

// serveFile serves a static page; the page itself handles the PIN prompt via the API.
func (g *pinGate) serveFile(site fs.FS, name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, site, name)
	}
}

func (g *pinGate) handleLogin(w http.ResponseWriter, r *http.Request) {
	if g.pin == "" {
		writeJSON(w, map[string]bool{"ok": true})
		return
	}
	ip := clientIP(r)
	if g.lim.blocked(ip) {
		http.Error(w, "För många felaktiga försök. Vänta en kvart och försök igen.", http.StatusTooManyRequests)
		return
	}
	var in struct {
		Pin string `json:"pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil ||
		subtle.ConstantTimeCompare([]byte(in.Pin), []byte(g.pin)) != 1 {
		g.lim.recordFail(ip)
		time.Sleep(500 * time.Millisecond)
		http.Error(w, "Fel kod.", http.StatusUnauthorized)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     pinCookie,
		Value:    g.token,
		Path:     "/",
		MaxAge:   int(pinTTL.Seconds()),
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, map[string]bool{"ok": true})
}

func (g *pinGate) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"required": g.pin != "", "ok": g.ok(r), "length": len(g.pin)})
}

func writeAtomic(path string, b []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
