package site_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mxschmitt/playwright-go"
	"golang.org/x/net/html"
)

// siteURL is the production origin that built pages link to.
const siteURL = "https://rednafi.com"

// publicDir is the Hugo build output, relative to this package.
var publicDir = filepath.Join("..", "public")

// baseURL is the local static server that serves publicDir.
var baseURL string

var (
	driver        *playwright.Playwright
	launchBrowser = sync.OnceValues(func() (playwright.Browser, error) {
		var err error
		if driver, err = playwright.Run(); err != nil {
			return nil, fmt.Errorf("start playwright: %w", err)
		}
		options := playwright.BrowserTypeLaunchOptions{Headless: new(true)}
		return driver.Chromium.Launch(options)
	})
)

func TestMain(m *testing.M) {
	dir, err := filepath.Abs(publicDir)
	if err == nil {
		err = checkProductionBuild()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	baseURL = server.URL

	code := m.Run()

	if driver != nil {
		if browser, err := launchBrowser(); err == nil {
			browser.Close()
		}
		driver.Stop()
	}
	server.Close()
	os.Exit(code)
}

// checkProductionBuild fails fast when public/ holds a dev build, which a
// plain hugo server (not make dev) writes there with localhost URLs.
func checkProductionBuild() error {
	home, err := os.ReadFile(filepath.Join(publicDir, "index.html"))
	if err != nil {
		return fmt.Errorf("%v: run make build", err)
	}
	doc, err := html.Parse(bytes.NewReader(home))
	if err != nil {
		return fmt.Errorf("parse public/index.html: %v", err)
	}
	if got := canonical(doc); !strings.HasPrefix(got, siteURL) {
		return fmt.Errorf("public/ is not a production build: canonical is %q, want %s/.\n"+
			"Run make build; use make dev, not a plain hugo server, for previews.",
			got, siteURL)
	}
	return nil
}
