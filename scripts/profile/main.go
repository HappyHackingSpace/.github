package main

import (
	context "context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	gh "github.com/google/go-github/v73/github"
	"golang.org/x/oauth2"
)

type RepoStats struct {
	Name            string
	URL             string
	Description     string
	Stars           int
	Forks           int
	OpenIssues      int
	GoodFirstIssues int
	SecurityIssues  int
	RecentCommits   int
	LastCommit      string
}

type GhProjects struct {
	RepoStats
	XP int
}

type ContributorStats struct {
	Login      string
	ProfileURL string
	AvatarURL  string
	Commits    int
	Issues     int
	PRs        int
	XP         int
}

var (
	excludedProjects = []string{".github", "CTFd", "site", "assets", "theme", "events", "banner", "workshops-cards", "workshops"}
)

func fetchOrgRepos(client *gh.Client, ctx context.Context, org string) ([]*gh.Repository, error) {
	var allRepos []*gh.Repository
	opt := &gh.RepositoryListByOrgOptions{Type: "public", ListOptions: gh.ListOptions{PerPage: 100}}
	for {
		repos, resp, err := client.Repositories.ListByOrg(ctx, org, opt)
		if err != nil {
			return nil, err
		}

		// Filter out archived repositories
		for _, repo := range repos {
			if !repo.GetArchived() {
				allRepos = append(allRepos, repo)
			}
		}

		if resp.NextPage == 0 {
			break
		}
		opt.Page = resp.NextPage
	}
	return allRepos, nil
}

func fetchRepoStats(client *gh.Client, ctx context.Context, org string, repo *gh.Repository) (RepoStats, error) {
	name := repo.GetName()
	url := repo.GetHTMLURL()
	stars := repo.GetStargazersCount()
	forks := repo.GetForksCount()
	openIssues := repo.GetOpenIssuesCount()

	goodFirstIssues := 0
	issueOpt := &gh.IssueListByRepoOptions{
		State:       "open",
		Labels:      []string{"good first issue"},
		ListOptions: gh.ListOptions{PerPage: 100},
	}
	for {
		issues, resp, err := client.Issues.ListByRepo(ctx, org, name, issueOpt)
		if err != nil {
			return RepoStats{}, err
		}
		goodFirstIssues += len(issues)
		if resp.NextPage == 0 {
			break
		}
		issueOpt.ListOptions.Page = resp.NextPage
	}

	securityIssues := 0
	secOpt := &gh.IssueListByRepoOptions{
		State:       "open",
		Labels:      []string{"security"},
		ListOptions: gh.ListOptions{PerPage: 100},
	}
	for {
		issues, resp, err := client.Issues.ListByRepo(ctx, org, name, secOpt)
		if err != nil {
			return RepoStats{}, err
		}
		securityIssues += len(issues)
		if resp.NextPage == 0 {
			break
		}
		secOpt.ListOptions.Page = resp.NextPage
	}

	since := time.Now().AddDate(0, 0, -30)
	commitOpt := &gh.CommitsListOptions{
		Since:       since,
		ListOptions: gh.ListOptions{PerPage: 100},
	}
	recentCommits := 0
	var lastCommit string = "N/A"
	for {
		commits, resp, err := client.Repositories.ListCommits(ctx, org, name, commitOpt)
		if err != nil {
			return RepoStats{}, err
		}
		recentCommits += len(commits)
		if len(commits) > 0 && lastCommit == "N/A" {
			lastCommit = commits[0].GetCommit().GetAuthor().GetDate().Format(time.RFC3339)
		}
		if resp.NextPage == 0 {
			break
		}
		commitOpt.Page = resp.NextPage
	}

	return RepoStats{
		Name:            name,
		URL:             url,
		Description:     repo.GetDescription(),
		Stars:           stars,
		Forks:           forks,
		OpenIssues:      openIssues,
		GoodFirstIssues: goodFirstIssues,
		SecurityIssues:  securityIssues,
		RecentCommits:   recentCommits,
		LastCommit:      lastCommit,
	}, nil
}

func calcXP(stats RepoStats) int {
	return stats.Stars*10 + stats.Forks*5 + stats.RecentCommits*20 - stats.OpenIssues*2
}

func formatMarkdown(repos []GhProjects) string {
	var b strings.Builder

	b.WriteString("| Project | What it does | Stars | Good first issues | Last commit |\n")
	b.WriteString("|---------|--------------|------:|------------------:|-------------|\n")

	for _, r := range repos {
		lastCommit := r.LastCommit
		if t, err := time.Parse(time.RFC3339, lastCommit); err == nil {
			lastCommit = t.Format("2006-01-02")
		}
		starter := "-"
		if r.GoodFirstIssues > 0 {
			starter = fmt.Sprintf("[%d](%s/issues?q=is%%3Aissue+is%%3Aopen+label%%3A%%22good+first+issue%%22)", r.GoodFirstIssues, r.URL)
		}
		fmt.Fprintf(&b, "| [%s](%s) | %s | %d | %s | %s |\n",
			r.Name, r.URL, cell(r.Description), r.Stars, starter, lastCommit)
	}

	return b.String()
}

// cell keeps free text short and from breaking the Markdown table.
func cell(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "-"
	}
	if r := []rune(s); len(r) > 90 {
		s = strings.TrimSpace(string(r[:89])) + "…"
	}
	return strings.ReplaceAll(s, "|", "\\|")
}

func fetchContributors(client *gh.Client, ctx context.Context, org string, repos []*gh.Repository) []ContributorStats {
	contribMap := map[string]*ContributorStats{}
	since := time.Now().AddDate(0, 0, -30)

	for _, repo := range repos {
		if slices.Contains(excludedProjects, repo.GetName()) || repo.GetArchived() {
			continue
		}

		commitOpt := &gh.CommitsListOptions{
			Since:       since,
			ListOptions: gh.ListOptions{PerPage: 100},
		}
		for {
			commits, resp, err := client.Repositories.ListCommits(ctx, org, repo.GetName(), commitOpt)
			if err != nil {
				break
			}
			for _, c := range commits {
				if c.Author == nil {
					continue
				}
				commitDate := c.GetCommit().GetAuthor().GetDate()
				if commitDate.Before(since) {
					continue
				}
				login := c.Author.GetLogin()
				if !isPerson(login) {
					continue
				}
				if _, ok := contribMap[login]; !ok {
					contribMap[login] = &ContributorStats{
						Login:      login,
						ProfileURL: c.Author.GetHTMLURL(),
						AvatarURL:  c.Author.GetAvatarURL(),
					}
				}
				contribMap[login].Commits++
			}
			if resp.NextPage == 0 {
				break
			}
			commitOpt.Page = resp.NextPage
		}

		issueOpt := &gh.IssueListByRepoOptions{
			State:       "all",
			ListOptions: gh.ListOptions{PerPage: 100},
		}
		for {
			issues, resp, err := client.Issues.ListByRepo(ctx, org, repo.GetName(), issueOpt)
			if err != nil {
				break
			}
			for _, issue := range issues {
				if issue.User == nil || issue.PullRequestLinks != nil {
					continue // skip PRs here
				}
				if issue.GetCreatedAt().Before(since) {
					continue
				}
				login := issue.User.GetLogin()
				if !isPerson(login) {
					continue
				}
				if _, ok := contribMap[login]; !ok {
					contribMap[login] = &ContributorStats{
						Login:      login,
						ProfileURL: issue.User.GetHTMLURL(),
						AvatarURL:  issue.User.GetAvatarURL(),
					}
				}
				contribMap[login].Issues++
			}
			if resp.NextPage == 0 {
				break
			}
			issueOpt.ListOptions.Page = resp.NextPage
		}

		prOpt := &gh.PullRequestListOptions{
			State:       "all",
			Sort:        "updated",
			Direction:   "desc",
			ListOptions: gh.ListOptions{PerPage: 100},
		}
		for {
			prs, resp, err := client.PullRequests.List(ctx, org, repo.GetName(), prOpt)
			if err != nil {
				break
			}
			shouldBreak := false
			for _, pr := range prs {
				if pr.User == nil {
					continue
				}
				if pr.GetUpdatedAt().Before(since) {
					shouldBreak = true
					break
				}
				login := pr.User.GetLogin()
				if !isPerson(login) {
					continue
				}
				if _, ok := contribMap[login]; !ok {
					contribMap[login] = &ContributorStats{
						Login:      login,
						ProfileURL: pr.User.GetHTMLURL(),
						AvatarURL:  pr.User.GetAvatarURL(),
					}
				}
				contribMap[login].PRs++
			}
			if shouldBreak || resp.NextPage == 0 {
				break
			}
			prOpt.Page = resp.NextPage
		}
	}

	var contribs []ContributorStats
	for _, c := range contribMap {
		if c.Commits == 0 && c.Issues == 0 && c.PRs == 0 {
			continue
		}
		c.XP = c.Commits*5 + c.Issues*2 + c.PRs*3
		contribs = append(contribs, *c)
	}
	sort.Slice(contribs, func(i, j int) bool { return contribs[i].XP > contribs[j].XP })
	return contribs
}

func formatContributorsMarkdown(contribs []ContributorStats) string {
	var b strings.Builder
	b.WriteString("<p>\n")
	for _, c := range contribs {
		fmt.Fprintf(&b, "  <a href=\"%s\" title=\"%s\"><img src=\"%s&s=96\" width=\"48\" height=\"48\" alt=\"%s\" /></a>\n",
			c.ProfileURL, c.Login, c.AvatarURL, c.Login)
	}
	b.WriteString("</p>\n")
	return b.String()
}

func main() {
	org := "HappyHackingSpace"

	token := os.Getenv("GITHUB_TOKEN")
	ctx := context.Background()
	var client *gh.Client
	if token != "" {
		ts := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})
		client = gh.NewClient(oauth2.NewClient(ctx, ts))
	} else {
		client = gh.NewClient(nil)
	}

	repos, err := fetchOrgRepos(client, ctx, org)
	if err != nil {
		panic(err)
	}

	var statsList []RepoStats
	for _, repo := range repos {
		if slices.Contains(excludedProjects, repo.GetName()) {
			continue
		}
		stats, err := fetchRepoStats(client, ctx, org, repo)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error fetching %s: %v\n", repo.GetHTMLURL(), err)
			continue
		}
		statsList = append(statsList, stats)
	}

	var projects []GhProjects
	for _, s := range statsList {
		projects = append(projects, GhProjects{RepoStats: s, XP: calcXP(s)})
	}
	sort.Slice(projects, func(i, j int) bool { return projects[i].XP > projects[j].XP })

	displayCount := min(len(projects), 10)
	md := formatMarkdown(projects[:displayCount])
	md += "\n[All projects →](https://github.com/orgs/HappyHackingSpace/repositories?type=source)\n"

	contributors := fetchContributors(client, ctx, org, repos)
	contribDisplayCount := min(len(contributors), 30)
	contribMd := formatContributorsMarkdown(contributors[:contribDisplayCount])

	toolsMd := writePanels(ctx, client, org, repos)

	readmePath := "profile/README.md"
	readme, err := os.ReadFile(readmePath)
	if err != nil {
		panic(err)
	}
	readme = replaceBlock(readme, "TOOLS", toolsMd)
	re := regexp.MustCompile(`(?s)<!-- PROJECTS_START -->(.*?)<!-- PROJECTS_END -->`)
	newReadme := re.ReplaceAll(readme, []byte("<!-- PROJECTS_START -->\n"+md+"<!-- PROJECTS_END -->"))

	re2 := regexp.MustCompile(`(?s)<!-- CONTRIBUTORS_START -->(.*?)<!-- CONTRIBUTORS_END -->`)
	newReadme = re2.ReplaceAll(newReadme, []byte("<!-- CONTRIBUTORS_START -->\n"+contribMd+"<!-- CONTRIBUTORS_END -->"))

	if err := os.WriteFile(readmePath, newReadme, 0644); err != nil {
		panic(err)
	}
}

func replaceBlock(readme []byte, name, body string) []byte {
	re := regexp.MustCompile(`(?s)<!-- ` + name + `_START -->(.*?)<!-- ` + name + `_END -->`)
	return re.ReplaceAll(readme, []byte("<!-- "+name+"_START -->\n"+body+"<!-- "+name+"_END -->"))
}

func writeFile(path, content string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		panic(err)
	}
}

// writePanels draws the SVG panels next to the README and returns the
// Markdown for the tool cards. A source that fails leaves its last panel in place.
func writePanels(ctx context.Context, client *gh.Client, org string, repos []*gh.Repository) string {
	now := time.Now()
	writeFile("profile/header.svg", header())
	writeFile("profile/join.svg", statement())

	if events, err := upcoming(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "events: %v\n", err)
	} else {
		writeFile("profile/events.svg", board(events[:min(len(events), 5)], now))
	}

	const weeks = 52
	if days, err := mergedDays(ctx, client, org, now.AddDate(0, 0, -7*weeks), now); err != nil {
		fmt.Fprintf(os.Stderr, "activity: %v\n", err)
	} else {
		writeFile("profile/activity.svg", activity(days, now, weeks))
	}

	stars := map[string]int{}
	total := 0
	for _, r := range repos {
		stars[r.GetName()] = r.GetStargazersCount()
		total += r.GetStargazersCount()
	}
	var b strings.Builder
	b.WriteString("<p>\n")
	for _, t := range featured {
		t.Stars = stars[t.Repo]
		writeFile("profile/tools/"+t.Repo+".svg", toolCard(t))
		fmt.Fprintf(&b, "  <a href=\"https://github.com/%s/%s\"><img src=\"https://raw.githubusercontent.com/HappyHackingSpace/.github/main/profile/tools/%s.svg\" width=\"49%%\" alt=\"%s: %s\" /></a>\n",
			org, t.Repo, t.Repo, esc(t.Name), esc(t.Summary))
	}
	b.WriteString("</p>\n\n")
	fmt.Fprintf(&b, "%d stars across our repositories. [See all %d on GitHub](https://github.com/orgs/%s/repositories?type=source)\n", total, len(repos), org)
	return b.String()
}
