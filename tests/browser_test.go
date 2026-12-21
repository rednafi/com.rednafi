package site_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// snapshotTarget is a page, with an overlay open or not, that the style and
// screenshot snapshots record at every width and theme.
type snapshotTarget struct {
	name, path string
	state      string // "", "palette" or "menu"; see openOverlay
}

// requireSnapshotContainer skips outside the pinned container, since text
// renders differently per OS.
func requireSnapshotContainer(t *testing.T) {
	t.Helper()
	if os.Getenv("SNAPSHOTS") != "1" {
		t.Skip("snapshots run only in the pinned container: make test-snapshots")
	}
}

// eachSnapshotVariant runs fn in a parallel subtest per width and theme.
func eachSnapshotVariant(t *testing.T, target snapshotTarget, fn func(t *testing.T, width int, theme string)) {
	t.Helper()
	for _, width := range []int{390, 834, 1440} {
		for _, theme := range []string{"light", "dark"} {
			t.Run(fmt.Sprintf("%s-%s-%d", target.name, theme, width), func(t *testing.T) {
				t.Parallel()
				fn(t, width, theme)
			})
		}
	}
}

// updatingGoldens reports whether a human asked to rewrite the baselines.
func updatingGoldens() bool { return os.Getenv("UPDATE_GOLDEN") == "1" }

// view describes a browser context. The zero value is a 1440x900 light page
// with JavaScript on and every request that leaves baseURL aborted, so remote
// images and analytics cannot make tests flaky.
type view struct {
	width, height int
	dark          bool
	online        bool // let requests leave baseURL
	clipboard     bool // grant clipboard read and write
}

// open loads path in a fresh context. An uncaught page error fails the test.
func open(t *testing.T, path string, v view) playwright.Page {
	t.Helper()
	opts := playwright.BrowserNewContextOptions{
		Viewport:          &playwright.Size{Width: cmp.Or(v.width, 1440), Height: cmp.Or(v.height, 900)},
		DeviceScaleFactor: new(float64(1)),
		ColorScheme:       playwright.ColorSchemeLight,
	}
	if v.dark {
		opts.ColorScheme = playwright.ColorSchemeDark
	}
	if v.clipboard {
		opts.Permissions = []string{"clipboard-read", "clipboard-write"}
	}
	browserCtx, err := chromium(t).NewContext(opts)
	must(t, err)
	t.Cleanup(func() { browserCtx.Close() })
	browserCtx.SetDefaultTimeout(10_000) // fail a stuck wait fast; nothing local takes this long
	if !v.online {
		must(t, browserCtx.Route("**/*", func(route playwright.Route) {
			if strings.HasPrefix(route.Request().URL(), baseURL) {
				route.Continue()
			} else {
				route.Abort()
			}
		}))
	}
	page, err := browserCtx.NewPage()
	must(t, err)
	var mu sync.Mutex
	var pageErrors []string
	page.OnPageError(func(err error) {
		mu.Lock()
		defer mu.Unlock()
		pageErrors = append(pageErrors, err.Error())
	})
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, e := range pageErrors {
			t.Errorf("uncaught page error on %s: %s", path, e)
		}
	})
	_, err = page.Goto(baseURL + path)
	must(t, err)
	return page
}

// openSnapshot loads path at a width and theme, opens the overlay in state
// and settles fonts and transitions so computed values are final.
func openSnapshot(t *testing.T, path, state string, width int, theme string) playwright.Page {
	t.Helper()
	page := open(t, path, view{width: width, dark: theme == "dark"})
	_, err := page.Evaluate(`() => document.fonts.ready`)
	must(t, err)
	openOverlay(t, page, state)
	settle(t, page)
	return page
}

// settle waits for running transitions and finite animations to finish.
func settle(t *testing.T, page playwright.Page) {
	t.Helper()
	_, err := page.Evaluate(`() => Promise.all(document.getAnimations()
		.filter(a => a.effect?.getComputedTiming().endTime !== Infinity)
		.map(a => a.finished.catch(() => {})))`)
	must(t, err)
}

// openOverlay opens the command palette ("palette") or the header menu
// ("menu"), which is "More" on desktop and the whole nav below; "" is a no-op.
func openOverlay(t *testing.T, page playwright.Page, state string) {
	t.Helper()
	switch state {
	case "":
	case "palette":
		must(t, page.Locator("[data-command-open]:visible").First().Click())
		must(t, page.Locator("[data-command-result]").First().WaitFor())
	case "menu":
		must(t, page.Locator("[data-nav-toggle]").Click())
		// site.js adds .is-open a frame after unhiding the menu.
		must(t, page.Locator(".site-menu.is-open").WaitFor())
	default:
		t.Fatalf("openOverlay: unknown state %q", state)
	}
}

// evalJSON evaluates js and decodes its JSON result into T, which avoids
// playwright-go's int-or-float64 numbers and untyped maps.
func evalJSON[T any](t *testing.T, page playwright.Page, js string, args ...any) T {
	t.Helper()
	raw, err := page.Evaluate(js, args...)
	must(t, err)
	b, err := json.Marshal(raw)
	must(t, err)
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("decode %s result %s: %v", js, b, err)
	}
	return v
}

// waitUntil waits for js to return a truthy value.
func waitUntil(t *testing.T, page playwright.Page, js string) {
	t.Helper()
	if _, err := page.WaitForFunction(js, nil); err != nil {
		t.Fatalf("wait for %s: %v", js, err)
	}
}

// must stops the test on an error from setup or the browser driver.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// press sends each key to the focused element in order.
func press(t *testing.T, page playwright.Page, keys ...string) {
	t.Helper()
	for _, k := range keys {
		must(t, page.Keyboard().Press(k))
	}
}
