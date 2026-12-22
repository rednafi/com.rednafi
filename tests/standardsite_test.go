package site_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	atprotoPathLine = regexp.MustCompile(`(?m)^atprotoPath:\s*(\S+)\s*$`)
	atURILine       = regexp.MustCompile(`(?m)^atUri:\s*"?([^"\s]+)"?\s*$`)
)

func TestStandardSite(t *testing.T) {
	did := strings.TrimSpace(string(readPublic(t, ".well-known/atproto-did")))

	t.Run("GitHub Pages keeps .well-known", func(t *testing.T) {
		if !publicExists(".nojekyll") {
			t.Error("public/.nojekyll is missing; GitHub Pages would drop .well-known/")
		}
	})

	t.Run("the publication is the configured record of the DID", func(t *testing.T) {
		publication := loadConfig(t).Params.StandardSite.PublicationURI
		wellKnown := readPublic(t, ".well-known/site.standard.publication")
		if got := strings.TrimSpace(string(wellKnown)); got != publication {
			t.Errorf("well-known publication is %q, want the configured %q",
				got, publication)
		}
		if !strings.HasPrefix(publication, "at://"+did+"/") {
			t.Errorf("publication %q does not belong to the atproto DID %q",
				publication, did)
		}
	})

	t.Run("each published post links its own record", func(t *testing.T) {
		want := documentURIs(t) // URL path -> the post's atUri
		got := map[string]string{}
		for _, page := range builtPages(t) {
			if hrefs := links(page.doc, "site.standard.document"); len(hrefs) > 0 {
				got[page.path] = strings.Join(hrefs, " ")
			}
		}
		for path, uri := range want {
			if got[path] != uri {
				t.Errorf("%s: site.standard.document link is %q, want the atUri %q",
					path, got[path], uri)
			}
			if !strings.HasPrefix(uri, "at://"+did+"/site.standard.document/") {
				t.Errorf("%s: document %q is not a record of %s", path, uri, did)
			}
		}
		for path, uri := range got {
			if _, published := want[path]; !published {
				t.Errorf("%s links document %q, but its post sets no atUri", path, uri)
			}
		}
	})
}

// documentURIs maps the URL path of every post in content/ that sets both
// atprotoPath and atUri to its atUri.
func documentURIs(t *testing.T) map[string]string {
	t.Helper()
	uris := map[string]string{}
	root := filepath.Join("..", "content")
	err := filepath.WalkDir(root, func(file string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(file) != ".md" {
			return err
		}
		post, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		path, uri := atprotoPathLine.FindSubmatch(post), atURILine.FindSubmatch(post)
		if path != nil && uri != nil {
			uris[string(path[1])] = string(uri[1])
		}
		return nil
	})
	must(t, err)
	return uris
}
