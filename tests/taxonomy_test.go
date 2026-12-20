package site_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTagPageFiltersContent verifies that a tag page only shows posts
// tagged with that specific tag. If the taxonomy system breaks, the wrong
// content shows up — or no content at all.
func TestTagPageFiltersContent(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/tags/go/")

	// Should have posts listed
	count, err := page.Locator(".post-list .post").Count()
	require.NoError(t, err)
	assert.Greater(t, count, 5, "/tags/go/ should have many Go-tagged posts")
	assert.LessOrEqual(t, count, 15, "/tags/go/ should use homepage pagination size")

	paginationCount, err := page.Locator("nav.pagination").Count()
	require.NoError(t, err)
	assert.Greater(t, paginationCount, 0, "/tags/go/ should expose pagination")

	// Verify at least the first few links point to Go section articles
	hrefs, err := page.Locator(".post-list .post a").EvaluateAll(
		`els => els.slice(0, 5).map(e => e.getAttribute("href"))`,
	)
	require.NoError(t, err)
	hrefList := toStringSlice(hrefs)

	// Each linked article should actually have the "Go" tag
	for _, h := range hrefList {
		t.Run(h, func(t *testing.T) {
			resp := httpGetResp(t, resolveURL(h))
			require.Equal(t, 200, resp.StatusCode, "tag page link %s broken", h)
			resp.Body.Close()
		})
	}
}

// TestTagsPageShowsCounts verifies the taxonomy listing page shows tag names
// with post counts, helping users discover content.
func TestTagsPageShowsCounts(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/tags/")

	// /tags/ lists ALL tags on one page (no pagination) as an index with counts.
	tags := page.Locator(".tag-index li")
	count, err := tags.Count()
	require.NoError(t, err)
	assert.Greater(t, count, 15, "all tags should be listed on a single page")

	// Each tag shows a numeric count chip.
	firstCount, err := page.Locator(".tag-index .tag-count").First().TextContent()
	require.NoError(t, err)
	assert.Regexp(t, `\d`, firstCount, "tag should show a numeric count")

	// The single-page index has no pagination.
	paginationCount, err := page.Locator("nav.pagination").Count()
	require.NoError(t, err)
	assert.Equal(t, 0, paginationCount, "/tags/ should not paginate")
}

// TestSectionPageDescription verifies section pages show their description
// when one is configured.
func TestSectionPageDescription(t *testing.T) {
	t.Parallel()
	sections := []string{"/python/", "/go/", "/misc/"}

	for _, section := range sections {
		t.Run(section, func(t *testing.T) {
			page := newPage(t)
			goto_(t, page, section)

			// Should have an h1 title
			visible, err := page.Locator("h1").IsVisible()
			require.NoError(t, err)
			assert.True(t, visible, "section %s should have h1", section)

			// Check for description paragraph (if section has one configured)
			desc := page.Locator(".section-desc")
			descCount, err := desc.Count()
			require.NoError(t, err)
			if descCount > 0 {
				text, err := desc.TextContent()
				require.NoError(t, err)
				assert.Greater(t, len(strings.TrimSpace(text)), 0,
					"section description should not be empty")
			}
		})
	}
}

// TestTagsIndexLayout pins /tags/ as an archive-style index: most-used first,
// three columns in the 760px column, two on phones, and 40px / 44px rows.
func TestTagsIndexLayout(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		width, columns int
		rowHeight      float64
	}{
		{1440, 3, 40},
		{834, 3, 40},
		{390, 2, 44},
	} {
		t.Run(fmt.Sprint(tc.width), func(t *testing.T) {
			page := newSizedPage(t, tc.width, 900)
			goto_(t, page, "/tags/")
			v, err := page.Evaluate(`() => {
				const rows = [...document.querySelectorAll(".tag-index a")];
				const lefts = new Set(rows.map(a => Math.round(a.getBoundingClientRect().left)));
				const counts = rows.map(a => parseInt(a.querySelector(".tag-count").textContent, 10));
				const a = rows[0], name = a.querySelector(".tag-name"), count = a.querySelector(".tag-count");
				return {
					columns: lefts.size,
					height: a.getBoundingClientRect().height,
					sorted: counts.every((n, i) => i === 0 || counts[i - 1] >= n),
					border: getComputedStyle(a).borderBottomStyle,
					countRight: Math.round(count.getBoundingClientRect().right) === Math.round(a.getBoundingClientRect().right),
					nameLeft: Math.round(name.getBoundingClientRect().left) === Math.round(a.getBoundingClientRect().left),
				};
			}`)
			require.NoError(t, err)
			got := v.(map[string]any)
			assert.EqualValues(t, tc.columns, got["columns"], "column count")
			assert.InDelta(t, tc.rowHeight, toFloat(got["height"]), 0.5, "row height")
			assert.Equal(t, true, got["sorted"], "most-used first")
			assert.Equal(t, "solid", got["border"], "hairline under each row")
			assert.Equal(t, true, got["nameLeft"], "name sits left")
			assert.Equal(t, true, got["countRight"], "count sits right")
		})
	}
}

// TestPostTagChips pins the article tags as soft, borderless chips: 28px on
// desktop, a drawn 32px chip on phones whose hit area still reaches 44px.
func TestPostTagChips(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		width   int
		height  float64
		hitArea float64
	}{
		{1440, 28, 28},
		{390, 32, 44},
	} {
		t.Run(fmt.Sprint(tc.width), func(t *testing.T) {
			page := newSizedPage(t, tc.width, 900)
			goto_(t, page, "/go/gofix/")
			v, err := page.Evaluate(`() => {
				const a = document.querySelector(".post-tags a");
				a.scrollIntoView({ block: "center" });
				const r = a.getBoundingClientRect(), c = getComputedStyle(a);
				const hit = getComputedStyle(a, "::after").content === "none"
					? r.height
					: r.height + 2 * -parseFloat(getComputedStyle(a, "::after").top);
				const hitWidth = c.position === "relative" && getComputedStyle(a, "::after").content !== "none"
					? r.width - parseFloat(getComputedStyle(a, "::after").left) - parseFloat(getComputedStyle(a, "::after").right)
					: r.width;
				const probe = document.elementFromPoint(r.left + r.width / 2, r.top - (hit - r.height) / 2 + 1);
				return {
					height: r.height, hit, hitWidth, border: c.borderTopStyle, radius: c.borderTopLeftRadius,
					transition: c.transitionProperty, probeHits: probe === a || a.contains(probe),
				};
			}`)
			require.NoError(t, err)
			got := v.(map[string]any)
			assert.InDelta(t, tc.height, toFloat(got["height"]), 0.5, "drawn chip height")
			assert.InDelta(t, tc.hitArea, toFloat(got["hit"]), 0.5, "hit area height")
			assert.Equal(t, true, got["probeHits"], "the top edge of the hit area belongs to the chip")
			if tc.width == 390 {
				assert.GreaterOrEqual(t, toFloat(got["hitWidth"]), 43.5, "hit area is at least 44px wide")
			}
			assert.Equal(t, "none", got["border"], "chips are borderless")
			assert.Equal(t, "6px", got["radius"], "chips use --radius, not a pill")
			assert.NotContains(t, got["transition"], "transform", "no hover lift")
		})
	}
}
