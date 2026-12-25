package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	gh "github.com/google/go-github/v73/github"
	"golang.org/x/oauth2"
)

const org = "HappyHackingSpace"

var (
	excludedProjects     = []string{".github", "CTFd", "site", "assets", "theme", "events", "banner", "workshops-cards", "workshops"}
	excludedContributors = []string{"claude", "coderabbitai", "actions-user", "gitbutler-client", "copilot", "web-flow", "dependabot", "renovate"}
)

type RepoStats struct {
	Name, URL, Description, Language string
	Stars, Forks, RecentCommits      int
	Daily                            [30]int
}

type ContributorStats struct {
	Login, ProfileURL    string
	Commits, Issues, PRs int
}

func (c ContributorStats) score() int {
	return c.Commits*5 + c.Issues*2 + c.PRs*3
}

func fetchOrgRepos(client *gh.Client, ctx context.Context) ([]*gh.Repository, error) {
	var allRepos []*gh.Repository
	opt := &gh.RepositoryListByOrgOptions{Type: "public", ListOptions: gh.ListOptions{PerPage: 100}}
	for {
		repos, resp, err := client.Repositories.ListByOrg(ctx, org, opt)
		if err != nil {
			return nil, err
		}
		for _, repo := range repos {
			if !repo.GetPrivate() && !repo.GetFork() && !strings.HasPrefix(repo.GetName(), ".") {
				allRepos = append(allRepos, repo)
			}
		}
		if resp.NextPage == 0 {
			return allRepos, nil
		}
		opt.Page = resp.NextPage
	}
}

type contributors map[string]*ContributorStats

func excluded(login string) bool {
	return login == "" || strings.HasSuffix(login, "[bot]") || slices.Contains(excludedContributors, login)
}

func (people contributors) lookup(user *gh.User) *ContributorStats {
	login := user.GetLogin()
	key := strings.ToLower(login)
	if user.GetType() == "Bot" || excluded(key) {
		return nil
	}
	if people[key] == nil {
		people[key] = &ContributorStats{
			Login: login, ProfileURL: user.GetHTMLURL(),
		}
	}
	return people[key]
}

func repoStats(repo *gh.Repository) RepoStats {
	return RepoStats{
		Name: repo.GetName(), URL: repo.GetHTMLURL(), Stars: repo.GetStargazersCount(), Forks: repo.GetForksCount(),
		Language: repo.GetLanguage(), Description: repo.GetDescription(),
	}
}

// window is where the 30-day and 12-month periods start; year is never later
// than month.
type window struct{ month, year time.Time }

// tally holds contributor activity for both periods. A nil tally counts nobody.
type tally struct{ month, year contributors }

func (t *tally) add(user *gh.User, inMonth bool, count func(*ContributorStats)) {
	if t == nil {
		return
	}
	if c := t.year.lookup(user); c != nil {
		count(c)
	}
	if !inMonth {
		return
	}
	if c := t.month.lookup(user); c != nil {
		count(c)
	}
}

func fetchCommits(client *gh.Client, ctx context.Context, repo *gh.Repository, w window, people *tally) (RepoStats, error) {
	stats := repoStats(repo)
	since := w.month
	// Count the repository and its contributors from the same set of commits.
	commitsOpt := &gh.CommitsListOptions{Since: w.year, ListOptions: gh.ListOptions{PerPage: 100}}
	for {
		commits, resp, err := client.Repositories.ListCommits(ctx, org, stats.Name, commitsOpt)
		if err != nil {
			if resp != nil && resp.StatusCode == 409 && repo.GetSize() == 0 {
				break // Empty repository.
			}
			return stats, err
		}
		for _, commit := range commits {
			when := commit.GetCommit().GetCommitter().GetDate()
			day := int(when.Sub(since) / (24 * time.Hour))
			if when.Before(w.year) || day >= len(stats.Daily) {
				continue
			}
			inMonth := !when.Before(since)
			if inMonth {
				stats.RecentCommits++
				stats.Daily[day]++
			}
			people.add(commit.Author, inMonth, func(c *ContributorStats) { c.Commits++ })
		}
		if resp.NextPage == 0 {
			break
		}
		commitsOpt.Page = resp.NextPage
	}

	return stats, nil
}

func fetchIssues(client *gh.Client, ctx context.Context, name string, w window, people *tally) error {
	// GitHub's issues endpoint also returns PRs. As before, count new issues
	// and PRs updated during the window, including those opened earlier.
	issueOpt := &gh.IssueListByRepoOptions{State: "all", Since: w.year, ListOptions: gh.ListOptions{PerPage: 100}}
	for {
		items, resp, err := client.Issues.ListByRepo(ctx, org, name, issueOpt)
		if err != nil {
			return err
		}
		for _, item := range items {
			when := item.GetCreatedAt().Time
			count := func(c *ContributorStats) { c.Issues++ }
			if item.IsPullRequest() {
				when = item.GetUpdatedAt().Time
				count = func(c *ContributorStats) { c.PRs++ }
			}
			if when.Before(w.year) {
				continue
			}
			people.add(item.User, !when.Before(w.month), count)
		}
		if resp.NextPage == 0 {
			break
		}
		issueOpt.ListOptions.Page = resp.NextPage
	}
	return nil
}

func (c ContributorStats) activity() string {
	var parts []string
	add := func(n int, noun string) {
		if n == 0 {
			return
		}
		if n != 1 {
			noun += "s"
		}
		parts = append(parts, fmt.Sprintf("%d %s", n, noun))
	}
	add(c.Commits, "commit")
	add(c.Issues, "issue")
	add(c.PRs, "PR")
	return strings.Join(parts, " · ")
}

func formatContributorsMarkdown(people contributors, period string) string {
	label := "contributors"
	if len(people) == 1 {
		label = "contributor"
	}
	return contributorTable(people, fmt.Sprintf("%d %s in the last %s", len(people), label, period),
		"Counts include commits, issues opened and pull requests updated in public projects.")
}

func formatAllTimeMarkdown(people contributors) string {
	label := "contributors"
	if len(people) == 1 {
		label = "contributor"
	}
	return contributorTable(people, fmt.Sprintf("%d %s of all time", len(people), label),
		"Counts are commits across all our projects since the start.")
}

func contributorTable(people contributors, summary, note string) string {
	var list []*ContributorStats
	for _, c := range people {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].score() == list[j].score() {
			return list[i].Login < list[j].Login
		}
		return list[i].score() > list[j].score()
	})

	var b strings.Builder
	fmt.Fprintf(&b, "<details>\n<summary>%s</summary>\n\n%s\n\n", summary, note)
	b.WriteString("| Contributor | Activity |\n| :--- | :--- |\n")
	for _, c := range list {
		fmt.Fprintf(&b, "| [%s](%s) | %s |\n", c.Login, c.ProfileURL, c.activity())
	}
	b.WriteString("\n</details>\n")
	return b.String()
}

func replaceSection(readme, name, content string) (string, error) {
	start, end := "<!-- "+name+"_START -->", "<!-- "+name+"_END -->"
	before, rest, foundStart := strings.Cut(readme, start)
	_, after, foundEnd := strings.Cut(rest, end)
	if !foundStart || !foundEnd {
		return "", fmt.Errorf("missing %s section markers", name)
	}
	return before + start + "\n\n" + content + "\n" + end + after, nil
}

// The wall covers the history of public projects, including retired ones.
// Activity covers the last 30 calendar days in Amed.
type snapshot struct {
	Projects []RepoStats
	Oak      []byte
	People   contributors
	Year     contributors
	Faces    map[string]int64
	AllTime  contributors
}

func startOfWindow(now time.Time) time.Time {
	return daysBack(now, 30)
}

func startOfYear(now time.Time) time.Time {
	return daysBack(now, 365)
}

func daysBack(now time.Time, days int) time.Time {
	local := now.In(time.FixedZone("Amed", 3*3600))
	return time.Date(local.Year(), local.Month(), local.Day()-(days-1), 0, 0, 0, 0, local.Location()).UTC()
}

// private reads the org's private repositories and may be nil.
func collect(ctx context.Context, client, private *gh.Client, now time.Time) (snapshot, error) {
	data := snapshot{People: contributors{}, Year: contributors{}, Faces: map[string]int64{}, AllTime: contributors{}}
	repos, err := fetchOrgRepos(client, ctx)
	if err != nil {
		return data, err
	}
	w := window{month: startOfWindow(now), year: startOfYear(now)}
	people := &tally{month: data.People, year: data.Year}
	for _, repo := range repos {
		if err := fetchFaces(ctx, client, repo.GetName(), data.Faces, data.AllTime); err != nil {
			return data, fmt.Errorf("contributors for %s: %w", repo.GetName(), err)
		}
		if repo.GetArchived() || slices.Contains(excludedProjects, repo.GetName()) {
			continue
		}
		stats, err := fetchCommits(client, ctx, repo, w, people)
		if err != nil {
			return data, fmt.Errorf("fetching %s: %w", repo.GetName(), err)
		}
		if err := fetchIssues(client, ctx, repo.GetName(), w, people); err != nil {
			return data, fmt.Errorf("issues for %s: %w", repo.GetName(), err)
		}
		data.Projects = append(data.Projects, stats)
	}
	if private != nil {
		if err := collectPrivate(ctx, private, w, people, &data); err != nil {
			return data, err
		}
	}
	for _, login := range strings.Split(os.Getenv("BANNED_GITHUB_USERS"), ",") {
		key := strings.ToLower(strings.TrimSpace(login))
		delete(data.People, key)
		delete(data.Year, key)
		delete(data.Faces, key)
		delete(data.AllTime, key)
	}
	return data, nil
}

func main() {
	serve := flag.Bool("serve", false, "serve a read-only live profile on 127.0.0.1")
	port := flag.Int("port", 8731, "local preview port")
	projectsOnly := flag.Bool("projects-only", false, "update project charts and the oak without fetching the contributor wall")
	flag.Parse()
	ctx := context.Background()
	client := gh.NewClient(nil)
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		client = tokenClient(ctx, token)
	}
	if *serve {
		log.Fatal(serveProfile(client, *port))
	}
	var data snapshot
	var err error
	if *projectsOnly {
		feed := projectFeed{client: client}
		data.Projects, _, err = feed.read(ctx, time.Now())
	} else {
		// This repository's GITHUB_TOKEN cannot read other repositories, so
		// private ones need a token of their own. Without it the profile stays
		// public-only.
		var private *gh.Client
		if token := os.Getenv("PRIVATE_STATS_TOKEN"); token != "" {
			private = tokenClient(ctx, token)
		}
		data, err = collect(ctx, client, private, time.Now())
	}
	if err != nil {
		panic(err)
	}
	tree := oakFeed{client: client}
	data.Oak, err = tree.read(ctx, time.Now())
	if err != nil {
		log.Fatalf("refreshing the oak: %v", err)
	}
	if err := updateProfile(ctx, "profile", data); err != nil {
		panic(err)
	}
	cache, err := json.MarshalIndent(tree.cache, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("scripts/oak/events.json", append(cache, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
}

func updateProfile(ctx context.Context, dir string, data snapshot) error {
	path := filepath.Join(dir, "README.md")
	readme, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	projects, images := renderProjects(data.Projects)
	next, err := replaceSection(string(readme), "PROJECTS", projects)
	if err != nil {
		return err
	}
	if data.Faces != nil {
		wall, count, err := renderWall(ctx, data.Faces)
		if err != nil {
			return err
		}
		section := fmt.Sprintf(`<a href="https://happyhacking.space/team#community"><img src="./contributors.jpg" width="100%%" alt="The yellow HHS smiley surrounded by contributor avatars" /></a>

[Meet all %d contributors](https://happyhacking.space/team#community) from across our public projects.
`, count)
		if len(data.People) > 0 {
			section += "\n" + formatContributorsMarkdown(data.People, "30 days")
		}
		if len(data.Year) > 0 {
			section += "\n" + formatContributorsMarkdown(data.Year, "12 months")
		}
		if len(data.AllTime) > 0 {
			section += "\n" + formatAllTimeMarkdown(data.AllTime)
		}
		next, err = replaceSection(next, "CONTRIBUTORS", section)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "contributors.jpg"), wall, 0644); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "projects"), 0755); err != nil {
		return err
	}
	for name, img := range images {
		if err := os.WriteFile(filepath.Join(dir, "projects", name), img, 0644); err != nil {
			return err
		}
	}

	if len(data.Oak) > 0 {
		if err := os.WriteFile(filepath.Join(dir, "header.svg"), data.Oak, 0644); err != nil {
			return err
		}
	}
	return os.WriteFile(path, []byte(next), 0644)
}

func tokenClient(ctx context.Context, token string) *gh.Client {
	return gh.NewClient(oauth2.NewClient(ctx, oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token})))
}
