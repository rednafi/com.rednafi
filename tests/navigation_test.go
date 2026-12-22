package site_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

func TestMenu(t *testing.T) {
	sizes := []playwright.Size{
		{Width: 390, Height: 844}, {Width: 834, Height: 1112}, {Width: 1440, Height: 900},
	}
	for _, size := range sizes {
		t.Run(fmt.Sprint(size.Width), func(t *testing.T) {
			t.Parallel()
			openHome := func(t *testing.T) (playwright.Page, playwright.Locator) {
				t.Helper()
				page := open(t, "/", view{width: size.Width, height: size.Height})
				return page, page.Locator("[data-nav-toggle]")
			}

			t.Run("hovering the button does not open it", func(t *testing.T) {
				page, toggle := openHome(t)
				must(t, toggle.Hover())
				if got := ariaExpanded(t, toggle); got != "false" {
					t.Errorf("after hovering, aria-expanded is %q, want false", got)
				}
				if hidden := evalJSON[bool](t, page,
					`() => document.querySelector("[data-nav-menu]").hidden`); !hidden {
					t.Error("after hovering, the menu is shown")
				}
			})

			t.Run("the header reaches every footer link once", func(t *testing.T) {
				page, _ := openHome(t)
				inline := visibleHrefs(t, page, ".site-nav a")
				openOverlay(t, page, "menu")
				settle(t, page)
				footer := slices.DeleteFunc(visibleHrefs(t, page, ".site-footer nav a"),
					func(href string) bool { return href == "/index.xml" })
				header := append(inline, visibleHrefs(t, page, "[data-nav-menu] nav a")...)
				slices.Sort(footer)
				slices.Sort(header)
				if !slices.Equal(header, footer) {
					t.Errorf("header links (inline and menu) are %q, want the footer's %q",
						header, footer)
				}
			})

			t.Run("it stays open while it holds focus", func(t *testing.T) {
				page, toggle := openHome(t)
				openOverlay(t, page, "menu")
				must(t, page.Locator("[data-nav-menu] nav a:visible").First().Focus())
				for _, selector := range []string{"[data-nav]", ".site-header"} {
					must(t, page.Locator(selector).DispatchEvent("mouseleave", nil))
				}
				if got := ariaExpanded(t, toggle); got != "true" {
					t.Errorf("after the pointer left a focused menu, aria-expanded is %q, "+
						"want true", got)
				}
			})

			t.Run("Escape closes it and focuses the button", func(t *testing.T) {
				page, _ := openHome(t)
				openOverlay(t, page, "menu")
				press(t, page, "Escape")
				waitUntil(t, page, `() =>
					document.querySelector("[data-nav-menu]").hidden &&
					document.activeElement.matches("[data-nav-toggle]")`)
			})

			t.Run("a click outside closes it", func(t *testing.T) {
				page, _ := openHome(t)
				openOverlay(t, page, "menu")
				must(t, page.Mouse().Click(2, float64(size.Height-2)))
				waitUntil(t, page, `() =>
					document.querySelector("[data-nav-toggle]").ariaExpanded === "false"`)
			})
		})
	}

	t.Run("aria-current marks the current page", func(t *testing.T) {
		for _, tc := range []struct {
			path string
			nav  string            // class of the nav that holds the links
			want map[string]string // href -> aria-current, for every marked link
		}{
			{"/tags/", "site-nav", map[string]string{"/tags/": "page"}},
			{"/tags/go/", "site-nav", map[string]string{"/tags/": "true"}},
			{"/go/", "site-nav", map[string]string{}},
			{"/blogroll/", "site-footer", map[string]string{"/blogroll/": "page"}},
		} {
			got := map[string]string{}
			for _, nav := range findAll(pageAt(t, tc.path).doc, is("", tc.nav)) {
				for _, link := range findAll(nav, is("a")) {
					if current := attr(link, "aria-current"); current != "" {
						got[attr(link, "href")] = current
					}
				}
			}
			if !maps.Equal(got, tc.want) {
				t.Errorf("%s: .%s aria-current by href is %v, want %v",
					tc.path, tc.nav, got, tc.want)
			}
		}
	})
}

func TestTheme(t *testing.T) {
	for _, tc := range []struct {
		name   string
		dark   bool   // the OS prefers dark
		stored string // the saved choice, if any
		want   string
	}{
		{"light system", false, "", "light"},
		{"dark system", true, "", "dark"},
		{"stored light beats a dark system", true, "light", "light"},
		{"stored dark beats a light system", false, "dark", "dark"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			page := open(t, "/", view{dark: tc.dark})
			if tc.stored != "" {
				_, err := page.Evaluate(`v => localStorage.setItem("theme", v)`, tc.stored)
				must(t, err)
				_, err = page.Reload()
				must(t, err)
			}
			if got := readTheme(t, page).Theme; got != tc.want {
				t.Errorf("theme is %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("the stored theme applies before the first paint", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		_, err := page.Evaluate(`() => localStorage.setItem("theme", "dark")`)
		must(t, err)
		// Nothing paints before <body> exists, so the theme must be set by then.
		must(t, page.AddInitScript(playwright.Script{Content: new(`
			new MutationObserver((_, observer) => {
				if (!document.body) return
				window.themeAtBody = document.documentElement.dataset.theme ?? "unset"
				observer.disconnect()
			}).observe(document, { childList: true, subtree: true })`)}))
		_, err = page.Reload()
		must(t, err)
		if got := evalJSON[string](t, page, `() => window.themeAtBody`); got != "dark" {
			t.Errorf("when <body> starts, the theme is %q, want the stored dark", got)
		}
	})

	t.Run("the browser's own chrome matches the page background", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		for _, theme := range []string{"light", "dark"} {
			colors := evalJSON[struct{ Chrome, Page string }](t, page, `() => {
				const probe = document.createElement("i")
				probe.style.color = document.querySelector("[name=theme-color]").content
				document.body.append(probe)
				const chrome = getComputedStyle(probe).color
				probe.style.color = "var(--bg)"
				return { Chrome: chrome, Page: getComputedStyle(probe).color }
			}`)
			if colors.Chrome != colors.Page {
				t.Errorf("in the %s theme, theme-color is %s, want the page's %s",
					theme, colors.Chrome, colors.Page)
			}
			must(t, page.Locator("[data-theme-flip]").Click())
		}
	})

	t.Run("the flip button switches and keeps the theme", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		light := themeState{Theme: "light", Stored: "light", Pressed: "false"}
		dark := themeState{Theme: "dark", Stored: "dark", Pressed: "true"}

		onLoad := themeState{Theme: "light", Stored: "null", Pressed: "false"}
		if got := readTheme(t, page); got != onLoad {
			t.Errorf("on load, the theme is %+v, want %+v", got, onLoad)
		}

		must(t, page.Locator("[data-theme-flip]").Click())
		if got := readTheme(t, page); got != dark {
			t.Errorf("after a click, the theme is %+v, want %+v", got, dark)
		}

		_, err := page.Goto(baseURL + "/archive/")
		must(t, err)
		if got := readTheme(t, page); got != dark {
			t.Errorf("after navigating, the theme is %+v, want %+v", got, dark)
		}

		must(t, page.Locator("[data-theme-flip]").Focus())
		press(t, page, "Enter")
		if got := readTheme(t, page); got != light {
			t.Errorf("after Enter, the theme is %+v, want %+v", got, light)
		}
	})

	t.Run("arrow keys move the menu theme radios", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{width: 834})
		openOverlay(t, page, "menu")
		must(t, page.Locator(`[data-theme-set="system"]`).Focus())
		press(t, page, "ArrowRight")

		focused := evalJSON[string](t, page,
			`() => document.activeElement.dataset.themeSet`)
		if focused != "dark" {
			t.Errorf("ArrowRight from system focuses %q, want dark", focused)
		}
		// In order light, system, dark; only the checked radio is in the tab order.
		radios := evalJSON[[]string](t, page, `() => [...document.querySelectorAll(
			"[data-theme-set]")].map(b => b.ariaChecked + " " + b.tabIndex)`)
		wantRadios := []string{"false -1", "false -1", "true 0"}
		if !slices.Equal(radios, wantRadios) {
			t.Errorf("radios [aria-checked tabindex] are %q, want %q", radios, wantRadios)
		}
		if got := readTheme(t, page); got.Theme != "dark" || got.Pressed != "true" {
			t.Errorf("after choosing dark in the menu, the theme is %+v, "+
				"want dark with the flip pressed", got)
		}
	})
}

// themeState is the applied theme, the stored choice ("null" for none) and
// the flip button's aria-pressed.
type themeState struct{ Theme, Stored, Pressed string }

func readTheme(t *testing.T, page playwright.Page) themeState {
	t.Helper()
	return evalJSON[themeState](t, page, `() => ({
		Theme: document.documentElement.dataset.theme,
		Stored: String(localStorage.getItem("theme")),
		Pressed: document.querySelector("[data-theme-flip]").ariaPressed,
	})`)
}

func ariaExpanded(t *testing.T, toggle playwright.Locator) string {
	t.Helper()
	expanded, err := toggle.GetAttribute("aria-expanded")
	must(t, err)
	return expanded
}

// visibleHrefs returns the href of every rendered element matching selector.
func visibleHrefs(t *testing.T, page playwright.Page, selector string) []string {
	t.Helper()
	return evalJSON[[]string](t, page, `sel => [...document.querySelectorAll(sel)]
		.filter(e => e.checkVisibility()).map(e => e.getAttribute("href"))`, selector)
}
