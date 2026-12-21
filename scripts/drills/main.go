// Command drills proves the tests catch real breakage. Each drill applies one
// small, deliberate break to the site, rebuilds it and expects every test it
// names to fail. The broken file is restored after each drill, also on
// failure and interrupt. The snapshot tests run in the pinned container
// (make test-snapshots), so Docker must be running.
//
//	go run ./scripts/drills
package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
)

// The snapshot tests, which only run in the pinned container.
const (
	styles = "TestStyleSnapshot"
	visual = "TestVisualSnapshot"
)

type drill struct {
	name, file    string
	find, replace string   // find must match the file exactly once
	mustFail      []string // test functions that must catch the break
}

var drills = []drill{
	{"article h2 26px to 25px", "assets/css/tokens.css",
		"--fs-h2: 26px;", "--fs-h2: 25px;", []string{styles, visual}},
	{"phone gutter 18px to 16px", "assets/css/base.css",
		"--rail: 18px;", "--rail: 16px;", []string{styles, visual}},
	{"dark muted text a bit lighter", "assets/css/tokens.css",
		"--muted: #b2bccb;", "--muted: #c2ccdb;", []string{styles, visual}},
	{"table cell padding minus 2px", "assets/css/prose.css",
		"padding: var(--space-2) var(--space-3);\n    border-bottom: 1px solid var(--border);",
		"padding: calc(var(--space-2) - 2px) var(--space-3);\n    border-bottom: 1px solid var(--border);",
		[]string{styles, visual}},
	{"menu loses its backdrop blur", "assets/css/layout.css",
		"-webkit-backdrop-filter: var(--glass-blur);\n  backdrop-filter: var(--glass-blur);",
		"-webkit-backdrop-filter: none;\n  backdrop-filter: none;", []string{styles}},
	{"hero CTA grows taller", "assets/css/home.css",
		".hero__cta {\n  min-height: 44px;", ".hero__cta {\n  min-height: 52px;", []string{visual}},
	{"code block loses its radius", "assets/css/prose.css",
		".codeblock {\n  position: relative;\n  margin: var(--article-gap) 0;\n  border: 1px solid var(--border);\n  border-radius: var(--radius);",
		".codeblock {\n  position: relative;\n  margin: var(--article-gap) 0;\n  border: 1px solid var(--border);\n  border-radius: 0;",
		[]string{styles, visual}},
	{"post meta line height changes", "assets/css/prose.css",
		"font-size: var(--fs-sm);\n  line-height: var(--lh-compact);\n  font-variant-numeric",
		"font-size: var(--fs-sm);\n  line-height: 1.6;\n  font-variant-numeric", []string{styles, visual}},
	{"post ornament disappears", "layouts/page.html",
		`<div class="post-ornament" aria-hidden="true">&sect;</div>`, "", []string{styles}},
	{"page scrolls smoothly", "assets/css/base.css",
		"scroll-behavior: auto;", "scroll-behavior: smooth;", []string{styles}},
	{"body gains a load animation", "assets/css/base.css",
		"body {\n  max-width: var(--page-width);",
		"body {\n  animation: page-in 0.3s ease-out;\n  max-width: var(--page-width);", []string{styles}},
	{"added diff rows lose their tint", "assets/css/chroma.css",
		"    &:has(> .cl > .gi:first-child) {\n      background-color: var(--code-added-bg);\n    }\n\n", "",
		[]string{visual}},
	{"content column 760px to 800px", "assets/css/tokens.css",
		"--content-width: 760px;", "--content-width: 800px;", []string{styles, visual}},
	{"external markdown links keep the opener", "layouts/_markup/render-link.html",
		` rel="noopener noreferrer" target="_blank"`, ` target="_blank"`, []string{"TestLinks"}},
	{"maxims nav link points at a missing page", "layouts/_partials/navigation-data.html",
		`"url" "/maxims/"`, `"url" "/maxim/"`, []string{"TestLinks"}},
	{"paginated pages become indexable", "layouts/_partials/indexable.html",
		"(not .paged)", "true", []string{"TestIndexing"}},
	{"feed items lose their full content", "layouts/_partials/rss-feed.xml",
		"      <content:encoded>{{ .Content | transform.XMLEscape | safeHTML }}</content:encoded>\n", "", []string{"TestHomeFeed"}},
	{"breadcrumb schema loses the article crumb", "layouts/_partials/head.html",
		` (dict "@type" "ListItem" "position" 3 "name" .Title)`, "", []string{"TestStructuredData"}},
	{"articles lose their schema headline", "layouts/_partials/head.html",
		`"@type" "BlogPosting" "headline" .Title "description"`, `"@type" "BlogPosting" "description"`,
		[]string{"TestStructuredData"}},
	{"Escape no longer closes the menu", "assets/js/site.js",
		`event.key !== "Escape"`, `event.key !== "Esc"`, []string{"TestMenu"}},
	{"copy button copies nothing", "assets/js/copy-code.js",
		"writeText(text)", `writeText("")`, []string{"TestCodeBlocks"}},
	{"light faint text drops below AA", "assets/css/tokens.css",
		"--faint: #5f6a7b;", "--faint: #8a94a3;", []string{"TestContrast"}},
	{"stale search results replace newer ones", "assets/js/command-palette.js",
		"        if (request !== sequence) return\n        const seen", "        const seen",
		[]string{"TestCommandPalette"}},
	{"code blocks stop scrolling", "assets/css/prose.css",
		"max-width: 100%;\n  overflow-x: auto;", "max-width: 100%;\n  overflow-x: visible;",
		[]string{"TestResponsiveLayout"}},
}

// restore puts the file under drill back. The signal handler and the drill
// loop both call it, so a mutex guards it.
var (
	restoreMu sync.Mutex
	restore   func()
)

func setRestore(f func()) {
	restoreMu.Lock()
	defer restoreMu.Unlock()
	restore = f
}

func runRestore() {
	restoreMu.Lock()
	defer restoreMu.Unlock()
	if restore != nil {
		restore()
		restore = nil
	}
}

func main() {
	// Agent harnesses stop long commands with SIGTERM, not just Ctrl-C.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-signals
		runRestore()
		os.Exit(130)
	}()

	var all []string
	for _, d := range drills {
		for _, name := range d.mustFail {
			if !slices.Contains(all, name) {
				all = append(all, name)
			}
		}
	}
	if err := build(); err != nil {
		fail("clean build failed: %v", err)
	}
	if out, err := runTests(all); err != nil {
		fail("the tests must pass before drilling; fix them first:\n%s", out)
	}

	var missed []string
	for _, d := range drills {
		original, err := os.ReadFile(d.file)
		if err != nil {
			fail("%s: %v", d.name, err)
		}
		broken, err := applyBreak(string(original), d.find, d.replace)
		if err != nil {
			fail("%s: %s: %v", d.name, d.file, err)
		}
		setRestore(func() {
			if err := os.WriteFile(d.file, original, 0o644); err != nil {
				fmt.Fprintf(os.Stderr, "drills: RESTORE %s BY HAND: %v\n", d.file, err)
			}
		})
		if err := os.WriteFile(d.file, []byte(broken), 0o644); err != nil {
			fail("%s: %v", d.name, err)
		}
		buildErr := build()
		var out string
		var testErr error
		if buildErr == nil {
			out, testErr = runTests(d.mustFail)
		}
		runRestore()
		// Only the named tests failing counts: a run that fails elsewhere,
		// say with Docker down, proves nothing.
		passed := slices.DeleteFunc(slices.Clone(d.mustFail), func(name string) bool { return failed(out, name) })
		switch {
		case buildErr != nil:
			fail("%s: build failed: %v", d.name, buildErr)
		case len(passed) == 0:
			fmt.Printf("caught  %s\n", d.name)
		case testErr != nil && len(passed) == len(d.mustFail):
			fail("%s: the run failed, but not in %s:\n%s", d.name, strings.Join(passed, ", "), out)
		default:
			fmt.Printf("MISSED  %s (%s passed)\n", d.name, strings.Join(passed, ", "))
			missed = append(missed, d.name)
		}
	}
	if err := build(); err != nil {
		fail("final clean build failed: %v", err)
	}
	if len(missed) > 0 {
		fail("%d drill(s) not caught: %s", len(missed), strings.Join(missed, "; "))
	}
}

// applyBreak replaces find with replace, requiring exactly one match so a
// drill never silently stops applying after the sources change.
func applyBreak(src, find, replace string) (string, error) {
	if n := strings.Count(src, find); n != 1 {
		return "", fmt.Errorf("drill text must match exactly once, found %d; update the drill", n)
	}
	return strings.Replace(src, find, replace, 1), nil
}

// failed reports whether out shows the test function name failing.
func failed(out, name string) bool { return strings.Contains(out, "--- FAIL: "+name+" ") }

func build() error {
	cmd := exec.Command("make", "build")
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// runTests runs the named tests: snapshot tests in the container, the rest
// with go test. It returns their combined output and the first error.
func runTests(names []string) (string, error) {
	var snapshots, host []string
	for _, name := range names {
		if name == styles || name == visual {
			snapshots = append(snapshots, name)
		} else {
			host = append(host, name)
		}
	}
	var out strings.Builder
	var firstErr error
	for _, group := range []struct {
		names   []string
		command func(run string) []string
	}{
		{host, func(run string) []string { return []string{"go", "test", "-count=1", "-run", run, "./tests"} }},
		{snapshots, func(run string) []string {
			// make expands the value, so its $ is written $$.
			return []string{"make", "-o", "build", "test-snapshots", "SNAPSHOTS=" + strings.ReplaceAll(run, "$", "$$")}
		}},
	} {
		if len(group.names) == 0 {
			continue
		}
		o, err := run(group.command("^(" + strings.Join(group.names, "|") + ")$"))
		out.WriteString(o)
		if firstErr == nil {
			firstErr = err
		}
	}
	return out.String(), firstErr
}

// run runs command and returns its combined output.
func run(command []string) (string, error) {
	out, err := exec.Command(command[0], command[1:]...).CombinedOutput()
	return string(out), err
}

func fail(format string, args ...any) {
	runRestore()
	fmt.Fprintf(os.Stderr, "drills: "+format+"\n", args...)
	os.Exit(1)
}
