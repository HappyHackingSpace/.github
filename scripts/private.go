package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	gh "github.com/google/go-github/v73/github"
)

// errPrivate never wraps the API error: its message carries the request URL,
// and with it the repository name, into the public Actions log.
func errPrivate(err error) error {
	var res *gh.ErrorResponse
	if errors.As(err, &res) && res.Response != nil {
		return errors.New("reading private repositories failed: " + http.StatusText(res.Response.StatusCode))
	}
	return errors.New("reading private repositories failed")
}

// collectPrivate adds the people behind private repositories to the wall and
// their activity to their totals. The repositories themselves never reach the
// profile: no names, no project rows.
func collectPrivate(ctx context.Context, client *gh.Client, since time.Time, data *snapshot) error {
	opt := &gh.RepositoryListByOrgOptions{Type: "private", ListOptions: gh.ListOptions{PerPage: 100}}
	for {
		repos, resp, err := client.Repositories.ListByOrg(ctx, org, opt)
		if err != nil {
			return errPrivate(err)
		}
		for _, repo := range repos {
			if !repo.GetPrivate() || repo.GetFork() {
				continue
			}
			if err := fetchFaces(ctx, client, repo.GetName(), data.Faces, data.AllTime); err != nil {
				return errPrivate(err)
			}
			if repo.GetArchived() || slices.Contains(excludedProjects, repo.GetName()) {
				continue
			}
			if _, err := fetchCommits(client, ctx, repo, since, data.People); err != nil {
				return errPrivate(err)
			}
			if err := fetchIssues(client, ctx, repo.GetName(), since, data.People); err != nil {
				return errPrivate(err)
			}
		}
		if resp.NextPage == 0 {
			return nil
		}
		opt.Page = resp.NextPage
	}
}
