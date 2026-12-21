package site_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// rect is a DOMRect as getBoundingClientRect().toJSON() returns it.
type rect struct{ Left, Top, Right, Bottom float64 }

// rectOf is page JS returning the rect of the first element matching its arg.
const rectOf = `sel => document.querySelector(sel).getBoundingClientRect().toJSON()`

// inside reports whether r fits in s, allowing 1px for subpixel layout.
func (r rect) inside(s playwright.Size) bool {
	return r.Left >= -1 && r.Top >= -1 && r.Right <= float64(s.Width)+1 && r.Bottom <= float64(s.Height)+1
}

// layoutProblems lists what is out of place at the current viewport width.
const layoutProblems = `() => {
	const bad = [], tol = 1, box = e => e.getBoundingClientRect(), q = s => document.querySelector(s)
	const width = document.documentElement.scrollWidth
	if (width > innerWidth + tol) bad.push("the document is " + width + "px wide")
	for (const sel of [".site-header", "main", ".site-footer", ".breadcrumbs", ".post-meta", ".toc"]) {
		const r = q(sel) && box(q(sel))
		if (r && (r.left < -tol || r.right > innerWidth + tol)) bad.push(sel + " leaves the viewport")
	}
	const stage = q(".hero__art-stage")
	if (stage && innerWidth >= 1024)
		for (const sel of [".hero__lead", ".hero__tagline", ".hero__actions"])
			if (box(q(sel)).right > box(stage).left + tol) bad.push(sel + " overlaps the hero image")
	const title = box(q(".site-title")), actions = box(q(".header-actions"))
	if (title.right > actions.left + tol && title.left < actions.right - tol &&
		title.bottom > actions.top + tol && title.top < actions.bottom - tol)
		bad.push("the site title overlaps the header actions")
	const content = q(".article-content")
	if (content) {
		const c = box(content)
		for (const b of content.querySelectorAll(":is(pre, .codeblock, .table-scroll, img, .mermaid, iframe)")) {
			const r = box(b)
			if (r.left < c.left - tol || r.right > c.right + tol)
				bad.push(b.tagName.toLowerCase() + "." + b.className + " leaves .article-content")
			// Wide content must scroll; a parent clipping it would hide it for good.
			if (b.scrollWidth > b.clientWidth + tol && b.matches("pre, .table-scroll, .mermaid")) {
				b.scrollLeft = b.scrollWidth
				if (b.scrollLeft === 0) bad.push(b.tagName.toLowerCase() + "." + b.className + " is too wide and doesn't scroll")
				b.scrollLeft = 0
			}
		}
	}
	return bad
}`

// sweepWidths steps through every phone to desktop width and both sides of
// each CSS breakpoint in assets/css.
func sweepWidths() []int {
	var widths []int
	for w := 240; w <= 1600; w += 13 {
		widths = append(widths, w)
	}
	for _, b := range []int{300, 340, 360, 640, 960, 1023, 1100} {
		widths = append(widths, b, b+1)
	}
	slices.Sort(widths)
	return slices.Compact(widths)
}

func TestResponsiveLayout(t *testing.T) {
	for _, path := range []string{"/", "/kitchen-sink/", "/go/request-coalescing/",
		"/go/testing-unary-grpc-services/", "/archive/", "/tags/", "/about/", "/404.html"} {
		t.Run("sweep "+path, func(t *testing.T) {
			t.Parallel()
			page := open(t, path, view{width: 240})
			var failures []string
			for _, w := range sweepWidths() {
				must(t, page.SetViewportSize(w, 900))
				if bad := evalJSON[[]string](t, page, layoutProblems); len(bad) > 0 {
					failures = append(failures, fmt.Sprintf("%dpx: %s", w, strings.Join(bad, "; ")))
				}
			}
			report(t, len(sweepWidths()), failures)
		})
	}

	for _, size := range []playwright.Size{{Width: 320, Height: 568}, {Width: 568, Height: 320}, {Width: 844, Height: 390}, {Width: 1440, Height: 900}} {
		for _, overlay := range []struct{ state, sel string }{{"palette", ".command-palette__dialog"}, {"menu", "[data-nav-menu]"}} {
			t.Run(fmt.Sprintf("%s %dx%d", overlay.state, size.Width, size.Height), func(t *testing.T) {
				t.Parallel()
				page := open(t, "/", view{width: size.Width, height: size.Height})
				openOverlay(t, page, overlay.state)
				settle(t, page)
				if box := evalJSON[rect](t, page, rectOf, overlay.sel); !box.inside(size) {
					t.Errorf("open %s %+v leaves the viewport", overlay.state, box)
				}
				if bad := evalJSON[[]string](t, page, layoutProblems); len(bad) > 0 {
					t.Errorf("with the %s open: %q", overlay.state, bad)
				}
			})
		}
	}

	t.Run("short page footer", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/404.html", view{height: 3000})
		if got := evalJSON[rect](t, page, rectOf, ".site-footer"); got.Bottom < 2999 || got.Bottom > 3001 {
			t.Errorf("footer bottom is at %.1fpx, want the 3000px viewport's bottom edge", got.Bottom)
		}
	})
}

func TestPrint(t *testing.T) {
	page := open(t, "/go/testing-unary-grpc-services/", view{})
	must(t, page.EmulateMedia(playwright.PageEmulateMediaOptions{Media: playwright.MediaPrint}))
	shown := evalJSON[[]string](t, page, `sels => sels.flatMap(sel => {
		const els = [...document.querySelectorAll(sel)]
		if (!els.length) return [sel + " is missing, so this check proves nothing"]
		return els.some(e => getComputedStyle(e).display !== "none") ? [sel] : []
	})`, []string{".skip-link", ".site-header", ".site-footer", ".command-palette", ".breadcrumbs", ".post-tags",
		".related-posts", ".toc", ".copy-code"})
	if len(shown) > 0 {
		t.Errorf("print shows site chrome: %q", shown)
	}
	// Printed links can't be clicked, so external ones print their URL.
	links := evalJSON[[]struct{ Href, After string }](t, page, `() => ['a[href^="https:"]', 'a[href^="/"]'].map(sel => {
		const a = document.querySelector(".article-content " + sel)
		return { Href: a.getAttribute("href"), After: getComputedStyle(a, "::after").content }
	})`)
	if ext := links[0]; !strings.Contains(ext.After, ext.Href) {
		t.Errorf("external link %s prints %s after it, want its URL", ext.Href, ext.After)
	}
	if in := links[1]; strings.Contains(in.After, in.Href) {
		t.Errorf("internal link %s prints its URL: %s", in.Href, in.After)
	}
}
