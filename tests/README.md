# Site tests

Go tests over the built `public/`: static checks of every page and feed, and Playwright
tests of the browser behaviour. The tests of each tool in `scripts/` live next to it, since
Go keeps a `main` package's tests in its own directory.

- `seo_test.go`: indexing, the head, reachability, rendering, findability, titles,
  structured data and redirects.
- `seo_live_test.go`: the deployed site; runs only with `SEO_LIVE_URL` set.
- `links_test.go`: internal links, fragments, new tabs and http subresources.
- `head_test.go`: the `<head>` of every page: meta, social card and discovery.
- `pages_test.go`: page structure, images and list ordering.
- `content_test.go`: assets, code blocks, Mermaid, analytics and lazy-loaded scripts.
- `feeds_test.go`: the RSS feeds. `standardsite_test.go`: Standard.site records.
- `a11y_test.go`: keyboard access, tap targets, contrast and instant scrolling.
- `navigation_test.go`, `search_test.go`, `layout_test.go`: menu and theme, the command
  palette and search, responsive layout and print.
- `snapshot_screens_test.go`: screenshots against the baselines in `testdata/visual/`.
- `helpers_page_test.go`, `helpers_browser_test.go`: shared helpers.
- `main_test.go`: TestMain, which serves `public/` and starts the browser.

Make targets:

- `make test`: build and run every test except the snapshots.
- `make test-seo`: build and run the `TestSEO*` tests.
- `make test-snapshots`: the screenshots, in the pinned container (needs Docker).
- `make test-mutations`: apply each mutant and expect the tests that should kill it to fail
  (needs Docker; `go run ./scripts/mutate -no-snapshots` runs the rest without it).
- `make update-snapshots`: rewrites the baselines. Only the human runs it.
