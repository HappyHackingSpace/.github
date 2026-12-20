package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	gh "github.com/google/go-github/v73/github"
)

// Monday midnight in Amed, the week of the first HHS gathering.
var oakStart = time.Date(2022, 6, 19, 21, 0, 0, 0, time.UTC)

func oakWeek(t time.Time) int { return max(0, int(t.Sub(oakStart)/(7*24*time.Hour))) }

type merge struct {
	Week    int    `json:"week"`
	Repo    string `json:"repo"`
	id      int64
	at      time.Time
	created time.Time
}

// GitHub search caps each query at 1,000 results. Split busy periods into
// disjoint UTC date ranges so an active year never truncates earlier growth.
func searchMerges(ctx context.Context, client *gh.Client, from, until time.Time, results map[int64]merge) error {
	query := fmt.Sprintf("org:%s is:public is:pr is:merged merged:%s..%s -author:app/dependabot -author:app/github-actions", org, from.Format(time.DateOnly), until.AddDate(0, 0, -1).Format(time.DateOnly))
	opts := &gh.SearchOptions{Sort: "created", Order: "desc", ListOptions: gh.ListOptions{PerPage: 100}}
	for {
		data, resp, err := client.Search.Issues(ctx, query, opts)
		if err != nil {
			return err
		}
		if data.GetIncompleteResults() {
			return fmt.Errorf("incomplete public merge history")
		}
		if data.GetTotal() > 1000 {
			days := int(until.Sub(from) / (24 * time.Hour))
			if days <= 1 {
				return fmt.Errorf("too many merges on %s", from.Format(time.DateOnly))
			}
			mid := from.AddDate(0, 0, days/2)
			if err := searchMerges(ctx, client, from, mid, results); err != nil {
				return err
			}
			return searchMerges(ctx, client, mid, until, results)
		}
		for _, issue := range data.Issues {
			user := issue.GetUser()
			login := strings.ToLower(user.GetLogin())
			if user.GetType() != "User" || excluded(login) || banned(login) {
				continue
			}
			at := issue.GetClosedAt().Time
			if at.IsZero() || issue.GetRepositoryURL() == "" {
				continue
			}
			results[issue.GetID()] = merge{Week: oakWeek(at), Repo: path.Base(issue.GetRepositoryURL()), id: issue.GetID(), at: at, created: issue.GetCreatedAt().Time}
		}
		if resp.NextPage == 0 {
			return nil
		}
		opts.Page = resp.NextPage
	}
}

func banned(login string) bool {
	for _, name := range strings.Split(os.Getenv("BANNED_GITHUB_USERS"), ",") {
		if strings.EqualFold(login, strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

func renderOak(ctx context.Context, merges map[int64]merge, events []siteEvent, now time.Time) ([]byte, error) {
	list := make([]merge, 0, len(merges))
	for _, m := range merges {
		list = append(list, m)
	}
	// Match the website's order within each week, including equal timestamps.
	sort.Slice(list, func(i, j int) bool {
		if list[i].created.Equal(list[j].created) {
			return list[i].id > list[j].id
		}
		return list[i].created.After(list[j].created)
	})
	input, err := json.Marshal(struct {
		Weeks  int         `json:"weeks"`
		Merges []merge     `json:"merges"`
		Events []siteEvent `json:"events"`
	}{oakWeek(now) + 1, list, events})
	if err != nil {
		return nil, err
	}
	// The renderer only needs anonymous week/repository pairs and public
	// event data. Do not forward credentials to the child process.
	cmd := exec.CommandContext(ctx, "node", "scripts/oak/render.mjs")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stderr = os.Stderr
	return cmd.Output()
}

type oakFeed struct {
	client        *gh.Client
	mu            sync.Mutex
	checked, full time.Time
	merges        map[int64]merge
	cache         eventCache
	events        []siteEvent
	image         []byte
}

func (f *oakFeed) read(ctx context.Context, now time.Time) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if now.Sub(f.checked) < time.Minute && oakWeek(now) == oakWeek(f.checked) {
		return f.image, nil
	}
	from := oakStart.Truncate(24 * time.Hour)
	today := now.UTC().Truncate(24 * time.Hour)
	next := map[int64]merge{}
	full := now.Sub(f.full) >= time.Hour
	if !full {
		// Most minutes only yesterday and today need checking. An hourly
		// reconciliation also handles deleted or newly private repositories.
		from = today.AddDate(0, 0, -1)
		for id, m := range f.merges {
			if m.at.Before(from) {
				next[id] = m
			}
		}
	}
	if err := searchMerges(ctx, f.client, from, today.AddDate(0, 0, 1), next); err != nil {
		return nil, err
	}
	if len(next) == 0 {
		return nil, fmt.Errorf("no public merges, keeping previous oak")
	}
	cache, events, err := siteEvents(ctx, f.client, f.cache, now)
	if err != nil {
		return nil, fmt.Errorf("website events: %w", err)
	}
	if !maps.Equal(next, f.merges) || !slices.Equal(events, f.events) || oakWeek(now) != oakWeek(f.checked) {
		svg, err := renderOak(ctx, next, events, now)
		if err != nil {
			return nil, err
		}
		f.image = svg
	}
	if full {
		f.full = now
	}
	f.checked, f.merges = now, next
	f.cache, f.events = cache, events
	return f.image, nil
}

func oakTag(svg []byte) string { return fmt.Sprintf(`"%x"`, sha256.Sum256(svg)) }

func (f *oakFeed) serveOak(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	svg, err := f.read(ctx, time.Now())
	if err != nil {
		log.Printf("Oak refresh: %v", err)
		http.Error(w, "Oak data unavailable", http.StatusServiceUnavailable)
		return
	}
	tag := oakTag(svg)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", tag)
	if tag == r.Header.Get("If-None-Match") {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write(svg)
}
