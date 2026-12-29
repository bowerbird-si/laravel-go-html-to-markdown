package htmltomarkdown_test

import (
	"strings"
	"testing"

	htmltomarkdown "github.com/bowerbird-si/laravel-go-html-to-markdown"
)

func FuzzConvert(f *testing.F) {
	seeds := []string{
		"",
		"<h1>Title</h1><p>Bring a <strong>pencil</strong>.</p>",
		"<table><caption>0</caption><tr><td align=\"right\">a\\|b</td><th>c|d</th></tr></table>",
		"<pre><code class=\"language-go\">fmt.Println(`hi`)</code></pre>",
		"<!-- ok --><!-- --!> --><?pi data?><script>alert(1)</script><td>orphan</td>",
		"<div><em>a</em><i>b</i><strong>c</strong><b>d</b></div><a href=\"mailto:user@example.test\">user@example.test</a>",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	defaultConv := htmltomarkdown.New()
	defaultConv.Config().SetMaxInputBytes(64 * 1024).SetMaxDepth(128)

	tableConv := htmltomarkdown.NewWithOptions(htmltomarkdown.Options{
		"strip_tags":        true,
		"remove_nodes":      "script style",
		"preserve_comments": true,
		"header_style":      "atx",
		"max_input_bytes":   64 * 1024,
		"max_depth":         128,
	})
	tableConv.Environment().AddConverter(htmltomarkdown.TableConverter{})

	f.Fuzz(func(t *testing.T, input string) {
		out1, err1 := defaultConv.Convert(input)
		out2, err2 := defaultConv.Convert(input)
		if (err1 == nil) != (err2 == nil) || out1 != out2 {
			t.Fatalf("non-deterministic default conversion: (%q, %v) vs (%q, %v)", out1, err1, out2, err2)
		}
		if len(input) > 64*1024 && err1 == nil {
			t.Fatalf("expected input-too-large error for %d-byte input", len(input))
		}
		// Exercise arbitrary runs of backticks in a single code block.
		if len(input) < 8192 {
			body := "x" + strings.Map(func(r rune) rune {
				if r == '`' {
					return r
				}
				return 'x'
			}, input) + "x"
			got, err := defaultConv.Convert("<pre><code>" + body + "</code></pre>")
			fence, _, _ := strings.Cut(got, "\n")
			if err != nil || len(fence) < 3 || strings.Trim(fence, "`") != "" || strings.Contains(body, fence) || got != fence+"\n"+body+"\n"+fence {
				t.Fatalf("code block %q: %v", got, err)
			}
		}
		t1, terr1 := tableConv.Convert(input)
		t2, terr2 := tableConv.Convert(input)
		if (terr1 == nil) != (terr2 == nil) || t1 != t2 {
			t.Fatalf("non-deterministic table conversion: (%q, %v) vs (%q, %v)", t1, terr1, t2, terr2)
		}
	})
}

func FuzzSanitize(f *testing.F) {
	f.Add("<!DOCTYPE html><html><body>&amp;lt; &#xD;Oak </body></html>")
	f.Add("&lang;Oak&rang; &#0; &apos;")
	f.Fuzz(func(t *testing.T, input string) {
		_ = htmltomarkdown.Sanitize(input)
		// One decoding pass must leave the inner delimiters encoded.
		wrapped := "&amp;lt;" + input + "&amp;gt;"
		got := htmltomarkdown.Sanitize(wrapped)
		if !strings.HasPrefix(got, "&lt;") || !strings.HasSuffix(got, "&gt;") {
			t.Fatalf("lost delimiters: %q", got)
		}
	})
}
