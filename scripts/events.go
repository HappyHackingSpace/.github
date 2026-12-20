package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	gh "github.com/google/go-github/v73/github"
)

// Keep only the fields needed to grow the oak, indexed by the event file's
// Git blob ID. Every poll checks the site's current file list for changes.
//
//go:embed oak/events.json
var cachedEvents []byte

type siteEvent struct {
	Start int64  `json:"start"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
}
type eventCache map[string]siteEvent

var eventPath = regexp.MustCompile(`^content/events/(past|upcoming|recurring)/[^/]+\.md$`)
var hackathon = regexp.MustCompile(`(?i)hackathon|code ?jam|ctf`)
var workshop = regexp.MustCompile(`(?i)workshop|atölye`)

// Match site/src/lib/event-schema.mjs (flat scalar frontmatter) and
// site/src/lib/spacetime.ts. The site stores times in Amed local time.
func parseEvent(raw []byte, file string) (siteEvent, error) {
	text := strings.ReplaceAll(strings.TrimPrefix(string(raw), "\ufeff"), "\r\n", "\n")
	head, ok := strings.CutPrefix(text, "---\n")
	head, _, end := strings.Cut(head, "\n---")
	if !ok || !end {
		return siteEvent{}, fmt.Errorf("missing frontmatter in %s", file)
	}
	fields := map[string]string{}
	for line := range strings.SplitSeq(head, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		if val == "null" || val == "~" {
			continue
		}
		if s, err := strconv.Unquote(val); err == nil {
			val = s
		}
		fields[strings.TrimSpace(key)] = val
	}
	if fields["isCanceled"] == "true" {
		return siteEvent{}, nil
	}
	when := fields["start"]
	if when == "" {
		when = fields["next"]
	}
	at, err := time.ParseInLocation(time.DateTime, when, time.FixedZone("Amed", 3*3600))
	if err != nil {
		return siteEvent{}, fmt.Errorf("%s: %w", file, err)
	}
	e := siteEvent{Start: at.Unix(), Kind: "event", Name: fields["slug"]}
	if e.Name == "" {
		e.Name = strings.TrimSuffix(path.Base(file), ".md")
	}
	switch {
	case hackathon.MatchString(fields["title"]):
		e.Kind = "hackathon"
	case workshop.MatchString(fields["title"]):
		e.Kind = "workshop"
	case fields["recurringId"] != "" || fields["cadence"] != "":
		e.Kind = "meetup"
		if fields["title"] != "" {
			e.Name = fields["title"]
		}
	}
	return e, nil
}

func siteEvents(ctx context.Context, client *gh.Client, cached eventCache, now time.Time) (eventCache, []siteEvent, error) {
	if cached == nil {
		if err := json.Unmarshal(cachedEvents, &cached); err != nil {
			return nil, nil, err
		}
	}
	tree, _, err := client.Git.GetTree(ctx, org, "site", "main", true)
	if err != nil {
		return nil, nil, err
	}
	if tree.GetTruncated() {
		return nil, nil, fmt.Errorf("incomplete site tree")
	}
	next := eventCache{}
	var events []siteEvent
	for _, entry := range tree.Entries {
		file, key := entry.GetPath(), entry.GetSHA()
		if !eventPath.MatchString(file) || path.Base(file) == "README.md" || entry.GetType() != "blob" {
			continue
		}
		e, ok := cached[key]
		if !ok {
			raw, _, err := client.Git.GetBlobRaw(ctx, org, "site", key)
			if err != nil {
				return nil, nil, err
			}
			e, err = parseEvent(raw, file)
			if err != nil {
				return nil, nil, err
			}
		}
		next[key] = e
		if e.Start > 0 && e.Start <= now.Unix() {
			events = append(events, e)
		}
	}
	if len(events) == 0 {
		return nil, nil, fmt.Errorf("no past events returned by the HHS site")
	}
	// Same ordering as getPast() on the website.
	sort.SliceStable(events, func(i, j int) bool { return events[i].Start > events[j].Start })
	return next, events, nil
}
