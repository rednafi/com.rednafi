package site_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAboutConnectLinks verifies the /about page "Connect" section lists all
// expected social links. The about page is plain markdown (no template), so the
// links live in the article content under a "Connect" heading.
func TestAboutConnectLinks(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/about/")

	heading, err := page.Locator("h2#connect").TextContent()
	require.NoError(t, err)
	require.Contains(t, strings.ToLower(heading), "connect")

	hrefsRaw, err := page.Locator(".article-content a").EvaluateAll(
		`els => els.map(e => e.getAttribute("href"))`,
	)
	require.NoError(t, err)
	hrefs := toStringSlice(hrefsRaw)

	has := func(sub string) bool {
		return slices.ContainsFunc(hrefs, func(s string) bool { return strings.Contains(s, sub) })
	}

	t.Run("has email link", func(t *testing.T) {
		assert.True(t, has("mailto:"), "connect section should have email link")
	})
	t.Run("has Bluesky link", func(t *testing.T) {
		assert.True(t, has("bsky.app"), "connect section should have Bluesky link")
	})
	t.Run("has GitHub link", func(t *testing.T) {
		assert.True(t, has("github.com"), "connect section should have GitHub link")
	})
	t.Run("has LinkedIn link", func(t *testing.T) {
		assert.True(t, has("linkedin.com"), "connect section should have LinkedIn link")
	})
	t.Run("has RSS link", func(t *testing.T) {
		assert.True(t, has("index.xml"), "connect section should have RSS link")
	})
}

// TestInternalNavigationStaysOnLocalOrigin verifies browser-facing internal
// links stay relative, so local runs do not jump to the production domain.
func TestInternalNavigationStaysOnLocalOrigin(t *testing.T) {
	t.Parallel()

	t.Run("homepage post links stay local when clicked", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")

		link := page.Locator(`.recent-writing .post-list .post > a`).First()
		href, err := link.GetAttribute("href")
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(href, "/"), "post href should be root-relative: %s", href)
		require.NotContains(t, href, "rednafi.com")

		require.NoError(t, link.Click())
		assertLocalURL(t, page)
	})

	t.Run("same-site absolute Markdown links render relative", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/zephyr/footnotes-for-the-win/")

		hrefsRaw, err := page.Locator(`.article-content a[href]`).EvaluateAll(
			`els => els.map(e => e.getAttribute("href"))`,
		)
		require.NoError(t, err)
		hrefs := toStringSlice(hrefsRaw)
		require.Contains(t, hrefs, "/")
		require.NotContains(t, hrefs, "https://rednafi.com")
	})

	t.Run("command search result links stay local when opened from the keyboard", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")

		require.NoError(t, page.Locator("[data-command-open]:visible").Click())
		require.NoError(t, page.Locator("[data-command-input]").Fill("postgres"))

		result := page.Locator(`[data-command-source="pagefind"]`).First()
		err := result.WaitFor(playwright.LocatorWaitForOptions{
			Timeout: playwright.Float(10000),
		})
		require.NoError(t, err)

		href, err := result.GetAttribute("href")
		require.NoError(t, err)
		require.NotContains(t, href, "rednafi.com")

		require.NoError(t, page.Keyboard().Press("Enter"))
		assertLocalURL(t, page)
	})
}

func TestAliasRedirectPages(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"/articles/":                    `url=/`,
		"/go/nil_interface_comparison/": `url=/go/nil-interface-comparison/`,
	}
	for path, target := range tests {
		t.Run(path, func(t *testing.T) {
			body := httpGet(t, baseURL+path)
			assert.Contains(t, body, `http-equiv=refresh`)
			assert.Contains(t, body, target)
		})
	}
}

func assertLocalURL(t *testing.T, page playwright.Page) {
	t.Helper()
	require.Eventually(t, func() bool {
		return strings.HasPrefix(page.URL(), baseURL+"/")
	}, 2*time.Second, 50*time.Millisecond)
	require.NotContains(t, page.URL(), "rednafi.com")
}

// TestTypeLabels verifies the post list correctly labels posts as
// "article", "shard", or a custom type_label from frontmatter.
func TestCategoryChips(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	posts := page.Locator(".post-list .post")
	count, err := posts.Count()
	require.NoError(t, err)
	require.Greater(t, count, 0)

	// Each post shows a section category chip (.post-cat) that links to its section.
	chipFound := false
	for i := range min(count, 30) {
		chip := posts.Nth(i).Locator(".post-cat")
		chipCount, err := chip.Count()
		require.NoError(t, err)
		if chipCount == 0 {
			continue
		}
		chipFound = true

		text, err := chip.First().TextContent()
		require.NoError(t, err)
		assert.NotEmpty(t, strings.TrimSpace(text),
			"category chip should have a non-empty label")

		href, err := chip.First().GetAttribute("href")
		require.NoError(t, err)
		assert.Regexp(t, `^/[a-z0-9-]+/$`, href,
			"category chip should link to a section, got %q", href)
	}

	assert.True(t, chipFound, "homepage posts should show a category chip")
}

// TestArchiveYearAnchorNavigation verifies year headings in the archive are
// linkable via anchor fragments and month section headings are not rendered.
func TestArchiveYearAnchorNavigation(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/archive/")

	t.Run("year heading IDs match their anchor hrefs", func(t *testing.T) {
		yearLinks := page.Locator(".archive-year h2 a")
		count, err := yearLinks.Count()
		require.NoError(t, err)
		require.Greater(t, count, 0)

		for i := range min(count, 5) {
			href, err := yearLinks.Nth(i).GetAttribute("href")
			require.NoError(t, err)
			assert.Regexp(t, `^#\d{4}$`, href, "year anchor should be #YYYY")

			// The parent h2 should have an id matching the fragment
			id := href[1:]
			found, err := page.Evaluate(`id => !!document.getElementById(id)`, id)
			require.NoError(t, err)
			assert.True(t, found.(bool), "heading id=%s should exist", id)
		}
	})

	t.Run("archive has quiet inline year post counts", func(t *testing.T) {
		count, err := page.Locator(".archive-year h2 .archive-count").Count()
		require.NoError(t, err)
		require.Greater(t, count, 0, "year headings should show post counts")
		assert.Zero(t, locatorCount(t, page.Locator(".archive-year h2 sup")), "no superscript counts")
		got, err := page.Locator(".archive-year h2 .archive-count").First().Evaluate(`el => {
			const c = getComputedStyle(el), probe = document.createElement("span");
			probe.style.color = "var(--faint)";
			el.append(probe);
			const faint = getComputedStyle(probe).color;
			probe.remove();
			return [c.verticalAlign, c.fontVariantNumeric, String(c.color === faint), el.textContent.trim()];
		}`, nil)
		require.NoError(t, err)
		v := toStringSlice(got)
		assert.Equal(t, "baseline", v[0], "count sits on the heading baseline")
		assert.Equal(t, "tabular-nums", v[1])
		assert.Equal(t, "true", v[2], "count uses --faint")
		assert.Regexp(t, `^\d+`, v[3])
	})

	t.Run("archive has no month section headings", func(t *testing.T) {
		count, err := page.Locator(".archive-month, .archive-year h3").Count()
		require.NoError(t, err)
		assert.Equal(t, 0, count)
	})
}

// TestShardsSection verifies the shards (notes) section page exists and
// lists short-form content separately from main articles.
func TestShardsSection(t *testing.T) {
	t.Parallel()
	resp := httpGetResp(t, baseURL+"/shards/")
	if resp.StatusCode == 404 {
		t.Skip("shards section does not exist")
	}
	require.Equal(t, 200, resp.StatusCode)
	resp.Body.Close()

	page := newPage(t)
	goto_(t, page, "/shards/")

	t.Run("has title", func(t *testing.T) {
		visible, err := page.Locator("h1").IsVisible()
		require.NoError(t, err)
		assert.True(t, visible)
	})

	t.Run("has post list", func(t *testing.T) {
		count, err := page.Locator(".post-list .post").Count()
		require.NoError(t, err)
		assert.Greater(t, count, 0, "shards section should have posts")
	})
}

// TestPaginationStructure verifies pagination shows prev/next links with
// correct format and the separator pipe between them.
func TestPaginationStructure(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/page/2/")

	pag := page.Locator("nav.pagination")
	count, err := pag.Count()
	require.NoError(t, err)
	require.Greater(t, count, 0, "page 2 should have pagination")

	t.Run("has prev link", func(t *testing.T) {
		links := pag.Locator("a")
		linkCount, err := links.Count()
		require.NoError(t, err)
		assert.GreaterOrEqual(t, linkCount, 1)

		text, err := pag.TextContent()
		require.NoError(t, err)
		assert.Contains(t, strings.ToLower(text), "prev", "pagination should have prev link")
	})

	t.Run("has next link", func(t *testing.T) {
		text, err := pag.TextContent()
		require.NoError(t, err)
		assert.Contains(t, strings.ToLower(text), "next", "pagination on page 2 should have next link")
	})
}

type navItem struct {
	url, label string
	primary    bool
}

// navigationItems parses layouts/partials/navigation-data.html, the single
// source the header, menu, and footer render from, in "items" order.
func navigationItems(t *testing.T) []navItem {
	t.Helper()
	raw, err := os.ReadFile(
		filepath.Join("..", "layouts", "partials", "navigation-data.html"))
	require.NoError(t, err)
	src := string(raw)

	byVar := map[string]navItem{}
	def := regexp.MustCompile(
		`\$(\w+) := dict "url" "([^"]+)" "label" "([^"]+)"( "primary" true)?`)
	for _, m := range def.FindAllStringSubmatch(src, -1) {
		byVar[m[1]] = navItem{url: m[2], label: m[3], primary: m[4] != ""}
	}
	order := regexp.MustCompile(`"items" \(slice ([^)]+)\)`).FindStringSubmatch(src)
	require.NotNil(t, order, "navigation-data.html should define items")

	var items []navItem
	for v := range strings.FieldsSeq(order[1]) {
		item, ok := byVar[strings.TrimPrefix(v, "$")]
		require.True(t, ok, "unknown navigation item %s", v)
		items = append(items, item)
	}
	require.NotEmpty(t, items)
	return items
}

func navURLs(items []navItem, primaryOnly bool) []string {
	var urls []string
	for _, item := range items {
		if !primaryOnly || item.primary {
			urls = append(urls, item.url)
		}
	}
	return urls
}

func hrefsOf(t *testing.T, locator playwright.Locator) []string {
	t.Helper()
	hrefs, err := locator.EvaluateAll(`els => els.map(e => e.getAttribute("href"))`)
	require.NoError(t, err)
	return toStringSlice(hrefs)
}

// TestSiteNavigation pins the header, menu, and footer to navigation-data.html:
// desktop shows primary links, a "More" popover with the rest, and borderless
// search and theme-flip icons; narrower viewports fold everything into the menu,
// and the footer lists every item.
func TestSiteNavigation(t *testing.T) {
	t.Parallel()
	items := navigationItems(t)
	all, primary := navURLs(items, false), navURLs(items, true)
	require.NotEmpty(t, primary, "some navigation items should be primary")
	var secondary []string
	for _, item := range items {
		if !item.primary {
			secondary = append(secondary, item.url)
		}
	}
	require.NotEmpty(t, secondary, "some navigation items should sit under More")
	toggleNamed := func(t *testing.T, page playwright.Page, name string) int {
		t.Helper()
		return locatorCount(t, page.GetByRole("button", playwright.PageGetByRoleOptions{
			Name: name, Exact: new(true)}))
	}

	visible := func(t *testing.T, locator playwright.Locator) bool {
		t.Helper()
		v, err := locator.IsVisible()
		require.NoError(t, err)
		return v
	}

	for _, width := range []int{1024, 1440} {
		t.Run(fmt.Sprintf("desktop %d", width), func(t *testing.T) {
			page := newSizedPage(t, width, 900)
			goto_(t, page, "/")
			assert.Equal(t, primary, hrefsOf(t, page.Locator(".site-nav a:visible")))
			assert.True(t, visible(t, page.Locator("[data-theme-flip]")))
			assert.Zero(t, locatorCount(t, page.Locator(".site-header [role=radiogroup]:visible")),
				"desktop flips the theme with one button; System lives in the menu")
			assert.True(t, visible(t, page.Locator("[data-nav-toggle]")), "desktop shows More")
			assert.Equal(t, 1, toggleNamed(t, page, "More"), "the toggle is named by its visible text")
			fits, err := page.Evaluate(`() => document.documentElement.scrollWidth <= innerWidth`)
			require.NoError(t, err)
			assert.Equal(t, true, fits)

			icons, err := page.Locator(".site-header").Evaluate(`header => {
				const sides = ["Top", "Right", "Bottom", "Left"];
				const bordered = [...header.querySelectorAll("*")].filter(el => {
					if (!el.checkVisibility()) return false;
					const s = getComputedStyle(el);
					return sides.some(side => parseFloat(s["border" + side + "Width"]) > 0 &&
						s["border" + side + "Style"] !== "none");
				}).map(el => el.className.baseVal ?? el.className);
				const box = sel => header.querySelector(sel).getBoundingClientRect();
				const icon = sel => [...header.querySelectorAll(sel + " svg")]
					.find(svg => svg.checkVisibility()).getBoundingClientRect();
				const search = box(".command-trigger--desktop"), flip = box(".theme-flip");
				const row = box(".site-title");
				return {
					bordered,
					text: header.querySelector(".command-trigger--desktop").textContent.trim(),
					sizes: [search.width, search.height, flip.width, flip.height,
						icon(".command-trigger--desktop").width, icon(".theme-flip").width],
					centred: [search, flip].every(r =>
						Math.abs(r.top + r.height / 2 - (row.top + row.height / 2)) < 0.5),
				};
			}`, nil)
			require.NoError(t, err)
			got := icons.(map[string]any)
			assert.Empty(t, got["bordered"], "the desktop header has no bordered elements")
			assert.Empty(t, got["text"], "search is icon-only")
			sizes := toFloat64Slice(got["sizes"])
			assert.Equal(t, []float64{32, 32, 32, 32, 16, 16}, sizes, "32px boxes around 16px icons")
			assert.Equal(t, true, got["centred"], "icons share the title row's centre line")

			more, err := page.Locator(".site-header").Evaluate(`header => {
				const props = ["fontFamily", "fontSize", "fontWeight", "letterSpacing",
					"lineHeight", "color", "height"];
				const type = el => props.map(p => getComputedStyle(el)[p]);
				const links = [...header.querySelectorAll(".site-nav a")];
				const toggle = header.querySelector(".nav-toggle");
				const box = el => el.getBoundingClientRect();
				const shown = sel => [...toggle.querySelectorAll(sel)].map(el => el.checkVisibility());
				const chevron = box(toggle.querySelector(".nav-toggle__chevron"));
				return {
					link: type(links.find(a => !a.hasAttribute("aria-current"))),
					more: type(toggle),
					text: toggle.querySelector(".nav-toggle__more").textContent,
					shown: [...shown(".nav-toggle__more, .nav-toggle__chevron"),
						...shown(".nav-toggle__menu, .nav-toggle__icon")],
					chevron: [chevron.width, chevron.height,
						toggle.querySelector(".nav-toggle__chevron").getAttribute("stroke-width")],
					gaps: [box(links[1]).left - box(links[0]).right,
						box(toggle).left - box(links.at(-1)).right],
					beforeSearch: box(toggle).right <=
						box(header.querySelector(".command-trigger--desktop")).left,
				};
			}`, nil)
			require.NoError(t, err)
			m := more.(map[string]any)
			assert.Equal(t, m["link"], m["more"], "More is typed and coloured like .site-nav a")
			assert.Equal(t, "More", m["text"])
			assert.Equal(t, []any{true, true, false, false}, m["shown"],
				"desktop shows More and the chevron, not the hamburger")
			assert.Equal(t, []any{16, 16, "1.5"}, m["chevron"])
			gaps := toFloat64Slice(m["gaps"])
			assert.InDelta(t, gaps[0], gaps[1], 0.5, "More follows About with the link gap")
			assert.Equal(t, true, m["beforeSearch"], "More sits before the search icon")

			toggle := page.Locator("[data-nav-toggle]")
			require.NoError(t, toggle.Click())
			menu := page.Locator("[data-nav-menu]")
			assert.Equal(t, secondary, hrefsOf(t, menu.Locator("nav a:visible")),
				"the popover lists exactly the non-primary items")
			assert.Equal(t, primary, hrefsOf(t, menu.Locator("[data-primary] a")),
				"primary items are marked so desktop can hide them")
			assert.Equal(t, 3, locatorCount(t, menu.Locator("[role=radiogroup]:visible [role=radio]")),
				"the popover carries the three-state theme radiogroup")
			assert.Equal(t, "Theme", locatorText(t, menu.Locator(".site-menu__theme .site-menu__label")))
			assert.Eventually(t, func() bool {
				v, err := toggle.Evaluate(
					`el => getComputedStyle(el.querySelector(".nav-toggle__chevron")).rotate`, nil)
				return err == nil && v == "180deg"
			}, time.Second, 20*time.Millisecond, "the chevron flips while open")
			placed, err := page.Evaluate(`() => {
				const box = sel => document.querySelector(sel).getBoundingClientRect();
				const menu = box("[data-nav-menu]"), toggle = box("[data-nav-toggle]");
				const frame = box(".site-header");
				return [menu.left >= frame.left && menu.right <= frame.right &&
					menu.bottom <= innerHeight && menu.top >= toggle.bottom,
					Math.abs(menu.right - toggle.right) < 0.5, menu.width];
			}`)
			require.NoError(t, err)
			p := placed.([]any)
			assert.Equal(t, true, p[0], "the popover stays inside the frame, under More")
			assert.Equal(t, true, p[1], "the popover is right-aligned with More")
			assert.GreaterOrEqual(t, toFloat(p[2]), 200.0)
			assert.Less(t, toFloat(p[2]), 300.0, "the popover fits its content, not the mobile sheet")

			require.NoError(t, page.Keyboard().Press("Escape"))
			assert.Equal(t, "false", locatorAttr(t, toggle, "aria-expanded"))
			focused, err := toggle.Evaluate(`el => el === document.activeElement`, nil)
			require.NoError(t, err)
			assert.Equal(t, true, focused, "Escape returns focus to More")
			assert.Eventually(t, func() bool { return !visible(t, menu) },
				time.Second, 20*time.Millisecond, "Escape hides the popover")
		})
	}

	t.Run("desktop flip toggles and persists the theme", func(t *testing.T) {
		page := newSizedPage(t, 1440, 900)
		goto_(t, page, "/")
		flip := page.Locator("[data-theme-flip]")
		state := func() []string {
			t.Helper()
			v, err := page.Evaluate(`() => [
				document.documentElement.dataset.theme,
				String(localStorage.getItem("theme")),
				document.querySelector("[data-theme-flip]").getAttribute("aria-pressed"),
				[...document.querySelectorAll("[data-theme-flip] svg")]
					.filter(svg => svg.checkVisibility()).map(svg => svg.getAttribute("class")).join(),
			]`)
			require.NoError(t, err)
			return toStringSlice(v)
		}
		assert.Equal(t, []string{"light", "null", "false", "theme-flip__moon"}, state())
		require.NoError(t, flip.Click())
		assert.Equal(t, []string{"dark", "dark", "true", "theme-flip__sun"}, state())
		require.NoError(t, flip.Click())
		assert.Equal(t, []string{"light", "light", "false", "theme-flip__moon"}, state())
		require.NoError(t, flip.Click())
		goto_(t, page, "/archive/")
		assert.Equal(t, []string{"dark", "dark", "true", "theme-flip__sun"}, state(),
			"the choice survives navigation")
	})

	t.Run("desktop search icon and / open the palette", func(t *testing.T) {
		page := newSizedPage(t, 1440, 900)
		goto_(t, page, "/")
		dialog := page.Locator("[data-command-palette]")
		isOpen := func() bool {
			t.Helper()
			v, err := dialog.Evaluate(`el => el.open`, nil)
			require.NoError(t, err)
			return v == true
		}
		require.NoError(t, page.Locator(".command-trigger:visible").Click())
		assert.True(t, isOpen(), "clicking the search icon opens the palette")
		require.NoError(t, page.Keyboard().Press("Escape"))
		assert.Eventually(t, func() bool { return !isOpen() }, time.Second, 20*time.Millisecond)
		// The close event hands focus back to the trigger a tick later; blur only after that,
		// or the refocus lands after the blur and / is typed into a button.
		assert.Eventually(t, func() bool {
			v, err := page.Evaluate(`() => document.activeElement.matches(".command-trigger")`)
			return err == nil && v == true
		}, time.Second, 20*time.Millisecond)
		require.NoError(t, page.Locator(".command-trigger:visible").Blur())
		require.NoError(t, page.Keyboard().Press("/"))
		assert.True(t, isOpen(), "/ opens the palette")
	})

	for _, width := range []int{320, 390, 834, 1023} {
		t.Run(fmt.Sprintf("menu %d", width), func(t *testing.T) {
			page := newSizedPage(t, width, 900)
			goto_(t, page, "/")
			inline := page.Locator(".site-nav a:visible, [data-theme-flip]:visible")
			assert.Zero(t, locatorCount(t, inline), "inline links and theme flip sit in the menu")
			assert.Equal(t, 1, toggleNamed(t, page, "Menu"), "the hamburger is named Menu")
			assert.Zero(t, locatorCount(t, page.Locator(
				".nav-toggle :is(.nav-toggle__more, .nav-toggle__chevron):visible")),
				"More and the chevron are desktop-only")
			header, err := page.Locator(".site-header").Evaluate(`el => [
				el.scrollWidth <= el.clientWidth &&
					document.documentElement.scrollWidth <= innerWidth,
				el.querySelector(".command-trigger--touch").getBoundingClientRect().width,
			]`, nil)
			require.NoError(t, err)
			got := header.([]any)
			assert.Equal(t, true, got[0], "header must not overflow")
			assert.InDelta(t, 44, toFloat(got[1]), 0.5, "search is an icon-only button")
			ink, err := page.Evaluate(`() => [
				".command-trigger--touch", ".nav-toggle"].map(sel => {
				const el = document.querySelector(sel);
				const svg = [...el.querySelectorAll("svg")].find(s => s.checkVisibility());
				return [getComputedStyle(el).color, svg.getBoundingClientRect().width];
			})`)
			require.NoError(t, err)
			pair := ink.([]any)
			assert.Equal(t, pair[1], pair[0], "search and menu icons share colour and size")

			require.NoError(t, page.Locator("[data-nav-toggle]").Click())
			menu := page.Locator("[data-nav-menu]")
			assert.Equal(t, all, hrefsOf(t, menu.Locator("nav a:visible")))
			// The old numbers and arrows were ::before/::after content, which TextContent skips.
			pseudo, err := menu.Locator("nav").Evaluate(`nav => [...nav.querySelectorAll("a")]
				.flatMap(a => ["::before", "::after"].map(p => getComputedStyle(a, p).content))
				.filter(c => c !== "none" && c !== "normal")`, nil)
			require.NoError(t, err)
			assert.Empty(t, pseudo, "menu links carry no numbers or arrows")
		})
	}

	t.Run("footer lists every item and RSS", func(t *testing.T) {
		page := newMobilePage(t)
		goto_(t, page, "/maxims/")
		footer := page.Locator(".site-footer nav a")
		assert.Equal(t, append(append([]string{}, all...), "/index.xml"), hrefsOf(t, footer))
		for i, item := range items {
			assert.Equal(t, item.label, locatorText(t, footer.Nth(i)))
		}
		sep := func(p playwright.Page) string {
			v, err := p.Locator(".site-footer li + li").First().Evaluate(
				`el => getComputedStyle(el, "::before").content`, nil)
			require.NoError(t, err)
			return v.(string)
		}
		// a wrapped phone row would start with a stray dot, so phones use gap only
		assert.Equal(t, "none", sep(page), "phones drop the · separator")
		wide := newSizedPage(t, 1440, 900)
		goto_(t, wide, "/maxims/")
		assert.Contains(t, sep(wide), "·", "wider screens keep the · separator")
	})

	t.Run("aria-current marks the page and primary ancestors", func(t *testing.T) {
		page := newSizedPage(t, 1440, 900)
		current := func(path string) map[string]string {
			goto_(t, page, path)
			raw, err := page.Locator(".site-nav a").EvaluateAll(`els => Object.fromEntries(
				els.map(e => [e.getAttribute("href"), e.getAttribute("aria-current") || ""]))`)
			require.NoError(t, err)
			out := map[string]string{}
			for k, v := range raw.(map[string]any) {
				out[k] = v.(string)
			}
			return out
		}
		tags := func(state string) map[string]string {
			return map[string]string{"/archive/": "", "/tags/": state, "/about/": ""}
		}
		assert.Equal(t, tags("page"), current("/tags/"))
		assert.Equal(t, tags("true"), current("/tags/go/"))
		assert.Equal(t, tags(""), current("/go/"))

		goto_(t, page, "/blogroll/")
		assert.Equal(t, []string{"/blogroll/"},
			hrefsOf(t, page.Locator(`.site-footer [aria-current="page"]`)))
	})

	t.Run("menu theme radios rove focus and sync the flip", func(t *testing.T) {
		page := newSizedPage(t, 834, 900)
		goto_(t, page, "/")
		require.NoError(t, themeButton(t, page, "system").Focus())
		require.NoError(t, page.Keyboard().Press("ArrowRight"))

		focused, err := page.Evaluate(`() => document.activeElement.dataset.themeSet`)
		require.NoError(t, err)
		assert.Equal(t, "dark", focused, "arrow keys move to the next radio")

		checked, err := page.Locator(`[data-theme-set]`).EvaluateAll(
			`els => els.map(e => e.getAttribute("aria-checked") + ":" + e.tabIndex)`)
		require.NoError(t, err)
		assert.Equal(t, []string{"false:-1", "false:-1", "true:0"}, toStringSlice(checked),
			"one radiogroup with roving tabindex")
		assert.Equal(t, "true", locatorAttr(t, page.Locator("[data-theme-flip]"), "aria-pressed"),
			"the hidden desktop flip tracks the menu's choice")
	})

	// WCAG 2.4.3: Tab walks the header controls in the order they are drawn.
	for _, width := range []int{390, 834, 1440} {
		t.Run(fmt.Sprintf("focus order %d", width), func(t *testing.T) {
			page := newSizedPage(t, width, 900)
			goto_(t, page, "/")
			name := `el => el.getAttribute("aria-label") || el.innerText.trim()`
			visual, err := page.Locator(".site-header :is(a, button)").EvaluateAll(`els => els
				.filter(el => el.checkVisibility())
				.sort((a, b) => a.getBoundingClientRect().x - b.getBoundingClientRect().x)
				.map(` + name + `)`)
			require.NoError(t, err)
			visualNames := toStringSlice(visual)
			require.GreaterOrEqual(t, len(visualNames), 3, "title, menu and search at least")

			require.NoError(t, page.Locator(".site-title").Focus())
			var tabbed []string
			for range visualNames {
				v, err := page.Evaluate(`() => (` + name + `)(document.activeElement)`)
				require.NoError(t, err)
				tabbed = append(tabbed, v.(string))
				require.NoError(t, page.Keyboard().Press("Tab"))
			}
			assert.Equal(t, visualNames, tabbed, "Tab order must match left-to-right order")
		})
	}
}
