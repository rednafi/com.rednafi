package site_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/mxschmitt/playwright-go"
)

// The screenshot snapshot compares key pages against approved baselines in
// tests/testdata/visual. Rendering differs by OS, so it only runs inside the
// pinned Playwright container: make test-snapshots (compare) or make
// update-snapshots (refresh baselines; a human approves the new images).
// Targets avoid real content, so writing posts never changes a baseline.

const (
	visualBaselineDir = "testdata/visual"
	visualOutDir      = ".visual-out"
	visualMaxHeight   = 4000
	// The pinned container renders byte-identical shots run to run, so the
	// bounds stay tight: 0.1% let a lost 6px corner radius and a 6% lighter
	// muted text slip through (see make test-mutations). A pixel changed when
	// a channel moves more than the tolerance (of 255); the shot fails when
	// more than the ratio of pixels changed.
	visualChannelTolerance = 8
	visualMaxDiffRatio     = 0.00001
)

type visualTarget struct {
	name, path string
	state      string   // "", "palette" or "menu"; see openOverlay
	fullPage   bool     // false keeps the shot to the first viewport
	mask       []string // content that changes as posts are written
}

var visualTargets = []visualTarget{
	{name: "home", path: "/", mask: []string{".post-list"}},
	{name: "post", path: "/go/rate-limiting-via-nginx/",
		mask: []string{".article-content"}},
	{name: "fixture", path: "/kitchen-sink/", fullPage: true},
	{name: "palette", path: "/", state: "palette", mask: []string{".post-list"}},
	{name: "menu", path: "/", state: "menu", mask: []string{".post-list"}},
}

func TestSnapshotScreens(t *testing.T) {
	if os.Getenv("SNAPSHOTS") != "1" {
		t.Skip("snapshots run only in the pinned container: make test-snapshots")
	}
	must(t, os.MkdirAll(visualOutDir, 0o755))
	for _, target := range visualTargets {
		for _, width := range []int{390, 834, 1440} {
			for _, theme := range []string{"light", "dark"} {
				name := fmt.Sprintf("%s-%s-%d", target.name, theme, width)
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					compareToBaseline(t, name, captureScreenshot(t, target, width, theme))
				})
			}
		}
	}
}

// compareToBaseline fails when shot differs from the approved baseline of
// that name, and writes the shot and a diff image to visualOutDir.
func compareToBaseline(t *testing.T, name string, shot []byte) {
	t.Helper()
	baseline := filepath.Join(visualBaselineDir, name+".png")
	if os.Getenv("UPDATE_GOLDEN") == "1" { // only a human sets this
		must(t, os.WriteFile(baseline, shot, 0o644))
		return
	}
	want, err := os.ReadFile(baseline)
	if err != nil {
		t.Fatalf("read baseline: %v; a human runs make update-snapshots", err)
	}
	changed, total, diff, err := diffImages(want, shot)
	must(t, err)
	changedRatio := float64(changed) / float64(total)
	if changed == 0 || (diff != nil && changedRatio <= visualMaxDiffRatio) {
		return
	}
	actualPath := filepath.Join(visualOutDir, name+"-actual.png")
	must(t, os.WriteFile(actualPath, shot, 0o644))
	message := fmt.Sprintf("%s size changed from %s; actual: tests/%s",
		name, baseline, actualPath)
	if diff != nil {
		diffPath := filepath.Join(visualOutDir, name+"-diff.png")
		must(t, os.WriteFile(diffPath, diff, 0o644))
		message = fmt.Sprintf("%s differs from %s: %d of %d pixels changed; "+
			"actual: tests/%s, diff: tests/%s",
			name, baseline, changed, total, actualPath, diffPath)
	}
	t.Fatal(message + ". If the change is intended, a human runs make update-snapshots.")
}

func captureScreenshot(t *testing.T, target visualTarget, width int, theme string) []byte {
	t.Helper()
	page := open(t, target.path, view{width: width, dark: theme == "dark"})
	_, err := page.Evaluate(`() => document.fonts.ready`)
	must(t, err)
	openOverlay(t, page, target.state)
	settle(t, page)
	_, err = page.Evaluate(`() => Promise.all([...document.images].map(img => {
		img.loading = "eager";
		return img.decode().catch(() => {});
	}))`)
	must(t, err)

	// The copyright year ticks over every January.
	masks := []playwright.Locator{page.Locator(".footer-byline > span:first-child")}
	for _, sel := range target.mask {
		masks = append(masks, page.Locator(sel))
	}
	options := playwright.PageScreenshotOptions{
		Animations: playwright.ScreenshotAnimationsDisabled,
		Caret:      playwright.ScreenshotCaretHide,
		Mask:       masks,
		Scale:      playwright.ScreenshotScaleCss,
	}
	if target.fullPage {
		pageHeight := evalJSON[float64](t, page,
			`() => document.documentElement.scrollHeight`)
		height := min(pageHeight, visualMaxHeight)
		options.FullPage = new(true)
		options.Clip = &playwright.Rect{Width: float64(width), Height: height}
	}
	shot, err := page.Screenshot(options)
	must(t, err)
	return shot
}

// diffImages counts pixels whose channels moved past the tolerance and
// returns a PNG that paints them red over a faded copy of the baseline. A
// size change returns a nil diff with every pixel counted as changed.
func diffImages(wantPNG, gotPNG []byte) (changed, total int, diffPNG []byte, err error) {
	want, err := png.Decode(bytes.NewReader(wantPNG))
	if err != nil {
		return 0, 0, nil, fmt.Errorf("decode baseline: %w", err)
	}
	got, err := png.Decode(bytes.NewReader(gotPNG))
	if err != nil {
		return 0, 0, nil, fmt.Errorf("decode actual: %w", err)
	}
	wantBounds, gotBounds := want.Bounds(), got.Bounds()
	if wantBounds.Size() != gotBounds.Size() {
		pixels := max(wantBounds.Dx()*wantBounds.Dy(), gotBounds.Dx()*gotBounds.Dy())
		return pixels, pixels, nil, nil
	}
	width, height := wantBounds.Dx(), wantBounds.Dy()
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			wantR, wantG, wantB, _ := want.At(wantBounds.Min.X+x, wantBounds.Min.Y+y).RGBA()
			gotR, gotG, gotB, _ := got.At(gotBounds.Min.X+x, gotBounds.Min.Y+y).RGBA()
			delta := max(channelDelta(wantR, gotR), channelDelta(wantG, gotG),
				channelDelta(wantB, gotB))
			if delta > visualChannelTolerance {
				changed++
				out.Set(x, y, color.RGBA{R: 255, A: 255})
				continue
			}
			gray := uint8((wantR + wantG + wantB) / 3 >> 8)
			faded := gray/4 + 191
			out.Set(x, y, color.RGBA{R: faded, G: faded, B: faded, A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, out); err != nil {
		return 0, 0, nil, err
	}
	return changed, width * height, encoded.Bytes(), nil
}

// channelDelta returns the 8-bit distance between two 16-bit channel values.
func channelDelta(a, b uint32) uint32 { return max(a, b)>>8 - min(a, b)>>8 }
