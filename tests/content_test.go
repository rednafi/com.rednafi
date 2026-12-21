package site_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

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
	faces := 0
	for _, sheet := range sheets {
		b, err := os.ReadFile(sheet)
		must(t, err)
		from := "/css/" + filepath.Base(sheet)
		for _, m := range cssURL.FindAllStringSubmatch(string(b), -1) {
			ref := strings.Trim(m[1], `"' `)
			if file, _, ok := resolve(from, ref); ok && !strings.HasPrefix(ref, "data:") && !publicExists(file) {
				t.Errorf("%s: url(%s) is not in public/", from, ref)
			}
		}
		for _, face := range cssFontFace.FindAllString(string(b), -1) {
			faces++
			if !strings.Contains(strings.ReplaceAll(face, " ", ""), "font-display:swap") {
				t.Errorf("%s: @font-face without font-display: swap hides text while fonts load: %s", from, face)
			}
		}
	}
	if faces == 0 {
		t.Error("no @font-face in public/css")
	}

	palette, err := filepath.Glob(filepath.Join(publicDir, "js", "command-palette.*.js"))
	must(t, err)
	if len(palette) != 1 {
		t.Fatalf("command-palette bundles %v, want one", palette)
	}
	info, err := os.Stat(palette[0])
	must(t, err)
	if info.Size() > 6*1024 {
		t.Errorf("command palette bundle is %d bytes, want <= 6 KiB minified", info.Size())
	}
}

func TestCodeBlocks(t *testing.T) {
	t.Run("copy", func(t *testing.T) {
		t.Parallel()
		page := open(t, "/go/anemic-stack-traces/", view{clipboard: true})
		button := page.Locator(".codeblock .copy-code").First()
		if label, err := button.GetAttribute("aria-label"); err != nil || label == "" {
			t.Errorf("copy button has no accessible name (aria-label %q, err %v)", label, err)
		}
		code, err := button.Evaluate(`b => b.closest(".codeblock").querySelector("code").textContent`, nil)
		must(t, err)
		want := strings.TrimSuffix(code.(string), "\n")
		must(t, button.Click())
		waitUntil(t, page, `() => document.querySelector(".copy-code.copied")`)
		got := evalJSON[string](t, page, `() => navigator.clipboard.readText()`)
		if got != want {
			t.Errorf("clipboard holds %q, want the code %q", got, want)
		}
		// Program output is not worth copying, so it gets no button.
		if got := evalJSON[[]int](t, page, `() => [document.querySelectorAll('.codeblock[data-lang="txt"]').length,
			document.querySelectorAll('.codeblock[data-lang="txt"] .copy-code').length]`); got[0] == 0 || got[1] != 0 {
			t.Errorf("%d of %d output blocks have a copy button, want 0 of at least 1", got[1], got[0])
		}
	})

	// A tinted line that stops at the visible edge looks cut off once the block scrolls.
	for _, tc := range []struct{ path, line string }{
		{"/go/closure-mutable-refs/", ".line.hl"},
		{"/go/gofix/", ".line:has(> .cl > :is(.gd, .gi))"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			page := open(t, tc.path, view{width: 390})
			got := evalJSON[struct{ Lines, Overflowing, Short int }](t, page, `sel => {
				const lines = [...document.querySelectorAll(".highlight " + sel)]
				const pre = l => l.closest("pre"), code = l => pre(l).querySelector("code").getBoundingClientRect()
				return { Lines: lines.length,
					Overflowing: lines.filter(l => pre(l).scrollWidth > pre(l).clientWidth + 1).length,
					Short: lines.filter(l => { const r = l.getBoundingClientRect(), c = code(l)
						return r.left > c.left + 1 || r.right < c.right - 1 }).length }
			}`, tc.line)
			if got.Overflowing == 0 || got.Short > 0 {
				t.Errorf("%s: %d of %d lines stop short of the scroll width (%d in blocks that scroll), want 0 with some scrolling",
					tc.line, got.Short, got.Lines, got.Overflowing)
			}
		})
	}
}

func TestMermaid(t *testing.T) {
	// Mermaid loads from cdn.jsdelivr.net, so this test needs the network. It
	// covers one page, since every diagram uses the same controller.
	pages := builtPages(t)
	i := slices.IndexFunc(pages, func(p *builtPage) bool { return first(p.doc, is("div", "mermaid")) != nil })
	if i < 0 {
		t.Fatal("no built page has a Mermaid diagram")
	}
	path := pages[i].path
	// problems lists diagrams that failed to render or overflow their card.
	const problems = `() => [...document.querySelectorAll(".mermaid")].flatMap((card, i) => {
		const svg = card.querySelector("svg")
		if (!svg) return ["diagram " + i + " has no SVG"]
		if (svg.getAttribute("aria-roledescription") === "error") return ["diagram " + i + " is a Mermaid error"]
		const wide = svg.getBoundingClientRect().width > card.clientWidth + 2 || card.scrollWidth > card.clientWidth + 2
		return wide ? ["diagram " + i + " is wider than its card"] : []
	})`
	const rendered = `() => [...document.querySelectorAll(".mermaid")].every(d => d.querySelector("svg:not([data-stale])"))`
	page := open(t, path, view{width: 390, online: true})
	// The controller loads Mermaid once a diagram scrolls into view.
	must(t, page.Locator(".mermaid").First().ScrollIntoViewIfNeeded())
	waitUntil(t, page, rendered)
	if bad := evalJSON[[]string](t, page, problems); len(bad) > 0 {
		t.Errorf("%s light: %q", path, bad)
	}
	_, err := page.Evaluate(`() => document.querySelectorAll(".mermaid svg").forEach(s => s.dataset.stale = "")`)
	must(t, err)
	press(t, page, "g", "d")
	waitUntil(t, page, rendered)
	if bad := evalJSON[[]string](t, page, problems); len(bad) > 0 {
		t.Errorf("%s after switching to dark: %q", path, bad)
	}
}

// TestLazyAssets keeps optional scripts off pages that don't need them.
func TestLazyAssets(t *testing.T) {
	script := func(p *builtPage, part string) bool {
		return len(findAll(p.doc, func(n *html.Node) bool { return n.Data == "script" && strings.Contains(attr(n, "src"), part) })) > 0
	}
	runChecks(t, builtPages(t), []pageCheck{
		{"copy-code loads exactly where code can be copied", func(p *builtPage) error {
			need := len(findAll(p.doc, func(n *html.Node) bool { return is("", "codeblock")(n) && hasAttr(n, "data-copyable") })) > 0
			return errorIf(need != script(p, "/js/copy-code."), "has copyable code %t, loads copy-code %t", need, !need)
		}},
		{"the Mermaid controller loads exactly where a diagram is", func(p *builtPage) error {
			need := len(findAll(p.doc, is("div", "mermaid"))) > 0
			return errorIf(need != script(p, "/js/mermaid."), "has a diagram %t, loads the controller %t", need, !need)
		}},
	})
}
