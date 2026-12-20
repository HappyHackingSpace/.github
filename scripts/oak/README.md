# The HHS oak

The profile uses the [website’s oak model](https://github.com/HappyHackingSpace/site/blob/main/src/lib/oak.ts). The trunk grows by week. A project’s first public merge starts a branch and each merged pull request adds a cluster of leaves. A meetup series grows roots. Workshops, talks and hackathons drop acorns.

The Go generator reads public GitHub merges and [event files](https://github.com/HappyHackingSpace/site/tree/main/content/events). It skips cancelled and future events. `events.json` caches event fields by Git blob ID. The generator checks the current file list each time, reads changed files and drops deleted entries. To rebuild the cache after changing how event files are parsed, replace its contents with `{}` before running the generator.

`render.mjs` takes weekly merge data and event records on standard input. It renders the voxels as an animated SVG with the original photograph, title and HHS fox embedded. The GitHub README links to this self-contained file. GitHub Actions refreshes it alongside the projects. The local preview checks for changes every minute and replays growth only when the picture changes.

## Local preview

Use the Go version from `go.mod` and Node.js 22 or later. The renderer has no npm dependencies. From the repository root, with an authenticated GitHub CLI session, run

```sh
GITHUB_TOKEN="$(gh auth token)" go run ./scripts -serve
```

Open [the preview](http://127.0.0.1:8731/). To regenerate the saved banner and project charts locally, use `-projects-only` in place of `-serve`. Omit both flags to refresh the contributor wall as well.
