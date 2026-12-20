// Generate the brand badge, favicon and OG cover. Default run renders a proof
// sheet of badge candidates (sizes 16-128 on light/dark) and a cover mock into
// .cache/ogimage/. `-final <variant>` renders the shipping cover at 4080x2142,
// optimizes it, names it cover-<sha256-12>.png and writes that variant's badge.
// `-favicon` rewrites static/favicon.{svg,png}; `-hero` rewrites the hero-mark
// partial.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mxschmitt/playwright-go"
)

const (
	ink   = "#0a0a0a" // badge tile + carve
	paper = "#ffffff" // badge filler disc; the favicon's vase
)

var variants = []string{"ripple", "wake", "spiral", "particles"}

// the badge hero-mark.html carries
const heroVariant = "wake"

// badge filler-disc geometry; the hero mark's crop derives from it
const discC, discR = 256, 204

func main() {
	final := flag.String("final", "", "variant to render as the shipping cover")
	favOnly := flag.Bool("favicon", false, "render the favicons only (leaves the cover alone)")
	hero := flag.Bool("hero", false, "rewrite the landing hero's wake-mark partial, nothing else")
	flag.Parse()

	if *final != "" && !slices.Contains(variants, *final) {
		log.Fatalf("unknown variant %q; valid: %s", *final, strings.Join(variants, ", "))
	}

	if *hero {
		writeHeroPartials()
		return
	}

	outDir := ".cache/ogimage"
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		log.Fatal(err)
	}
	for _, f := range []string{"geist-latin.woff2", "geist-mono-latin.woff2"} {
		raw, err := os.ReadFile(filepath.Join("static/fonts", f))
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(outDir, f), raw, 0o644); err != nil {
			log.Fatal(err)
		}
	}

	pw, err := playwright.Run()
	if err != nil {
		log.Fatal(err)
	}
	defer pw.Stop()
	browser, err := pw.Chromium.Launch()
	if err != nil {
		log.Fatal(err)
	}
	defer browser.Close()

	if *favOnly {
		writeFavicons(browser, outDir)
		return
	}
	if *final != "" {
		renderFinal(browser, outDir, *final)
		return
	}

	shoot(browser, outDir, "sheet.html", sheetHTML(), 1180, 980, 2, "sheet.png")
	shoot(browser, outDir, "cover.html", coverHTML(), 1200, 630, 2, "cover.png")
	fmt.Println("wrote", outDir+"/sheet.png", "and", outDir+"/cover.png")
}

func renderFinal(browser playwright.Browser, outDir, variant string) {
	// hero-mark.html carries the wake badge; keep it in lockstep.
	if variant == heroVariant {
		writeHeroPartials()
	} else {
		fmt.Println("note: hero partials track", heroVariant, "— left untouched")
	}
	// 1200x630 layout at dsf 3.4 = 4080x2142, the dimensions head.html emits.
	// Favicons are separate; regenerate them with -favicon.
	shoot(browser, outDir, "cover-final.html", coverHTML(), 1200, 630, 3.4, "cover-final.png")

	full := filepath.Join(outDir, "cover-final.png")
	if err := run("oxipng", "-o", "max", "--strip", "safe", full); err != nil {
		log.Fatal(err)
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		log.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	hashed := filepath.Join(outDir, "cover-"+hash[:12]+".png")
	if err := os.WriteFile(hashed, raw, 0o644); err != nil {
		log.Fatal(err)
	}
	writeCrops(full, outDir)
	shoot(browser, outDir, "cover-proof.html", proofHTML("cover-final.png"), 1360, 1420, 2, "cover-proof.png")

	badge := badgeSVG(variant, 512, ink, paper)
	if err := os.WriteFile(filepath.Join(outDir, "badge-"+variant+".svg"), []byte(badge), 0o644); err != nil {
		log.Fatal(err)
	}

	fmt.Println("cover:", hashed)
	fmt.Println("sha256:", hash)
}

// Site dark-mode tokens (assets/css/tokens.css); the favicon and cover use them.
const (
	night      = "#1a2230" // --bg
	nightText  = "#e4e8ef" // --text
	nightLine  = "#2c3747" // --border
	nightCross = "#6b7a90" // --grid-cross
)

// vasePath is Rubin's vase in a 512 box (rim y=58, foot y=456), shared by the
// favicon and the cover so the two marks are the same drawing.
const vasePath = "M128.0 58.0H384.0C382.0 60.3 376.3 64.3 372.0 72.0C367.7 79.7 362.3 92.7 358.0 104.0C353.7 115.3 346.3 130.3 346.0 140.0C345.7 149.7 357.3 154.7 356.0 162.0C354.7 169.3 348.0 176.7 338.0 184.0C328.0 191.3 301.3 199.7 296.0 206.0C290.7 212.3 299.3 217.0 306.0 222.0C312.7 227.0 334.0 230.7 336.0 236.0C338.0 241.3 318.0 248.3 318.0 254.0C318.0 259.7 336.0 264.0 336.0 270.0C336.0 276.0 319.7 282.3 318.0 290.0C316.3 297.7 320.0 306.0 326.0 316.0C332.0 326.0 346.7 337.3 354.0 350.0C361.3 362.7 365.7 377.0 370.0 392.0C374.3 407.0 378.0 429.3 380.0 440.0C382.0 450.7 381.7 453.3 382.0 456.0H130.0C130.3 453.3 130.0 450.7 132.0 440.0C134.0 429.3 137.7 407.0 142.0 392.0C146.3 377.0 150.7 362.7 158.0 350.0C165.3 337.3 180.0 326.0 186.0 316.0C192.0 306.0 195.7 297.7 194.0 290.0C192.3 282.3 176.0 276.0 176.0 270.0C176.0 264.0 194.0 259.7 194.0 254.0C194.0 248.3 174.0 241.3 176.0 236.0C178.0 230.7 199.3 227.0 206.0 222.0C212.7 217.0 221.3 212.3 216.0 206.0C210.7 199.7 184.0 191.3 174.0 184.0C164.0 176.7 157.3 169.3 156.0 162.0C154.7 154.7 166.3 149.7 166.0 140.0C165.7 130.3 158.3 115.3 154.0 104.0C149.7 92.7 144.3 79.7 140.0 72.0C135.7 64.3 130.0 60.3 128.0 58.0Z"

// faviconSVG is Rubin's vase: a white vase on a night-blue disc whose edges are two
// faces in profile, each the other's reflection. The disc matches the round
// chip search results draw favicons in; the vase reads down to 16px.
func faviconSVG() string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="512" height="512" viewBox="0 0 512 512" role="img" aria-labelledby="t">
  <title id="t">rednafi.com</title>
  <circle cx="256" cy="256" r="256" fill="` + night + `"/>
  <path fill="` + paper + `" d="` + vasePath + `"/>
</svg>`
}

// writeFavicons overwrites static/favicon.{svg,png} with the favicon mark; the
// PNG keeps the transparency around the disc.
func writeFavicons(browser playwright.Browser, outDir string) {
	svg := faviconSVG()
	if err := os.WriteFile("static/favicon.svg", []byte(svg+"\n"), 0o644); err != nil {
		log.Fatal(err)
	}

	html := `<!doctype html><meta charset="utf-8">
<style>* { margin: 0; } body { width: 512px; height: 512px; background: transparent; }</style>
<body>` + svg + `</body>`
	htmlPath := filepath.Join(outDir, "favicon.html")
	if err := os.WriteFile(htmlPath, []byte(html), 0o644); err != nil {
		log.Fatal(err)
	}
	abs, err := filepath.Abs(htmlPath)
	if err != nil {
		log.Fatal(err)
	}
	ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{
		Viewport:          &playwright.Size{Width: 512, Height: 512},
		DeviceScaleFactor: playwright.Float(2),
	})
	if err != nil {
		log.Fatal(err)
	}
	defer ctx.Close()
	page, err := ctx.NewPage()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := page.Goto("file://" + abs); err != nil {
		log.Fatal(err)
	}
	if _, err := page.Screenshot(playwright.PageScreenshotOptions{
		Path:           new("static/favicon.png"),
		OmitBackground: new(true),
	}); err != nil {
		log.Fatal(err)
	}
	if err := run("oxipng", "-o", "max", "--strip", "safe", "static/favicon.png"); err != nil {
		log.Fatal(err)
	}
	fmt.Println("favicon: static/favicon.svg static/favicon.png")
}

// writeCrops emits pixel-exact center crops at every aspect ratio social
// cards use. Ratios wider than the 1.91:1 source (2:1) trim height; narrower
// ones (16:9 down to 1:1) trim width.
func writeCrops(coverPath, outDir string) {
	f, err := os.Open(coverPath)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		log.Fatal(err)
	}
	b := img.Bounds()
	sub, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		log.Fatal("cover image does not support cropping")
	}
	ratios := map[string]float64{
		"crop-2x1.png":  2,        // x/twitter large card
		"crop-16x9.png": 16.0 / 9, // google discover, embeds
		"crop-3x2.png":  3.0 / 2,  //
		"crop-4x3.png":  4.0 / 3,  //
		"crop-1x1.png":  1,        // whatsapp/imessage thumbs
	}
	for name, ratio := range ratios {
		w, h := b.Dx(), int(float64(b.Dx())/ratio)
		if h > b.Dy() {
			w, h = int(float64(b.Dy())*ratio), b.Dy()
		}
		x0 := b.Min.X + (b.Dx()-w)/2
		y0 := b.Min.Y + (b.Dy()-h)/2
		out, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			log.Fatal(err)
		}
		if err := png.Encode(out, sub.SubImage(image.Rect(x0, y0, x0+w, y0+h))); err != nil {
			log.Fatal(err)
		}
		if err := out.Close(); err != nil {
			log.Fatal(err)
		}
	}
}

// proofHTML frames the final cover the way platforms render it: center-crop
// (object-fit: cover) at each card ratio, at feed size and thumbnail size,
// so sharpness and crop safety are checked in one screenshot.
func proofHTML(coverName string) string {
	type frame struct {
		label string
		w, h  int
	}
	cards := []frame{
		{"1.91:1 og · facebook/linkedin/slack", 640, 335},
		{"2:1 x large card", 640, 320},
		{"16:9 discover/discord", 640, 360},
		{"3:2", 540, 360},
		{"4:3", 440, 330},
		{"1:1 whatsapp/imessage", 335, 335},
	}
	thumbs := []frame{
		{"1.91:1 · 200w", 200, 105},
		{"2:1 · 200w", 200, 100},
		{"16:9 · 200w", 200, 113},
		{"4:3 · 160w", 160, 120},
		{"1:1 · 120w", 120, 120},
		{"1.91:1 · 96w timeline", 96, 50},
	}
	var b strings.Builder
	b.WriteString(`<!doctype html>
<meta charset="utf-8">
<style>
  * { margin: 0; box-sizing: border-box; }
  body { background: #e5e5e5; font: 12px/1.4 monospace; color: #333; padding: 20px; }
  .row { display: flex; flex-wrap: wrap; gap: 20px; align-items: flex-start; margin-bottom: 20px; }
  figure { display: flex; flex-direction: column; gap: 4px; }
  img { display: block; object-fit: cover; object-position: center; border-radius: 8px; }
</style>
<body>`)
	for _, group := range [][]frame{cards, thumbs} {
		b.WriteString(`<div class="row">`)
		for _, fr := range group {
			fmt.Fprintf(&b, `<figure><img src=%q width="%d" height="%d"><figcaption>%s</figcaption></figure>`,
				coverName, fr.w, fr.h, fr.label)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</body>`)
	return b.String()
}

func shoot(browser playwright.Browser, outDir, htmlName, html string, w, h int, dsf float64, outName string) {
	htmlPath := filepath.Join(outDir, htmlName)
	if err := os.WriteFile(htmlPath, []byte(html), 0o644); err != nil {
		log.Fatal(err)
	}
	abs, err := filepath.Abs(htmlPath)
	if err != nil {
		log.Fatal(err)
	}
	ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{
		Viewport:          &playwright.Size{Width: w, Height: h},
		DeviceScaleFactor: new(dsf),
	})
	if err != nil {
		log.Fatal(err)
	}
	defer ctx.Close()
	page, err := ctx.NewPage()
	if err != nil {
		log.Fatal(err)
	}
	if _, err := page.Goto("file://" + abs); err != nil {
		log.Fatal(err)
	}
	if _, err := page.Evaluate(`async () => { await document.fonts.ready; }`); err != nil {
		log.Fatal(err)
	}
	if _, err := page.Screenshot(playwright.PageScreenshotOptions{
		Path: new(filepath.Join(outDir, outName)),
	}); err != nil {
		log.Fatal(err)
	}
}

// badgeSVG draws the mark: a tile circle and carve in fg, filler disc in bg.
// Callers pass fg=ink bg=white. All geometry is primitives in a 512 viewBox;
// size is the rendered width. The favicon is the vase in faviconSVG, not a badge.
func badgeSVG(variant string, size int, fg, bg string) string {
	var carve string
	switch variant {
	case "ripple":
		// rings spreading from a low pole, clipped by the disc: a drop hitting
		// still water.
		carve = `<g clip-path="url(#disc)" fill="none" stroke="` + fg + `" stroke-width="26">
      <circle cx="256" cy="322" r="28" fill="` + fg + `" stroke="none"/>
      <circle cx="256" cy="322" r="88"/>
      <circle cx="256" cy="322" r="148"/>
      <circle cx="256" cy="322" r="208"/>
    </g>`
	case "wake":
		carve = `<g clip-path="url(#disc)" fill="` + fg + `">` + wakeStripRects() + `</g>`
	case "spiral":
		carve = `<path d="` + spiralPath(300, 256, 256) + `" fill="none" stroke="` + fg +
			`" stroke-width="34" stroke-linecap="round"/>`
	case "particles":
		// three phi-scaled particles cascading through the disc.
		carve = `<g fill="` + fg + `">
      <circle cx="190" cy="298" r="54"/>
      <circle cx="298" cy="252" r="33"/>
      <circle cx="356" cy="198" r="20"/>
    </g>`
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 512 512">
  <defs><clipPath id="disc"><circle cx="256" cy="256" r="204"/></clipPath></defs>
  <circle cx="256" cy="256" r="256" fill="%s"/>
  <circle cx="256" cy="256" r="204" fill="%s"/>
  %s
</svg>`, size, size, fg, bg, carve)
}

// spiralPath returns a golden (logarithmic) spiral polyline, bbox-centered at
// (cx, cy) and scaled so its longest side is fit pixels.
func spiralPath(fit, cx, cy float64) string {
	const b = 0.30635 // ln(phi) / (pi/2): golden growth per quarter turn
	const turns = 2.25
	n := 480
	xs, ys := make([]float64, n+1), make([]float64, n+1)
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for i := 0; i <= n; i++ {
		th := turns * 2 * math.Pi * float64(i) / float64(n)
		r := math.Exp(b * th)
		xs[i], ys[i] = r*math.Cos(th), -r*math.Sin(th)
		minX, maxX = math.Min(minX, xs[i]), math.Max(maxX, xs[i])
		minY, maxY = math.Min(minY, ys[i]), math.Max(maxY, ys[i])
	}
	scale := fit / math.Max(maxX-minX, maxY-minY)
	offX := cx - (minX+maxX)/2*scale
	offY := cy - (minY+maxY)/2*scale
	var d strings.Builder
	for i := 0; i <= n; i++ {
		cmd := "L"
		if i == 0 {
			cmd = "M"
		}
		fmt.Fprintf(&d, "%s%.1f %.1f", cmd, xs[i]*scale+offX, ys[i]*scale+offY)
	}
	return d.String()
}

// wakeStripRects returns the wake carve: fading reflection strips below the waterline.
func wakeStripRects() string {
	var rects strings.Builder
	y, gap := 298.0, 13.0
	for y < 460 {
		rects.WriteString(fmt.Sprintf(`<rect x="0" y="%.0f" width="512" height="%.0f"/>`, y, gap))
		strip := 27.0 - (y-298.0)*0.13
		if strip < 6 {
			strip = 6
		}
		y += gap + strip
		gap *= 1.28
	}
	return rects.String()
}

type heroPartial struct {
	path, svg string
}

// heroPartials builds the hero-mark partial from the badge geometry; a test
// asserts the committed file matches, so the mark can't drift.
func heroPartials() []heroPartial {
	header := "{{- /* generated by scripts/ogimage (-hero, and on -final " + heroVariant + "); do not edit */}}\n"
	mark := header + fmt.Sprintf(`<svg class="hero__mark" viewBox="%[1]d %[1]d %[2]d %[2]d" width="80" height="80" aria-hidden="true">
  <defs><clipPath id="hero-wake"><circle cx="%[3]d" cy="%[3]d" r="%[4]d"/></clipPath></defs>
  <circle cx="%[3]d" cy="%[3]d" r="%[4]d" fill="currentColor"/>
  <g clip-path="url(#hero-wake)">%[5]s</g>
</svg>
`, discC-discR, 2*discR, discC, discR, wakeStripRects())
	return []heroPartial{
		{"layouts/partials/hero-mark.html", mark},
	}
}

func writeHeroPartials() {
	for _, f := range heroPartials() {
		if err := os.WriteFile(f.path, []byte(f.svg), 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Println("wrote", f.path)
	}
}

// coverHTML is the shared social card: the vase over the site's name inside
// the grid frame and top light of the dark theme. Everything sits in the
// centre 630px so square crops keep it whole.
func coverHTML() string {
	return `<!doctype html>
<meta charset="utf-8">
<style>
  @font-face { font-family: Geist; src: url("geist-latin.woff2") format("woff2"); font-weight: 100 900; }
  * { margin: 0; }
  body {
    width: 1200px; height: 630px; position: relative; overflow: hidden;
    background: linear-gradient(rgb(108 182 255 / 0.07), rgb(108 182 255 / 0.03) 260px, transparent 560px), ` + night + `;
    font-family: Geist, sans-serif; text-rendering: optimizeLegibility;
  }
  .rule, .rail, .cross, .vase, h1 { position: absolute; }
  .rule { left: 0; right: 0; height: 1px; background: ` + nightLine + `; }
  .rail { top: 0; bottom: 0; width: 1px; background: ` + nightLine + `; }
  .cross {
    width: 21px; height: 21px; translate: -10px -10px;
    background:
      linear-gradient(` + nightCross + `, ` + nightCross + `) 10px 0 / 1px 21px no-repeat,
      linear-gradient(` + nightCross + `, ` + nightCross + `) 0 10px / 21px 1px no-repeat;
  }
  .vase { left: 389px; top: 107px; }
  h1 {
    left: 0; right: 0; top: 470px; text-align: center; color: ` + nightText + `;
    font-size: 40px; font-weight: 500; letter-spacing: -0.03em; line-height: 1;
  }
</style>
<body>
  <div class="rule" style="top: 64px"></div>
  <div class="rule" style="top: 566px"></div>
  <div class="rail" style="left: 88px"></div>
  <div class="rail" style="left: 1112px"></div>
  <div class="cross" style="left: 88px; top: 64px"></div>
  <div class="cross" style="left: 1112px; top: 566px"></div>
  <svg class="vase" width="422" height="330" viewBox="0 58 512 400" aria-hidden="true"><path fill="` + nightText + `" d="` + vasePath + `"/></svg>
  <h1>Redowan&rsquo;s Reflections</h1>
</body>`
}

// sheetHTML lays every variant out at 128/64/32/16 on light and dark tiles.
func sheetHTML() string {
	var rows strings.Builder
	for _, v := range variants {
		rows.WriteString(`<div class="row"><div class="label">` + v + `</div>`)
		for _, bg := range []string{"#ffffff", ink} {
			rows.WriteString(`<div class="tile" style="background:` + bg + `">`)
			for _, size := range []int{128, 64, 32, 16} {
				rows.WriteString(badgeSVG(v, size, ink, paper))
			}
			rows.WriteString(`</div>`)
		}
		rows.WriteString(`</div>`)
	}
	return `<!doctype html>
<meta charset="utf-8">
<style>
  @font-face { font-family: "Geist Mono"; src: url("geist-mono-latin.woff2") format("woff2"); font-weight: 100 900; }
  * { margin: 0; box-sizing: border-box; }
  body { background: #888; padding: 24px; font-family: "Geist Mono", monospace; }
  .row { display: flex; align-items: center; gap: 16px; margin-bottom: 24px; }
  .label { width: 100px; font-size: 14px; }
  .tile { display: flex; align-items: center; gap: 20px; padding: 20px; border-radius: 8px; }
  svg { display: block; }
</style>
<body>` + rows.String() + `</body>`
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
