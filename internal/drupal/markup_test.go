package drupal

import "testing"

func TestPlainTextReadsWhatDrupalOrgStores(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"paragraphs": {
			"<p>First.</p><p>Second.</p>",
			"First.\n\nSecond.",
		},
		// Stored before the line-break filter runs, so a bare newline is one
		// the author typed.
		"bare newlines are kept": {
			"Steps:\r\n1. Install\n2. Save",
			"Steps:\n1. Install\n2. Save",
		},
		"line breaks": {"one<br>two<br />three", "one\ntwo\nthree"},
		"headings": {
			"<h2>Problem/Motivation</h2><p>It breaks.</p><h3 id=x>Steps</h3>",
			"## Problem/Motivation\n\nIt breaks.\n\n### Steps",
		},
		"lists": {
			"<ul>\n<li>one</li>\n<li>two</li>\n</ul>",
			"- one\n- two",
		},
		"inline code": {"Call <code>foo()</code> first.", "Call `foo()` first."},
		// Whitespace inside a block is the content, and survives everything
		// that folds whitespace outside one.
		"preformatted code": {
			"<p>Run:</p><pre><code class=\"php\">if ($a &amp;&amp; $b) {\n\n\n  return;\n}</code></pre><p>Done.</p>",
			"Run:\n\n```\nif ($a && $b) {\n\n\n  return;\n}\n```\n\nDone.",
		},
		"links keep their target": {
			`See <a href="https://example.com/x" rel="nofollow">the docs</a>.`,
			"See the docs (https://example.com/x).",
		},
		"a relative link is drupal.org's": {
			`<a href="/u/cgoffin">cgoffin</a> opened it`,
			"cgoffin (https://www.drupal.org/u/cgoffin) opened it",
		},
		"a link that is its own text is said once": {
			`<a href="https://www.drupal.org/i/1">https://www.drupal.org/i/1</a>`,
			"https://www.drupal.org/i/1",
		},
		"a fragment link keeps only its words": {`<a href="#top">top</a>`, "top"},
		"an empty link keeps its target":       {`<a href='https://e.x/'></a>`, "https://e.x/"},
		"other tags drop, entities decode": {
			"<p><strong>Bold</strong> &lt;tag&gt; &quot;q&quot;</p>",
			"Bold <tag> \"q\"",
		},
		"blank runs fold and edges trim": {
			"  <p>a</p>\n\n\n\n<p>b</p>   \n",
			"a\n\nb",
		},
		"empty": {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := PlainText(tc.in); got != tc.want {
				t.Errorf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}

func TestMarkdownTextReducesInlineHtmlAndLeavesCodeAlone(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"plain markdown is untouched": {
			"## Problem\n\n- one\n  - nested\n\nIt *breaks*.",
			"## Problem\n\n- one\n  - nested\n\nIt *breaks*.",
		},
		// drupal.org's migration template, as liquid_voting #2 carries it.
		"an html template": {
			"<h3 id=\"x\">Problem</h3>\n  <p>Users with <code>cast votes</code> can vote.</p>\n<ol>\n<li>Create</li>\n</ol>",
			"### Problem\n\n  Users with `cast votes` can vote.\n\n- Create",
		},
		// The bot's note on every migrated issue.
		"inline html in markdown": {
			">>> [!note] Tools:\n<br><!-- Drupal.org comment -->\n<b><a href=\"https://e.x/a\">Attribute</a></b> it.<br><br>",
			">>> [!note] Tools:\n\nAttribute (https://e.x/a) it.",
		},
		"a fence keeps its tags": {
			"Before <b>x</b>\n\n```html\n<div class=\"a\">&amp;</div>\n```\n\nAfter",
			"Before x\n\n```html\n<div class=\"a\">&amp;</div>\n```\n\nAfter",
		},
		"a span keeps its tags": {"Use `<br>` here", "Use `<br>` here"},
		"angle brackets in prose survive": {
			"if a < b and c > d",
			"if a < b and c > d",
		},
		"entities decode outside code": {"Tom &amp; Jerry", "Tom & Jerry"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := MarkdownText(tc.in); got != tc.want {
				t.Errorf("got\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
}
