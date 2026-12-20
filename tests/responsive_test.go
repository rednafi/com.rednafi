package site_test

import (
	"testing"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTabletLayout verifies the intermediate breakpoint (768px) keeps the home
// as a single centered feed column (the bio lives on /about, no home sidebar).
func TestTabletLayout(t *testing.T) {
	t.Parallel()
	ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{
		Viewport: &playwright.Size{Width: 768, Height: 1024},
	})
	require.NoError(t, err)
	defer ctx.Close()
	page, err := ctx.NewPage()
	require.NoError(t, err)
	_, err = page.Goto(baseURL + "/")
	require.NoError(t, err)

	t.Run("home has no sidebar at 768px", func(t *testing.T) {
		count, err := page.Locator("main aside").Count()
		require.NoError(t, err)
		assert.Equal(t, 0, count, "home is single-column at tablet width")
	})

	t.Run("feed column is centered within the reading width", func(t *testing.T) {
		mw, err := page.Locator(".content-column.home").Evaluate(
			`el => getComputedStyle(el).maxWidth`, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, "760px", mw, "home shares the 760px reading column")
	})
}

// TestMobileCodeBlockOverflow verifies code blocks are scrollable (not
// overflowing the viewport) on mobile devices.
func TestMobileCodeBlockOverflow(t *testing.T) {
	t.Parallel()
	page := newMobilePage(t)
	goto_(t, page, "/go/anemic-stack-traces/")

	pre := page.Locator("article pre").First()
	count, err := pre.Count()
	require.NoError(t, err)
	if count == 0 {
		t.Skip("no code blocks on this page")
	}

	t.Run("pre has overflow-x auto", func(t *testing.T) {
		overflow, err := pre.Evaluate(
			`el => getComputedStyle(el).overflowX`, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, "auto", overflow)
	})

	t.Run("pre visible box does not exceed viewport width", func(t *testing.T) {
		exceeds, err := page.Evaluate(
			`() => {
				const pre = document.querySelector("article pre");
				if (!pre) return false;
				// offsetWidth is the rendered box width (not scrollable content)
				return pre.getBoundingClientRect().width > window.innerWidth;
			}`,
		)
		require.NoError(t, err)
		assert.False(t, exceeds.(bool),
			"code block box should not exceed the mobile viewport")
	})
}

// TestMobileTypographyConsistent verifies the display type scale keeps the same
// hierarchy at desktop and mobile breakpoints.
func TestMobileTypographyConsistent(t *testing.T) {
	t.Parallel()
	desktop := newPage(t)
	goto_(t, desktop, "/go/closure-mutable-refs/")
	mobile := newMobilePage(t)
	goto_(t, mobile, "/go/closure-mutable-refs/")

	fontSize := func(page playwright.Page, sel string) float64 {
		size, err := page.Locator(sel).First().Evaluate(
			`el => parseFloat(getComputedStyle(el).fontSize)`, nil,
		)
		require.NoError(t, err)
		return toFloat(size)
	}

	// Phones (<=640) get the desktop scale shrunk by k = 16.5 / 18.
	const k = 16.5 / 18
	t.Run("h1 matches the vercel scale on desktop and mobile", func(t *testing.T) {
		assert.InDelta(t, 40.0, fontSize(desktop, "h1"), 0.05, "desktop h1 should be 40px")
		assert.InDelta(t, 32.0, fontSize(mobile, "h1"), 0.05, "mobile h1 should be 32px")
	})

	t.Run("article h2 stays larger than h3", func(t *testing.T) {
		desktopH2 := fontSize(desktop, ".article-content h2")
		desktopH3 := fontSize(desktop, ".article-content h3")
		mobileH2 := fontSize(mobile, ".article-content h2")
		mobileH3 := fontSize(mobile, ".article-content h3")

		assert.InDelta(t, 26.0, desktopH2, 0.05, "desktop h2 should be 26px")
		assert.InDelta(t, 21.0, desktopH3, 0.05, "desktop h3 should be 21px")
		assert.Greater(t, desktopH2, desktopH3, "desktop h2 should be larger than h3")

		assert.InDelta(t, 23.0, mobileH2, 0.05, "mobile h2 should be 23px")
		assert.InDelta(t, 19.0, mobileH3, 0.05, "mobile h3 should be 19px")
		assert.Greater(t, mobileH2, mobileH3, "mobile h2 should be larger than h3")
	})

	t.Run("reading body matches the vercel scale", func(t *testing.T) {
		assert.InDelta(t, 17, fontSize(desktop, ".article-content p"), 0.05,
			"desktop article body should be 17px")
		assert.InDelta(t, 16.75, fontSize(mobile, ".article-content p"), 0.05,
			"mobile article body should be 16.75px")
	})

	t.Run("pre scales with the rest of the type", func(t *testing.T) {
		assert.InDelta(t, fontSize(desktop, "pre")*k, fontSize(mobile, "pre"), 0.1,
			"mobile pre should be the desktop pre scaled")
	})

}

// TestPostListTitleTypographyTokens verifies post-list titles use the vercel
// blog list scale: a fixed 24px/32px title at weight 450 on every width.
func TestPostListTitleTypographyTokens(t *testing.T) {
	t.Parallel()
	desktop := newPage(t)
	goto_(t, desktop, "/")
	mobile := newMobilePage(t)
	goto_(t, mobile, "/")

	size := func(page playwright.Page) float64 {
		v, err := page.Locator(".post-list .post > a").First().Evaluate(
			`el => parseFloat(getComputedStyle(el).fontSize)`, nil,
		)
		require.NoError(t, err)
		return toFloat(v)
	}
	weight := func(page playwright.Page) string {
		v, err := page.Locator(".post-list .post > a").First().Evaluate(
			`el => getComputedStyle(el).fontWeight`, nil,
		)
		require.NoError(t, err)
		s, _ := v.(string)
		return s
	}

	assert.InDelta(t, 24.0, size(desktop), 0.5,
		"desktop post-list title should be 24px")
	assert.InDelta(t, 22.0, size(mobile), 0.1,
		"mobile post-list title should be 24px scaled to 22px")
	assert.Equal(t, "450", weight(desktop),
		"vercel list titles are weight-450")
}

// TestStackedHomeFrameNoRail verifies the home frame drops its inner vertical
// rail on small screens.
func TestStackedHomeFrameNoRail(t *testing.T) {
	t.Parallel()
	page := newMobilePage(t)
	goto_(t, page, "/")

	bg, err := page.Locator("main").Evaluate(
		`el => getComputedStyle(el).backgroundImage`, nil,
	)
	require.NoError(t, err)
	assert.NotContains(t, bg.(string), "repeating-linear-gradient",
		"stacked home layout should not draw the inner vertical rail")
}

// TestMobileHighlightedLineFullWidth verifies that highlighted code lines
// extend to the full scrollable content width when a code block overflows
// horizontally on mobile, instead of being clamped to the visible viewport.
func TestMobileHighlightedLineFullWidth(t *testing.T) {
	t.Parallel()
	page := newMobilePage(t)
	goto_(t, page, "/go/closure-mutable-refs/")

	hl := page.Locator(".highlight .line.hl").First()
	require.NoError(t, hl.WaitFor())

	// Sanity-check the test condition: the surrounding <pre> must actually
	// overflow horizontally at this viewport, otherwise the bug isn't being
	// exercised.
	overflows, err := hl.Evaluate(`el => {
		const pre = el.closest("pre");
		return pre.scrollWidth > pre.clientWidth + 1;
	}`, nil)
	require.NoError(t, err)
	require.True(t, overflows.(bool),
		"expected highlighted code block to overflow on mobile")

	// The highlighted line's right edge should reach the <code>'s right edge
	// (i.e. the full content width). Without the fix it stops at the visible
	// viewport edge, well short of the code's bounding box.
	reachesEnd, err := hl.Evaluate(`el => {
		const code = el.closest("pre").querySelector("code");
		const lineRight = el.getBoundingClientRect().right;
		const codeRight = code.getBoundingClientRect().right;
		return lineRight >= codeRight - 1;
	}`, nil)
	require.NoError(t, err)
	assert.True(t, reachesEnd.(bool),
		"highlighted line should extend to the end of the code content")
}

// TestDiffRowsTintFullLine verifies added/removed diff rows tint the whole
// code line, like highlighted lines, rather than only the text run.
func TestDiffRowsTintFullLine(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/go/gofix/")

	diffRows := page.Locator(".highlight .line:has(> .cl > :is(.gd, .gi))")
	rows, err := diffRows.EvaluateAll(`lines => lines.map(line => {
		const code = line.closest("code").getBoundingClientRect();
		const box = line.getBoundingClientRect();
		const bg = getComputedStyle(line).backgroundColor;
		return bg !== "rgba(0, 0, 0, 0)" &&
			box.left <= code.left + 1 && box.right >= code.right - 1;
	})`)
	require.NoError(t, err)
	list, ok := rows.([]any)
	require.True(t, ok)
	require.NotEmpty(t, list, "gofix should render diff rows")
	for i, row := range list {
		assert.Equal(t, true, row, "diff row %d should tint the full line", i)
	}
}

// TestMobileArticleBreadcrumbs verifies breadcrumbs are visible and properly
// sized on mobile viewports.
func TestMobileArticleBreadcrumbs(t *testing.T) {
	t.Parallel()
	page := newMobilePage(t)
	goto_(t, page, "/go/anemic-stack-traces/")

	crumbs := page.Locator("nav.breadcrumbs")
	visible, err := crumbs.IsVisible()
	require.NoError(t, err)
	assert.True(t, visible, "breadcrumbs should be visible on mobile")

	fontSize, err := crumbs.Evaluate(
		`el => parseFloat(getComputedStyle(el).fontSize)`, nil,
	)
	require.NoError(t, err)
	assert.Equal(t, 13.0, toFloat(fontSize),
		"mobile breadcrumbs scale from 14px and stop at the 13px floor")
}

func TestMobileHeroKeepsCompactIntroduction(t *testing.T) {
	t.Parallel()
	page := newMobilePage(t)
	goto_(t, page, "/")

	assert.Equal(t, 0, locatorCount(t, page.Locator(".hero__utility")))
	assert.Equal(t, 0, locatorCount(t, page.Locator(".hero__eyebrow")))
	assert.Equal(t, 0, locatorCount(t, page.Locator(".hero__footer p")))

	weight, err := page.Locator(".site-title").Evaluate(
		`el => getComputedStyle(el).fontWeight`, nil,
	)
	require.NoError(t, err)
	assert.Equal(t, "600", weight, "the wordmark is semibold title case")
}
