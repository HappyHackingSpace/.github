package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	gh "github.com/google/go-github/v73/github"
)

func TestPrivateErrorsNameNoRepository(t *testing.T) {
	client := gh.NewClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		status, body := http.StatusOK, `[{"name":"secret-app","private":true}]`
		if r.URL.Path != "/orgs/HappyHackingSpace/repos" {
			status, body = http.StatusNotFound, `{"message":"Not Found"}`
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	data := snapshot{People: contributors{}, Faces: map[string]int64{}, AllTime: contributors{}}
	err := collectPrivate(context.Background(), client, time.Now(), &data)
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("errors must not name the repository: %v", err)
	}
}
