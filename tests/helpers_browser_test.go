package site_test

import (
	"cmp"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// view describes a browser context. The zero value is a 1440x900 light page
// with JavaScript on and every request that leaves baseURL aborted, so remote
// images and analytics cannot make tests flaky.
type view struct {
	width, height int
	dark          bool
	online        bool // let requests leave baseURL
	clipboard     bool // grant clipboard read and write
	touch         bool // a phone: touch input and no hover
}

// open loads path in a fresh context. An uncaught page error fails the test.
func open(t *testing.T, path string, config view) playwright.Page {
	t.Helper()
	options := playwright.BrowserNewContextOptions{
		Viewport: &playwright.Size{
			Width:  cmp.Or(config.width, 1440),
			Height: cmp.Or(config.height, 900),
		},
		DeviceScaleFactor: new(float64(1)),
		ColorScheme:       playwright.ColorSchemeLight,
	}
	if config.dark {
		options.ColorScheme = playwright.ColorSchemeDark
	}
	if config.touch {
		options.HasTouch = new(true)
		options.IsMobile = new(true)
	}
	if config.clipboard {
		options.Permissions = []string{"clipboard-read", "clipboard-write"}
	}
	browserCtx, err := chromium(t).NewContext(options)
	must(t, err)
	t.Cleanup(func() { browserCtx.Close() })
	// Fail a stuck wait fast; nothing local takes this long.
	browserCtx.SetDefaultTimeout(10_000)
	if !config.online {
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
		for _, pageError := range pageErrors {
			t.Errorf("uncaught page error on %s: %s", path, pageError)
		}
	})
	_, err = page.Goto(baseURL + path)
	must(t, err)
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
	encoded, err := json.Marshal(raw)
	must(t, err)
	var result T
	if err := json.Unmarshal(encoded, &result); err != nil {
		t.Fatalf("decode %s result %s: %v", js, encoded, err)
	}
	return result
}

// waitUntil waits for js to return a truthy value.
func waitUntil(t *testing.T, page playwright.Page, js string) {
	t.Helper()
	if _, err := page.WaitForFunction(js, nil); err != nil {
		t.Fatalf("wait for %s: %v", js, err)
	}
}

// press sends each key to the focused element in order.
func press(t *testing.T, page playwright.Page, keys ...string) {
	t.Helper()
	for _, key := range keys {
		must(t, page.Keyboard().Press(key))
	}
}

// rect is a DOMRect as getBoundingClientRect().toJSON() returns it.
type rect struct{ Left, Top, Right, Bottom float64 }

// rectOf is page JS returning the rect of the first element matching its arg.
const rectOf = `sel => document.querySelector(sel).getBoundingClientRect().toJSON()`

// inside reports whether r fits in size, allowing 1px for subpixel layout.
func (r rect) inside(size playwright.Size) bool {
	return r.Left >= -1 && r.Top >= -1 &&
		r.Right <= float64(size.Width)+1 && r.Bottom <= float64(size.Height)+1
}

// chromium starts Chromium on first use, so static tests never pay for it.
func chromium(t *testing.T) playwright.Browser {
	t.Helper()
	browser, err := launchBrowser()
	if err != nil {
		t.Fatalf("launch chromium: %v", err)
	}
	return browser
}
