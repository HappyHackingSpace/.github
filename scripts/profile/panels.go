package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	headerTitle = "happy hacking."
	headerLede  = "We are hackers from in and around Mesopotamia who hack together. Open source, open doors, every week in Amed."
)

// header is the page top: a shell prompt, the dot-matrix title and a band of
// gliders, like the page headers on happyhacking.space.
func header() string {
	const (
		w, h   = 1200, 420
		n      = 21 // torus side; gliders loop after 4n generations
		cell   = 20
		frameS = 0.14
	)
	gens := 4 * n
	start := gliderField(n, [][2]int{{1, 2}, {8, 0}, {15, 3}, {4, 10}, {12, 12}, {17, 16}, {2, 17}})
	frames := []field{start}
	for i := 1; i < gens; i++ {
		frames = append(frames, frames[i-1].step())
	}
	if !frames[gens-1].step().equal(start) {
		panic("header gliders collide; respace them")
	}

	ox := w - n*cell - 24
	oy := (h - n*cell) / 2
	var life strings.Builder
	for g, cur := range frames {
		prev, prev2 := frames[(g-1+gens)%gens], frames[(g-2+gens)%gens]
		class := "f"
		if g == 0 {
			class = "f f0"
		}
		fmt.Fprintf(&life, `<g class="%s" style="animation-delay:%.2fs">`, class, float64(g)*frameS)
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				// Cells that just died stay faintly lit, the way the site's field fades.
				var age string
				switch {
				case cur.at(x, y):
					age = "a"
				case prev.at(x, y):
					age = "b"
				case prev2.at(x, y):
					age = "c"
				default:
					continue
				}
				fmt.Fprintf(&life, `<rect class="%s" x="%d" y="%d"/>`, age, ox+x*cell, oy+y*cell)
			}
		}
		life.WriteString(`</g>`)
	}

	loop := float64(gens) * frameS
	css := fontCSS(fDot, fPixel, fSans) + fmt.Sprintf(
		`rect.a,rect.b,rect.c{width:%dpx;height:%dpx;fill:%s}.b{opacity:.32}.c{opacity:.12}`+
			`.f{visibility:hidden;animation:life %.2fs step-end infinite}`+
			`@keyframes life{0%%{visibility:visible}%.4f%%{visibility:hidden}}`+
			`@media (prefers-reduced-motion:reduce){.f{animation:none}.f0{visibility:visible}}`,
		cell-3, cell-3, flag, loop, 100/float64(gens))

	return svgDoc(w, h, headerTitle+" "+headerLede, css,
		fmt.Sprintf(`<rect width="%d" height="%d" rx="16" fill="%s"/>`, w, h, basalt)+
			`<defs><linearGradient id="fade" x1="0" x2="1"><stop offset="0" stop-color="`+basalt+`"/><stop offset=".45" stop-color="`+basalt+`" stop-opacity=".9"/><stop offset="1" stop-color="`+basalt+`" stop-opacity=".1"/></linearGradient></defs>`+
			life.String()+
			fmt.Sprintf(`<rect width="%d" height="%d" rx="16" fill="url(#fade)"/>`, w, h)+
			fmt.Sprintf(`<rect x=".5" y=".5" width="%d" height="%d" rx="16" fill="none" stroke="#fff" stroke-opacity=".08"/>`, w-1, h-1)+
			fmt.Sprintf(`<text x="64" y="88" class="px" font-size="16" fill="%s">guest@hhs:<tspan fill="%s">~</tspan>$</text>`, ash, flag)+
			fmt.Sprintf(`<text x="58" y="210" class="dot" font-size="112" fill="%s">%s</text>`, flag, esc(headerTitle))+
			lines(64, 280, 32, "sans", chalk, 22, wrap(headerLede, 22, 620, geist400))+
			fmt.Sprintf(`<text x="64" y="380" class="px" font-size="14" fill="%s">happyhacking.space</text>`, ash))
}

type tool struct {
	Name, Repo, Meaning, Summary string
	Stars                        int
}

// toolCard is the site's ToolCard: the tool's seeded Life pattern, its stars,
// name and one line on what it does.
func toolCard(t tool) string {
	const (
		w, h = 580, 280
		pad  = 28
		cell = 9
	)
	var b strings.Builder
	fmt.Fprintf(&b, `<rect x=".5" y=".5" width="%d" height="%d" rx="12" fill="%s" stroke="#fff" stroke-opacity=".1"/>`, w-1, h-1, basalt)
	seed := toolSeed(t.Name)
	for y := 0; y < 9; y++ {
		for x := 0; x < 9; x++ {
			fill, op := "#fff", ".06"
			if seed.at(x, y) {
				fill, op = flag, "1"
			}
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="%s" fill-opacity="%s"/>`, pad+x*(cell+2), pad+y*(cell+2), cell, cell, fill, op)
		}
	}
	fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="end" class="px" font-size="13" fill="%s">%d★</text>`, w-pad, pad+12, ash, t.Stars)
	nameY := pad + 9*(cell+2) + 40
	fmt.Fprintf(&b, `<text x="%d" y="%d" class="sans b" font-size="24" fill="%s">%s</text>`, pad, nameY, mortar, esc(t.Name))
	if t.Meaning != "" {
		fmt.Fprintf(&b, `<text x="%.0f" y="%d" class="px" font-size="12" fill="%s">Kurdish for “%s”</text>`,
			float64(pad)+textWidth(t.Name, 24, geist600)+12, nameY, ash, esc(t.Meaning))
	}
	summary := wrap(t.Summary, 16, w-2*pad, geist400)
	if len(summary) > 2 {
		summary = []string{summary[0], clipSans(strings.Join(summary[1:], " "), 16, w-2*pad)}
	}
	b.WriteString(lines(pad, float64(nameY+30), 22, "sans", dust, 16, summary))
	fmt.Fprintf(&b, `<text x="%d" y="%d" class="px" font-size="12" fill="%s">$ man %s</text>`, pad, h-pad+4, ash, esc(t.Name))
	return svgDoc(w, h, t.Name+": "+t.Summary, fontCSS(fPixel, fSans, fBold), b.String())
}

type event struct {
	Slug, Title, Location string
	Start                 time.Time
}

// board is the site's departure board: the next events, as a split-flap
// board would list them.
func board(events []event, now time.Time) string {
	const (
		w     = 1200
		top   = 52
		row   = 54
		pad   = 28
		size  = 16
		label = 12
	)
	amed := time.FixedZone("Amed", 3*3600)
	cols := []int{pad, 130, 230, 620, 1010}
	h := top + max(len(events), 1)*row
	var b strings.Builder
	fmt.Fprintf(&b, `<rect x=".5" y=".5" width="%d" height="%d" rx="12" fill="%s" stroke="#fff" stroke-opacity=".1"/>`, w-1, h-1, void)
	for i, l := range []string{"day", "time", "event", "where", "status"} {
		fmt.Fprintf(&b, `<text x="%d" y="32" class="px" font-size="%d" fill="%s">%s</text>`, cols[i], label, ash, l)
	}
	fmt.Fprintf(&b, `<path d="M0 %d.5H%d" stroke="#fff" stroke-opacity=".1"/>`, top, w)
	if len(events) == 0 {
		fmt.Fprintf(&b, `<text x="%d" y="%d" class="px" font-size="%d" fill="%s">Nothing on the board yet. See happyhacking.space/events</text>`, pad, top+34, size, dust)
	}
	local := now.In(amed)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, amed)
	for i, e := range events {
		y := top + i*row + 34
		s := e.Start.In(amed)
		days := int(time.Date(s.Year(), s.Month(), s.Day(), 0, 0, 0, 0, amed).Sub(today).Hours() / 24)
		status, color := fmt.Sprintf("in %d days", days), ash
		switch days {
		case 0:
			status, color = "today", flag
		case 1:
			status, color = "tomorrow", flag
		}
		fmt.Fprintf(&b, `<text y="%d" class="px" font-size="%d">`+
			`<tspan x="%d" fill="%s">%s</tspan><tspan x="%d" fill="%s">%s</tspan>`+
			`<tspan x="%d" fill="%s">%s</tspan><tspan x="%d" fill="%s">%s</tspan>`+
			`<tspan x="%d" fill="%s">%s</tspan></text>`,
			y, size,
			cols[0], dust, strings.ToUpper(s.Format("Mon 02")),
			cols[1], flag, s.Format("15:04"),
			cols[2], mortar, esc(clip(e.Title, size, float64(cols[3]-cols[2]-24))),
			cols[3], dust, esc(clip(e.Location, size, float64(cols[4]-cols[3]-24))),
			cols[4], color, strings.ToUpper(status))
		if i < len(events)-1 {
			fmt.Fprintf(&b, `<path d="M0 %d.5H%d" stroke="#fff" stroke-opacity=".06"/>`, top+(i+1)*row, w)
		}
	}
	return svgDoc(w, h, "Upcoming events at Happy Hacking Space", fontCSS(fPixel), b.String())
}

// activity is the site's ActivityGrid: one square a day, brighter for more
// pull requests merged by people that day.
func activity(days map[string]int, now time.Time, weeks int) string {
	const (
		cell, gap = 17, 3
		pad       = 28
	)
	w := 2*pad + weeks*(cell+gap) - gap
	h := pad + 7*(cell+gap) - gap + 52
	amed := time.FixedZone("Amed", 3*3600)
	last := now.In(amed)
	end := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	monday := end.Add(-time.Duration((int(last.Weekday())+6)%7) * day)
	start := monday.Add(-time.Duration(weeks-1) * 7 * day)
	total, most := 0, 1
	for _, c := range days {
		total += c
		most = max(most, c)
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<rect x=".5" y=".5" width="%d" height="%d" rx="12" fill="%s" stroke="#fff" stroke-opacity=".1"/>`, w-1, h-1, basalt)
	for wk := 0; wk < weeks; wk++ {
		for d := 0; d < 7; d++ {
			t := start.Add(time.Duration(wk*7+d) * day)
			if t.After(end) {
				continue
			}
			key := t.Format("2006-01-02")
			fill := `fill="#fff" fill-opacity=".05"`
			if c := days[key]; c > 0 {
				fill = fmt.Sprintf(`fill="%s" fill-opacity="%.2f"`, flag, 0.25+0.75*math.Sqrt(float64(c)/float64(most)))
			}
			fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="2" %s><title>%s: %d merged</title></rect>`,
				pad+wk*(cell+gap), pad+d*(cell+gap), cell, cell, fill, key, days[key])
		}
	}
	caption := fmt.Sprintf("%d pull requests merged by people in %d weeks. One square, one day.", total, weeks)
	fmt.Fprintf(&b, `<text x="%d" y="%d" class="px" font-size="13" fill="%s">%s</text>`, pad, h-pad+4, ash, esc(caption))
	return svgDoc(w, h, caption, fontCSS(fPixel), b.String())
}

// statement is the site's one solid-yellow block, used once: the invitation.
func statement() string {
	const (
		w, h = 1200, 330
		pad  = 64
	)
	body := "That is the whole application. Join the community on WhatsApp to hear about the next meetup, then come say hi. Beginners are the point."
	return svgDoc(w, h, "Show up once. "+body, fontCSS(fDot, fPixel, fSans),
		fmt.Sprintf(`<rect width="%d" height="%d" rx="24" fill="%s"/>`, w, h, flag)+
			fmt.Sprintf(`<text x="%d" y="%d" class="px" font-size="14" fill="%s" fill-opacity=".7">join.happyhacking.space</text>`, pad, pad+10, basalt)+
			fmt.Sprintf(`<text x="%d" y="%d" class="dot" font-size="88" fill="%s">Show up once.</text>`, pad-4, pad+100, basalt)+
			lines(pad, pad+164, 32, "sans", basalt, 22, wrap(body, 22, 760, geist400)))
}
