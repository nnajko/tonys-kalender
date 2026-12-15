package main

import (
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// sv formats a number the Swedish way, with a decimal comma.
func sv(v float64, dec int) string {
	return strings.Replace(strconv.FormatFloat(v, 'f', dec, 64), ".", ",", 1)
}

func exportName(ext string) string {
	return fmt.Sprintf("tonys-kalender-%d-betyg-%s.%s", calendarYear(), time.Now().In(stockholm).Format("2006-01-02"), ext)
}

// handleExportCSV writes one row per rating (and one per unrated beer) in the format Swedish Excel opens directly.
func handleExportCSV(w http.ResponseWriter, r *http.Request) {
	beers, err := db.beers(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+exportName("csv")+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte("\xEF\xBB\xBF")) // BOM, so Excel reads UTF-8
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	cw.Write([]string{"Lucka", "Öl", "Stil", "Land", "Alkohol %", "Snittbetyg", "Person", "Betyg", "Kommentar", "Uppdaterad"})
	for _, b := range beers {
		door, avg := "", ""
		if b.Door != nil {
			door = strconv.Itoa(*b.Door)
		}
		if b.Avg != nil {
			avg = sv(*b.Avg, 2)
		}
		base := []string{door, b.Name, b.Style, b.Country, sv(b.ABV, 1), avg}
		if len(b.Ratings) == 0 {
			cw.Write(append(base, "", "", "", ""))
			continue
		}
		for _, rt := range b.Ratings {
			cw.Write(append(append([]string{}, base...), rt.Taster, sv(rt.Score, 1), rt.Comment, rt.Updated.In(stockholm).Format("2006-01-02 15:04")))
		}
	}
	cw.Flush()
}

func handleExportJSON(w http.ResponseWriter, r *http.Request) {
	beers, err := db.beers(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	tasters, err := db.tasters(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	if beers == nil {
		beers = []beerRow{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+exportName("json")+`"`)
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(map[string]any{"year": calendarYear(), "exported": time.Now().UTC(), "tasters": tasters, "beers": beers})
}

// avgKey is an average in tenths, rounded from the hundredths it is stored with, the way the pages show it:
// 3.15 is 3,2 everywhere, even though the float is a hair below 3.15.
func avgKey(v float64) float64 { return math.Round(math.Round(v*100) / 10) }

// ranked is a beer's place in the top list. Beers whose averages look the same (one decimal) share a place.
type ranked struct {
	Place  int
	Shared bool
	beerRow
}

func rankBeers(rows []beerRow) (rated []ranked, unrated []beerRow) {
	for _, b := range rows {
		if b.Avg != nil {
			rated = append(rated, ranked{beerRow: b})
		} else if b.Door != nil {
			unrated = append(unrated, b)
		}
	}
	door := func(b beerRow) int {
		if b.Door == nil {
			return 99
		}
		return *b.Door
	}
	sort.SliceStable(rated, func(i, j int) bool {
		if *rated[i].Avg != *rated[j].Avg {
			return *rated[i].Avg > *rated[j].Avg
		}
		return door(rated[i].beerRow) < door(rated[j].beerRow)
	})
	key := func(i int) float64 { return avgKey(*rated[i].Avg) }
	for i := range rated {
		rated[i].Place = i + 1
		if i > 0 && key(i) == key(i-1) {
			rated[i].Place = rated[i-1].Place
		}
		rated[i].Shared = (i > 0 && key(i) == key(i-1)) || (i+1 < len(rated) && key(i) == key(i+1))
	}
	return rated, unrated
}

//go:embed topplista.html
var printHTML string

var printTmpl = template.Must(template.New("top").Funcs(template.FuncMap{
	"sv":  sv,
	"avg": func(v *float64) string { return sv(avgKey(*v)/10, 1) },
	"door": func(d *int) int {
		if d == nil {
			return 0
		}
		return *d
	},
	"css": func(s string) template.CSS {
		if colorRe.MatchString(s) {
			return template.CSS(s)
		}
		return "transparent"
	},
}).Parse(printHTML))

type judge struct {
	Name string
	N    int
	Avg  float64
}

func handlePrintTop(w http.ResponseWriter, r *http.Request) {
	beers, err := db.beers(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	rated, unrated := rankBeers(beers)
	by := map[string]*judge{}
	var judges []*judge
	for _, b := range rated {
		for _, rt := range b.Ratings {
			j := by[rt.Taster]
			if j == nil {
				j = &judge{Name: rt.Taster}
				by[rt.Taster] = j
				judges = append(judges, j)
			}
			j.N++
			j.Avg += rt.Score
		}
	}
	for _, j := range judges {
		j.Avg /= float64(j.N)
	}
	sort.SliceStable(judges, func(i, k int) bool { return judges[i].Avg > judges[k].Avg })
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := printTmpl.Execute(w, map[string]any{
		"Year": calendarYear(), "Rated": rated, "Unrated": unrated, "Judges": judges,
		"Printed": time.Now().In(stockholm).Format("2006-01-02"),
	}); err != nil {
		serverError(w, err)
	}
}
