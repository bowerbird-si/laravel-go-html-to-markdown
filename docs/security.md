# Security

HTML to Markdown conversion preserves raw HTML by default. Treat the converted Markdown as untrusted whenever the source HTML is untrusted.

This package is not an HTML sanitizer. Setting `strip_tags` or `remove_nodes` changes formatting output without establishing a security boundary. Use a Markdown renderer that disables raw HTML and restricts link URL schemes, or sanitize rendered HTML before serving it to users. Custom `Converter` implementations can emit raw HTML and are part of your application's trust boundary.

## Limits

Conversion accepts UTF-8 strings and enforces two bounds by default:

- **Input size (`Configuration.MaxInputBytes`):** Defaults to `DefaultMaxInputBytes` (10 MiB). Inputs above the limit fail before tokenization with `*InputTooLargeError` (matching `ErrInputTooLarge`). Lower this limit for public HTTP endpoints, or set `UnlimitedInputBytes` (`-1`) if a trusted pipeline needs no byte cap.
- **Nesting depth (`Configuration.MaxDepth`):** Defaults to `DefaultMaxDepth` (512 levels below `#document`, including text nodes). Inputs deeper than the limit fail with `*DepthLimitError` (matching `ErrDepthLimit`). `golang.org/x/net/html` also enforces an upper open-element stack limit of 512 nodes, which is mapped to `*DepthLimitError`.

Set separate HTTP request-body and response-size limits when converting user-supplied documents.

## Third-party dependencies

The framework-free core package depends only on the Go standard library and [`golang.org/x/net/html`](https://pkg.go.dev/golang.org/x/net/html) (BSD-3-Clause) for HTML5 tokenization and tree construction. The `laravelhtmltomarkdown` adapter subpackage additionally imports [`go.laravel.com`](https://pkg.go.dev/go.laravel.com) v0.3.0 (MIT).

Report security problems using the [security policy](../SECURITY.md).

## Next steps

- [Getting started](getting-started.md) — configure `MaxInputBytes`, `MaxDepth`, and the Laravel for Go package.
- [Troubleshooting](troubleshooting.md) — `ErrInputTooLarge`, `ErrDepthLimit`, and raw HTML pitfalls.
- [Migrating from PHP](migrating-from-php.md) — options and intentional differences from `league/html-to-markdown`.
