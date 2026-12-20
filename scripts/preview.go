package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	gh "github.com/google/go-github/v73/github"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
)

//go:embed preview.html
var previewHTML string

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(html.WithUnsafe()))

// The profile uses raw HTML for linked images and disclosure widgets.
// Only render our own README and escaped generator output.
func renderMarkdown(src string) template.HTML {
	var out strings.Builder
	if err := markdown.Convert([]byte(src), &out); err != nil {
		panic(err) // strings.Builder cannot return a write error.
	}
	return template.HTML(out.String())
}

func (f *projectFeed) serveProjects(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	days := 30
	switch r.URL.Query().Get("days") {
	case "7":
		days = 7
	case "", "30":
	default:
		http.Error(w, "Choose 7 or 30 days", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	repos, checked, err := f.read(ctx, time.Now())
	if err != nil {
		log.Printf("Project refresh: %v", err)
		http.Error(w, "GitHub data unavailable", http.StatusServiceUnavailable)
		return
	}
	md, images := renderWindow(repos, days)
	fragment := string(renderMarkdown(md))
	// Ship the links, table and their charts together, even if a push changes
	// the order before the browser has loaded all five images.
	for name, svg := range images {
		// Some browsers don't inherit the page's motion setting in SVG images.
		if r.URL.Query().Get("motion") == "reduce" {
			svg = bytes.Replace(svg, []byte("@media (prefers-reduced-motion: no-preference)"), []byte("@media not all"), 1)
		}
		fragment = strings.ReplaceAll(fragment, `src="./projects/`+name+`"`, `src="data:image/svg+xml;base64,`+base64.StdEncoding.EncodeToString(svg)+`"`)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Checked-At", checked.UTC().Format(time.RFC3339))
	fmt.Fprint(w, fragment)
}

func serveProfile(client *gh.Client, port int) error {
	page, err := template.New("preview").Parse(previewHTML)
	if err != nil {
		return err
	}
	feed := projectFeed{client: client}
	tree := oakFeed{client: client}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/projects", feed.serveProjects)
	mux.HandleFunc("GET /api/oak.svg", tree.serveOak)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		source, err := os.ReadFile("profile/README.md")
		if err != nil {
			http.Error(w, "Cannot read profile/README.md", http.StatusInternalServerError)
			return
		}
		before, rest, start := strings.Cut(string(source), "<!-- PROJECTS_START -->")
		saved, after, end := strings.Cut(rest, "<!-- PROJECTS_END -->")
		if !start || !end {
			http.Error(w, "Missing project markers", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if err := page.Execute(w, map[string]template.HTML{
			"Before": renderMarkdown(before), "Saved": renderMarkdown(saved), "After": renderMarkdown(after),
		}); err != nil {
			log.Print(err)
		}
	})
	mux.Handle("GET /", http.FileServer(http.Dir("profile")))
	server := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", port), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Local profile at http://%s/", server.Addr)
	return server.ListenAndServe()
}
