package site_test

import (
	"cmp"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
	"gopkg.in/yaml.v3"
)

type sitemapURL struct {
	Loc     string `xml:"loc"`
	Lastmod string `xml:"lastmod"`
}

func sitemapURLs(t *testing.T) []sitemapURL {
	t.Helper()
	var sitemap struct {
		URLs []sitemapURL `xml:"url"`
	}
	if err := xml.Unmarshal(readPublic(t, "sitemap.xml"), &sitemap); err != nil {
		t.Fatalf("parse sitemap.xml: %v", err)
	}
	return sitemap.URLs
}

// siteConfig holds the hugo.yaml params the checks derive expectations from.
type siteConfig struct {
	Params struct {
		MainSections []string `yaml:"mainSections"`
		NotesSection string   `yaml:"notesSection"`
		StandardSite struct {
			PublicationURI string `yaml:"publicationUri"`
		} `yaml:"standardSite"`
	} `yaml:"params"`
}

func loadConfig(t *testing.T) siteConfig {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "hugo.yaml"))
	must(t, err)
	var c siteConfig
	must(t, yaml.Unmarshal(b, &c))
	return c
}

// siteSections lists the writing sections, notes included.
func siteSections(t *testing.T) []string {
	t.Helper()
	c := loadConfig(t)
	return append(slices.Clone(c.Params.MainSections), c.Params.NotesSection)
}

func TestIndexing(t *testing.T) {
	var indexed, listed []string
	for _, p := range builtPages(t) {
		if indexable(p) {
			indexed = append(indexed, siteURL+p.path)
		}
	}
	for _, u := range sitemapURLs(t) {
		listed = append(listed, u.Loc)
		if _, err := time.Parse(time.RFC3339, u.Lastmod); err != nil {
			t.Errorf("sitemap %s: lastmod: %v", u.Loc, err)
		}
	}
	slices.Sort(listed)
	if d := diff(indexed, listed); d != "" {
		t.Errorf("sitemap URLs differ from the index,follow pages:\n%s", d)
	}

	for _, p := range []string{"/", "/about/", "/appearances/", "/go/", "/shards/",
		"/go/anemic-stack-traces/", "/shards/2026/04/dynamo/"} {
		if !indexable(pageAt(t, p)) {
			t.Errorf("%s is not index, follow", p)
		}
	}
	for _, p := range []string{"/archive/", "/tags/", "/tags/go/", "/page/2/", "/go/page/2/",
		"/maxims/", "/blogroll/", "/feed/2025/", "/404.html", "/kitchen-sink/"} {
		if robots := meta(pageAt(t, p).doc, "robots"); !strings.HasPrefix(robots, "noindex") {
			t.Errorf("%s robots is %q, want noindex", p, robots)
		}
	}

	robots := string(readPublic(t, "robots.txt"))
	if !strings.Contains(robots, "User-agent: *") || slices.Contains(strings.Split(robots, "\n"), "Disallow: /") ||
		!strings.Contains(robots, "Sitemap: "+siteURL+"/sitemap.xml") {
		t.Errorf("robots.txt must let every agent crawl and name the sitemap:\n%s", robots)
	}

	// The fixture page exists only for the snapshots; nothing may lead to it.
	runElementChecks(t, builtPages(t), []elementCheck{
		{"nothing links to the fixture page", func(p *builtPage, n *html.Node) string {
			file, _, _ := resolve(p.path, attr(n, "href"))
			return offending(file == "kitchen-sink/index.html" && p.path != "/kitchen-sink/", attr(n, "href"))
		}},
	})
	for _, f := range feeds(t) {
		for _, it := range f.Channel.Items {
			if strings.Contains(it.Link, "/kitchen-sink/") {
				t.Errorf("%s lists %s", f.path, it.Link)
			}
		}
	}
}

// ldNode holds the JSON-LD fields the checks read. Fields a node lacks
// decode to their zero value, so a dropped field fails its check.
type ldNode struct {
	Type             string `json:"@type"`
	ID               string `json:"@id"`
	Headline         string
	DatePublished    string
	Author           struct{ Name string }
	Image            any // a URL on Person, a list of URLs on BlogPosting
	MainEntity       ldRef
	MainEntityOfPage ldRef
	SameAs           []string
	ItemListElement  []struct {
		Name string
		Item ldRef
	}
}

// ldRef is a JSON-LD reference, written as a URL or as a node with a url or @id.
type ldRef string

func (r *ldRef) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*r = ldRef(s)
		return nil
	}
	var node struct {
		ID  string `json:"@id"`
		URL string
	}
	err := json.Unmarshal(b, &node)
	*r = ldRef(cmp.Or(node.URL, node.ID))
	return err
}

// ldNodes returns every JSON-LD node on a page, @graph members flattened.
func ldNodes(doc *html.Node) ([]ldNode, error) {
	var nodes []ldNode
	for _, s := range findAll(doc, is("script")) {
		if attr(s, "type") != "application/ld+json" {
			continue
		}
		var block struct {
			Context string   `json:"@context"`
			Graph   []ldNode `json:"@graph"`
			ldNode
		}
		var raw string
		if s.FirstChild != nil {
			raw = s.FirstChild.Data
		}
		if err := json.Unmarshal([]byte(raw), &block); err != nil {
			return nil, err
		}
		if block.Context != "https://schema.org" {
			return nil, fmt.Errorf("@context is %q", block.Context)
		}
		if block.Graph == nil {
			block.Graph = []ldNode{block.ldNode}
		}
		nodes = append(nodes, block.Graph...)
	}
	return nodes, nil
}

func findLD(nodes []ldNode, typ string) (ldNode, bool) {
	i := slices.IndexFunc(nodes, func(n ldNode) bool { return n.Type == typ })
	if i < 0 {
		return ldNode{}, false
	}
	return nodes[i], true
}

func TestStructuredData(t *testing.T) {
	urls := map[string]bool{}
	for _, u := range sitemapURLs(t) {
		urls[u.Loc] = true
	}
	nodesAt := map[string][]ldNode{}
	var websites []string
	forEach(t, builtPages(t), func(p *builtPage) error {
		nodes, err := ldNodes(p.doc)
		nodesAt[p.path] = nodes
		if _, ok := findLD(nodes, "WebSite"); ok {
			websites = append(websites, p.path)
		}
		return err
	})
	if !slices.Equal(websites, []string{"/"}) {
		t.Errorf("WebSite schema on %v, want only /", websites)
	}

	home := pageAt(t, "/")
	var listed []string
	itemList, _ := findLD(nodesAt["/"], "ItemList")
	for _, e := range itemList.ItemListElement {
		listed = append(listed, string(e.Item))
	}
	if visible := homePosts(home); len(listed) == 0 || !slices.Equal(listed, visible[:min(len(listed), len(visible))]) {
		t.Errorf("home ItemList %v, want the visible posts %v", listed, visible)
	}
	homePerson, _ := findLD(nodesAt["/"], "Person")
	if d := diff(links(home.doc, "me"), homePerson.SameAs); d != "" {
		t.Errorf("Person.sameAs differs from the home rel=me links:\n%s", d)
	}
	person, _ := findLD(nodesAt["/about/"], "Person")
	profile, _ := findLD(nodesAt["/about/"], "ProfilePage")
	if person.ID == "" || string(profile.MainEntity) != person.ID {
		t.Errorf("/about/ ProfilePage.mainEntity is %q, want the Person %q", profile.MainEntity, person.ID)
	}

	forEach(t, builtPages(t), func(p *builtPage) error {
		if meta(p.doc, "og:type") != "article" {
			return nil
		}
		post, ok := findLD(nodesAt[p.path], "BlogPosting")
		switch {
		case !ok:
			return fmt.Errorf("no BlogPosting")
		case post.Headline == "" || post.Author.Name == "" || post.Image == nil || string(post.MainEntityOfPage) != siteURL+p.path:
			return fmt.Errorf("BlogPosting lacks headline, author, image or mainEntityOfPage: %+v", post)
		}
		if _, err := time.Parse(time.RFC3339, post.DatePublished); err != nil {
			return err
		}
		crumbs, _ := findLD(nodesAt[p.path], "BreadcrumbList")
		if len(crumbs.ItemListElement) != 3 {
			return fmt.Errorf("no 3-item BreadcrumbList")
		}
		names := []string{crumbs.ItemListElement[0].Name, crumbs.ItemListElement[1].Name}
		section := string(crumbs.ItemListElement[1].Item)
		var shown []string
		for _, a := range findAll(p.doc, is("a")) {
			if is("nav", "breadcrumbs")(a.Parent) {
				shown = append(shown, text(a))
			}
		}
		switch {
		case !urls[section]:
			return fmt.Errorf("section crumb %s is not in the sitemap", section)
		case !slices.Equal(names, shown):
			return fmt.Errorf("breadcrumb schema %v, want the visible crumbs %v", names, shown)
		case strings.HasPrefix(p.path, "/ai/") && names[1] != "AI":
			return fmt.Errorf("ai section crumb is %q, want AI", names[1])
		}
		return nil
	})
}

func TestRedirects(t *testing.T) {
	forEach(t, aliasPages(t), func(p *builtPage) error {
		base, _ := url.Parse(siteURL + p.path) // a built path always parses
		target, err := base.Parse(p.redirect)
		if err != nil {
			return err
		}
		switch {
		case !strings.HasPrefix(meta(p.doc, "robots"), "noindex"):
			return fmt.Errorf("robots is %q, want noindex", meta(p.doc, "robots"))
		case !builtTarget(p.path, p.redirect):
			return fmt.Errorf("redirect target %q is not a built page", p.redirect)
		}
		return errorIf(canonical(p.doc) != target.String(), "canonical %q, want the target %q", canonical(p.doc), target)
	})
	for from, to := range map[string]string{"/articles/": "/", "/go/nil_interface_comparison/": "/go/nil-interface-comparison/"} {
		if got := pageAt(t, from).redirect; got != to {
			t.Errorf("%s redirects to %q, want %q", from, got, to)
		}
	}
}

var (
	atprotoPathLine = regexp.MustCompile(`(?m)^atprotoPath:\s*(\S+)\s*$`)
	atURILine       = regexp.MustCompile(`(?m)^atUri:\s*"?([^"\s]+)"?\s*$`)
)

func TestStandardSite(t *testing.T) {
	if !publicExists(".nojekyll") {
		t.Error("public/.nojekyll is missing; GitHub Pages would drop .well-known/")
	}
	publication := loadConfig(t).Params.StandardSite.PublicationURI
	did := strings.TrimSpace(string(readPublic(t, ".well-known/atproto-did")))
	if got := strings.TrimSpace(string(readPublic(t, ".well-known/site.standard.publication"))); got != publication {
		t.Errorf("well-known publication is %q, want config's %q", got, publication)
	}
	if !strings.HasPrefix(publication, "at://"+did+"/") {
		t.Errorf("publication %q does not belong to the atproto DID %q", publication, did)
	}

	// Each published post links its own record; nothing else links one.
	want := map[string]string{} // URL path -> document URI from the post's frontmatter
	err := filepath.WalkDir(filepath.Join("..", "content"), func(file string, d fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(file) != ".md" {
			return err
		}
		b, err := os.ReadFile(file)
		if p, uri := atprotoPathLine.FindSubmatch(b), atURILine.FindSubmatch(b); err == nil && p != nil && uri != nil {
			want[string(p[1])] = string(uri[1])
		}
		return err
	})
	must(t, err)
	got := map[string]string{}
	for _, p := range builtPages(t) {
		if hrefs := links(p.doc, "site.standard.document"); len(hrefs) > 0 {
			got[p.path] = strings.Join(hrefs, " ")
		}
	}
	if d := diff(want, got); d != "" {
		t.Errorf("site.standard.document links differ from the frontmatter atUri, by page:\n%s", d)
	}
	for _, uri := range want {
		if !strings.HasPrefix(uri, "at://"+did+"/site.standard.document/") {
			t.Errorf("document %q is not a record of %s", uri, did)
		}
	}
}
