package site_test

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

// TestSEOLive checks the deployed site for what a build check cannot see:
// status codes, response headers and what the host actually serves. CI runs
// it after each deploy with SEO_LIVE_URL set. Without it, the test skips.
func TestSEOLive(t *testing.T) {
	liveURL := os.Getenv("SEO_LIVE_URL")
	if liveURL == "" {
		t.Skip("set SEO_LIVE_URL to check the deployed site")
	}
	liveURL = strings.TrimSuffix(liveURL, "/")
	for _, problem := range checkLive(liveURL, sampleLive(t), livePause) {
		t.Error(problem)
	}

	// Without these redirects, Google can index a second copy of each page.
	host := strings.TrimPrefix(liveURL, "https://")
	for _, origin := range []string{"http://" + host, "https://www." + host} {
		for _, path := range []string{"/", "/archive/"} {
			if err := checkRedirect(origin+path, liveURL+path); err != nil {
				t.Error(err)
			}
		}
	}
}

// livePause spaces the requests, so the check does not trip a rate limit.
const livePause = 200 * time.Millisecond

// checkRedirect returns an error unless from redirects permanently to want.
func checkRedirect(from, want string) error {
	resp, err := liveClient.Get(from)
	if err != nil {
		return fmt.Errorf("GET %s: %w", from, err)
	}
	defer resp.Body.Close()

	location := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusMovedPermanently || location != want {
		return fmt.Errorf("%s: status %d to %q, want 301 to %q",
			from, resp.StatusCode, location, want)
	}
	return nil
}

// liveSample is what the live check fetches.
type liveSample struct {
	pages   []string          // URL paths of real pages
	aliases map[string]string // alias URL path -> its redirect in this build
}

// sampleLive picks every sitemap URL and every 25th alias, with the known old
// URLs, from this build.
func sampleLive(t *testing.T) liveSample {
	t.Helper()
	sample := liveSample{aliases: map[string]string{}}
	for _, entry := range sitemapURLs(t) {
		sample.pages = append(sample.pages, strings.TrimPrefix(entry.Loc, siteURL))
	}
	for i, alias := range aliasPages(t) {
		if i%25 == 0 || alias.path == "/articles/" ||
			alias.path == "/go/nil_interface_comparison/" {
			sample.aliases[alias.path] = alias.redirect
		}
	}
	return sample
}

// checkLive fetches the sample from liveURL, with a pause before each page, and returns every problem: a
// redirect or error status on a real page, a noindex header or meta, a
// robots.txt rule that blocks a page, a broken alias, or a body that is not
// this build's. The last means a stale CDN copy or a failed deploy: GitHub
// Pages caches for max-age=600 and its CDN ignores the cache-busting query,
// so CI retries for longer than that.
func checkLive(liveURL string, sample liveSample, pause time.Duration) []string {
	var problems []string
	report := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	robotsTxt := ""
	for _, file := range []string{"/robots.txt", "/sitemap.xml"} {
		resp, err := fetchLive(liveURL + file)
		switch {
		case err != nil:
			report("%v", err)
		case resp.status != http.StatusOK:
			report("%s: status %d, want 200", file, resp.status)
		case !builtFileIs(file, resp.body):
			report("%s differs from this build: a stale cache or a failed deploy", file)
		}
		if file == "/robots.txt" {
			robotsTxt = resp.body
		}
	}

	for _, path := range sample.pages {
		time.Sleep(pause)
		resp, err := fetchLive(liveURL + path)
		if err != nil {
			report("%v", err)
			continue
		}
		if resp.status != http.StatusOK {
			report("%s: status %d, want 200 with no redirect (Location %q)",
				path, resp.status, resp.location)
			continue
		}
		if blocksIndexing(resp.robotsHeader) {
			report("%s: X-Robots-Tag is %q", path, resp.robotsHeader)
		}
		doc, err := html.Parse(strings.NewReader(resp.body))
		if err != nil {
			report("%s: %v", path, err)
			continue
		}
		for _, robots := range robotsMetas(doc) {
			if blocksIndexing(robots) {
				report("%s: robots meta is %q", path, robots)
			}
		}
		if rule := disallowRule(robotsTxt, path); rule != "" {
			report("%s: live robots.txt blocks it with Disallow: %s", path, rule)
		}
		if file, _, _ := resolve("/", path); !builtFileIs("/"+file, resp.body) {
			report("%s differs from this build: a stale cache or a failed deploy", path)
		}
	}

	for _, path := range slices.Sorted(maps.Keys(sample.aliases)) {
		resp, err := fetchLive(liveURL + path)
		if err != nil {
			report("%v", err)
			continue
		}
		doc, _ := html.Parse(strings.NewReader(resp.body))
		target := ""
		for _, tag := range findAll(doc, is("meta")) {
			if strings.EqualFold(attr(tag, "http-equiv"), "refresh") {
				target = refreshTarget(attr(tag, "content"))
			}
		}
		want := sample.aliases[path]
		if resp.status != http.StatusOK || target != want {
			report("alias %s: status %d redirecting to %q, want 200 redirecting to %q",
				path, resp.status, target, want)
		}
		if blocksIndexing(resp.robotsHeader) {
			report("alias %s: X-Robots-Tag is %q", path, resp.robotsHeader)
		}
	}
	return problems
}

type liveResponse struct {
	status       int
	location     string
	robotsHeader string
	body         string
}

// liveClient never follows a redirect, so a moved page shows as one.
var liveClient = &http.Client{
	Timeout: 30 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// fetchLive gets url with a cache-busting query, which reaches the origin
// through any cache that keys on the query.
func fetchLive(url string) (liveResponse, error) {
	resp, err := liveClient.Get(fmt.Sprintf("%s?seo-live=%d", url, time.Now().UnixNano()))
	if err != nil {
		return liveResponse{}, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return liveResponse{}, fmt.Errorf("read %s: %w", url, err)
	}
	return liveResponse{
		status:       resp.StatusCode,
		location:     resp.Header.Get("Location"),
		robotsHeader: strings.Join(resp.Header.Values("X-Robots-Tag"), ", "),
		body:         string(body),
	}, nil
}

// builtFileIs reports whether the file at URL path file in public/ holds
// body exactly.
func builtFileIs(file, body string) bool {
	built, err := os.ReadFile(filepath.Join(publicDir, filepath.FromSlash(file)))
	return err == nil && bytes.Equal(built, []byte(body))
}

// TestSEOLiveCheck runs the live check against a local server, so it is
// proven to pass on this build and to fail on each way a host can break it.
func TestSEOLiveCheck(t *testing.T) {
	sample := sampleLive(t)
	files := http.FileServer(http.Dir(publicDir))
	serve := func(t *testing.T, handler http.HandlerFunc) string {
		t.Helper()
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		return server.URL
	}

	t.Run("passes on this build", func(t *testing.T) {
		if problems := checkLive(serve(t, files.ServeHTTP), sample, 0); len(problems) > 0 {
			t.Errorf("problems on this build: %s", brief(problems))
		}
	})

	// Each case serves one URL wrongly, and the check must name the fault, not
	// only see a body that differs from the build.
	type respond = func(w http.ResponseWriter, built string)
	for _, tc := range []struct {
		name, path string
		respond    respond
		want       string // part of the problem the check must report
	}{
		{"a noindex robots meta", "/archive/", func(w http.ResponseWriter, built string) {
			io.WriteString(w, strings.Replace(built, indexRobots, "noindex, follow", 1))
		}, "/archive/: robots meta"},
		{"a redirect", "/archive/", func(w http.ResponseWriter, built string) {
			w.Header().Set("Location", "/")
			w.WriteHeader(http.StatusMovedPermanently)
		}, "/archive/: status 301"},
		{"an X-Robots-Tag header", "/archive/", func(w http.ResponseWriter, built string) {
			w.Header().Set("X-Robots-Tag", "googlebot: noindex")
			io.WriteString(w, built)
		}, "/archive/: X-Robots-Tag"},
		{"a stale page", "/archive/", func(w http.ResponseWriter, built string) {
			io.WriteString(w, built+"<!-- an older build -->")
		}, "/archive/ differs from this build"},
		{"an alias that moved", "/articles/", func(w http.ResponseWriter, built string) {
			io.WriteString(w, strings.Replace(built, "url=/", "url=/about/", 1))
		}, "alias /articles/"},
		{"a robots.txt rule", "/robots.txt", func(w http.ResponseWriter, built string) {
			io.WriteString(w, built+"Disallow: /archive/\n")
		}, "/archive/: live robots.txt blocks it"},
	} {
		t.Run("fails on "+tc.name, func(t *testing.T) {
			file, _, _ := resolve("/", tc.path)
			built := string(readPublic(t, file))
			url := serve(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == tc.path {
					tc.respond(w, built)
				} else {
					files.ServeHTTP(w, r)
				}
			})
			problems := checkLive(url, sample, 0)
			found := slices.ContainsFunc(problems, func(problem string) bool {
				return strings.Contains(problem, tc.want)
			})
			if !found {
				t.Errorf("no problem says %q; got %s", tc.want, brief(problems))
			}
		})
	}

	t.Run("fails on a second copy without a redirect", func(t *testing.T) {
		url := serve(t, files.ServeHTTP)
		if err := checkRedirect(url+"/archive/", siteURL+"/archive/"); err == nil {
			t.Error("a page served with status 200 passed as a redirect")
		}
	})
}
