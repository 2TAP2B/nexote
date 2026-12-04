package api

// Syntax highlighting for the public share page: chroma via
// goldmark-highlighting, emitting CSS classes (not inline colors) so one
// stylesheet serves the light and the dark theme and follows the page's
// toggle. Code blocks with a language get a small label; blocks without one
// stay plain.

import (
	"bufio"
	"bytes"
	stdhtml "html"
	"html/template"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/util"
)

// codeHighlighting is the goldmark extension the share page renders with.
func codeHighlighting() goldmark.Extender {
	return highlighting.NewHighlighting(
		highlighting.WithFormatOptions(chromahtml.WithClasses(true)),
		highlighting.WithWrapperRenderer(func(w util.BufWriter, ctx highlighting.CodeBlockContext, entering bool) {
			// A custom wrapper replaces the default one, which also writes
			// <pre><code> around blocks chroma didn't highlight (no or an
			// unknown language); chroma writes its own <pre> otherwise.
			plain := !ctx.Highlighted()
			if !entering {
				if plain {
					_, _ = w.WriteString("</code></pre>")
				}
				_, _ = w.WriteString("</div>")
				return
			}
			if lang, ok := ctx.Language(); ok && len(lang) > 0 {
				name := stdhtml.EscapeString(string(lang))
				_, _ = w.WriteString(`<div class="code" data-lang="` + name + `"><span class="code-lang">` + name + "</span>")
			} else {
				_, _ = w.WriteString(`<div class="code">`)
			}
			if plain {
				_, _ = w.WriteString("<pre><code>")
			}
		}),
	)
}

// highlightCSS is the token colors for both themes, built once: GitHub's
// light palette by default, GitHub dark when the page is dark (forced by the
// toggle, or the system's while nothing is forced). The block background
// stays the page's own (--code).
var highlightCSS = template.CSS(buildHighlightCSS())

func buildHighlightCSS() string {
	light, dark := tokenRules("github"), tokenRules("github-dark")
	// A token the light palette colors but the dark one leaves to the base
	// color (names, punctuation, …) would keep its light color on the dark
	// page: reset those to the page's text.
	inDark := make(map[string]bool, len(dark))
	for _, r := range dark {
		inDark[r.sel] = true
	}
	darkRules := dark
	for _, r := range light {
		if !inDark[r.sel] {
			darkRules = append(darkRules, cssRule{r.sel, " color: inherit; background-color: transparent; font-weight: inherit; font-style: inherit; text-decoration: none }"})
		}
	}
	return writeRules(light, "") +
		writeRules(darkRules, `:root[data-theme="dark"] `) +
		"@media (prefers-color-scheme: dark) {\n" + writeRules(darkRules, `:root:not([data-theme="light"]) `) + "}\n"
}

type cssRule struct{ sel, body string }

// tokenRules reads chroma's class rules for a style, without the rules that
// paint the block's background and base color.
func tokenRules(style string) []cssRule {
	var buf bytes.Buffer
	if err := chromahtml.New(chromahtml.WithClasses(true)).WriteCSS(&buf, styles.Get(style)); err != nil {
		return nil
	}
	var rules []cssRule
	sc := bufio.NewScanner(&buf)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		// "/* Keyword */ .chroma .k { color: #cf222e }"
		if i := strings.Index(line, "*/"); i >= 0 {
			line = strings.TrimSpace(line[i+2:])
		}
		sel, body, ok := strings.Cut(line, "{")
		if !ok {
			continue
		}
		sel = strings.TrimSpace(sel)
		// The block's own background/color stay the page's; lexer errors
		// (a stray character chroma doesn't expect) stay unmarked instead
		// of turning into red blocks.
		if sel == ".bg" || sel == ".chroma" || sel == ".chroma .err" {
			continue
		}
		rules = append(rules, cssRule{sel, body})
	}
	return rules
}

func writeRules(rules []cssRule, prefix string) string {
	var out strings.Builder
	for _, r := range rules {
		out.WriteString(prefix)
		out.WriteString(r.sel)
		out.WriteString(" {")
		out.WriteString(r.body)
		out.WriteByte('\n')
	}
	return out.String()
}
