package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gh "github.com/google/go-github/v73/github"
)

func TestOakRefresh(t *testing.T) {
	t.Chdir("..")
	t.Setenv("BANNED_GITHUB_USERS", "blocked")
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	var calls, files, searches int
	const repo = "https://api.github.com/repos/HappyHackingSpace/example"
	pr := func(id int, who, at string) string {
		return fmt.Sprintf(`{"id":%d,"user":{"type":"User","login":%q},"repository_url":%q,"closed_at":%q}`, id, who, repo, at)
	}
	client := gh.NewClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var body string
		switch r.URL.Path {
		case "/search/issues":
			searches++
			q := r.URL.Query().Get("q")
			if !strings.Contains(q, "org:HappyHackingSpace is:public is:pr is:merged") {
				t.Fatalf("unexpected query %s", q)
			}
			switch searches {
			case 1:
				body = `{"total_count":3,"items":[` + pr(1, "amy", "2025-06-01T17:30:00Z") + "," + pr(2, "app[bot]", "2026-01-01T11:00:00Z") + "," + pr(3, "blocked", "2026-12-19T15:00:00Z") + `]}`
			case 2, 3:
				if !strings.Contains(q, "merged:2026-12-19..2026-12-20") {
					t.Fatal("expected an incremental query")
				}
				body = `{"total_count":1,"items":[` + pr(4, "sam", "2026-12-20T15:00:02Z") + `]}`
			default:
				body = `{"incomplete_results":true}`
			}
		case "/repos/HappyHackingSpace/site/git/trees/main":
			body = `{"tree":[{"type":"blob","path":"content/events/past/first.md","sha":"first"},{"type":"blob","path":"content/events/upcoming/second.md","sha":"second"},{"type":"blob","path":"content/events/past/removed.md","sha":"removed"},{"type":"blob","path":"secret.txt","sha":"other"}]}`
		case "/repos/HappyHackingSpace/site/git/blobs/first":
			files++
			body = "---\ntitle: \"HHS Weekly\"\nstart: \"2026-12-19 21:00:00\"\nrecurringId: \"test\"\n---\n"
		case "/repos/HappyHackingSpace/site/git/blobs/second":
			files++
			body = "---\ntitle: \"Local Workshop\"\nstart: \"2026-12-20 18:02:00\"\n---\n"
		case "/repos/HappyHackingSpace/site/git/blobs/removed":
			files++
			body = "---\nisCanceled: true\n---\n"
		default:
			t.Fatalf("unexpected call %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	feed := oakFeed{client: client}
	get := func(offset time.Duration, want string) []byte {
		t.Helper()
		img, err := feed.read(context.Background(), now.Add(offset))
		if err != nil {
			t.Fatal(err)
		}
		var root struct{ XMLName xml.Name }
		if err := xml.Unmarshal(img, &root); err != nil || root.XMLName.Local != "svg" {
			t.Fatalf("invalid SVG: %v", err)
		}
		if !bytes.Contains(img, []byte(want)) || bytes.Contains(img, []byte("blocked")) || bytes.Contains(img, []byte("<script")) {
			t.Fatalf("wrong oak data, want %s", want)
		}
		return img
	}
	initial := get(0, "1 merged pull request")
	if len(feed.events) != 1 || feed.events[0].Kind != "meetup" || len(feed.merges) != 1 {
		t.Fatal("wrong historical data")
	}
	before := calls
	if !bytes.Equal(initial, get(time.Second, "1 merged pull request")) || before != calls {
		t.Fatal("a second tab triggered a new poll")
	}
	pushed := get(time.Minute, "2 merged pull requests")
	workshop := get(2*time.Minute, "2 events")
	if files != 3 || len(feed.events) != 2 || feed.events[0].Kind != "workshop" {
		t.Fatal("event filtering or caching failed")
	}
	geometry := func(b []byte) string { _, tail, _ := strings.Cut(string(b), `<g class="tree">`); return tail }
	if geometry(initial) == geometry(pushed) || geometry(pushed) == geometry(workshop) {
		t.Fatal("new merges and events must change the actual tree")
	}
	if _, err := feed.read(context.Background(), now.Add(3*time.Minute)); err == nil || !bytes.Equal(feed.image, workshop) {
		t.Fatal("incomplete searches must preserve the previous oak")
	}
	req := httptest.NewRequest("GET", "/api/oak.svg", nil)
	feed.checked = time.Now()
	req.Header.Set("If-None-Match", oakTag(workshop))
	out := httptest.NewRecorder()
	feed.serveOak(out, req)
	if out.Code != http.StatusNotModified || out.Body.Len() != 0 {
		t.Error("unchanged oak was retransmitted")
	}
}

func TestOakSplitsLargeSearch(t *testing.T) {
	expected := []string{"2026-12-01..2026-12-04", "2026-12-01..2026-12-02", "2026-12-03..2026-12-04"}
	i := 0
	client := gh.NewClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		if i >= len(expected) || !strings.Contains(r.URL.Query().Get("q"), "merged:"+expected[i]) {
			t.Fatalf("unexpected search range %v", r.URL)
		}
		body := `{"total_count":0,"items":[]}`
		if i == 0 {
			body = `{"total_count":1001,"items":[]}`
		}
		i++
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := searchMerges(context.Background(), client, from, from.AddDate(0, 0, 4), map[int64]merge{}); err != nil || i != len(expected) {
		t.Fatalf("expected both halves of the history, requests=%d, err=%v", i, err)
	}
}
