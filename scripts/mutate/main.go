// Command mutate proves the tests catch real breakage. Each mutant applies one
// small, deliberate break to the site, rebuilds it and expects every test that
// should kill it to fail. It works in a temporary copy of the repo, uncommitted
// files included, so even a killed run cannot leave a break in the source. The
// snapshot tests run in the pinned container (make test-snapshots), so Docker
// must be running, unless -no-snapshots leaves them out.
//
//	go run ./scripts/mutate [-no-snapshots]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// commandTimeout bounds each build and test run, so a hung one fails.
const commandTimeout = 15 * time.Minute

// visual is the screenshot snapshot test, which runs only in the pinned
// container.
const visual = "TestSnapshotScreens"

// A mutant replaces find, which must match file exactly once, with replace.
// An empty find creates file, which must not exist, with replace as content.
type mutant struct {
	name, file    string
	find, replace string
	killedBy      []string // test functions that must fail
}

const robotsContent = "index, follow, max-image-preview:large, max-snippet:-1, " +
	"max-video-preview:-1"

const robotsMeta = `<meta name="robots" content="` + robotsContent + `">`

var mutants = []mutant{
	{"article h2 26px to 25px", "assets/css/tokens.css",
		"--fs-h2: 26px;", "--fs-h2: 25px;", []string{visual}},
	{"phone gutter 18px to 16px", "assets/css/base.css",
		"--rail: 18px;", "--rail: 16px;", []string{visual}},
	{"dark muted text a bit lighter", "assets/css/tokens.css",
		"--muted: #b2bccb;", "--muted: #c2ccdb;", []string{visual}},
	{"table cell padding minus 2px", "assets/css/prose.css",
		"padding: var(--space-2) var(--space-3);\n" +
			"    border-bottom: 1px solid var(--border);",
		"padding: calc(var(--space-2) - 2px) var(--space-3);\n" +
			"    border-bottom: 1px solid var(--border);",
		[]string{visual}},
	{"menu loses its backdrop blur", "assets/css/layout.css",
		"backdrop-filter: var(--glass-blur);", "backdrop-filter: none;", []string{visual}},
	{"hero CTA grows taller", "assets/css/home.css",
		".hero__cta {\n  min-height: 44px;", ".hero__cta {\n  min-height: 52px;",
		[]string{visual}},
	{"code block loses its radius", "assets/css/prose.css",
		".codeblock {\n  position: relative;\n  margin: var(--article-gap) 0;\n" +
			"  border: 1px solid var(--border);\n  border-radius: var(--radius);",
		".codeblock {\n  position: relative;\n  margin: var(--article-gap) 0;\n" +
			"  border: 1px solid var(--border);\n  border-radius: 0;",
		[]string{visual}},
	{"post meta line height changes", "assets/css/prose.css",
		"font-size: var(--fs-sm);\n  line-height: var(--lh-compact);\n" +
			"  font-variant-numeric",
		"font-size: var(--fs-sm);\n  line-height: 1.6;\n  font-variant-numeric",
		[]string{visual}},
	{"page scrolls smoothly", "assets/css/base.css",
		"scroll-behavior: auto;", "scroll-behavior: smooth;",
		[]string{"TestA11yInstantScroll"}},
	{"added diff rows lose their tint", "assets/css/chroma.css",
		"    &:has(> .cl > .gi:first-child) {\n" +
			"      background-color: var(--code-added-bg);\n    }\n\n", "",
		[]string{visual}},
	{"content column 760px to 800px", "assets/css/tokens.css",
		"--content-width: 760px;", "--content-width: 800px;", []string{visual}},
	{"external markdown links keep the opener", "layouts/_markup/render-link.html",
		` rel="noopener noreferrer" target="_blank"`, ` target="_blank"`,
		[]string{"TestLinks"}},
	{"maxims nav link points at a missing page", "layouts/_partials/navigation-data.html",
		`"url" "/maxims/"`, `"url" "/maxim/"`, []string{"TestLinks"}},
	{"list pages turn noindex again", "layouts/_partials/head.html", robotsMeta,
		`<meta name="robots" content="{{ if .IsPage }}` + robotsContent +
			`{{ else }}noindex, follow{{ end }}">`,
		[]string{"TestSEOIndexing"}},
	{"robots.txt blocks the archive", "layouts/robots.txt",
		"Disallow: /404.html\n", "Disallow: /404.html\nDisallow: /archive/\n",
		[]string{"TestSEOIndexing", "TestSEOFindability"}},
	{"a second robots meta sneaks a noindex in", "layouts/_partials/head.html",
		`<meta name="author" content="{{ site.Params.author }}">`,
		`<meta name="author" content="{{ site.Params.author }}">` +
			`{{ if eq .Section "go" }}<meta name="googlebot" content="noindex">{{ end }}`,
		[]string{"TestSEOIndexing"}},
	{"the home title gains the author's name", "layouts/_partials/head.html",
		`{{- if or .Params.profilePage (in $titleBase site.Title) (gt (strings.RuneCount $pageTitle) 60) }}`,
		`{{- if .IsHome }}{{- $pageTitle = printf "%s | %s" $titleBase site.Params.author }}{{- else if or .Params.profilePage (gt (strings.RuneCount $pageTitle) 60) }}`,
		[]string{"TestSEOFindability"}},
	{"a page leaves the sitemap", "content/maxims.md",
		"title: Maxims\n", "title: Maxims\nsitemap:\n    disable: true\n",
		[]string{"TestSEOIndexing"}},
	{"a section hides its posts from every list", "content/go/_index.md",
		"title: \"Go\"\n", "title: \"Go\"\ncascade:\n  build:\n    list: never\n",
		[]string{"TestSEOFindability"}},
	{"the build runs outside production", "Makefile",
		"hugo --gc --cleanDestinationDir\n",
		"hugo --gc --cleanDestinationDir --environment development\n",
		[]string{"TestSEOIndexing", "TestSEOFindability"}},
	{"paginator pages canonicalize to page 1", "layouts/_partials/head.html",
		"{{ $permalink = .URL | absURL }}", "", []string{"TestSEOIndexing"}},
	{"paginator pages repeat page 1's description", "layouts/_partials/head.html",
		`{{ $desc = printf "%s (Page %d)" $desc $pageNumber }}`, "",
		[]string{"TestSEOIndexing"}},
	{"feed items lose their full content", "layouts/_partials/rss-feed.xml",
		"      <content:encoded>{{ .Content | transform.XMLEscape | safeHTML }}" +
			"</content:encoded>\n", "",
		[]string{"TestHomeFeed"}},
	{"breadcrumb schema loses the article crumb", "layouts/_partials/head.html",
		` (dict "@type" "ListItem" "position" 3 "name" .Title)`, "",
		[]string{"TestSEOStructuredData"}},
	{"articles lose their schema headline", "layouts/_partials/head.html",
		`"@type" "BlogPosting" "headline" .Title "description"`,
		`"@type" "BlogPosting" "description"`,
		[]string{"TestSEOStructuredData"}},
	{"the robots meta disappears", "layouts/_partials/head.html", robotsMeta, "",
		[]string{"TestSEOIndexing"}},
	{"alias pages turn noindex", "layouts/alias.html", `<meta charset="utf-8">`,
		`<meta charset="utf-8">` + "\n  " + `<meta name="robots" content="noindex">`,
		[]string{"TestSEOIndexing"}},
	{"robots.txt blocks the whole site", "layouts/robots.txt",
		"Allow: /\n", "Disallow: /\n",
		[]string{"TestSEOIndexing", "TestSEOFindability"}},
	{"sections leave the sitemap", "layouts/sitemap.xml", `(ne .Kind "term")`,
		`(ne .Kind "term") (ne .Kind "section")`,
		[]string{"TestSEOIndexing", "TestSEOStructuredData"}},
	{"every page canonicalizes to home", "layouts/_partials/head.html",
		`<link rel="canonical" href="{{ $permalink }}">`,
		`<link rel="canonical" href="{{ site.BaseURL }}">`,
		[]string{"TestSEOIndexing", "TestSEOStructuredData"}},
	{"lastmod comes from git", "hugo.yaml", "frontmatter:\n  lastmod:\n    - lastmod\n",
		"enableGitInfo: true\nfrontmatter:\n  lastmod:\n    - :git\n    - lastmod\n",
		[]string{"TestSEOIndexing"}},
	{"every page shares one description", "layouts/_partials/head.html",
		`<meta name="description" content="{{ $desc }}">`,
		`<meta name="description" content="{{ site.Params.description }}">`,
		[]string{"TestSEOIndexing"}},
	{"the about text drops the author's name", "content/about.md",
		"Hi, I'm Redowan Delowar,", "Hi, I'm Redowan,",
		[]string{"TestSEOFindability"}},
	{"the site schema names the author as the site", "hugo.yaml",
		`      - "rednafi.com"` + "\n", `      - "rednafi.com"` + "\n" + `      - "Redowan Delowar"` + "\n",
		[]string{"TestSEOFindability"}},
	{"posts put the site logo in BlogPosting.image", "layouts/_partials/head.html",
		`{{- if ne $image.url (index site.Params.images 0) }}{{ $schema = merge $schema (dict "image" (slice $image.url)) }}{{ end }}`,
		`{{- $schema = merge $schema (dict "image" (slice $image.url)) }}`,
		[]string{"TestSEOStructuredData"}},
	{"the home page loses its topics row", "layouts/list.html",
		`{{- range sort $sections "Section" }}`, `{{- range first 0 $sections }}`,
		[]string{"TestSEOFindability"}},
	{"the article author is renamed", "layouts/_partials/head.html",
		`{{- $author := partial "schema-person.html" ` +
			`(dict "@type" "Person" "name" site.Params.author`,
		`{{- $author := partial "schema-person.html" ` +
			`(dict "@type" "Person" "name" "rednafi"`,
		[]string{"TestSEOFindability"}},
	{"a post stops rendering", "hugo.yaml", "enableRobotsTXT: true\n",
		"enableRobotsTXT: true\nignoreFiles: ['gofix\\.md$']\n",
		[]string{"TestSEOFindability"}},
	{"a headers file sends noindex", "static/_headers", "", "/*\n  X-Robots-Tag: noindex\n",
		[]string{"TestSEOIndexing"}},
	{"og:url points at home", "layouts/_partials/head.html",
		`<meta property="og:url" content="{{ $permalink }}">`,
		`<meta property="og:url" content="{{ site.BaseURL }}">`,
		[]string{"TestSEOIndexing"}},
	{"Escape no longer closes the menu", "assets/js/site.js",
		`event.key !== "Escape"`, `event.key !== "Esc"`, []string{"TestMenu"}},
	{"copy button copies nothing", "assets/js/copy-code.js",
		"writeText(text)", `writeText("")`, []string{"TestCodeBlocks"}},
	{"light faint text drops below AA", "assets/css/tokens.css",
		"--faint: #5f6a7b;", "--faint: #8a94a3;", []string{"TestA11yContrast"}},
	{"stale search results replace newer ones", "assets/js/command-palette.js",
		"        if (request !== sequence) return\n        const seen",
		"        const seen",
		[]string{"TestCommandPalette"}},
	{"code blocks stop scrolling", "assets/css/prose.css",
		"max-width: 100%;\n  overflow-x: auto;", "max-width: 100%;\n  overflow-x: visible;",
		[]string{"TestResponsiveLayout"}},
	{"the menu button shrinks below 44px", "assets/css/layout.css",
		".nav-toggle {\n  width: 44px;\n  height: 44px;",
		".nav-toggle {\n  width: 44px;\n  height: 36px;", []string{"TestA11yTapTargets"}},
	{"the body font hides text while loading", "assets/css/main.css",
		"font-display: swap;\n  src: url(\"/fonts/geist-latin.woff2",
		"font-display: block;\n  src: url(\"/fonts/geist-latin.woff2",
		[]string{"TestAssets"}},
	{"copy-code loads on every page", "layouts/_partials/site-scripts.html",
		`{{- if .Store.Get "hasCopyableCode" }}`, `{{- if true }}`,
		[]string{"TestLazyAssets"}},
	{"feed items share one guid", "layouts/_partials/rss-feed.xml",
		"<guid>{{ .Permalink }}</guid>", "<guid>{{ site.BaseURL }}</guid>",
		[]string{"TestFeeds"}},
	{"pages lose the viewport meta", "layouts/_partials/head.html",
		`<meta name="viewport" content="width=device-width, initial-scale=1">`, "",
		[]string{"TestHead"}},
	{"the site title becomes a second h1", "layouts/_partials/site-header.html",
		`<a href="/" class="site-title" translate="no">{{ site.Title }}</a>`,
		`<h1><a href="/" class="site-title" translate="no">{{ site.Title }}</a></h1>`,
		[]string{"TestPageStructure"}},
	{"external images send a referrer", "layouts/_markup/render-image.html",
		`{{- if $isExternal }} referrerpolicy="no-referrer"{{ end }}`, "",
		[]string{"TestImages"}},
	{"the archive lists oldest first", "layouts/archives.html",
		"{{- range .Pages.ByDate.Reverse }}", "{{- range .Pages.ByDate }}",
		[]string{"TestListOrdering"}},
	{"a stored theme is ignored", "assets/js/site.js",
		`return stored === "light" || stored === "dark" ? stored : "system"`,
		`return "system"`, []string{"TestTheme"}},
	{"g d no longer switches the theme", "assets/js/command-palette.js",
		"shortcuts[keys[0]][keys[1]] = link.action || link.url",
		"shortcuts[keys[0]][keys[1]] = link.url", []string{"TestKeyboardShortcuts"}},
	{"search stops indexing the notes", "pagefind.yml",
		"system,shards,about", "system,about", []string{"TestSearchIndex"}},
	{"print shows the site header", "assets/css/print.css",
		"  .site-header,\n  .site-footer,\n  .command-palette,",
		"  .site-footer,\n  .command-palette,", []string{"TestPrint"}},
	{"posts stop linking their Standard.site record", "layouts/_partials/head.html",
		`<link rel="site.standard.document" href="{{ .Params.atUri | safeURL }}">`, "",
		[]string{"TestStandardSite"}},
	{"alias pages lose their canonical", "layouts/alias.html",
		`<link rel="canonical" href="{{ .Permalink }}">`, "", []string{"TestSEORedirects"}},
	{"a tag page takes its section's title", "layouts/_partials/head.html",
		`{{- if eq .Kind "term" }}{{ $titleBase = printf "Posts tagged %s" .Title }}` +
			`{{ end }}`,
		"", []string{"TestSEOTitles"}},
	{"long titles keep the site suffix", "layouts/_partials/head.html",
		`(gt (strings.RuneCount $pageTitle) 60)`,
		`false`, []string{"TestSEOTitles"}},
	{"the menu links the fixture page", "layouts/_partials/navigation-data.html",
		`"url" "/maxims/"`, `"url" "/kitchen-sink/"`, []string{"TestSEOIndexing"}},
	{"a script turns every page noindex", "assets/js/site.js",
		"\ninitThemeSwitcher()\n",
		"\ndocument.querySelector('meta[name=\"robots\"]').content = \"noindex\"\n" +
			"initThemeSwitcher()\n",
		[]string{"TestSEORenderedPage"}},
	{"a script turns one section's posts noindex", "assets/js/site.js",
		"\ninitThemeSwitcher()\n",
		"\n" + `if (location.pathname.startsWith("/python/")) document.querySelector('meta[name="robots"]').content = "noindex"` + "\ninitThemeSwitcher()\n",
		[]string{"TestSEORenderedPage"}},
	{"a script points the canonical at home", "assets/js/site.js",
		"\ninitThemeSwitcher()\n",
		"\n" + `document.querySelector('link[rel="canonical"]').href = "/"` + "\ninitThemeSwitcher()\n",
		[]string{"TestSEORenderedPage"}},
	{"a script redirects the archive", "assets/js/site.js",
		"\ninitThemeSwitcher()\n",
		"\n" + `if (location.pathname === "/archive/") location.replace("/")` + "\ninitThemeSwitcher()\n",
		[]string{"TestSEORenderedPage"}},
	{"a stray element closes the head early", "layouts/_partials/head.html",
		`<meta name="author" content="{{ site.Params.author }}">`,
		`<meta name="author" content="{{ site.Params.author }}">` +
			`<span hidden></span>`,
		[]string{"TestSEOHead"}},
	{"a second canonical in capitals points at home", "layouts/_partials/head.html",
		`<link rel="canonical" href="{{ $permalink }}">`,
		`<link rel="canonical" href="{{ $permalink }}">` +
			`<link rel="Canonical" href="{{ site.BaseURL }}">`,
		[]string{"TestSEOHead"}},
	{"the main text is kept out of snippets", "layouts/baseof.html",
		`<main id="main" tabindex="-1">`,
		`<main id="main" tabindex="-1" data-nosnippet>`,
		[]string{"TestSEOHead"}},
	{"archive links turn nofollow", "layouts/archives.html",
		`<a class="archive-title" href`,
		`<a class="archive-title" rel="nofollow" href`,
		[]string{"TestSEOReachability"}},
	{"menu links turn nofollow", "layouts/_partials/nav-link.html",
		`<a href="{{ .url }}"`,
		`<a rel="nofollow" href="{{ .url }}"`,
		[]string{"TestSEOReachability"}},
	{"lists lose the next-page link", "layouts/_partials/pagination.html",
		`{{- if $p.HasNext }}`,
		`{{- if false }}`,
		[]string{"TestSEOReachability"}},
	{"a page is linked from nowhere", "content/uses.md",
		"",
		"---\ntitle: Uses\ndescription: What I use.\n---\n\nText.\n",
		[]string{"TestSEOReachability"}},
	{"a published alias is dropped", "content/misc/dns_record_to_share_text.md",
		"aliases:\n    - /misc/dns_record_to_share_text/\n", "aliases: []\n",
		[]string{"TestSEORedirects"}},
	{"a googlebot-news meta says none", "layouts/_partials/head.html",
		`<meta name="author" content="{{ site.Params.author }}">`,
		`<meta name="author" content="{{ site.Params.author }}">` +
			`<meta name="googlebot-news" content="nosnippet, none">`,
		[]string{"TestSEOIndexing"}},
	{"the home page loses a hub link", "layouts/_partials/navigation-data.html",
		"$appearances $blogroll $maxims)", "$appearances $blogroll)",
		[]string{"TestSEOFindability"}},
	{"a section of posts leaves the config", "hugo.yaml", "    - zephyr\n", "",
		[]string{"TestSEOFindability"}},
	{"tag pages stop rendering", "hugo.yaml", "taxonomies:\n  tag: tags\n",
		"disableKinds: [term]\ntaxonomies:\n  tag: tags\n", []string{"TestSEOFindability"}},
	{"the theme applies after the first paint", "layouts/_partials/theme-bootstrap.html",
		"<script>", `<script type="module">`, []string{"TestTheme"}},
	{"every copy button copies the first block", "assets/js/copy-code.js",
		`button?.closest(".codeblock")?.querySelector("code")`,
		`button && document.querySelector(".codeblock code")`, []string{"TestCodeBlocks"}},
	{"copy buttons hide on touch screens", "assets/css/prose.css",
		"@media (hover: hover) {\n    opacity: 0;",
		"@media (hover: hover), (hover: none) {\n    opacity: 0;",
		[]string{"TestCodeBlocks"}},
	{"hovering a block no longer shows its copy button", "assets/css/prose.css",
		".codeblock:hover &,\n    ", "",
		[]string{"TestCodeBlocks"}},
	{"the Mermaid hash does not match the file", "layouts/_partials/site-scripts.html",
		`data-mermaid-integrity="sha384-`, `data-mermaid-integrity="sha384-A`,
		[]string{"TestMermaid"}},
	{"the diagram draws a card inside its card", "assets/css/prose.css",
		"div.mermaid {\n  margin", ".mermaid {\n  margin", []string{"TestMermaid"}},
	{"Enter opens the first result, not the active one", "assets/js/command-palette.js",
		"const item = options()[active]", "const item = options()[0]",
		[]string{"TestCommandPalette"}},
	{"the search input zooms iOS", "assets/css/command-palette.css",
		"font-size: max(16px, 1em);", "font-size: 15px;", []string{"TestCommandPalette"}},
	{"shortcuts fire while typing", "assets/js/command-palette.js",
		`"a, button, input, textarea, select, [contenteditable]"`, `"a, button"`,
		[]string{"TestKeyboardShortcuts"}},
	{"the header sticks to the top", "assets/css/layout.css",
		".site-header {\n  position: relative;",
		".site-header {\n  position: sticky;\n  top: 0;",
		[]string{"TestResponsiveLayout"}},
	{"the footer floats over the page", "assets/css/layout.css",
		".site-footer {\n  display: flex;",
		".site-footer {\n  position: fixed;\n  inset: auto 0 0;\n  display: flex;",
		[]string{"TestResponsiveLayout"}},
	{"the hero art shows on phones", "assets/css/home.css",
		"  @media (width <= 640px) {\n    display: none;\n  }\n", "",
		[]string{"TestResponsiveLayout"}},
	{"the focus ring disappears", "assets/css/base.css",
		":focus-visible {\n  outline: 2px solid var(--link);",
		":focus-visible {\n  outline: none;",
		[]string{"TestA11yKeyboard", "TestA11yFocusRing"}},
	{"the highlighted line tint drowns the code", "assets/css/chroma.css",
		"var(--link) 11%, transparent", "var(--link) 40%, transparent",
		[]string{"TestA11yContrast"}},
	{"the code mark drowns the code", "assets/css/chroma.css",
		"var(--link) 18%, transparent", "var(--link) 50%, transparent",
		[]string{"TestA11yContrast"}},
	{"the featured card dates fade", "assets/css/lists.css",
		"color: color-mix(in srgb, var(--bg) 68%, transparent);",
		"color: color-mix(in srgb, var(--bg) 40%, transparent);",
		[]string{"TestA11yContrast"}},
	{"pull quotes fade", "assets/css/prose.css",
		"  color: var(--text);\n  font-size: var(--fs-article);",
		"  color: var(--border-strong);\n  font-size: var(--fs-article);",
		[]string{"TestA11yContrast"}},
	{"theme-color stays light in the dark theme", "assets/js/site.js",
		`themeMeta.content = color`, `themeMeta.content = "#f8f9fb"`, []string{"TestTheme"}},
	{"search renames a section", "assets/js/command-palette.js",
		`shards: "Shards"`, `shards: "Note"`, []string{"TestCommandPalette"}},
	{"the dark palette prints", "assets/css/tokens.css",
		"@media screen {", "@media all {", []string{"TestPrint"}},
	{"diagrams keep Mermaid's light theme in the dark", "assets/js/mermaid.js",
		`dark ? "classic-dark" : "classic"`, `"classic"`, []string{"TestMermaid"}},
	{"analytics ignore Do Not Track", "layouts/_partials/analytics.html",
		`navigator.doNotTrack !== "1"`, `navigator.doNotTrack !== "0"`,
		[]string{"TestAnalytics"}},
	{"the focus ring turns transparent", "assets/css/base.css",
		":focus-visible {\n  outline: 2px solid var(--link);",
		":focus-visible {\n  outline: 2px solid transparent;",
		[]string{"TestA11yKeyboard", "TestA11yFocusRing"}},
	{"dark added diff rows fade", "assets/css/chroma.css",
		"--code-added: #c8f0cd;", "--code-added: #3a6a40;", []string{"TestA11yContrast"}},
}

func main() {
	noSnapshots := flag.Bool("no-snapshots", false,
		"leave out the snapshot tests, so the run needs no Docker")
	flag.Parse()

	// Under a git hook these point git at the real repo, even inside the copy.
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		os.Unsetenv(name)
	}
	// A stop signal ends the running command, so mutate returns and removes the
	// copy. "go run" passes on Ctrl-C but not SIGTERM; make test-mutations runs
	// the built tool, which gets both.
	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if err := mutate(ctx, *noSnapshots); err != nil {
		fmt.Fprintln(os.Stderr, "mutate:", err)
		os.Exit(1)
	}
}

// mutate runs every mutant in a temporary copy of the repo in the current
// directory and returns an error unless each one is killed.
func mutate(ctx context.Context, noSnapshots bool) (err error) {
	selected := mutants
	if noSnapshots {
		selected = withoutSnapshots(mutants)
		fmt.Printf("skipped %d mutant(s) only the snapshot tests kill\n",
			len(mutants)-len(selected))
	}
	// A stale mutant fails here, before the long run starts.
	var all []string
	for _, m := range selected {
		if _, _, err := mutation(m); err != nil {
			return fmt.Errorf("%s: %s: %w", m.name, m.file, err)
		}
		for _, name := range m.killedBy {
			if !slices.Contains(all, name) {
				all = append(all, name)
			}
		}
	}

	dir, err := os.MkdirTemp("", "mutate-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	if err := copyRepo(ctx, dir); err != nil {
		return fmt.Errorf("copy the repo: %w", err)
	}
	// Every path below is relative, so from here on only the copy changes.
	if err := os.Chdir(dir); err != nil {
		return err
	}
	fmt.Println("working in", dir)

	if err := build(ctx); err != nil {
		return fmt.Errorf("clean build failed: %w", err)
	}
	if out, err := runTests(ctx, all); err != nil {
		return fmt.Errorf("the tests must pass before mutating; fix them first:\n%s", out)
	}

	var survived []string
	for _, m := range selected {
		out, err := tryMutant(ctx, m)
		if err != nil {
			return fmt.Errorf("%s: %w", m.name, err)
		}
		// Only the named tests failing counts: a run that fails elsewhere,
		// say with Docker down, proves nothing.
		passed := slices.DeleteFunc(slices.Clone(m.killedBy),
			func(name string) bool { return failed(out, name) })
		if len(passed) == 0 {
			fmt.Printf("killed    %s\n", m.name)
			continue
		}
		fmt.Printf("SURVIVED  %s (%s passed)\n", m.name, strings.Join(passed, ", "))
		survived = append(survived, m.name)
	}
	if len(survived) > 0 {
		return fmt.Errorf("%d mutant(s) survived: %s",
			len(survived), strings.Join(survived, "; "))
	}
	fmt.Printf("killed all %d mutants\n", len(selected))
	return nil
}

// tryMutant applies m, builds, runs the tests that should kill it, restores
// the file and returns the test output. A run that fails without any of those
// tests failing is an error.
func tryMutant(ctx context.Context, m mutant) (out string, err error) {
	mutated, undo, err := mutation(m)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(m.file, mutated, 0o644); err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, undo()) }()
	if err := build(ctx); err != nil {
		return "", fmt.Errorf("build failed: %w", err)
	}
	out, testErr := runTests(ctx, m.killedBy)
	anyFailed := slices.ContainsFunc(m.killedBy,
		func(name string) bool { return failed(out, name) })
	if testErr != nil && !anyFailed {
		return "", fmt.Errorf("the run failed, but not in %s:\n%s",
			strings.Join(m.killedBy, ", "), out)
	}
	return out, ctx.Err()
}

// copyRepo copies the repo in the current directory to dir: every file git
// tracks or would track, as it is on disk. The copy is one commit of its own,
// since a mutant that dates pages from git needs a history to read.
func copyRepo(ctx context.Context, dir string) error {
	list, err := exec.CommandContext(ctx, "git", "ls-files", "-z",
		"--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		return fmt.Errorf("git ls-files: %w", err)
	}
	for file := range strings.SplitSeq(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		content, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted, but not yet committed
		}
		if err != nil {
			return err
		}
		target := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, content, 0o644); err != nil {
			return err
		}
	}
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"add", "--all"},
		{"-c", "user.name=mutate", "-c", "user.email=mutate@localhost",
			"-c", "commit.gpgsign=false", "commit", "--quiet", "--no-verify", "-m", "copy"},
	} {
		command := append([]string{"git", "-C", dir}, args...)
		if out, err := run(ctx, command); err != nil {
			return fmt.Errorf("git %s: %w\n%s", args[0], err, out)
		}
	}
	return nil
}

// withoutSnapshots drops the snapshot tests from every mutant and the mutants
// that only they kill.
func withoutSnapshots(all []mutant) []mutant {
	var kept []mutant
	for _, m := range all {
		m.killedBy = slices.DeleteFunc(slices.Clone(m.killedBy), isSnapshot)
		if len(m.killedBy) > 0 {
			kept = append(kept, m)
		}
	}
	return kept
}

func isSnapshot(name string) bool { return name == visual }

// mutation returns the mutated content of m.file and the undo that restores
// the file, or removes it when the mutant creates it.
func mutation(m mutant) (mutated []byte, undo func() error, err error) {
	original, err := os.ReadFile(m.file)
	if m.find == "" {
		if err == nil {
			return nil, nil, errors.New("the mutant creates this file, but it exists")
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
		return []byte(m.replace), func() error { return os.Remove(m.file) }, nil
	}
	if err != nil {
		return nil, nil, err
	}
	src, err := applyMutation(string(original), m.find, m.replace)
	if err != nil {
		return nil, nil, err
	}
	return []byte(src), func() error { return os.WriteFile(m.file, original, 0o644) }, nil
}

// applyMutation replaces find with replace, requiring exactly one match so a
// mutant never silently stops applying after the sources change.
func applyMutation(src, find, replace string) (string, error) {
	if n := strings.Count(src, find); n != 1 {
		return "", fmt.Errorf(
			"mutant text must match exactly once, found %d; update the mutant", n)
	}
	return strings.Replace(src, find, replace, 1), nil
}

// failed reports whether out shows the test function name failing.
func failed(out, name string) bool { return strings.Contains(out, "--- FAIL: "+name+" ") }

func build(ctx context.Context) error {
	out, err := run(ctx, []string{"make", "build"})
	if err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	return nil
}

// runTests runs the named tests: snapshot tests in the container, the rest
// with go test. It returns their combined output and the first error.
func runTests(ctx context.Context, names []string) (string, error) {
	var snapshots, host []string
	for _, name := range names {
		if isSnapshot(name) {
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
		{host, func(run string) []string {
			return []string{"go", "test", "-count=1", "-run", run, "./tests"}
		}},
		{snapshots, func(run string) []string {
			// make expands the value, so its $ is written $$.
			pattern := "SNAPSHOTS=" + strings.ReplaceAll(run, "$", "$$")
			return []string{"make", "-o", "build", "test-snapshots", pattern}
		}},
	} {
		if len(group.names) == 0 {
			continue
		}
		o, err := run(ctx, group.command("^("+strings.Join(group.names, "|")+")$"))
		out.WriteString(o)
		if firstErr == nil {
			firstErr = err
		}
	}
	return out.String(), firstErr
}

// run runs command and returns its combined output. After commandTimeout or
// with ctx it stops the command and everything the command started, so nothing
// writes to the copy while it is removed.
func run(ctx context.Context, command []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// SIGTERM first: docker run needs it to stop its container.
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil && cmd.Process != nil {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // whatever ignored SIGTERM
	}
	return string(out), err
}
