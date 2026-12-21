package site_test

import (
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type rssFeed struct {
	path    string // URL path of the feed: "/go/index.xml"
	Channel struct {
		LastBuildDate string `xml:"lastBuildDate"`
		ImageURL      string `xml:"image>url"`
		AtomLinks     []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"http://www.w3.org/2005/Atom link"`
		Items []feedItem `xml:"item"`
	} `xml:"channel"`
}

type feedItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	GUID        string `xml:"guid"`
	PubDate     string `xml:"pubDate"`
	Description string `xml:"description"`
	Content     string `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
}

// parseFeeds parses every index.xml in public/ once.
var parseFeeds = sync.OnceValues(func() ([]*rssFeed, error) {
	var out []*rssFeed
	err := walkPublic(func(name string) bool { return name == "index.xml" }, func(file string, b []byte) error {
		f := &rssFeed{path: file}
		out = append(out, f)
		if err := xml.Unmarshal(b, f); err != nil {
			return fmt.Errorf("parse %s: %w", file, err)
		}
		return nil
	})
	return out, err
})

// feeds returns every RSS feed in public/ and stops the test if there is none.
func feeds(t *testing.T) []*rssFeed {
	t.Helper()
	all, err := parseFeeds()
	if err != nil || len(all) == 0 {
		t.Fatalf("parse feeds in public/: %d feeds, %v", len(all), err)
	}
	return all
}

func TestFeeds(t *testing.T) {
	all := feeds(t)
	var failures []string
	for _, f := range all {
		if err := checkFeed(f); err != nil {
			failures = append(failures, f.path+": "+err.Error())
		}
	}
	report(t, len(all), failures)
}

func checkFeed(f *rssFeed) error {
	c := f.Channel
	if len(c.AtomLinks) != 1 || c.AtomLinks[0].Rel != "self" || c.AtomLinks[0].Href != siteURL+f.path {
		return fmt.Errorf("atom self link %v, want %s", c.AtomLinks, siteURL+f.path)
	}
	if _, err := time.Parse(time.RFC1123Z, c.LastBuildDate); err != nil {
		return fmt.Errorf("lastBuildDate: %w", err)
	}
	if len(c.Items) == 0 {
		return errors.New("no items")
	}
	guids := map[string]bool{}
	var prev time.Time
	for _, it := range c.Items {
		file, _, ok := resolve("/", it.Link)
		date, err := time.Parse(time.RFC1123Z, it.PubDate)
		switch {
		case it.Title == "" || strings.TrimSpace(it.Description) == "":
			return fmt.Errorf("item %s has no title or description", it.Link)
		case !strings.HasPrefix(it.Link, siteURL+"/") || !ok || !publicExists(file):
			return fmt.Errorf("item link %q is not a built page", it.Link)
		case it.GUID == "" || guids[it.GUID]:
			return fmt.Errorf("item guid %q is empty or repeated", it.GUID)
		case err != nil:
			return fmt.Errorf("item %s pubDate: %w", it.Link, err)
		case !prev.IsZero() && date.After(prev):
			return fmt.Errorf("item %s is newer than the one above it", it.Link)
		}
		guids[it.GUID], prev = true, date
	}
	return nil
}

func TestHomeFeed(t *testing.T) {
	all := feeds(t)
	i := slices.IndexFunc(all, func(f *rssFeed) bool { return f.path == "/index.xml" })
	if i < 0 {
		t.Fatal("no /index.xml")
	}
	feed := all[i]
	home := pageAt(t, "/")
	var items []string
	for _, it := range feed.Channel.Items {
		items = append(items, it.Link)
	}
	if d := diff(homePosts(home), items); d != "" {
		t.Errorf("feed items differ from the home page 1 posts:\n%s", d)
	}
	if got, want := feed.Channel.ImageURL, meta(home.doc, "og:image"); got != want {
		t.Errorf("feed image %q, want home og:image %q", got, want)
	}

	for _, it := range feed.Channel.Items {
		file, _, _ := resolve("/", it.Link)
		body := findAll(pageAt(t, urlPath(file)).doc, is("div", "article-content"))
		if len(body) != 1 {
			t.Errorf("%s: %d .article-content elements, want 1", it.Link, len(body))
			continue
		}
		div := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
		nodes, err := html.ParseFragment(strings.NewReader(it.Content), div)
		must(t, err)
		for _, n := range nodes {
			div.AppendChild(n)
		}
		if d := diff(summarize(body[0]), summarize(div)); d != "" {
			t.Errorf("%s: content:encoded differs from the article:\n%s", it.Link, d)
		}
	}
}

// contentSummary is what a feed reader shows: the words, where links go and
// which images load. Words, not raw text, so minified whitespace doesn't count.
type contentSummary struct{ Words, Links, Images []string }

func summarize(root *html.Node) contentSummary {
	var s contentSummary
	for n := range root.Descendants() {
		switch {
		case n.Type == html.TextNode && !insideAny(n, "script", "style", "template"):
			s.Words = append(s.Words, strings.Fields(n.Data)...)
		case is("a")(n):
			s.Links = append(s.Links, strings.TrimPrefix(attr(n, "href"), siteURL))
		case is("img")(n):
			s.Images = append(s.Images, strings.TrimPrefix(attr(n, "src"), siteURL))
		}
	}
	return s
}

// homePosts returns the absolute URL of every post the home page lists.
func homePosts(home *builtPage) []string {
	var posts []string
	for _, a := range findAll(home.doc, is("a")) {
		if is("article", "post")(a.Parent) && insideAny(a, "main") {
			posts = append(posts, siteURL+attr(a, "href"))
		}
	}
	return posts
}
