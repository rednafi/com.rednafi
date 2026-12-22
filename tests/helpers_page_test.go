package site_test

// Helpers that read the built site: pages, files, the sitemap, the config
// and the JSON-LD on a page. Browser helpers live in helpers_browser_test.go.

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v4"
	"golang.org/x/net/html"
)

// builtPage is one HTML file in public/, parsed.
type builtPage struct {
	path     string // URL path: "/go/foo/" or "/404.html"
	doc      *html.Node
	redirect string // meta refresh target; set only on alias pages
}

// walkPublic calls visit with the URL path ("/go/index.html") and contents
// of every file in public/ whose name keep accepts.
func walkPublic(keep func(name string) bool,
	visit func(file string, content []byte) error) error {
	walk := func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !keep(entry.Name()) {
			return err
		}
		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return visit(filepath.ToSlash(strings.TrimPrefix(file, publicDir)), content)
	}
	return filepath.WalkDir(publicDir, walk)
}

func isHTMLFile(name string) bool { return path.Ext(name) == ".html" }

// parsePublic parses every HTML file in public/ once, sorted by path.
var parsePublic = sync.OnceValues(func() ([]*builtPage, error) {
	var pages []*builtPage
	err := walkPublic(isHTMLFile, func(file string, content []byte) error {
		doc, err := html.Parse(bytes.NewReader(content))
		if err != nil {
			return fmt.Errorf("parse %s: %w", file, err)
		}
		page := &builtPage{path: strings.TrimSuffix(file, "index.html"), doc: doc}
		for _, tag := range findAll(doc, is("meta")) {
			if strings.EqualFold(attr(tag, "http-equiv"), "refresh") {
				page.redirect = refreshTarget(attr(tag, "content"))
			}
		}
		pages = append(pages, page)
		return nil
	})
	slices.SortFunc(pages, comparePaths)
	return pages, err
})

func comparePaths(a, b *builtPage) int { return strings.Compare(a.path, b.path) }

// refreshURL matches the target of a meta refresh, as in 0; URL='/go/'.
var refreshURL = regexp.MustCompile(`(?i)url\s*=\s*['"]?([^'"]*)`)

// refreshTarget returns the URL a meta refresh content sends the browser to.
func refreshTarget(content string) string {
	if match := refreshURL.FindStringSubmatch(content); match != nil {
		return strings.TrimSpace(match[1])
	}
	return ""
}

// allPages returns every built page, alias redirects included.
func allPages(t *testing.T) []*builtPage {
	t.Helper()
	pages, err := parsePublic()
	if err != nil {
		t.Fatalf("parse public/: %v", err)
	}
	return pages
}

// builtPages returns every page except alias redirects.
func builtPages(t *testing.T) []*builtPage {
	t.Helper()
	var pages []*builtPage
	for _, page := range allPages(t) {
		if page.redirect == "" {
			pages = append(pages, page)
		}
	}
	return pages
}

// aliasPages returns the meta-refresh redirects Hugo writes for aliases.
func aliasPages(t *testing.T) []*builtPage {
	t.Helper()
	var aliases []*builtPage
	for _, page := range allPages(t) {
		if page.redirect != "" {
			aliases = append(aliases, page)
		}
	}
	return aliases
}

// pageAt returns the built page served at the URL path urlPath.
func pageAt(t *testing.T, urlPath string) *builtPage {
	t.Helper()
	pages := allPages(t)
	index, found := slices.BinarySearchFunc(pages, &builtPage{path: urlPath}, comparePaths)
	if !found {
		t.Fatalf("no built page at %s", urlPath)
	}
	return pages[index]
}

// readPublic reads a file from public/ by its slash-separated relative path.
func readPublic(t *testing.T, file string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(publicDir, filepath.FromSlash(file)))
	must(t, err)
	return content
}

// readFile returns the contents of a file that setup needs.
func readFile(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	must(t, err)
	return string(content)
}

func publicExists(file string) bool {
	_, err := os.Stat(filepath.Join(publicDir, filepath.FromSlash(file)))
	return err == nil
}

// brief formats a list for a failure message, cut to its first ten items.
func brief(items []string) string {
	if len(items) <= 10 {
		return fmt.Sprintf("%q", items)
	}
	return fmt.Sprintf("%q and %d more", items[:10], len(items)-10)
}

// missing returns the items of want that got lacks.
func missing(want, got []string) []string {
	var lacking []string
	for _, item := range want {
		if !slices.Contains(got, item) {
			lacking = append(lacking, item)
		}
	}
	return lacking
}

// must stops the test on an error from setup or the browser driver.
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// resolve resolves ref as written on the page at URL path from. For an
// internal ref it returns the file under public/ that serves it (a path
// without an extension is a directory, served by its index.html) and the
// decoded fragment.
func resolve(from, ref string) (file, fragment string, internal bool) {
	base, err := url.Parse(siteURL + from)
	if err != nil {
		return "", "", false
	}
	target, err := base.Parse(strings.TrimSpace(ref))
	if err != nil || target.Scheme != "https" || target.Host != base.Host {
		return "", "", false
	}
	file = strings.TrimPrefix(target.Path, "/")
	if file == "" || strings.HasSuffix(file, "/") {
		file += "index.html"
	} else if path.Ext(file) == "" {
		file += "/index.html"
	}
	return file, target.Fragment, true
}

// isInternal reports whether ref, as written on the page at from, points
// into this site.
func isInternal(from, ref string) bool {
	_, _, internal := resolve(from, ref)
	return internal
}

// builtTarget reports whether ref, as written on the page at from, is an
// internal link to a file that was built.
func builtTarget(from, ref string) bool {
	file, _, internal := resolve(from, ref)
	return internal && publicExists(file)
}

// urlPath turns a file under public/ into the URL path that serves it.
func urlPath(file string) string { return "/" + strings.TrimSuffix(file, "index.html") }

// findAll returns every node under root, root included, that match accepts.
func findAll(root *html.Node, match func(*html.Node) bool) []*html.Node {
	var found []*html.Node
	if match(root) {
		found = append(found, root)
	}
	for node := range root.Descendants() {
		if match(node) {
			found = append(found, node)
		}
	}
	return found
}

// first returns the first node under root that match accepts, or nil.
func first(root *html.Node, match func(*html.Node) bool) *html.Node {
	if found := findAll(root, match); len(found) > 0 {
		return found[0]
	}
	return nil
}

// is matches elements named tag ("" for any) that carry every class.
func is(tag string, classes ...string) func(*html.Node) bool {
	return func(node *html.Node) bool {
		if node.Type != html.ElementNode || (tag != "" && node.Data != tag) {
			return false
		}
		have := strings.Fields(attr(node, "class"))
		for _, class := range classes {
			if !slices.Contains(have, class) {
				return false
			}
		}
		return true
	}
}

// attr returns node's attribute key, or "" when node is nil, so a missing
// element fails its check instead of panicking.
func attr(node *html.Node, key string) string {
	if node == nil {
		return ""
	}
	for _, attribute := range node.Attr {
		if attribute.Key == key {
			return attribute.Val
		}
	}
	return ""
}

func hasAttr(node *html.Node, key string) bool {
	for _, attribute := range node.Attr {
		if attribute.Key == key {
			return true
		}
	}
	return false
}

func hasID(node *html.Node) bool { return attr(node, "id") != "" }

// insideAny reports whether an ancestor of node is one of tags.
func insideAny(node *html.Node, tags ...string) bool {
	for ancestor := node.Parent; ancestor != nil; ancestor = ancestor.Parent {
		if slices.Contains(tags, ancestor.Data) {
			return true
		}
	}
	return false
}

// text returns the text content of node with whitespace runs collapsed.
// It returns "" for a nil node.
func text(node *html.Node) string {
	if node == nil {
		return ""
	}
	var content strings.Builder
	for descendant := range node.Descendants() {
		if descendant.Type == html.TextNode {
			content.WriteString(descendant.Data)
		}
	}
	return strings.Join(strings.Fields(content.String()), " ")
}

func title(doc *html.Node) string { return text(first(doc, is("title"))) }

// meta returns the content of the first meta tag whose name or property is key.
func meta(doc *html.Node, key string) string {
	for _, tag := range findAll(doc, is("meta")) {
		if attr(tag, "name") == key || attr(tag, "property") == key {
			return attr(tag, "content")
		}
	}
	return ""
}

// links returns the href of every <link> whose rel is rel.
func links(doc *html.Node, rel string) []string {
	var hrefs []string
	for _, link := range findAll(doc, is("link")) {
		if attr(link, "rel") == rel {
			hrefs = append(hrefs, attr(link, "href"))
		}
	}
	return hrefs
}

func canonical(doc *html.Node) string { return strings.Join(links(doc, "canonical"), " ") }

func isPost(page *builtPage) bool {
	return meta(page.doc, "og:type") == "article"
}

// homePosts returns the absolute URL of every post the home page lists.
func homePosts(home *builtPage) []string {
	var posts []string
	for _, link := range findAll(home.doc, is("a")) {
		if is("article", "post")(link.Parent) && insideAny(link, "main") {
			posts = append(posts, siteURL+attr(link, "href"))
		}
	}
	return posts
}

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
	var config siteConfig
	must(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join("..", "hugo.yaml"))), &config))
	return config
}

// siteSections lists the writing sections, notes included.
func siteSections(t *testing.T) []string {
	t.Helper()
	params := loadConfig(t).Params
	return append(slices.Clone(params.MainSections), params.NotesSection)
}

// ldNode holds the JSON-LD fields the checks read. Fields a node lacks
// decode to their zero value, so a dropped field fails its check.
type ldNode struct {
	Type             string `json:"@type"`
	ID               string `json:"@id"`
	URL              string
	Name             string
	AlternateName    []string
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

// ldRef is a JSON-LD reference, written as a URL or as a node with a url or
// @id.
type ldRef string

func (r *ldRef) UnmarshalJSON(data []byte) error {
	var plain string
	if json.Unmarshal(data, &plain) == nil {
		*r = ldRef(plain)
		return nil
	}
	var node struct {
		ID  string `json:"@id"`
		URL string
	}
	err := json.Unmarshal(data, &node)
	*r = ldRef(cmp.Or(node.URL, node.ID))
	return err
}

// ldNodes returns every JSON-LD node on a page, @graph members flattened.
func ldNodes(doc *html.Node) ([]ldNode, error) {
	var nodes []ldNode
	for _, script := range findAll(doc, is("script")) {
		if attr(script, "type") != "application/ld+json" {
			continue
		}
		var block struct {
			Context string   `json:"@context"`
			Graph   []ldNode `json:"@graph"`
			ldNode
		}
		var raw string
		if script.FirstChild != nil {
			raw = script.FirstChild.Data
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
		for _, node := range block.Graph {
			if node.Type == "" {
				return nil, fmt.Errorf("a node has no @type: %s", raw)
			}
		}
		nodes = append(nodes, block.Graph...)
	}
	return nodes, nil
}

// findLD returns the first node of type nodeType.
func findLD(nodes []ldNode, nodeType string) (ldNode, bool) {
	for _, node := range nodes {
		if node.Type == nodeType {
			return node, true
		}
	}
	return ldNode{}, false
}

// hubPages are the standalone pages Google picks sitelinks from.
var hubPages = []string{
	"/", "/about/", "/archive/", "/tags/", "/maxims/", "/blogroll/", "/appearances/",
}

// crawlerNames are the meta names that carry robots directives. Each is a
// prefix, so googlebot-news counts as googlebot.
var crawlerNames = []string{"robots", "googlebot", "bingbot"}

// robotsMetas returns the content of every meta tag a crawler reads as robots
// directives.
func robotsMetas(doc *html.Node) []string {
	var contents []string
	for _, tag := range findAll(doc, is("meta")) {
		name := strings.ToLower(attr(tag, "name"))
		for _, crawler := range crawlerNames {
			if strings.HasPrefix(name, crawler) {
				contents = append(contents, attr(tag, "content"))
				break
			}
		}
	}
	return contents
}

// blocksIndexing reports whether robots directives, as in a robots meta or an
// X-Robots-Tag header, say noindex or none. A directive may name its crawler:
// "googlebot: noindex".
func blocksIndexing(directives string) bool {
	for directive := range strings.SplitSeq(directives, ",") {
		if _, after, found := strings.Cut(directive, ":"); found {
			directive = after
		}
		switch strings.ToLower(strings.TrimSpace(directive)) {
		case "noindex", "none":
			return true
		}
	}
	return false
}

// disallowRule returns the robots.txt Disallow rule that blocks path, or "".
func disallowRule(robotsTxt, path string) string {
	for line := range strings.SplitSeq(robotsTxt, "\n") {
		rule, isDisallow := strings.CutPrefix(strings.TrimSpace(line), "Disallow:")
		rule = strings.TrimSpace(rule)
		if isDisallow && rule != "" && strings.HasPrefix(path, rule) {
			return rule
		}
	}
	return ""
}
