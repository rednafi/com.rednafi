package site_test

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The computed-style snapshot records the resolved styles of key elements and
// the design tokens across viewports and themes, and diffs them against
// tests/testdata/styles.golden. A diff names the selector, property and
// value, which a screenshot can't. Some values (auto margins, ch widths)
// depend on glyph metrics, so it runs in the pinned container with the
// screenshots.

const styleGoldenPath = "testdata/styles.golden"

// styleInitialValues maps each captured property to its CSS initial value,
// which the base variant leaves out so the golden lists what the site sets.
// "" always records. Variants diff against raw values, so a variant that
// changes a hidden value still shows. Values come from getPropertyValue, so
// shorthands resolve to longhand serializations ("padding: 4px 8px").
var styleInitialValues = map[string]string{
	"display": "inline", "position": "static", "max-width": "none", "margin": "0px", "padding": "0px",
	"gap": "normal", "font-family": "", "font-size": "", "font-weight": "400", "font-style": "normal",
	"line-height": "normal", "letter-spacing": "normal", "text-transform": "none",
	"text-decoration-line": "none", "text-align": "start", "white-space": "normal", "overflow-x": "visible",
	"color": "", "background-color": "rgba(0, 0, 0, 0)", "background-image": "none",
	"border-top": "none", "border-right": "none", "border-bottom": "none", "border-left": "none",
	"border-radius": "0px", "box-shadow": "none", "backdrop-filter": "none", "opacity": "1",
	"transition-property": "all", "transition-duration": "0s", "cursor": "auto",
	"border-collapse": "separate", "scroll-behavior": "auto", "animation-name": "none",
}

// inheritedProps are the captured properties that children inherit.
var inheritedProps = map[string]bool{
	"color": true, "font-family": true, "font-size": true, "font-weight": true, "font-style": true,
	"line-height": true, "letter-spacing": true, "text-transform": true, "text-align": true,
	"white-space": true, "cursor": true,
}

type styleTarget struct {
	snapshotTarget
	sels []string // elements to capture; body is always added
}

var styleTargets = []styleTarget{
	{name: "home", path: "/", sels: []string{
		"html", "body", ".page", "main", ".content-column", ".skip-link", ".site-header", ".site-title",
		".site-nav a", ".header-actions", ".theme-flip", ".nav-toggle", ".command-trigger--desktop",
		".command-trigger--touch", ".site-footer", ".footer-top", ".footer-byline", ".footer-sep",
		".site-footer a", ".hero", ".hero__grid", ".hero__body", ".hero__lead", ".hero__tagline",
		".hero__actions", ".hero__cta", ".hero__art-stage", ".hero__footer", ".connect-icons a",
		".recent-writing", ".recent-writing__head", ".recent-writing-title", ".post-list .post",
		".post-meta-line", ".post-cat", ".post .date",
		// The first row is the featured card; plain rows start at the second.
		".post-list .post:nth-child(2)", ".post-list .post:nth-child(2) > a",
		".post-list .post:nth-child(2) .date", ".post-list .post:nth-child(2) .post-cat",
		".post-list .post:nth-child(3)", ".pagination", ".pagination a",
	}},
	{name: "home+palette", path: "/", state: "palette", sels: []string{
		".command-palette", ".command-palette__dialog", ".command-palette__search", ".command-palette__input",
		".command-palette__results", ".command-palette__group-label", "[data-command-result]",
		".command-palette__footer", ".command-palette__close",
	}},
	{name: "home+menu", path: "/", state: "menu", sels: []string{
		".site-menu", ".site-menu__label", ".site-menu__links a", ".site-menu__theme", ".site-menu__theme button",
	}},
	{name: "post", path: "/go/rate-limiting-via-nginx/", sels: []string{
		".article-body", ".breadcrumbs", ".breadcrumbs a", ".article-body h1", ".post-meta",
		".post-meta-author", ".post-meta-item", ".toc", ".toc summary", ".toc a", ".article-content",
		".anchor", ".post-tags", ".post-tags a", ".article-footer", ".post-ornament", ".related-posts",
		".related-posts h2", ".related-posts a",
	}},
	{name: "fixture", path: "/kitchen-sink/", sels: []string{
		".article-content > p", ".article-content a", ".article-content strong", ".article-content em",
		".article-content :not(pre) > code", ".article-content ul", ".article-content ul li",
		".article-content ul ul", ".article-content ol li", ".article-content h2", ".article-content h3",
		".article-content h4", ".article-content blockquote", ".article-content blockquote p",
		".alert-note", ".alert-tip", ".alert-important", ".alert-warning", ".alert-caution",
		".alert-note .alert-title", ".alert-tip .alert-title", ".alert-important .alert-title",
		".alert-warning .alert-title", ".alert-caution .alert-title", ".table-scroll",
		".article-content table", ".article-content th", ".article-content td",
		// "> .codeblock": the caution alert holds a code block of its own.
		".article-content > .codeblock", ".article-content > .codeblock .highlight",
		".article-content > .codeblock pre", ".article-content > .codeblock code",
		".article-content > .codeblock .line", ".article-content > .codeblock .copy-code",
		".chroma .hl", ".chroma .gi", ".chroma .gd", ".chroma .kd", ".chroma .nf", ".chroma .s", ".article-content hr", ".article-content img",
		".article-content kbd", ".article-content a code", ".article-content h5", ".footnote-ref", ".footnotes",
		".footnote-backref", ".article-content details", ".article-content details > summary",
		".alert-caution ul", ".alert-caution .codeblock",
	}},
	{name: "archive", path: "/archive/", sels: []string{
		".archive-year", ".archive-count", ".archive-list", ".archive-row", ".archive-date", ".archive-title",
		".archive-cat",
	}},
	{name: "404", path: "/404.html", sels: []string{"main h1", ".home-section-title"}},
	{name: "tags", path: "/tags/", sels: []string{".tag-index", ".tag-index a", ".tag-name", ".tag-count"}},
}

func TestStyleSnapshot(t *testing.T) {
	requireSnapshotContainer(t)
	var mu sync.Mutex
	captured := map[string]map[string]map[string]string{} // variant -> "target selector" -> prop -> value
	t.Run("capture", func(t *testing.T) {
		for _, target := range styleTargets {
			eachSnapshotVariant(t, target.snapshotTarget, func(t *testing.T, width int, theme string) {
				variant := fmt.Sprintf("@%d %s", width, theme)
				got := captureStyles(t, target, width, theme)
				mu.Lock()
				defer mu.Unlock()
				if captured[variant] == nil {
					captured[variant] = map[string]map[string]string{}
				}
				maps.Copy(captured[variant], got)
			})
		}
	})
	if t.Failed() {
		return
	}

	actual := renderStyleSnapshot(captured)
	if updatingGoldens() {
		must(t, os.WriteFile(styleGoldenPath, []byte(actual), 0o644))
		return
	}
	want, err := os.ReadFile(styleGoldenPath)
	if err != nil {
		t.Fatalf("read golden: %v; a human runs make update-snapshots", err)
	}
	if diff := lineDiff(string(want), actual); diff != "" {
		t.Fatalf("computed styles drifted from %s.\nIf the change is intended, a human runs make update-snapshots.\n"+
			"(- golden, + actual):\n%s", styleGoldenPath, diff)
	}
}

// captureStyles returns "target selector" -> prop -> value, plus the design
// tokens under ":root tokens" on the home target only, since they are global.
// body is captured on every target for the inheritance filter.
func captureStyles(t *testing.T, target styleTarget, width int, theme string) map[string]map[string]string {
	t.Helper()
	page := openSnapshot(t, target.path, target.state, width, theme)
	raw := evalJSON[map[string]map[string]string](t, page, `([sels, props, withTokens]) => {
		const out = {}
		for (const sel of sels) {
			const el = document.querySelector(sel)
			if (!el) { out[sel] = { "(element)": "missing" }; continue }
			const cs = getComputedStyle(el)
			out[sel] = Object.fromEntries(props.map(p => {
				const v = cs.getPropertyValue(p).trim().replace(/\s+/g, " ")
				return [p, v.startsWith("0px none ") ? "none" : v] // an absent border still carries currentColor
			}))
		}
		if (!withTokens) return out
		// Design tokens: every custom property declared on :root or a theme selector.
		const names = new Set(), root = getComputedStyle(document.documentElement)
		const walk = rules => {
			for (const rule of rules) {
				if (rule.cssRules && !rule.selectorText) walk(rule.cssRules)
				if (!/^(:root|html)(\[data-theme[^\]]*\])?$/.test(rule.selectorText?.trim())) continue
				for (const name of rule.style) if (name.startsWith("--")) names.add(name)
			}
		}
		for (const sheet of document.styleSheets) try { walk(sheet.cssRules) } catch (e) {}
		out[":root tokens"] = Object.fromEntries([...names].sort().map(n => [n, root.getPropertyValue(n).trim()]))
		return out
	}`, []any{append([]string{"body"}, target.sels...), slices.Sorted(maps.Keys(styleInitialValues)), target.name == "home"})
	got := map[string]map[string]string{}
	for sel, props := range raw {
		if sel != ":root tokens" {
			sel = target.name + " " + sel
		}
		got[sel] = props
	}
	return got
}

// renderStyleSnapshot writes one "key | prop: value" line per value. The
// 1440 light variant is the base. Other light widths list what differs from
// the base, and each dark variant lists what differs from light at its width.
// An inherited property equal to its page's body in every variant is left
// out: a change to it still shows, on the element or on home's body.
func renderStyleSnapshot(captured map[string]map[string]map[string]string) string {
	const baseVariant = "@1440 light"
	base := captured[baseVariant]
	inheritsBody := func(key, prop string) bool {
		target, sel, _ := strings.Cut(key, " ")
		if !inheritedProps[prop] || sel == "body" {
			return false
		}
		for _, entries := range captured {
			if entries[key][prop] != entries[target+" body"][prop] {
				return false
			}
		}
		return true
	}
	var lines []string
	for variant, entries := range captured {
		label, parent := " "+variant, base
		if variant == baseVariant {
			label = ""
		} else if width, ok := strings.CutSuffix(variant, " dark"); ok {
			parent = captured[width+" light"]
		}
		for key, props := range entries {
			if target, sel, _ := strings.Cut(key, " "); sel == "body" && target != "home" {
				continue // captured only for the filter
			}
			for prop, val := range props {
				changed := parent[key][prop] != val
				if variant == baseVariant {
					changed = styleInitialValues[prop] != val
				}
				if changed && !inheritsBody(key, prop) {
					lines = append(lines, fmt.Sprintf("%s%s | %s: %s", key, label, prop, val))
				}
			}
		}
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n") + "\n"
}

// lineDiff lists lines missing from got (-) and new in got (+), capped so a
// token change does not flood the output.
func lineDiff(want, got string) string {
	wantLines, gotLines := strings.Split(want, "\n"), strings.Split(got, "\n")
	var out []string
	for _, l := range wantLines {
		if !slices.Contains(gotLines, l) {
			out = append(out, "- "+l)
		}
	}
	for _, l := range gotLines {
		if !slices.Contains(wantLines, l) {
			out = append(out, "+ "+l)
		}
	}
	// Sort on the line body so each "-" sits next to its "+".
	slices.SortFunc(out, func(a, b string) int { return cmp.Compare(a[2:], b[2:]) })
	if len(out) > 200 {
		out = append(out[:200], fmt.Sprintf("... and %d more lines", len(out)-200))
	}
	return strings.Join(out, "\n")
}
