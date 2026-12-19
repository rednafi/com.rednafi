package site_test

import (
	"fmt"
	"testing"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVercelArticleTypographyAndRhythmParity(t *testing.T) {
	for _, viewport := range []playwright.Size{
		{Width: 390, Height: 844},
		{Width: 768, Height: 1024},
		{Width: 960, Height: 1024},
		{Width: 961, Height: 900},
		{Width: 1280, Height: 900},
		{Width: 1440, Height: 900},
	} {
		t.Run(fmt.Sprintf("%dx%d", viewport.Width, viewport.Height), func(t *testing.T) {
			ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{Viewport: &viewport})
			require.NoError(t, err)
			defer ctx.Close()
			page, err := ctx.NewPage()
			require.NoError(t, err)
			goto_(t, page, "/go/rate-limiting-via-nginx/")

			problems, err := page.Evaluate(`() => {
				const problems = [];
				const mobile = innerWidth <= 640;
				const tablet = !mobile && innerWidth <= 1023;
				const close = (actual, expected, label, tolerance = 0.11) => {
					if (Math.abs(parseFloat(actual) - expected) > tolerance)
						problems.push(label + ": " + actual + " != " + expected + "px");
				};
				const style = selector => getComputedStyle(document.querySelector(selector));
				const checkType = (selector, size, line, label) => {
					const s = style(selector);
					close(s.fontSize, size, label + " font-size");
					close(s.lineHeight, line, label + " line-height");
				};

				// Phones (<=640) get the desktop scale shrunk by k = 16.5 / 18, with
				// code and metadata floored at 13px.
				const k = mobile ? 16.5 / 18 : 1;
				const floor13 = v => Math.max(13, v * k);
				close(style("html").fontSize, 16 * k, "root font-size");
				checkType(".site-title", 18 * k, 32 * k, "site title");
				checkType(".command-trigger", innerWidth <= 960 ? floor13(14) : 16, innerWidth <= 960 ? 20 * k : 24, "search trigger");
				// Headings are pinned outside k on a ~1.25 step over the body.
				const [h1Size, h2Size, h3Size, h4Size] = mobile ? [32, 23, 19, 17] : [40, 26, 21, 18];
				checkType(".article-body h1", h1Size, h1Size * 56 / 48, "article h1");
				checkType(".post-meta", floor13(14), 20 * k, "article metadata");
				// Article body is pinned outside k: 17px desktop/tablet, 16.75px phones.
				const articleBody = mobile ? 16.75 : 17;
				checkType(".article-content > p", articleBody, articleBody * 28 / 18, "article body");
				checkType(".article-content > ul > li", articleBody, articleBody * 28 / 18, "article list item");
				checkType(".article-content h2", h2Size, h2Size * 1.1, "article h2");
				checkType(".article-content h3", h3Size, h3Size * 1.1, "article h3");
				checkType(".article-content h4", h4Size, h4Size * 1.1, "article h4");

				const h1 = style(".article-body h1");
				close(h1.letterSpacing, -0.06 * h1Size, "h1 tracking");
				if (h1.fontWeight !== "450") problems.push("h1 weight: " + h1.fontWeight + " != 450");
				const h2 = style(".article-content h2");
				close(h2.paddingTop, 48 * k, "h2 lead padding");
				close(h2.marginBottom, 24 * k, "h2 trailing rhythm");
				const h3 = style(".article-content h3");
				close(h3.paddingTop, 40 * k, "h3 lead padding");
				close(h3.marginBottom, 24 * k, "h3 trailing rhythm");
				const h4 = style(".article-content h4");
				close(h4.letterSpacing, 0.1 * h4Size, "h4 tracking");
				if (h4.fontWeight !== "450") problems.push("h4 weight: " + h4.fontWeight + " != 450");
				if (!h4.fontFamily.toLowerCase().includes("geist mono")) problems.push("h4 is not Geist Mono");

				checkType(".article-content pre", 16 * k, 24 * k, "code frame");
				// Deliberate deviation: code blocks are 14/22 (vercel: 13/20).
				checkType(".article-content pre code", floor13(14), 22 * k, "fenced code");
				// Inline code is a borderless chip that inherits the article line-height ratio.
				checkType(".article-content p > code", floor13(14), floor13(14) * 28 / 18, "inline code");
				const pre = style(".article-content pre");
				close(pre.paddingTop, 20, "code top padding");
				close(pre.paddingRight, 0, "code right frame padding");
				close(pre.paddingBottom, 20, "code bottom padding");
				close(pre.paddingLeft, 0, "code left frame padding");
				const line = style(".article-content .highlight .line");
				close(line.paddingLeft, 20, "code row left padding");
				close(line.paddingRight, 20, "code row right padding");
				const inline = style(".article-content p > code");
				close(inline.paddingTop, 0.12 * floor13(14), "inline-code vertical padding");
				close(inline.paddingRight, 0.34 * floor13(14), "inline-code horizontal padding");
				if (inline.borderTopStyle !== "none") problems.push("inline code should be borderless");

				const body = document.querySelector(".article-content").getBoundingClientRect();
				const expectedWidth = Math.min(innerWidth - (mobile ? 36 : 96), 760);
				close(body.width, expectedWidth, "reading column width", 0.6);
				if (Math.abs(body.left - (innerWidth - body.right)) > 0.6)
					problems.push("reading column is not horizontally centered");
				if (mobile) close(style("main").paddingLeft, 18, "mobile rail");
				if (tablet) close(style("main").paddingLeft, 48, "tablet rail");
				const block = document.querySelector(".codeblock").getBoundingClientRect();
				const preBox = document.querySelector(".codeblock pre").getBoundingClientRect();
				close(preBox.left - block.left, 2, "code frame inner left inset", 0.6);
				close(block.right - preBox.right, 2, "code frame inner right inset", 0.6);

				return problems;
			}`)
			require.NoError(t, err)
			assert.Empty(t, problems, "Vercel parity drift at %dx%d: %v", viewport.Width, viewport.Height, problems)
		})
	}
}
