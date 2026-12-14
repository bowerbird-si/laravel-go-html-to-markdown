# Cookbook

Complete, test-backed recipes for converting articles, wiring Laravel for Go routes, running concurrent conversions, enforcing limits, and writing custom converters.

Every snippet below is compiled and verified in [`laravelhtmltomarkdown/cookbook_test.go`](../laravelhtmltomarkdown/cookbook_test.go).

## Convert an article with League defaults

Use this pattern when migrating existing `league/html-to-markdown` formatting without changing defaults.

```go
html := "<h1>Field notes</h1><p>Bring a <strong>pencil</strong>.</p>"
markdown, err := htmltomarkdown.New().Convert(html)
if err != nil {
	return err
}
// markdown == "Field notes\n===========\n\nBring a **pencil**."
```

Empty or whitespace-only HTML returns `""` with a `nil` error. Non-whitespace input that produces no content elements (such as a comment-only string) returns `htmltomarkdown.ErrInvalidHTML`.

## Share a configured converter in Laravel for Go

Register `laravelhtmltomarkdown.New` once in `laravel.Options.Packages` to share an immutable `*htmltomarkdown.HtmlConverter` across HTTP handlers, with ATX headings, opt-in Markdown tables, and custom input limits.

```go
opts := laravel.Options{
	Packages: []laravel.Package{
		laravelhtmltomarkdown.New(func(cfg *laravelhtmltomarkdown.Config) {
			cfg.Options.SetHeaderStyle(htmltomarkdown.HeaderStyleAtx)
			cfg.Options.SetMaxInputBytes(256 * 1024)
			cfg.Tables = true
		}),
	},
	Routes: laravel.Routes{
		API: func(route *routing.Router, _ *config.Config) {
			route.Post("/convert", func(r *web.Request) *web.Response {
				var body struct {
					HTML string `json:"html"`
				}
				if err := r.JSONInto(&body); err != nil {
					return web.Fail(err)
				}
				md, err := laravelhtmltomarkdown.Convert(r.Context(), body.HTML)
				if err != nil {
					if errors.Is(err, htmltomarkdown.ErrInputTooLarge) {
						resp := web.Text(err.Error())
						resp.Status = http.StatusRequestEntityTooLarge
						return resp
					}
					return web.Fail(err)
				}
				return web.Text(md)
			})
		},
	},
}
```

Configuration is validated at startup. Invalid values (such as an unknown `HTML_TO_MARKDOWN_HEADER_STYLE` or non-positive `HTML_TO_MARKDOWN_MAX_DEPTH`) prevent the application from booting. Note that `MaxInputBytes` runs after the JSON request body is decoded; pair it with Laravel's request body limits (or `http.MaxBytesReader`) to cap raw HTTP payloads before decoding.

## Share one converter across goroutines

Configure the converter once, then call `Convert` concurrently from multiple goroutines. Per-document table state and alternating list markers reset on every call.

```go
converter := htmltomarkdown.NewWithOptions(htmltomarkdown.Options{
	"list_item_style_alternate": "*",
})

var wg sync.WaitGroup
for range 4 {
	wg.Add(1)
	go func() {
		defer wg.Done()
		md, err := converter.Convert("<ul><li>A</li></ul>")
		// err == nil && md == "- A" on every goroutine
		_, _ = md, err
	}()
}
wg.Wait()
```

Do not mutate `Environment` or `Configuration` after sharing a `*HtmlConverter` across goroutines.

## Enforce input and depth limits and reuse after errors

Set tight byte and depth bounds for untrusted HTML, inspect typed errors with `errors.Is` / `errors.As`, and keep reusing the same converter instance afterward.

```go
converter := htmltomarkdown.New()
converter.Config().SetMaxInputBytes(16).SetMaxDepth(8)

_, err := converter.Convert("<p>This input is longer than 16 bytes.</p>")
var tooLarge *htmltomarkdown.InputTooLargeError
// errors.Is(err, htmltomarkdown.ErrInputTooLarge) == true
// errors.As(err, &tooLarge) == true && tooLarge.Limit == 16

deep := strings.Repeat("<div>", 20) + "x" + strings.Repeat("</div>", 20)
converter.Config().SetMaxInputBytes(htmltomarkdown.DefaultMaxInputBytes)
_, err = converter.Convert(deep)
// errors.Is(err, htmltomarkdown.ErrDepthLimit) == true

ok, err := converter.Convert("<p>Oak</p>")
// err == nil && ok == "Oak"
```

## Write a custom converter with `PreConvert` and `KindedConverter`

Implement `Converter` to handle custom tags, `PreConverter` to rewrite child nodes before conversion, and `KindedConverter` when wrapping `DivConverter`, `LinkConverter`, or `DefaultConverter`.

```go
type calloutDivConverter struct{}

func (calloutDivConverter) SupportedTags() []string        { return []string{"div"} }
func (calloutDivConverter) Kind() htmltomarkdown.ConverterKind { return htmltomarkdown.ConverterKindDiv }

func (calloutDivConverter) PreConvert(e *htmltomarkdown.ElementMut, _ *htmltomarkdown.ConversionContext) error {
	for _, id := range e.SnapshotChildren() {
		if child, ok := e.Get(id); ok && child.TagName() == "span" && child.AttributeOrEmpty("data-ignore") == "1" {
			e.Detach(id)
		}
	}
	return nil
}

func (calloutDivConverter) Convert(e htmltomarkdown.Element, ctx *htmltomarkdown.ConversionContext) (string, error) {
	if e.AttributeOrEmpty("class") == "callout" {
		return "> " + strings.TrimSpace(e.Value()) + "\n\n", nil
	}
	return htmltomarkdown.DivConverter{}.Convert(e, ctx)
}
```

Returning `ConverterKindDiv` preserves the engine's raw-HTML classification whenever `calloutDivConverter` delegates to `DivConverter`, so inline `<code>` inside raw `<div>` blocks remains safely encoded.

## Next steps

- [Getting started](getting-started.md) — module install and basic configuration.
- [Migrating from PHP](migrating-from-php.md) — full option and API mapping from `league/html-to-markdown`.
- [Security](security.md) — raw HTML handling and default input/depth caps.
- [Troubleshooting](troubleshooting.md) — error sentinels and common conversion pitfalls.
