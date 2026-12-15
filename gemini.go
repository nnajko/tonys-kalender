package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// The beer profile is Gemini's read of the month's ratings: Tony's taste, the family's, tips for next year
// and a verdict. It is generated once from admin and stored, so julafton does not depend on the network.

const profileKey = "beer_profile"

type personProfile struct {
	Name        string   `json:"name"`
	Personality string   `json:"personality"`
	Summary     string   `json:"summary"`
	Likes       []string `json:"likes,omitempty"`
	Dislikes    []string `json:"dislikes,omitempty"`
}

type beerTip struct {
	Name  string `json:"name"`
	Style string `json:"style"`
	Why   string `json:"why"`
}

type beerProfile struct {
	Title           string          `json:"title"`
	Tony            personProfile   `json:"tony"`
	Family          []personProfile `json:"family"`
	Recommendations []beerTip       `json:"recommendations"`
	Verdict         string          `json:"verdict"`
	Generated       time.Time       `json:"generated"`
	Model           string          `json:"model"`
}

type geminiConfig struct {
	key, model, base string
}

func geminiFromEnv() geminiConfig {
	return geminiConfig{
		key:   os.Getenv("GEMINI_API_KEY"),
		model: cmp.Or(os.Getenv("GEMINI_MODEL"), "gemini-3.8-flash"),
		base:  strings.TrimRight(cmp.Or(os.Getenv("GEMINI_BASE_URL"), "https://generativelanguage.googleapis.com"), "/"),
	}
}

var gemini = geminiFromEnv()

func (s *store) profile(ctx context.Context) (*beerProfile, error) {
	v, err := s.setting(ctx, profileKey)
	if err != nil || v == "" {
		return nil, err
	}
	var p beerProfile
	if err := json.Unmarshal([]byte(v), &p); err != nil {
		log.Printf("ogiltig ölprofil ignoreras: %v", err)
		return nil, nil
	}
	return &p, nil
}

// unratedDoors lists the doors that still lack a beer or a rating; the profile waits for all 24.
func unratedDoors(doors [doorCount]*beerRow) []int {
	var out []int
	for i, d := range doors {
		if d == nil || len(d.Ratings) == 0 {
			out = append(out, i+1)
		}
	}
	return out
}

const profileSystem = `Du skriver en "ölprofil" på svenska för en familj som under december har druckit en öl om dagen ur en adventskalender, en present till pappan Tony på fars dag. Profilen visas på tv:n på julafton när familjen är samlad.

Ton: varm, kvick och familjevänlig, gärna med glimten i ögat men aldrig elak. Skriv som en entusiastisk men kunnig ölnörd. Bygg allt på betygen och kommentarerna i datan: hitta mönster i stilar, länder, alkoholhalt och färg, och nämn konkreta öl som exempel. Hitta inte på betyg eller öl som inte finns i datan (utom rekommendationerna). Betygen går från 0,0 till 5,0; skriv decimaltal med komma.

- title: en kort rubrik för profilen.
- tony: Tonys smakprofil. personality är en kort, rolig smaktyp (2–5 ord, t.ex. "Den syrliga äventyraren"). summary är 2–4 meningar. likes och dislikes är 2–4 korta punkter var. Finns ingen som heter Tony, beskriv familjens gemensamma smak.
- family: en kort profil per person som har betygsatt, utom Tony (personality 2–5 ord, summary 1–2 meningar). Tom lista om ingen annan har betygsatt.
- recommendations: 3 riktiga öl som går att köpa i Sverige (gärna på Systembolaget) och som borde finnas i nästa års kalender, med stil och en mening om varför utifrån smakprofilen. Inga öl som redan finns i kalendern.
- verdict: en rolig slutdom över hela månaden, 2–3 meningar.`

var profileSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"title": map[string]any{"type": "string"},
		"tony":  personSchema(true),
		"family": map[string]any{
			"type":  "array",
			"items": personSchema(false),
		},
		"recommendations": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":  map[string]any{"type": "string"},
					"style": map[string]any{"type": "string"},
					"why":   map[string]any{"type": "string"},
				},
				"required": []string{"name", "style", "why"},
			},
		},
		"verdict": map[string]any{"type": "string"},
	},
	"required": []string{"title", "tony", "family", "recommendations", "verdict"},
}

func personSchema(withTaste bool) map[string]any {
	props := map[string]any{
		"name":        map[string]any{"type": "string"},
		"personality": map[string]any{"type": "string"},
		"summary":     map[string]any{"type": "string"},
	}
	req := []string{"name", "personality", "summary"}
	if withTaste {
		props["likes"] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
		props["dislikes"] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
		req = append(req, "likes", "dislikes")
	}
	return map[string]any{"type": "object", "properties": props, "required": req}
}

// profileInput is the month's data as the model sees it.
func profileInput(doors [doorCount]*beerRow) (string, error) {
	type rating struct {
		Person  string  `json:"person"`
		Score   float64 `json:"score"`
		Comment string  `json:"comment,omitempty"`
	}
	type beer struct {
		Door        int      `json:"door"`
		Name        string   `json:"name"`
		Style       string   `json:"style"`
		Country     string   `json:"country"`
		ABV         float64  `json:"abv"`
		Color       string   `json:"color"`
		Description string   `json:"description,omitempty"`
		Average     float64  `json:"average"`
		Ratings     []rating `json:"ratings"`
	}
	var beers []beer
	for i, d := range doors {
		if d == nil {
			continue
		}
		b := beer{Door: i + 1, Name: d.Name, Style: d.Style, Country: d.Country, ABV: d.ABV, Color: d.Color, Description: d.Text}
		if d.Avg != nil {
			b.Average = *d.Avg
		}
		for _, r := range d.Ratings {
			b.Ratings = append(b.Ratings, rating{Person: r.Taster, Score: r.Score, Comment: r.Comment})
		}
		beers = append(beers, b)
	}
	data, err := json.MarshalIndent(map[string]any{"year": calendarYear(), "beers": beers}, "", " ")
	if err != nil {
		return "", err
	}
	return "Här är december månads öl och betyg. Skriv ölprofilen.\n\n" + string(data), nil
}

var profileMu sync.Mutex

// generateProfile asks Gemini for a new profile and stores it.
func generateProfile(ctx context.Context) (*beerProfile, error) {
	if gemini.key == "" {
		return nil, errors.New("GEMINI_API_KEY är inte satt")
	}
	if !profileMu.TryLock() {
		return nil, errors.New("en profil skapas redan, vänta en stund")
	}
	defer profileMu.Unlock()

	doors, err := db.doors(ctx)
	if err != nil {
		return nil, err
	}
	if missing := unratedDoors(doors); len(missing) > 0 {
		return nil, fmt.Errorf("alla 24 luckor behöver minst ett betyg först (saknas: %s)", joinInts(missing))
	}
	p, err := gemini.profileFrom(ctx, doors)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	if err := db.setSetting(ctx, profileKey, string(b)); err != nil {
		return nil, err
	}
	return p, nil
}

// profileFrom asks Gemini to write a profile from the given doors.
func (g geminiConfig) profileFrom(ctx context.Context, doors [doorCount]*beerRow) (*beerProfile, error) {
	input, err := profileInput(doors)
	if err != nil {
		return nil, err
	}
	text, err := g.interact(ctx, profileSystem, input, profileSchema)
	if err != nil {
		return nil, err
	}
	var p beerProfile
	if err := json.Unmarshal([]byte(stripFence(text)), &p); err != nil {
		return nil, fmt.Errorf("Gemini svarade inte med giltig JSON: %w", err)
	}
	if strings.TrimSpace(p.Tony.Summary) == "" || strings.TrimSpace(p.Verdict) == "" {
		return nil, errors.New("Gemini svarade med en ofullständig profil, försök igen")
	}
	p.Generated = time.Now().UTC()
	p.Model = g.model
	return &p, nil
}

var testComments = []string{
	"", "", "", "Fruktig och frisk.", "För bitter för min smak.", "Smakar jul!", "Lite tunn.", "Vilken arom, mer sånt här.",
	"Rökig som en brasa.", "Godaste hittills.", "Syrlig men god.", "Påminner om bröd.", "Nej tack.", "Perfekt till sill.",
}

// testProfile writes a profile from random ratings, to try the Gemini connection and the result before
// the real ratings are in. Nothing is stored: the random ratings only exist in this request.
func testProfile(ctx context.Context) (*beerProfile, error) {
	if gemini.key == "" {
		return nil, errors.New("GEMINI_API_KEY är inte satt")
	}
	if !profileMu.TryLock() {
		return nil, errors.New("en profil skapas redan, vänta en stund")
	}
	defer profileMu.Unlock()

	doors, err := db.doors(ctx)
	if err != nil {
		return nil, err
	}
	tasters, err := db.tasters(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(tasters)+2)
	for _, t := range tasters {
		names = append(names, t.Name)
	}
	// A family of at least three, so the family profiles have something to say.
	for _, extra := range []string{"Testperson A", "Testperson B"} {
		if len(names) < 3 {
			names = append(names, extra)
		}
	}
	found := false
	for _, d := range doors {
		if d == nil {
			continue
		}
		found = true
		d.Ratings = d.Ratings[:0]
		sum := 0.0
		for _, n := range names {
			score := float64(rand.IntN(46)+5) / 10 // 0.5–5.0
			d.Ratings = append(d.Ratings, Rating{Taster: n, Score: score, Comment: testComments[rand.IntN(len(testComments))]})
			sum += score
		}
		avg := math.Round(sum/float64(len(names))*100) / 100
		d.Avg = &avg
	}
	if !found {
		return nil, errors.New("det finns inga öl i luckorna")
	}
	return gemini.profileFrom(ctx, doors)
}

func joinInts(xs []int) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = fmt.Sprint(x)
	}
	return strings.Join(s, ", ")
}

// stripFence removes a ```json fence, in case the model wraps its answer in one.
func stripFence(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```json")
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}

// interact makes one stateless call to the Gemini Interactions API and returns the model's final text.
func (g geminiConfig) interact(ctx context.Context, system, input string, schema any) (string, error) {
	body, err := json.Marshal(map[string]any{
		"model":              g.model,
		"system_instruction": system,
		"input":              input,
		"response_format":    map[string]any{"type": "text", "mime_type": "application/json", "schema": schema},
		"generation_config":  map[string]any{"thinking_level": "low", "max_output_tokens": 8192},
		// Nothing about the family needs to stay on Google's side.
		"store": false,
	})
	if err != nil {
		return "", err
	}
	// Stay under Cloudflare's 100 second limit for the admin request that waits for this.
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base+"/v1beta/interactions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", g.key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", errors.New("Gemini svarade inte i tid, försök igen")
		}
		return "", fmt.Errorf("kunde inte nå Gemini: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if res.StatusCode/100 != 2 {
		var e struct {
			Error struct {
				Message string `json:"message"`
				Status  string `json:"status"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error.Message != "" {
			return "", fmt.Errorf("Gemini (%d %s): %s", res.StatusCode, e.Error.Status, e.Error.Message)
		}
		return "", fmt.Errorf("Gemini svarade %d: %.300s", res.StatusCode, raw)
	}
	return interactionText(raw)
}

// interactionText picks the text out of an interaction: the last model_output step's text parts.
// Thought steps and other step types are skipped.
func interactionText(raw []byte) (string, error) {
	var out struct {
		Status     string `json:"status"`
		OutputText string `json:"output_text"`
		Steps      []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"steps"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("oväntat svar från Gemini: %w", err)
	}
	if len(out.Errors) > 0 && out.Errors[0].Message != "" {
		return "", fmt.Errorf("Gemini: %s", out.Errors[0].Message)
	}
	if out.Status != "" && out.Status != "completed" {
		return "", fmt.Errorf("Gemini blev inte klar (status %s), försök igen", out.Status)
	}
	for i := len(out.Steps) - 1; i >= 0; i-- {
		st := out.Steps[i]
		if st.Type != "model_output" {
			continue
		}
		var b strings.Builder
		for _, c := range st.Content {
			if c.Type == "" || c.Type == "text" {
				b.WriteString(c.Text)
			}
		}
		if b.Len() > 0 {
			return b.String(), nil
		}
	}
	if out.OutputText != "" {
		return out.OutputText, nil
	}
	return "", errors.New("Gemini svarade utan text, försök igen")
}
