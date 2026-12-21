package site_test

import (
	"bytes"
	"cmp"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	pw            *playwright.Playwright
	launchBrowser = sync.OnceValues(func() (playwright.Browser, error) {
		var err error
		if pw, err = playwright.Run(); err != nil {
			return nil, fmt.Errorf("start playwright: %w", err)
		}
		return pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{Headless: new(true)})
	})
)

// chromium starts Chromium on first use, so static tests never pay for it.
func chromium(t *testing.T) playwright.Browser {
	t.Helper()
	b, err := launchBrowser()
	if err != nil {
		t.Fatalf("launch chromium: %v", err)
	}
	return b
}

func TestMain(m *testing.M) {
	dir, err := filepath.Abs(publicDir)
	if err == nil {
		err = checkProductionBuild()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	baseURL = srv.URL
	code := m.Run()
	if pw != nil {
		if b, err := launchBrowser(); err == nil {
			b.Close()
		}
		pw.Stop()
	}
	srv.Close()
	os.Exit(code)
}

// checkProductionBuild fails fast when public/ holds a dev build, which a
// plain hugo server (not make dev) writes there with localhost URLs.
func checkProductionBuild() error {
	b, err := os.ReadFile(filepath.Join(publicDir, "index.html"))
	if err != nil {
		return fmt.Errorf("%v: run make build", err)
	}
	doc, err := html.Parse(bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("parse public/index.html: %v", err)
	}
	if c := canonical(doc); !strings.HasPrefix(c, siteURL) {
		return fmt.Errorf("public/ is not a production build: canonical is %q, want %s/.\n"+
			"Run make build; use make dev, not a plain hugo server, for previews.", c, siteURL)
	}
	return nil
}

// diff returns "" when want and got are deeply equal, else where they first
// differ: per struct field, the first differing index of a slice, and each
// differing key of a map, so a long list doesn't flood the failure.
func diff(want, got any) string {
	return describeDiff("", reflect.ValueOf(want), reflect.ValueOf(got))
}

func describeDiff(path string, want, got reflect.Value) string {
	if reflect.DeepEqual(want.Interface(), got.Interface()) {
		return ""
	}
	switch want.Kind() {
	case reflect.Struct:
		var out []string
		for i := range want.NumField() {
			field := path + "." + want.Type().Field(i).Name
			if d := describeDiff(field, want.Field(i), got.Field(i)); d != "" {
				out = append(out, d)
			}
		}
		return strings.Join(out, "\n")
	case reflect.Slice:
		i := 0
		for i < min(want.Len(), got.Len()) && reflect.DeepEqual(want.Index(i).Interface(), got.Index(i).Interface()) {
			i++
		}
		return fmt.Sprintf("%s[%d:]: want %v, got %v (lengths %d and %d)",
			path, i, window(want, i), window(got, i), want.Len(), got.Len())
	case reflect.Map:
		var out []string
		for _, key := range slices.Concat(want.MapKeys(), got.MapKeys()) {
			w, g := want.MapIndex(key), got.MapIndex(key)
			line := fmt.Sprintf("%s[%v]: want %v, got %v", path, key, valueOrNone(w), valueOrNone(g))
			if (!w.IsValid() || !g.IsValid() || !reflect.DeepEqual(w.Interface(), g.Interface())) &&
				!slices.Contains(out, line) {
				out = append(out, line)
			}
		}
		slices.Sort(out)
		return strings.Join(out, "\n")
	}
	return fmt.Sprintf("%s: want %v, got %v", cmp.Or(path, "value"), want, got)
}

// window returns up to three elements of v from index i.
func window(v reflect.Value, i int) any {
	return v.Slice(i, min(v.Len(), i+3)).Interface()
}

func valueOrNone(v reflect.Value) any {
	if !v.IsValid() {
		return "(none)"
	}
	return v.Interface()
}
