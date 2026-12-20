package site_test

import (
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHideBreadcrumbs verifies pages with hideBreadcrumbs: true in frontmatter
// do not render breadcrumb navigation. The appearances and blogroll
// pages use this to present a cleaner layout.
func TestHideBreadcrumbs(t *testing.T) {
	t.Parallel()
	pages := []string{"/appearances/", "/blogroll/"}
	for _, url := range pages {
		t.Run(url, func(t *testing.T) {
			page := newPage(t)
			goto_(t, page, url)
			count, err := page.Locator("nav.breadcrumbs").Count()
			require.NoError(t, err)
			assert.Equal(t, 0, count,
				"%s has hideBreadcrumbs: true but breadcrumbs are visible", url)
		})
	}

	// Contrast: a normal article SHOULD have breadcrumbs
	t.Run("article has breadcrumbs", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/go/anemic-stack-traces/")
		count, err := page.Locator("nav.breadcrumbs").Count()
		require.NoError(t, err)
		assert.Equal(t, 1, count, "normal article should show breadcrumbs")
	})
}

// TestHideMeta verifies pages with hideMeta: true do not show the post-meta
// section (date). These are evergreen pages like blogroll and maxims.
func TestHideMeta(t *testing.T) {
	t.Parallel()
	pages := []string{"/appearances/", "/blogroll/", "/maxims/"}
	for _, url := range pages {
		t.Run(url, func(t *testing.T) {
			page := newPage(t)
			goto_(t, page, url)
			count, err := page.Locator(".post-meta").Count()
			require.NoError(t, err)
			assert.Equal(t, 0, count,
				"%s has hideMeta: true but post-meta is visible", url)
		})
	}

	// Contrast: a normal article SHOULD have post-meta
	t.Run("article has post-meta", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/go/anemic-stack-traces/")
		count, err := page.Locator(".post-meta").Count()
		require.NoError(t, err)
		assert.Equal(t, 1, count, "normal article should show post-meta")
	})
}

// TestHideRelated verifies pages with hideRelated: true do not show the
// related posts section. These pages aren't articles and shouldn't suggest
// "related" content.
func TestHideRelated(t *testing.T) {
	t.Parallel()
	pages := []string{"/appearances/", "/blogroll/", "/maxims/"}
	for _, url := range pages {
		t.Run(url, func(t *testing.T) {
			page := newPage(t)
			goto_(t, page, url)
			count, err := page.Locator("nav.related-posts").Count()
			require.NoError(t, err)
			assert.Equal(t, 0, count,
				"%s has hideRelated: true but related posts are visible", url)
		})
	}
}

// TestRobotsNoIndex verifies non-home/non-post pages get a noindex robots
// meta tag, preventing search engines from indexing utility and list pages.
func TestRobotsNoIndex(t *testing.T) {
	t.Parallel()
	pages := []string{
		"/archive/", "/maxims/",
		"/blogroll/",
		"/page/2/", "/go/page/2/", "/python/page/2/",
		"/tags/", "/tags/go/",
		"/feed/2025/",
	}
	for _, url := range pages {
		t.Run(url, func(t *testing.T) {
			page := newPage(t)
			goto_(t, page, url)

			robots, err := page.Locator(`meta[name="robots"]`).GetAttribute("content")
			require.NoError(t, err)
			assert.Contains(t, robots, "noindex",
				"%s should have noindex robots meta", url)
		})
	}
}

// TestRobotsIndexOnRegularPages contrasts with the above — the homepage and
// actual post pages should have index, follow.
func TestRobotsIndexOnRegularPages(t *testing.T) {
	t.Parallel()
	pages := []string{
		"/", "/go/anemic-stack-traces/", "/shards/2026/04/dynamo/", "/appearances/",
		// page 1 of each writing section carries a curated description
		"/ai/", "/python/", "/go/", "/misc/", "/zephyr/", "/shards/",
	}
	for _, url := range pages {
		t.Run(url, func(t *testing.T) {
			page := newPage(t)
			goto_(t, page, url)
			robots, err := page.Locator(`meta[name="robots"]`).GetAttribute("content")
			require.NoError(t, err)
			assert.Equal(t, "index, follow", robots,
				"%s should be indexable", url)
		})
	}
}

// TestPaginatedListTitles verifies page 2+ of a list gets its own <title> and
// og:title instead of repeating page 1's, and that a title which would pass
// 60 characters with the site suffix drops the suffix.
func TestPaginatedListTitles(t *testing.T) {
	t.Parallel()
	const site = "Redowan's Reflections"
	for path, want := range map[string][2]string{
		"/":                {site, site},
		"/page/2/":         {site + " — Page 2", site + " — Page 2"},
		"/go/":             {"Go | Redowan's Reflections", "Go"},
		"/go/page/2/":      {"Go — Page 2 | Redowan's Reflections", "Go — Page 2"},
		"/tags/go/page/2/": {"Go — Page 2 | Redowan's Reflections", "Go — Page 2"},
		"/about/":          {"About | Redowan's Reflections", "About"},
		"/go/gofix/":       {"Modernizers & go fix | Redowan's Reflections", "Modernizers & go fix"},
		"/python/mixins/": {
			"Interfaces, mixins and building powerful custom data structures in Python",
			"Interfaces, mixins and building powerful custom data structures in Python",
		},
	} {
		t.Run(path, func(t *testing.T) {
			requirePage(t, path)
			page := newPage(t)
			goto_(t, page, path)
			title, err := page.Title()
			require.NoError(t, err)
			assert.Equal(t, want[0], title)
			ogTitle, err := page.Locator(`meta[property="og:title"]`).GetAttribute("content")
			require.NoError(t, err)
			assert.Equal(t, want[1], ogTitle)
		})
	}
}

// TestIndexableTitlesFitSearchResults reads every built page that asks to be
// indexed and checks its <title> stays within 60 characters, unless the
// page's own title (og:title) is already longer.
func TestIndexableTitlesFitSearchResults(t *testing.T) {
	t.Parallel()
	titleRE := regexp.MustCompile(`<title>([^<]*)</title>`)
	// the minifier drops attribute quotes where it can, and single-quotes values holding "
	indexRE := regexp.MustCompile(`<meta name="?robots"? content="index, follow">`)
	ogTitleRE := regexp.MustCompile(`<meta property="?og:title"? content=(?:"([^"]*)"|'([^']*)'|([^\s>]*))`)
	var checked int
	err := filepath.WalkDir("../public", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Name() != "index.html" {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		body := string(b)
		if !indexRE.MatchString(body) {
			return nil
		}
		checked++
		title, ogTitle := titleRE.FindStringSubmatch(body), ogTitleRE.FindStringSubmatch(body)
		if !assert.NotNil(t, title, "%s has no <title>", path) ||
			!assert.NotNil(t, ogTitle, "%s has no og:title", path) {
			return nil
		}
		n := utf8.RuneCountInString(html.UnescapeString(title[1]))
		if n > 60 {
			assert.Greater(t, utf8.RuneCountInString(html.UnescapeString(ogTitle[1]+ogTitle[2]+ogTitle[3])), 60,
				"%s: <title> is %d characters: %q", path, n, html.UnescapeString(title[1]))
		}
		return nil
	})
	require.NoError(t, err)
	assert.Greater(t, checked, 200, "expected 200+ indexable pages in public/")
}

func TestPaginatedHomeDoesNotEmitHomepageSchema(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/page/2/")

	count, err := page.Locator(`script[type="application/ld+json"]`).Count()
	require.NoError(t, err)
	assert.Equal(t, 0, count,
		"paginated homepage pages should not duplicate homepage ItemList schema")
}
