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
	// muted text slip through (see make drills-visual). A pixel changed when
	// a channel moves more than the tolerance (of 255); the shot fails when
	// more than the ratio of pixels changed.
	visualChannelTolerance = 8
	visualMaxDiffRatio     = 0.00001
)

type visualTarget struct {
	snapshotTarget
	fullPage bool     // false keeps the shot to the first viewport
	mask     []string // content that changes as posts are written
}

var visualTargets = []visualTarget{
	{name: "home", path: "/", mask: []string{".post-list"}},
	{name: "post", path: "/go/rate-limiting-via-nginx/", mask: []string{".article-content"}},
	{name: "fixture", path: "/kitchen-sink/", fullPage: true},
	{name: "palette", path: "/", state: "palette", mask: []string{".post-list"}},
	{name: "menu", path: "/", state: "menu", mask: []string{".post-list"}},
}

func TestVisualSnapshot(t *testing.T) {
	requireSnapshotContainer(t)
	must(t, os.MkdirAll(visualOutDir, 0o755))
	for _, target := range visualTargets {
		eachSnapshotVariant(t, target.snapshotTarget, func(t *testing.T, width int, theme string) {
			name := fmt.Sprintf("%s-%s-%d", target.name, theme, width)
			shot := captureScreenshot(t, target, width, theme)
			baseline := filepath.Join(visualBaselineDir, name+".png")
			if updatingGoldens() {
				must(t, os.WriteFile(baseline, shot, 0o644))
				return
			}
			want, err := os.ReadFile(baseline)
			if err != nil {
				t.Fatalf("read baseline: %v; a human runs make update-snapshots", err)
			}
			changed, total, diff, err := diffImages(want, shot)
			must(t, err)
			if changed == 0 || (diff != nil && float64(changed)/float64(total) <= visualMaxDiffRatio) {
				return
			}
			actualPath := filepath.Join(visualOutDir, name+"-actual.png")
			must(t, os.WriteFile(actualPath, shot, 0o644))
			msg := fmt.Sprintf("%s size changed from %s; actual: tests/%s", name, baseline, actualPath)
			if diff != nil {
				diffPath := filepath.Join(visualOutDir, name+"-diff.png")
				must(t, os.WriteFile(diffPath, diff, 0o644))
				msg = fmt.Sprintf("%s differs from %s: %d of %d pixels changed; actual: tests/%s, diff: tests/%s",
					name, baseline, changed, total, actualPath, diffPath)
			}
			t.Fatal(msg + ". If the change is intended, a human runs make update-snapshots.")
		})
	}
}

func captureScreenshot(t *testing.T, target visualTarget, width int, theme string) []byte {
	t.Helper()
	page := openSnapshot(t, target.path, target.state, width, theme)
	_, err := page.Evaluate(`() => Promise.all([...document.images].map(img => {
		img.loading = "eager";
		return img.decode().catch(() => {});
	}))`)
	must(t, err)

	// The copyright year ticks over every January.
	masks := []playwright.Locator{page.Locator(".footer-byline > span:first-child")}
	for _, sel := range target.mask {
		masks = append(masks, page.Locator(sel))
	}
	opts := playwright.PageScreenshotOptions{
		Animations: playwright.ScreenshotAnimationsDisabled,
		Caret:      playwright.ScreenshotCaretHide,
		Mask:       masks,
		Scale:      playwright.ScreenshotScaleCss,
	}
	if target.fullPage {
		height := min(evalJSON[float64](t, page, `() => document.documentElement.scrollHeight`), visualMaxHeight)
		opts.FullPage = new(true)
		opts.Clip = &playwright.Rect{Width: float64(width), Height: height}
	}
	shot, err := page.Screenshot(opts)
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
	wb, gb := want.Bounds(), got.Bounds()
	if wb.Size() != gb.Size() {
		n := max(wb.Dx()*wb.Dy(), gb.Dx()*gb.Dy())
		return n, n, nil, nil
	}
	out := image.NewRGBA(image.Rect(0, 0, wb.Dx(), wb.Dy()))
	for y := range wb.Dy() {
		for x := range wb.Dx() {
			wr, wg, wbl, _ := want.At(wb.Min.X+x, wb.Min.Y+y).RGBA()
			gr, gg, gbl, _ := got.At(gb.Min.X+x, gb.Min.Y+y).RGBA()
			if max(channelDelta(wr, gr), channelDelta(wg, gg), channelDelta(wbl, gbl)) > visualChannelTolerance {
				changed++
				out.Set(x, y, color.RGBA{R: 255, A: 255})
				continue
			}
			gray := uint8((wr + wg + wbl) / 3 >> 8)
			out.Set(x, y, color.RGBA{R: gray/4 + 191, G: gray/4 + 191, B: gray/4 + 191, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return 0, 0, nil, err
	}
	return changed, wb.Dx() * wb.Dy(), buf.Bytes(), nil
}

// channelDelta returns the 8-bit distance between two 16-bit channel values.
func channelDelta(a, b uint32) uint32 { return max(a, b)>>8 - min(a, b)>>8 }
