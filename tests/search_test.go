package site_test

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// paletteState is what a user and a screen reader see of the command palette.
type paletteState struct {
	Modal    bool     // open as a native modal dialog
	Focus    string   // id, or class when there is no id, of the focused element
	Expanded []string // aria-expanded of every search trigger
	Active   string   // the input's aria-activedescendant
}

func readPalette(t *testing.T, page playwright.Page) paletteState {
	t.Helper()
	return evalJSON[paletteState](t, page, `() => ({
		Modal: document.querySelector("[data-command-palette]").matches(":modal"),
		Focus: document.activeElement.id || document.activeElement.className,
		Expanded: [...document.querySelectorAll("[data-command-open]")].map(b => b.getAttribute("aria-expanded")),
		Active: document.querySelector("[data-command-input]").getAttribute("aria-activedescendant") ?? "",
	})`)
}

// stubPagefind serves a fake Pagefind module, so a test controls the results.
func stubPagefind(t *testing.T, page playwright.Page, module string) {
	t.Helper()
	must(t, page.Route("**/pagefind/pagefind.js", func(r playwright.Route) {
		r.Fulfill(playwright.RouteFulfillOptions{Body: module, ContentType: new("text/javascript")})
	}))
}

const (
	openTrigger    = "[data-command-open]:visible"
	pagefindResult = `[data-command-source="pagefind"]`
	paletteInput   = "command-palette-input"
	// The close event, which resets aria-expanded, fires a task after close().
	waitPaletteShut = `() => !document.querySelector("[data-command-palette]").open &&
		document.activeElement.matches("[data-command-open]") &&
		[...document.querySelectorAll("[data-command-open]")].every(b => b.ariaExpanded === "false")`
)

func TestCommandPalette(t *testing.T) {
	t.Run("flow", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		must(t, page.Locator(openTrigger).Click())
		opened := readPalette(t, page)
		if d := diff(paletteState{Modal: true, Focus: paletteInput, Expanded: []string{"true", "true"}, Active: opened.Active}, opened); d != "" || opened.Active == "" {
			t.Errorf("after clicking search, with an active option %q:\n%s", opened.Active, d)
		}
		press(t, page, "ArrowDown")
		if got := readPalette(t, page).Active; got == opened.Active {
			t.Errorf("ArrowDown: active option stays %q", got)
		}
		if evalJSON[bool](t, page, `() => performance.getEntriesByType("resource").some(e => e.name.includes("/pagefind/"))`) {
			t.Error("Pagefind loaded before the first query")
		}
		must(t, page.Locator("[data-command-input]").Fill("goroutine"))
		must(t, page.Locator(pagefindResult).First().WaitFor())

		press(t, page, "Escape")
		waitUntil(t, page, waitPaletteShut)

		// "/" is ignored while a button has focus, as typing into controls must be.
		_, err := page.Evaluate(`() => document.activeElement.blur()`)
		must(t, err)
		press(t, page, "/")
		if got := readPalette(t, page); !got.Modal || got.Focus != paletteInput {
			t.Fatalf(`"/" did not open the palette with the input focused: %+v`, got)
		}
		must(t, page.Locator("[data-command-input]").Fill("postgres"))
		must(t, page.Locator(pagefindResult).First().WaitFor())
		press(t, page, "Enter")
		// Requests off baseURL are aborted, so a result linking production never lands.
		must(t, page.WaitForURL(regexp.MustCompile("^"+regexp.QuoteMeta(baseURL)+"/.+/$")))
	})

	t.Run("close button restores focus", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		must(t, page.Locator(openTrigger).Click())
		must(t, page.Locator("[data-command-close]").Click())
		waitUntil(t, page, waitPaletteShut)
	})

	t.Run("clearing the query restores the quick links", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		must(t, page.Locator(openTrigger).Click())
		input := page.Locator("[data-command-input]")
		must(t, input.Fill("goroutine"))
		must(t, page.Locator(pagefindResult).First().WaitFor())
		must(t, input.Fill(""))
		got := evalJSON[[]int](t, page, `() => [
			document.querySelectorAll('[data-command-source="quick-link"]').length,
			document.querySelector("[data-command-quick-links]").content.querySelectorAll("[data-title]").length,
		]`)
		if got[0] == 0 || got[0] != got[1] {
			t.Errorf("after clearing: %d quick links, want all %d", got[0], got[1])
		}
	})

	t.Run("no results shows the empty state", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		stubPagefind(t, page, `export async function search() { return { results: [] } }`)
		must(t, page.Locator(openTrigger).Click())
		must(t, page.Locator("[data-command-input]").Fill("no matches"))
		must(t, page.Locator("[data-command-empty]").WaitFor())
		if n, err := page.Locator("[data-command-result]").Count(); err != nil || n != 0 {
			t.Errorf("empty state shows %d results (err %v), want 0", n, err)
		}
	})

	t.Run("a slow earlier query cannot replace newer results", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		// "first" resolves only when the test releases it, after "latest" rendered.
		stubPagefind(t, page, `
			let release
			window.releaseFirst = () => release()
			const hit = query => ({ data: async () => {
				if (query === "first") window.firstDone = true
				return { url: "/about/", meta: { title: query }, plain_excerpt: query }
			} })
			export async function search(query) {
				window.searched = [...(window.searched ?? []), query]
				if (query === "first") await new Promise(r => { release = r })
				return { results: [hit(query)] }
			}`)
		must(t, page.Locator(openTrigger).Click())
		input := page.Locator("[data-command-input]")
		must(t, input.Fill("first"))
		waitUntil(t, page, `() => window.searched?.includes("first")`)
		must(t, input.Fill("latest"))
		title := page.Locator(pagefindResult + " strong")
		must(t, title.WaitFor())
		_, err := page.Evaluate(`() => window.releaseFirst()`)
		must(t, err)
		// Each evaluate is a new task, so the palette's promise chain has settled.
		waitUntil(t, page, `() => window.firstDone`)
		if got, err := title.TextContent(); err != nil || got != "latest" {
			t.Errorf("result after the slow query settled: %q (err %v), want latest", got, err)
		}
	})
}

func TestSearchIndex(t *testing.T) {
	// One page per writing section plus the standalone pages, found by title.
	want := map[string]string{} // title -> URL path
	for _, section := range siteSections(t) {
		for _, p := range builtPages(t) {
			if strings.HasPrefix(p.path, "/"+section+"/") && meta(p.doc, "og:type") == "article" {
				want[meta(p.doc, "og:title")] = p.path
				break
			}
		}
	}
	for _, path := range []string{"/about/", "/blogroll/", "/appearances/", "/maxims/"} {
		want[meta(pageAt(t, path).doc, "og:title")] = path
	}
	unlisted := meta(pageAt(t, "/kitchen-sink/").doc, "og:title")
	queries := append(slices.Sorted(maps.Keys(want)), unlisted)

	page := open(t, "/", view{})
	got := evalJSON[map[string][]string](t, page, `async queries => {
		const pagefind = await import("/pagefind/pagefind.js")
		const out = {}
		for (const q of queries) {
			const found = await pagefind.search(q)
			out[q] = await Promise.all(found.results.slice(0, 10).map(r => r.data().then(d => d.url)))
		}
		return out
	}`, queries)
	for q, path := range want {
		if !slices.Contains(got[q], path) {
			t.Errorf("search %q: %s is not in the top 10 %q", q, path, got[q])
		}
	}
	for q, urls := range got {
		for _, u := range urls {
			if u == "/kitchen-sink/" || u == "/archive/" || strings.HasPrefix(u, "/tags/") {
				t.Errorf("search %q returns unlisted page %s", q, u)
			}
		}
	}
}

func TestKeyboardShortcuts(t *testing.T) {
	for _, tc := range []struct{ key, path string }{
		{"h", "/"}, {"a", "/archive/"}, {"t", "/tags/"}, {"p", "/about/"}, {"m", "/maxims/"}, {"b", "/blogroll/"},
	} {
		t.Run("g "+tc.key, func(t *testing.T) {
			t.Parallel()
			start := "/"
			if tc.path == "/" {
				start = "/about/"
			}
			page := open(t, start, view{})
			press(t, page, "g", tc.key)
			must(t, page.WaitForURL(baseURL+tc.path))
		})
	}
	t.Run("g d", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		press(t, page, "g", "d")
		if got := evalJSON[string](t, page, `() => document.documentElement.dataset.theme`); got != "dark" {
			t.Errorf("g d: theme is %q, want dark", got)
		}
	})
}
