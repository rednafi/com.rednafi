package site_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// layoutProblems lists what is out of place at the current viewport width.
const layoutProblems = `() => {
	const bad = [], tol = 1, box = e => e.getBoundingClientRect()
	const q = s => document.querySelector(s)
	const name = e => e.tagName.toLowerCase() + "." + e.className
	const width = document.documentElement.scrollWidth
	if (width > innerWidth + tol) bad.push("the document is " + width + "px wide")
	for (const sel of [".site-header", "main", ".site-footer", ".breadcrumbs", ".post-meta",
		".toc"]) {
		const r = q(sel) && box(q(sel))
		if (r && (r.left < -tol || r.right > innerWidth + tol)) {
			bad.push(sel + " leaves the viewport")
		}
	}
	const stage = q(".hero__art-stage")
	if (stage && innerWidth >= 1024) {
		for (const sel of [".hero__lead", ".hero__tagline", ".hero__actions"]) {
			if (box(q(sel)).right > box(stage).left + tol) {
				bad.push(sel + " overlaps the hero image")
			}
		}
	}
	const title = box(q(".site-title")), actions = box(q(".header-actions"))
	if (title.right > actions.left + tol && title.left < actions.right - tol &&
		title.bottom > actions.top + tol && title.top < actions.bottom - tol) {
		bad.push("the site title overlaps the header actions")
	}
	const content = q(".article-content")
	if (content) {
		const c = box(content)
		const blocks = ":is(pre, .codeblock, .table-scroll, img, div.mermaid, iframe)"
		for (const b of content.querySelectorAll(blocks)) {
			const r = box(b)
			if (r.left < c.left - tol || r.right > c.right + tol) {
				bad.push(name(b) + " leaves .article-content")
			}
			// Wide content must scroll; a parent clipping it would hide it for good.
			const scrolls = b.matches("pre, .table-scroll, div.mermaid")
			if (scrolls && b.scrollWidth > b.clientWidth + tol) {
				b.scrollLeft = b.scrollWidth
				if (b.scrollLeft === 0) {
					bad.push(name(b) + " is too wide and doesn't scroll")
				}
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
	for width := 240; width <= 1600; width += 13 {
		widths = append(widths, width)
	}
	for _, breakpoint := range []int{300, 340, 360, 640, 960, 1023, 1100} {
		widths = append(widths, breakpoint, breakpoint+1)
	}
	slices.Sort(widths)
	return slices.Compact(widths)
}

func TestResponsiveLayout(t *testing.T) {
	paths := []string{"/", "/kitchen-sink/", "/go/request-coalescing/",
		"/go/testing-unary-grpc-services/", "/archive/", "/tags/", "/about/", "/404.html"}
	for _, path := range paths {
		t.Run("sweep "+path, func(t *testing.T) {
			t.Parallel()
			page := open(t, path, view{width: 240})
			for _, width := range sweepWidths() {
				must(t, page.SetViewportSize(width, 900))
				problems := evalJSON[[]string](t, page, layoutProblems)
				if len(problems) > 0 {
					t.Errorf("%dpx: %s", width, strings.Join(problems, "; "))
				}
			}
		})
	}

	sizes := []playwright.Size{
		{Width: 320, Height: 568}, {Width: 390, Height: 844},
		{Width: 568, Height: 320}, {Width: 844, Height: 390},
		{Width: 834, Height: 1112}, {Width: 1440, Height: 900},
	}
	overlays := []struct{ state, selector string }{
		{"palette", ".command-palette__dialog"},
		{"menu", "[data-nav-menu]"},
	}
	for _, size := range sizes {
		for _, overlay := range overlays {
			name := fmt.Sprintf("%s %dx%d", overlay.state, size.Width, size.Height)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				page := open(t, "/", view{width: size.Width, height: size.Height})
				openOverlay(t, page, overlay.state)
				settle(t, page)
				box := evalJSON[rect](t, page, rectOf, overlay.selector)
				if !box.inside(size) {
					t.Errorf("the open %s %+v leaves the viewport", overlay.state, box)
				}
				problems := evalJSON[[]string](t, page, layoutProblems)
				if len(problems) > 0 {
					t.Errorf("with the %s open: %q", overlay.state, problems)
				}
			})
		}
	}

	for _, width := range []int{390, 1440} {
		t.Run(fmt.Sprintf("the header scrolls away at %dpx", width), func(t *testing.T) {
			t.Parallel()
			// Nothing sticks: the header leaves with the page, and the footer
			// follows the content instead of floating over it.
			page := open(t, "/go/request-coalescing/", view{width: width})
			_, err := page.Evaluate(`() => scrollTo(0, document.body.scrollHeight)`)
			must(t, err)
			header := evalJSON[rect](t, page, rectOf, ".site-header")
			if header.Bottom > 0 {
				t.Errorf("scrolled to the end, the header is still at %+v", header)
			}
			main := evalJSON[rect](t, page, rectOf, "main")
			footer := evalJSON[rect](t, page, rectOf, ".site-footer")
			if footer.Top < main.Bottom-1 {
				t.Errorf("the footer top %.1f overlaps main, which ends at %.1f",
					footer.Top, main.Bottom)
			}
		})
	}

	t.Run("the hero art shows on desktop and not on phones", func(t *testing.T) {
		t.Parallel()
		// On phones it would fill the first screen before any writing.
		page := open(t, "/", view{width: 1440})
		shown := `() => document.querySelector(".hero__art").checkVisibility()`
		if !evalJSON[bool](t, page, shown) {
			t.Error("at 1440px, the hero art is hidden")
		}
		must(t, page.SetViewportSize(390, 844))
		if evalJSON[bool](t, page, shown) {
			t.Error("at 390px, the hero art shows")
		}
	})

	t.Run("the footer sits at the bottom of a short page", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/404.html", view{height: 3000})
		footer := evalJSON[rect](t, page, rectOf, ".site-footer")
		if footer.Bottom < 2999 || footer.Bottom > 3001 {
			t.Errorf("footer bottom is at %.1fpx, want the 3000px viewport's bottom edge",
				footer.Bottom)
		}
	})
}

// shownInPrint returns the selectors that print shows at least one match
// of, or that match nothing, since then the check proves nothing.
const shownInPrint = `sels => sels.flatMap(sel => {
	const els = [...document.querySelectorAll(sel)]
	if (!els.length) return [sel + " is missing, so this check proves nothing"]
	return els.some(e => getComputedStyle(e).display !== "none") ? [sel] : []
})`

// printedLinks returns the first external and first internal link in the
// article, with what print adds after each.
const printedLinks = `() => ['a[href^="https:"]', 'a[href^="/"]'].map(sel => {
	const a = document.querySelector(".article-content " + sel)
	return { Href: a.getAttribute("href"), After: getComputedStyle(a, "::after").content }
})`

func TestPrint(t *testing.T) {
	printed := func(t *testing.T, config view) playwright.Page {
		t.Helper()
		page := open(t, "/go/testing-unary-grpc-services/", config)
		printMedia := playwright.PageEmulateMediaOptions{Media: playwright.MediaPrint}
		must(t, page.EmulateMedia(printMedia))
		return page
	}

	t.Run("site chrome is left out", func(t *testing.T) {
		t.Parallel()
		page := printed(t, view{})
		chrome := []string{".skip-link", ".site-header", ".site-footer", ".command-palette",
			".breadcrumbs", ".post-tags", ".related-posts", ".toc", ".copy-code"}
		shown := evalJSON[[]string](t, page, shownInPrint, chrome)
		if len(shown) > 0 {
			t.Errorf("print shows site chrome: %q", shown)
		}
	})

	t.Run("external links print their URL", func(t *testing.T) {
		t.Parallel()
		// Printed links can't be clicked.
		page := printed(t, view{})
		links := evalJSON[[]struct{ Href, After string }](t, page, printedLinks)
		external, internal := links[0], links[1]
		if !strings.Contains(external.After, external.Href) {
			t.Errorf("external link %s prints %s after it, want its URL",
				external.Href, external.After)
		}
		if strings.Contains(internal.After, internal.Href) {
			t.Errorf("internal link %s prints its URL: %s", internal.Href, internal.After)
		}
	})

	t.Run("the dark theme prints readable text on white", func(t *testing.T) {
		t.Parallel()
		page := printed(t, view{dark: true})
		settle(t, page)
		texts := evalJSON[[]drawnText](t, page, renderedText,
			"h1, .post-meta *, .article-content > p, .chroma .line *")
		if len(texts) == 0 {
			t.Fatal("no printed text to measure")
		}
		white := [3]float64{255, 255, 255}
		for _, text := range texts {
			if got := contrast(text.Color, white); got < 4.5 {
				t.Errorf("printed %q in %v is %.2f:1 on white, want at least 4.5:1",
					text.Text, text.Color, got)
			}
		}
	})
}
