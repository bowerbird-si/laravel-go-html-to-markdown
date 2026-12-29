package htmltomarkdown

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DefaultConverter is League's fallback converter for unsupported elements.
// Set strip_tags to true to discard outer tags while keeping their contents.
type DefaultConverter struct{}

// SupportedTags implements [Converter].
func (DefaultConverter) SupportedTags() []string { return []string{"_default"} }

// Kind implements [KindedConverter].
func (DefaultConverter) Kind() ConverterKind { return ConverterKindDefault }

// Convert implements [Converter].
func (DefaultConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	if ctx.Config().flag("strip_tags") {
		return e.Value(), nil
	}
	html := RawHTMLFromElement(e)
	if e.TagName() == "table" {
		html += "\n\n"
	}
	return html, nil
}

// BlockquoteConverter converts <blockquote> elements, prefixing each line with "> ".
type BlockquoteConverter struct{}

// SupportedTags implements [Converter].
func (BlockquoteConverter) SupportedTags() []string { return []string{"blockquote"} }

// Convert implements [Converter].
func (BlockquoteConverter) Convert(e Element, _ *ConversionContext) (string, error) {
	value := normalizeNewlines(e.Value())
	trimmed := asciiLTrim(strings.TrimRightFunc(value, isSpace))
	lines := strings.Split(trimmed, "\n")
	var out strings.Builder
	for _, line := range lines {
		out.WriteString("> ")
		out.WriteString(line)
		out.WriteByte('\n')
	}
	out.WriteByte('\n')
	return out.String(), nil
}

// CodeConverter converts inline <code> spans and fenced <pre><code> blocks.
type CodeConverter struct{}

// SupportedTags implements [Converter].
func (CodeConverter) SupportedTags() []string { return []string{"code"} }

// Convert implements [Converter].
func (CodeConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	inPre := e.IsDescendantOf("pre")
	code := rawCode(e, inPre)
	if parent, ok := e.Parent(); ok && parent.TagName() == "pre" {
		nextHasContent := false
		for sib, hasSib := e.NextSibling(); hasSib; sib, hasSib = sib.NextSibling() {
			if !sib.IsWhitespace() {
				nextHasContent = true
				break
			}
		}
		nonWSChildren := 0
		for child := parent.data().first; child != NoNode; child = parent.doc.nodes[child].next {
			if !parent.doc.element(child).IsWhitespace() {
				nonWSChildren++
				if nonWSChildren > 1 {
					break
				}
			}
		}
		if nextHasContent || nonWSChildren > 1 || ctx.CannotBeFenced() {
			return code, nil
		}

		language := ""
		classAttr := e.AttributeOrEmpty("class")
		for _, part := range strings.FieldsFunc(classAttr, func(r rune) bool {
			return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\x0b'
		}) {
			if strings.Contains(part, "language-") {
				language = strings.ReplaceAll(strings.ReplaceAll(part, "language-", ""), "`", "")
				break
			}
		}
		f := fence(code)
		if code != "" && !strings.HasSuffix(code, "\n") {
			code += "\n"
		}
		return f + language + "\n" + code + f, nil
	}

	code = strings.ReplaceAll(code, "\n", "")
	if code == "" {
		return "", nil
	}
	slashes, last, hasLast := e.precedingEscape()
	prefix := ""
	if slashes%2 == 1 || (slashes == 0 && hasLast && last == '`') {
		prefix = " "
	}
	return prefix + codeSpan(code), nil
}

// CommentConverter strips or selectively preserves safe HTML comments.
type CommentConverter struct{}

// SupportedTags implements [Converter].
func (CommentConverter) SupportedTags() []string { return []string{"#comment"} }

// Convert implements [Converter].
func (CommentConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	text := e.Value()
	preserve := false
	if opt, ok := ctx.Config().rawOption("preserve_comments"); ok {
		switch v := opt.(type) {
		case bool:
			preserve = v
		case []string:
			trimmed := asciiTrim(text)
			for _, entry := range v {
				if entry == trimmed {
					preserve = true
					break
				}
			}
		case []any:
			trimmed := asciiTrim(text)
			for _, item := range v {
				if s, isStr := item.(string); isStr && s == trimmed {
					preserve = true
					break
				}
			}
		}
	}
	if !preserve {
		return "", nil
	}
	var clean strings.Builder
	clean.Grow(len(text))
	for i := 0; i < len(text); {
		start := i
		for i < len(text) && !isASCIIPCRESpace(text[i]) {
			i++
		}
		clean.WriteString(text[start:i])
		wsStart := i
		hasNewline := false
		for i < len(text) && isASCIIPCRESpace(text[i]) {
			if text[i] == '\n' || text[i] == '\r' {
				hasNewline = true
			}
			i++
		}
		if wsStart < i {
			if hasNewline {
				clean.WriteByte(' ')
			} else {
				clean.WriteString(text[wsStart:i])
			}
		}
	}
	body := clean.String()
	if strings.HasPrefix(body, ">") || strings.HasPrefix(body, "->") ||
		strings.Contains(body, "--") || strings.HasSuffix(body, "-") {
		return "", nil
	}
	slashes, _, _ := e.precedingEscape()
	prefix := ""
	if slashes%2 == 1 {
		prefix = " "
	}
	return prefix + "<!--" + body + "-->", nil
}

func isASCIIPCRESpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '\x0b'
}

// DivConverter converts <div> elements, preserving paragraph breaks when
// strip_tags is enabled.
type DivConverter struct{}

// SupportedTags implements [Converter].
func (DivConverter) SupportedTags() []string { return []string{"div"} }

// Kind implements [KindedConverter].
func (DivConverter) Kind() ConverterKind { return ConverterKindDiv }

// Convert implements [Converter].
func (DivConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	if ctx.Config().flag("strip_tags") {
		return e.Value() + "\n\n", nil
	}
	return RawHTMLFromElement(e), nil
}

// EmphasisConverter converts <em>, <i>, <strong>, and <b> elements, merging
// adjacent same-emphasis siblings in [EmphasisConverter.PreConvert].
type EmphasisConverter struct{}

// SupportedTags implements [Converter].
func (EmphasisConverter) SupportedTags() []string { return []string{"em", "i", "strong", "b"} }

// PreConvert implements [PreConverter].
func (EmphasisConverter) PreConvert(e *ElementMut, ctx *ConversionContext) error {
	tag := emphasisKind(e.AsElement().TagName())
	if prev, ok := e.AsElement().PreviousSibling(); ok && emphasisKind(prev.TagName()) == tag {
		return nil
	}

	cur := e.NodeID()
	target := NoNode
	for cur != NoNode {
		item := e.doc.element(cur)
		if emphasisKind(item.TagName()) != tag {
			break
		}
		next := item.data().next
		if ctx.IsRemoved(item.TagName()) {
			if target != NoNode {
				e.ReparentNodeInto(cur, target)
			}
		} else if target != NoNode {
			for e.doc.nodes[cur].first != NoNode {
				e.doc.insert(target, NoNode, e.doc.nodes[cur].first)
			}
			e.Detach(cur)
		} else {
			target = cur
		}
		cur = next
	}
	return nil
}

// Convert implements [Converter].
func (EmphasisConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	value := e.Value()
	lead := strings.TrimLeftFunc(value, isSpace)
	content := strings.TrimRightFunc(lead, isSpace)
	if content == "" || content == "0" {
		return value, nil
	}
	styleKey := "bold_style"
	if emphasisKind(e.TagName()) == 1 {
		styleKey = "italic_style"
	}
	delimiter, err := ctx.Config().stringOption(styleKey, "")
	if err != nil {
		return "", err
	}
	prefix := collapse(value[:len(value)-len(lead)])
	suffix := collapse(lead[len(content):])
	return prefix + delimiter + content + delimiter + suffix, nil
}

func emphasisKind(tag string) uint8 {
	switch tag {
	case "em", "i":
		return 1
	case "strong", "b":
		return 2
	default:
		return 0
	}
}

// HardBreakConverter converts <br> elements, honoring hard_break and escaping
// leading list markers inside list items.
type HardBreakConverter struct{}

// SupportedTags implements [Converter].
func (HardBreakConverter) SupportedTags() []string { return []string{"br"} }

// Convert implements [Converter].
func (HardBreakConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	out := "  \n"
	if ctx.Config().flag("hard_break") {
		out = "\n"
	}
	if next, ok := e.Next(); ok {
		hasLeadingCode := false
		for cur, okCur := next, true; okCur; cur, okCur = cur.firstChild() {
			if cur.TagName() == "code" {
				hasLeadingCode = true
				break
			}
		}
		parent, hasParent := e.Parent()
		if !hasLeadingCode && escapesListMarker(parent, hasParent, next.Value()) {
			out += `\`
		}
	}
	return out, nil
}

func escapesListMarker(parent Element, hasParent bool, value string) bool {
	if !hasParent || parent.TagName() != "li" {
		return false
	}
	return strings.HasPrefix(value, "- ") || strings.HasPrefix(value, "* ") || strings.HasPrefix(value, "+ ")
}

// HeaderConverter converts h1-h6 elements in setext or ATX style.
type HeaderConverter struct{}

// SupportedTags implements [Converter].
func (HeaderConverter) SupportedTags() []string {
	return []string{"h1", "h2", "h3", "h4", "h5", "h6"}
}

// Convert implements [Converter].
func (HeaderConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	tag := e.TagName()
	level := 0
	if len(tag) >= 2 && tag[1] >= '0' && tag[1] <= '9' {
		level = int(tag[1] - '0')
	}
	value := e.Value()
	if value == "" {
		return "\n", nil
	}
	isSetext := true
	if opt, ok := ctx.Config().rawOption("header_style"); ok {
		s, isStr := opt.(string)
		isSetext = isStr && s == "setext"
	}
	if level <= 2 && isSetext && !e.IsDescendantOf("blockquote") {
		underline := "-"
		if level == 1 {
			underline = "="
		}
		return value + "\n" + strings.Repeat(underline, utf8.RuneCountInString(value)) + "\n\n", nil
	}
	return strings.Repeat("#", level) + " " + value + "\n\n", nil
}

// HorizontalRuleConverter converts <hr> elements.
type HorizontalRuleConverter struct{}

// SupportedTags implements [Converter].
func (HorizontalRuleConverter) SupportedTags() []string { return []string{"hr"} }

// Convert implements [Converter].
func (HorizontalRuleConverter) Convert(_ Element, _ *ConversionContext) (string, error) {
	return "---\n\n", nil
}

// ImageConverter converts <img> elements to Markdown image syntax.
type ImageConverter struct{}

// SupportedTags implements [Converter].
func (ImageConverter) SupportedTags() []string { return []string{"img"} }

// Convert implements [Converter].
func (ImageConverter) Convert(e Element, _ *ConversionContext) (string, error) {
	src := destination(e.AttributeOrEmpty("src"))
	alt := linkText(e.AttributeOrEmpty("alt"))
	title := linkText(e.AttributeOrEmpty("title"))
	if title == "" {
		return fmt.Sprintf("![%s](%s)", alt, src), nil
	}
	if src == "" {
		src = "<>"
	}
	return fmt.Sprintf(`![%s](%s "%s")`, alt, src, title), nil
}

// LinkConverter converts <a> elements, supporting autolinks and placeholder links.
type LinkConverter struct{}

// SupportedTags implements [Converter].
func (LinkConverter) SupportedTags() []string { return []string{"a"} }

// Kind implements [KindedConverter].
func (LinkConverter) Kind() ConverterKind { return ConverterKindLink }

// Convert implements [Converter].
func (LinkConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	href := destination(e.AttributeOrEmpty("href"))
	title := linkText(e.AttributeOrEmpty("title"))
	value := e.Value()
	text := strings.Trim(value, "\t\n\r\x00\x0b")
	if href == "" {
		if ctx.Config().flag("strip_placeholder_links") {
			return text, nil
		}
		return RawHTMLFromElement(e), nil
	}
	if title != "" {
		return fmt.Sprintf(`[%s](%s "%s")`, text, href, title), nil
	}
	if ctx.Config().flag("use_autolinks") {
		schemeOK := false
		if scheme, _, found := strings.Cut(href, ":"); found {
			if len(scheme) >= 2 && len(scheme) <= 32 && isASCIIAlpha(scheme[0]) {
				schemeOK = true
				for i := 0; i < len(scheme); i++ {
					b := scheme[i]
					if !isASCIIAlnum(b) && b != '.' && b != '+' && b != '-' {
						schemeOK = false
						break
					}
				}
			}
		}
		if schemeOK && !strings.ContainsRune(href, '|') {
			if label, ok := plainLinkText(text); ok && bytes.Equal(percentDecoded(href), percentDecoded(label)) {
				return "<" + href + ">", nil
			}
		}
		if rest, ok := strings.CutPrefix(href, "mailto:"); ok && rest == text &&
			!strings.HasPrefix(text, "!") && !strings.HasPrefix(text, "?") && validEmail(text) {
			return "<" + text + ">", nil
		}
	}
	return fmt.Sprintf("[%s](%s)", text, href), nil
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isASCIIAlnum(b byte) bool {
	return isASCIIAlpha(b) || (b >= '0' && b <= '9')
}

func validEmail(text string) bool {
	at := strings.LastIndexByte(text, '@')
	if at < 0 || len(text) > 254 {
		return false
	}
	local := text[:at]
	domain := text[at+1:]
	if len(local) == 0 || len(local) > 64 {
		return false
	}
	for _, part := range strings.Split(local, ".") {
		if part == "" {
			return false
		}
		for i := 0; i < len(part); i++ {
			b := part[i]
			if !isASCIIAlnum(b) && strings.IndexByte("!#$%&'*+-/=?^_`{|}~", b) < 0 {
				return false
			}
		}
	}
	if !strings.ContainsRune(domain, '.') {
		return false
	}
	for _, part := range strings.Split(domain, ".") {
		if len(part) == 0 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for i := 0; i < len(part); i++ {
			b := part[i]
			if !isASCIIAlnum(b) && b != '-' {
				return false
			}
		}
	}
	return true
}

// ListBlockConverter converts <ol> and <ul> blocks.
type ListBlockConverter struct{}

// SupportedTags implements [Converter].
func (ListBlockConverter) SupportedTags() []string { return []string{"ol", "ul"} }

// Convert implements [Converter].
func (ListBlockConverter) Convert(e Element, _ *ConversionContext) (string, error) {
	return e.Value() + "\n", nil
}

// ListItemConverter converts <li> elements, supporting nested indentation,
// ordered list start attributes, and alternating unordered list markers.
type ListItemConverter struct{}

// SupportedTags implements [Converter].
func (ListItemConverter) SupportedTags() []string { return []string{"li"} }

// Convert implements [Converter].
func (ListItemConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	parent, hasParent := e.Parent()
	listType := "ul"
	if hasParent {
		listType = parent.TagName()
	}
	level := e.ListItemLevel()
	position := e.SiblingPosition()
	content := e.Value()
	indent := strings.ReplaceAll(asciiLTrim(strings.TrimRightFunc(content, isSpace)), "\n", "\n    ")
	value := asciiTrim(indent)
	prefix := ""
	if level > 0 && position == 1 {
		prefix = "\n"
	}
	if listType == "ul" {
		style, err := ctx.Config().stringOption("list_item_style", "-")
		if err != nil {
			return "", err
		}
		alternate, err := ctx.Config().stringOption("list_item_style_alternate", "")
		if err != nil {
			return "", err
		}
		if alternate != "" && alternate != "0" {
			if !ctx.hasListStyle {
				ctx.listStyle = alternate
				ctx.hasListStyle = true
			}
			if level == 0 && position == 1 {
				if ctx.listStyle == style {
					ctx.listStyle = alternate
				} else {
					ctx.listStyle = style
				}
			}
			style = ctx.listStyle
		}
		return prefix + style + " " + value + "\n", nil
	}

	number := position
	if listType == "ol" && hasParent {
		if start, ok := numericStart(parent.AttributeOrEmpty("start")); ok {
			if n, valid := checkedAddInt64(start, int64(position)-1); valid && n >= 0 && n <= 999_999_999 {
				number = int(n)
			}
		}
	}
	marker := strconv.Itoa(number) + ". "
	if len(marker) > 4 {
		value = strings.ReplaceAll(value, "\n    ", "\n"+strings.Repeat(" ", len(marker)))
	}
	return prefix + marker + value + "\n", nil
}

func numericStart(value string) (int64, bool) {
	s := strings.Trim(value, " \t\n\r\v\f")
	if !isPHPDecimalNumber(s) {
		return 0, false
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n, true
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	if f < float64(math.MinInt64) || f >= math.Exp2(63) {
		return 0, false
	}
	return int64(f), true
}

func isPHPDecimalNumber(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[i] == '+' || s[i] == '-' {
		i++
	}
	intDigits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		intDigits++
		i++
	}
	fracDigits := 0
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			fracDigits++
			i++
		}
	}
	if intDigits == 0 && fracDigits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		expDigits := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			expDigits++
			i++
		}
		if expDigits == 0 {
			return false
		}
	}
	return i == len(s)
}

func checkedAddInt64(a, b int64) (int64, bool) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, false
	}
	return a + b, true
}

// ParagraphConverter converts <p> elements and escapes leading Markdown block
// markers.
type ParagraphConverter struct{}

// SupportedTags implements [Converter].
func (ParagraphConverter) SupportedTags() []string { return []string{"p"} }

// Convert implements [Converter].
func (ParagraphConverter) Convert(e Element, _ *ConversionContext) (string, error) {
	value := e.Value()
	normalized := normalizeNewlines(strings.TrimRightFunc(value, isSpace))
	var out strings.Builder
	for _, line := range strings.Split(normalized, "\n") {
		leading := asciiLTrim(line)
		trimmed := asciiTrim(line)
		if trimmed == "-" || trimmed == "+" ||
			strings.HasPrefix(leading, ">") ||
			strings.HasPrefix(leading, "- ") ||
			strings.HasPrefix(leading, "+ ") ||
			strings.HasPrefix(leading, "--") ||
			strings.HasPrefix(leading, "~~~") {
			out.WriteByte('\\')
			out.WriteString(leading)
		} else {
			digits := 0
			for digits < len(line) && line[digits] >= '0' && line[digits] <= '9' {
				digits++
			}
			head := line[:digits]
			rest := line[digits:]
			if digits > 0 && len(rest) > 0 && (rest[0] == ')' || rest[0] == '.') &&
				(len(rest) == 1 || rest[1] == ' ') {
				out.WriteString(head)
				out.WriteByte('\\')
				out.WriteString(rest)
			} else {
				out.WriteString(line)
			}
		}
		out.WriteByte('\n')
	}
	markdown := out.String()
	if asciiTrim(markdown) == "" {
		return "", nil
	}
	return asciiRTrim(markdown) + "\n\n", nil
}

// PreformattedConverter converts <pre> blocks to fenced Markdown or raw HTML
// fallback when fencing is unsafe.
type PreformattedConverter struct{}

// SupportedTags implements [Converter].
func (PreformattedConverter) SupportedTags() []string { return []string{"pre"} }

// Convert implements [Converter].
func (PreformattedConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	content := DecodeEntities(e.serialize([]string{"pre"}))
	if ctx.CannotBeFenced() {
		return RawHTMLFromCode(content, true), nil
	}
	normalized := normalizeNewlines(content)
	code := strings.TrimPrefix(normalized, "\n")
	trimmed := asciiTrim(code)
	ticks := 0
	for ticks < len(trimmed) && trimmed[ticks] == '`' {
		ticks++
	}
	if ticks >= 3 {
		if opening, tail, ok := strings.Cut(trimmed, "\n"); ok && !strings.ContainsRune(opening[ticks:], '`') {
			if body, hasSuffix := strings.CutSuffix(tail, opening[:ticks]); hasSuffix &&
				(body == "" || strings.HasSuffix(body, "\n")) &&
				longestRun(body) < ticks {
				return trimmed + "\n\n", nil
			}
		}
	}
	f := fence(code)
	nl := ""
	if code != "" && !strings.HasSuffix(code, "\n") {
		nl = "\n"
	}
	return f + "\n" + code + nl + f + "\n\n", nil
}

// TextConverter converts #text nodes, collapsing whitespace and escaping
// Markdown delimiters.
type TextConverter struct{}

// SupportedTags implements [Converter].
func (TextConverter) SupportedTags() []string { return []string{"#text"} }

// Convert implements [Converter].
func (TextConverter) Convert(e Element, _ *ConversionContext) (string, error) {
	value := e.Value()
	text := collapse(strings.TrimLeft(value, "\n"))
	parent, hasParent := e.Parent()
	escapes := hasParent && parent.TagName() != "div"
	var out strings.Builder
	out.Grow(len(text))
	idx := 0
	for _, r := range text {
		if (escapes && strings.ContainsRune(`*_[]|\`, r)) || (idx == 0 && r == '#') {
			out.WriteByte('\\')
		}
		out.WriteRune(r)
		idx++
	}
	markdown := out.String()

	prev, hasPrev := e.PreviousSibling()
	nextSib, hasNextSib := e.NextSibling()
	ownLine := hasPrev && prev.TagName() == "br" &&
		(!hasNextSib || nextSib.IsBlock() || nextSib.TagName() == "br" || nextSib.TagName() == "pre" || nextSib.TagName() == "table")
	raw := false
	if hasParent {
		pt := parent.TagName()
		if htmlBlock(pt) {
			switch pt {
			case "blockquote", "body", "h1", "h2", "h3", "h4", "h5", "h6", "html", "li", "p":
			default:
				raw = true
			}
		}
	}
	if ownLine && !raw && !escapesListMarker(parent, hasParent, value) {
		trimmed := strings.TrimLeft(markdown, " ")
		marker := strings.TrimRightFunc(trimmed, isSpace)
		if marker != "" && (allBytes(marker, '=') || allBytes(marker, '-')) {
			pos := len(markdown) - len(trimmed)
			markdown = markdown[:pos] + `\` + markdown[pos:]
		}
	}
	if allSpaces(markdown) {
		next, hasNext := e.Next()
		if !hasNext || next.IsBlock() || next.TagName() == "pre" || next.TagName() == "table" {
			return "", nil
		}
	}
	markdown = escapeText(markdown)
	if !escapes {
		markdown = strings.ReplaceAll(markdown, "|", "&#124;")
	}
	return escapeBackticks(markdown), nil
}

func allBytes(s string, b byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != b {
			return false
		}
	}
	return true
}

func allSpaces(s string) bool {
	for _, r := range s {
		if !isSpace(r) {
			return false
		}
	}
	return true
}

// TableConverter is League's opt-in Markdown table extension. Register it on
// an [Environment] to convert HTML tables to Markdown pipe tables.
type TableConverter struct{}

// SupportedTags implements [Converter].
func (TableConverter) SupportedTags() []string {
	return []string{"table", "tr", "th", "td", "thead", "tbody", "tfoot", "colgroup", "col", "caption"}
}

// PreConvert implements [PreConverter].
func (TableConverter) PreConvert(e *ElementMut, _ *ConversionContext) error {
	tag := e.AsElement().TagName()
	if tag != "th" && tag != "td" && tag != "caption" {
		for _, id := range e.SnapshotChildren() {
			if child, ok := e.Get(id); ok && child.IsText() {
				e.ReplaceText(id, "")
			}
		}
	}
	return nil
}

// Convert implements [Converter].
func (TableConverter) Convert(e Element, ctx *ConversionContext) (string, error) {
	value := e.Value()
	key := e.tableID()
	switch e.TagName() {
	case "table":
		var st *tableState
		if ctx.tables != nil {
			st = ctx.tables[e.NodeID()]
			delete(ctx.tables, e.NodeID())
		}
		if st != nil && st.hasCaption && st.caption != "" {
			if sideOpt, ok := ctx.Config().rawOption("table_caption_side"); ok {
				if side, isStr := sideOpt.(string); isStr {
					switch side {
					case "top":
						return st.caption + "\n\n" + value + "\n", nil
					case "bottom":
						return value + "\n" + st.caption + "\n\n", nil
					}
				}
			}
		}
		return value + "\n", nil
	case "caption":
		st := ctx.tableStateFor(key)
		st.caption = asciiLTrim(strings.TrimRightFunc(value, isSpace))
		st.hasCaption = true
		return "", nil
	case "tr":
		st := ctx.tableStateFor(key)
		out := value + "|\n"
		if !st.rowWritten {
			out += "|" + strings.Join(st.alignments, "|") + "|\n"
			st.rowWritten = true
		}
		return out, nil
	case "td", "th":
		st := ctx.tableStateFor(key)
		if !st.rowWritten {
			align := "---"
			switch e.AttributeOrEmpty("align") {
			case "left":
				align = ":--"
			case "right":
				align = "--:"
			case "center":
				align = ":-:"
			}
			st.alignments = append(st.alignments, align)
		}
		replacement, err := ctx.Config().stringOption("table_pipe_escape", `\|`)
		if err != nil {
			return "", err
		}
		out := make([]byte, 0, len(value))
		slashes := 0
		for _, r := range value {
			if r == '|' {
				if slashes%2 == 1 {
					out = out[:len(out)-1]
				}
				out = append(out, replacement...)
			} else if r == '\n' {
				out = append(out, ' ')
			} else {
				out = utf8.AppendRune(out, r)
			}
			if r == '\\' {
				slashes++
			} else {
				slashes = 0
			}
		}
		return "| " + strings.TrimFunc(string(out), isSpace) + " ", nil
	default:
		return value, nil
	}
}
