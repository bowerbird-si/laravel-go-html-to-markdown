# laravel-go-html-to-markdown

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-html-to-markdown/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-html-to-markdown/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-html-to-markdown) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-html-to-markdown/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%20520%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT](https://img.shields.io/badge/licence-MIT-blue?style=flat)](LICENSE) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`league/html-to-markdown`](https://github.com/thephpleague/html-to-markdown): extensible HTML to Markdown converter for Laravel for Go. Community package, not affiliated with Laravel.

It aims to produce the same output as the PHP package on Laravel for Go, and is tested against fixtures
that PHP itself generates.

**Status:** alpha (`0.1.0`).

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-html-to-markdown
```

```go
package htmltomarkdown_test

import (
	"fmt"
	"log"

	htmltomarkdown "github.com/bowerbird-si/laravel-go-html-to-markdown"
)

// The quick start: the README shows this example, and CI runs it.
func Example() {
	html := "<h1>Field notes</h1><p>Bring a <strong>pencil</strong>.</p>"
	markdown, err := htmltomarkdown.New().Convert(html)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(markdown)
	// Output:
	// Field notes
	// ===========
	//
	// Bring a **pencil**.
}
```

The same code is in [`example_test.go`](example_test.go); CI compiles it, and runs it when it has an `// Output:` line.

## PHP parity

<!-- kit:parity -->
Follows [league/html-to-markdown](https://github.com/thephpleague/html-to-markdown) 5.2.4 (commit `18ab72b9c26d`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 24 | 21 | 3 | 0 | 520 | 2026-12-14 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-html-to-markdown/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

- Alternate list markers reset on every call, so a shared converter is safe for concurrent use and gives deterministic output.
- Parsing uses `golang.org/x/net/html` (HTML5) rather than PHP's `libxml` DOM loader, so misnested formatting (such as `<strong><em>x</strong> y`) follows HTML5 active formatting reconstruction. `suppress_errors` is accepted for configuration compatibility without mutating process-global state.
- No standalone CLI is shipped. Use the library or the Laravel for Go package in your application.
- Go adds a default input byte limit (`DefaultMaxInputBytes`, 10 MiB) and nesting depth limit (`DefaultMaxDepth`, 512).

## Installation and configuration

See the [guide](docs/index.md). Conversion is not sanitization: unsupported HTML passes through as raw HTML by default, so apply your Markdown renderer's untrusted-input policy before showing converted output to users. See [Security](docs/security.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-html-to-markdown` | `go.laravel.com` v0.4.0 | v0.4.0 | v0.4.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
27 tests · 520 PHP fixtures · 2 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-html-to-markdown`](https://github.com/bowerbird-si/laravel-rust-html-to-markdown): the Rust version of this package.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [league/html-to-markdown](https://github.com/thephpleague/html-to-markdown). Its licence notice is in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

<!-- kit:licence -->
Licence: [MIT](LICENSE).
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
