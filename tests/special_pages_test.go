package site_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSkipLinkFocusBehavior verifies the skip-to-content link is hidden
// off-screen by default but becomes visible when focused via keyboard.
func TestSkipLinkFocusBehavior(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	skip := page.Locator("a.skip-link")

	t.Run("hidden off-screen by default", func(t *testing.T) {
		left, err := skip.Evaluate(
			`el => getComputedStyle(el).left`, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, "-9999px", left,
			"skip link should be positioned off-screen")
	})

	t.Run("visible on focus", func(t *testing.T) {
		require.NoError(t, skip.Focus())

		left, err := skip.Evaluate(
			`el => getComputedStyle(el).left`, nil,
		)
		require.NoError(t, err)
		assert.NotEqual(t, "-9999px", left,
			"skip link should move on-screen when focused")
	})
}

// TestHorizontalRuleRendering verifies the horizontal rule renders as a clean
// centered hairline (no border; a thin background bar).
func TestHorizontalRuleRendering(t *testing.T) {
	t.Parallel()
	requirePage(t, "/shards/2026/03/background-jobs-inherited-fd/")
	page := newPage(t)
	goto_(t, page, "/shards/2026/03/background-jobs-inherited-fd/")

	hr := page.Locator("article hr")
	count, err := hr.Count()
	require.NoError(t, err)
	if count == 0 {
		t.Skip("no horizontal rule on this page")
	}

	t.Run("hr has no visible border", func(t *testing.T) {
		border, err := hr.First().Evaluate(
			`el => getComputedStyle(el).borderTopStyle`, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, "none", border,
			"hr should have border: none (styled as a background bar)")
	})

	t.Run("hr renders as a thin visible bar", func(t *testing.T) {
		bg, err := hr.First().Evaluate(
			`el => getComputedStyle(el).backgroundColor`, nil,
		)
		require.NoError(t, err)
		assert.NotEqual(t, "rgba(0, 0, 0, 0)", bg,
			"hr should have a visible background color")
		assert.NotEqual(t, "transparent", bg,
			"hr should have a visible background color")
	})
}

// TestArticleLinkUnderlineAnimation verifies the animated underline on
// article body links (gradient background-size from 0% to 100% on hover).
func TestArticleLinkUnderlineAnimation(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/go/anemic-stack-traces/")

	link := page.Locator(".article-content a:not(.anchor):not(.footnotes a)").First()
	count, err := link.Count()
	require.NoError(t, err)
	if count == 0 {
		t.Skip("no article links on this page")
	}

	t.Run("link has no text-decoration", func(t *testing.T) {
		// CSS: article a { text-decoration: none; background-image: linear-gradient(...) }
		td, err := link.Evaluate(
			`el => getComputedStyle(el).textDecorationLine`, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, "none", td,
			"article links use gradient underline, not text-decoration")
	})

	t.Run("link has gradient background-image", func(t *testing.T) {
		bgImage, err := link.Evaluate(
			`el => getComputedStyle(el).backgroundImage`, nil,
		)
		require.NoError(t, err)
		bgStr, _ := bgImage.(string)
		assert.Contains(t, bgStr, "gradient",
			"article links should have gradient background-image for underline")
	})
}

// TestTagChipStyling verifies article tags are soft chips: a translucent
// --surface-2 fill at rest that turns solid on hover, with no border (shape and
// tap targets are pinned in TestPostTagChips).
func TestTagChipStyling(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/go/anemic-stack-traces/")

	tag := page.Locator("ul.post-tags a").First()
	fill := func() string {
		bg, err := tag.Evaluate(`el => getComputedStyle(el).backgroundColor`, nil)
		require.NoError(t, err)
		s, _ := bg.(string)
		return s
	}
	assert.Regexp(t, `/ 0\.6\d*\)$`, fill(), "resting chip uses a 60-69% --surface-2 fill")
	require.NoError(t, tag.Hover())
	require.Eventually(t, func() bool {
		return !strings.Contains(fill(), "/")
	}, 2*time.Second, 50*time.Millisecond, "hover turns the chip fill solid")
}
