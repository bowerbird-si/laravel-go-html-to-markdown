# Getting started

Install the Go module, convert a short HTML fragment with League defaults, then register the shared converter inside a Laravel for Go application.

The Laravel adapter targets `go.laravel.com` v0.4.0. Check the supported Go version in the [compatibility table](../README.md#compatibility).

```sh
go get github.com/bowerbird-si/laravel-go-html-to-markdown
```

The root package `github.com/bowerbird-si/laravel-go-html-to-markdown` is framework-free and uses `golang.org/x/net/html` (BSD-3-Clause) for HTML5 parsing. Use it directly in standalone Go programs without importing Laravel for Go.

```go
package main

import (
	"fmt"
	"log"

	htmltomarkdown "github.com/bowerbird-si/laravel-go-html-to-markdown"
)

func main() {
	html := "<h1>Field notes</h1><p>Bring a <strong>pencil</strong>.</p>"
	markdown, err := htmltomarkdown.New().Convert(html)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(markdown)
}
```

The heading renders in setext style (`Field notes\n===========`), and the paragraph reads `Bring a **pencil**.`.

## Configure options and limits

Build a typed `Configuration` with explicit input bounds, then pass it to `CreateDefaultEnvironment`:

```go
cfg := htmltomarkdown.DefaultConfiguration()
cfg.SetHeaderStyle(htmltomarkdown.HeaderStyleAtx)
cfg.SetMaxInputBytes(256 * 1024)
cfg.SetMaxDepth(256)

converter := htmltomarkdown.NewWithEnvironment(htmltomarkdown.CreateDefaultEnvironment(cfg))
markdown, err := converter.Convert("<h1>Field notes</h1>")
// markdown == "# Field notes"
```

## Convert Markdown tables

Register `TableConverter` before converting. Without it, `<table>` elements stay raw HTML, matching `league/html-to-markdown`.

```go
converter := htmltomarkdown.New()
converter.Environment().AddConverter(htmltomarkdown.TableConverter{})

markdown, err := converter.Convert("<table><tr><th>Page</th></tr><tr><td>Oak</td></tr></table>")
// markdown == "| Page |\n|---|\n| Oak |"
```

## Register the Laravel for Go package

Import `github.com/bowerbird-si/laravel-go-html-to-markdown/laravelhtmltomarkdown` and add `laravelhtmltomarkdown.New(...)` to `laravel.Options.Packages`:

```go
opts := laravel.Options{
	Packages: []laravel.Package{
		laravelhtmltomarkdown.New(func(cfg *laravelhtmltomarkdown.Config) {
			cfg.Options.SetHeaderStyle(htmltomarkdown.HeaderStyleAtx)
			cfg.Tables = true
		}),
	},
	Routes: laravel.Routes{
		API: func(route *routing.Router, _ *config.Config) {
			route.Post("/markdown", func(r *web.Request) *web.Response {
				var body struct {
					HTML string `json:"html"`
				}
				if err := r.JSONInto(&body); err != nil {
					return web.Fail(err)
				}
				md, err := laravelhtmltomarkdown.Convert(r.Context(), body.HTML)
				if err != nil {
					return web.Fail(err)
				}
				return web.Text(md)
			})
		},
	},
}
```

`laravelhtmltomarkdown.From(ctx)` returns the shared `*htmltomarkdown.HtmlConverter`. One instance serves concurrent requests without carrying per-document table or list state across calls.

You can also configure the adapter through `HTML_TO_MARKDOWN_*` environment variables (`HTML_TO_MARKDOWN_HEADER_STYLE`, `HTML_TO_MARKDOWN_TABLES`, `HTML_TO_MARKDOWN_STRIP_TAGS`, `HTML_TO_MARKDOWN_MAX_INPUT_BYTES`, `HTML_TO_MARKDOWN_MAX_DEPTH`, and the remaining options listed in [Migrating from PHP](migrating-from-php.md)).

## Next steps

- [Cookbook](cookbook.md) — tested recipes for Laravel routes, bounds, concurrency, and custom converters.
- [Migrating from PHP](migrating-from-php.md) — `league/html-to-markdown` API, option, and converter mappings.
- [Security](security.md) — raw HTML trust boundaries, default limits, and dependency licences.
- [Troubleshooting](troubleshooting.md) — error sentinels, opt-in tables, and HTML5 parser differences.
