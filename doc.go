// Package htmltomarkdown is a Go port of league/html-to-markdown: an extensible
// HTML to Markdown converter with League-compatible defaults, opt-in Markdown
// tables, custom element converters, and bounded recursion depth and input size.
//
// This root package is framework-free and depends only on the Go standard
// library and golang.org/x/net/html. For Laravel for Go integration, see the
// laravelhtmltomarkdown subpackage.
//
// Conversion is not sanitization: unsupported HTML passes through as raw HTML
// by default. Apply your Markdown renderer's untrusted-input policy or sanitize
// rendered HTML before displaying user-supplied content.
//
// Upstream: https://github.com/thephpleague/html-to-markdown
//
// Community package, not affiliated with Laravel.
package htmltomarkdown
