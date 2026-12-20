package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gh "github.com/google/go-github/v73/github"
)

func TestLiveActivity(t *testing.T) {
	now := time.Date(2026, 12, 20, 20, 57, 0, 0, time.UTC)
	var listings, histories int
	const commit = `{"commit":{"committer":{"date":"2026-12-20T15:00:00Z"}}}`
	client := gh.NewClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/orgs/HappyHackingSpace/repos":
			listings++
			if listings == 4 {
				return nil, fmt.Errorf("temporary outage")
			}
			body = fmt.Sprintf(`[{"name":"demo","stargazers_count":%d,"pushed_at":"2026-12-20T15:0%d:00Z"}]`, listings, listings/3)
		case "/repos/HappyHackingSpace/demo/commits":
			histories++
			body = "[" + commit + "]"
			if listings >= 3 {
				body = "[" + commit + "," + commit + "]"
			}
		default:
			t.Fatalf("unexpected request: %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	feed := projectFeed{client: client}
	check := func(offset time.Duration, wantListings, wantHistories, stars, commits, day int, fail bool) {
		t.Helper()
		repos, checked, err := feed.read(context.Background(), now.Add(offset))
		if (err != nil) != fail || listings != wantListings || histories != wantHistories || len(repos) != 1 {
			t.Fatalf("after %s: listings=%d histories=%d rows=%v err=%v", offset, listings, histories, repos, err)
		}
		if repos[0].Stars != stars || repos[0].RecentCommits != commits || repos[0].Daily[day] != commits {
			t.Fatalf("after %s: unexpected metadata or commits: %+v", offset, repos[0])
		}
		if fail && !checked.Equal(now.Add(2*time.Minute)) {
			t.Fatal("a failed refresh changed the last successful check")
		}
	}
	check(0, 1, 1, 1, 1, 29, false)
	check(time.Second, 1, 1, 1, 1, 29, false)               // Another tab shares the poll.
	check(time.Minute, 2, 1, 2, 1, 29, false)               // Only stars changed.
	check(2*time.Minute, 3, 2, 3, 2, 29, false)             // New push.
	check(3*time.Minute, 4, 2, 3, 2, 29, true)              // Retain last good result.
	check(3*time.Minute+time.Second, 5, 3, 5, 2, 28, false) // Midnight in Amed.
}

func TestProjectWindows(t *testing.T) {
	repos := []RepoStats{
		{Name: "monthly", RecentCommits: 10, Daily: [30]int{22: 8, 23: 2}},
		{Name: "weekly", RecentCommits: 4, Daily: [30]int{29: 4}},
	}
	md, charts := renderProjects(repos)
	if !strings.Contains(md, "Last 7 days") || !strings.Contains(string(charts["1.svg"]), "monthly · 10 commits") ||
		!strings.Contains(string(charts["week-1.svg"]), "weekly · 4 commits") || !strings.Contains(string(charts["week-2.svg"]), "monthly · 2 commits") {
		t.Fatalf("expected independent rankings for both windows: %s", md)
	}
	if repos[0].Daily[22] != 8 || repos[0].RecentCommits != 10 {
		t.Fatal("rendering changed the cached 30-day totals")
	}
	feed := projectFeed{checked: time.Now(), projects: repos}
	for _, days := range []string{"7", "30", "0"} {
		out := httptest.NewRecorder()
		feed.serveProjects(out, httptest.NewRequest("GET", "/api/projects?days="+days, nil))
		if days == "0" {
			if out.Code != http.StatusBadRequest {
				t.Fatal("unsupported period was accepted")
			}
			continue
		}
		body := out.Body.String()
		if out.Code != http.StatusOK || out.Header().Get("X-Checked-At") == "" || !strings.Contains(body, "in "+days+" days") ||
			strings.Contains(body, "./projects/") || strings.Count(body, "data:image/svg+xml;base64,") != 2 || !strings.Contains(body, "<table>") {
			t.Fatalf("expected a self-contained live response for %s days", days)
		}
	}
}

func TestProjectsOnlyPreservesWall(t *testing.T) {
	dir := t.TempDir()
	const source = "Intro\n<!-- PROJECTS_START -->\nold\n<!-- PROJECTS_END -->\n"
	const people = "<!-- CONTRIBUTORS_START -->\nSaved contributors\n<!-- CONTRIBUTORS_END -->\n"
	path := filepath.Join(dir, "README.md")
	if err := os.WriteFile(path, []byte(source+people), 0644); err != nil {
		t.Fatal(err)
	}
	data := snapshot{Projects: []RepoStats{{Name: "new", RecentCommits: 2, Daily: [30]int{29: 2}}}}
	refresh := func() string {
		t.Helper()
		if err := updateProfile(context.Background(), dir, data); err != nil {
			t.Fatal(err)
		}
		result, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(result)
	}
	first := refresh()
	if !strings.HasSuffix(first, people) || !strings.Contains(first, "week-1.svg") || first != refresh() {
		t.Fatal("a project refresh should preserve the wall and avoid changes when repeated")
	}
}
