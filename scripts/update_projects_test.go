package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	gh "github.com/google/go-github/v73/github"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestActivity(t *testing.T) {
	t.Setenv("BANNED_GITHUB_USERS", " hidden ,Other")
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	since := time.Date(2026, 9, 30, 21, 0, 0, 0, time.UTC)
	client := gh.NewClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		headers := http.Header{}
		q := r.URL.Query()
		switch r.URL.Path {
		case "/orgs/HappyHackingSpace/repos":
			switch q.Get("type") {
			case "public":
				body = `[{"name":"vt"},{"name":"private","private":true},{"name":"old","archived":true},{"name":".github"},{"name":"fork","fork":true}]`
			case "private":
				body = `[{"name":"secret-app","private":true,"size":1},{"name":"secret-fork","private":true,"fork":true}]`
			default:
				t.Errorf("unexpected repository type %q", q.Get("type"))
			}
		case "/repos/HappyHackingSpace/secret-app/contributors":
			body = `[{"login":"sam","id":2,"type":"User","contributions":3},{"login":"inside","id":11,"type":"User","contributions":4}]`
		case "/repos/HappyHackingSpace/secret-app/commits":
			body = `[{"author":{"login":"inside"},"commit":{"committer":{"date":"2026-10-03T00:00:00Z"}}},{"author":{"login":"sam"},"commit":{"committer":{"date":"2026-10-04T00:00:00Z"}}}]`
		case "/repos/HappyHackingSpace/secret-app/issues":
			body = `[]`
		case "/repos/HappyHackingSpace/old/contributors":
			body = `[{"login":"alumni","id":7,"type":"User","contributions":1}]`
		case "/repos/HappyHackingSpace/vt/contributors":
			body = `[{"login":"sam","id":2,"type":"User","contributions":5},{"login":"Copilot","id":8,"type":"User"},{"login":"Hidden","id":10,"type":"User"},{"login":"bot","id":12,"type":"Bot"}]`
		case "/repos/HappyHackingSpace/vt/commits":
			body = `[{"author":{"login":"sam"},"commit":{"committer":{"date":"2026-10-01T02:00:00Z"}}},{"author":null,"commit":{"committer":{"date":"2026-10-29T21:00:00Z"}}},{"author":{"login":"build[bot]"},"commit":{"committer":{"date":"2026-10-29T20:59:59Z"}}},{"author":{"login":"sam"},"commit":{"committer":{"date":"2026-05-01T00:00:00Z"}}}]`
		case "/repos/HappyHackingSpace/vt/issues":
			if q.Get("since") != startOfYear(now).Format(time.RFC3339) || q.Get("state") != "all" {
				t.Errorf("wrong issue query: %v", q)
			}
			if q.Get("page") == "2" {
				body = `[{"user":{"login":"Sam"},"created_at":"2026-09-16T00:00:00Z","updated_at":"2026-10-05T00:00:00Z","pull_request":{}}]`
			} else {
				headers.Set("Link", `<https://api.github.com/repos/HappyHackingSpace/vt/issues?page=2>; rel="next"`)
				body = `[{"user":{"login":"sam"},"created_at":"2026-10-02T00:00:00Z"},
				         {"user":{"login":"old"},"created_at":"2026-08-04T00:00:00Z"}]`
			}
		default:
			t.Fatalf("unexpected request: %s", r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: headers, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	data, err := collect(context.Background(), client, client, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Faces) != 3 || data.Faces["sam"] != 2 || data.Faces["alumni"] != 7 || data.Faces["inside"] != 11 {
		t.Fatalf("unexpected wall %v", data.Faces)
	}
	if len(data.AllTime) != 3 || data.AllTime["sam"].Commits != 8 || data.AllTime["inside"].Commits != 4 || data.AllTime["alumni"].Commits != 1 {
		t.Fatalf("unexpected all-time totals %+v", data.AllTime)
	}
	if len(data.Projects) != 1 || data.Projects[0].Name != "vt" {
		t.Fatalf("unexpected repositories %+v", data.Projects)
	}
	stats := data.Projects[0]
	if stats.RecentCommits != 3 || stats.Daily[0] != 1 || stats.Daily[28] != 1 || stats.Daily[29] != 1 {
		t.Fatalf("incorrect days %+v", stats)
	}
	people := data.People
	sam := people["sam"]
	if len(people) != 2 || sam == nil || sam.Commits != 2 || sam.PRs != 1 || sam.Issues != 1 || people["inside"].Commits != 1 {
		t.Fatalf("unexpected contributors %v, sam %+v", people, sam)
	}
	if !startOfWindow(now).Equal(since) || !startOfYear(now).Equal(time.Date(2025, 10, 30, 21, 0, 0, 0, time.UTC)) {
		t.Fatal("periods must start at midnight in Amed")
	}
	year := data.Year
	if len(year) != 3 || year["sam"].Commits != 3 || year["sam"].PRs != 1 || year["sam"].Issues != 1 || year["inside"].Commits != 1 || year["old"].Issues != 1 {
		t.Fatalf("unexpected 12-month contributors %v", year)
	}
}

func TestProfileSections(t *testing.T) {
	raw, err := os.ReadFile("../profile/README.md")
	if err != nil {
		t.Fatal(err)
	}
	people := contributors{}
	for i := 0; i < 13; i++ {
		login := fmt.Sprintf("user%02d", i)
		people[login] = &ContributorStats{Login: login, Issues: 1}
	}
	users := formatContributorsMarkdown(people, "30 days")
	if !strings.Contains(users, "13 contributors") || !strings.Contains(users, "[user12]") || strings.Index(users, "[user00]") > strings.Index(users, "[user12]") {
		t.Fatal("expected every contributor in the table, ties ordered by login")
	}
	allTime := formatAllTimeMarkdown(contributors{
		"few":  {Login: "Few", ProfileURL: "https://github.com/Few", Commits: 2},
		"many": {Login: "many", ProfileURL: "https://github.com/many", Commits: 40},
	})
	if !strings.Contains(allTime, "2 contributors of all time") || !strings.Contains(allTime, "| [Few](https://github.com/Few) | 2 commits |") || strings.Index(allTime, "[many]") > strings.Index(allTime, "[Few]") {
		t.Fatalf("expected an all-time table ordered by commits, got:\n%s", allTime)
	}
	projects, _ := renderProjects([]RepoStats{{Name: "example", RecentCommits: 5}})
	for name, content := range map[string]string{"CONTRIBUTORS": users, "PROJECTS": projects} {
		once, err := replaceSection(string(raw), name, content)
		if err != nil {
			t.Fatal(err)
		}
		twice, err := replaceSection(once, name, content)
		if err != nil || once != twice || strings.Count(twice, content) != 1 || !strings.Contains(twice, "./header.svg") || !strings.Contains(twice, "./fridays.svg") || !strings.Contains(twice, "./rules.svg") {
			t.Fatalf("%s refresh must be repeatable and preserve the surrounding profile", name)
		}
	}
	if _, err := replaceSection("<!-- PROJECTS_START -->", "PROJECTS", projects); err == nil {
		t.Error("missing end marker should fail before writing")
	}
}

func TestActivityText(t *testing.T) {
	c := ContributorStats{Commits: 2, PRs: 1}
	if got := c.activity(); got != "2 commits · 1 PR" {
		t.Fatalf("unexpected activity: %q", got)
	}
}

func TestProjectRows(t *testing.T) {
	repos := []RepoStats{
		{Name: "vt-templates", RecentCommits: 3, Daily: [30]int{2, 1}},
		{Name: "vt", RecentCommits: 1, Daily: [30]int{1}},
		{Name: "zz", RecentCommits: 2},
		{Name: "aa", RecentCommits: 2, Description: "a < b & c"},
		{Name: "dd", RecentCommits: 1},
		{Name: "cc", RecentCommits: 1},
		{Name: "ee", RecentCommits: 1},
	}
	top := mostActive(repos)
	if len(top) != 5 || top[0].Name != "vt" || top[0].RecentCommits != 4 || top[0].Daily[0] != 3 || top[1].Name != "aa" {
		t.Fatalf("wrong grouping or ordering: %+v", top)
	}
	md, files := renderProjects(repos)
	if len(files) != 5 || !strings.Contains(md, "[vt-templates]") || !strings.Contains(md, "[ee]") || !strings.Contains(md, "a &lt; b &amp; c") {
		t.Fatal("expected five images, escaped descriptions and links to every active repository")
	}
	for name, svg := range files {
		var v struct{ XMLName xml.Name }
		if err := xml.Unmarshal(svg, &v); err != nil || v.XMLName.Local != "svg" {
			t.Errorf("%s is not valid SVG: %v", name, err)
		}
	}
	// A new push can change which repositories get a row.
	repos[len(repos)-1].RecentCommits = 22
	if mostActive(repos)[0].RecentCommits != 22 {
		t.Error("ranking did not change")
	}
}

func TestMosaic(t *testing.T) {
	if _, err := mosaic(nil); err == nil {
		t.Fatal("empty avatar data should not replace the contributor wall")
	}
	photo := image.NewGray(image.Rect(0, 0, 8, 8))
	data, err := mosaic([]image.Image{photo})
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 1920, 768) {
		t.Fatalf("wrong dimensions: %v", img.Bounds())
	}
	if r, g, b, _ := img.At(840, 260).RGBA(); r < 60000 || g < 50000 || b > 18000 {
		t.Error("expected the face's yellow left eye")
	}
	if r, _, _, _ := img.At(50, 50).RGBA(); r > 1000 {
		t.Error("expected a black avatar at the corner")
	}
}
