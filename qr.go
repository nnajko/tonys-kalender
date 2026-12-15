package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"rsc.io/qr"
)

// doorLink is the address a phone opens to rate a door directly; it carries the PIN so guests skip the code prompt.
func (g *pinGate) doorLink(r *http.Request, day int) string {
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	frag := fmt.Sprintf("lucka-%d", day)
	if g.pin != "" {
		frag = g.pin + "-" + frag
	}
	return scheme + "://" + r.Host + "/#" + frag
}

// handleDoorQR draws the door link as an SVG QR code for the TV.
func (g *pinGate) handleDoorQR(w http.ResponseWriter, r *http.Request) {
	day, err := strconv.Atoi(r.PathValue("day"))
	if err != nil || day < 1 || day > doorCount {
		http.NotFound(w, r)
		return
	}
	code, err := qr.Encode(g.doorLink(r, day), qr.M)
	if err != nil {
		serverError(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	// The code contains the PIN.
	w.Header().Set("Cache-Control", "private, no-store")
	w.Write([]byte(qrSVG(code)))
}

func qrSVG(c *qr.Code) string {
	const quiet = 4
	n := c.Size + 2*quiet
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n, n, n)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; {
			if !c.Black(x, y) {
				x++
				continue
			}
			run := 1
			for x+run < c.Size && c.Black(x+run, y) {
				run++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", x+quiet, y+quiet, run, run)
			x += run
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}
