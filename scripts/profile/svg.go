package main

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"html"
	"strings"
)

// The site's palette (happyhacking.space, globals.css): black basalt, pale
// lime mortar, and the flag yellow as the only accent.
const (
	basalt = "#0a0a0b"
	void   = "#050506"
	mortar = "#efe9dc"
	chalk  = "#cfcabf"
	dust   = "#a9a59d"
	ash    = "#8a867f"
	flag   = "#ffd82b"
)

// GitHub shows these SVGs as images, which cannot load web fonts, so the
// site's three typefaces travel inside each file, subset to Latin.
var (
	//go:embed fonts/doto-900.woff2
	dotoWoff []byte
	//go:embed fonts/departure-mono.woff2
	departureWoff []byte
	//go:embed fonts/geist-400.woff2
	geist400Woff []byte
	//go:embed fonts/geist-600.woff2
	geist600Woff []byte
)

type face struct {
	family string
	weight int
	data   []byte
}

var (
	fDot   = face{"Doto", 900, dotoWoff}
	fPixel = face{"Departure Mono", 400, departureWoff}
	fSans  = face{"Geist", 400, geist400Woff}
	fBold  = face{"Geist", 600, geist600Woff}
)

const baseCSS = `.dot{font-family:Doto,ui-monospace,monospace;font-weight:900}` +
	`.px{font-family:'Departure Mono',ui-monospace,monospace}` +
	`.sans{font-family:Geist,system-ui,sans-serif}.b{font-weight:600}`

// departureAdvance is Departure Mono's fixed advance, in ems.
const departureAdvance = 0.6364

func fontCSS(faces ...face) string {
	var b strings.Builder
	for _, f := range faces {
		fmt.Fprintf(&b, "@font-face{font-family:'%s';font-weight:%d;src:url(data:font/woff2;base64,%s) format('woff2')}",
			f.family, f.weight, base64.StdEncoding.EncodeToString(f.data))
	}
	return b.String()
}

func svgDoc(w, h int, title, css, body string) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-labelledby="title">`+
		`<title id="title">%s</title><style>%s%s</style>%s</svg>`+"\n", w, h, w, h, esc(title), baseCSS, css, body)
}

func esc(s string) string { return html.EscapeString(s) }

func textWidth(s string, size float64, table map[rune]float64) float64 {
	w := 0.0
	for _, r := range s {
		if a, ok := table[r]; ok {
			w += a
		} else {
			w += 0.6
		}
	}
	return w * size
}

// wrap breaks text into lines no wider than max, measured with the font's real advances.
func wrap(s string, size, max float64, table map[rune]float64) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		next := word
		if line != "" {
			next = line + " " + word
		}
		if line != "" && textWidth(next, size, table) > max {
			lines = append(lines, line)
			line = word
			continue
		}
		line = next
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// clip shortens monospace text to fit max pixels, ending in an ellipsis.
func clip(s string, size, max float64) string {
	n := int(max / (size * departureAdvance))
	r := []rune(s)
	if len(r) <= n || n < 2 {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// clipSans shortens Geist text to fit max pixels, ending in an ellipsis.
func clipSans(s string, size, max float64) string {
	r := []rune(s)
	for len(r) > 1 && textWidth(string(r)+"…", size, geist400) > max {
		r = r[:len(r)-1]
	}
	if len(r) == len([]rune(s)) {
		return s
	}
	return strings.TrimSpace(string(r)) + "…"
}

// lines renders wrapped text as one <text> with a tspan per line.
func lines(x, y, lead float64, class, fill string, size float64, ls []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" class="%s" font-size="%.0f" fill="%s">`, x, y, class, size, fill)
	for i, l := range ls {
		dy := 0.0
		if i > 0 {
			dy = lead
		}
		fmt.Fprintf(&b, `<tspan x="%.0f" dy="%.0f">%s</tspan>`, x, dy, esc(l))
	}
	b.WriteString(`</text>`)
	return b.String()
}
