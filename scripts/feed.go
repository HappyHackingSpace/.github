package main

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	gh "github.com/google/go-github/v73/github"
)

// All browser tabs share one poll. Most polls only need the org listing:
// a push, default branch change or new day invalidates the commit counts.
type projectFeed struct {
	client   *gh.Client
	mu       sync.Mutex
	checked  time.Time
	projects []RepoStats
	cache    map[string]history
}

type history struct {
	pushed, since, fetched time.Time
	branch                 string
	commits                int
	daily                  [30]int
}

func (f *projectFeed) read(ctx context.Context, now time.Time) ([]RepoStats, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	since := startOfWindow(now)
	if now.Sub(f.checked) < time.Minute && since.Equal(startOfWindow(f.checked)) {
		return f.projects, f.checked, nil
	}
	repos, err := fetchOrgRepos(f.client, ctx)
	if err != nil {
		return f.projects, f.checked, err
	}
	next := make(map[string]history)
	var rows []RepoStats
	for _, repo := range repos {
		name := repo.GetName()
		pushed := repo.GetPushedAt().Time
		if repo.GetArchived() || slices.Contains(excludedProjects, name) {
			continue
		}
		r := repoStats(repo)
		if !pushed.IsZero() && pushed.Before(since) {
			// An idle parent can still have an active companion repository.
			rows = append(rows, r)
			continue
		}
		h, ok := f.cache[name]
		if !ok || pushed.IsZero() || !pushed.Equal(h.pushed) || repo.GetDefaultBranch() != h.branch || !since.Equal(h.since) || now.Sub(h.fetched) >= time.Hour {
			stats, err := fetchCommits(f.client, ctx, repo, window{month: since, year: since}, nil)
			if err != nil {
				return f.projects, f.checked, fmt.Errorf("commits for %s: %w", name, err)
			}
			h = history{pushed: pushed, since: since, fetched: now, branch: repo.GetDefaultBranch(), commits: stats.RecentCommits, daily: stats.Daily}
		}
		next[name] = h
		r.Daily, r.RecentCommits = h.daily, h.commits
		rows = append(rows, r)
	}
	f.cache, f.projects, f.checked = next, rows, now
	return rows, now, nil
}
