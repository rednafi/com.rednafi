package site_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPostChronologicalOrder verifies the homepage lists posts in reverse
// chronological order. If the sort order breaks, the newest content gets
// buried and users see stale posts first.
func TestPostChronologicalOrder(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	dates, err := page.Locator(".post-list .post time").EvaluateAll(
		`els => els.map(e => e.getAttribute("datetime"))`,
	)
	require.NoError(t, err)
	dateList := toStringSlice(dates)
	require.Greater(t, len(dateList), 5, "need multiple posts to verify order")

	// Dates should be in descending order (newest first)
	for i := 1; i < len(dateList); i++ {
		assert.GreaterOrEqual(t, dateList[i-1], dateList[i],
			"posts should be in reverse chronological order: %s should come after %s",
			dateList[i-1], dateList[i])
	}
}

// TestArchiveChronologicalOrder verifies the archive page groups years
// in descending order (newest year first).
func TestArchiveChronologicalOrder(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/archive/")

	years, err := page.Locator(".archive-year h2 a").EvaluateAll(
		`els => els.map(e => e.textContent.trim())`,
	)
	require.NoError(t, err)
	yearList := toStringSlice(years)
	require.Greater(t, len(yearList), 2, "need multiple years")

	for i := 1; i < len(yearList); i++ {
		assert.Greater(t, yearList[i-1], yearList[i],
			"archive years should descend: %s before %s", yearList[i-1], yearList[i])
	}
}

// TestFontDisplaySwap verifies all @font-face declarations use font-display: swap,
// preventing FOIT (flash of invisible text). Without swap, text is invisible
// until the custom font loads — a major UX regression on slow connections.
func TestFontDisplaySwap(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	// Check all @font-face rules have font-display: swap
	result, err := page.Evaluate(`() => {
		const issues = [];
		for (const sheet of document.styleSheets) {
			try {
				for (const rule of sheet.cssRules) {
					if (rule instanceof CSSFontFaceRule) {
						const display = rule.style.fontDisplay;
						if (display !== "swap") {
							issues.push(rule.style.fontFamily + ": " + display);
						}
					}
				}
			} catch(e) {}
		}
		return issues;
	}`)
	require.NoError(t, err)
	issues := toStringSlice(result)
	assert.Empty(t, issues,
		"all @font-face rules should use font-display: swap, but found: %v", issues)
}

// TestSectionRSSFeedTitles verifies section-specific RSS feeds use the
// "Section on Site Title" format, distinguishing them from the main feed.
func TestSectionRSSFeedTitles(t *testing.T) {
	t.Parallel()
	sections := map[string]string{
		"go":     "Go on",
		"python": "Python on",
	}

	for section, expectedPrefix := range sections {
		t.Run(section, func(t *testing.T) {
			body := httpGet(t, baseURL+"/"+section+"/index.xml")
			_, after, found := strings.Cut(body, "<title>")
			require.True(t, found, "section RSS should have title")
			title, _, _ := strings.Cut(after, "</title>")
			assert.Contains(t, title, expectedPrefix,
				"section RSS title should start with %q", expectedPrefix)
			assert.Contains(t, title, "Reflections",
				"section RSS title should include site name")
		})
	}
}

// TestExternalLinksAcrossPages verifies the render-link.html hook correctly
// adds rel="noopener noreferrer" and target="_blank" to external links
// on multiple page types, not just articles.
func TestExternalLinksAcrossPages(t *testing.T) {
	t.Parallel()
	pages := []string{
		"/blogroll/",
		"/maxims/",
	}

	for _, url := range pages {
		t.Run(url, func(t *testing.T) {
			page := newPage(t)
			goto_(t, page, url)

			extLinks := page.Locator(`article a[href^="http"]:not([href*="rednafi.com"])`)
			count, err := extLinks.Count()
			require.NoError(t, err)
			if count == 0 {
				t.Skipf("no external links on %s", url)
			}

			// Check first 5 external links
			for i := range min(count, 5) {
				link := extLinks.Nth(i)
				href, _ := link.GetAttribute("href")
				if strings.HasPrefix(href, "mailto:") {
					continue
				}

				rel, err := link.GetAttribute("rel")
				require.NoError(t, err, "link to %s missing rel on %s", href, url)
				assert.Contains(t, rel, "noopener",
					"%s: link to %s missing noopener", url, href)

				target, err := link.GetAttribute("target")
				require.NoError(t, err)
				assert.Equal(t, "_blank", target,
					"%s: link to %s missing target=_blank", url, href)
			}
		})
	}
}

// TestCSSVariableConsistencyAcrossPages verifies core CSS variables resolve
// to the same values on different page types (homepage, article, archive).
// A mismatch means a template is overriding or missing the root stylesheet.
func TestCSSVariableConsistencyAcrossPages(t *testing.T) {
	t.Parallel()
	pages := []string{"/", "/go/anemic-stack-traces/", "/archive/"}
	var firstBg string

	for _, url := range pages {
		t.Run(url, func(t *testing.T) {
			page := newPage(t)
			goto_(t, page, url)

			bg, err := page.Evaluate(
				`() => getComputedStyle(document.documentElement).getPropertyValue("--bg").trim()`,
			)
			require.NoError(t, err)
			bgStr, _ := bg.(string)
			assert.NotEmpty(t, bgStr, "CSS variable --bg should be defined on %s", url)

			if firstBg == "" {
				firstBg = bgStr
			} else {
				assert.Equal(t, firstBg, bgStr,
					"--bg should be consistent across pages (got %s on %s, expected %s)",
					bgStr, url, firstBg)
			}
		})
	}
}

func TestQuietMetadataTypographyRoles(t *testing.T) {
	t.Parallel()

	style := func(t *testing.T, pageURL, selector string) []string {
		t.Helper()
		page := newPage(t)
		goto_(t, page, pageURL)
		value, err := page.Locator(selector).Evaluate(`el => {
			const style = getComputedStyle(el);
			return [
				style.fontFamily,
				style.fontSize,
				style.lineHeight,
				style.letterSpacing,
				style.textTransform
			];
		}`, nil)
		require.NoError(t, err)
		return toStringSlice(value)
	}

	footer := style(t, "/", ".site-footer")
	assert.Contains(t, strings.ToLower(footer[0]), "geist mono")
	assert.Equal(t, "12px", footer[1])
	assert.Equal(t, "none", footer[4], "footer labels are sentence case")

	breadcrumbs := style(t, "/shards/2026/04/dynamo/", ".breadcrumbs")
	metadata := style(t, "/go/rate-limiting-via-nginx/", ".post-meta")
	assert.Equal(t, breadcrumbs, metadata)
	assert.Contains(t, strings.ToLower(metadata[0]), "geist")
	assert.NotContains(t, strings.ToLower(metadata[0]), "mono")
	assert.Equal(t, []string{"14px", "20px", "normal", "none"}, metadata[1:])
}

// TestUILabelsShareOneVoice keeps chrome labels in their 12px mono voice but
// sentence case, list categories in sans, and pins one "·" separator across
// list and article meta lines.
func TestUILabelsShareOneVoice(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		path, selector string
		mono           bool
		size           string
	}{
		{"/archive/", ".archive-cat", true, "12px"},
		{"/tags/", ".tag-index a", true, "12px"},
		{"/go/anemic-stack-traces/", ".post-tags a", true, "12px"},
		{"/", ".site-footer", true, "12px"},
		{"/", ".site-menu__label", true, "12px"},
		{"/404.html", ".home-section-title", false, "12px"},
		{"/go/gofix/", ".related-posts h2", false, "12px"},
		{"/", ".post-cat", false, "14px"},
	} {
		t.Run(tc.path+" "+tc.selector, func(t *testing.T) {
			page := newPage(t)
			goto_(t, page, tc.path)
			style, err := page.Locator(tc.selector).First().Evaluate(`el => {
				const s = getComputedStyle(el);
				return [s.textTransform, s.fontFamily, s.fontSize];
			}`, nil)
			require.NoError(t, err)
			got := toStringSlice(style)
			assert.Equal(t, "none", got[0], "labels are sentence case")
			assert.Equal(t, tc.mono, strings.Contains(strings.ToLower(got[1]), "mono"), "font family %q", got[1])
			assert.Equal(t, tc.size, got[2])
		})
	}

	t.Run("one separator glyph", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		listSep, err := page.Locator(".post-cat").First().Evaluate(
			`el => getComputedStyle(el, "::before").content`, nil)
		require.NoError(t, err)
		assert.Contains(t, listSep, "·")

		goto_(t, page, "/go/anemic-stack-traces/")
		metaSep, err := page.Locator(".post-meta time").Evaluate(
			`el => getComputedStyle(el, "::before").content`, nil)
		require.NoError(t, err)
		assert.Contains(t, metaSep, "·")

		goto_(t, page, "/tags/")
		countSep, err := page.Locator(".tag-index .tag-count").First().Evaluate(
			`el => getComputedStyle(el, "::before").content`, nil)
		require.NoError(t, err)
		assert.Equal(t, "none", countSep, "tag counts sit beside the label without a separator")
	})

	t.Run("sentence case copy and section labels", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/404.html")
		assert.Equal(t, "Page not found", locatorText(t, page.Locator("main h1")))

		goto_(t, page, "/ai/agent-reconciliation-loop/")
		assert.Equal(t, "AI", locatorText(t, page.Locator(".breadcrumbs a").Last()),
			"visible breadcrumb matches the BreadcrumbList label")

		goto_(t, page, "/go/")
		fontStyle, err := page.Locator(".section-desc").Evaluate(
			`el => getComputedStyle(el).fontStyle`, nil)
		require.NoError(t, err)
		assert.Equal(t, "normal", fontStyle)
	})
}

// TestArchiveRowsAlignWithColumn keeps row dividers flush with the reading
// column instead of bleeding past it.
func TestArchiveRowsAlignWithColumn(t *testing.T) {
	t.Parallel()
	for _, width := range []int{390, 834, 1440} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			page := newSizedPage(t, width, 900)
			goto_(t, page, "/archive/")
			offsets, err := page.Evaluate(`() => {
				const col = document.querySelector(".content-column").getBoundingClientRect();
				const row = document.querySelector(".archive-row").getBoundingClientRect();
				return [row.left - col.left, col.right - row.right];
			}`)
			require.NoError(t, err)
			for _, offset := range toFloat64Slice(offsets) {
				assert.InDelta(t, 0, offset, 0.5)
			}
		})
	}
}
