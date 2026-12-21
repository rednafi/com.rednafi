package site_test

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/html"
)

// builtPage is one HTML file in public/, parsed.
type builtPage struct {
	path     string // URL path: "/go/foo/" or "/404.html"
	doc      *html.Node
	redirect string // meta refresh target; set only on alias pages
}

// walkPublic calls fn with the URL path ("/go/index.html") and contents of
// every file in public/ whose name keep accepts.
func walkPublic(keep func(name string) bool, fn func(path string, b []byte) error) error {
	return filepath.WalkDir(publicDir, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !keep(d.Name()) {
			return err
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return fn(filepath.ToSlash(strings.TrimPrefix(file, publicDir)), b)
	})
}

// parsePublic parses every HTML file in public/ once, sorted by path.
var parsePublic = sync.OnceValues(func() ([]*builtPage, error) {
	var pages []*builtPage
	err := walkPublic(func(name string) bool { return path.Ext(name) == ".html" }, func(file string, b []byte) error {
		doc, err := html.Parse(bytes.NewReader(b))
		if err != nil {
			return fmt.Errorf("parse %s: %w", file, err)
		}
		p := &builtPage{path: strings.TrimSuffix(file, "index.html"), doc: doc}
		for _, n := range findAll(doc, is("meta")) {
			if strings.EqualFold(attr(n, "http-equiv"), "refresh") {
				_, target, _ := strings.Cut(attr(n, "content"), "url=")
				p.redirect = strings.TrimSpace(target)
			}
		}
		pages = append(pages, p)
		return nil
	})
	slices.SortFunc(pages, func(a, b *builtPage) int { return strings.Compare(a.path, b.path) })
	return pages, err
})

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
	return slices.DeleteFunc(slices.Clone(allPages(t)), func(p *builtPage) bool { return p.redirect != "" })
}

// aliasPages returns the meta-refresh redirects Hugo writes for aliases.
func aliasPages(t *testing.T) []*builtPage {
	t.Helper()
	return slices.DeleteFunc(slices.Clone(allPages(t)), func(p *builtPage) bool { return p.redirect == "" })
}

// pageAt returns the built page served at the URL path p.
func pageAt(t *testing.T, p string) *builtPage {
	t.Helper()
	pages := allPages(t)
	i, ok := slices.BinarySearchFunc(pages, p, func(bp *builtPage, p string) int { return strings.Compare(bp.path, p) })
	if !ok {
		t.Fatalf("no built page at %s", p)
	}
	return pages[i]
}

// readPublic reads a file from public/ by its slash-separated relative path.
func readPublic(t *testing.T, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(publicDir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return b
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
	u, err := base.Parse(strings.TrimSpace(ref))
	if err != nil || u.Scheme != "https" || u.Host != base.Host {
		return "", "", false
	}
	file = strings.TrimPrefix(u.Path, "/")
	if file == "" || strings.HasSuffix(file, "/") {
		file += "index.html"
	} else if path.Ext(file) == "" {
		file += "/index.html"
	}
	return file, u.Fragment, true
}

// findAll returns every node under n, n included, that match accepts.
func findAll(n *html.Node, match func(*html.Node) bool) []*html.Node {
	var out []*html.Node
	if match(n) {
		out = append(out, n)
	}
	for d := range n.Descendants() {
		if match(d) {
			out = append(out, d)
		}
	}
	return out
}

// is matches elements named tag ("" for any) that carry every class.
func is(tag string, classes ...string) func(*html.Node) bool {
	return func(n *html.Node) bool {
		if n.Type != html.ElementNode || (tag != "" && n.Data != tag) {
			return false
		}
		have := strings.Fields(attr(n, "class"))
		for _, c := range classes {
			if !slices.Contains(have, c) {
				return false
			}
		}
		return true
	}
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// text returns the text content of n with whitespace runs collapsed.
func text(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// meta returns the content of the first meta tag whose name or property is key.
func meta(doc *html.Node, key string) string {
	for _, n := range findAll(doc, is("meta")) {
		if attr(n, "name") == key || attr(n, "property") == key {
			return attr(n, "content")
		}
	}
	return ""
}

func publicExists(file string) bool {
	_, err := os.Stat(filepath.Join(publicDir, filepath.FromSlash(file)))
	return err == nil
}

// builtTarget reports whether ref, as written on the page at from, is an
// internal link to a file that was built.
func builtTarget(from, ref string) bool {
	file, _, ok := resolve(from, ref)
	return ok && publicExists(file)
}

// urlPath turns a file under public/ into the URL path that serves it.
func urlPath(file string) string { return "/" + strings.TrimSuffix(file, "index.html") }

func hasAttr(n *html.Node, key string) bool {
	return slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key })
}

// insideAny reports whether an ancestor of n is one of tags.
func insideAny(n *html.Node, tags ...string) bool {
	for a := n.Parent; a != nil; a = a.Parent {
		if slices.Contains(tags, a.Data) {
			return true
		}
	}
	return false
}

// links returns the href of every <link> whose rel is rel.
func links(doc *html.Node, rel string) []string {
	var out []string
	for _, n := range findAll(doc, is("link")) {
		if attr(n, "rel") == rel {
			out = append(out, attr(n, "href"))
		}
	}
	return out
}

// first returns the first node under n that match accepts, or nil.
func first(n *html.Node, match func(*html.Node) bool) *html.Node {
	if found := findAll(n, match); len(found) > 0 {
		return found[0]
	}
	return nil
}

func title(doc *html.Node) string {
	if n := first(doc, is("title")); n != nil {
		return text(n)
	}
	return ""
}

func canonical(doc *html.Node) string { return strings.Join(links(doc, "canonical"), " ") }

func errorIf(fail bool, format string, args ...any) error {
	if fail {
		return fmt.Errorf(format, args...)
	}
	return nil
}

// offending returns v when bad holds and "" otherwise, for elementCheck.
func offending(bad bool, v string) string {
	if bad {
		return v
	}
	return ""
}

// forEach runs check on every page and reports the first 20 failures plus a
// count, so a template regression reads as one failure, not hundreds.
func forEach(t *testing.T, pages []*builtPage, check func(*builtPage) error) {
	t.Helper()
	var failures []string
	for _, p := range pages {
		if err := check(p); err != nil {
			failures = append(failures, p.path+": "+err.Error())
		}
	}
	report(t, len(pages), failures)
}

// report fails t with the first 20 of failures out of total checked items.
func report(t *testing.T, total int, failures []string) {
	t.Helper()
	if n := len(failures); n > 0 {
		if n > 20 {
			failures = append(failures[:20], fmt.Sprintf("... and %d more", n-20))
		}
		t.Errorf("%d of %d fail:\n%s", n, total, strings.Join(failures, "\n"))
	}
}
