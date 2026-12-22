package site_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mxschmitt/playwright-go"
	"golang.org/x/net/html"
)

var (
	cssURL      = regexp.MustCompile(`url\(\s*("[^"]*"|'[^']*'|[^)]*)\)`)
	cssFontFace = regexp.MustCompile(`@font-face\s*\{[^}]*\}`)
)

func TestAssets(t *testing.T) {
	sheets, err := filepath.Glob(filepath.Join(publicDir, "css", "*.css"))
	must(t, err)
	if len(sheets) == 0 {
		t.Fatal("no stylesheets in public/css")
	}

	t.Run("stylesheet urls are built", func(t *testing.T) {
		for _, sheet := range sheets {
			css := readFile(t, sheet)
			from := "/css/" + filepath.Base(sheet)
			for _, match := range cssURL.FindAllStringSubmatch(css, -1) {
				ref := strings.Trim(match[1], `"' `)
				if strings.HasPrefix(ref, "data:") {
					continue
				}
				file, _, internal := resolve(from, ref)
				if internal && !publicExists(file) {
					t.Errorf("%s: url(%s) is not in public/", from, ref)
				}
			}
		}
	})

	t.Run("fonts swap in", func(t *testing.T) {
		faces := 0
		for _, sheet := range sheets {
			for _, face := range cssFontFace.FindAllString(readFile(t, sheet), -1) {
				faces++
				// Without swap, text stays hidden while the font loads.
				compact := strings.ReplaceAll(face, " ", "")
				if !strings.Contains(compact, "font-display:swap") {
					t.Errorf("%s: @font-face lacks font-display: swap: %s",
						filepath.Base(sheet), face)
				}
			}
		}
		if faces == 0 {
			t.Error("no @font-face in public/css")
		}
	})

	t.Run("the command palette bundle stays small", func(t *testing.T) {
		pattern := filepath.Join(publicDir, "js", "command-palette.*.js")
		bundles, err := filepath.Glob(pattern)
		must(t, err)
		if len(bundles) != 1 {
			t.Fatalf("command-palette bundles are %v, want one", bundles)
		}
		info, err := os.Stat(bundles[0])
		must(t, err)
		if info.Size() > 6*1024 {
			t.Errorf("command palette bundle is %d bytes, want at most 6 KiB", info.Size())
		}
	})
}

func TestCodeBlocks(t *testing.T) {
	t.Run("each copy button copies its own block", func(t *testing.T) {
		t.Parallel()
		// The fixture's second copyable block; the first sits in an alert.
		const want = "package main\n\nimport \"fmt\"\n\nfunc main() {\n" +
			"    fmt.Println(\"hello\")\n}"
		page := open(t, "/kitchen-sink/", view{clipboard: true})
		button := page.Locator(".codeblock .copy-code").Nth(1)
		const name = "Copy go code to clipboard"
		if label, err := button.GetAttribute("aria-label"); label != name {
			t.Errorf("copy button aria-label is %q (err %v), want %q", label, err, name)
		}
		must(t, button.Click())
		waitUntil(t, page, `() => document.querySelector(".copy-code.copied")`)
		got := evalJSON[string](t, page, `() => navigator.clipboard.readText()`)
		if got != want {
			t.Errorf("clipboard holds %q, want %q", got, want)
		}
	})

	t.Run("copy buttons show without hover on touch screens", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/kitchen-sink/", view{width: 390, height: 844, touch: true})
		hidden := evalJSON[int](t, page, `() => [...document.querySelectorAll(".copy-code")]
			.filter(b => !b.checkVisibility({ opacityProperty: true })).length`)
		if hidden > 0 {
			t.Errorf("%d copy buttons are hidden on a touch screen, want 0", hidden)
		}
	})

	t.Run("a copy button shows when its block is hovered", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/kitchen-sink/", view{})
		block := page.Locator(".codeblock[data-copyable]").Nth(1)
		must(t, block.Hover())
		settle(t, page)
		opacity := evalJSON[string](t, page, `() => getComputedStyle(document
			.querySelectorAll(".codeblock[data-copyable]")[1].querySelector(".copy-code"))
			.opacity`)
		if opacity != "1" {
			t.Errorf("over a hovered block, the copy button's opacity is %s, want 1",
				opacity)
		}
	})

	t.Run("program output has no copy button", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/go/anemic-stack-traces/", view{})
		counts := evalJSON[struct{ Blocks, Buttons int }](t, page, `() => {
			const output = '.codeblock[data-lang="txt"]'
			return {
				Blocks: document.querySelectorAll(output).length,
				Buttons: document.querySelectorAll(output + " .copy-code").length,
			}
		}`)
		if counts.Blocks == 0 || counts.Buttons != 0 {
			t.Errorf("%d of %d output blocks have a copy button, want 0 of at least 1",
				counts.Buttons, counts.Blocks)
		}
	})

	// A tinted line that stops at the visible edge looks cut off once the
	// block scrolls.
	for _, tc := range []struct{ path, line string }{
		{"/go/closure-mutable-refs/", ".line.hl"},
		{"/go/gofix/", ".line:has(> .cl > :is(.gd, .gi))"},
	} {
		t.Run("tinted lines span the scroll width "+tc.path, func(t *testing.T) {
			t.Parallel()
			page := open(t, tc.path, view{width: 390})
			got := evalJSON[struct{ Lines, Overflowing, Short int }](t, page, `sel => {
				const lines = [...document.querySelectorAll(".highlight " + sel)]
				const pre = line => line.closest("pre")
				const code = line => pre(line).querySelector("code").getBoundingClientRect()
				const scrolls = line => pre(line).scrollWidth > pre(line).clientWidth + 1
				const short = line => {
					const r = line.getBoundingClientRect(), c = code(line)
					return r.left > c.left + 1 || r.right < c.right - 1
				}
				return {
					Lines: lines.length,
					Overflowing: lines.filter(scrolls).length,
					Short: lines.filter(short).length,
				}
			}`, tc.line)
			if got.Overflowing == 0 {
				t.Errorf("none of %d %s lines sit in a block that scrolls, "+
					"so this check proves nothing", got.Lines, tc.line)
			}
			if got.Short > 0 {
				t.Errorf("%d of %d %s lines stop short of the scroll width, want 0",
					got.Short, got.Lines, tc.line)
			}
		})
	}
}

// mermaidProblems lists diagrams that failed to render or do not fit their card.
const mermaidProblems = `() => [...document.querySelectorAll("div.mermaid")]
	.flatMap((card, i) => {
		const svg = card.querySelector("svg")
		if (!svg) return ["diagram " + i + " has no SVG"]
		if (svg.getAttribute("aria-roledescription") === "error") {
			return ["diagram " + i + " is a Mermaid error"]
		}
		// Mermaid's <svg> has the card's class, so the card style can leak into it.
		if (getComputedStyle(svg).borderTopWidth !== "0px") {
			return ["diagram " + i + " has a card inside its card"]
		}
		const wide = svg.getBoundingClientRect().width > card.clientWidth + 2 ||
			card.scrollWidth > card.clientWidth + 2
		return wide ? ["diagram " + i + " is wider than its card"] : []
	})`

// mermaidRendered waits out a re-render: the test marks old SVGs stale.
const mermaidRendered = `() => [...document.querySelectorAll("div.mermaid")]
	.every(d => d.querySelector("svg:not([data-stale])"))`

// mermaidColors lists the fill and line colors the page's diagrams use.
const mermaidColors = `() => [...new Set(
	[...document.querySelectorAll("div.mermaid svg *")].flatMap(e => {
		const style = getComputedStyle(e)
		return [style.fill, style.stroke]
	}))].sort()`

// TestMermaid renders every diagram in both themes. Mermaid loads from
// cdn.jsdelivr.net, so it needs the network.
func TestMermaid(t *testing.T) {
	var paths []string
	for _, page := range builtPages(t) {
		if first(page.doc, is("div", "mermaid")) != nil {
			paths = append(paths, page.path)
		}
	}
	if len(paths) == 0 {
		t.Fatal("no built page has a Mermaid diagram")
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			page := open(t, path, view{width: 390, online: true})
			// The controller loads Mermaid once a diagram scrolls into view.
			must(t, page.Locator("div.mermaid").First().ScrollIntoViewIfNeeded())
			waitUntil(t, page, mermaidRendered)
			if problems := evalJSON[[]string](t, page, mermaidProblems); len(problems) > 0 {
				t.Errorf("light: %q", problems)
			}
			light := evalJSON[[]string](t, page, mermaidColors)

			_, err := page.Evaluate(`() => document.querySelectorAll("div.mermaid svg")
				.forEach(s => s.dataset.stale = "")`)
			must(t, err)
			press(t, page, "g", "d")
			waitUntil(t, page, mermaidRendered)
			if problems := evalJSON[[]string](t, page, mermaidProblems); len(problems) > 0 {
				t.Errorf("after switching to dark: %q", problems)
			}
			// Mermaid draws an unknown theme name in its default colors.
			if dark := evalJSON[[]string](t, page, mermaidColors); slices.Equal(light, dark) {
				t.Errorf("the diagrams have the same colors in both themes: %q", dark)
			}
		})
	}
}

// TestLazyAssets keeps optional scripts off pages that don't need them.
func TestLazyAssets(t *testing.T) {
	pages := builtPages(t)

	t.Run("copy-code loads exactly where code can be copied", func(t *testing.T) {
		for _, page := range pages {
			copyable := first(page.doc, isCopyableCode) != nil
			loaded := loadsScript(page, "/js/copy-code.")
			if copyable != loaded {
				t.Errorf("%s: has copyable code %t, loads copy-code %t",
					page.path, copyable, loaded)
			}
		}
	})

	t.Run("the Mermaid controller loads exactly where a diagram is", func(t *testing.T) {
		for _, page := range pages {
			hasDiagram := first(page.doc, is("div", "mermaid")) != nil
			loaded := loadsScript(page, "/js/mermaid.")
			if hasDiagram != loaded {
				t.Errorf("%s: has a diagram %t, loads the controller %t",
					page.path, hasDiagram, loaded)
			}
		}
	})
}

func isCopyableCode(node *html.Node) bool {
	return is("", "codeblock")(node) && hasAttr(node, "data-copyable")
}

// loadsScript reports whether page has a script whose src contains part.
func loadsScript(page *builtPage, part string) bool {
	for _, script := range findAll(page.doc, is("script")) {
		if strings.Contains(attr(script, "src"), part) {
			return true
		}
	}
	return false
}

// TestAnalytics runs the page's clock past the delayed load of gtag.
func TestAnalytics(t *testing.T) {
	for _, tc := range []struct {
		doNotTrack string
		want       bool
	}{{"0", true}, {"1", false}} {
		t.Run("doNotTrack="+tc.doNotTrack, func(t *testing.T) {
			t.Parallel()
			page := open(t, "/", view{})
			must(t, page.Clock().Install())
			must(t, page.AddInitScript(playwright.Script{Content: new(
				`Object.defineProperty(navigator, "doNotTrack", { value: "` +
					tc.doNotTrack + `" })`)}))
			_, err := page.Reload()
			must(t, err)
			must(t, page.Clock().RunFor(10_000))
			loaded := evalJSON[bool](t, page, `() => !!document.querySelector(
				'script[src^="https://www.googletagmanager.com/gtag/js"]')`)
			if loaded != tc.want {
				t.Errorf("gtag loads: %t, want %t", loaded, tc.want)
			}
		})
	}
}
