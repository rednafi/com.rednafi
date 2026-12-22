package site_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

const (
	openTrigger    = "[data-command-open]:visible"
	pagefindResult = `[data-command-source="pagefind"]`
	paletteInput   = "command-palette-input"
	// The close event, which resets aria-expanded, fires a task after close().
	waitPaletteShut = `() => !document.querySelector("[data-command-palette]").open &&
		document.activeElement.matches("[data-command-open]") &&
		[...document.querySelectorAll("[data-command-open]")]
			.every(b => b.ariaExpanded === "false")`
)

func TestCommandPalette(t *testing.T) {
	t.Run("clicking search opens a modal with the input focused", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		must(t, page.Locator(openTrigger).Click())
		opened := readPalette(t, page)
		if !opened.Modal {
			t.Error("the palette is not a modal dialog")
		}
		if opened.Focus != paletteInput {
			t.Errorf("focus is on %q, want %q", opened.Focus, paletteInput)
		}
		if !slices.Equal(opened.Expanded, []string{"true", "true"}) {
			t.Errorf("the triggers' aria-expanded are %q, want true", opened.Expanded)
		}
		if opened.Active == "" {
			t.Error("no option is active")
		}
	})

	t.Run("arrow keys move the active option", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		must(t, page.Locator(openTrigger).Click())
		before := readPalette(t, page).Active
		press(t, page, "ArrowDown")
		if got := readPalette(t, page).Active; got == before {
			t.Errorf("after ArrowDown, the active option stays %q", got)
		}
	})

	t.Run("Pagefind loads only for the first query", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		must(t, page.Locator(openTrigger).Click())
		pagefindLoaded := `() => performance.getEntriesByType("resource")
			.some(e => e.name.includes("/pagefind/"))`
		if evalJSON[bool](t, page, pagefindLoaded) {
			t.Error("Pagefind loaded before the first query")
		}
		must(t, page.Locator("[data-command-input]").Fill("goroutine"))
		must(t, page.Locator(pagefindResult).First().WaitFor())
	})

	t.Run("Escape closes it and restores focus", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		must(t, page.Locator(openTrigger).Click())
		press(t, page, "Escape")
		waitUntil(t, page, waitPaletteShut)
	})

	t.Run("slash opens it with the input focused", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		press(t, page, "/")
		if got := readPalette(t, page); !got.Modal || got.Focus != paletteInput {
			t.Errorf(`after "/", the palette is %+v, want a modal with the input focused`,
				got)
		}
	})

	t.Run("Enter opens the active result", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		must(t, page.Locator(openTrigger).Click())
		must(t, page.Locator("[data-command-input]").Fill("postgres"))
		must(t, page.Locator(pagefindResult).Nth(1).WaitFor())
		press(t, page, "ArrowDown")
		active := evalJSON[string](t, page, `() => document.getElementById(document
			.querySelector("[data-command-input]").getAttribute("aria-activedescendant"))
			.getAttribute("href")`)
		press(t, page, "Enter")
		must(t, page.WaitForURL(baseURL+active))
	})

	t.Run("the search input is at least 16px on phones", func(t *testing.T) {
		t.Parallel()
		// iOS Safari zooms the page into a smaller input on focus.
		page := open(t, "/", view{width: 390, height: 844})
		openOverlay(t, page, "palette")
		size := evalJSON[float64](t, page, `() => parseFloat(getComputedStyle(
			document.querySelector("[data-command-input]")).fontSize)`)
		if size < 16 {
			t.Errorf("the search input font is %gpx, want at least 16px", size)
		}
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
		got := evalJSON[struct{ Shown, All int }](t, page, `() => ({
			Shown: document.querySelectorAll('[data-command-source="quick-link"]').length,
			All: document.querySelector("[data-command-quick-links]").content
				.querySelectorAll("[data-title]").length,
		})`)
		if got.Shown == 0 || got.Shown != got.All {
			t.Errorf("after clearing, %d quick links show, want all %d", got.Shown, got.All)
		}
	})

	t.Run("no results shows the empty state", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		stubPagefind(t, page, `export async function search() { return { results: [] } }`)
		must(t, page.Locator(openTrigger).Click())
		must(t, page.Locator("[data-command-input]").Fill("no matches"))
		must(t, page.Locator("[data-command-empty]").WaitFor())
		count, err := page.Locator("[data-command-result]").Count()
		if err != nil || count != 0 {
			t.Errorf("the empty state shows %d results (err %v), want 0", count, err)
		}
	})

	t.Run("results name a section as the rest of the site does", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		topics := evalJSON[map[string]string](t, page, `() => Object.fromEntries(
			[...document.querySelectorAll(".home-topics a")]
				.map(a => [a.getAttribute("href"), a.textContent]))`)
		if len(topics) == 0 {
			t.Fatal("the home page lists no topics to compare with")
		}
		stubPagefind(t, page, `export async function search(url) {
			return { results: [{ data: async () => ({ url, meta: { title: url } }) }] }
		}`)
		must(t, page.Locator(openTrigger).Click())
		for url, want := range topics {
			must(t, page.Locator("[data-command-input]").Fill(url))
			result := page.Locator(pagefindResult, playwright.PageLocatorOptions{
				HasText: url,
			})
			got, err := result.Locator(".command-palette__result-meta").TextContent()
			must(t, err)
			if got != want {
				t.Errorf("search calls %s %q, want %q as on the home page", url, got, want)
			}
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
				if (query === "first") await new Promise(resolve => { release = resolve })
				return { results: [hit(query)] }
			}`)
		must(t, page.Locator(openTrigger).Click())
		input := page.Locator("[data-command-input]")
		must(t, input.Fill("first"))
		waitUntil(t, page, `() => window.searched?.includes("first")`)
		must(t, input.Fill("latest"))
		resultTitle := page.Locator(pagefindResult + " strong")
		must(t, resultTitle.WaitFor())
		_, err := page.Evaluate(`() => window.releaseFirst()`)
		must(t, err)
		// Each evaluate is a new task, so the palette's promise chain has settled.
		waitUntil(t, page, `() => window.firstDone`)
		got, err := resultTitle.TextContent()
		if err != nil || got != "latest" {
			t.Errorf("after the slow query settled, the result is %q (err %v), want latest",
				got, err)
		}
	})
}

// searchTop10 returns the URL paths of the top 10 Pagefind results for each
// query.
const searchTop10 = `async queries => {
	const pagefind = await import("/pagefind/pagefind.js")
	const urls = {}
	for (const query of queries) {
		const found = await pagefind.search(query)
		const top = found.results.slice(0, 10)
		urls[query] = await Promise.all(top.map(result => result.data().then(d => d.url)))
	}
	return urls
}`

func TestSearchIndex(t *testing.T) {
	// One post per writing section plus the standalone pages, found by title.
	want := map[string]string{} // title -> URL path
	for _, section := range siteSections(t) {
		for _, page := range builtPages(t) {
			if strings.HasPrefix(page.path, "/"+section+"/") && isPost(page) {
				want[meta(page.doc, "og:title")] = page.path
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
	results := evalJSON[map[string][]string](t, page, searchTop10, queries)
	for query, path := range want {
		if !slices.Contains(results[query], path) {
			t.Errorf("search %q: %s is not in the top 10 %q", query, path, results[query])
		}
	}
	for query, paths := range results {
		for _, path := range paths {
			unlisted := path == "/kitchen-sink/" || path == "/archive/" ||
				strings.HasPrefix(path, "/tags/")
			if unlisted {
				t.Errorf("search %q returns the unlisted page %s", query, path)
			}
		}
	}
}

func TestKeyboardShortcuts(t *testing.T) {
	for _, tc := range []struct{ key, path string }{
		{"h", "/"}, {"a", "/archive/"}, {"t", "/tags/"},
		{"p", "/about/"}, {"m", "/maxims/"}, {"b", "/blogroll/"},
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

	t.Run("typing in a field triggers no shortcut", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		openOverlay(t, page, "palette")
		_, err := page.Evaluate(`() => navigation.addEventListener("navigate",
			() => window.navigated = true)`)
		must(t, err)
		press(t, page, "g", "a")
		got := evalJSON[struct {
			Navigated bool
			Typed     string
		}](t, page, `() => ({
			Navigated: !!window.navigated,
			Typed: document.querySelector("[data-command-input]").value,
		})`)
		if got.Navigated || got.Typed != "ga" {
			t.Errorf("typing g a in the search field navigated %t and typed %q, "+
				"want no navigation and ga", got.Navigated, got.Typed)
		}
	})

	t.Run("g d", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		press(t, page, "g", "d")
		theme := evalJSON[string](t, page, `() => document.documentElement.dataset.theme`)
		if theme != "dark" {
			t.Errorf("after g d, the theme is %q, want dark", theme)
		}
	})
}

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
		Expanded: [...document.querySelectorAll("[data-command-open]")]
			.map(b => b.getAttribute("aria-expanded")),
		Active: document.querySelector("[data-command-input]")
			.getAttribute("aria-activedescendant") ?? "",
	})`)
}

// stubPagefind serves a fake Pagefind module, so a test controls the results.
func stubPagefind(t *testing.T, page playwright.Page, module string) {
	t.Helper()
	must(t, page.Route("**/pagefind/pagefind.js", func(route playwright.Route) {
		route.Fulfill(playwright.RouteFulfillOptions{
			Body:        module,
			ContentType: new("text/javascript"),
		})
	}))
}
