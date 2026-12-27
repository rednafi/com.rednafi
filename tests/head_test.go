package site_test

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

// coverImage matches the generated social covers, the one image size
// head.html knows.
var coverImage = regexp.MustCompile(
	`^https://blob\.rednafi\.com/.+/cover-[0-9a-f]{12}\.png$`)

func TestHead(t *testing.T) {
	pages := builtPages(t)

	t.Run("every page declares its language, charset and viewport", func(t *testing.T) {
		for _, page := range pages {
			if got := attr(first(page.doc, is("html")), "lang"); got != "en" {
				t.Errorf("%s: <html lang> is %q, want en", page.path, got)
			}
			var charsets []string
			for _, element := range findAll(page.doc, is("")) {
				if charset := attr(element, "charset"); charset != "" {
					charsets = append(charsets, charset)
				}
			}
			if len(charsets) != 1 || !strings.EqualFold(charsets[0], "utf-8") {
				t.Errorf("%s: charsets are %q, want one utf-8", page.path, charsets)
			}
			viewport := meta(page.doc, "viewport")
			if !strings.Contains(viewport, "width=device-width") {
				t.Errorf("%s: viewport is %q, want width=device-width", page.path, viewport)
			}
		}
	})

	t.Run("every page has a social card", func(t *testing.T) {
		for _, page := range pages {
			for _, key := range []string{"og:title", "og:description", "twitter:card"} {
				if meta(page.doc, key) == "" {
					t.Errorf("%s: no %s", page.path, key)
				}
			}
			image := meta(page.doc, "og:image")
			if !strings.HasPrefix(image, "https://") {
				t.Errorf("%s: og:image %q is not absolute https", page.path, image)
			}
			if got := meta(page.doc, "twitter:image"); got != image {
				t.Errorf("%s: twitter:image is %q, want the og:image %q",
					page.path, got, image)
			}
			// Width and height must come as a positive pair when present, and
			// the site cover always declares its 4080x2142 size.
			wRaw, hRaw := meta(page.doc, "og:image:width"), meta(page.doc, "og:image:height")
			if wRaw != "" || hRaw != "" {
				width, errW := strconv.Atoi(wRaw)
				height, errH := strconv.Atoi(hRaw)
				if errW != nil || errH != nil || width <= 0 || height <= 0 {
					t.Errorf("%s: og:image %s has invalid size %q x %q",
						page.path, image, wRaw, hRaw)
				}
			} else if coverImage.MatchString(image) {
				t.Errorf("%s: cover og:image %s lacks width and height", page.path, image)
			}
		}
	})

	t.Run("feed and publication discovery", func(t *testing.T) {
		publication := strings.TrimSpace(
			string(readPublic(t, ".well-known/site.standard.publication")))
		for _, page := range pages {
			want := []string{publication}
			if page.path == "/404.html" {
				want = nil // head.html leaves the publication off the 404 page
			}
			got := links(page.doc, "site.standard.publication")
			if !slices.Equal(got, want) {
				t.Errorf("%s: publication links are %q, want %q", page.path, got, want)
			}
			if !hasRSSLink(page.doc) {
				t.Errorf("%s: no RSS autodiscovery link", page.path)
			}
		}
	})

	t.Run("head does not block rendering", func(t *testing.T) {
		for _, page := range pages {
			head := first(page.doc, is("head"))
			if head == nil {
				t.Errorf("%s: no <head>", page.path)
				continue
			}
			for _, script := range findAll(head, is("script")) {
				if attr(script, "src") != "" && !hasAttr(script, "defer") &&
					!hasAttr(script, "async") && attr(script, "type") != "module" {
					t.Errorf("%s: script %s blocks rendering",
						page.path, attr(script, "src"))
				}
			}
			for _, link := range findAll(head, is("link")) {
				if attr(link, "as") == "font" && !hasAttr(link, "crossorigin") {
					t.Errorf("%s: font preload %s has no crossorigin, so it loads twice",
						page.path, attr(link, "href"))
				}
			}
		}
	})

	t.Run("articles carry a publish time", func(t *testing.T) {
		for _, page := range pages {
			if !isPost(page) {
				continue
			}
			published := meta(page.doc, "article:published_time")
			if _, err := time.Parse(time.RFC3339, published); err != nil {
				t.Errorf("%s: article:published_time: %v", page.path, err)
			}
		}
	})

	t.Run("home has site verification", func(t *testing.T) {
		home := pageAt(t, "/")
		keys := []string{"google-site-verification", "yandex-verification",
			"naver-site-verification"}
		for _, key := range keys {
			if meta(home.doc, key) == "" {
				t.Errorf("home has no %s", key)
			}
		}
	})
}

func hasRSSLink(doc *html.Node) bool {
	for _, link := range findAll(doc, is("link")) {
		if attr(link, "rel") == "alternate" && attr(link, "type") == "application/rss+xml" {
			return true
		}
	}
	return false
}
