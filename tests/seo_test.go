package site_test

// The SEO guard.
//
// These tests protect the one thing that matters most for search: every page
// that should rank stays indexable and findable, and a search for the author's
// name finds the site. An earlier change marked the archive, tags and other hub
// pages noindex, and Google dropped them for months. These tests exist so that
// cannot happen again.
//
// CI runs every TestSEO* test right after the build and blocks the deploy when
// one fails. Locally, run `make test-seo`. When a test fails, fix the site, not
// the test.

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
	"golang.org/x/net/html"
)

const (
	authorName = "Redowan Delowar"
	brandName  = "Redowan's Reflections"
	handle     = "rednafi"

	// indexRobots is the robots meta of every page. There is no other value.
	indexRobots = "index, follow, max-image-preview:large, max-snippet:-1, " +
		"max-video-preview:-1"

	// wantRobotsTxt is the whole robots.txt. It keeps crawlers off only the
	// snapshot fixture and the 404 page.
	wantRobotsTxt = "User-agent: *\n" +
		"Allow: /\n" +
		"Disallow: /kitchen-sink/\n" +
		"Disallow: /404.html\n" +
		"\n" +
		"Sitemap: " + siteURL + "/sitemap.xml\n"
)

// publishedURLs lists every page and alias URL published by December 2026.
const publishedURLs = "testdata/urls.txt"

// notInSitemap are the only built pages the sitemap leaves out on purpose.
var notInSitemap = []string{"/404.html", "/kitchen-sink/"}

// paginatorPath matches page 2 and later of a list, such as /go/page/2/.
var paginatorPath = regexp.MustCompile(`/page/\d+/$`)

// sectionPath matches a top-level list page and its paginator pages.
var sectionPath = regexp.MustCompile(`^/([a-z]+)/(?:page/\d+/)?$`)

func TestSEOIndexing(t *testing.T) {
	t.Run("every page has the one robots meta", func(t *testing.T) {
		for _, page := range builtPages(t) {
			got := robotsMetas(page.doc)
			want := []string{indexRobots}
			if !slices.Equal(got, want) {
				t.Errorf("%s: robots metas are %q, want %q", page.path, got, want)
			}
		}
	})

	t.Run("no meta tag says noindex", func(t *testing.T) {
		// Any meta name or http-equiv, alias redirects included. Prose is not
		// scanned, so a post may quote the word.
		for _, page := range allPages(t) {
			for _, tag := range findAll(page.doc, is("meta")) {
				content := strings.ToLower(attr(tag, "content"))
				if strings.Contains(content, "noindex") || content == "none" {
					t.Errorf("%s: a meta tag says %q", page.path, content)
				}
			}
			for _, robots := range robotsMetas(page.doc) {
				if blocksIndexing(robots) {
					t.Errorf("%s: a robots meta says %q", page.path, robots)
				}
			}
		}
	})

	t.Run("no headers file can send X-Robots-Tag", func(t *testing.T) {
		if publicExists("_headers") {
			t.Error("public/_headers exists; it can send X-Robots-Tag: noindex")
		}
	})

	t.Run("robots.txt blocks nothing that should rank", func(t *testing.T) {
		got := string(readPublic(t, "robots.txt"))
		if got != wantRobotsTxt {
			t.Errorf("robots.txt is\n%s\nwant\n%s", got, wantRobotsTxt)
		}
	})

	t.Run("the sitemap lists every important page", func(t *testing.T) {
		listed := sitemapPaths(t)
		for _, page := range builtPages(t) {
			if !needsSitemapEntry(page.path) {
				continue
			}
			if !listed[page.path] {
				t.Errorf("%s is not in the sitemap", page.path)
			}
		}
		for _, hub := range hubPages {
			if !listed[hub] {
				t.Errorf("%s is not in the sitemap", hub)
			}
		}
		for _, excluded := range notInSitemap {
			if listed[excluded] {
				t.Errorf("%s is in the sitemap, but it must stay out", excluded)
			}
		}
	})

	t.Run("nothing links or feeds the fixture page", func(t *testing.T) {
		// The fixture exists only for the snapshots; no list or feed may lead to it.
		for _, page := range builtPages(t) {
			if page.path == "/kitchen-sink/" {
				continue
			}
			for _, link := range findAll(page.doc, is("a")) {
				file, _, _ := resolve(page.path, attr(link, "href"))
				if file == "kitchen-sink/index.html" {
					t.Errorf("%s links the fixture page", page.path)
				}
			}
		}
		fixture := pageAt(t, "/kitchen-sink/").doc
		if records := links(fixture, "site.standard.document"); len(records) > 0 {
			t.Errorf("the fixture page is published to Standard.site as %q", records)
		}
		for _, feed := range feeds(t) {
			for _, item := range feed.Channel.Items {
				if strings.Contains(item.Link, "/kitchen-sink/") {
					t.Errorf("%s lists %s", feed.path, item.Link)
				}
			}
		}
	})

	t.Run("every sitemap URL is a built page and its own canonical", func(t *testing.T) {
		for path := range sitemapPaths(t) {
			if !publicExists(strings.TrimPrefix(path, "/") + "index.html") {
				t.Errorf("the sitemap lists %s, which was not built", path)
				continue
			}
			got := canonical(pageAt(t, path).doc)
			want := siteURL + path
			if got != want {
				t.Errorf("%s: canonical is %q, want %q", path, got, want)
			}
		}
	})

	t.Run("every page is its own canonical", func(t *testing.T) {
		// Paginators too: one pointing at page 1 drops pages 2+ from the index.
		for _, page := range builtPages(t) {
			want := siteURL + page.path
			if got := canonical(page.doc); got != want {
				t.Errorf("%s: canonical is %q, want %q", page.path, got, want)
			}
			if got := meta(page.doc, "og:url"); got != want {
				t.Errorf("%s: og:url is %q, want %q", page.path, got, want)
			}
		}
	})

	t.Run("sitemap dates are real", func(t *testing.T) {
		urls := sitemapURLs(t)
		pagesPerDay := map[string]int{}
		for _, entry := range urls {
			if entry.Lastmod == "" {
				// Undated pages, such as /about/, leave lastmod out rather than guess.
				continue
			}
			lastmod, err := time.Parse(time.RFC3339, entry.Lastmod)
			if err != nil {
				t.Errorf("%s: lastmod %q: %v", entry.Loc, entry.Lastmod, err)
				continue
			}
			if lastmod.Year() < 2020 {
				// A bare `date: 2025` in front matter is read as Unix seconds: 1970.
				t.Errorf("%s: lastmod %s is older than the site", entry.Loc, entry.Lastmod)
			}
			pagesPerDay[lastmod.Format(time.DateOnly)]++
		}
		// A bulk commit stamped onto every page is a false freshness signal.
		for day, count := range pagesPerDay {
			if count > len(urls)/4 {
				t.Errorf("%d of %d sitemap URLs claim they changed on %s",
					count, len(urls), day)
			}
		}
	})

	t.Run("every post has a sitemap date", func(t *testing.T) {
		dated := map[string]bool{}
		for _, entry := range sitemapURLs(t) {
			dated[strings.TrimPrefix(entry.Loc, siteURL)] = entry.Lastmod != ""
		}
		for _, page := range builtPages(t) {
			if isPost(page) && !dated[page.path] {
				t.Errorf("%s has no lastmod in the sitemap", page.path)
			}
		}
	})

	t.Run("no two pages share a description", func(t *testing.T) {
		// Paginators too: page 2 must not repeat page 1.
		pagesByDescription := map[string][]string{}
		for _, page := range builtPages(t) {
			if slices.Contains(notInSitemap, page.path) {
				continue // kept out of search by robots.txt
			}
			description := meta(page.doc, "description")
			pagesByDescription[description] = append(pagesByDescription[description],
				page.path)
		}
		for description, paths := range pagesByDescription {
			if len(paths) > 1 {
				slices.Sort(paths)
				t.Errorf("description %q is shared by %s", description, brief(paths))
			}
		}
	})
}

// TestSEOHead checks what ends or overrides the head for a crawler. Google
// ignores every tag after the first element that does not belong in <head>.
func TestSEOHead(t *testing.T) {
	valid := []string{"title", "meta", "link", "script", "style", "base", "template"}
	isCanonical := func(node *html.Node) bool {
		return is("link")(node) && slices.Contains(relTokens(node), "canonical")
	}
	noSnippet := func(node *html.Node) bool { return hasAttr(node, "data-nosnippet") }

	for _, page := range builtPages(t) {
		head := first(page.doc, is("head"))
		for node := range head.ChildNodes() {
			if node.Type == html.ElementNode && !slices.Contains(valid, node.Data) {
				t.Errorf("%s: <%s> ends the head for Google", page.path, node.Data)
			}
		}
		if all, inHead := findAll(page.doc, isCanonical), findAll(head, isCanonical); len(all) != 1 || len(inHead) != 1 {
			t.Errorf("%s: %d canonicals, %d inside <head>, want 1 and 1",
				page.path, len(all), len(inHead))
		}
		if len(robotsMetas(head)) != 1 {
			t.Errorf("%s: want one robots meta inside <head>", page.path)
		}
		if first(page.doc, noSnippet) != nil {
			t.Errorf("%s: data-nosnippet keeps text out of search results", page.path)
		}
	}
}

// TestSEOReachability follows links from the home page as a crawler does. Every
// page must be reachable, and no internal link may tell a crawler to skip it.
func TestSEOReachability(t *testing.T) {
	pages, byPath := builtPages(t), map[string]*builtPage{}
	for _, page := range pages {
		byPath[page.path] = page
	}

	seen, queue := map[string]bool{"/": true}, []string{"/"}
	for len(queue) > 0 {
		from := queue[0]
		queue = queue[1:]
		for _, link := range findAll(byPath[from].doc, is("a")) {
			file, _, internal := resolve(from, attr(link, "href"))
			if !internal || insideAny(link, "template") {
				continue
			}
			unfollowed := func(rel string) bool {
				return slices.Contains([]string{"nofollow", "ugc", "sponsored"}, rel)
			}
			if slices.ContainsFunc(relTokens(link), unfollowed) {
				t.Errorf("%s: internal link %s has rel %q",
					from, attr(link, "href"), attr(link, "rel"))
				continue
			}
			if to := urlPath(file); byPath[to] != nil && !seen[to] {
				seen[to] = true
				queue = append(queue, to)
			}
		}
	}

	for _, page := range pages {
		if !seen[page.path] && !slices.Contains(notInSitemap, page.path) {
			t.Errorf("%s: no crawlable link path from the home page", page.path)
		}
	}
}

// relTokens returns the lowercase rel values of a link.
func relTokens(node *html.Node) []string {
	return strings.Fields(strings.ToLower(attr(node, "rel")))
}

// renderedPage returns what Google indexes after the page's scripts ran: the
// path, the canonicals, the robots metas (crawler names match by prefix) and
// whether <main> has text.
const renderedPage = `crawlers => [
	location.pathname,
	[...document.querySelectorAll('link[rel~="canonical" i]')].map(l => l.href).join(" "),
	[...document.querySelectorAll("meta[name]")]
		.filter(m => crawlers.some(c => m.name.toLowerCase().startsWith(c)))
		.map(m => m.content).join(" | "),
	document.querySelector("main")?.textContent.trim() ? "content" : "empty",
]`

// TestSEORenderedPage reads each kind of page once scripts ran, since Google
// renders pages and obeys a noindex, canonical or redirect from JavaScript.
func TestSEORenderedPage(t *testing.T) {
	paths := append(slices.Clone(hubPages), "/page/2/", "/tags/go/")
	for _, section := range siteSections(t) {
		sectionPath := "/" + section + "/"
		paths = append(paths, sectionPath)
		firstPost := slices.IndexFunc(builtPages(t), func(page *builtPage) bool {
			return isPost(page) && strings.HasPrefix(page.path, sectionPath)
		})
		if firstPost < 0 {
			t.Fatalf("%s has no post", sectionPath)
		}
		paths = append(paths, builtPages(t)[firstPost].path)
	}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			got := evalJSON[[]string](t, open(t, path, view{}), renderedPage, crawlerNames)
			if want := []string{path, siteURL + path, indexRobots, "content"}; !slices.Equal(got, want) {
				t.Errorf("after scripts ran, the page is %q, want %q", got, want)
			}
		})
	}
}

func TestSEOFindability(t *testing.T) {
	t.Run("every post is built", func(t *testing.T) {
		built := 0
		for _, page := range builtPages(t) {
			if isPost(page) {
				built++
			}
		}
		// Counted from content/ on its own, so a post that drops out of the
		// build fails here even when every other check still passes.
		inContent := len(contentPosts(t))
		if built < inContent {
			t.Errorf("%d post pages were built, but content/ holds %d posts",
				built, inContent)
		}
	})

	t.Run("every directory of posts is a configured section", func(t *testing.T) {
		// Read from content/, not hugo.yaml, so a new section left out of the
		// config, and so out of every list and check, fails here.
		entries, err := os.ReadDir(filepath.Join("..", "content"))
		must(t, err)
		sections := siteSections(t)
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() && !slices.Contains(sections, name) && name != linkRoundups {
				t.Errorf("content/%s/ is not in params.mainSections or notesSection", name)
			}
		}
	})

	t.Run("every tag on a post has a page", func(t *testing.T) {
		for _, post := range contentPosts(t) {
			for _, tag := range post.Tags {
				slug := strings.ReplaceAll(strings.ToLower(tag), " ", "-")
				if !publicExists("tags/" + slug + "/index.html") {
					t.Errorf("%s: tag %q has no page at /tags/%s/", post.file, tag, slug)
				}
			}
		}
	})

	t.Run("robots.txt blocks no page that must rank", func(t *testing.T) {
		// The checks of every page cover the rest: robots meta, canonical, title.
		robotsTxt := string(readPublic(t, "robots.txt"))
		for _, path := range mustRankPaths(t) {
			if rule := disallowRule(robotsTxt, path); rule != "" {
				t.Errorf("%s: robots.txt blocks it with Disallow: %s", path, rule)
			}
		}
	})

	t.Run("the home page title is the brand alone", func(t *testing.T) {
		home := pageAt(t, "/")
		if got := title(home.doc); got != brandName {
			t.Errorf("home <title> is %q, want %q", got, brandName)
		}
		if got := meta(home.doc, "og:site_name"); got != brandName {
			t.Errorf("home og:site_name is %q, want %q", got, brandName)
		}
	})

	t.Run("the home schema names the site, the author and the handle", func(t *testing.T) {
		nodes, err := ldNodes(pageAt(t, "/").doc)
		must(t, err)

		website, found := findLD(nodes, "WebSite")
		if !found {
			t.Fatal("the home page has no WebSite schema")
		}
		if website.Name != brandName {
			t.Errorf("WebSite.name is %q, want %q", website.Name, brandName)
		}
		for _, name := range []string{handle, "rednafi.com"} {
			if !slices.Contains(website.AlternateName, name) {
				t.Errorf("WebSite.alternateName %q lacks %q", website.AlternateName, name)
			}
		}
		if slices.Contains(website.AlternateName, authorName) {
			t.Errorf("WebSite.alternateName %q must not list the author %q as a site name",
				website.AlternateName, authorName)
		}

		person, found := findLD(nodes, "Person")
		if !found {
			t.Fatal("the home page has no Person schema")
		}
		if person.Name != authorName {
			t.Errorf("Person.name is %q, want %q", person.Name, authorName)
		}
		if !slices.Contains(person.AlternateName, handle) {
			t.Errorf("Person.alternateName %q lacks %q", person.AlternateName, handle)
		}
		if len(person.SameAs) < 3 {
			t.Errorf("Person.sameAs lists %d profiles, want at least 3", len(person.SameAs))
		}
	})

	t.Run("the About page names the author", func(t *testing.T) {
		about := pageAt(t, "/about/")
		if got := title(about.doc); got != "About" {
			t.Errorf("/about/ <title> is %q, want %q", got, "About")
		}
		if got := text(first(about.doc, is("main"))); !strings.Contains(got, authorName) {
			t.Errorf("the About text does not name %q", authorName)
		}
	})

	t.Run("the home page links to every hub and section", func(t *testing.T) {
		// Google picks sitelinks from the pages the home page links to. A
		// <template>, such as the palette's quick links, is not on the page.
		linked := map[string]bool{}
		for _, link := range findAll(pageAt(t, "/").doc, is("a")) {
			if !insideAny(link, "template") {
				linked[strings.TrimPrefix(attr(link, "href"), siteURL)] = true
			}
		}
		want := slices.Clone(hubPages)
		for _, section := range siteSections(t) {
			want = append(want, "/"+section+"/")
		}
		for _, path := range want {
			if !linked[path] {
				t.Errorf("the home page does not link to %s", path)
			}
		}
	})

	t.Run("the archive links every post and nothing else", func(t *testing.T) {
		// The archive is the one page that links every post for crawlers.
		var linked, posts []string
		for _, link := range findAll(pageAt(t, "/archive/").doc, is("a", "archive-title")) {
			linked = append(linked, attr(link, "href"))
		}
		for _, page := range builtPages(t) {
			if isPost(page) {
				posts = append(posts, page.path)
			}
		}
		slices.Sort(linked)
		if !slices.Equal(linked, posts) {
			t.Errorf("/archive/ links %d posts, want %d; missing %s; not posts %s",
				len(linked), len(posts), brief(missing(posts, linked)),
				brief(missing(linked, posts)))
		}
	})

	t.Run("every section lists posts", func(t *testing.T) {
		for _, section := range siteSections(t) {
			list := pageAt(t, "/"+section+"/")
			if len(findAll(list.doc, is("article", "post"))) == 0 {
				t.Errorf("/%s/ lists no posts", section)
			}
		}
	})

	t.Run("every post credits the author", func(t *testing.T) {
		for _, page := range builtPages(t) {
			if !isPost(page) {
				continue
			}
			nodes, err := ldNodes(page.doc)
			if err != nil {
				t.Errorf("%s: %v", page.path, err)
				continue
			}
			post, _ := findLD(nodes, "BlogPosting")
			if post.Author.Name != authorName {
				t.Errorf("%s: BlogPosting author is %q, want %q",
					page.path, post.Author.Name, authorName)
			}
		}
	})
}

func TestSEOTitles(t *testing.T) {
	t.Run("no two pages share a title", func(t *testing.T) {
		// Paginated and tag pages count too: a tag can share its name with a section.
		pagesByTitle := map[string][]string{}
		for _, page := range builtPages(t) {
			pageTitle := title(page.doc)
			pagesByTitle[pageTitle] = append(pagesByTitle[pageTitle], page.path)
		}
		for pageTitle, paths := range pagesByTitle {
			if len(paths) > 1 {
				t.Errorf("title %q is shared by %s", pageTitle, brief(paths))
			}
		}
	})

	t.Run("every page has a title and a description", func(t *testing.T) {
		for _, page := range builtPages(t) {
			if title(page.doc) == "" {
				t.Errorf("%s: <title> is empty", page.path)
			}
			if meta(page.doc, "description") == "" {
				t.Errorf("%s: meta description is empty", page.path)
			}
		}
	})

	t.Run("long titles drop the site suffix", func(t *testing.T) {
		for _, page := range builtPages(t) {
			pageTitle := title(page.doc)
			length := utf8.RuneCountInString(pageTitle)
			ogLength := utf8.RuneCountInString(meta(page.doc, "og:title"))
			if length > 60 && ogLength <= 60 {
				t.Errorf("%s: <title> %q is %d characters; drop the site suffix",
					page.path, pageTitle, length)
			}
		}
	})
}

func TestSEOStructuredData(t *testing.T) {
	pages := builtPages(t)
	nodesAt := map[string][]ldNode{} // URL path -> JSON-LD nodes
	for _, page := range pages {
		nodes, err := ldNodes(page.doc)
		if err != nil {
			t.Errorf("%s: JSON-LD: %v", page.path, err)
		}
		nodesAt[page.path] = nodes
	}

	t.Run("only the home page is a WebSite", func(t *testing.T) {
		var websites []string
		for _, page := range pages {
			if _, found := findLD(nodesAt[page.path], "WebSite"); found {
				websites = append(websites, page.path)
			}
		}
		if !slices.Equal(websites, []string{"/"}) {
			t.Errorf("WebSite schema is on %s, want only /", brief(websites))
		}
	})

	t.Run("the home ItemList lists the visible posts", func(t *testing.T) {
		itemList, _ := findLD(nodesAt["/"], "ItemList")
		var listed []string
		for _, element := range itemList.ItemListElement {
			listed = append(listed, string(element.Item))
		}
		visible := homePosts(pageAt(t, "/"))
		leading := visible[:min(len(listed), len(visible))]
		if len(listed) == 0 || !slices.Equal(listed, leading) {
			t.Errorf("home ItemList is %v, want the visible posts %v", listed, visible)
		}
	})

	t.Run("the home Person lists the rel=me profiles", func(t *testing.T) {
		person, _ := findLD(nodesAt["/"], "Person")
		profiles := links(pageAt(t, "/").doc, "me")
		if !slices.Equal(person.SameAs, profiles) {
			t.Errorf("Person.sameAs is %q, want the home rel=me links %q",
				person.SameAs, profiles)
		}
	})

	t.Run("the About ProfilePage is about the Person", func(t *testing.T) {
		person, _ := findLD(nodesAt["/about/"], "Person")
		profile, _ := findLD(nodesAt["/about/"], "ProfilePage")
		if person.ID == "" || string(profile.MainEntity) != person.ID {
			t.Errorf("/about/ ProfilePage.mainEntity is %q, want the Person @id %q",
				profile.MainEntity, person.ID)
		}
	})

	t.Run("list pages are collections", func(t *testing.T) {
		for _, page := range pages {
			isList := isSectionList(page.path) || page.path == "/archive/" ||
				strings.HasPrefix(page.path, "/tags/")
			collection, found := findLD(nodesAt[page.path], "CollectionPage")
			if found != isList {
				t.Errorf("%s: has a CollectionPage %t, want %t", page.path, found, isList)
				continue
			}
			if found && collection.URL != canonical(page.doc) {
				t.Errorf("%s: CollectionPage url is %q, want the canonical %q",
					page.path, collection.URL, canonical(page.doc))
			}
		}
	})

	t.Run("sections have a Home crumb", func(t *testing.T) {
		for _, page := range pages {
			if !isSectionList(page.path) {
				continue
			}
			crumbs, _ := findLD(nodesAt[page.path], "BreadcrumbList")
			trail := crumbs.ItemListElement
			if len(trail) != 2 || trail[0].Name != "Home" {
				t.Errorf("%s: BreadcrumbList is %+v, want Home > section", page.path, trail)
			}
		}
	})

	t.Run("posts are complete BlogPostings", func(t *testing.T) {
		siteCover := meta(pageAt(t, "/").doc, "og:image")
		for _, page := range pages {
			if !isPost(page) {
				continue
			}
			post, found := findLD(nodesAt[page.path], "BlogPosting")
			if !found {
				t.Errorf("%s: no BlogPosting", page.path)
				continue
			}
			if post.Headline == "" || post.Author.Name == "" {
				t.Errorf("%s: BlogPosting lacks a headline or author: %+v",
					page.path, post)
			}
			// Posts without their own image omit BlogPosting.image rather than
			// naming the site logo cover.
			switch imgs := post.Image.(type) {
			case string:
				if imgs == siteCover {
					t.Errorf("%s: BlogPosting.image uses the site logo cover: %s", page.path, imgs)
				}
			case []any:
				for _, img := range imgs {
					if s, ok := img.(string); ok && s == siteCover {
						t.Errorf("%s: BlogPosting.image uses the site logo cover: %s", page.path, s)
					}
				}
			}
			if got, want := string(post.MainEntityOfPage), siteURL+page.path; got != want {
				t.Errorf("%s: BlogPosting.mainEntityOfPage is %q, want %q",
					page.path, got, want)
			}
			if _, err := time.Parse(time.RFC3339, post.DatePublished); err != nil {
				t.Errorf("%s: BlogPosting.datePublished: %v", page.path, err)
			}
		}
	})

	t.Run("post breadcrumbs match the visible crumbs", func(t *testing.T) {
		inSitemap := map[string]bool{}
		for _, entry := range sitemapURLs(t) {
			inSitemap[entry.Loc] = true
		}
		for _, page := range pages {
			if !isPost(page) {
				continue
			}
			crumbs, _ := findLD(nodesAt[page.path], "BreadcrumbList")
			trail := crumbs.ItemListElement
			if len(trail) != 3 {
				t.Errorf("%s: BreadcrumbList has %d items, want 3", page.path, len(trail))
				continue
			}
			if section := string(trail[1].Item); !inSitemap[section] {
				t.Errorf("%s: section crumb %s is not in the sitemap", page.path, section)
			}
			names := []string{trail[0].Name, trail[1].Name}
			if shown := visibleCrumbs(page); !slices.Equal(names, shown) {
				t.Errorf("%s: breadcrumb schema is %q, want the visible crumbs %q",
					page.path, names, shown)
			}
			if strings.HasPrefix(page.path, "/ai/") && names[1] != "AI" {
				t.Errorf("%s: section crumb is %q, want AI", page.path, names[1])
			}
		}
	})
}

func TestSEORedirects(t *testing.T) {
	t.Run("aliases redirect to a built page that they canonicalize to", func(t *testing.T) {
		for _, alias := range aliasPages(t) {
			base, _ := url.Parse(siteURL + alias.path) // a built path always parses
			target, err := base.Parse(alias.redirect)
			if err != nil {
				t.Errorf("%s: redirect %q: %v", alias.path, alias.redirect, err)
				continue
			}
			if !builtTarget(alias.path, alias.redirect) {
				t.Errorf("%s: redirect target %q is not a built page",
					alias.path, alias.redirect)
			}
			if got := canonical(alias.doc); got != target.String() {
				t.Errorf("%s: canonical is %q, want the target %q", alias.path, got, target)
			}
		}
	})

	t.Run("every published URL still resolves", func(t *testing.T) {
		// A URL once published may have inbound links; it must keep a page or
		// an alias. Only a human removes a line from the list.
		for line := range strings.SplitSeq(readFile(t, publishedURLs), "\n") {
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if !builtTarget("/", line) {
				t.Errorf("%s was published but no page or alias serves it now", line)
			}
		}
	})

	t.Run("old URLs redirect", func(t *testing.T) {
		for _, tc := range []struct{ from, to string }{
			{"/articles/", "/"},
			{"/go/nil_interface_comparison/", "/go/nil-interface-comparison/"},
		} {
			if got := pageAt(t, tc.from).redirect; got != tc.to {
				t.Errorf("%s redirects to %q, want %q", tc.from, got, tc.to)
			}
		}
	})
}

// TestSEOReadsDirectives covers the parsers the guard relies on, with the
// spellings crawlers and browsers accept.
func TestSEOReadsDirectives(t *testing.T) {
	t.Run("a meta refresh target", func(t *testing.T) {
		for content, want := range map[string]string{
			"0; url=/go/":      "/go/",
			"0;URL='/go/'":     "/go/",
			`0; Url="/go/"`:    "/go/",
			"5":                "",
			"0; url = /about/": "/about/",
		} {
			if got := refreshTarget(content); got != want {
				t.Errorf("refreshTarget(%q) = %q, want %q", content, got, want)
			}
		}
	})

	t.Run("directives that block indexing", func(t *testing.T) {
		for directives, want := range map[string]bool{
			indexRobots:                     false,
			"noindex":                       true,
			"nosnippet, none":               true,
			"NOINDEX, follow":               true,
			"googlebot: noindex":            true,
			"nonesuch, noimageindex":        false,
			"unavailable_after: 2030-01-01": false,
		} {
			if got := blocksIndexing(directives); got != want {
				t.Errorf("blocksIndexing(%q) = %t, want %t", directives, got, want)
			}
		}
	})

	t.Run("crawler names match by prefix", func(t *testing.T) {
		doc, err := html.Parse(strings.NewReader(`<meta name="googlebot-news" ` +
			`content="nosnippet"><meta name="Robots" content="index">` +
			`<meta name="description" content="none">`))
		must(t, err)
		got, want := robotsMetas(doc), []string{"nosnippet", "index"}
		if !slices.Equal(got, want) {
			t.Errorf("robotsMetas = %q, want %q", got, want)
		}
	})
}

// mustRankPaths lists the pages that must rank: the hubs, every writing
// section and every post.
func mustRankPaths(t *testing.T) []string {
	t.Helper()
	paths := slices.Clone(hubPages)
	for _, section := range siteSections(t) {
		paths = append(paths, "/"+section+"/")
	}
	for _, page := range builtPages(t) {
		if isPost(page) {
			paths = append(paths, page.path)
		}
	}
	return paths
}

// needsSitemapEntry reports whether the built page at path must be in the
// sitemap. Tag pages and paginators are indexable but optional there.
func needsSitemapEntry(path string) bool {
	if slices.Contains(notInSitemap, path) {
		return false
	}
	if paginatorPath.MatchString(path) {
		return false
	}
	isTagPage := strings.HasPrefix(path, "/tags/") && path != "/tags/"
	return !isTagPage
}

// sitemapPaths returns the URL paths the sitemap lists, such as "/go/".
func sitemapPaths(t *testing.T) map[string]bool {
	t.Helper()
	paths := map[string]bool{}
	for _, entry := range sitemapURLs(t) {
		paths[strings.TrimPrefix(entry.Loc, siteURL)] = true
	}
	return paths
}

// linkRoundups is the content/ directory of dated link pages, which are not
// posts and so not a writing section.
const linkRoundups = "feed"

// contentPost is a Markdown post in a writing section of content/.
type contentPost struct {
	file string
	Tags []string `yaml:"tags"`
}

// contentPosts reads the front matter of every post in the writing sections
// of content/.
func contentPosts(t *testing.T) []contentPost {
	t.Helper()
	var posts []contentPost
	for _, section := range siteSections(t) {
		dir := filepath.Join("..", "content", section)
		err := filepath.WalkDir(dir, func(file string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			isIndex := strings.HasPrefix(entry.Name(), "_index")
			if entry.IsDir() || filepath.Ext(file) != ".md" || isIndex {
				return nil
			}
			content, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			frontMatter, _, _ := strings.Cut(strings.TrimPrefix(string(content), "---\n"),
				"\n---")
			post := contentPost{file: file}
			if err := yaml.Unmarshal([]byte(frontMatter), &post); err != nil {
				return fmt.Errorf("%s: front matter: %w", file, err)
			}
			posts = append(posts, post)
			return nil
		})
		must(t, err)
	}
	return posts
}

// isSectionList reports whether path is a section list or one of its
// paginator pages. A section is the one top-level list with a feed.
func isSectionList(path string) bool {
	match := sectionPath.FindStringSubmatch(path)
	if match == nil || match[1] == "page" || match[1] == "tags" {
		return false
	}
	return publicExists(match[1] + "/index.xml")
}

// visibleCrumbs returns the link text of the page's breadcrumb trail.
func visibleCrumbs(page *builtPage) []string {
	var crumbs []string
	for _, link := range findAll(page.doc, is("a")) {
		if is("nav", "breadcrumbs")(link.Parent) {
			crumbs = append(crumbs, text(link))
		}
	}
	return crumbs
}
