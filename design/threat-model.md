# Threat model

`laravel-go-html-to-markdown` (`security_sensitive = true`) parses untrusted HTML with `golang.org/x/net/html` into an arena DOM and emits Markdown (potentially containing preserved raw HTML segments). Because converted Markdown is commonly fed back into a Markdown renderer or stored in editors, both parser DoS resilience and raw-HTML / delimiter escape integrity are security-critical.

## 1. Assets and security goals

- **Availability (CPU / stack / memory DoS):** Adversarial or pathological HTML (deeply nested tags, thousands of siblings, malformed nested tables, huge backtick sequences, or multi-megabyte inputs) must not panic, overflow the goroutine stack, or trigger quadratic (`O(n^2)`) CPU blowups.
- **Output boundary integrity (XSS / injection breakout prevention):**
  - Inline code spans (`<code>`) and fenced code blocks (`<pre>`) must never break out of Markdown delimiters into raw HTML or executable constructs (matching `league/html-to-markdown` `5.2.4` security hardening for code inside raw HTML blocks, malformed tables, and backtick fencing).
  - Preserved HTML attributes and raw HTML fallbacks must keep attribute values properly escaped and never decode attacker-controlled entities into unescaped tag/attribute delimiters.
  - Comments that browsers would terminate early (`--!>`, nested `<!--`, `-->`, or leading `>`/`->` or trailing `-`) must never be preserved when `preserve_comments` is enabled.
  - `remove_nodes` (for example `script style`) must remove matching subtrees completely without leaving residual executable content or corrupting `is_after_raw_html` tracking.

## 2. Trust boundaries and entry points

1. **Untrusted HTML strings** passed to `HtmlConverter.Convert` and `Document` parsing.
2. **Configuration options** (`remove_nodes`, `strip_tags`, `preserve_comments`, `MaxDepth`, `MaxInputBytes`).
3. **Custom `Converter` implementations** registered by host applications on `Environment`.

## 3. Threats and mitigations

### T1. Stack overflow and quadratic blowup on pathological HTML

- **Risk:** Thousands of nested elements can overflow the stack during recursive DOM parsing or traversal; naive sibling-position, repeated root attribute merges, or malformed-table checks can become quadratic (`O(n^2)`).
- **Mitigation:**
  - `MaxInputBytes` caps accepted input size before parsing and returns `ErrInputTooLarge` (default cap enabled or configurable via `Configuration.MaxInputBytes`, with a safe default bound).
  - `MaxDepth` (default `512`) bounds nesting depth iteratively during parse/walk and returns `ErrDepthLimit` rather than recursing unboundedly.
  - Pre-parse token inspection uses `golang.org/x/net/html` tokenization linearly (`O(n)`), bounding mismatched end-tag stack scans to 512 entries.
  - Sibling positions and preceding-backslash prefixes are cached per parent revision in amortized `O(1)` per node, and detached node buffers are reclaimed iteratively during conversion.
  - Go native fuzz targets (`FuzzConvert` and `FuzzSanitize`) exercise `Convert` across default, `TableConverter`, `strip_tags`, `remove_nodes = "script style"`, and `preserve_comments` configurations.

### T2. Markdown/raw-HTML breakout (code spans, links, comments, attributes)

- **Risk:** Crafted HTML such as `<div><code>` after raw HTML, `<a>` with newlines or quotes in `href`/`title`, `<pre><code class="language-foo\n<script>">`, or malformed comments could break out of Markdown syntax so downstream Markdown parsers execute injected HTML.
- **Mitigation:**
  - Faithfully port `league/html-to-markdown` `5.2.4` `RawHtml`, backtick fencing, link destination/title escaping, and preceding-Markdown invariants:
    - Code inside raw HTML blocks or malformed tables stays HTML-encoded (`RawHtmlFromCode`).
    - Backtick fence and span lengths strictly avoid colliding with runs in content; unfenceable `<pre>` blocks fall back to encoded raw HTML.
    - Code block info-string languages strip backticks and whitespace that could break out of the fence line.
    - Link/image destinations and titles are escaped/percent-encoded so attributes stay inside Markdown syntax.
    - Comments that browsers would close prematurely are dropped even when `preserve_comments` is enabled.
    - Raw HTML fallback serialization preserves attribute encoding (`RawHtmlFromElement`) and drops malformed attribute names.

### T3. Unsafe residual raw HTML in Markdown output

- **Risk:** By design (`strip_tags = false`), unknown HTML tags pass through as raw HTML in the produced Markdown. Rendering that Markdown with raw HTML enabled can execute unsafe tags (such as `<script>` or `<svg onload=...>`).
- **Mitigation:**
  - Support `remove_nodes` (for example `"script style iframe"`) and `strip_tags = true`.
  - Document clearly in README and `docs/security.md` that `laravel-go-html-to-markdown` is a **converter, not an HTML sanitizer**: applications rendering untrusted HTML/Markdown must disable raw HTML in their Markdown renderer or sanitize the output before serving it.

## 4. Residual risks

- Custom `Converter` implementations registered by the host application are trusted code; if a custom converter emits raw HTML, it is responsible for escaping interpolated attribute values.
