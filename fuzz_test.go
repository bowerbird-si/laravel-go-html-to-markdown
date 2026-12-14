package htmltomarkdown_test

import (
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

	f.Fuzz(func(_ *testing.T, input string) {
		_, _ = defaultConv.Convert(input)
		_, _ = tableConv.Convert(input)
	})
}

func FuzzSanitize(f *testing.F) {
	f.Add("<!DOCTYPE html><html><body>&amp;lt; &#xD;Oak </body></html>")
	f.Add("&lang;Oak&rang; &#0; &apos;")
	f.Fuzz(func(_ *testing.T, input string) {
		_ = htmltomarkdown.Sanitize(input)
	})
}
