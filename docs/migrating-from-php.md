# Migrating from PHP

Replace `league/html-to-markdown` with `laravel-go-html-to-markdown` using this API mapping, option table, and list of intentional differences.

## Before and after

PHP (`league/html-to-markdown`):

```php
$converter = new League\HTMLToMarkdown\HtmlConverter(['header_style' => 'atx']);
$converter->getEnvironment()->addConverter(new League\HTMLToMarkdown\Converter\TableConverter());
echo $converter->convert('<h1>Notes</h1>');
```

Go (`laravel-go-html-to-markdown`):

```go
cfg := htmltomarkdown.DefaultConfiguration()
cfg.SetHeaderStyle(htmltomarkdown.HeaderStyleAtx)

env := htmltomarkdown.CreateDefaultEnvironment(cfg)
env.AddConverter(htmltomarkdown.TableConverter{})

converter := htmltomarkdown.NewWithEnvironment(env)
md, err := converter.Convert("<h1>Notes</h1>")
// md == "# Notes"
```

If you load dynamic options from JSON or a map, `NewWithOptions` accepts League's string keys directly:

```go
converter := htmltomarkdown.NewWithOptions(htmltomarkdown.Options{
	"header_style": "atx",
})
md, err := converter.Convert("<h1>Notes</h1>")
// md == "# Notes"
```

## API mapping

| PHP | Go |
| --- | --- |
| `new HtmlConverter()` | `htmltomarkdown.New()` |
| `new HtmlConverter($options)` | `htmltomarkdown.NewWithOptions(options)` |
| `new HtmlConverter($environment)` | `htmltomarkdown.NewWithEnvironment(env)` |
| `convert($html)` or invocation | `Convert(html) (string, error)` |
| `setOptions($options)` | `SetOptions(options)` |
| `getEnvironment()->addConverter(...)` | `Environment().AddConverter(...)` |
| `ConfigurationAwareInterface` | Read shared options from `ctx.Config()` |
| `PreConverterInterface` | Implement `PreConverter` (`PreConvert(*ElementMut, *ConversionContext) error`) |
| `getValue()` and `getChildrenAsString()` | `Value()` and `ChildrenAsString()` (canonical serialization of the whole node) |
| `Coerce::toString($value)` | `CoerceToString(value)` |
| `RawHtml::fromElement` / `fromCode` | `RawHTMLFromElement` / `RawHTMLFromCode` |

The last registration wins for each tag. When wrapping `DefaultConverter`, `DivConverter`, or `LinkConverter`, implement `KindedConverter` and return the wrapped `ConverterKind` so the engine applies the same raw-HTML and block-boundary rules as PHP's `instanceof` checks.

## Options

| Option | Default | Laravel env var | Effect |
| --- | --- | --- | --- |
| `header_style` | `setext` | `HTML_TO_MARKDOWN_HEADER_STYLE` | Use `atx` to prefix all headings with `#`. |
| `suppress_errors` | `true` | — | Accepted for compatibility. Go does not mutate libxml state. |
| `strip_tags` | `false` | `HTML_TO_MARKDOWN_STRIP_TAGS` | Remove markup from unsupported elements while keeping descendants. |
| `strip_placeholder_links` | `false` | `HTML_TO_MARKDOWN_STRIP_PLACEHOLDER_LINKS` | Omit `<a>` markup when `href` is absent or empty. |
| `bold_style`, `italic_style` | `**`, `*` | `HTML_TO_MARKDOWN_BOLD_STYLE`, `HTML_TO_MARKDOWN_ITALIC_STYLE` | Set emphasis delimiters. |
| `remove_nodes` | empty | `HTML_TO_MARKDOWN_REMOVE_NODES` | Remove subtrees for space-separated tag names. |
| `hard_break` | `false` | `HTML_TO_MARKDOWN_HARD_BREAK` | Use a bare `\n` for `<br>` when enabled. |
| `list_item_style` | `-` | `HTML_TO_MARKDOWN_LIST_ITEM_STYLE` | Set the unordered list marker. |
| `list_item_style_alternate` | empty | `HTML_TO_MARKDOWN_LIST_ITEM_STYLE_ALTERNATE` | Alternate unordered list markers across lists in one document. |
| `preserve_comments` | `false` | — | `false`, `true`, or `[]string` of trimmed comment bodies (`PreserveComments`). |
| `use_autolinks` | `true` | `HTML_TO_MARKDOWN_USE_AUTOLINKS` | Prefer CommonMark autolinks for matching URLs and `mailto:` emails. |
| `table_pipe_escape` | `\|` | `HTML_TO_MARKDOWN_TABLE_PIPE_ESCAPE` | Set the table cell pipe escape. |
| `table_caption_side` | `top` | `HTML_TO_MARKDOWN_TABLE_CAPTION_SIDE` | Use `top`, `bottom`, or `none`/`nil` to suppress captions. |

## Differences from PHP

- **Per-call list marker reset (`list.alternate-between-calls`):** Repeated `Convert` calls on the same converter reset alternating list markers so a shared `*HtmlConverter` is deterministic and safe across goroutines.
- **HTML5 parsing (`parser.libxml-repair`):** Parsing uses `golang.org/x/net/html` (HTML5) instead of PHP `libxml`. Misnested active formatting (such as `<strong><em>x</strong> y`) follows HTML5 reconstruction, and `suppress_errors` does not emit or suppress libxml warnings. See [parity.toml](../parity.toml) for the exact coverage matrix.
- **No standalone CLI (`cli.binary`):** The module ships a Go library and Laravel for Go adapter, not a `bin/html-to-markdown` binary.
- **Default input and depth bounds:** Go enforces `DefaultMaxInputBytes` (10 MiB) and `DefaultMaxDepth` (512) by default. See [Security](security.md#limits).

## Next steps

- [Getting started](getting-started.md) — install the module and register `laravelhtmltomarkdown.New`.
- [Cookbook](cookbook.md) — tested recipes for Laravel routes, concurrency, limits, and custom converters.
- [Security](security.md) — raw HTML handling and default input/depth caps.
- [Troubleshooting](troubleshooting.md) — error sentinels and common conversion pitfalls.

## Parser examples

The Go parser keeps SVG names such as `viewBox` and `linearGradient` in their HTML5 spelling. PHP libxml lowercases them. For a valueless `checked` attribute Go writes `checked=""` and PHP writes `checked="checked"`. Both write an empty string for a valueless custom attribute.

Text directly inside a table stays in place. For an element such as `<b>outside</b>` directly inside a table, HTML5 moves the element before the table. PHP leaves it inside. Go keeps tags inside SVG CDATA as text even if libxml would interpret them as formatting. These choices apply to the Go parser. See `TestParserExamples` for the compared output.

You can share read-only views of a parsed Go document between goroutines. Keep exclusive access while a converter mutates the document.
