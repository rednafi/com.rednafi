# Agent instructions

## Tests

- `make test` builds the site and runs every Go test except the snapshots: static checks
  over every built page and feed, and Playwright tests of the browser behaviour.
- `make test-snapshots` runs the computed-style snapshot (`tests/styles_test.go`) and the
  screenshot snapshot (`tests/visual_test.go`) in the pinned Playwright container, because
  text renders differently per OS. It needs Docker.
- Run both after any change to `layouts/`, `assets/`, `static/`, `hugo.yaml`,
  `content/kitchen-sink.md` or `content/go/rate_limiting_via_nginx.md` (the sample post the
  snapshots use for article chrome).
- `make dev` serves a development build from `.cache/dev`, so it can run next to the tests.
  A plain `hugo server` writes to `public/` instead, and the tests refuse that build.

## Snapshot baselines

- Never run `make update-snapshots` or set `UPDATE_GOLDEN=1`. Only the human approves new
  baselines.
- When a snapshot fails, stop and report it. Quote the style diff lines or name the
  `tests/.visual-out/*-actual.png` and `*-diff.png` images (a size change writes only the
  actual image), and say whether the change looks intended.
- Never loosen the snapshot tolerances, masks or selectors to make a failure pass.

## Fixture page

- `content/kitchen-sink.md` renders each styled Markdown element for the snapshots, except
  hook-rendered images: a local Markdown image gets no size, so it uses a raw `<img>`. It is
  noindex and kept out of lists, the sitemap, RSS, search and Standard.site, and the tests
  check all five. Keep its content stable, because every edit changes the baselines.

## Drills

- `make drills` applies deliberate breaks to CSS, templates and scripts, and expects each
  test it names to fail. Run it after changing a test. It needs Docker for the snapshot
  drills.
