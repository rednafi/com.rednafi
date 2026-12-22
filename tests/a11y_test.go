package site_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// focusName names an element the way the header test reports it.
const focusName = `e => e.getAttribute("aria-label") || e.innerText.trim()`

// headerControlsLeftToRight names the visible header links and buttons in
// the order they are drawn.
const headerControlsLeftToRight = `() => [...document.querySelectorAll(
		".site-header :is(a, button)")]
	.filter(e => e.checkVisibility())
	.sort((a, b) => a.getBoundingClientRect().x - b.getBoundingClientRect().x)
	.map(` + focusName + `)`

// focusedControl names the focused element and reports whether it shows a
// focus ring.
const focusedControl = `() => {
	const e = document.activeElement, style = getComputedStyle(e)
	const drawn = style.outlineStyle !== "none" && parseFloat(style.outlineWidth) > 0
	const clear = style.outlineColor === "rgba(0, 0, 0, 0)"
	return { Name: (` + focusName + `)(e), Ring: drawn && !clear }
}`

func TestA11yKeyboard(t *testing.T) {
	sizes := []playwright.Size{
		{Width: 390, Height: 844}, {Width: 834, Height: 1112}, {Width: 1440, Height: 900},
	}
	for _, size := range sizes {
		t.Run(fmt.Sprint(size.Width), func(t *testing.T) {
			t.Parallel()
			page := open(t, "/", view{width: size.Width, height: size.Height})
			press(t, page, "Tab")
			onSkipLink := `() => document.activeElement.matches("a.skip-link")`
			if evalJSON[bool](t, page, onSkipLink) {
				box := evalJSON[rect](t, page, rectOf, "a.skip-link")
				if !box.inside(size) {
					t.Errorf("the focused skip link %+v is off screen", box)
				}
			} else {
				t.Error("the first Tab does not focus the skip link")
			}

			// WCAG 2.4.3 and 2.4.7: Tab walks the header in drawn order, with
			// a visible ring.
			drawn := evalJSON[[]string](t, page, headerControlsLeftToRight)
			if len(drawn) < 3 {
				t.Fatalf("only %d visible header controls: %q", len(drawn), drawn)
			}
			var tabbed []string
			for range drawn {
				press(t, page, "Tab")
				focused := evalJSON[struct {
					Name string
					Ring bool
				}](t, page, focusedControl)
				tabbed = append(tabbed, focused.Name)
				if !focused.Ring {
					t.Errorf("focused %q shows no outline", focused.Name)
				}
			}
			if !slices.Equal(tabbed, drawn) {
				t.Errorf("Tab order is %q, want the left-to-right order %q", tabbed, drawn)
			}
		})
	}
}

// TestA11yFocusRing keeps a visible ring on links in prose (WCAG 2.4.7).
func TestA11yFocusRing(t *testing.T) {
	page := open(t, "/go/request-coalescing/", view{})
	press(t, page, "Tab") // focus from the keyboard, so :focus-visible applies
	_, err := page.Evaluate(`() => document.querySelector(".article-content p a").focus()`)
	must(t, err)
	focused := evalJSON[struct {
		Name string
		Ring bool
	}](t, page, focusedControl)
	if !focused.Ring {
		t.Errorf("the focused article link %q shows no outline", focused.Name)
	}
}

// hitHeights hit-tests each visible match from its centre outwards, so an
// enlarged ::after hit area counts and a covered or clipped control doesn't.
// elementFromPoint resolves whole pixels and reads up to 1px high, so the
// height is floored.
const hitHeights = `sel => [...document.querySelectorAll(sel)]
	.filter(e => e.checkVisibility()).map(el => {
		el.scrollIntoView({ block: "center" })
		const r = el.getBoundingClientRect(), x = r.left + r.width / 2
		const hit = y => {
			const e = document.elementFromPoint(x, y)
			return !!e && el.contains(e)
		}
		let top = r.top + r.height / 2, bottom = top
		if (!hit(top)) return 0
		while (hit(top - 1)) top--
		while (hit(bottom + 1)) bottom++
		const edge = (inside, outside) => {
			for (let i = 0; i < 10; i++) {
				const m = (inside + outside) / 2
				if (hit(m)) inside = m; else outside = m
			}
			return inside
		}
		return Math.floor(edge(bottom, bottom + 1) - edge(top, top - 1))
	})`

func TestA11yTapTargets(t *testing.T) {
	for _, tc := range []struct {
		path      string
		overlay   string // see openOverlay
		selectors []string
	}{
		{"/", "", []string{
			".pagination a", ".command-trigger--touch", ".nav-toggle", ".hero__cta",
		}},
		{"/", "menu", []string{".site-menu__links a"}},
		{"/go/gofix/", "", []string{".post-tags a"}},
		{"/go/request-coalescing/", "", []string{"details.toc > summary"}},
	} {
		t.Run(tc.path+" "+tc.overlay, func(t *testing.T) {
			t.Parallel()
			page := open(t, tc.path, view{width: 390, height: 844})
			openOverlay(t, page, tc.overlay)
			settle(t, page)
			for _, selector := range tc.selectors {
				heights := evalJSON[[]int](t, page, hitHeights, selector)
				if len(heights) == 0 {
					t.Errorf("no visible %s", selector)
				}
				for i, height := range heights {
					if height < 44 {
						t.Errorf("%s #%d: the tap target is %dpx tall, want at least 44px",
							selector, i, height)
					}
				}
			}
		})
	}
}

// codeTokens are the syntax colors chroma.css defines.
var codeTokens = []string{
	"--code-keyword", "--code-keyword-constant", "--code-namespace", "--code-operator",
	"--code-constant", "--code-number", "--code-decorator", "--code-tag", "--code-label",
	"--code-class", "--code-entity", "--code-builtin", "--code-builtin-pseudo",
	"--code-func", "--code-variable", "--code-property", "--code-literal", "--code-date",
	"--code-string", "--code-string-special", "--code-symbol", "--code-comment",
	"--code-heading", "--code-output", "--code-generic-error", "--code-traceback",
}

// resolveColors computes each token or color to sRGB (0-255) through a
// probe element, so var() and color-mix() resolve.
const resolveColors = `names => Object.fromEntries(names.map(name => {
	const probe = document.createElement("span")
	probe.style.color = name.startsWith("--") ? "var(" + name + ")" : name
	document.body.append(probe)
	const color = getComputedStyle(probe).color
	const channels = color.match(/[\d.]+/g).map(Number).slice(0, 3)
	probe.remove()
	return [name, color.startsWith("color(srgb") ? channels.map(c => c * 255) : channels]
}))`

// blending defines rgba(), which parses a computed color, and backdrop(),
// which blends the backgrounds of an element and its ancestors as drawn.
const blending = `
	const rgba = color => {
		const n = color.match(/-?[\d.]+(e-?\d+)?/g).map(Number)
		const scale = color.startsWith("color(") ? 255 : 1
		return [n[0] * scale, n[1] * scale, n[2] * scale, n.length > 3 ? n[3] : 1]
	}
	const over = (top, under) => under.map((c, i) => top[i] * top[3] + c * (1 - top[3]))
	const backdrop = e => {
		const layers = []
		for (; e; e = e.parentElement) {
			layers.unshift(rgba(getComputedStyle(e).backgroundColor))
		}
		return layers.reduce((under, layer) => over(layer, under), [255, 255, 255])
	}`

// renderedText returns each visible element matching the selector that holds
// text of its own, with its color and the background behind it as drawn.
const renderedText = `sel => {` + blending + `
	const ownText = e => [...e.childNodes].some(n => n.nodeType === 3 && n.data.trim())
	return [...document.querySelectorAll(sel)]
		.filter(e => ownText(e) && e.checkVisibility())
		.map(e => {
			const background = backdrop(e)
			return {
				Text: e.textContent.trim().slice(0, 30),
				Color: over(rgba(getComputedStyle(e).color), background),
				Background: background,
			}
		})
}`

// drawnBackground returns the background of the first match as drawn, or
// null when nothing matches.
const drawnBackground = `sel => {` + blending + `
	const e = document.querySelector(sel)
	return e && backdrop(e)
}`

// drawnText is an element's text as renderedText measures it.
type drawnText struct {
	Text              string
	Color, Background [3]float64
}

type contrastPair struct {
	foreground, background string
	minRatio               float64
}

func TestA11yContrast(t *testing.T) {
	pairs := []contrastPair{
		{"--text", "--bg", 7},
		{"--link", "--bg", 4.5}, // also the focus ring
		{"--muted", "--bg", 4.5},
		{"--faint", "--bg", 4.5},
		// --bg-2 is the palette and menu surface.
		{"--text", "--bg-2", 4.5},
		{"--muted", "--bg-2", 4.5},
		{"--faint", "--bg-2", 4.5},
	}
	for _, token := range codeTokens {
		pairs = append(pairs, contrastPair{token, "--surface", 4.5})
	}
	names := []string{"--bg", "--bg-2", "--text", "--link", "--muted", "--faint",
		"--surface"}
	names = append(names, codeTokens...)

	// Rendered text on its real background, where tints and translucent
	// layers stack: the inverted featured card, pull quotes, a highlighted
	// line, diff rows and a code mark.
	rendered := []struct{ path, selector string }{
		{"/", ".post-list .post :is(a, .date, p)"},
		{"/kitchen-sink/", "blockquote:not(.alert) p"},
		{"/kitchen-sink/", ".line.hl, .line.hl *"},
		{"/kitchen-sink/", ".line:has(> .cl > :is(.gd, .gi)) *"},
		{"/go/patch-field-mask/", "mark.code-mark, mark.code-mark *"},
	}
	// Every syntax color must also hold on the highlighted line and the mark.
	tinted := []struct{ path, selector string }{
		{"/kitchen-sink/", ".line.hl"},
		{"/go/patch-field-mask/", "mark.code-mark"},
	}

	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%t", dark), func(t *testing.T) {
			t.Parallel()
			page := open(t, "/", view{dark: dark})
			colors := evalJSON[map[string][3]float64](t, page, resolveColors, names)
			for _, pair := range pairs {
				foreground, background := colors[pair.foreground], colors[pair.background]
				if got := contrast(foreground, background); got < pair.minRatio {
					t.Errorf("%s %v on %s %v is %.2f:1, want at least %g:1",
						pair.foreground, foreground, pair.background, background,
						got, pair.minRatio)
				}
			}

			for _, tc := range rendered {
				must(t, gotoPath(page, tc.path))
				texts := evalJSON[[]drawnText](t, page, renderedText, tc.selector)
				if len(texts) == 0 {
					t.Errorf("%s: no text matches %s, so this check proves nothing",
						tc.path, tc.selector)
				}
				for _, text := range texts {
					if got := contrast(text.Color, text.Background); got < 4.5 {
						t.Errorf("%s %s %q: %v on %v is %.2f:1, want at least 4.5:1",
							tc.path, tc.selector, text.Text, text.Color, text.Background,
							got)
					}
				}
			}

			for _, tc := range tinted {
				must(t, gotoPath(page, tc.path))
				background := evalJSON[*[3]float64](t, page, drawnBackground, tc.selector)
				if background == nil {
					t.Fatalf("%s: no %s to measure", tc.path, tc.selector)
				}
				for _, token := range codeTokens {
					if got := contrast(colors[token], *background); got < 4.5 {
						t.Errorf("%s %v on %s %v is %.2f:1, want at least 4.5:1",
							token, colors[token], tc.selector, *background, got)
					}
				}
			}
		})
	}
}

// gotoPath loads path in page, keeping its context, such as the color scheme.
func gotoPath(page playwright.Page, path string) error {
	_, err := page.Goto(baseURL + path)
	return err
}

// contrast returns the WCAG 2 contrast ratio of two sRGB colours (0-255).
func contrast(a, b [3]float64) float64 {
	lighter := max(luminance(a), luminance(b))
	darker := min(luminance(a), luminance(b))
	return (lighter + 0.05) / (darker + 0.05)
}

// luminance returns the WCAG 2 relative luminance of an sRGB colour (0-255).
func luminance(color [3]float64) float64 {
	var total float64
	for i, weight := range []float64{0.2126, 0.7152, 0.0722} {
		channel := color[i] / 255
		if channel <= 0.04045 {
			channel /= 12.92
		} else {
			channel = math.Pow((channel+0.055)/1.055, 2.4)
		}
		total += weight * channel
	}
	return total
}

// TestA11yInstantScroll keeps programmatic scrolling immediate, so read-aloud
// tools that scroll to the spoken text don't glide back and forth. Headless
// Chromium jumps even when smooth, so this reads what a desktop browser would do.
func TestA11yInstantScroll(t *testing.T) {
	page := open(t, "/go/request-coalescing/", view{})
	got := evalJSON[string](t, page,
		`() => getComputedStyle(document.scrollingElement).scrollBehavior`)
	if got != "auto" {
		t.Errorf("the page scroller's scroll-behavior is %q, want auto", got)
	}
}
