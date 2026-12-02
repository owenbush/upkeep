package drupal

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// PlainText reduces drupal.org's stored HTML to text a terminal or an agent can
// read.
//
// drupal.org keeps an issue's body and its comments as the HTML somebody typed
// into a filtered-HTML field, and the filter's line-break conversion runs on
// display rather than on save — so a bare newline in what is stored is a line
// break the author meant, and it is kept rather than folded. What this does is
// the small set of things that markup means in practice: paragraphs and line
// breaks, list items, headings, inline and preformatted code, and links, whose
// target is the part worth keeping. Every other tag is dropped and its text
// kept, and entities are decoded last. Indentation outside a code block is
// dropped too, because HTML never rendered it.
//
// Not an HTML parser, and not trying to be one: the input is the narrow
// vocabulary drupal.org's filter allows, and the output is for reading, not for
// rendering back. A construct this does not know degrades to its text, which
// is never worse than the markup it replaced.
func PlainText(markup string) string {
	return reduce(markup, nil, true)
}

// MarkdownText is a GitLab issue's or comment's Markdown with its inline HTML
// reduced the same way.
//
// GitLab Markdown carries HTML freely, and drupal.org's own tooling writes it:
// the migration's issue template is HTML end to end (liquid_voting #2 opens
// with `<h3 id="summary-problem-motivation">`), and the bot's note on every
// migrated issue is a Markdown alert full of `<b><a href=…>`. A browser renders
// that; a terminal prints the tags. Reducing it here matches what a reader of
// the page sees, because GitLab sanitises and renders inline HTML rather than
// showing it — the one place a tag is *meant* literally is code, so fenced
// blocks and backtick spans are held aside untouched first. Indentation is
// kept, since in Markdown it can be structure.
func MarkdownText(markdown string) string {
	var held []string
	hold := func(match string) string {
		held = append(held, match)

		return fmt.Sprintf("\x01%d\x01", len(held)-1)
	}

	text := strings.ReplaceAll(markdown, "\r\n", "\n")
	text = fencedBlock.ReplaceAllStringFunc(text, hold)
	text = backtickSpan.ReplaceAllStringFunc(text, hold)

	return reduce(text, held, false)
}

// reduce is the HTML half both readers share. held are spans already set
// aside by the caller, restored verbatim at the end.
func reduce(markup string, held []string, trimIndent bool) string {
	text := strings.ReplaceAll(markup, "\r\n", "\n")

	// Preformatted blocks first, held aside so that nothing below — tag
	// rewriting, blank-line folding — touches the whitespace inside them,
	// which in code is the content.
	var blocks []string
	text = preBlock.ReplaceAllStringFunc(text, func(match string) string {
		inner := preBlock.FindStringSubmatch(match)[1]
		code := html.UnescapeString(anyTag.ReplaceAllString(inner, ""))
		blocks = append(blocks, "```\n"+strings.Trim(code, "\n")+"\n```")

		return fmt.Sprintf("\n\n\x00%d\x00\n\n", len(blocks)-1)
	})

	text = codeSpan.ReplaceAllStringFunc(text, func(match string) string {
		return "`" + anyTag.ReplaceAllString(codeSpan.FindStringSubmatch(match)[1], "") + "`"
	})
	text = link.ReplaceAllStringFunc(text, func(match string) string {
		parts := link.FindStringSubmatch(match)

		return linkText(html.UnescapeString(parts[1]), anyTag.ReplaceAllString(parts[2], ""))
	})
	text = heading.ReplaceAllStringFunc(text, func(match string) string {
		level := heading.FindStringSubmatch(match)[1]

		return "\n\n" + strings.Repeat("#", int(level[0]-'0')) + " "
	})
	text = listItem.ReplaceAllString(text, "\n- ")
	text = lineBreak.ReplaceAllString(text, "\n")
	text = blockEnd.ReplaceAllString(text, "\n\n")
	text = comment.ReplaceAllString(text, "")
	text = anyTag.ReplaceAllString(text, "")
	text = html.UnescapeString(text)

	lines := strings.Split(text, "\n")
	for index, line := range lines {
		line = strings.TrimRight(line, " \t")
		if trimIndent {
			line = strings.TrimLeft(line, " \t")
		}
		lines[index] = line
	}
	text = strings.Join(lines, "\n")
	text = blankRun.ReplaceAllString(text, "\n\n")
	text = strings.TrimSpace(text)

	for index, block := range blocks {
		text = strings.Replace(text, fmt.Sprintf("\x00%d\x00", index), block, 1)
	}
	for index, span := range held {
		text = strings.Replace(text, fmt.Sprintf("\x01%d\x01", index), span, 1)
	}

	return text
}

// linkText keeps a link's target, which is the part a reader cannot recover
// from its words.
//
// A relative target is drupal.org's own — `/u/<name>`, `/node/<nid>` — so it
// is made absolute against drupal.org; a fragment or an empty target adds
// nothing and only the words are kept. Where the words already are the target,
// saying it twice is noise.
func linkText(target, words string) string {
	words = strings.TrimSpace(words)
	switch {
	case target == "" || strings.HasPrefix(target, "#"):
		return words
	case strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "//"):
		target = "https://www.drupal.org" + target
	}

	if words == "" || html.UnescapeString(words) == target {
		return target
	}

	return words + " (" + target + ")"
}

var (
	preBlock  = regexp.MustCompile(`(?is)<pre[^>]*>(.*?)</pre>`)
	codeSpan  = regexp.MustCompile(`(?is)<code[^>]*>(.*?)</code>`)
	link      = regexp.MustCompile(`(?is)<a\s[^>]*?href\s*=\s*["']([^"']*)["'][^>]*>(.*?)</a>`)
	heading   = regexp.MustCompile(`(?i)<h([1-6])[^>]*>`)
	listItem  = regexp.MustCompile(`(?i)\s*<li[^>]*>`)
	lineBreak = regexp.MustCompile(`(?i)<br\s*/?>`)
	blockEnd  = regexp.MustCompile(`(?i)</(p|div|h[1-6]|ul|ol|blockquote|table|tr)>`)
	comment   = regexp.MustCompile(`(?s)<!--.*?-->`)
	// anyTag is a tag and nothing that merely contains angle brackets: a
	// name must follow the bracket, so "a < b and c > d" survives.
	anyTag   = regexp.MustCompile(`(?s)</?[a-zA-Z][^<>]*>`)
	blankRun = regexp.MustCompile(`\n{3,}`)

	// The Markdown spans whose contents are literal. A fence is three or
	// more backticks or tildes, closed by the same run; a span is one or
	// more backticks closed by as many.
	fencedBlock  = regexp.MustCompile("(?ms)^[ \t]*(```+|~~~+)[^\n]*\n.*?^[ \t]*(```+|~~~+)[ \t]*$")
	backtickSpan = regexp.MustCompile("`+[^`\n]+`+")
)
