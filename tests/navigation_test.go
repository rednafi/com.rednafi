package site_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// visibleHrefs returns the href of every rendered element matching sel.
func visibleHrefs(t *testing.T, page playwright.Page, sel string) []string {
	t.Helper()
	return evalJSON[[]string](t, page, `sel => [...document.querySelectorAll(sel)]
		.filter(e => e.checkVisibility()).map(e => e.getAttribute("href"))`, sel)
}

func TestMenu(t *testing.T) {
	for _, size := range []playwright.Size{{Width: 390, Height: 844}, {Width: 834, Height: 1112}, {Width: 1440, Height: 900}} {
		t.Run(fmt.Sprint(size.Width), func(t *testing.T) {
			t.Parallel()
			page := open(t, "/", view{width: size.Width, height: size.Height})
			toggle := page.Locator("[data-nav-toggle]")
			expanded := func() string {
				v, err := toggle.GetAttribute("aria-expanded")
				must(t, err)
				return v
			}
			must(t, toggle.Hover())
			if expanded() != "false" {
				t.Error("hovering the menu button opens the menu")
			}
			inline := visibleHrefs(t, page, ".site-nav a")
			must(t, toggle.Click())
			must(t, page.Locator(".site-menu.is-open").WaitFor())
			settle(t, page)

			// Every footer destination is reachable from the header, once.
			footer := slices.DeleteFunc(visibleHrefs(t, page, ".site-footer nav a"), func(h string) bool { return h == "/index.xml" })
			header := append(inline, visibleHrefs(t, page, "[data-nav-menu] nav a")...)
			slices.Sort(footer)
			slices.Sort(header)
			if d := diff(footer, header); d != "" {
				t.Errorf("header links (inline and menu) differ from the footer (want footer, got header):\n%s", d)
			}
			if box := evalJSON[rect](t, page, rectOf, "[data-nav-menu]"); !box.inside(size) {
				t.Errorf("open menu %+v leaves the %dx%d viewport", box, size.Width, size.Height)
			}

			must(t, page.Locator("[data-nav-menu] nav a:visible").First().Focus())
			for _, sel := range []string{"[data-nav]", ".site-header"} {
				must(t, page.Locator(sel).DispatchEvent("mouseleave", nil))
			}
			if expanded() != "true" {
				t.Error("the pointer leaving closes a menu that holds keyboard focus")
			}

			press(t, page, "Escape")
			waitUntil(t, page, `() => document.querySelector("[data-nav-menu]").hidden &&
				document.activeElement.matches("[data-nav-toggle]")`)

			must(t, toggle.Click())
			must(t, page.Mouse().Click(2, float64(size.Height-2)))
			waitUntil(t, page, `() => document.querySelector("[data-nav-toggle]").ariaExpanded === "false"`)
		})
	}

	t.Run("aria-current", func(t *testing.T) {
		for _, tc := range []struct {
			page, nav string
			want      map[string]string // href -> aria-current, for every marked link
		}{
			{"/tags/", "site-nav", map[string]string{"/tags/": "page"}},
			{"/tags/go/", "site-nav", map[string]string{"/tags/": "true"}},
			{"/go/", "site-nav", map[string]string{}},
			{"/blogroll/", "site-footer", map[string]string{"/blogroll/": "page"}},
		} {
			got := map[string]string{}
			for _, nav := range findAll(pageAt(t, tc.page).doc, is("", tc.nav)) {
				for _, a := range findAll(nav, is("a")) {
					if v := attr(a, "aria-current"); v != "" {
						got[attr(a, "href")] = v
					}
				}
			}
			if d := diff(tc.want, got); d != "" {
				t.Errorf("%s: .%s aria-current by href:\n%s", tc.page, tc.nav, d)
			}
		}
	})
}

func TestTheme(t *testing.T) {
	for _, tc := range []struct {
		name         string
		dark         bool // the OS prefers dark
		stored, want string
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
			if got := themeState(t, page)[0]; got != tc.want {
				t.Errorf("theme %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("flip", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{})
		check := func(when string, want ...string) {
			t.Helper()
			if d := diff(want, themeState(t, page)); d != "" {
				t.Errorf("%s: [theme stored aria-pressed]:\n%s", when, d)
			}
		}
		check("on load", "light", "null", "false")
		must(t, page.Locator("[data-theme-flip]").Click())
		check("after a click", "dark", "dark", "true")
		_, err := page.Goto(baseURL + "/archive/")
		must(t, err)
		check("after navigating", "dark", "dark", "true")
		must(t, page.Locator("[data-theme-flip]").Focus())
		press(t, page, "Enter")
		check("after Enter", "light", "light", "false")
	})

	t.Run("menu radios", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/", view{width: 834})
		openOverlay(t, page, "menu")
		must(t, page.Locator(`[data-theme-set="system"]`).Focus())
		press(t, page, "ArrowRight")
		got := evalJSON[[]string](t, page, `() => [document.activeElement.dataset.themeSet,
			...[...document.querySelectorAll("[data-theme-set]")].map(b => b.ariaChecked + " " + b.tabIndex)]`)
		// light, system, dark: only the checked radio is in the tab order.
		if d := diff([]string{"dark", "false -1", "false -1", "true 0"}, got); d != "" {
			t.Errorf("ArrowRight from system: [focus, radios]:\n%s", d)
		}
		if got := themeState(t, page); got[0] != "dark" || got[2] != "true" {
			t.Errorf("after choosing dark in the menu: [theme stored aria-pressed] = %q, want dark and true", got)
		}
	})
}

// themeState returns the applied theme, the stored choice and the flip's aria-pressed.
func themeState(t *testing.T, page playwright.Page) []string {
	t.Helper()
	return evalJSON[[]string](t, page, `() => [document.documentElement.dataset.theme,
		String(localStorage.getItem("theme")), document.querySelector("[data-theme-flip]").ariaPressed]`)
}
