package site_test

import (
	"path"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestLinks(t *testing.T) {
	pages := builtPages(t)

	t.Run("internal references resolve", func(t *testing.T) {
		for _, page := range pages {
			for _, element := range findAll(page.doc, is("")) {
				for _, ref := range refs(element) {
					if isInternal(page.path, ref) && !builtTarget(page.path, ref) {
						t.Errorf("%s: <%s> references %q, which was not built",
							page.path, element.Data, ref)
					}
				}
			}
		}
	})

	t.Run("fragments match an id on the target", func(t *testing.T) {
		ids := map[string]bool{} // "/go/foo/#id" for every id on every page
		for _, page := range allPages(t) {
			for _, element := range findAll(page.doc, hasID) {
				ids[page.path+"#"+attr(element, "id")] = true
			}
		}
		for _, page := range pages {
			for _, link := range findAll(page.doc, is("a")) {
				href := attr(link, "href")
				file, fragment, internal := resolve(page.path, href)
				if !internal || fragment == "" || path.Ext(file) != ".html" {
					continue
				}
				if publicExists(file) && !ids[urlPath(file)+"#"+fragment] {
					t.Errorf("%s: link %q points at a missing id", page.path, href)
				}
			}
		}
	})

	t.Run("links are relative to the serving origin", func(t *testing.T) {
		for _, page := range pages {
			for _, link := range findAll(page.doc, is("a")) {
				if href := attr(link, "href"); strings.HasPrefix(href, siteURL) {
					t.Errorf("%s: link %q names the production origin", page.path, href)
				}
			}
		}
	})

	t.Run("only external links open a new tab, without the opener", func(t *testing.T) {
		for _, page := range pages {
			for _, link := range findAll(page.doc, is("a")) {
				href := attr(link, "href")
				newTab := attr(link, "target") == "_blank"
				internal := isInternal(page.path, href)
				external := strings.HasPrefix(href, "http") && !internal
				rel := strings.Fields(attr(link, "rel"))
				safe := newTab && slices.Contains(rel, "noopener") &&
					slices.Contains(rel, "noreferrer")
				if external && !safe {
					t.Errorf("%s: external link %q has target %q and rel %q, "+
						"want _blank and noopener noreferrer",
						page.path, href, attr(link, "target"), rel)
				}
				if internal && newTab {
					t.Errorf("%s: internal link %q opens a new tab", page.path, href)
				}
			}
		}
	})

	t.Run("no http subresources", func(t *testing.T) {
		for _, page := range pages {
			for _, element := range findAll(page.doc, is("")) {
				if element.Data == "a" {
					continue
				}
				for _, ref := range []string{attr(element, "src"), attr(element, "href")} {
					if strings.HasPrefix(ref, "http:") {
						t.Errorf("%s: <%s> loads %q over http",
							page.path, element.Data, ref)
					}
				}
			}
		}
	})
}

// refs returns the URLs an element references: href, src and srcset.
func refs(element *html.Node) []string {
	var urls []string
	for _, key := range []string{"href", "src"} {
		if value := attr(element, key); value != "" {
			urls = append(urls, value)
		}
	}
	for candidate := range strings.SplitSeq(attr(element, "srcset"), ",") {
		if fields := strings.Fields(candidate); len(fields) > 0 {
			urls = append(urls, fields[0])
		}
	}
	return urls
}
