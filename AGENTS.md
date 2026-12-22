# Agent instructions

## Tests

- `make test` builds the site and runs every Go test except the snapshots: static checks
  over every built page and feed, and Playwright tests of the browser behaviour.
- `make test-snapshots` runs the screenshot snapshot (`tests/snapshot_screens_test.go`) in
  the pinned Playwright container, because text renders differently per OS. It needs Docker.
- `tests/README.md` maps each test file to what it covers.
- Run both after any change to `layouts/`, `assets/`, `static/`, `hugo.yaml`,
  `content/kitchen-sink.md` or `content/go/rate_limiting_via_nginx.md` (the sample post the
  snapshots use for article chrome).
- `make dev` serves a development build from `.cache/dev`, so it can run next to the tests.
  A plain `hugo server` writes to `public/` instead, and the tests refuse that build.

## Snapshot baselines

- Never run `make update-snapshots` or set `UPDATE_GOLDEN=1`. Only the human approves new
  baselines.
- When a snapshot fails, stop and report it. Name the `tests/.visual-out/*-actual.png` and
  `*-diff.png` images (a size change writes only the actual image), and say whether the
  change looks intended.
- Never loosen the snapshot tolerances, masks or selectors to make a failure pass.

## Fixture page

- `content/kitchen-sink.md` renders each styled Markdown element for the snapshots, except
  hook-rendered images: a local Markdown image gets no size, so it uses a raw `<img>`. It is
  blocked in robots.txt and kept out of lists, the sitemap, RSS, search and Standard.site,
  and the tests check all five. Keep its content stable, because every edit changes the
  baselines.

## Indexing

- Every page gets the same robots meta, with no condition; alias redirects get none. Never
  add `noindex`, a per-page robots flag or an allowlist. Such a rule removed the archive,
  tags and other hub pages from Google for months.
- The sitemap lists the important pages. A page opts out with Hugo's
  `sitemap: {disable: true}`; only the human may add one.
- `robots.txt` blocks only `/kitchen-sink/` and `/404.html`.
- Never derive `lastmod` from git. Bulk commits make every page look modified at once.
- `tests/testdata/urls.txt` lists every page and alias URL published by December 2026, and
  `TestSEORedirects` requires each to resolve. New URLs need no line. Only the human may
  remove a line; to move a page, whether listed or newer, add an alias instead.
- `make test-seo` runs the `TestSEO*` guard in `tests/seo_test.go`; `TestSEOLive` in
  `tests/seo_live_test.go` skips unless `SEO_LIVE_URL` is set. CI runs the guard first after
  the build and the live check after each deploy. Never weaken them to pass.

## Mutation tests

- `make test-mutations` applies mutants (deliberate breaks) to CSS, templates, config and
  scripts, and expects each test that should kill a mutant to fail. Run it after changing a
  test. It needs Docker for the snapshot tests; `go run ./scripts/mutate -no-snapshots` runs
  the rest without it.
