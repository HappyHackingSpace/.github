package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	gh "github.com/google/go-github/v73/github"
)

// featured mirrors the curated tools on happyhacking.space (src/lib/projects.ts),
// with the site's English copy.
var featured = []tool{
	{Name: "vt", Repo: "vt", Summary: "Spin up intentionally vulnerable labs like DVWA, Juice Shop and WebGoat from your terminal."},
	{Name: "sindoq", Repo: "sindoq", Meaning: "box", Summary: "One API to run untrusted, AI-generated code in Docker, Podman, gVisor, Firecracker, Kubernetes or the cloud."},
	{Name: "gakido", Repo: "gakido", Summary: "A fast Python HTTP client that impersonates real browsers over HTTP/1.1, 2 and 3."},
	{Name: "dît", Repo: "dit", Meaning: "found", Summary: "Tells you what an HTML page, form and each of its fields are for, using machine learning."},
	{Name: "funURL", Repo: "funURL", Summary: "A Swiss Army knife for URLs: parse, validate, modify, encode, decode and dedupe."},
	{Name: "pîrebok", Repo: "pirebok", Meaning: "witch", Summary: "A guided adversarial fuzzer that evolves payloads with evolutionary search."},
	{Name: "metamaska", Repo: "metamaska", Summary: "Classifies malicious payloads: SQL injection, XSS, path traversal and command injection."},
	{Name: "witness", Repo: "witness", Summary: "Captures web evidence and seals it with cryptographic integrity, so you can prove you saw it."},
	{Name: "osmctl", Repo: "osmctl", Summary: "OpenStreetMap from the terminal: read, search, edit and contribute back to the map."},
	{Name: "hush", Repo: "hush", Summary: "An invisible teleprompter in your MacBook notch that follows your voice. Runs locally."},
}

// Accounts that are tooling, not people. The site uses the same list.
var automation = map[string]bool{"actions-user": true, "claude": true, "copilot": true, "gitbutler-client": true, "web-flow": true, "dependabot": true, "renovate": true, "coderabbitai": true}

// banned holds people the community has asked to leave out. It comes from the
// environment, never the repository, like BANNED_GITHUB_USERS on the site.
var banned = func() map[string]bool {
	m := map[string]bool{}
	for _, s := range strings.Split(os.Getenv("BANNED_GITHUB_USERS"), ",") {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			m[s] = true
		}
	}
	return m
}()

func isPerson(login string) bool {
	l := strings.ToLower(login)
	return l != "" && !strings.HasSuffix(l, "[bot]") && !automation[l] && !banned[l]
}

// mergedDays counts pull requests merged by people per day (UTC+3) since `since`.
// Search returns at most 1,000 results a query, so it asks a month at a time.
func mergedDays(ctx context.Context, client *gh.Client, org string, since, now time.Time) (map[string]int, error) {
	amed := time.FixedZone("Amed", 3*3600)
	days := map[string]int{}
	for from := since; from.Before(now); from = from.AddDate(0, 1, 0) {
		to := from.AddDate(0, 1, -1)
		if to.After(now) {
			to = now
		}
		q := fmt.Sprintf("org:%s is:public is:pr is:merged merged:%s..%s -author:app/dependabot -author:app/github-actions",
			org, from.Format("2006-01-02"), to.Format("2006-01-02"))
		opt := &gh.SearchOptions{ListOptions: gh.ListOptions{PerPage: 100}}
		for {
			res, resp, err := client.Search.Issues(ctx, q, opt)
			if err != nil {
				return nil, err
			}
			for _, is := range res.Issues {
				if isPerson(is.GetUser().GetLogin()) && is.ClosedAt != nil {
					days[is.GetClosedAt().In(amed).Format("2006-01-02")]++
				}
			}
			if resp.NextPage == 0 {
				break
			}
			opt.Page = resp.NextPage
		}
	}
	return days, nil
}

// upcoming reads the next events from the site, which already expands the
// recurring series.
func upcoming(ctx context.Context) ([]event, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://happyhacking.space/api/live", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("live api: %s", resp.Status)
	}
	var live struct {
		Events []struct {
			Slug, Title, Location string
			Start                 int64
		}
	}
	if err := json.NewDecoder(resp.Body).Decode(&live); err != nil {
		return nil, err
	}
	var out []event
	for _, e := range live.Events {
		out = append(out, event{Slug: e.Slug, Title: e.Title, Location: e.Location, Start: time.UnixMilli(e.Start)})
	}
	return out, nil
}
