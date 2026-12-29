# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.4.0] - 2026-12-30

### Changed

- **Breaking:** Go now keeps character references in preserved comments and CDATA delimiters in SVG text. It keeps noscript content together, retains cells inside captions and preserves the first newline in a listing.

### Fixed

- Read-only document views can share sibling positions across goroutines.
- Ordered lists accept form feeds around numeric start values as in league/html-to-markdown 5.2.4.

### Migration from 0.3

Update output snapshots. With comment preservation enabled, `<!-- &amp; -->` used to produce `<!-- & -->` and now produces `<!-- &amp; -->`. Leave comment preservation off to omit both.

## [0.3.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-html-to-markdown v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-html-to-markdown@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-html-to-markdown v0.3.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-html-to-markdown v0.1.0
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-html-to-markdown@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-html-to-markdown v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.0] - 2026-12-14

Requires Go 1.27 and `go.laravel.com` v0.3.0 (for the optional `laravelhtmltomarkdown` adapter subpackage).

### Added

- Framework-free root package `htmltomarkdown` porting `league/html-to-markdown` `5.2.4` on `golang.org/x/net/html` with all 17 built-in converters (`DefaultConverter`, `BlockquoteConverter`, `CodeConverter`, `CommentConverter`, `DivConverter`, `EmphasisConverter`, `HardBreakConverter`, `HeaderConverter`, `HorizontalRuleConverter`, `ImageConverter`, `LinkConverter`, `ListBlockConverter`, `ListItemConverter`, `ParagraphConverter`, `PreformattedConverter`, `TextConverter`, and opt-in `TableConverter`).
- Extensible `Converter`, optional `PreConverter` (DOM edits via `*ElementMut`), and `KindedConverter` (`ConverterKind` classification inheritance) extension interfaces on `Environment`.
- Full `Configuration` parity (all 14 League options, custom keys, recursive `Merge`, `Replace`, `CoerceToString`), `RawHTMLFromElement` / `RawHTMLFromCode`, `DecodeEntities`, and `Sanitize`, verified against all 520 pinned PHP 8.4 fixtures synced from `laravel-rust-html-to-markdown` (21 covered, 3 diverged, 0 planned).
- Default bounded recursion depth (`DefaultMaxDepth = 512`, `*DepthLimitError` / `ErrDepthLimit`) and input byte size (`DefaultMaxInputBytes = 10 MiB`, `*InputTooLargeError` / `ErrInputTooLarge`), iterative detached buffer reclamation, and native Go fuzz targets (`FuzzConvert`, `FuzzSanitize`).
- Optional `laravelhtmltomarkdown` adapter subpackage for Laravel for Go (`go.laravel.com` v0.3.0) with `HTML_TO_MARKDOWN_*` environment configuration, startup validation, `Package` registration, and `From` / `ConfigFrom` / `Convert` context helpers.
- Documented intentional differences from PHP (per-call reset of alternating list markers for concurrency safety, `golang.org/x/net/html` HTML5 parsing without global `libxml` warning state, no standalone CLI, and default input/depth bounds).
