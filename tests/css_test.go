package site_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCSSVariablesDefinedInLight verifies all expected CSS custom properties
// are defined in light theme.
func TestCSSVariablesDefinedInLight(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	vars := []string{
		"--bg", "--text", "--muted", "--faint", "--code-bg",
		"--border", "--link", "--visited",
		"--radius", "--content-width", "--ring",
	}

	for _, v := range vars {
		t.Run(v, func(t *testing.T) {
			val, err := page.Evaluate(
				`v => getComputedStyle(document.documentElement).getPropertyValue(v).trim()`, v,
			)
			require.NoError(t, err)
			assert.NotEmpty(t, val, "CSS variable %s not defined", v)
		})
	}
}

// TestCSSVariablesDefinedInDark verifies dark theme overrides all expected variables.
func TestCSSVariablesDefinedInDark(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")
	useTheme(t, page, "dark")

	expectedDark := map[string]string{
		"--bg":      "#1a2230",
		"--text":    "#e4e8ef",
		"--code-bg": "#212b3a",
		"--border":  "#2c3747",
		"--link":    "#6cb6ff",
		"--visited": "#6cb6ff",
	}

	for v, expected := range expectedDark {
		t.Run(v, func(t *testing.T) {
			val, err := page.Evaluate(
				`v => getComputedStyle(document.documentElement).getPropertyValue(v).trim()`, v,
			)
			require.NoError(t, err)
			assert.Equal(t, expected, val, "dark theme %s mismatch", v)
		})
	}
}

// TestSelectionStyling verifies ::selection uses link color on bg color.
func TestSelectionStyling(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	// ::selection can't be directly queried via getComputedStyle,
	// but we can verify the CSS rule exists in the stylesheet
	hasRule, err := page.Evaluate(`() => {
		// Rules live inside @layer blocks, so recurse into nested cssRules.
		const walk = (rules) => {
			for (const rule of rules) {
				if (rule.selectorText && rule.selectorText.includes("::selection")) return true;
				if (rule.cssRules && walk(rule.cssRules)) return true;
			}
			return false;
		};
		for (const sheet of document.styleSheets) {
			try { if (walk(sheet.cssRules)) return true; } catch(e) {}
		}
		return false;
	}`)
	require.NoError(t, err)
	assert.True(t, hasRule.(bool), "::selection CSS rule not found")
}

// TestCodeBlockStyling verifies code blocks have correct font and styling.
func TestCodeBlockStyling(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/go/configure-options/")

	t.Run("code uses Geist Mono font", func(t *testing.T) {
		font, err := page.Evaluate(
			`() => {
				const code = document.querySelector("pre code");
				if (!code) return "";
				return getComputedStyle(code).fontFamily;
			}`,
		)
		require.NoError(t, err)
		fontStr, _ := font.(string)
		assert.Contains(t, strings.ToLower(fontStr), "geist mono")
	})

	t.Run("code blocks have border and border-radius", func(t *testing.T) {
		// Fenced code is wrapped in a .codeblock frame that carries the border/radius.
		borderStyle, err := page.Evaluate(
			`() => getComputedStyle(document.querySelector(".codeblock")).borderStyle`,
		)
		require.NoError(t, err)
		assert.NotEqual(t, "none", borderStyle)

		radius, err := page.Evaluate(
			`() => getComputedStyle(document.querySelector(".codeblock")).borderRadius`,
		)
		require.NoError(t, err)
		assert.NotEmpty(t, radius)
		assert.NotEqual(t, "0px", radius)
	})

	t.Run("code blocks have overflow-x auto", func(t *testing.T) {
		overflow, err := page.Evaluate(
			`() => getComputedStyle(document.querySelector("pre")).overflowX`,
		)
		require.NoError(t, err)
		assert.Equal(t, "auto", overflow)
	})

	t.Run("code blocks have no toolbar or language indicator", func(t *testing.T) {
		controlCount, err := page.Locator(".codeblock-bar, .codeblock-copy, .codeblock-lang").Count()
		require.NoError(t, err)
		assert.Zero(t, controlCount)

		hasLangCount, err := page.Locator(".codeblock.has-lang").Count()
		require.NoError(t, err)
		assert.Zero(t, hasLangCount)
	})
}

// TestStickyFooter verifies the page uses flexbox for sticky footer.
func TestStickyFooter(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/archive/")

	t.Run("page container uses flex column", func(t *testing.T) {
		display, err := page.Evaluate(
			`() => getComputedStyle(document.querySelector(".page")).display`,
		)
		require.NoError(t, err)
		assert.Equal(t, "flex", display)

		direction, err := page.Evaluate(
			`() => getComputedStyle(document.querySelector(".page")).flexDirection`,
		)
		require.NoError(t, err)
		assert.Equal(t, "column", direction)
	})

	t.Run("page has min-height 100vh", func(t *testing.T) {
		minHeight, err := page.Evaluate(
			`() => getComputedStyle(document.querySelector(".page")).minHeight`,
		)
		require.NoError(t, err)
		assert.Contains(t, minHeight, "px") // 100vh resolves to px
	})

	t.Run("page-content has flex 1", func(t *testing.T) {
		flex, err := page.Evaluate(
			`() => getComputedStyle(document.querySelector(".page-content")).flexGrow`,
		)
		require.NoError(t, err)
		assert.Equal(t, "1", flex)
	})
}

// TestFooterStylesAreScoped prevents site chrome rules from leaking into the
// semantic footer used for article tags and blockquote attributions.
func TestFooterStylesAreScoped(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/go/configure-options/")

	siteDisplay, err := page.Locator(".site-footer").Evaluate(
		`el => getComputedStyle(el).display`, nil,
	)
	require.NoError(t, err)
	assert.Equal(t, "flex", siteDisplay)

	articleDisplay, err := page.Locator(".article-footer").Evaluate(
		`el => getComputedStyle(el).display`, nil,
	)
	require.NoError(t, err)
	assert.Equal(t, "block", articleDisplay)
	articleAlign, err := page.Locator(".article-footer").Evaluate(
		`el => getComputedStyle(el).textAlign`, nil,
	)
	require.NoError(t, err)
	assert.NotEqual(t, "center", articleAlign)
}

// TestFloatingSurfacesAreGlass verifies the More popover / mobile menu sheet and
// the command palette panel use a translucent, blurred fill with a high enough
// alpha to keep body-level contrast, plus a dark-theme top highlight.
func TestFloatingSurfacesAreGlass(t *testing.T) {
	t.Parallel()
	page := newPage(t)
	goto_(t, page, "/")

	check := func(theme string) {
		for _, sel := range []string{".site-menu", ".command-palette__dialog"} {
			v, err := page.Evaluate(`sel => {
				const c = getComputedStyle(document.querySelector(sel));
				const alpha = c.backgroundColor.match(/\/\s*([\d.]+)\)$|rgba\([^)]*,\s*([\d.]+)\)$/);
				return {
					filter: c.backdropFilter || c.webkitBackdropFilter,
					alpha: alpha ? Number(alpha[1] ?? alpha[2]) : 1,
					shadow: c.boxShadow,
				};
			}`, sel)
			require.NoError(t, err)
			got := v.(map[string]any)
			assert.Contains(t, got["filter"], "blur(16px)", "%s %s: backdrop blur", theme, sel)
			alpha, _ := got["alpha"].(float64)
			assert.Less(t, alpha, 1.0, "%s %s: fill should be translucent", theme, sel)
			assert.GreaterOrEqual(t, alpha, 0.82, "%s %s: fill alpha keeps text contrast", theme, sel)
			if theme == "dark" {
				assert.Contains(t, got["shadow"], "rgba(255, 255, 255, 0.04)", "%s %s: top inner highlight", theme, sel)
			}
		}
	}

	check("light")
	useTheme(t, page, "dark")
	check("dark")
}

// TestQuietControls pins the hairline control language: pagination uses a
// --border hairline and --radius with no hover lift (44px on phones), and the
// TOC summary sits transparent on the page with the same hairline.
func TestQuietControls(t *testing.T) {
	t.Parallel()
	const probe = `(el, token) => {
		const p = document.createElement("span");
		p.style.color = "var(" + token + ")";
		document.body.append(p);
		const value = getComputedStyle(p).color;
		p.remove();
		return value;
	}`
	for _, tc := range []struct {
		width     int
		minHeight float64
	}{{1440, 32}, {390, 44}} {
		page := newSizedPage(t, tc.width, 900)
		goto_(t, page, "/")
		link := page.Locator(".pagination a").First()
		border, err := link.Evaluate(probe, "--border")
		require.NoError(t, err)
		got, err := link.Evaluate(`el => {
			const c = getComputedStyle(el);
			return [c.borderTopColor, c.borderTopLeftRadius, c.transitionProperty, el.getBoundingClientRect().height.toFixed(2)];
		}`, nil)
		require.NoError(t, err)
		v := toStringSlice(got)
		assert.Equal(t, border, v[0], "%d: pagination uses the --border hairline", tc.width)
		assert.Equal(t, "6px", v[1], "%d: pagination uses --radius, not a pill", tc.width)
		assert.NotContains(t, v[2], "transform", "%d: no hover lift", tc.width)
		height, err := strconv.ParseFloat(v[3], 64)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, height, tc.minHeight-0.5, "%d: pagination target height", tc.width)
	}

	page := newPage(t)
	goto_(t, page, "/go/gofix/")
	summary := page.Locator(".toc > summary")
	border, err := summary.Evaluate(probe, "--border")
	require.NoError(t, err)
	got, err := summary.Evaluate(`el => {
		const c = getComputedStyle(el);
		return [c.backgroundColor, c.borderTopColor];
	}`, nil)
	require.NoError(t, err)
	v := toStringSlice(got)
	assert.Equal(t, "rgba(0, 0, 0, 0)", v[0], "TOC summary is transparent on the page")
	assert.Equal(t, border, v[1], "TOC summary keeps the --border hairline")
}

// TestHomeHoverHasNoLift verifies the hero CTAs and connect icons change colour
// or fill on hover without moving.
func TestHomeHoverHasNoLift(t *testing.T) {
	t.Parallel()
	page := newSizedPage(t, 1440, 900)
	goto_(t, page, "/")
	for _, sel := range []string{".hero__cta", ".connect-icons a"} {
		el := page.Locator(sel).First()
		top := func() float64 {
			v, err := el.Evaluate(`el => el.getBoundingClientRect().top`, nil)
			require.NoError(t, err)
			return toFloat(v)
		}
		before := top()
		require.NoError(t, el.Hover())
		page.WaitForTimeout(300)
		assert.InDelta(t, before, top(), 0.01, "%s should not move on hover", sel)
	}
}
