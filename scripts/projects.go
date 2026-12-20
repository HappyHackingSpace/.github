package main

import (
	"fmt"
	"hash/fnv"
	"html"
	"math/bits"
	"slices"
	"sort"
	"strings"
)

// Group related repositories on the chart. The table lists them separately.
func parentProject(name string) string {
	for _, suffix := range []string{"-templates", "-site"} {
		if base, ok := strings.CutSuffix(name, suffix); ok {
			return base
		}
	}
	return ""
}

func mostActive(repos []RepoStats) []RepoStats {
	groups := make(map[string]RepoStats)
	for _, r := range repos {
		groups[r.Name] = r
	}
	for child, r := range groups {
		parent := parentProject(child)
		p, found := groups[parent]
		if !found {
			continue
		}
		p.RecentCommits += r.RecentCommits
		p.Stars += r.Stars
		p.Forks += r.Forks
		for day, n := range r.Daily {
			p.Daily[day] += n
		}
		groups[parent] = p
		delete(groups, child)
	}
	var active []RepoStats
	for _, r := range groups {
		if r.RecentCommits > 0 {
			active = append(active, r)
		}
	}
	sort.Slice(active, func(i, j int) bool {
		if active[i].RecentCommits == active[j].RecentCommits {
			return active[i].Name < active[j].Name
		}
		return active[i].RecentCommits > active[j].RecentCommits
	})
	return active[:min(5, len(active))]
}

func (r RepoStats) summary() string {
	var fields []string
	if r.Language != "" {
		fields = append(fields, r.Language)
	}
	for _, item := range []struct {
		n    int
		name string
	}{{r.Stars, "star"}, {r.Forks, "fork"}} {
		if item.n != 1 {
			item.name += "s"
		}
		fields = append(fields, fmt.Sprintf("%d %s", item.n, item.name))
	}
	return strings.Join(fields, "  ·  ")
}

func shorten(s string, limit int) string {
	chars := []rune(s)
	if len(chars) <= limit {
		return s
	}
	return strings.TrimSpace(string(chars[:limit-1])) + "…"
}

func renderProjects(repos []RepoStats) (string, map[string][]byte) {
	md, images := renderWindow(repos, 30)
	md = "Our most active projects over the last 30 days. Each column shows one day of commits.\n\n" + md
	week, weekly := renderWindow(repos, 7)
	if len(weekly) > 0 {
		md += "\n<details>\n<summary>Last 7 days</summary>\n\n" + week + "\n</details>\n"
		for name, svg := range weekly {
			images[name] = svg
		}
	}
	return md, images
}

func renderWindow(repos []RepoStats, days int) (string, map[string][]byte) {
	repos = slices.Clone(repos)
	if days == 7 {
		for i := range repos {
			r := &repos[i]
			r.RecentCommits = 0
			for day, n := range r.Daily {
				if day < len(r.Daily)-days {
					r.Daily[day] = 0
				} else {
					r.RecentCommits += n
				}
			}
		}
	}

	var md strings.Builder
	images := make(map[string][]byte)
	top := mostActive(repos)
	if len(top) == 0 {
		return fmt.Sprintf("No commits in the last %d days.\n", days), images
	}
	md.WriteString("<p>\n")
	for i, r := range top {
		name := fmt.Sprintf("%d.svg", i+1)
		if days == 7 {
			name = "week-" + name
		}
		images[name] = projectRow(r, days)
		alt := fmt.Sprintf("%s · %s · %d commits in %d days", r.Name, r.summary(), r.RecentCommits, days)
		description := strings.Join(strings.Fields(r.Description), " ")
		if description == "" {
			description = alt
		}
		fmt.Fprintf(&md, `  <a href="%s" title="%s"><img src="./projects/%s" width="100%%" alt="%s" /></a>`+"\n", html.EscapeString(r.URL), html.EscapeString(description), name, html.EscapeString(alt))
	}
	md.WriteString("</p>\n\n<details>\n<summary>Activity by repository</summary>\n\n")
	md.WriteString("Today is on the right. Each extra square marks a doubling in daily commits, up to five squares for 16 or more commits.\n\n")
	for _, r := range top {
		var children []string
		for _, repo := range repos {
			if parentProject(repo.Name) == r.Name && repo.RecentCommits > 0 {
				children = append(children, repo.Name)
			}
		}
		if len(children) > 0 {
			sort.Strings(children)
			fmt.Fprintf(&md, "The %s chart also includes %s.\n\n", r.Name, strings.Join(children, " and "))
		}
	}
	fmt.Fprintf(&md, "| Repository | Commits (%dd) | Stars |\n| :--- | ---: | ---: |\n", days)
	sort.Slice(repos, func(i, j int) bool {
		if repos[i].RecentCommits == repos[j].RecentCommits {
			return repos[i].Name < repos[j].Name
		}
		return repos[i].RecentCommits > repos[j].RecentCommits
	})
	for _, r := range repos {
		if r.RecentCommits > 0 {
			fmt.Fprintf(&md, "| [%s](%s) | %d | %d |\n", r.Name, r.URL, r.RecentCommits, r.Stars)
		}
	}
	md.WriteString("\n</details>\n")
	return md.String(), images
}

// A mirrored pixel pattern seeded by the repository name, like the homepage.
func projectMark(name string) string {
	h := fnv.New32a()
	h.Write([]byte(name))
	seed := h.Sum32()
	var cells strings.Builder
	for y := 0; y < 5; y++ {
		for x := 0; x < 3; x++ {
			if seed&(1<<(y*3+x)) == 0 {
				continue
			}
			fmt.Fprintf(&cells, "M%d %dh6v6h-6z", x*8, y*8)
			if x != 2 {
				fmt.Fprintf(&cells, "M%d %dh6v6h-6z", (4-x)*8, y*8)
			}
		}
	}
	return cells.String()
}

func projectRow(r RepoStats, days int) []byte {
	var bars strings.Builder
	step := 240 / days
	for day, count := range r.Daily[len(r.Daily)-days:] {
		// One more lit cell for each doubling, capped at five.
		for level := 0; level < min(5, bits.Len(uint(count))); level++ {
			fmt.Fprintf(&bars, "M%d %dh%dv6h-%dz", day*step, 32-level*8, step-2, step-2)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="900" height="90" viewBox="0 0 900 90">
  <title>%s · %d commits over the last %d days</title>
  <style>
    text { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; fill: #efe9dc }
    .note { fill: #bbb7ae; font-size: 17px }
    .count { font-family: ui-monospace, monospace; font-weight: 600; font-size: 24px; fill: #ffd82b }
    .small { display: none }
    @media (prefers-reduced-motion: no-preference) {
      .scan { animation: sweep 8s linear infinite }
      .mark { animation: pulse 8s ease-out infinite }
    }
    @keyframes sweep {
      0%% { transform:translateX(-40px) }
      65%%,100%% { transform:translateX(240px) }
    }
    @keyframes pulse {
      0%%,14%%,100%% { fill:#ffd82b }
      6%% { fill:#fff5be }
    }
    @media (max-width: 640px) {
      .small { display: inline }
      .wide { display: none }
    }
  </style>
  <defs>
    <pattern id="cells" patternUnits="userSpaceOnUse" width="8" height="8">
      <rect width="6" height="6" fill="#262628"/>
    </pattern>
    <pattern id="bins" patternUnits="userSpaceOnUse" width="%d" height="8">
      <rect width="%d" height="6" fill="#262628"/>
    </pattern>
    <clipPath id="bounds"><rect width="240" height="40"/></clipPath>
    <clipPath id="active"><path d="%s"/></clipPath>
    <linearGradient id="beam">
      <stop stop-color="#ffffff" stop-opacity="0"/>
      <stop offset="1" stop-color="#ffffff" stop-opacity=".8"/>
    </linearGradient>
    <g id="activity" clip-path="url(#bounds)">
      <rect width="%d" height="40" fill="url(#bins)"/>
      <rect class="scan" x="-6" width="38" height="38" fill="url(#beam)" opacity=".16" transform="translate(-40)"/>
      <g clip-path="url(#active)">
        <rect width="240" height="40" fill="#ffd82b"/>
        <rect class="scan" x="-6" width="38" height="40" fill="url(#beam)" transform="translate(-40)"/>
      </g>
    </g>
  </defs>
  <rect width="900" height="90" fill="#0a0a0b" rx="7"/>
  <g transform="translate(22 26)">
    <rect width="40" height="40" fill="url(#cells)"/>
    <path class="mark" d="%s" fill="#ffd82b"/>
  </g>
  <g class="wide">
    <text x="84" y="39" font-size="23" letter-spacing="-.5" font-weight="600">%s</text>
    <text x="84" y="65" class="note">%s</text>
    <use href="#activity" x="476" y="26"/>
    <text x="820" y="43" class="count" text-anchor="end">%d</text>
    <text x="820" y="64" font-size="15" text-anchor="end" style="fill:#a9a59d">commits</text>
  </g>
  <g class="small">
    <text x="84" y="57" font-size="35" font-weight="600" letter-spacing="-1">%s</text>
    <use href="#activity" x="485" y="26"/>
    <text x="827" y="56" text-anchor="end" style="font-size:35px" class="count">%d</text>
  </g>
  <path d="M853 52l15-15m-14 0h14v14" fill="none" stroke="#b6b3aa" stroke-width="2.25"/>
</svg>
`, html.EscapeString(r.Name), r.RecentCommits, days, step, step-2, bars.String(), days*step, projectMark(r.Name), html.EscapeString(shorten(r.Name, 27)), html.EscapeString(shorten(r.summary(), 45)), r.RecentCommits, html.EscapeString(shorten(r.Name, 23)), r.RecentCommits)
	return []byte(b.String())
}
