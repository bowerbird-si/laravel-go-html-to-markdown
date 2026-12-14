# Troubleshooting

Look up every error sentinel and typed error, and resolve common issues with tables, heading styles, raw HTML, limits, and HTML5 parsing differences.

## Error reference

`HtmlConverter.Convert` returns `(string, error)`. A converter remains reusable after returning any error.

| Sentinel | Typed error | Cause | Fix |
| --- | --- | --- | --- |
| `ErrInvalidHTML` | — | Non-whitespace input parsed to zero content elements or lacked an `html` root. | Ensure the input contains HTML markup or text (empty or whitespace-only input returns `"", nil`). |
| `ErrCoercion` | — | An option expecting a scalar string (such as `remove_nodes` or `list_item_style`) received a slice, map, or non-`fmt.Stringer` struct. | Supply a scalar string or use the typed setters on `Configuration`. |
| `ErrInputTooLarge` | `*InputTooLargeError` | `len(html)` exceeded `Configuration.MaxInputBytes` (default 10 MiB) or `"max_input_bytes"`. | Reject oversized payloads upstream or raise `MaxInputBytes`. |
| `ErrDepthLimit` | `*DepthLimitError` | Parsed DOM nesting exceeded `Configuration.MaxDepth` (default 512) or the HTML5 parser's 512 open-element limit. | Reject deeply nested untrusted input or simplify trusted markup. |
| `ErrConverter` | `*ConverterError` | A custom `Converter.Convert` or `PreConverter.PreConvert` returned an error. | Inspect the custom converter's logic and `ctx.Config()`. |

## Tables stay raw HTML instead of Markdown

**Symptom:** `<table>...</table>` stays HTML instead of converting to Markdown pipe tables.

**Cause:** Matching `league/html-to-markdown`, Markdown table conversion is opt-in. Nested tables or malformed table markup (such as a `<div>` directly inside `<table>`, a `<col>` outside `<colgroup>`, or an orphan `<tbody>`) also fall back to raw HTML.

**Fix:** Register `TableConverter{}` on `converter.Environment().AddConverter(htmltomarkdown.TableConverter{})` (or set `cfg.Tables = true` / `HTML_TO_MARKDOWN_TABLES=true` in `laravelhtmltomarkdown`), and normalize malformed tables before conversion.

## Headings use underlines instead of `#` prefixes

**Symptom:** `<h1>Title</h1>` converts to `Title\n=====` instead of `# Title`.

**Cause:** League's default `header_style` is `setext`, which underlines `<h1>` and `<h2>`.

**Fix:** Call `cfg.SetHeaderStyle(htmltomarkdown.HeaderStyleAtx)` or set `HTML_TO_MARKDOWN_HEADER_STYLE=atx`.

## Raw HTML or unsafe links appear in the Markdown output

**Symptom:** `<script>`, `<iframe>`, inline event attributes, or `javascript:` links survive in the Markdown output.

**Cause:** HTML to Markdown conversion preserves unsupported tags by default and is not an HTML sanitizer. Setting `strip_tags` or `remove_nodes` alters output formatting without acting as a security filter.

**Fix:** Configure your Markdown renderer to disable raw HTML and allowlist safe URL schemes, or sanitize the rendered HTML before serving it. See [Security](security.md).

## `ErrInputTooLarge` or `ErrDepthLimit` on user HTML

**Symptom:** `Convert` returns `ErrInputTooLarge` or `ErrDepthLimit`.

**Cause:** `MaxInputBytes` checks `len(html)` (UTF-8 byte length) against `DefaultMaxInputBytes` (10 MiB) or your configured cap. `MaxDepth` bounds DOM nesting below `#document` (default 512, and `golang.org/x/net/html` caps open elements at 512).

**Fix:** Match `errors.Is(err, htmltomarkdown.ErrInputTooLarge)` (`413`) and `errors.Is(err, htmltomarkdown.ErrDepthLimit)` (`422`) in HTTP handlers, and continue reusing the same `*HtmlConverter` across requests.

## Misnested tags differ from PHP `libxml` output

**Symptom:** Malformed HTML such as `<strong><em>x</strong> y` produces slightly different emphasis boundaries than PHP, or `suppress_errors` appears to have no effect.

**Cause:** Go parses with `golang.org/x/net/html` (HTML5) instead of PHP `libxml`, so active formatting elements follow HTML5 reconstruction and `suppress_errors` does not mutate global state.

**Fix:** Review the parser-sensitive entries in [parity.toml](../parity.toml) and normalize broken HTML upstream if exact `libxml` recovery is required.

## Alternate list markers reset between calls

**Symptom:** Calling `Convert` twice with `list_item_style_alternate` starts both outputs with `list_item_style` instead of toggling across calls.

**Cause:** Unlike PHP's stateful converter instance, Go resets list alternation on every `Convert` call so a shared `*HtmlConverter` is safe for concurrent goroutines and deterministic per document.

**Fix:** Treat each `Convert` call as independent; do not depend on cross-call state mutation.

## Custom wrapper breaks inline code or raw HTML rules

**Symptom:** Wrapping `DefaultConverter`, `DivConverter`, or `LinkConverter` causes surrounding code spans or raw HTML boundaries to behave differently than PHP.

**Cause:** The engine inspects `KindedConverter.Kind()` (`ConverterKind`) to determine when raw HTML suppresses Markdown recognition.

**Fix:** Implement `Kind() htmltomarkdown.ConverterKind` on your wrapper and return the wrapped converter's kind (`ConverterKindDefault`, `ConverterKindDiv`, or `ConverterKindLink`).

## Next steps

- [Getting started](getting-started.md) — module install, options, and Laravel for Go setup.
- [Cookbook](cookbook.md) — tested recipes for routes, limits, concurrency, and custom converters.
- [Migrating from PHP](migrating-from-php.md) — full `league/html-to-markdown` API and option table.
- [Security](security.md) — trust boundaries, raw HTML handling, and input/depth limits.
