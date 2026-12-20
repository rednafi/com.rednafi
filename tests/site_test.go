package site_test

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	pw      *playwright.Playwright
	browser playwright.Browser
	baseURL string
)

func TestMain(m *testing.M) {
	// Find the public directory
	publicDir := filepath.Join("..", "public")
	if _, err := os.Stat(publicDir); os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "public/ directory not found - run 'hugo --environment production --minify --gc --cleanDestinationDir' first")
		os.Exit(1)
	}

	// Start a static file server
	absDir, _ := filepath.Abs(publicDir)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to listen: %v\n", err)
		os.Exit(1)
	}
	baseURL = fmt.Sprintf("http://%s", listener.Addr().String())
	srv := &http.Server{Handler: http.FileServer(http.Dir(absDir))}
	go srv.Serve(listener)

	// Start Playwright
	pw, err = playwright.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "could not start playwright: %v\n", err)
		os.Exit(1)
	}
	browser, err = pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: new(true),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "could not launch browser: %v\n", err)
		os.Exit(1)
	}

	code := m.Run()

	browser.Close()
	pw.Stop()
	srv.Close()
	listener.Close()
	os.Exit(code)
}

// newPage creates a fresh browser context and page for a test.
func newPage(t *testing.T) playwright.Page {
	t.Helper()
	ctx, err := browser.NewContext()
	require.NoError(t, err)
	t.Cleanup(func() { ctx.Close() })
	page, err := ctx.NewPage()
	require.NoError(t, err)
	return page
}

// useTheme switches a desktop page to the "light" or "dark" theme by clicking
// the header flip button when the theme differs. Idempotent.
func useTheme(t *testing.T, page playwright.Page, variant string) {
	t.Helper()
	require.Contains(t, []string{"light", "dark"}, variant)
	current, err := page.Locator("html").GetAttribute("data-theme")
	require.NoError(t, err)
	if current != variant {
		require.NoError(t, page.Locator("[data-theme-flip]").Click())
	}
}

// themeButton returns the menu's theme radio for the given variant
// ("light"/"dark"/"system"), revealing the menu first. The menu exists only
// below 1024px; desktop has the flip button instead. Idempotent.
func themeButton(t *testing.T, page playwright.Page, variant string) playwright.Locator {
	t.Helper()
	_, err := page.Evaluate(`() => {
		const b = document.querySelector('[data-nav-toggle]');
		if (!b || !b.checkVisibility()) return;
		const m = document.querySelector('[data-nav-menu]');
		m.hidden = false; m.classList.add('is-open');
		b.setAttribute('aria-expanded', 'true');
	}`)
	require.NoError(t, err)
	return page.Locator("button[data-theme-set='" + variant + "']")
}

// newMobilePage creates a page with a mobile viewport.
func newMobilePage(t *testing.T) playwright.Page {
	t.Helper()
	return newSizedPage(t, 390, 844)
}

// newSizedPage creates a page with the given viewport.
func newSizedPage(t *testing.T, width, height int) playwright.Page {
	t.Helper()
	ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{
		Viewport: &playwright.Size{Width: width, Height: height},
	})
	require.NoError(t, err)
	t.Cleanup(func() { ctx.Close() })
	page, err := ctx.NewPage()
	require.NoError(t, err)
	return page
}

func goto_(t *testing.T, page playwright.Page, path string) {
	t.Helper()
	_, err := page.Goto(baseURL + path)
	require.NoError(t, err)
}

// ---------- Structure & Layout ----------

func TestBaseLayout(t *testing.T) {
	t.Parallel()
	t.Run("has skip-to-content link", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		skip := page.Locator("a.skip-link")
		href, err := skip.GetAttribute("href")
		require.NoError(t, err)
		assert.Equal(t, "#main", href)
		text, err := skip.TextContent()
		require.NoError(t, err)
		assert.Equal(t, "Skip to content", text)
	})

	t.Run("has main element with id=main", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		visible, err := page.Locator("main#main").IsVisible()
		require.NoError(t, err)
		assert.True(t, visible)
	})

	t.Run("has site header with title and theme toggle", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		header := page.Locator("header.site-header")
		visible, err := header.IsVisible()
		require.NoError(t, err)
		assert.True(t, visible)

		title, err := header.Locator("a.site-title").TextContent()
		require.NoError(t, err)
		assert.Equal(t, "Redowan's Reflections", title)

		toggleVisible, err := page.Locator("[data-theme-flip]").IsVisible()
		require.NoError(t, err)
		assert.True(t, toggleVisible)
	})

	t.Run("has footer with navigation links", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		hrefs, err := page.Locator(".site-footer a").EvaluateAll(
			`els => els.map(e => e.getAttribute("href"))`,
		)
		require.NoError(t, err)
		hrefList := toStringSlice(hrefs)
		assert.Contains(t, hrefList, "/")
		assert.Contains(t, hrefList, "/blogroll/")
		assert.Contains(t, hrefList, "/maxims/")
		assert.Contains(t, hrefList, "/tags/")
	})

}

func TestHomepage(t *testing.T) {
	t.Parallel()
	t.Run("uses recent writing as the homepage stream", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		title, err := page.Locator("#recent-writing").TextContent()
		require.NoError(t, err)
		assert.Equal(t, "Recent writing", strings.TrimSpace(title))
	})

	t.Run("dedicated about page has bio and connect sections", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/about/")
		// page <h1> is "About"; the body is plain markdown with a "Connect" heading
		h1, err := page.Locator("h1").First().TextContent()
		require.NoError(t, err)
		assert.Equal(t, "About", strings.TrimSpace(h1))
		connect, err := page.Locator("h2#connect").TextContent()
		require.NoError(t, err)
		assert.Contains(t, strings.ToLower(connect), "connect")
	})

	t.Run("about page has current bio", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/about/")
		text, err := page.Locator(".article-content").TextContent()
		require.NoError(t, err)
		assert.Contains(t, text, "Hi, I’m Redowan")
		assert.Contains(t, text, "Wolt/DoorDash")
	})

	t.Run("homepage does not promote noindex utility pages", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		hrefs, err := page.Locator("main a").EvaluateAll(
			`els => els.map(e => e.getAttribute("href"))`,
		)
		require.NoError(t, err)
		hrefList := toStringSlice(hrefs)
		assert.NotContains(t, hrefList, "/appearances/")
		assert.NotContains(t, hrefList, "/maxims/")
		assert.NotContains(t, hrefList, "/tags/")
	})

	t.Run("post list renders with dates and category chips", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		count, err := page.Locator(".post-list .post").Count()
		require.NoError(t, err)
		assert.Greater(t, count, 0)

		// Check category chip
		text, err := page.Locator(".post-list .post").First().Locator(".post-cat").TextContent()
		require.NoError(t, err)
		assert.NotEmpty(t, strings.TrimSpace(text))

		// Check time element
		visible, err := page.Locator(".post-list .post").First().Locator("time").IsVisible()
		require.NoError(t, err)
		assert.True(t, visible)
	})

	t.Run("pagination works", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		pag := page.Locator(".pagination")
		count, err := pag.Count()
		require.NoError(t, err)
		if count > 0 {
			nextLink := pag.Locator(`a:has-text("next")`)
			nc, _ := nextLink.Count()
			if nc > 0 {
				err = nextLink.Click()
				require.NoError(t, err)
				assert.Contains(t, page.URL(), "/page/2/")
			}
		}
	})

	t.Run("paginated pages keep their heading and standard post list", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/page/2/")

		heading := page.Locator("main h1")
		require.Equal(t, 1, locatorCount(t, heading))
		assert.Contains(t, locatorText(t, heading), "Page 2")
		assert.True(t, strings.Contains(locatorAttr(t, heading, "class"), "sr-only"))
		assert.Zero(t, locatorCount(t, page.Locator(".recent-writing--featured")))

		marker, err := page.Locator(".recent-writing .post").First().Evaluate(
			`post => getComputedStyle(post, "::after").content`, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, "none", marker)
		assert.Zero(t, locatorCount(t, page.Locator(`.pagination a[href="/archive/"]`)),
			"only home page 1 adds the archive link")
	})

	t.Run("home page 1 links the archive from the pagination row", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")

		assert.Zero(t, locatorCount(t, page.Locator(".recent-writing__head a")),
			"the Recent writing heading stands alone")
		all := page.Locator(`nav.pagination a[href="/archive/"]`)
		require.Equal(t, 1, locatorCount(t, all))
		assert.Equal(t, "All posts", locatorText(t, all))

		featured := page.Locator(".recent-writing--featured .post").First()
		marker, err := featured.Evaluate(
			`post => getComputedStyle(post, "::after").content`, nil)
		require.NoError(t, err)
		assert.Equal(t, "none", marker, "the featured card has no ghost numeral")
	})
}

// ---------- Theme Toggle & Reactivity ----------

func TestThemeToggle(t *testing.T) {
	t.Parallel()
	t.Run("defaults to light theme", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		theme, err := page.Locator("html").GetAttribute("data-theme")
		require.NoError(t, err)
		// null or "light" both mean light
		assert.True(t, theme == "" || theme == "light", "expected light, got %q", theme)
	})

	t.Run("clicking toggle switches to dark", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		useTheme(t, page, "dark")
		theme, err := page.Locator("html").GetAttribute("data-theme")
		require.NoError(t, err)
		assert.Equal(t, "dark", theme)
	})

	t.Run("active dark choice is idempotent", func(t *testing.T) {
		page := newMobilePage(t)
		goto_(t, page, "/")
		require.NoError(t, themeButton(t, page, "dark").Click())
		require.NoError(t, themeButton(t, page, "dark").Click())
		theme, err := page.Locator("html").GetAttribute("data-theme")
		require.NoError(t, err)
		assert.Equal(t, "dark", theme)
	})

	t.Run("persists across navigation via localStorage", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		useTheme(t, page, "dark")

		stored, err := page.Evaluate(`() => localStorage.getItem("theme")`)
		require.NoError(t, err)
		assert.Equal(t, "dark", stored)

		goto_(t, page, "/archive/")
		theme, err := page.Locator("html").GetAttribute("data-theme")
		require.NoError(t, err)
		assert.Equal(t, "dark", theme)
	})

	t.Run("respects prefers-color-scheme dark", func(t *testing.T) {
		ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{
			ColorScheme: playwright.ColorSchemeDark,
		})
		require.NoError(t, err)
		defer ctx.Close()
		page, err := ctx.NewPage()
		require.NoError(t, err)
		_, err = page.Goto(baseURL + "/")
		require.NoError(t, err)
		theme, err := page.Locator("html").GetAttribute("data-theme")
		require.NoError(t, err)
		assert.Equal(t, "dark", theme)
	})

	t.Run("localStorage overrides prefers-color-scheme", func(t *testing.T) {
		ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{
			ColorScheme: playwright.ColorSchemeDark,
		})
		require.NoError(t, err)
		defer ctx.Close()
		page, err := ctx.NewPage()
		require.NoError(t, err)
		_, err = page.Goto(baseURL + "/")
		require.NoError(t, err)
		_, err = page.Evaluate(`() => localStorage.setItem("theme", "light")`)
		require.NoError(t, err)
		_, err = page.Goto(baseURL + "/")
		require.NoError(t, err)
		theme, err := page.Locator("html").GetAttribute("data-theme")
		require.NoError(t, err)
		assert.True(t, theme == "" || theme == "light")
	})

}

// TestBackToTop verifies the footer's "Back to top" link is a plain anchor:
// it works with JavaScript off and nothing floats over the page while reading.
func TestBackToTop(t *testing.T) {
	t.Parallel()
	ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{JavaScriptEnabled: new(false)})
	require.NoError(t, err)
	t.Cleanup(func() { ctx.Close() })
	page, err := ctx.NewPage()
	require.NoError(t, err)
	goto_(t, page, "/archive/")

	top, err := page.Evaluate(`() => {
		const id = document.body.id;
		const pos = getComputedStyle(document.querySelector(".footer-top")).position;
		return id + " " + pos;
	}`)
	require.NoError(t, err)
	assert.Equal(t, "top static", top, "body carries the #top anchor; the link sits in flow")

	assert.Zero(t, locatorCount(t, page.Locator(".back-to-top")), "the floating FAB is gone")
	link := page.Locator(".footer-byline a.footer-top")
	assert.Contains(t, locatorText(t, link), "Back to top")
	require.NoError(t, link.ScrollIntoViewIfNeeded())
	scrolled, err := page.Evaluate(`() => window.scrollY`)
	require.NoError(t, err)
	require.Greater(t, toFloat(scrolled), 0.0, "archive should scroll to reach the footer")

	require.NoError(t, link.Click())
	_, err = page.WaitForFunction(`() => window.scrollY === 0`, nil)
	require.NoError(t, err, "the #top anchor should scroll back without JavaScript")
}

// ---------- SEO & Meta Tags ----------

func TestSEOHomepage(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	t.Run("correct title", func(t *testing.T) {
		title, err := page.Title()
		require.NoError(t, err)
		assert.Equal(t, "Redowan's Reflections", title)
	})

	t.Run("meta description", func(t *testing.T) {
		desc, err := page.Locator(`meta[name="description"]`).GetAttribute("content")
		require.NoError(t, err)
		assert.Greater(t, len(desc), 10)
	})

	t.Run("canonical URL", func(t *testing.T) {
		canonical, err := page.Locator(`link[rel="canonical"]`).GetAttribute("href")
		require.NoError(t, err)
		assert.Contains(t, canonical, "rednafi.com")
	})

	t.Run("robots meta", func(t *testing.T) {
		robots, err := page.Locator(`meta[name="robots"]`).GetAttribute("content")
		require.NoError(t, err)
		assert.Equal(t, "index, follow", robots)
	})

	// OG tags, Twitter Card, and JSON-LD schema are tested in detail
	// by TestOGTagsOnAllPageTypes, TestTwitterCardOnAllPages,
	// TestHomepageSchemaCompleteness, and TestOGImageDimensions.
	// Here we only verify og:type is "website" (not "article") on homepage.
	t.Run("og:type is website", func(t *testing.T) {
		ogType, err := page.Locator(`meta[property="og:type"]`).GetAttribute("content")
		require.NoError(t, err)
		assert.Equal(t, "website", ogType)
	})

	t.Run("sitemap link", func(t *testing.T) {
		href, err := page.Locator(`link[rel="sitemap"]`).GetAttribute("href")
		require.NoError(t, err)
		assert.Contains(t, href, "sitemap.xml")
	})

	t.Run("RSS link", func(t *testing.T) {
		count, err := page.Locator(`link[rel="alternate"][type*="xml"]`).Count()
		require.NoError(t, err)
		assert.Greater(t, count, 0)
	})

	t.Run("theme-color meta", func(t *testing.T) {
		light, err := page.Locator(`meta[name="theme-color"][media*="light"]`).GetAttribute("content")
		require.NoError(t, err)
		assert.Equal(t, "#f8f9fb", light)

		dark, err := page.Locator(`meta[name="theme-color"][media*="dark"]`).GetAttribute("content")
		require.NoError(t, err)
		assert.Equal(t, "#1a2230", dark)
	})

	t.Run("favicon links", func(t *testing.T) {
		svg, err := page.Locator(`link[rel="icon"][type="image/svg+xml"]`).GetAttribute("href")
		require.NoError(t, err)
		assert.Contains(t, svg, "favicon.svg")

		png, err := page.Locator(`link[rel="icon"][type="image/png"]`).GetAttribute("href")
		require.NoError(t, err)
		assert.Contains(t, png, "favicon.png")
	})
}

func TestSEOArticle(t *testing.T) {
	t.Parallel()
	article := findArticle(t, "go")
	page := newPage(t)
	goto_(t, page, article)

	// <title> suffix rules: TestPaginatedListTitles (frontmatter_test.go)
	t.Run("og:type is article", func(t *testing.T) {
		ogType, err := page.Locator(`meta[property="og:type"]`).GetAttribute("content")
		require.NoError(t, err)
		assert.Equal(t, "article", ogType)
	})

	t.Run("has article:published_time", func(t *testing.T) {
		pubTime, err := page.Locator(`meta[property="article:published_time"]`).GetAttribute("content")
		require.NoError(t, err)
		assert.Regexp(t, `^\d{4}-\d{2}-\d{2}`, pubTime)
	})

	// JSON-LD BlogPosting schema tested in detail by TestArticleSchemaCompleteness (schema_test.go)
}

// ---------- RSS, Robots, Sitemap ----------

func TestRSSFeeds(t *testing.T) {
	t.Parallel()
	// Detailed RSS validation is in rss_deep_test.go.
	// Here we verify the essential structure and atom self-link.
	t.Run("main RSS has atom self-link", func(t *testing.T) {
		body := httpGet(t, baseURL+"/index.xml")
		assert.Contains(t, body, "atom:link", "RSS should have Atom self-link")
	})

	t.Run("RSS feed respects item limit", func(t *testing.T) {
		body := httpGet(t, baseURL+"/index.xml")
		count := strings.Count(body, "<item>")
		assert.LessOrEqual(t, count, 15, "should not exceed RSS item limit of 15")
		assert.Greater(t, count, 0)
	})
}

func TestRobotsTxt(t *testing.T) {
	t.Parallel()
	body := httpGet(t, baseURL+"/robots.txt")
	assert.Contains(t, body, "User-agent: *")
	assert.Contains(t, body, "Allow: /")
	assert.Contains(t, body, "Sitemap:")
	assert.Contains(t, body, "sitemap.xml")
}

// ---------- Content & Features ----------

func TestSingleArticle(t *testing.T) {
	t.Parallel()
	article := findArticle(t, "go")
	page := newPage(t)
	goto_(t, page, article)

	t.Run("has breadcrumbs", func(t *testing.T) {
		crumbs := page.Locator("nav.breadcrumbs")
		visible, err := crumbs.IsVisible()
		require.NoError(t, err)
		assert.True(t, visible)

		hrefs, err := crumbs.Locator("a").EvaluateAll(`els => els.map(e => e.getAttribute("href"))`)
		require.NoError(t, err)
		hrefList := toStringSlice(hrefs)
		assert.Contains(t, hrefList, "/")
	})

	t.Run("has h1 title", func(t *testing.T) {
		visible, err := page.Locator("h1").IsVisible()
		require.NoError(t, err)
		assert.True(t, visible)
	})

	t.Run("has post meta with date", func(t *testing.T) {
		dt, err := page.Locator(".post-meta time").GetAttribute("datetime")
		require.NoError(t, err)
		assert.Regexp(t, `^\d{4}-\d{2}-\d{2}`, dt)
	})

	t.Run("has article content", func(t *testing.T) {
		text, err := page.Locator("article").TextContent()
		require.NoError(t, err)
		assert.Greater(t, len(text), 100)
	})

	t.Run("has tags", func(t *testing.T) {
		tags := page.Locator("ul.post-tags")
		count, err := tags.Count()
		require.NoError(t, err)
		if count > 0 {
			tagCount, err := tags.Locator("a").Count()
			require.NoError(t, err)
			assert.Greater(t, tagCount, 0)

			href, err := tags.Locator("a").First().GetAttribute("href")
			require.NoError(t, err)
			assert.Contains(t, href, "/tags/")
		}
	})

	// Related posts tested in detail by TestRelatedPostsSection (content_test.go)
	// Syntax highlighting tested by TestSyntaxHighlightingPresence (content_test.go)
}

func TestArticleWithHeadings(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/go/configure-options/")

	t.Run("has table of contents", func(t *testing.T) {
		toc := page.Locator("details.toc")
		count, err := toc.Count()
		require.NoError(t, err)
		if count > 0 {
			summary, err := toc.Locator("summary").TextContent()
			require.NoError(t, err)
			assert.Equal(t, "Table of contents", summary)

			linkCount, err := toc.Locator("a").Count()
			require.NoError(t, err)
			assert.Greater(t, linkCount, 0)
		}
	})

	t.Run("TOC links point to valid heading IDs", func(t *testing.T) {
		toc := page.Locator("details.toc")
		count, err := toc.Count()
		require.NoError(t, err)
		if count == 0 {
			t.Skip("no TOC on this page")
		}
		hrefs, err := toc.Locator("a").EvaluateAll(`els => els.map(e => e.getAttribute("href"))`)
		require.NoError(t, err)
		for _, h := range toStringSlice(hrefs) {
			if !strings.HasPrefix(h, "#") {
				continue
			}
			id := h[1:]
			found, err := page.Evaluate(`id => !!document.getElementById(id)`, id)
			require.NoError(t, err)
			assert.True(t, found.(bool), "TOC target %s not found", h)
		}
	})

	t.Run("heading anchors have # prefix", func(t *testing.T) {
		anchors := page.Locator("article .anchor")
		count, err := anchors.Count()
		require.NoError(t, err)
		assert.Greater(t, count, 0)
		for i := range min(count, 10) {
			href, err := anchors.Nth(i).GetAttribute("href")
			require.NoError(t, err)
			assert.Regexp(t, `^#.+`, href)
		}
	})

	t.Run("anchor targets exist", func(t *testing.T) {
		anchors := page.Locator("article .anchor")
		count, err := anchors.Count()
		require.NoError(t, err)
		for i := range min(count, 10) {
			href, err := anchors.Nth(i).GetAttribute("href")
			require.NoError(t, err)
			id := href[1:]
			found, err := page.Evaluate(`id => !!document.getElementById(id)`, id)
			require.NoError(t, err)
			assert.True(t, found.(bool), "target for %s not found", href)
		}
	})
}

func TestArchive(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/archive/")

	t.Run("groups by year", func(t *testing.T) {
		count, err := page.Locator(".archive-year").Count()
		require.NoError(t, err)
		assert.Greater(t, count, 0)
	})

	t.Run("year headings have anchor links", func(t *testing.T) {
		count, err := page.Locator(".archive-year h2 a").Count()
		require.NoError(t, err)
		assert.Greater(t, count, 0)
		href, err := page.Locator(".archive-year h2 a").First().GetAttribute("href")
		require.NoError(t, err)
		assert.Regexp(t, `^#\d{4}$`, href)
	})

	t.Run("does not render month section headings", func(t *testing.T) {
		count, err := page.Locator(".archive-month, .archive-year h3").Count()
		require.NoError(t, err)
		assert.Equal(t, 0, count)
	})

	t.Run("posts have links and dates", func(t *testing.T) {
		first := page.Locator(".archive-row").First()
		visible, err := first.Locator("a").First().IsVisible()
		require.NoError(t, err)
		assert.True(t, visible)
		tVisible, err := first.Locator("time").IsVisible()
		require.NoError(t, err)
		assert.True(t, tVisible)
	})

	t.Run("posts have category chips", func(t *testing.T) {
		labels, err := page.Locator(".archive-row .archive-cat").AllTextContents()
		require.NoError(t, err)
		require.Greater(t, len(labels), 50)

		labelSet := map[string]bool{}
		for _, label := range labels {
			labelSet[strings.TrimSpace(label)] = true
		}
		assert.True(t, labelSet["Python"], "archive should label the Python section")
		assert.True(t, labelSet["Shards"], "archive should label shards")
	})

	t.Run("excludes feed pages and epoch dates", func(t *testing.T) {
		html, err := page.Content()
		require.NoError(t, err)
		assert.NotContains(t, html, `href="https://rednafi.com/feed/2025/"`)
		assert.NotContains(t, html, `href="https://rednafi.com/feed/2024/"`)
		assert.NotContains(t, html, `id="1970"`)
	})
}

// TestListMetaIsMuted keeps list dates and categories in --muted so titles lead,
// while the featured card keeps its own inverted colours.
func TestListMetaIsMuted(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")
	got, err := page.Evaluate(`() => {
		const probe = document.createElement("span");
		probe.style.color = "var(--muted)";
		document.body.append(probe);
		const muted = getComputedStyle(probe).color;
		probe.remove();
		const color = sel => getComputedStyle(document.querySelector(sel)).color;
		const plain = ".post-list .post:nth-child(2) ";
		return [
			String(color(plain + ".date") === muted),
			String(color(plain + ".post-cat") === muted),
			String(color(".post-list .post:first-child .date") !== muted),
		];
	}`)
	require.NoError(t, err)
	assert.Equal(t, []string{"true", "true", "true"}, toStringSlice(got),
		"list date and category are --muted; the featured card keeps its own colours")
}

func TestTagsPage(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/tags/")

	t.Run("tag links resolve", func(t *testing.T) {
		hrefs, err := page.Locator(".tag-index a").EvaluateAll(
			`els => els.slice(0, 5).map(e => e.getAttribute("href"))`,
		)
		require.NoError(t, err)
		for _, h := range toStringSlice(hrefs) {
			resp := httpGetResp(t, resolveURL(h))
			assert.Equal(t, 200, resp.StatusCode, "tag page %s returned %d", h, resp.StatusCode)
			resp.Body.Close()
		}
	})
}

func TestSectionPage(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/python/")

	t.Run("has title and posts", func(t *testing.T) {
		visible, err := page.Locator("h1").IsVisible()
		require.NoError(t, err)
		assert.True(t, visible)
		count, err := page.Locator(".post-list .post").Count()
		require.NoError(t, err)
		assert.Greater(t, count, 0)
	})

	t.Run("post links resolve", func(t *testing.T) {
		hrefs, err := page.Locator(".post-list .post a").EvaluateAll(
			`els => els.slice(0, 5).map(e => e.getAttribute("href"))`,
		)
		require.NoError(t, err)
		for _, h := range toStringSlice(hrefs) {
			resp := httpGetResp(t, resolveURL(h))
			assert.Equal(t, 200, resp.StatusCode, "%s returned %d", h, resp.StatusCode)
			resp.Body.Close()
		}
	})
}

// ---------- Pagination ----------

func TestPaginationNavigation(t *testing.T) {
	t.Parallel()
	// Verify pagination nav links work correctly across pages.

	t.Run("page 2 has prev and next nav links", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/page/2/")

		pag := page.Locator("nav.pagination")
		text, err := pag.TextContent()
		require.NoError(t, err)
		assert.Contains(t, strings.ToLower(text), "prev", "page 2 should have prev link")
		assert.Contains(t, strings.ToLower(text), "next", "page 2 should have next link")
	})

	t.Run("page 1 has next but no prev", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")

		pag := page.Locator("nav.pagination")
		count, err := pag.Count()
		require.NoError(t, err)
		if count > 0 {
			text, err := pag.TextContent()
			require.NoError(t, err)
			assert.Contains(t, strings.ToLower(text), "next")
			assert.NotContains(t, strings.ToLower(text), "prev",
				"page 1 should not have prev link")
		}
	})
}

func TestAppleTouchIcon(t *testing.T) {
	t.Parallel()
	t.Run("meta tag present", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		href, err := page.Locator(`link[rel="apple-touch-icon"]`).GetAttribute("href")
		require.NoError(t, err)
		assert.Contains(t, href, "favicon.png", "apple-touch-icon should reference favicon.png")
	})

	t.Run("icon file served", func(t *testing.T) {
		resp := httpGetResp(t, baseURL+"/favicon.png")
		assert.Equal(t, 200, resp.StatusCode, "favicon.png should be served")
		resp.Body.Close()
	})
}

// ---------- Links ----------

func TestExternalLinks(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/go/anemic-stack-traces/")

	t.Run("have rel=noopener noreferrer and target=_blank", func(t *testing.T) {
		links := page.Locator(`article a[href^="http"]:not([href*="rednafi.com"])`)
		count, err := links.Count()
		require.NoError(t, err)
		for i := range min(count, 20) {
			link := links.Nth(i)
			rel, err := link.GetAttribute("rel")
			require.NoError(t, err)
			assert.Contains(t, rel, "noopener", "link %d missing noopener", i)
			assert.Contains(t, rel, "noreferrer", "link %d missing noreferrer", i)
			target, err := link.GetAttribute("target")
			require.NoError(t, err)
			assert.Equal(t, "_blank", target, "link %d missing target=_blank", i)
		}
	})

	t.Run("internal links do NOT have target=_blank", func(t *testing.T) {
		links := page.Locator(`article a[href^="/"], article a[href^="#"]`)
		count, err := links.Count()
		require.NoError(t, err)
		for i := range min(count, 20) {
			target, err := links.Nth(i).GetAttribute("target")
			require.NoError(t, err)
			assert.Empty(t, target, "internal link %d should not have target", i)
		}
	})
}

func TestKeyPagesReturn200(t *testing.T) {
	t.Parallel()
	pages := []string{
		"/", "/appearances/", "/blogroll/",
		"/maxims/", "/archive/", "/tags/",
		"/python/", "/go/", "/misc/",
	}
	for _, p := range pages {
		t.Run(p, func(t *testing.T) {
			resp := httpGetResp(t, baseURL+p)
			assert.Equal(t, 200, resp.StatusCode)
			resp.Body.Close()
		})
	}
}

func TestFaviconFilesServed(t *testing.T) {
	t.Parallel()
	for _, f := range []string{"/favicon.svg", "/favicon.png"} {
		t.Run(f, func(t *testing.T) {
			resp := httpGetResp(t, baseURL+f)
			assert.Equal(t, 200, resp.StatusCode)
			resp.Body.Close()
		})
	}
}

// ---------- Accessibility ----------

func TestSemanticHTML(t *testing.T) {
	t.Parallel()
	t.Run("article has exactly one h1", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/go/anemic-stack-traces/")
		count, err := page.Locator("h1").Count()
		require.NoError(t, err)
		assert.Equal(t, 1, count)
	})

	t.Run("headings follow hierarchy", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/go/configure-options/")
		levels, err := page.Locator("h1, h2, h3, h4, h5, h6").EvaluateAll(
			`els => els.map(e => parseInt(e.tagName[1]))`,
		)
		require.NoError(t, err)
		nums := toFloat64Slice(levels)
		for i := 1; i < len(nums); i++ {
			assert.LessOrEqual(t, nums[i]-nums[i-1], float64(1),
				"heading jump from h%.0f to h%.0f", nums[i-1], nums[i])
		}
	})

	t.Run("theme toggle has aria-label", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		label, err := page.Locator("[data-theme-flip]").GetAttribute("aria-label")
		require.NoError(t, err)
		assert.Equal(t, "Dark theme", label, "aria-pressed reads as dark theme on/off")

		mobile := newMobilePage(t)
		goto_(t, mobile, "/")
		label, err = themeButton(t, mobile, "dark").GetAttribute("aria-label")
		require.NoError(t, err)
		assert.Equal(t, "Use dark theme", label)
	})

	t.Run("time elements have datetime", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		times := page.Locator("time")
		count, err := times.Count()
		require.NoError(t, err)
		assert.Greater(t, count, 0)
		for i := range min(count, 10) {
			dt, err := times.Nth(i).GetAttribute("datetime")
			require.NoError(t, err)
			assert.Regexp(t, `^\d{4}-\d{2}-\d{2}`, dt, "time[%d] bad datetime", i)
		}
	})

	t.Run("keyboard: theme toggle accessible", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		require.NoError(t, page.Locator("[data-theme-flip]").Focus())
		require.NoError(t, page.Keyboard().Press("Enter"))
		theme, err := page.Locator("html").GetAttribute("data-theme")
		require.NoError(t, err)
		assert.Equal(t, "dark", theme)
	})

	t.Run("skip link targets main", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		mainID, err := page.Locator("main").GetAttribute("id")
		require.NoError(t, err)
		assert.Equal(t, "main", mainID)
		skipHref, err := page.Locator("a.skip-link").GetAttribute("href")
		require.NoError(t, err)
		assert.Equal(t, "#main", skipHref)
	})
}

// ---------- Responsive Layout ----------

func TestDesktopLayout(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	t.Run("homepage is a single centered feed column", func(t *testing.T) {
		// the redesigned landing is one column of writings (the bio lives on
		// /about); there is no home sidebar
		feed := page.Locator(".recent-writing")
		visible, err := feed.IsVisible()
		require.NoError(t, err)
		assert.True(t, visible, "home feed column should render")

		asideCount, err := page.Locator("main aside").Count()
		require.NoError(t, err)
		assert.Equal(t, 0, asideCount, "home should have no sidebar")

		mw, err := page.Locator(".content-column.home").Evaluate(
			`el => getComputedStyle(el).maxWidth`, nil)
		require.NoError(t, err)
		assert.Equal(t, "760px", mw, "home column shares the 760px reading width")
	})

	t.Run("body max-width 1150px", func(t *testing.T) {
		mw, err := page.Locator("body").Evaluate(
			`el => getComputedStyle(el).maxWidth`, nil,
		)
		require.NoError(t, err)
		assert.Equal(t, "1150px", mw)
	})
}

func TestMobileLayout(t *testing.T) {
	t.Parallel()
	page := newMobilePage(t)
	goto_(t, page, "/")

	t.Run("home feed has no sidebar on mobile", func(t *testing.T) {
		asideCount, err := page.Locator("main aside").Count()
		require.NoError(t, err)
		assert.Equal(t, 0, asideCount, "home feed is single-column on mobile")
	})

	t.Run("feed column uses most of the mobile width", func(t *testing.T) {
		// With the mobile grid frame dropped, content runs to the uniform 18px
		// side gutter. At 390px that's ~88% of the viewport (a bit
		// less under the headless scrollbar gutter); still the bulk of the width.
		ratio, err := page.Evaluate(`() => {
			const f = document.querySelector(".recent-writing").getBoundingClientRect().width;
			return f / window.innerWidth;
		}`)
		require.NoError(t, err)
		assert.Greater(t, ratio.(float64), 0.83,
			"feed should use most of the mobile viewport width")
	})

	t.Run("mobile side gutter is 18px", func(t *testing.T) {
		// The decorative grid frame is dropped on mobile, so --rail carries the
		// whole side gutter (18px); body padding is just safe-area.
		rail, err := page.Locator("main").Evaluate(
			`el => parseFloat(getComputedStyle(el).paddingLeft)`, nil,
		)
		require.NoError(t, err)
		assert.InDelta(t, float64(18), toFloat(rail), 0.5,
			"mobile gutter should use the 18px rail")
	})
}

func TestPrintStyles(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/go/anemic-stack-traces/")
	require.NoError(t, page.EmulateMedia(playwright.PageEmulateMediaOptions{
		Media: playwright.MediaPrint,
	}))

	for _, sel := range []string{".site-header", ".site-footer", ".command-palette", ".breadcrumbs", ".skip-link"} {
		t.Run(sel+" hidden in print", func(t *testing.T) {
			// Use page.Evaluate because locator.Evaluate auto-waits for visibility,
			// which times out on display:none elements.
			display, err := page.Evaluate(
				`sel => getComputedStyle(document.querySelector(sel)).display`, sel,
			)
			require.NoError(t, err)
			assert.Equal(t, "none", display, "%s should be display:none in print", sel)
		})
	}
}

// ---------- Performance ----------

func TestFontLoading(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	t.Run("Geist fonts preloaded", func(t *testing.T) {
		hrefs, err := page.Locator(`link[rel="preload"][as="font"]`).EvaluateAll(
			`els => els.map(e => e.getAttribute("href"))`,
		)
		require.NoError(t, err)
		hrefList := toStringSlice(hrefs)
		assert.True(t, slices.ContainsFunc(hrefList, func(s string) bool { return strings.Contains(s, "geist-latin") }), "missing geist-latin preload")
		assert.True(t, slices.ContainsFunc(hrefList, func(s string) bool { return strings.Contains(s, "geist-mono-latin") }), "missing geist-mono preload")
	})

	t.Run("font preloads have crossorigin", func(t *testing.T) {
		preloads := page.Locator(`link[rel="preload"][as="font"]`)
		count, err := preloads.Count()
		require.NoError(t, err)
		for i := range count {
			co, err := preloads.Nth(i).GetAttribute("crossorigin")
			require.NoError(t, err)
			assert.Equal(t, "anonymous", co)
		}
	})

	t.Run("font files served", func(t *testing.T) {
		for _, f := range []string{"/fonts/geist-latin.woff2", "/fonts/geist-mono-latin.woff2"} {
			resp := httpGetResp(t, baseURL+f)
			assert.Equal(t, 200, resp.StatusCode, "%s not served", f)
			resp.Body.Close()
		}
	})
}

func TestAssetOptimization(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	t.Run("CSS is fingerprinted", func(t *testing.T) {
		href, err := page.Locator(`link[rel="stylesheet"]`).First().GetAttribute("href")
		require.NoError(t, err)
		assert.Regexp(t, `style\.min\.\w+\.css`, href)
	})

	t.Run("CSS file is served", func(t *testing.T) {
		href, err := page.Locator(`link[rel="stylesheet"]`).First().GetAttribute("href")
		require.NoError(t, err)
		resp := httpGetResp(t, baseURL+href)
		assert.Equal(t, 200, resp.StatusCode)
		resp.Body.Close()
	})

	t.Run("HTML is minified", func(t *testing.T) {
		body := httpGet(t, baseURL+"/")
		assert.Regexp(t, `^<!doctype html>`, strings.TrimSpace(body))
	})
}

func TestPreconnectHints(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")
	hrefs, err := page.Locator(`link[rel="preconnect"]`).EvaluateAll(
		`els => els.map(e => e.getAttribute("href"))`,
	)
	require.NoError(t, err)
	hrefList := toStringSlice(hrefs)
	assert.NotContains(t, hrefList, "https://blob.rednafi.com",
		"lazy article images should not make every page preconnect to the image host")
	assert.NotContains(t, hrefList, "https://cdn.jsdelivr.net")

	mermaidPage := newPage(t)
	goto_(t, mermaidPage, "/system/tap-compare-testing/")
	mermaidHrefs, err := mermaidPage.Locator(`link[rel="preconnect"]`).EvaluateAll(
		`els => els.map(e => e.getAttribute("href"))`,
	)
	require.NoError(t, err)
	assert.NotContains(t, toStringSlice(mermaidHrefs), "https://cdn.jsdelivr.net",
		"lazy Mermaid loading should not preconnect before a diagram enters the viewport")
}

func TestPageLoadPerformance(t *testing.T) {
	t.Parallel()
	t.Run("no render-blocking scripts in head", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		count, err := page.Locator(`head script[src]:not([defer]):not([async])`).Count()
		require.NoError(t, err)
		assert.Equal(t, 0, count)
	})

	t.Run("heavy optional scripts stay off the initial homepage path", func(t *testing.T) {
		page := newPage(t)
		goto_(t, page, "/")
		resources, err := page.Evaluate(`() =>
			performance.getEntriesByType("resource").map(entry => entry.name)`)
		require.NoError(t, err)
		names := strings.Join(toStringSlice(resources), "\n")
		for _, fragment := range []string{
			"/js/copy-code.min.",
			"/js/mermaid.min.",
			"/pagefind/",
		} {
			assert.NotContains(t, names, fragment)
		}
	})
}

func TestReducedMotion(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	require.NoError(t, page.EmulateMedia(playwright.PageEmulateMediaOptions{
		ReducedMotion: playwright.ReducedMotionReduce,
	}))
	goto_(t, page, "/")
	sb, err := page.Evaluate(`() => getComputedStyle(document.documentElement).scrollBehavior`)
	require.NoError(t, err)
	assert.Equal(t, "auto", sb)
}

// ---------- Navigation (footer/header links resolve) ----------

func TestFooterLinksResolve(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")
	hrefs, err := page.Locator(".site-footer a").EvaluateAll(
		`els => els.map(e => e.getAttribute("href"))`,
	)
	require.NoError(t, err)
	for _, h := range toStringSlice(hrefs) {
		resp := httpGetResp(t, baseURL+h)
		assert.Equal(t, 200, resp.StatusCode, "%s returned %d", h, resp.StatusCode)
		resp.Body.Close()
	}
}

func TestHeaderMenuLinksResolve(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")
	hrefs, err := page.Locator("#site-menu a").EvaluateAll(
		`els => els.map(e => e.getAttribute("href")).filter(h => h && h.startsWith("/"))`,
	)
	require.NoError(t, err)
	require.NotEmpty(t, toStringSlice(hrefs), "header menu should contain local links")
	for _, h := range toStringSlice(hrefs) {
		resp := httpGetResp(t, baseURL+h)
		assert.Equal(t, 200, resp.StatusCode, "%s returned %d", h, resp.StatusCode)
		resp.Body.Close()
	}
}

func TestHeaderMenuUsesExplicitToggle(t *testing.T) {
	t.Parallel()
	page := newSizedPage(t, 834, 1112) // the menu button only exists below 1024px
	goto_(t, page, "/")

	expanded := func() string {
		v, err := page.Locator("[data-nav-toggle]").GetAttribute("aria-expanded")
		require.NoError(t, err)
		return v
	}

	require.NoError(t, page.Locator("[data-nav]").DispatchEvent("mouseenter", nil))
	require.Equal(t, "false", expanded(), "pointer hover should not open navigation unexpectedly")

	require.NoError(t, page.Locator("[data-nav-toggle]").Click())
	require.Equal(t, "true", expanded(), "the explicit menu button should open navigation")

	require.NoError(t, page.Locator("main").Click(playwright.LocatorClickOptions{
		Position: &playwright.Position{X: 4, Y: 4},
	}))
	assert.Eventually(t, func() bool {
		value, err := page.Locator("[data-nav-toggle]").GetAttribute("aria-expanded")
		return err == nil && value == "false"
	}, time.Second, 20*time.Millisecond, "an outside click should close navigation")
}

func TestHeaderMenuDoesNotHideFocusedControls(t *testing.T) {
	t.Parallel()
	page := newSizedPage(t, 834, 1112) // the menu button only exists below 1024px
	goto_(t, page, "/")

	toggle := page.Locator("[data-nav-toggle]")
	require.NoError(t, toggle.Focus())
	require.NoError(t, page.Keyboard().Press("Enter"))
	link := page.Locator("#site-menu a").First()
	require.NoError(t, link.Focus())
	require.NoError(t, page.Locator(".site-header").DispatchEvent("mouseleave", nil))
	time.Sleep(300 * time.Millisecond)

	expanded, err := toggle.GetAttribute("aria-expanded")
	require.NoError(t, err)
	assert.Equal(t, "true", expanded,
		"pointer movement must not hide a menu control that still owns keyboard focus")
	visible, err := link.IsVisible()
	require.NoError(t, err)
	assert.True(t, visible)

	require.NoError(t, page.Keyboard().Press("Escape"))
}

func TestHeaderMenuResponsiveSurface(t *testing.T) {
	t.Parallel()

	for _, viewport := range []playwright.Size{
		{Width: 320, Height: 568},
		{Width: 390, Height: 844},
		{Width: 768, Height: 1024},
		{Width: 1023, Height: 800},
	} {
		t.Run(fmt.Sprintf("%dx%d", viewport.Width, viewport.Height), func(t *testing.T) {
			ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{Viewport: &viewport})
			require.NoError(t, err)
			t.Cleanup(func() { ctx.Close() })
			page, err := ctx.NewPage()
			require.NoError(t, err)
			goto_(t, page, "/")
			require.NoError(t, page.Locator("[data-nav-toggle]").Click())

			menu := page.Locator("[data-nav-menu]")
			box, err := menu.BoundingBox()
			require.NoError(t, err)
			require.NotNil(t, box)
			assert.GreaterOrEqual(t, box.X, float64(0))
			assert.LessOrEqual(t, box.X+box.Width, float64(viewport.Width))
			assert.LessOrEqual(t, box.Y+box.Height, float64(viewport.Height))
			assert.Zero(t, locatorCount(t, menu.Locator("small")),
				"the label-only menu should not add page descriptions")
			assert.Equal(t, "Theme",
				locatorText(t, menu.Locator(".site-menu__theme .site-menu__label")))
			switcherVisible, err := menu.Locator(".theme-switcher").IsVisible()
			require.NoError(t, err)
			assert.True(t, switcherVisible, "the menu carries the theme switcher below desktop")

			minHeight, err := menu.Locator("nav a").First().Evaluate(
				`el => parseFloat(getComputedStyle(el).minHeight)`, nil,
			)
			require.NoError(t, err)
			height := toFloat(minHeight)
			if viewport.Width <= 640 {
				assert.GreaterOrEqual(t, height, float64(44))
			} else {
				assert.GreaterOrEqual(t, height, float64(40))
			}

			fits, err := page.Evaluate(`() => document.documentElement.scrollWidth <= innerWidth`)
			require.NoError(t, err)
			assert.Equal(t, true, fits)
		})
	}
}

// ---------- Helpers ----------

func httpGet(t *testing.T, url string) string {
	t.Helper()
	resp := httpGetResp(t, url)
	defer resp.Body.Close()
	require.Equal(t, 200, resp.StatusCode)
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return string(b)
}

func httpGetResp(t *testing.T, url string) *http.Response {
	t.Helper()
	resp, err := http.Get(url)
	require.NoError(t, err)
	return resp
}

func toStringSlice(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, len(arr))
	for i, item := range arr {
		s, _ := item.(string)
		out[i] = s
	}
	return out
}

func toFloat64Slice(v any) []float64 {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]float64, len(arr))
	for i, item := range arr {
		out[i] = toFloat(item)
	}
	return out
}

// toFloat coerces a JS number returned by page.Evaluate into a float64.
// Playwright-go decodes whole numbers as int and fractional ones as float64,
// so a plain .(float64) assertion panics on integers like clientWidth.
func toFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return 0
	}
}

// findArticle discovers an article URL from a given section by checking the
// archive page. Returns a local path like "/go/some-article/". This avoids
// hardcoding slugs that may be renamed or deleted.
func findArticle(t *testing.T, section string) string {
	t.Helper()
	body := httpGet(t, baseURL+"/sitemap.xml")
	prefix := "https://rednafi.com/" + section + "/"
	for part := range strings.SplitSeq(body, "<loc>") {
		loc, _, found := strings.Cut(part, "</loc>")
		if !found {
			continue
		}
		loc = strings.TrimSpace(loc)
		if strings.HasPrefix(loc, prefix) && loc != prefix {
			return strings.Replace(loc, "https://rednafi.com", "", 1)
		}
	}
	t.Fatalf("no article found in section %s", section)
	return ""
}

// requirePage verifies a path returns 200, skipping the test if not.
// Use this with hardcoded article paths so tests degrade gracefully
// when content is renamed or deleted.
func requirePage(t *testing.T, path string) {
	t.Helper()
	resp := httpGetResp(t, baseURL+path)
	resp.Body.Close()
	if resp.StatusCode == 404 {
		t.Skipf("page %s no longer exists, skipping", path)
	}
}

// resolveURL converts Hugo's absolute URLs (https://rednafi.com/...) to local server URLs.
func resolveURL(href string) string {
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") {
		// Replace the production domain with our local test server
		href = strings.Replace(href, "https://rednafi.com", baseURL, 1)
		href = strings.Replace(href, "http://rednafi.com", baseURL, 1)
		return href
	}
	if strings.HasPrefix(href, "/") {
		return baseURL + href
	}
	return baseURL + "/" + href
}
