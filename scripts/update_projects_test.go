package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	gh "github.com/google/go-github/v73/github"
)

// newTestClient returns a GitHub client that talks to a local server where
// listing commits of repo "target" answers with commitsStatus.
func newTestClient(t *testing.T, commitsStatus int) *gh.Client {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/org/target/commits", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(commitsStatus)
		fmt.Fprintf(w, `{"message":"status %d","status":"%d"}`, commitsStatus, commitsStatus)
	})
	mux.HandleFunc("/repos/org/target/issues", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `[{"number":1,"created_at":%q,"user":{"login":"alice"}}]`, now)
	})
	mux.HandleFunc("/repos/org/target/pulls", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `[{"number":2,"updated_at":%q,"user":{"login":"bob"}}]`, now)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client := gh.NewClient(srv.Client())
	base, err := url.Parse(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	client.BaseURL = base
	return client
}

func targetRepos() []*gh.Repository {
	return []*gh.Repository{{Name: gh.Ptr("target")}}
}

func TestFetchContributorsSkipsCommitsOfEmptyRepository(t *testing.T) {
	client := newTestClient(t, http.StatusConflict)

	contribs, err := fetchContributors(client, context.Background(), "org", targetRepos())
	if err != nil {
		t.Fatalf("an empty repository (409) must not fail the job, got %v", err)
	}

	got := map[string]ContributorStats{}
	for _, c := range contribs {
		got[c.Login] = c
	}
	if got["alice"].Issues != 1 || got["bob"].PRs != 1 {
		t.Fatalf("issues and pull requests of an empty repository must still count, got %+v", contribs)
	}
}

func TestFetchContributorsFailsOnOtherCommitErrors(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			client := newTestClient(t, status)

			if _, err := fetchContributors(client, context.Background(), "org", targetRepos()); err == nil {
				t.Fatalf("status %d must fail the job", status)
			}
		})
	}
}

func TestIsEmptyRepository(t *testing.T) {
	conflict := &gh.ErrorResponse{Response: &http.Response{StatusCode: http.StatusConflict}}
	forbidden := &gh.ErrorResponse{Response: &http.Response{StatusCode: http.StatusForbidden}}

	cases := map[string]struct {
		err  error
		want bool
	}{
		"nil":            {nil, false},
		"409":            {conflict, true},
		"wrapped 409":    {fmt.Errorf("list commits: %w", conflict), true},
		"403":            {forbidden, false},
		"no response":    {&gh.ErrorResponse{}, false},
		"non-GitHub err": {fmt.Errorf("dial tcp: connection refused"), false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := isEmptyRepository(tc.err); got != tc.want {
				t.Fatalf("isEmptyRepository(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
