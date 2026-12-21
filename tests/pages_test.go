package site_test

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// pageCheck is one static check over built pages; a nil error passes.
type pageCheck struct {
	name  string
	check func(*builtPage) error
}

func runChecks(t *testing.T, pages []*builtPage, checks []pageCheck) {
	t.Helper()
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) { forEach(t, pages, c.check) })
	}
}

// elementCheck is a per-element check: bad returns the offending value or "".
type elementCheck struct {
	name string
	bad  func(p *builtPage, n *html.Node) string
}

// runElementChecks runs each check on every element of every page and lists
// the offending values per page.
func runElementChecks(t *testing.T, pages []*builtPage, checks []elementCheck) {
	t.Helper()
	var rows []pageCheck
	for _, c := range checks {
		rows = append(rows, pageCheck{c.name, func(p *builtPage) error {
			var bad []string
			for _, n := range findAll(p.doc, is("")) {
				if v := c.bad(p, n); v != "" {
					bad = append(bad, v)
				}
			}
			return errorIf(len(bad) > 0, "%q", bad)
		}})
	}
	runChecks(t, pages, rows)
}

// refs returns the URLs an element references: href, src and srcset.
func refs(n *html.Node) []string {
	out := slices.DeleteFunc([]string{attr(n, "href"), attr(n, "src")}, func(s string) bool { return s == "" })
	for c := range strings.SplitSeq(attr(n, "srcset"), ",") {
		if f := strings.Fields(c); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}

func TestLinks(t *testing.T) {
	ids := map[string]bool{} // "path#id" for every id on every page
	for _, p := range allPages(t) {
		for _, n := range findAll(p.doc, func(n *html.Node) bool { return attr(n, "id") != "" }) {
			ids[p.path+"#"+attr(n, "id")] = true
		}
	}
	runElementChecks(t, builtPages(t), []elementCheck{
		{"internal references resolve", func(p *builtPage, n *html.Node) string {
			for _, ref := range refs(n) {
				if _, _, ok := resolve(p.path, ref); ok && !builtTarget(p.path, ref) {
					return ref
				}
			}
			return ""
		}},
		{"fragments match an id on the target", func(p *builtPage, n *html.Node) string {
			file, frag, ok := resolve(p.path, attr(n, "href"))
			if n.Data == "a" && ok && frag != "" && path.Ext(file) == ".html" && publicExists(file) && !ids[urlPath(file)+"#"+frag] {
				return attr(n, "href")
			}
			return ""
		}},
		{"links are relative to the serving origin", func(p *builtPage, n *html.Node) string {
			return offending(n.Data == "a" && strings.HasPrefix(attr(n, "href"), siteURL), attr(n, "href"))
		}},
		{"only external links open a new tab, without the opener", func(p *builtPage, n *html.Node) string {
			href, rel := attr(n, "href"), strings.Fields(attr(n, "rel"))
			_, _, internal := resolve(p.path, href)
			external := strings.HasPrefix(href, "http") && !internal
			safe := attr(n, "target") == "_blank" && slices.Contains(rel, "noopener") && slices.Contains(rel, "noreferrer")
			return offending(n.Data == "a" && (external && !safe || internal && attr(n, "target") == "_blank"), href)
		}},
		{"no http subresources", func(p *builtPage, n *html.Node) string {
			ref := attr(n, "src") + attr(n, "href")
			return offending(n.Data != "a" && strings.HasPrefix(ref, "http:"), ref)
		}},
	})
}

func TestHead(t *testing.T) {
	publication := strings.TrimSpace(string(readPublic(t, ".well-known/site.standard.publication")))
	runChecks(t, builtPages(t), []pageCheck{
		{"language, charset and viewport", func(p *builtPage) error {
			lang, viewport := attr(first(p.doc, is("html")), "lang"), meta(p.doc, "viewport")
			var charsets []string
			for _, n := range findAll(p.doc, func(n *html.Node) bool { return attr(n, "charset") != "" }) {
				charsets = append(charsets, attr(n, "charset"))
			}
			return errorIf(lang != "en" || len(charsets) != 1 || !strings.EqualFold(charsets[0], "utf-8") ||
				!strings.Contains(viewport, "width=device-width"),
				"lang %q, charsets %q, viewport %q; want en, one utf-8 and width=device-width", lang, charsets, viewport)
		}},
		{"title, description and canonical", func(p *builtPage) error {
			c := canonical(p.doc)
			switch {
			case title(p.doc) == "" || meta(p.doc, "description") == "":
				return fmt.Errorf("title %q, description %q; want both set", title(p.doc), meta(p.doc, "description"))
			case !strings.HasPrefix(c, siteURL+"/") || !builtTarget(p.path, c):
				return fmt.Errorf("canonical %q is not a built page on %s", c, siteURL)
			}
			return errorIf(meta(p.doc, "og:url") != c, "og:url %q, want the canonical", meta(p.doc, "og:url"))
		}},
		{"social card", func(p *builtPage) error {
			for _, key := range []string{"og:title", "og:description", "og:image:width", "og:image:height", "twitter:card"} {
				if meta(p.doc, key) == "" {
					return fmt.Errorf("no %s", key)
				}
			}
			return errorIf(!strings.HasPrefix(meta(p.doc, "og:image"), "https://"), "og:image %q is not absolute https", meta(p.doc, "og:image"))
		}},
		{"feed and publication discovery", func(p *builtPage) error {
			want := []string{publication}
			if p.path == "/404.html" {
				want = nil // head.html leaves the publication off the 404 page by design
			}
			if got := links(p.doc, "site.standard.publication"); !slices.Equal(got, want) {
				return fmt.Errorf("publication links %q, want %q", got, want)
			}
			return errorIf(!slices.ContainsFunc(findAll(p.doc, is("link")), func(n *html.Node) bool {
				return attr(n, "rel") == "alternate" && attr(n, "type") == "application/rss+xml"
			}), "no RSS autodiscovery link")
		}},
		{"head does not block rendering", func(p *builtPage) error {
			head := first(p.doc, is("head"))
			if head == nil {
				return fmt.Errorf("no head")
			}
			for _, n := range findAll(head, is("")) {
				if n.Data == "script" && attr(n, "src") != "" && !hasAttr(n, "defer") && !hasAttr(n, "async") && attr(n, "type") != "module" ||
					n.Data == "link" && attr(n, "as") == "font" && !hasAttr(n, "crossorigin") {
					return fmt.Errorf("blocking script or font preload without crossorigin: %s", attr(n, "src")+attr(n, "href"))
				}
			}
			return nil
		}},
		{"articles carry a publish time", func(p *builtPage) error {
			if meta(p.doc, "og:type") != "article" {
				return nil
			}
			_, err := time.Parse(time.RFC3339, meta(p.doc, "article:published_time"))
			return err
		}},
	})

	home := pageAt(t, "/")
	for _, key := range []string{"google-site-verification", "yandex-verification", "naver-site-verification"} {
		if meta(home.doc, key) == "" {
			t.Errorf("home has no %s", key)
		}
	}
	var scripts strings.Builder
	for _, s := range findAll(home.doc, is("script")) {
		scripts.WriteString(text(s))
	}
	for _, want := range []string{"googletagmanager.com/gtag/js", "doNotTrack"} {
		if !strings.Contains(scripts.String(), want) {
			t.Errorf("home scripts lack %q; analytics or its Do Not Track check is gone", want)
		}
	}
}

func indexable(p *builtPage) bool { return meta(p.doc, "robots") == "index, follow" }

func TestTitles(t *testing.T) {
	// Paginated pages need their own titles too; a tag term may share its
	// section's title, and tag pages are noindex.
	byTitle := map[string][]string{}
	for _, p := range builtPages(t) {
		if !strings.HasPrefix(p.path, "/tags/") {
			byTitle[title(p.doc)] = append(byTitle[title(p.doc)], p.path)
		}
	}
	for s, paths := range byTitle {
		if len(paths) > 1 {
			t.Errorf("title %q is shared by %v", s, paths)
		}
	}
	forEach(t, slices.DeleteFunc(builtPages(t), func(p *builtPage) bool { return !indexable(p) }), func(p *builtPage) error {
		n := utf8.RuneCountInString(title(p.doc))
		return errorIf(n > 60 && utf8.RuneCountInString(meta(p.doc, "og:title")) <= 60,
			"<title> %q is %d characters; drop the site suffix", title(p.doc), n)
	})
}

var unrenderedMarkup = regexp.MustCompile(`\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]|\{\{[<%]`)

func TestPageStructure(t *testing.T) {
	runChecks(t, builtPages(t), []pageCheck{
		{"one h1", func(p *builtPage) error {
			n := len(findAll(p.doc, is("h1")))
			return errorIf(n != 1, "%d h1 elements, want 1", n)
		}},
		{"unique ids", func(p *builtPage) error {
			seen := map[string]bool{}
			for _, n := range findAll(p.doc, func(n *html.Node) bool { return attr(n, "id") != "" }) {
				if seen[attr(n, "id")] {
					return fmt.Errorf("duplicate id %q", attr(n, "id"))
				}
				seen[attr(n, "id")] = true
			}
			return nil
		}},
		{"heading levels never skip", func(p *builtPage) error {
			main := first(p.doc, is("main"))
			if main == nil {
				return fmt.Errorf("no main")
			}
			prev := 1
			for _, h := range findAll(main, isHeading) {
				level := int(h.Data[1] - '0')
				if level > prev+1 {
					return fmt.Errorf("h%d %q follows h%d", level, text(h), prev)
				}
				prev = level
			}
			return nil
		}},
		{"no unrendered markup", func(p *builtPage) error {
			for _, n := range findAll(p.doc, func(n *html.Node) bool { return n.Type == html.TextNode }) {
				if m := unrenderedMarkup.FindString(n.Data); m != "" && !insideAny(n, "pre", "code", "script", "style", "template", "title") {
					return fmt.Errorf("unrendered %q in %q", m, strings.TrimSpace(n.Data))
				}
			}
			return nil
		}},
	})
	runElementChecks(t, builtPages(t), []elementCheck{
		{"links and buttons have names", func(p *builtPage, n *html.Node) string {
			// Template content is inert until a script clones and labels it.
			named := strings.TrimSpace(attr(n, "aria-label")+attr(n, "aria-labelledby")+attr(n, "title")+text(n)) != "" ||
				slices.ContainsFunc(findAll(n, is("img")), func(img *html.Node) bool { return attr(img, "alt") != "" })
			return offending((n.Data == "a" && hasAttr(n, "href") || n.Data == "button") && !named && !insideAny(n, "template"),
				n.Data+" "+attr(n, "href")+attr(n, "class"))
		}},
	})
}

func isHeading(n *html.Node) bool {
	return n.Type == html.ElementNode && len(n.Data) == 2 && n.Data[0] == 'h' && n.Data[1] >= '1' && n.Data[1] <= '6'
}

func TestImages(t *testing.T) {
	runElementChecks(t, builtPages(t), []elementCheck{
		{"main images have alt text and a size", func(p *builtPage, n *html.Node) string {
			return offending(n.Data == "img" && insideAny(n, "main") &&
				(!hasAttr(n, "alt") || attr(n, "width") == "" || attr(n, "height") == ""), attr(n, "src"))
		}},
		{"external images send no referrer", func(p *builtPage, n *html.Node) string {
			_, _, internal := resolve(p.path, attr(n, "src"))
			return offending(n.Data == "img" && !internal && !strings.HasPrefix(attr(n, "src"), "data:") &&
				attr(n, "referrerpolicy") != "no-referrer", attr(n, "src"))
		}},
	})
}

func TestListOrdering(t *testing.T) {
	newestFirst := func(what string, got []string) {
		t.Helper()
		if len(got) == 0 || !slices.IsSortedFunc(got, func(a, b string) int { return strings.Compare(b, a) }) {
			t.Errorf("%s not newest first: %v", what, got)
		}
	}
	datetimes := func(n *html.Node) []string {
		var out []string
		for _, tm := range findAll(n, is("time")) {
			out = append(out, attr(tm, "datetime"))
		}
		return out
	}
	home := first(pageAt(t, "/").doc, is("div", "post-list"))
	if home == nil {
		t.Fatal("home has no post list")
	}
	newestFirst("home posts", datetimes(home))

	archive := pageAt(t, "/archive/")
	var years []string
	for _, y := range findAll(archive.doc, is("section", "archive-year")) {
		year := attr(first(y, is("h2")), "id")
		years = append(years, year)
		dates := datetimes(y)
		newestFirst("archive "+year, dates)
		if slices.ContainsFunc(dates, func(d string) bool { return !strings.HasPrefix(d, year) }) {
			t.Errorf("archive %s holds posts from another year: %v", year, dates)
		}
	}
	newestFirst("archive years", years)
	for _, a := range findAll(archive.doc, is("a", "archive-title")) {
		file, _, ok := resolve("/archive/", attr(a, "href"))
		if !ok || !publicExists(file) || meta(pageAt(t, urlPath(file)).doc, "og:type") != "article" {
			t.Errorf("archive links %s, which is not an article", attr(a, "href"))
		}
	}

	var counts []int
	for _, c := range findAll(pageAt(t, "/tags/").doc, is("span", "tag-count")) {
		count, _, _ := strings.Cut(text(c), " ") // "105 posts"
		n, err := strconv.Atoi(count)
		if err != nil {
			t.Fatalf("/tags/ count %q: %v", text(c), err)
		}
		counts = append(counts, n)
	}
	if len(counts) == 0 || !slices.IsSortedFunc(counts, func(a, b int) int { return b - a }) {
		t.Errorf("/tags/ counts not most-used first: %v", counts)
	}
}

func TestBuildOutput(t *testing.T) {
	if n := len(sitemapURLs(t)); n < 200 {
		t.Errorf("sitemap has %d URLs, want 200+", n)
	}
	if n := len(findAll(pageAt(t, "/archive/").doc, is("li", "archive-row"))); n < 100 {
		t.Errorf("archive has %d rows, want 100+", n)
	}
	files := []string{"index.html", "about/index.html", "archive/index.html", "tags/index.html",
		"index.xml", "sitemap.xml", "robots.txt", "feed/2024/index.html", "feed/2025/index.html",
		".well-known/atproto-did", ".well-known/site.standard.publication"}
	for _, s := range siteSections(t) {
		files = append(files, s+"/index.xml")
		if len(findAll(pageAt(t, "/"+s+"/").doc, is("article", "post"))) == 0 {
			t.Errorf("section /%s/ lists no posts", s)
		}
	}
	for _, f := range files {
		if !publicExists(f) {
			t.Errorf("public/%s was not built", f)
		}
	}
}
