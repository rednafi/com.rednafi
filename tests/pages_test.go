package site_test

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// unrenderedMarkup matches an alert marker or a shortcode that leaked into
// the page as text.
var unrenderedMarkup = regexp.MustCompile(
	`\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]|\{\{[<%]`)

func TestPageStructure(t *testing.T) {
	pages := builtPages(t)

	t.Run("every page has one h1", func(t *testing.T) {
		for _, page := range pages {
			if count := len(findAll(page.doc, is("h1"))); count != 1 {
				t.Errorf("%s: %d h1 elements, want 1", page.path, count)
			}
		}
	})

	t.Run("ids are unique on each page", func(t *testing.T) {
		for _, page := range pages {
			seen := map[string]bool{}
			for _, element := range findAll(page.doc, hasID) {
				id := attr(element, "id")
				if seen[id] {
					t.Errorf("%s: duplicate id %q", page.path, id)
				}
				seen[id] = true
			}
		}
	})

	t.Run("heading levels never skip", func(t *testing.T) {
		for _, page := range pages {
			main := first(page.doc, is("main"))
			if main == nil {
				t.Errorf("%s: no <main>", page.path)
				continue
			}
			previous := 1
			for _, heading := range findAll(main, isHeading) {
				level := int(heading.Data[1] - '0')
				if level > previous+1 {
					t.Errorf("%s: h%d %q follows h%d",
						page.path, level, text(heading), previous)
				}
				previous = level
			}
		}
	})

	t.Run("no unrendered markup", func(t *testing.T) {
		for _, page := range pages {
			for _, node := range findAll(page.doc, isText) {
				found := unrenderedMarkup.FindString(node.Data)
				if found == "" ||
					insideAny(node, "pre", "code", "script", "style", "template", "title") {
					continue
				}
				t.Errorf("%s: unrendered %q in %q",
					page.path, found, strings.TrimSpace(node.Data))
			}
		}
	})

	t.Run("links and buttons have names", func(t *testing.T) {
		for _, page := range pages {
			for _, control := range findAll(page.doc, isControl) {
				// Template content is inert until a script clones and labels it.
				if !hasAccessibleName(control) && !insideAny(control, "template") {
					t.Errorf("%s: <%s> %s%s has no accessible name", page.path,
						control.Data, attr(control, "href"), attr(control, "class"))
				}
			}
		}
	})
}

func TestImages(t *testing.T) {
	pages := builtPages(t)

	t.Run("main images have alt text and a size", func(t *testing.T) {
		for _, page := range pages {
			for _, image := range findAll(page.doc, is("img")) {
				if !insideAny(image, "main") {
					continue
				}
				if !hasAttr(image, "alt") || attr(image, "width") == "" ||
					attr(image, "height") == "" {
					t.Errorf("%s: image %s lacks alt, width or height",
						page.path, attr(image, "src"))
				}
			}
		}
	})

	t.Run("external images send no referrer", func(t *testing.T) {
		for _, page := range pages {
			for _, image := range findAll(page.doc, is("img")) {
				src := attr(image, "src")
				if isInternal(page.path, src) || strings.HasPrefix(src, "data:") {
					continue
				}
				if attr(image, "referrerpolicy") != "no-referrer" {
					t.Errorf("%s: external image %s sends a referrer", page.path, src)
				}
			}
		}
	})
}

func TestListOrdering(t *testing.T) {
	t.Run("home posts are newest first", func(t *testing.T) {
		postList := first(pageAt(t, "/").doc, is("div", "post-list"))
		if postList == nil {
			t.Fatal("home has no .post-list")
		}
		if dates := datetimes(postList); !isNewestFirst(dates) {
			t.Errorf("home post dates are %s, want newest first", brief(dates))
		}
	})

	t.Run("archive years and posts are newest first", func(t *testing.T) {
		var years []string
		archive := pageAt(t, "/archive/")
		for _, section := range findAll(archive.doc, is("section", "archive-year")) {
			year := attr(first(section, is("h2")), "id")
			years = append(years, year)
			dates := datetimes(section)
			if !isNewestFirst(dates) {
				t.Errorf("archive %s dates are %s, want newest first", year, brief(dates))
			}
			for _, date := range dates {
				if !strings.HasPrefix(date, year) {
					t.Errorf("archive %s holds a post from %s", year, date)
				}
			}
		}
		if !isNewestFirst(years) {
			t.Errorf("archive years are %v, want newest first", years)
		}
	})

	t.Run("tags are most used first", func(t *testing.T) {
		var counts []int
		for _, label := range findAll(pageAt(t, "/tags/").doc, is("span", "tag-count")) {
			number, _, _ := strings.Cut(text(label), " ") // "105 posts"
			count, err := strconv.Atoi(number)
			if err != nil {
				t.Fatalf("/tags/ count %q: %v", text(label), err)
			}
			counts = append(counts, count)
		}
		mostFirst := func(a, b int) int { return b - a }
		if len(counts) == 0 || !slices.IsSortedFunc(counts, mostFirst) {
			t.Errorf("/tags/ counts are %v, want most used first", counts)
		}
	})
}

func isHeading(node *html.Node) bool {
	return node.Type == html.ElementNode && len(node.Data) == 2 && node.Data[0] == 'h' &&
		node.Data[1] >= '1' && node.Data[1] <= '6'
}

func isText(node *html.Node) bool { return node.Type == html.TextNode }

// isControl matches a link with an href or a button.
func isControl(node *html.Node) bool {
	return is("a")(node) && hasAttr(node, "href") || is("button")(node)
}

// hasAccessibleName reports whether a screen reader has a name to read for
// control: a label, a title, text, or an image with alt text.
func hasAccessibleName(control *html.Node) bool {
	label := attr(control, "aria-label") + attr(control, "aria-labelledby") +
		attr(control, "title") + text(control)
	if strings.TrimSpace(label) != "" {
		return true
	}
	for _, image := range findAll(control, is("img")) {
		if attr(image, "alt") != "" {
			return true
		}
	}
	return false
}

// datetimes returns the datetime of every <time> under node.
func datetimes(node *html.Node) []string {
	var dates []string
	for _, element := range findAll(node, is("time")) {
		dates = append(dates, attr(element, "datetime"))
	}
	return dates
}

// isNewestFirst reports whether dates is non-empty and sorted newest first.
func isNewestFirst(dates []string) bool {
	newestFirst := func(a, b string) int { return strings.Compare(b, a) }
	return len(dates) > 0 && slices.IsSortedFunc(dates, newestFirst)
}
