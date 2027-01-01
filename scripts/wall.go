package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"math/rand/v2"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	gh "github.com/google/go-github/v73/github"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// fetchFaces also adds each person's commits in the repository to their
// all-time total.
func fetchFaces(ctx context.Context, client *gh.Client, name string, faces map[string]int64, allTime contributors) error {
	opts := &gh.ListContributorsOptions{ListOptions: gh.ListOptions{PerPage: 100}}
	for {
		list, resp, err := client.Repositories.ListContributors(ctx, org, name, opts)
		if err != nil {
			return err
		}
		for _, user := range list {
			login := strings.ToLower(user.GetLogin())
			if user.GetType() == "User" && !excluded(login) && user.GetID() > 0 {
				faces[login] = user.GetID()
				if allTime[login] == nil {
					allTime[login] = &ContributorStats{Login: user.GetLogin(), ProfileURL: user.GetHTMLURL()}
				}
				allTime[login].Commits += user.GetContributions()
			}
		}
		if resp.NextPage == 0 {
			return nil
		}
		opts.Page = resp.NextPage
	}
}

// Generated from the HHS flag by HappyHackingSpace/site/scripts/wall-layout.mjs.
// The uncovered area between the square tiles draws the face.
//
//go:embed wall-layout.json
var layoutJSON []byte

func avatar(ctx context.Context, client *http.Client, id int64) (image.Image, error) {
	// Keep the API client and its GitHub token away from the image host.
	url := fmt.Sprintf("https://avatars.githubusercontent.com/u/%d?s=192", id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("avatar %d: %s", id, res.Status)
	}
	src, _, err := image.Decode(io.LimitReader(res.Body, 2<<20))
	return src, err
}

func renderWall(ctx context.Context, faces map[string]int64) ([]byte, int, error) {
	// Start with a stable shuffle so a routine refresh doesn't churn the photo.
	ids := make([]int64, 0, len(faces))
	for _, id := range faces {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	rand.New(rand.NewPCG(1, 7)).Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	photos := make([]image.Image, len(ids))
	errors := make([]error, len(ids))
	client := &http.Client{Timeout: 15 * time.Second}
	var workers sync.WaitGroup
	const parallel = 6
	for worker := 0; worker < parallel; worker++ {
		workers.Go(func() {
			for i := worker; i < len(ids); i += parallel {
				photos[i], errors[i] = avatar(ctx, client, ids[i])
			}
		})
	}
	workers.Wait()
	usable := photos[:0]
	for i, img := range photos {
		if errors[i] != nil {
			return nil, 0, fmt.Errorf("avatar %d: %w", ids[i], errors[i])
		}
		if img != nil {
			usable = append(usable, img)
		}
	}
	wall, err := mosaic(usable)
	return wall, len(usable), err
}

func mosaic(photos []image.Image) ([]byte, error) {
	if len(photos) == 0 {
		return nil, fmt.Errorf("no contributor avatars available")
	}
	var grid struct {
		W, H  int
		Tiles [][3]int
	}
	if err := json.Unmarshal(layoutJSON, &grid); err != nil {
		return nil, err
	}
	canvas := image.NewRGBA(image.Rect(0, 0, grid.W, grid.H))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.RGBA{255, 216, 43, 255}), image.Point{}, draw.Src)
	sort.SliceStable(grid.Tiles, func(i, j int) bool { return grid.Tiles[i][2] > grid.Tiles[j][2] })
	// Give each face a tile before repeating. Break ties in favour of the
	// photo whose nearest copy is furthest away, as on the homepage.
	positions := make([][]image.Point, len(photos))
	for _, tile := range grid.Tiles {
		x, y, size := tile[0], tile[1], tile[2]
		center := image.Pt(x+size/2, y+size/2)
		pick, bestDistance := 0, -1
		for i, used := range positions {
			if len(used) > len(positions[pick]) {
				continue
			}
			distance := grid.W*grid.W + grid.H*grid.H
			for _, pos := range used {
				d := pos.Sub(center)
				distance = min(distance, d.X*d.X+d.Y*d.Y)
			}
			if len(used) < len(positions[pick]) || distance > bestDistance {
				pick, bestDistance = i, distance
			}
			if len(used) == 0 {
				break
			}
		}
		positions[pick] = append(positions[pick], center)
		photo := photos[pick]
		draw.CatmullRom.Scale(canvas, image.Rect(x, y, x+size, y+size), photo, photo.Bounds(), draw.Over, nil)
	}
	var b bytes.Buffer
	err := jpeg.Encode(&b, canvas, &jpeg.Options{Quality: 90})
	return b.Bytes(), err
}
