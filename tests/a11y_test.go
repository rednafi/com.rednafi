package site_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// focusName names an element the way the header test reports it.
const focusName = `e => e.getAttribute("aria-label") || e.innerText.trim()`

func TestKeyboardAccess(t *testing.T) {
	for _, size := range []playwright.Size{{Width: 390, Height: 844}, {Width: 834, Height: 1112}, {Width: 1440, Height: 900}} {
		t.Run(fmt.Sprint(size.Width), func(t *testing.T) {
			t.Parallel()
			page := open(t, "/", view{width: size.Width, height: size.Height})
			press(t, page, "Tab")
			if !evalJSON[bool](t, page, `() => document.activeElement.matches("a.skip-link")`) {
				t.Error("the first Tab does not focus the skip link")
			} else if box := evalJSON[rect](t, page, rectOf, "a.skip-link"); !box.inside(size) {
				t.Errorf("the focused skip link %+v is off screen", box)
			}

			// WCAG 2.4.3 and 2.4.7: Tab walks the header in drawn order, with a visible ring.
			visual := evalJSON[[]string](t, page, `() => [...document.querySelectorAll(".site-header :is(a, button)")]
				.filter(e => e.checkVisibility())
				.sort((a, b) => a.getBoundingClientRect().x - b.getBoundingClientRect().x)
				.map(`+focusName+`)`)
			if len(visual) < 3 {
				t.Fatalf("only %d visible header controls: %q", len(visual), visual)
			}
			var tabbed []string
			for range visual {
				press(t, page, "Tab")
				got := evalJSON[struct {
					Name string
					Ring bool
				}](t, page, `() => {
					const e = document.activeElement, s = getComputedStyle(e)
					return { Name: (`+focusName+`)(e),
						Ring: (s.outlineStyle !== "none" && parseFloat(s.outlineWidth) > 0) || s.boxShadow !== "none" }
				}`)
				tabbed = append(tabbed, got.Name)
				if !got.Ring {
					t.Errorf("focused %q shows no outline or box-shadow", got.Name)
				}
			}
			if d := diff(visual, tabbed); d != "" {
				t.Errorf("Tab order differs from left-to-right order (want visual, got tabbed):\n%s", d)
			}
		})
	}
}

// hitHeights hit-tests each visible match from its centre outwards, so an
// enlarged ::after hit area counts and a covered or clipped control doesn't.
// elementFromPoint resolves whole pixels and reads up to 1px high, so the
// height is floored.
const hitHeights = `sel => [...document.querySelectorAll(sel)].filter(e => e.checkVisibility()).map(el => {
	el.scrollIntoView({ block: "center" })
	const r = el.getBoundingClientRect(), x = r.left + r.width / 2
	const hit = y => { const e = document.elementFromPoint(x, y); return !!e && el.contains(e) }
	let top = r.top + r.height / 2, bottom = top
	if (!hit(top)) return 0
	while (hit(top - 1)) top--
	while (hit(bottom + 1)) bottom++
	const edge = (inside, outside) => {
		for (let i = 0; i < 10; i++) { const m = (inside + outside) / 2; if (hit(m)) inside = m; else outside = m }
		return inside
	}
	return Math.floor(edge(bottom, bottom + 1) - edge(top, top - 1))
})`

func TestTapTargets(t *testing.T) {
	for _, tc := range []struct {
		path, state string
		sels        []string
	}{
		{"/", "", []string{".pagination a", ".command-trigger--touch", ".nav-toggle", ".hero__cta"}},
		{"/", "menu", []string{".site-menu__links a"}},
		{"/go/gofix/", "", []string{".post-tags a"}},
		{"/go/request-coalescing/", "", []string{"details.toc > summary"}},
	} {
		t.Run(tc.path+" "+tc.state, func(t *testing.T) {
			t.Parallel()
			page := open(t, tc.path, view{width: 390, height: 844})
			openOverlay(t, page, tc.state)
			settle(t, page)
			for _, sel := range tc.sels {
				heights := evalJSON[[]int](t, page, hitHeights, sel)
				if len(heights) == 0 {
					t.Errorf("no visible %s", sel)
				}
				for i, h := range heights {
					if h < 44 {
						t.Errorf("%s #%d: the tap target is %dpx tall, want >= 44px", sel, i, h)
					}
				}
			}
		})
	}
}

func TestContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%t", dark), func(t *testing.T) {
			t.Parallel()
			page := open(t, "/", view{dark: dark})
			// Resolve tokens through a probe, so var() and color-mix() compute to sRGB.
			rgb := evalJSON[map[string][3]float64](t, page, `names => Object.fromEntries(names.map(n => {
				const probe = document.createElement("span")
				probe.style.color = "var(" + n + ")"
				document.body.append(probe)
				const c = getComputedStyle(probe).color, v = c.match(/[\d.]+/g).map(Number).slice(0, 3)
				probe.remove()
				return [n, c.startsWith("color(srgb") ? v.map(x => x * 255) : v]
			}))`, []string{"--bg", "--bg-2", "--text", "--link", "--muted", "--faint", "--accent"})
			for _, c := range []struct {
				fg, bg string
				min    float64
			}{
				{"--text", "--bg", 7}, {"--link", "--bg", 4.5}, {"--muted", "--bg", 4.5}, {"--faint", "--bg", 4.5},
				// --bg-2 is the palette and menu surface.
				{"--text", "--bg-2", 4.5}, {"--muted", "--bg-2", 4.5}, {"--faint", "--bg-2", 4.5},
				// --accent is the colour of the --ring focus ring (WCAG 1.4.11).
				{"--accent", "--bg", 3},
			} {
				if got := contrast(rgb[c.fg], rgb[c.bg]); got < c.min {
					t.Errorf("%s %v on %s %v is %.2f:1, want >= %g:1", c.fg, rgb[c.fg], c.bg, rgb[c.bg], got, c.min)
				}
			}
		})
	}
}

// contrast returns the WCAG 2 contrast ratio of two sRGB colours (0-255).
func contrast(a, b [3]float64) float64 {
	lum := func(c [3]float64) float64 {
		var l float64
		for i, w := range []float64{0.2126, 0.7152, 0.0722} {
			v := c[i] / 255
			if v <= 0.04045 {
				v /= 12.92
			} else {
				v = math.Pow((v+0.055)/1.055, 2.4)
			}
			l += w * v
		}
		return l
	}
	hi, lo := max(lum(a), lum(b)), min(lum(a), lum(b))
	return (hi + 0.05) / (lo + 0.05)
}
