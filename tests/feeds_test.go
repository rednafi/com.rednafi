package site_test

import (
	"encoding/xml"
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

func isFeedFile(name string) bool { return name == "index.xml" }

// parseFeeds parses every index.xml in public/ once.
var parseFeeds = sync.OnceValues(func() ([]*rssFeed, error) {
	var feeds []*rssFeed
	err := walkPublic(isFeedFile, func(file string, content []byte) error {
		feed := &rssFeed{path: file}
		if err := xml.Unmarshal(content, feed); err != nil {
			return fmt.Errorf("parse %s: %w", file, err)
		}
		feeds = append(feeds, feed)
		return nil
	})
	return feeds, err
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

	t.Run("every section has a feed", func(t *testing.T) {
		for _, section := range siteSections(t) {
			if !publicExists(section + "/index.xml") {
				t.Errorf("/%s/ has no index.xml feed", section)
			}
		}
	})

	t.Run("each feed links itself and has a build date", func(t *testing.T) {
		for _, feed := range all {
			selfURL := siteURL + feed.path
			atomLinks := feed.Channel.AtomLinks
			isSelf := len(atomLinks) == 1 && atomLinks[0].Rel == "self" &&
				atomLinks[0].Href == selfURL
			if !isSelf {
				t.Errorf("%s: atom links are %v, want one self link to %s",
					feed.path, atomLinks, selfURL)
			}
			if _, err := time.Parse(time.RFC1123Z, feed.Channel.LastBuildDate); err != nil {
				t.Errorf("%s: lastBuildDate: %v", feed.path, err)
			}
		}
	})

	t.Run("items are complete and link built pages", func(t *testing.T) {
		for _, feed := range all {
			if len(feed.Channel.Items) == 0 {
				t.Errorf("%s: no items", feed.path)
			}
			guids := map[string]bool{}
			for _, item := range feed.Channel.Items {
				if item.Title == "" || strings.TrimSpace(item.Description) == "" {
					t.Errorf("%s: item %s has no title or description",
						feed.path, item.Link)
				}
				onSite := strings.HasPrefix(item.Link, siteURL+"/")
				if !onSite || !builtTarget("/", item.Link) {
					t.Errorf("%s: item link %q is not a built page", feed.path, item.Link)
				}
				if item.GUID == "" || guids[item.GUID] {
					t.Errorf("%s: item guid %q is empty or repeated", feed.path, item.GUID)
				}
				guids[item.GUID] = true
			}
		}
	})

	t.Run("items are dated newest first", func(t *testing.T) {
		for _, feed := range all {
			var previous time.Time
			for _, item := range feed.Channel.Items {
				published, err := time.Parse(time.RFC1123Z, item.PubDate)
				if err != nil {
					t.Errorf("%s: item %s pubDate: %v", feed.path, item.Link, err)
					continue
				}
				if !previous.IsZero() && published.After(previous) {
					t.Errorf("%s: item %s is newer than the one above it",
						feed.path, item.Link)
				}
				previous = published
			}
		}
	})
}

func TestHomeFeed(t *testing.T) {
	all := feeds(t)
	index := slices.IndexFunc(all, func(feed *rssFeed) bool {
		return feed.path == "/index.xml"
	})
	if index < 0 {
		t.Fatal("no /index.xml")
	}
	feed := all[index]
	home := pageAt(t, "/")

	t.Run("items are the home page posts", func(t *testing.T) {
		var items []string
		for _, item := range feed.Channel.Items {
			items = append(items, item.Link)
		}
		if posts := homePosts(home); !slices.Equal(items, posts) {
			t.Errorf("feed items are\n%q\nwant the home page 1 posts\n%q", items, posts)
		}
	})

	t.Run("the image is the home social card", func(t *testing.T) {
		if got, want := feed.Channel.ImageURL, meta(home.doc, "og:image"); got != want {
			t.Errorf("feed image is %q, want the home og:image %q", got, want)
		}
	})

	t.Run("items carry the full article", func(t *testing.T) {
		for _, item := range feed.Channel.Items {
			file, _, _ := resolve("/", item.Link)
			bodies := findAll(pageAt(t, urlPath(file)).doc, is("div", "article-content"))
			if len(bodies) != 1 {
				t.Errorf("%s: %d .article-content elements, want 1", item.Link, len(bodies))
				continue
			}
			want := summarize(bodies[0])
			got := summarize(parseFragment(t, item.Content))
			for _, part := range []struct {
				name      string
				got, want []string
			}{
				{"words", got.Words, want.Words},
				{"links", got.Links, want.Links},
				{"images", got.Images, want.Images},
			} {
				if index, differs := firstDifference(part.got, part.want); differs {
					t.Errorf("%s: content:encoded %s differ from the article "+
						"from index %d:\ngot  %q\nwant %q", item.Link, part.name, index,
						window(part.got, index), window(part.want, index))
				}
			}
		}
	})
}

// contentSummary is what a feed reader shows: the words, where links go and
// which images load. Words, not raw text, so minified whitespace doesn't count.
type contentSummary struct{ Words, Links, Images []string }

func summarize(root *html.Node) contentSummary {
	var summary contentSummary
	for node := range root.Descendants() {
		switch {
		case node.Type == html.TextNode && !insideAny(node, "script", "style", "template"):
			summary.Words = append(summary.Words, strings.Fields(node.Data)...)
		case is("a")(node):
			href := strings.TrimPrefix(attr(node, "href"), siteURL)
			summary.Links = append(summary.Links, href)
		case is("img")(node):
			src := strings.TrimPrefix(attr(node, "src"), siteURL)
			summary.Images = append(summary.Images, src)
		}
	}
	return summary
}

// parseFragment parses an HTML fragment into a <div>.
func parseFragment(t *testing.T, fragment string) *html.Node {
	t.Helper()
	div := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(fragment), div)
	must(t, err)
	for _, node := range nodes {
		div.AppendChild(node)
	}
	return div
}

// firstDifference returns the first index where got and want differ.
func firstDifference(got, want []string) (index int, differs bool) {
	for index = 0; index < min(len(got), len(want)); index++ {
		if got[index] != want[index] {
			return index, true
		}
	}
	return index, len(got) != len(want)
}

// window returns up to five values from index on, so a long list does not
// flood the failure.
func window(values []string, index int) []string {
	return values[min(index, len(values)):min(index+5, len(values))]
}
